package db

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreSaveEditionIdempotencyAndRecentTitles(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	store, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer store.Close()

	// Verify WAL journal mode is active on disk-backed DB.
	var journalMode string
	if err := store.DB().QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&journalMode); err != nil {
		t.Fatalf("PRAGMA journal_mode failed: %v", err)
	}
	if journalMode != "wal" {
		t.Fatalf("expected journal_mode=wal, got %q", journalMode)
	}

	now := time.Date(2026, 12, 15, 7, 0, 0, 0, time.UTC)
	res1, err := store.SaveEdition(ctx, SaveEditionInput{
		Domain:      "tech",
		Date:        "2026-12-15",
		GeneratedAt: now,
		Status:      "ok",
		ModelUsed:   "gemini-4-hydrogen",
		RawItems: []RawItem{
			{
				Topic:        "secu",
				SourceKind:   "grounding",
				SourceName:   "aviatrix.ai",
				URL:          "https://aviatrix.ai/nemesiis",
				CanonicalURL: "https://aviatrix.ai/nemesiis",
				Title:        "NemesIIS analysis",
				FetchedAt:    now,
			},
			{
				Topic:        "ia",
				SourceKind:   "grounding",
				SourceName:   "example.org",
				URL:          "https://example.org/unused-source",
				CanonicalURL: "https://example.org/unused-source",
				Title:        "Bonus grounding source",
				FetchedAt:    now,
			},
		},
		Stories: []StoryInput{
			{
				Topic:        "secu",
				Importance:   "top",
				Rank:         1,
				Title:        "Faille critique NemesIIS",
				Hook:         "Un ver exploite IIS.",
				Summary:      "Résumé complet.",
				WhyItMatters: "Patch urgent.",
				Sources:      []Source{{Title: "aviatrix.ai", URL: "https://aviatrix.ai/nemesiis", Domain: "aviatrix.ai"}},
				RawURLs:      []string{"https://aviatrix.ai/nemesiis"},
				Tags:         []string{"cve", "iis"},
			},
		},
	})
	if err != nil {
		t.Fatalf("SaveEdition day 1 failed: %v", err)
	}
	if res1.StoriesCreated != 1 {
		t.Fatalf("expected 1 story created, got %d", res1.StoriesCreated)
	}

	// Re-run for same date must overwrite stories cleanly without duplicating edition.
	res1b, err := store.SaveEdition(ctx, SaveEditionInput{
		Domain:      "tech",
		Date:        "2026-12-15",
		GeneratedAt: now.Add(time.Minute),
		Status:      "ok",
		ModelUsed:   "gemini-4-hydrogen",
		RawItems: []RawItem{
			{
				Topic:        "secu",
				SourceKind:   "grounding",
				SourceName:   "aviatrix.ai",
				URL:          "https://aviatrix.ai/nemesiis",
				CanonicalURL: "https://aviatrix.ai/nemesiis",
				Title:        "NemesIIS analysis updated",
				FetchedAt:    now.Add(time.Minute),
			},
		},
		Stories: []StoryInput{
			{
				Topic:        "secu",
				Importance:   "top",
				Rank:         1,
				Title:        "Faille critique NemesIIS (v2)",
				Hook:         "Un ver exploite IIS.",
				Summary:      "Résumé mis à jour.",
				WhyItMatters: "Patch urgent.",
				Sources:      []Source{{Title: "aviatrix.ai", URL: "https://aviatrix.ai/nemesiis", Domain: "aviatrix.ai"}},
				RawURLs:      []string{"https://aviatrix.ai/nemesiis"},
				Tags:         []string{"cve"},
			},
		},
	})
	if err != nil {
		t.Fatalf("SaveEdition rerun failed: %v", err)
	}
	if res1b.EditionID != res1.EditionID {
		t.Fatalf("expected stable edition ID %d, got %d", res1.EditionID, res1b.EditionID)
	}

	ed, stories, err := store.GetEditionByDate(ctx, "tech", "2026-12-15")
	if err != nil {
		t.Fatalf("GetEditionByDate failed: %v", err)
	}
	if ed.ID != res1.EditionID || len(stories) != 1 || stories[0].Title != "Faille critique NemesIIS (v2)" {
		t.Fatalf("unexpected edition/stories after rerun: %+v %+v", ed, stories)
	}
	if len(stories[0].RawItemIDs) != 1 || stories[0].RawItemIDs[0] <= 0 {
		t.Fatalf("expected story to link 1 raw_item_id, got %v", stories[0].RawItemIDs)
	}

	// Recent titles for next day should include 2026-12-15.
	recent, err := store.RecentStoryTitles(ctx, "tech", "2026-12-16", 3)
	if err != nil {
		t.Fatalf("RecentStoryTitles failed: %v", err)
	}
	if len(recent) != 1 || recent[0].Title != "Faille critique NemesIIS (v2)" {
		t.Fatalf("unexpected recent titles: %+v", recent)
	}

	// Run log round-trip.
	logID, err := store.InsertRunLog(ctx, RunLog{
		Domain:         "tech",
		StartedAt:      now,
		FinishedAt:     now.Add(15 * time.Second),
		Status:         "ok",
		ItemsFetched:   14,
		StoriesCreated: 1,
		ModelUsed:      "gemini-4-hydrogen",
		TokenUsageJSON: `{"total_tokens":3200}`,
	})
	if err != nil || logID <= 0 {
		t.Fatalf("InsertRunLog failed: id=%d err=%v", logID, err)
	}
	logs, err := store.ListRunLogs(ctx, "tech", 10)
	if err != nil || len(logs) != 1 || logs[0].ItemsFetched != 14 {
		t.Fatalf("ListRunLogs failed: logs=%+v err=%v", logs, err)
	}
}
