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
	seenRequests   map[string]llm.TopicSearchRequest
	seenSynthReq   *llm.SynthesisRequest
}

func (f *fakeProvider) Name() string { return "fake" }

func (f *fakeProvider) SearchTopic(_ context.Context, req llm.TopicSearchRequest) (*llm.TopicSearchResponse, error) {
	f.mu.Lock()
	f.seenRecentCnts = append(f.seenRecentCnts, len(req.RecentTitles))
	if f.seenRequests == nil {
		f.seenRequests = make(map[string]llm.TopicSearchRequest)
	}
	f.seenRequests[req.TopicID] = req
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

func (f *fakeProvider) SynthesizeEdition(_ context.Context, req llm.SynthesisRequest) (*llm.SynthesisResponse, error) {
	f.mu.Lock()
	reqCopy := req
	f.seenSynthReq = &reqCopy
	f.mu.Unlock()

	if f.synthErr != nil {
		return nil, f.synthErr
	}
	return f.synthResp, nil
}

func testConfig() *config.Config {
	cfg, err := config.Parse([]byte(`{
		"default_domain": "tech",
		"llm": {"model": "gemini-4-hydrogen"},
		"pipeline": {"timezone": "UTC", "dedup_lookback_days": 3, "top_stories_count": 3, "max_stories_per_topic": 5},
		"domains": {
			"tech": {
				"name": "Tech Briefing",
				"language": "en",
				"topics": [
					{"id": "ia", "name": "AI", "description": "AI", "guidelines": ["Focus on AI models."]},
					{"id": "secu", "name": "Security", "description": "Security", "max_stories": 2, "guidelines": ["Critical flaws only."]}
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

	iaNote := "1. Vulnerability in an AI agent exposed."
	secuNote := "1. CERT advisory confirms active targeting of the AI agent."

	provider := &fakeProvider{
		searchByTopic: map[string]*llm.TopicSearchResponse{
			"ia": {
				ModelUsed: "gemini-4-hydrogen",
				Notes:     iaNote,
				Supports: []llm.GroundingSupport{
					{StartIndex: 0, EndIndex: len(iaNote), SourceIndices: []int{0}},
				},
				RawSources: []llm.GroundedSource{
					{Title: "openai.example.com", URI: redirectSrv.URL + "/ia1"},
					{Title: "blog.example.org", URI: redirectSrv.URL + "/bonus"},
				},
				Usage: llm.TokenUsage{PromptTokens: 100, CandidateTokens: 200, TotalTokens: 300, SearchQueries: 2},
			},
			"secu": {
				ModelUsed: "gemini-4-hydrogen",
				Notes:     secuNote,
				Supports: []llm.GroundingSupport{
					{StartIndex: 0, EndIndex: len(secuNote), SourceIndices: []int{0}},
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
					// Cross-topic merge referencing global source IDs [S1] (ia1) and [S3] (secu1).
					SourceIDs:    []int{1, 3},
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

	// Verify per-topic max_stories and isolated guidelines were forwarded cleanly.
	assert.Equal(t, 5, provider.seenRequests["ia"].MaxStories)
	assert.Equal(t, []string{"Focus on AI models."}, provider.seenRequests["ia"].TopicGuidelines)
	assert.Equal(t, 2, provider.seenRequests["secu"].MaxStories)
	assert.Equal(t, []string{"Critical flaws only."}, provider.seenRequests["secu"].TopicGuidelines)

	// Verify synthesis received inline [S#] annotated notes and Source Legend without raw URLs.
	require.NotNil(t, provider.seenSynthReq)
	require.Len(t, provider.seenSynthReq.TopicNotes, 2)
	assert.Equal(t, iaNote+" [S1]", provider.seenSynthReq.TopicNotes[0].Notes)
	assert.Equal(t, []int{1, 2}, provider.seenSynthReq.TopicNotes[0].SourceIDs)
	assert.Equal(t, secuNote+" [S3]", provider.seenSynthReq.TopicNotes[1].Notes)
	assert.Equal(t, []int{3}, provider.seenSynthReq.TopicNotes[1].SourceIDs)
	require.Len(t, provider.seenSynthReq.Sources, 3)
	assert.Equal(t, "openai.example.com", provider.seenSynthReq.Sources[0].Domain)
	assert.Equal(t, "blog.example.org", provider.seenSynthReq.Sources[1].Domain)
	assert.Equal(t, "cert.example.fr", provider.seenSynthReq.Sources[2].Domain)

	ed, stories, err := store.GetEditionByDate(ctx, "tech", "2026-12-16")
	require.NoError(t, err)
	assert.Equal(t, 3, ed.RawCount)
	require.Len(t, stories, 1)
	require.Len(t, stories[0].Sources, 2)
	assert.Equal(t, "https://openai.example.com/agent-vuln", stories[0].Sources[0].URL)
	assert.Equal(t, "https://cert.example.fr/advisory-42", stories[0].Sources[1].URL)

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

	secuNote := "1. Critical Linux kernel patch released."
	provider := &fakeProvider{
		errByTopic: map[string]error{"ia": errors.New("quota spike")},
		searchByTopic: map[string]*llm.TopicSearchResponse{
			"secu": {
				ModelUsed:  "gemini-4-hydrogen",
				Notes:      secuNote,
				Supports:   []llm.GroundingSupport{{EndIndex: len(secuNote), SourceIndices: []int{0}}},
				RawSources: []llm.GroundedSource{{Title: "kernel.org", URI: "https://kernel.org/advisory"}},
			},
		},
		synthResp: &llm.SynthesisResponse{
			ModelUsed: "gemini-4-hydrogen",
			Stories: []llm.SynthesizedStory{
				{
					SourceIDs:    []int{1},
					Topic:        "secu",
					Importance:   "top",
					Rank:         1,
					Title:        "Critical Linux kernel patch",
					Hook:         "Kernel fix released.",
					Summary:      "Summary.",
					WhyItMatters: "Production impact.",
				},
			},
		},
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
	require.Len(t, res.Stories[0].Sources, 1)

	logs, err := store.ListRunLogs(ctx, "tech", 5)
	require.NoError(t, err)
	require.Len(t, logs, 1)
	assert.Equal(t, "partial", logs[0].Status)
	assert.NotEmpty(t, logs[0].ErrorText)
}

func TestRunnerMarksPartialWhenTopicOrStoryHasZeroSources(t *testing.T) {
	ctx := context.Background()
	store, err := db.Open(":memory:")
	require.NoError(t, err)
	defer store.Close()

	secuNote := "1. Critical kernel advisory."
	provider := &fakeProvider{
		searchByTopic: map[string]*llm.TopicSearchResponse{
			"ia": {
				ModelUsed: "gemini-4-hydrogen",
				Notes:     "1. Gemini Helium released without grounding chunks.",
				// Zero RawSources despite non-empty notes.
			},
			"secu": {
				ModelUsed:  "gemini-4-hydrogen",
				Notes:      secuNote,
				Supports:   []llm.GroundingSupport{{EndIndex: len(secuNote), SourceIndices: []int{0}}},
				RawSources: []llm.GroundedSource{{Title: "kernel.org", URI: "https://kernel.org/advisory"}},
			},
		},
		synthResp: &llm.SynthesisResponse{
			ModelUsed: "gemini-4-hydrogen",
			Stories: []llm.SynthesizedStory{
				{SourceIDs: nil, Topic: "ia", Importance: "top", Rank: 1, Title: "Gemini Helium", Hook: "H", Summary: "S", WhyItMatters: "W"},
				{SourceIDs: []int{1}, Topic: "secu", Importance: "standard", Rank: 1, Title: "Kernel advisory", Hook: "H", Summary: "S", WhyItMatters: "W"},
			},
		},
	}

	runner, err := NewRunner(RunnerOptions{
		Config:   testConfig(),
		Store:    store,
		Provider: provider,
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	require.NoError(t, err)

	res, err := runner.Run(ctx, RunOptions{Date: "2026-12-19"})
	require.NoError(t, err)
	assert.Equal(t, "partial", res.Status)
	require.Len(t, res.Errors, 2)
	assert.Contains(t, res.Errors[0], "topic ia")
	assert.Contains(t, res.Errors[1], "1 synthesized stories have 0 verified sources")
}

func TestRunnerRecordsErrorLogWhenSynthesisFails(t *testing.T) {
	ctx := context.Background()
	store, err := db.Open(":memory:")
	require.NoError(t, err)
	defer store.Close()

	note := "1. Kernel fix."
	provider := &fakeProvider{
		searchByTopic: map[string]*llm.TopicSearchResponse{
			"secu": {
				ModelUsed:  "gemini-4-hydrogen",
				Notes:      note,
				Supports:   []llm.GroundingSupport{{EndIndex: len(note), SourceIndices: []int{0}}},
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

	_, err = runner.Run(ctx, RunOptions{Date: "2026-12-19"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "synthesis pass failed")

	logs, err := store.ListRunLogs(ctx, "tech", 5)
	require.NoError(t, err)
	require.Len(t, logs, 1)
	assert.Equal(t, "error", logs[0].Status)
	assert.Contains(t, logs[0].ErrorText, "temporary synthesis outage")
}

func TestAnnotateNotesWithCitationsUTF8AndEdgeCases(t *testing.T) {
	notes := "1. Été & sécurité : faille critique.\n2. Linux Mint « Adrien » passe sur Wayland."
	line1WithNL := len("1. Été & sécurité : faille critique.\n")
	// Deliberately point 1 byte inside the multi-byte '»' rune to verify UTF-8 boundary snapping.
	guillemetIdx := len("1. Été & sécurité : faille critique.\n2. Linux Mint « Adrien ") + 1

	annotated, count := annotateNotesWithCitations(notes, []llm.GroundingSupport{
		{EndIndex: line1WithNL, SourceIndices: []int{0}},
		// Same EndIndex with overlapping + additional chunk should merge cleanly into [S1][S2].
		{EndIndex: line1WithNL, SourceIndices: []int{0, 1}},
		{EndIndex: guillemetIdx, SourceIndices: []int{2}},
		// Missing EndIndex falls back to Text search.
		{EndIndex: 0, Text: "passe sur Wayland.", SourceIndices: []int{2}},
	}, []int{1, 2, 3})

	assert.Equal(t, 3, count)
	assert.Equal(
		t,
		"1. Été & sécurité : faille critique. [S1][S2]\n2. Linux Mint « Adrien » [S3] passe sur Wayland. [S3]",
		annotated,
	)
}

func TestEnforceTopExclusionsDemotesAndBackfillsDeterministically(t *testing.T) {
	stories := []db.StoryInput{
		{Topic: "secu", Importance: "top", Rank: 1, Title: "Secu Excluded Top"},
		{Topic: "sys", Importance: "standard", Rank: 1, Title: "Sys Standard 1"},
		{Topic: "dev", Importance: "standard", Rank: 2, Title: "Dev Standard 2"},
		{Topic: "ia", Importance: "standard", Rank: 3, Title: "AI Standard 3"},
		{Topic: "secu", Importance: "standard", Rank: 4, Title: "Secu Standard 4"},
		{Topic: "sys", Importance: "brief", Rank: 1, Title: "Sys Brief 1"},
	}

	priorities := map[string]int{"ia": 1, "dev": 2, "sys": 3}
	enforceTopExclusions(stories, map[string]struct{}{"secu": {}}, priorities, 3)

	require.Len(t, stories, 6)
	// Top tier backfilled in topic priority order: ia (priority 1) -> dev (priority 2) -> sys (priority 3),
	// even though sys had an earlier standard rank.
	assert.Equal(t, "top", stories[0].Importance)
	assert.Equal(t, 1, stories[0].Rank)
	assert.Equal(t, "AI Standard 3", stories[0].Title)

	assert.Equal(t, "top", stories[1].Importance)
	assert.Equal(t, 2, stories[1].Rank)
	assert.Equal(t, "Dev Standard 2", stories[1].Title)

	assert.Equal(t, "top", stories[2].Importance)
	assert.Equal(t, 3, stories[2].Rank)
	assert.Equal(t, "Sys Standard 1", stories[2].Title)

	// Standard tier: demoted Secu Excluded Top (rank 1), Secu Standard 4 (rank 2).
	assert.Equal(t, "standard", stories[3].Importance)
	assert.Equal(t, 1, stories[3].Rank)
	assert.Equal(t, "Secu Excluded Top", stories[3].Title)

	assert.Equal(t, "standard", stories[4].Importance)
	assert.Equal(t, 2, stories[4].Rank)
	assert.Equal(t, "Secu Standard 4", stories[4].Title)

	// Brief tier untouched.
	assert.Equal(t, "brief", stories[5].Importance)
	assert.Equal(t, 1, stories[5].Rank)
	assert.Equal(t, "Sys Brief 1", stories[5].Title)
}

func TestRunnerEnforcesExcludeFromTopInSynthesisAndPrompt(t *testing.T) {
	ctx := context.Background()
	store, err := db.Open(":memory:")
	require.NoError(t, err)
	defer store.Close()

	// Deliberately list topics out of priority order (sys, dev, ia, secu) to verify priority sorting.
	cfg, err := config.Parse([]byte(`{
		"default_domain": "tech",
		"llm": {"model": "gemini-4-hydrogen"},
		"pipeline": {"timezone": "UTC", "dedup_lookback_days": 3, "top_stories_count": 2, "max_stories_per_topic": 5},
		"domains": {
			"tech": {
				"name": "Tech Briefing",
				"language": "en",
				"topics": [
					{"id": "sys", "name": "Sys", "description": "Sys", "priority": 3},
					{"id": "dev", "name": "Dev", "description": "Dev", "priority": 2},
					{"id": "ia", "name": "AI", "description": "AI", "priority": 1},
					{"id": "secu", "name": "Security", "description": "Security", "max_stories": 2, "exclude_from_top": true}
				]
			}
		}
	}`))
	require.NoError(t, err)

	provider := &fakeProvider{
		searchByTopic: map[string]*llm.TopicSearchResponse{
			"sys": {
				ModelUsed:  "gemini-4-hydrogen",
				Notes:      "1. Linux 7.1 released.",
				Supports:   []llm.GroundingSupport{{EndIndex: 22, SourceIndices: []int{0}}},
				RawSources: []llm.GroundedSource{{Title: "kernel.example", URI: "https://kernel.example/1"}},
			},
			"dev": {
				ModelUsed:  "gemini-4-hydrogen",
				Notes:      "1. Go 1.28 released.",
				Supports:   []llm.GroundingSupport{{EndIndex: 20, SourceIndices: []int{0}}},
				RawSources: []llm.GroundedSource{{Title: "go.example", URI: "https://go.example/1"}},
			},
			"ia": {
				ModelUsed:  "gemini-4-hydrogen",
				Notes:      "1. AI breakthrough.",
				Supports:   []llm.GroundingSupport{{EndIndex: 19, SourceIndices: []int{0}}},
				RawSources: []llm.GroundedSource{{Title: "ai.example", URI: "https://ai.example/1"}},
			},
			"secu": {
				ModelUsed:  "gemini-4-hydrogen",
				Notes:      "1. Critical CVE.",
				Supports:   []llm.GroundingSupport{{EndIndex: 16, SourceIndices: []int{0}}},
				RawSources: []llm.GroundedSource{{Title: "sec.example", URI: "https://sec.example/1"}},
			},
		},
		// Deliberately violate prompt exclusion by returning secu in "top", and put sys ahead of dev in standard.
		synthResp: &llm.SynthesisResponse{
			ModelUsed: "gemini-4-hydrogen",
			Stories: []llm.SynthesizedStory{
				{SourceIDs: []int{4}, Topic: "secu", Importance: "top", Rank: 1, Title: "Critical CVE", Hook: "H", Summary: "S", WhyItMatters: "W"},
				{SourceIDs: []int{3}, Topic: "ia", Importance: "top", Rank: 2, Title: "AI breakthrough", Hook: "H", Summary: "S", WhyItMatters: "W"},
				{SourceIDs: []int{1}, Topic: "sys", Importance: "standard", Rank: 1, Title: "Linux 7.1 released", Hook: "H", Summary: "S", WhyItMatters: "W"},
				{SourceIDs: []int{2}, Topic: "dev", Importance: "standard", Rank: 2, Title: "Go 1.28 released", Hook: "H", Summary: "S", WhyItMatters: "W"},
			},
		},
	}

	runner, err := NewRunner(RunnerOptions{
		Config:   cfg,
		Store:    store,
		Provider: provider,
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	require.NoError(t, err)

	res, err := runner.Run(ctx, RunOptions{Date: "2026-12-17"})
	require.NoError(t, err)

	require.NotNil(t, provider.seenSynthReq)
	assert.Equal(t, []string{"secu"}, provider.seenSynthReq.ExcludedTopTopicIDs)
	assert.Equal(t, []string{"ia", "dev", "sys"}, provider.seenSynthReq.TopicPriorityOrder)

	require.Len(t, res.Stories, 4)
	assert.Equal(t, "top", res.Stories[0].Importance)
	assert.Equal(t, 1, res.Stories[0].Rank)
	assert.Equal(t, "ia", res.Stories[0].Topic)

	// dev (priority 2) must be promoted ahead of sys (priority 3) even though sys was standard rank 1.
	assert.Equal(t, "top", res.Stories[1].Importance)
	assert.Equal(t, 2, res.Stories[1].Rank)
	assert.Equal(t, "dev", res.Stories[1].Topic)

	assert.Equal(t, "standard", res.Stories[2].Importance)
	assert.Equal(t, 1, res.Stories[2].Rank)
	assert.Equal(t, "secu", res.Stories[2].Topic)

	assert.Equal(t, "standard", res.Stories[3].Importance)
	assert.Equal(t, 2, res.Stories[3].Rank)
	assert.Equal(t, "sys", res.Stories[3].Topic)
}
