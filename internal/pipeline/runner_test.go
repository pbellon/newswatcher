package pipeline

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"newswatcher/internal/config"
	"newswatcher/internal/db"
	"newswatcher/internal/llm"
)

type fakeProvider struct {
	mu             sync.Mutex
	searchByTopic  map[string]*llm.TopicSearchResponse
	errByTopic     map[string]error
	synthResp      *llm.SynthesisResponse
	synthErr       error
	seenRecentCnts []int
}

func (f *fakeProvider) Name() string { return "fake" }

func (f *fakeProvider) SearchTopic(_ context.Context, req llm.TopicSearchRequest) (*llm.TopicSearchResponse, error) {
	f.mu.Lock()
	f.seenRecentCnts = append(f.seenRecentCnts, len(req.RecentTitles))
	f.mu.Unlock()

	if err := f.errByTopic[req.TopicID]; err != nil {
		return nil, err
	}
	resp, ok := f.searchByTopic[req.TopicID]
	if !ok {
		return &llm.TopicSearchResponse{ModelUsed: req.Model}, nil
	}
	return resp, nil
}

func (f *fakeProvider) SynthesizeEdition(_ context.Context, _ llm.SynthesisRequest) (*llm.SynthesisResponse, error) {
	if f.synthErr != nil {
		return nil, f.synthErr
	}
	return f.synthResp, nil
}

func testConfig() *config.Config {
	cfg, err := config.Parse([]byte(`{
		"default_domain": "tech",
		"llm": {"model": "gemini-4-hydrogen"},
		"pipeline": {"timezone": "UTC", "dedup_lookback_days": 3, "top_stories_count": 3},
		"domains": {
			"tech": {
				"name": "Tech Briefing",
				"language": "en",
				"topics": [
					{"id": "ia", "name": "AI", "description": "AI"},
					{"id": "secu", "name": "Security", "description": "Security"}
				]
			}
		}
	}`))
	if err != nil {
		panic(err)
	}
	return cfg
}

func TestRunnerEndToEndCrossTopicMergeAndPersistence(t *testing.T) {
	ctx := context.Background()
	redirectSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ia1":
			http.Redirect(w, r, "https://openai.example.com/agent-vuln?utm_source=test", http.StatusFound)
		case "/secu1":
			http.Redirect(w, r, "https://cert.example.fr/advisory-42", http.StatusFound)
		case "/bonus":
			http.Redirect(w, r, "https://blog.example.org/extra-reading", http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer redirectSrv.Close()

	parsedRedir, err := url.Parse(redirectSrv.URL)
	require.NoError(t, err)
	resolver := NewURLResolver(5 * time.Second)
	resolver.redirectHost = parsedRedir.Hostname()

	store, err := db.Open(filepath.Join(t.TempDir(), "news.db"))
	require.NoError(t, err)
	defer store.Close()

	provider := &fakeProvider{
		searchByTopic: map[string]*llm.TopicSearchResponse{
			"ia": {
				ModelUsed: "gemini-4-hydrogen",
				Candidates: []llm.CandidateStory{
					{
						Title:         "Vulnerability in an AI agent",
						Hook:          "An AI agent exposed.",
						Summary:       "AI details.",
						WhyItMatters:  "Security risk.",
						Tags:          []string{"ia", "cve"},
						SourceIndices: []int{0},
					},
				},
				RawSources: []llm.GroundedSource{
					{Title: "openai.example.com", URI: redirectSrv.URL + "/ia1"},
					{Title: "blog.example.org", URI: redirectSrv.URL + "/bonus"},
				},
				Usage: llm.TokenUsage{PromptTokens: 100, CandidateTokens: 200, TotalTokens: 300, SearchQueries: 2},
			},
			"secu": {
				ModelUsed: "gemini-4-hydrogen",
				Candidates: []llm.CandidateStory{
					{
						Title:         "CERT advisory on the AI agent",
						Hook:          "Critical alert.",
						Summary:       "CERT details.",
						WhyItMatters:  "Urgent patch.",
						Tags:          []string{"cert", "cve"},
						SourceIndices: []int{0},
					},
				},
				RawSources: []llm.GroundedSource{
					{Title: "cert.example.fr", URI: redirectSrv.URL + "/secu1"},
				},
				Usage: llm.TokenUsage{PromptTokens: 100, CandidateTokens: 200, TotalTokens: 300, SearchQueries: 2},
			},
		},
		synthResp: &llm.SynthesisResponse{
			ModelUsed: "gemini-4-hydrogen",
			Stories: []llm.SynthesizedStory{
				{
					// Cross-topic merge of candidate 1 (ia) and candidate 2 (secu).
					CandidateIDs: []int{1, 2},
					Topic:        "secu",
					Importance:   "top",
					Rank:         1,
					Title:        "Critical AI agent vulnerability confirmed by CERT",
					Hook:         "A widely used AI agent is actively targeted.",
					Summary:      "Merged summary from both sources.",
					WhyItMatters: "Immediate update required.",
					Tags:         []string{"ia", "cve", "cert"},
				},
			},
			Usage: llm.TokenUsage{PromptTokens: 150, CandidateTokens: 150, TotalTokens: 300},
		},
	}

	runner, err := NewRunner(RunnerOptions{
		Config:   testConfig(),
		Profile:  "Test profile",
		Store:    store,
		Provider: provider,
		Resolver: resolver,
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	require.NoError(t, err)

	// Dry run should not persist anything.
	dryRes, err := runner.Run(ctx, RunOptions{Date: "2026-12-16", DryRun: true})
	require.NoError(t, err)
	assert.Zero(t, dryRes.EditionID)
	require.Len(t, dryRes.Stories, 1)
	assert.Len(t, dryRes.Stories[0].Sources, 2)
	_, _, err = store.GetEditionByDate(ctx, "tech", "2026-12-16")
	assert.Error(t, err, "dry-run must not persist edition")

	// Real run persists edition, merged sources, deduplicated source count, and run_log.
	res, err := runner.Run(ctx, RunOptions{Date: "2026-12-16"})
	require.NoError(t, err)
	assert.Equal(t, "ok", res.Status)
	assert.Equal(t, 3, res.RawItemsCount)
	assert.Equal(t, 900, res.Usage.TotalTokens)
	assert.Equal(t, 4, res.Usage.SearchQueries)

	ed, stories, err := store.GetEditionByDate(ctx, "tech", "2026-12-16")
	require.NoError(t, err)
	assert.Equal(t, 3, ed.RawCount)
	require.Len(t, stories, 1)
	require.Len(t, stories[0].Sources, 2)
	assert.Equal(t, "https://openai.example.com/agent-vuln", stories[0].Sources[0].URL)

	// Day 2 should automatically pass Day 1's story title into RecentTitles.
	provider.seenRecentCnts = nil
	_, err = runner.Run(ctx, RunOptions{Date: "2026-12-17", DryRun: true})
	require.NoError(t, err)
	require.NotEmpty(t, provider.seenRecentCnts)
	for _, cnt := range provider.seenRecentCnts {
		assert.Equal(t, 1, cnt, "expected 1 recent title on day 2")
	}
}

func TestRunnerPartialFailureStillSavesRemainingTopics(t *testing.T) {
	ctx := context.Background()
	store, err := db.Open(":memory:")
	require.NoError(t, err)
	defer store.Close()

	provider := &fakeProvider{
		errByTopic: map[string]error{"ia": errors.New("quota spike")},
		searchByTopic: map[string]*llm.TopicSearchResponse{
			"secu": {
				ModelUsed: "gemini-4-hydrogen",
				Candidates: []llm.CandidateStory{{
					Title:         "Critical Linux kernel patch",
					Hook:          "Kernel fix released.",
					Summary:       "Summary.",
					WhyItMatters:  "Production impact.",
					SourceIndices: []int{0},
				}},
				RawSources: []llm.GroundedSource{{Title: "kernel.org", URI: "https://kernel.org/advisory"}},
			},
		},
		synthErr: errors.New("temporary synthesis outage"),
	}

	runner, err := NewRunner(RunnerOptions{
		Config:   testConfig(),
		Store:    store,
		Provider: provider,
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	require.NoError(t, err)

	res, err := runner.Run(ctx, RunOptions{Date: "2026-12-16"})
	require.NoError(t, err)
	assert.Equal(t, "partial", res.Status)
	require.Len(t, res.Stories, 1)
	assert.Equal(t, "top", res.Stories[0].Importance)

	logs, err := store.ListRunLogs(ctx, "tech", 5)
	require.NoError(t, err)
	require.Len(t, logs, 1)
	assert.Equal(t, "partial", logs[0].Status)
	assert.NotEmpty(t, logs[0].ErrorText)
}
