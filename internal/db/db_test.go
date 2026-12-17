package db

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStoreSaveEditionIdempotencyAndRecentTitles(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	store, err := Open(dbPath)
	require.NoError(t, err)
	defer store.Close()

	// Verify WAL journal mode is active on disk-backed DB.
	var journalMode string
	require.NoError(t, store.DB().QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&journalMode))
	assert.Equal(t, "wal", journalMode)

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
	require.NoError(t, err)
	assert.Equal(t, 1, res1.StoriesCreated)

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
	require.NoError(t, err)
	assert.Equal(t, res1.EditionID, res1b.EditionID, "expected stable edition ID on rerun")

	ed, stories, err := store.GetEditionByDate(ctx, "tech", "2026-12-15")
	require.NoError(t, err)
	assert.Equal(t, res1.EditionID, ed.ID)
	require.Len(t, stories, 1)
	assert.Equal(t, "Faille critique NemesIIS (v2)", stories[0].Title)
	require.Len(t, stories[0].RawItemIDs, 1)
	assert.Positive(t, stories[0].RawItemIDs[0])

	// Recent titles for next day should include 2026-12-15.
	recent, err := store.RecentStoryTitles(ctx, "tech", "2026-12-16", 3)
	require.NoError(t, err)
	require.Len(t, recent, 1)
	assert.Equal(t, "Faille critique NemesIIS (v2)", recent[0].Title)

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
	require.NoError(t, err)
	assert.Positive(t, logID)

	logs, err := store.ListRunLogs(ctx, "tech", 10)
	require.NoError(t, err)
	require.Len(t, logs, 1)
	assert.Equal(t, 14, logs[0].ItemsFetched)
}
