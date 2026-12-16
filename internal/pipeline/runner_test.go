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
		"pipeline": {"timezone": "Europe/Paris", "dedup_lookback_days": 3, "top_stories_count": 3},
		"domains": {
			"tech": {
				"name": "Veille Tech",
				"language": "fr",
				"topics": [
					{"id": "ia", "name": "IA", "description": "IA"},
					{"id": "secu", "name": "Sécu", "description": "Sécu"}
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

	parsedRedir, _ := url.Parse(redirectSrv.URL)
	resolver := NewURLResolver(5 * time.Second)
	resolver.redirectHost = parsedRedir.Hostname()

	store, err := db.Open(filepath.Join(t.TempDir(), "news.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	provider := &fakeProvider{
		searchByTopic: map[string]*llm.TopicSearchResponse{
			"ia": {
				ModelUsed: "gemini-4-hydrogen",
				Candidates: []llm.CandidateStory{
					{
						Title:         "Faille dans un agent IA",
						Hook:          "Un agent IA exposé.",
						Summary:       "Détails IA.",
						WhyItMatters:  "Risque sécurité.",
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
						Title:         "Alerte CERT sur l'agent IA",
						Hook:          "Alerte critique.",
						Summary:       "Détails CERT.",
						WhyItMatters:  "Patch urgent.",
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
					Title:        "Faille critique sur un agent IA confirmée par le CERT",
					Hook:         "Un agent IA largement utilisé est ciblé.",
					Summary:      "Fusion des deux sources.",
					WhyItMatters: "Mise à jour immédiate requise.",
					Tags:         []string{"ia", "cve", "cert"},
				},
			},
			Usage: llm.TokenUsage{PromptTokens: 150, CandidateTokens: 150, TotalTokens: 300},
		},
	}

	runner, err := NewRunner(RunnerOptions{
		Config:   testConfig(),
		Profile:  "Profil test",
		Store:    store,
		Provider: provider,
		Resolver: resolver,
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}

	// Dry run should not persist anything.
	dryRes, err := runner.Run(ctx, RunOptions{Date: "2026-12-16", DryRun: true})
	if err != nil {
		t.Fatalf("dry-run failed: %v", err)
	}
	if dryRes.EditionID != 0 || len(dryRes.Stories) != 1 || len(dryRes.Stories[0].Sources) != 2 {
		t.Fatalf("unexpected dry-run result: %+v", dryRes)
	}
	if _, _, err := store.GetEditionByDate(ctx, "tech", "2026-12-16"); err == nil {
		t.Fatal("dry-run must not persist edition")
	}

	// Real run persists edition, merged sources, bonus raw_item, and run_log.
	res, err := runner.Run(ctx, RunOptions{Date: "2026-12-16"})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if res.Status != "ok" || res.RawItemsCount != 3 || res.Usage.TotalTokens != 900 || res.Usage.SearchQueries != 4 {
		t.Fatalf("unexpected RunResult: %+v", res)
	}

	ed, stories, err := store.GetEditionByDate(ctx, "tech", "2026-12-16")
	if err != nil {
		t.Fatalf("GetEditionByDate failed: %v", err)
	}
	if ed.RawCount != 3 || len(stories) != 1 {
		t.Fatalf("unexpected persisted edition/stories: %+v %+v", ed, stories)
	}
	if len(stories[0].Sources) != 2 || len(stories[0].RawItemIDs) != 2 {
		t.Fatalf("expected 2 merged sources and 2 raw_item_ids, got sources=%+v ids=%v", stories[0].Sources, stories[0].RawItemIDs)
	}
	if stories[0].Sources[0].URL != "https://openai.example.com/agent-vuln" {
		t.Fatalf("expected canonicalized URL without utm_source, got %q", stories[0].Sources[0].URL)
	}

	// Day 2 should automatically pass Day 1's story title into RecentTitles.
	provider.seenRecentCnts = nil
	if _, err := runner.Run(ctx, RunOptions{Date: "2026-12-17", DryRun: true}); err != nil {
		t.Fatalf("day 2 run failed: %v", err)
	}
	for _, cnt := range provider.seenRecentCnts {
		if cnt != 1 {
			t.Fatalf("expected 1 recent title on day 2, got %v", provider.seenRecentCnts)
		}
	}
}

func TestRunnerPartialFailureStillSavesRemainingTopics(t *testing.T) {
	ctx := context.Background()
	store, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	provider := &fakeProvider{
		errByTopic: map[string]error{"ia": errors.New("quota spike")},
		searchByTopic: map[string]*llm.TopicSearchResponse{
			"secu": {
				ModelUsed: "gemini-4-hydrogen",
				Candidates: []llm.CandidateStory{{
					Title:         "Patch critique Linux",
					Hook:          "Correctif noyau.",
					Summary:       "Résumé.",
					WhyItMatters:  "Impact prod.",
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
	if err != nil {
		t.Fatal(err)
	}

	res, err := runner.Run(ctx, RunOptions{Date: "2026-12-16"})
	if err != nil {
		t.Fatalf("expected partial success, got err: %v", err)
	}
	if res.Status != "partial" || len(res.Stories) != 1 || res.Stories[0].Importance != "top" {
		t.Fatalf("unexpected partial result: %+v", res)
	}
	logs, err := store.ListRunLogs(ctx, "tech", 5)
	if err != nil || len(logs) != 1 || logs[0].Status != "partial" || logs[0].ErrorText == "" {
		t.Fatalf("expected partial run_log with error text, got %+v err=%v", logs, err)
	}
}
