package db

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func boolPtr(v bool) *bool    { return &v }
func strPtr(v string) *string { return &v }

func openMemoryStore(t *testing.T) *Store {
	t.Helper()
	store, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func seedSampleEditions(t *testing.T, store *Store) (ed1ID, ed2ID, ed3ID int64) {
	t.Helper()
	ctx := context.Background()

	d1 := time.Date(2026, 12, 14, 6, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 12, 15, 6, 0, 0, 0, time.UTC)
	d3 := time.Date(2026, 12, 16, 6, 0, 0, 0, time.UTC)

	r1, err := store.SaveEdition(ctx, SaveEditionInput{
		Domain:      "tech",
		Date:        "2026-12-14",
		GeneratedAt: d1,
		Status:      "ok",
		ModelUsed:   "gemini-4-hydrogen",
		RawItems: []RawItem{
			{
				Topic:        "ia",
				SourceKind:   "grounding",
				SourceName:   "anthropic.com",
				URL:          "https://anthropic.com/news/model-x",
				CanonicalURL: "https://anthropic.com/news/model-x",
				Title:        "Model X announcement",
				Excerpt:      "New reasoning benchmarks",
				FetchedAt:    d1,
			},
		},
		Stories: []StoryInput{
			{
				Topic:        "ia",
				Importance:   "top",
				Rank:         1,
				Title:        "Sortie de Model X",
				Hook:         "Un nouveau modèle de raisonnement.",
				Summary:      "Résumé détaillé de Model X.",
				WhyItMatters: "Accélère les agents autonomes.",
				Sources:      []Source{{Title: "Anthropic", URL: "https://anthropic.com/news/model-x", Domain: "anthropic.com"}},
				RawURLs:      []string{"https://anthropic.com/news/model-x"},
				Tags:         []string{"llm", "agents"},
			},
		},
	})
	require.NoError(t, err, "seed edition 1")

	r2, err := store.SaveEdition(ctx, SaveEditionInput{
		Domain:      "tech",
		Date:        "2026-12-15",
		GeneratedAt: d2,
		Status:      "ok",
		ModelUsed:   "gemini-4-hydrogen",
		RawItems: []RawItem{
			{
				Topic:        "dev",
				SourceKind:   "grounding",
				SourceName:   "go.dev",
				URL:          "https://go.dev/blog/go127",
				CanonicalURL: "https://go.dev/blog/go127",
				Title:        "Go 1.27 released",
				Excerpt:      "Faster compiler and stdlib improvements",
				FetchedAt:    d2,
			},
			{
				Topic:        "secu",
				SourceKind:   "grounding",
				SourceName:   "cert.ssi.gouv.fr",
				URL:          "https://cert.ssi.gouv.fr/alerte/CERTFR-2026",
				CanonicalURL: "https://cert.ssi.gouv.fr/alerte/CERTFR-2026",
				Title:        "Alerte critique OpenSSH",
				Excerpt:      "Patch immédiat requis",
				FetchedAt:    d2.Add(time.Minute),
			},
		},
		Stories: []StoryInput{
			{
				Topic:        "secu",
				Importance:   "top",
				Rank:         1,
				Title:        "Faille critique OpenSSH",
				Hook:         "Exécution à distance possible.",
				Summary:      "Une vulnérabilité RCE affecte les serveurs exposés.",
				WhyItMatters: "Mettre à jour immédiatement les bastions.",
				Sources:      []Source{{Title: "CERT-FR", URL: "https://cert.ssi.gouv.fr/alerte/CERTFR-2026", Domain: "cert.ssi.gouv.fr"}},
				RawURLs:      []string{"https://cert.ssi.gouv.fr/alerte/CERTFR-2026"},
				Tags:         []string{"cve", "ssh"},
			},
			{
				Topic:        "dev",
				Importance:   "standard",
				Rank:         2,
				Title:        "Go 1.27 disponible",
				Hook:         "Nouvelles optimisations du compilateur.",
				Summary:      "Amélioration des performances et de ServeMux.",
				WhyItMatters: "Binaires plus rapides en production.",
				Sources:      []Source{{Title: "Go Blog", URL: "https://go.dev/blog/go127", Domain: "go.dev"}},
				RawURLs:      []string{"https://go.dev/blog/go127"},
				Tags:         []string{"golang", "release"},
			},
			{
				Topic:        "dev",
				Importance:   "brief",
				Rank:         3,
				Title:        "En bref : SQLite WAL tips",
				Hook:         "Petite astuce SQLite.",
				Summary:      "Utiliser busy_timeout et WAL.",
				WhyItMatters: "Moins de verrous.",
				Sources:      nil,
				RawURLs:      nil,
				Tags:         nil,
			},
		},
	})
	require.NoError(t, err, "seed edition 2")

	r3, err := store.SaveEdition(ctx, SaveEditionInput{
		Domain:      "tech",
		Date:        "2026-12-16",
		GeneratedAt: d3,
		Status:      "partial",
		ModelUsed:   "gemini-4-hydrogen",
		RawItems: []RawItem{
			{
				Topic:        "ia",
				SourceKind:   "grounding",
				SourceName:   "blog.google",
				URL:          "https://blog.google/gemini-4",
				CanonicalURL: "https://blog.google/gemini-4",
				Title:        "Gemini 4 launch",
				Excerpt:      "Grounded search and structured output",
				FetchedAt:    d3,
			},
		},
		Stories: []StoryInput{
			{
				Topic:        "ia",
				Importance:   "top",
				Rank:         1,
				Title:        "Gemini 4 en production",
				Hook:         "Grounding natif amélioré.",
				Summary:      "Latence réduite et schémas JSON stricts.",
				WhyItMatters: "Réduit le coût de la veille automatisée.",
				Sources:      []Source{{Title: "Google Blog", URL: "https://blog.google/gemini-4", Domain: "blog.google"}},
				RawURLs:      []string{"https://blog.google/gemini-4"},
				Tags:         []string{"gemini", "grounding"},
			},
		},
	})
	require.NoError(t, err, "seed edition 3")

	return r1.EditionID, r2.EditionID, r3.EditionID
}

func TestEmptyDatabaseQueries(t *testing.T) {
	ctx := context.Background()
	store := openMemoryStore(t)

	editions, err := store.ListEditions(ctx, "tech", 30)
	require.NoError(t, err)
	require.NotNil(t, editions)
	assert.Empty(t, editions)

	_, err = store.GetLatestEdition(ctx, "tech")
	assert.ErrorIs(t, err, ErrNotFound)
	_, err = store.GetEditionDetailByDate(ctx, "tech", "2026-12-16")
	assert.ErrorIs(t, err, ErrNotFound)
	_, _, err = store.GetStoryByID(ctx, 42)
	assert.ErrorIs(t, err, ErrNotFound)
	_, err = store.SetEditionRead(ctx, 99, true, time.Now())
	assert.ErrorIs(t, err, ErrNotFound)
	_, err = store.UpdateStoryState(ctx, 99, StoryStatePatch{Read: boolPtr(true)}, time.Now())
	assert.ErrorIs(t, err, ErrNotFound)

	stories, total, err := store.ListStories(ctx, StoryFilter{Domain: "tech", Limit: 50})
	require.NoError(t, err)
	assert.Zero(t, total)
	require.NotNil(t, stories)
	assert.Empty(t, stories)

	items, itemTotal, sources, err := store.ListRawItems(ctx, RawItemFilter{Domain: "tech", Limit: 100})
	require.NoError(t, err)
	assert.Zero(t, itemTotal)
	require.NotNil(t, items)
	assert.Empty(t, items)
	require.NotNil(t, sources)
	assert.Empty(t, sources)
}

func TestEditionsNavigationAndCounts(t *testing.T) {
	ctx := context.Background()
	store := openMemoryStore(t)
	seedSampleEditions(t, store)

	editions, err := store.ListEditions(ctx, "tech", 10)
	require.NoError(t, err)
	require.Len(t, editions, 3)
	assert.Equal(t, "2026-12-16", editions[0].Date)
	assert.Equal(t, "2026-12-15", editions[1].Date)
	assert.Equal(t, "2026-12-14", editions[2].Date)
	assert.Equal(t, 3, editions[1].StoryCount)
	assert.Equal(t, 3, editions[1].UnreadCount)

	// Latest edition (2026-12-16): prev=2026-12-15, next=nil.
	latest, err := store.GetLatestEdition(ctx, "tech")
	require.NoError(t, err)
	assert.Equal(t, "2026-12-16", latest.Edition.Date)
	require.NotNil(t, latest.PrevDate)
	assert.Equal(t, "2026-12-15", *latest.PrevDate)
	assert.Nil(t, latest.NextDate)

	// Middle edition (2026-12-15): prev=2026-12-14, next=2026-12-16, 3 stories with non-nil slices.
	mid, err := store.GetEditionDetailByDate(ctx, "tech", "2026-12-15")
	require.NoError(t, err)
	require.NotNil(t, mid.PrevDate)
	assert.Equal(t, "2026-12-14", *mid.PrevDate)
	require.NotNil(t, mid.NextDate)
	assert.Equal(t, "2026-12-16", *mid.NextDate)
	require.Len(t, mid.Stories, 3)
	assert.Equal(t, "top", mid.Stories[0].Importance)
	assert.Equal(t, "standard", mid.Stories[1].Importance)
	assert.Equal(t, "brief", mid.Stories[2].Importance)

	// Story 3 has empty sources/raw_item_ids/tags; slices must be non-nil for JSON [].
	brief := mid.Stories[2]
	assert.Equal(t, "2026-12-15", brief.EditionDate)
	assert.NotNil(t, brief.Sources)
	assert.NotNil(t, brief.RawItemIDs)
	assert.NotNil(t, brief.Tags)
}

func TestSetEditionReadAndStoryStateSync(t *testing.T) {
	ctx := context.Background()
	store := openMemoryStore(t)
	_, ed2ID, _ := seedSampleEditions(t, store)

	mid, err := store.GetEditionDetailByDate(ctx, "tech", "2026-12-15")
	require.NoError(t, err)
	require.Len(t, mid.Stories, 3)
	s0, s1, s2 := mid.Stories[0].ID, mid.Stories[1].ID, mid.Stories[2].ID

	t1 := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	t2 := t1.Add(10 * time.Minute)
	t3 := t2.Add(10 * time.Minute)

	// View story 0 twice: first_viewed_at stays t1, last_viewed_at advances to t2.
	st, err := store.UpdateStoryState(ctx, s0, StoryStatePatch{Viewed: boolPtr(true)}, t1)
	require.NoError(t, err)
	require.NotNil(t, st.FirstViewedAt)
	require.NotNil(t, st.LastViewedAt)
	assert.True(t, st.FirstViewedAt.Equal(t1))
	assert.True(t, st.LastViewedAt.Equal(t1))

	st, err = store.UpdateStoryState(ctx, s0, StoryStatePatch{Viewed: boolPtr(true)}, t2)
	require.NoError(t, err)
	require.NotNil(t, st.FirstViewedAt)
	require.NotNil(t, st.LastViewedAt)
	assert.True(t, st.FirstViewedAt.Equal(t1))
	assert.True(t, st.LastViewedAt.Equal(t2))

	// Mark stories 0, 1, 2 read one by one; edition read_at should only become non-nil after the last one.
	_, err = store.UpdateStoryState(ctx, s0, StoryStatePatch{Read: boolPtr(true)}, t1)
	require.NoError(t, err)
	_, err = store.UpdateStoryState(ctx, s1, StoryStatePatch{Read: boolPtr(true)}, t2)
	require.NoError(t, err)

	mid, err = store.GetEditionDetailByDate(ctx, "tech", "2026-12-15")
	require.NoError(t, err)
	assert.Nil(t, mid.Edition.ReadAt)
	assert.Equal(t, 1, mid.Edition.UnreadCount)

	_, err = store.UpdateStoryState(ctx, s2, StoryStatePatch{Read: boolPtr(true)}, t3)
	require.NoError(t, err)
	mid, err = store.GetEditionDetailByDate(ctx, "tech", "2026-12-15")
	require.NoError(t, err)
	require.NotNil(t, mid.Edition.ReadAt)
	assert.True(t, mid.Edition.ReadAt.Equal(t3))
	assert.Zero(t, mid.Edition.UnreadCount)

	// Unread one story -> parent edition read_at must clear to nil.
	_, err = store.UpdateStoryState(ctx, s1, StoryStatePatch{Read: boolPtr(false)}, t3.Add(time.Minute))
	require.NoError(t, err)
	mid, err = store.GetEditionDetailByDate(ctx, "tech", "2026-12-15")
	require.NoError(t, err)
	assert.Nil(t, mid.Edition.ReadAt)
	assert.Equal(t, 1, mid.Edition.UnreadCount)

	// Feedback & saved transitions.
	st, err = store.UpdateStoryState(ctx, s0, StoryStatePatch{
		Saved:          boolPtr(true),
		Feedback:       strPtr("up"),
		FeedbackReason: strPtr("Très utile"),
	}, t2)
	require.NoError(t, err)
	assert.NotNil(t, st.SavedAt)
	require.NotNil(t, st.Feedback)
	assert.Equal(t, "up", *st.Feedback)
	require.NotNil(t, st.FeedbackReason)
	assert.Equal(t, "Très utile", *st.FeedbackReason)

	// Empty feedback clears both feedback and feedback_reason.
	st, err = store.UpdateStoryState(ctx, s0, StoryStatePatch{
		Saved:    boolPtr(false),
		Feedback: strPtr(""),
	}, t3)
	require.NoError(t, err)
	assert.Nil(t, st.SavedAt)
	assert.Nil(t, st.Feedback)
	assert.Nil(t, st.FeedbackReason)

	// Invalid feedback rejected.
	_, err = store.UpdateStoryState(ctx, s0, StoryStatePatch{Feedback: strPtr("meh")}, t3)
	assert.Error(t, err)

	// SetEditionRead marks all stories read, preserving earlier read_at timestamps on already-read stories.
	t4 := t3.Add(time.Hour)
	res, err := store.SetEditionRead(ctx, ed2ID, true, t4)
	require.NoError(t, err)
	require.NotNil(t, res.ReadAt)
	assert.True(t, res.ReadAt.Equal(t4))
	assert.Zero(t, res.UnreadCount)

	s0After, _, err := store.GetStoryByID(ctx, s0)
	require.NoError(t, err)
	require.NotNil(t, s0After.ReadAt)
	assert.True(t, s0After.ReadAt.Equal(t1))

	// SetEditionRead(false) clears edition and all stories.
	res, err = store.SetEditionRead(ctx, ed2ID, false, t4.Add(time.Minute))
	require.NoError(t, err)
	assert.Nil(t, res.ReadAt)
	assert.Equal(t, 3, res.UnreadCount)
}

func TestGetStoryByIDListStoriesAndListRawItems(t *testing.T) {
	ctx := context.Background()
	store := openMemoryStore(t)
	seedSampleEditions(t, store)

	// Fetch story with linked raw_item.
	mid, err := store.GetEditionDetailByDate(ctx, "tech", "2026-12-15")
	require.NoError(t, err)
	story, rawItems, err := store.GetStoryByID(ctx, mid.Stories[0].ID)
	require.NoError(t, err)
	assert.Equal(t, "2026-12-15", story.EditionDate)
	require.Len(t, rawItems, 1)
	assert.Equal(t, "cert.ssi.gouv.fr", rawItems[0].SourceName)

	// Mark two stories saved/viewed at different times to test ordering.
	t1 := time.Date(2026, 12, 16, 8, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Hour)
	_, err = store.UpdateStoryState(ctx, mid.Stories[0].ID, StoryStatePatch{Saved: boolPtr(true), Read: boolPtr(true)}, t1)
	require.NoError(t, err)
	_, err = store.UpdateStoryState(ctx, mid.Stories[1].ID, StoryStatePatch{Saved: boolPtr(true), Viewed: boolPtr(true)}, t2)
	require.NoError(t, err)

	saved, total, err := store.ListStories(ctx, StoryFilter{Domain: "tech", Saved: true, Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	require.Len(t, saved, 2)
	assert.Equal(t, mid.Stories[1].ID, saved[0].ID, "expected saved ordered by saved_at DESC")
	assert.Equal(t, mid.Stories[0].ID, saved[1].ID)

	viewed, total, err := store.ListStories(ctx, StoryFilter{Domain: "tech", Viewed: true, Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	require.Len(t, viewed, 2)
	assert.Equal(t, mid.Stories[1].ID, viewed[0].ID, "expected most recently viewed story first")

	// Substring match across tags_json (case-insensitive).
	byTag, total, err := store.ListStories(ctx, StoryFilter{Domain: "tech", Query: "GOLANG", Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, byTag, 1)
	assert.Equal(t, "Go 1.27 disponible", byTag[0].Title)

	// Substring match across sources_json (case-insensitive domain/URL).
	bySource, total, err := store.ListStories(ctx, StoryFilter{Domain: "tech", Query: "ANTHROPIC.COM", Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, bySource, 1)
	assert.Equal(t, "Sortie de Model X", bySource[0].Title)

	// Filter by importance and date range (from/to on edition_date).
	byImp, total, err := store.ListStories(ctx, StoryFilter{Domain: "tech", Importance: "brief", Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, byImp, 1)
	assert.Equal(t, "brief", byImp[0].Importance)

	byDateRange, total, err := store.ListStories(ctx, StoryFilter{
		Domain:     "tech",
		Importance: "top",
		From:       "2026-12-15",
		To:         "2026-12-16",
		Limit:      10,
	})
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	require.Len(t, byDateRange, 2)
	assert.Equal(t, "2026-12-16", byDateRange[0].EditionDate)
	assert.Equal(t, "2026-12-15", byDateRange[1].EditionDate)

	// ListRawItems filtering + available_sources.
	items, total, sources, err := store.ListRawItems(ctx, RawItemFilter{
		Domain: "tech",
		From:   "2026-12-15",
		To:     "2026-12-15",
		Limit:  50,
	})
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	assert.Len(t, items, 2)
	// available_sources should include all distinct sources for domain "tech", sorted alphabetically.
	assert.Equal(t, []string{"anthropic.com", "blog.google", "cert.ssi.gouv.fr", "go.dev"}, sources)

	// Filter by source + query.
	filtered, total, _, err := store.ListRawItems(ctx, RawItemFilter{
		Domain: "tech",
		Source: "go.dev",
		Query:  "STDLIB",
		Limit:  50,
	})
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, filtered, 1)
	assert.Equal(t, "go.dev", filtered[0].SourceName)
}

func TestDismissedStateMutualExclusivityEditionSyncAndViewedFilter(t *testing.T) {
	ctx := context.Background()
	store := openMemoryStore(t)
	_, ed2ID, _ := seedSampleEditions(t, store)

	// Confirm migration 002 was applied.
	var ver int
	require.NoError(t, store.DB().QueryRowContext(ctx, `SELECT MAX(version) FROM schema_migrations`).Scan(&ver))
	assert.GreaterOrEqual(t, ver, 2)

	mid, err := store.GetEditionDetailByDate(ctx, "tech", "2026-12-15")
	require.NoError(t, err)
	require.Len(t, mid.Stories, 3)
	s0, s1, s2 := mid.Stories[0].ID, mid.Stories[1].ID, mid.Stories[2].ID

	t1 := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	t2 := t1.Add(5 * time.Minute)
	t3 := t2.Add(5 * time.Minute)
	t4 := t3.Add(5 * time.Minute)
	t5 := t4.Add(5 * time.Minute)

	// Reject read=true AND dismissed=true together.
	_, err = store.UpdateStoryState(ctx, s0, StoryStatePatch{
		Read:      boolPtr(true),
		Dismissed: boolPtr(true),
	}, t1)
	assert.Error(t, err, "expected error when both read=true and dismissed=true")

	// Mark s0 viewed + read, then dismiss -> read_at must clear and dismissed_at be set.
	st, err := store.UpdateStoryState(ctx, s0, StoryStatePatch{Viewed: boolPtr(true), Read: boolPtr(true)}, t1)
	require.NoError(t, err)
	assert.NotNil(t, st.ReadAt)
	assert.Nil(t, st.DismissedAt)

	st, err = store.UpdateStoryState(ctx, s0, StoryStatePatch{Dismissed: boolPtr(true)}, t2)
	require.NoError(t, err)
	require.NotNil(t, st.DismissedAt)
	assert.True(t, st.DismissedAt.Equal(t2))
	assert.Nil(t, st.ReadAt)

	// Mark s1 read, dismiss s2 -> all 3 stories handled => edition read_at set & unread_count == 0.
	_, err = store.UpdateStoryState(ctx, s1, StoryStatePatch{Read: boolPtr(true)}, t2)
	require.NoError(t, err)
	_, err = store.UpdateStoryState(ctx, s2, StoryStatePatch{Dismissed: boolPtr(true)}, t3)
	require.NoError(t, err)

	mid, err = store.GetEditionDetailByDate(ctx, "tech", "2026-12-15")
	require.NoError(t, err)
	assert.Zero(t, mid.Edition.UnreadCount)
	require.NotNil(t, mid.Edition.ReadAt)
	assert.True(t, mid.Edition.ReadAt.Equal(t3))

	edList, err := store.ListEditions(ctx, "tech", 10)
	require.NoError(t, err)
	for _, ed := range edList {
		if ed.ID == ed2ID {
			assert.Zero(t, ed.UnreadCount)
			assert.NotNil(t, ed.ReadAt)
		}
	}

	// ListStories(Viewed: true) must exclude dismissed s0 even though last_viewed_at is set.
	viewed, total, err := store.ListStories(ctx, StoryFilter{Domain: "tech", Viewed: true, Limit: 20})
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, viewed, 1)
	assert.Equal(t, s1, viewed[0].ID)

	// Un-dismiss s2 -> edition read_at clears and unread_count becomes 1.
	st, err = store.UpdateStoryState(ctx, s2, StoryStatePatch{Dismissed: boolPtr(false)}, t4)
	require.NoError(t, err)
	assert.Nil(t, st.DismissedAt)
	assert.Nil(t, st.ReadAt)

	mid, err = store.GetEditionDetailByDate(ctx, "tech", "2026-12-15")
	require.NoError(t, err)
	assert.Equal(t, 1, mid.Edition.UnreadCount)
	assert.Nil(t, mid.Edition.ReadAt)

	// SetEditionRead(true): marks remaining active s2 read while preserving dismissed_at on s0.
	readRes, err := store.SetEditionRead(ctx, ed2ID, true, t4)
	require.NoError(t, err)
	assert.Zero(t, readRes.UnreadCount)
	assert.NotNil(t, readRes.ReadAt)

	s0After, _, err := store.GetStoryByID(ctx, s0)
	require.NoError(t, err)
	require.NotNil(t, s0After.DismissedAt)
	assert.True(t, s0After.DismissedAt.Equal(t2))
	assert.Nil(t, s0After.ReadAt)

	s2After, _, err := store.GetStoryByID(ctx, s2)
	require.NoError(t, err)
	require.NotNil(t, s2After.ReadAt)
	assert.True(t, s2After.ReadAt.Equal(t4))
	assert.Nil(t, s2After.DismissedAt)

	// Mutual exclusivity reverse: read=true on dismissed s0 clears dismissed_at.
	st, err = store.UpdateStoryState(ctx, s0, StoryStatePatch{Read: boolPtr(true)}, t5)
	require.NoError(t, err)
	assert.NotNil(t, st.ReadAt)
	assert.Nil(t, st.DismissedAt)

	// Combined restore {read:false, dismissed:false} works cleanly without duplicate SET clauses.
	st, err = store.UpdateStoryState(ctx, s0, StoryStatePatch{Read: boolPtr(false), Dismissed: boolPtr(false)}, t5)
	require.NoError(t, err)
	assert.Nil(t, st.ReadAt)
	assert.Nil(t, st.DismissedAt)

	// Re-dismiss s0, then SetEditionRead(false) must clear BOTH read_at and dismissed_at on all stories.
	_, err = store.UpdateStoryState(ctx, s0, StoryStatePatch{Dismissed: boolPtr(true)}, t5)
	require.NoError(t, err)
	unreadRes, err := store.SetEditionRead(ctx, ed2ID, false, t5)
	require.NoError(t, err)
	assert.Nil(t, unreadRes.ReadAt)
	assert.Equal(t, 3, unreadRes.UnreadCount)

	mid, err = store.GetEditionDetailByDate(ctx, "tech", "2026-12-15")
	require.NoError(t, err)
	for _, st := range mid.Stories {
		assert.Nil(t, st.ReadAt, "story %d read_at should be cleared", st.ID)
		assert.Nil(t, st.DismissedAt, "story %d dismissed_at should be cleared", st.ID)
	}
}
