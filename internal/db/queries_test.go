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
		RawCount:    1,
		Stories: []StoryInput{
			{
				Topic:        "ia",
				Importance:   "top",
				Rank:         1,
				Title:        "Model X release",
				Hook:         "New reasoning model launched.",
				Summary:      "Detailed summary of Model X.",
				WhyItMatters: "Speeds up autonomous agent workflows.",
				Sources:      []Source{{Title: "Anthropic", URL: "https://anthropic.com/news/model-x", Domain: "anthropic.com"}},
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
		RawCount:    2,
		Stories: []StoryInput{
			{
				Topic:        "secu",
				Importance:   "top",
				Rank:         1,
				Title:        "Critical OpenSSH vulnerability",
				Hook:         "Remote code execution possible.",
				Summary:      "A critical RCE flaw affects exposed SSH servers.",
				WhyItMatters: "Patch internet-facing bastions immediately.",
				Sources:      []Source{{Title: "CERT Advisory", URL: "https://cert.ssi.gouv.fr/alerte/CERTFR-2026", Domain: "cert.ssi.gouv.fr"}},
				Tags:         []string{"cve", "ssh"},
			},
			{
				Topic:        "dev",
				Importance:   "standard",
				Rank:         2,
				Title:        "Go 1.27 released",
				Hook:         "New compiler optimizations shipped.",
				Summary:      "Improved compilation speed and ServeMux features.",
				WhyItMatters: "Faster binaries in production.",
				Sources:      []Source{{Title: "Go Blog", URL: "https://go.dev/blog/go127", Domain: "go.dev"}},
				Tags:         []string{"golang", "release"},
			},
			{
				Topic:        "dev",
				Importance:   "brief",
				Rank:         3,
				Title:        "Brief: SQLite WAL tips",
				Hook:         "Quick SQLite tuning note.",
				Summary:      "Enable WAL mode and busy_timeout.",
				WhyItMatters: "Fewer lock errors.",
				Sources:      nil,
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
		RawCount:    1,
		Stories: []StoryInput{
			{
				Topic:        "ia",
				Importance:   "top",
				Rank:         1,
				Title:        "Gemini 4 in production",
				Hook:         "Improved native search grounding.",
				Summary:      "Lower latency with strict JSON response schemas.",
				WhyItMatters: "Reduces automated briefing costs.",
				Sources:      []Source{{Title: "Google Blog", URL: "https://blog.google/gemini-4", Domain: "blog.google"}},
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
	_, err = store.GetStoryByID(ctx, 42)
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

	// Story 3 has empty sources/tags; slices must be non-nil for JSON [].
	brief := mid.Stories[2]
	assert.Equal(t, "2026-12-15", brief.EditionDate)
	assert.NotNil(t, brief.Sources)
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
		FeedbackReason: strPtr("Very useful"),
	}, t2)
	require.NoError(t, err)
	assert.NotNil(t, st.SavedAt)
	require.NotNil(t, st.Feedback)
	assert.Equal(t, "up", *st.Feedback)
	require.NotNil(t, st.FeedbackReason)
	assert.Equal(t, "Very useful", *st.FeedbackReason)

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

	s0After, err := store.GetStoryByID(ctx, s0)
	require.NoError(t, err)
	require.NotNil(t, s0After.ReadAt)
	assert.True(t, s0After.ReadAt.Equal(t1))

	// SetEditionRead(false) clears edition and all stories.
	res, err = store.SetEditionRead(ctx, ed2ID, false, t4.Add(time.Minute))
	require.NoError(t, err)
	assert.Nil(t, res.ReadAt)
	assert.Equal(t, 3, res.UnreadCount)
}

func TestGetStoryByIDAndListStories(t *testing.T) {
	ctx := context.Background()
	store := openMemoryStore(t)
	seedSampleEditions(t, store)

	// Fetch story by ID.
	mid, err := store.GetEditionDetailByDate(ctx, "tech", "2026-12-15")
	require.NoError(t, err)
	story, err := store.GetStoryByID(ctx, mid.Stories[0].ID)
	require.NoError(t, err)
	assert.Equal(t, "2026-12-15", story.EditionDate)
	require.Len(t, story.Sources, 1)
	assert.Equal(t, "cert.ssi.gouv.fr", story.Sources[0].Domain)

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
	assert.Equal(t, "Go 1.27 released", byTag[0].Title)

	// Substring match across sources_json (case-insensitive domain/URL).
	bySource, total, err := store.ListStories(ctx, StoryFilter{Domain: "tech", Query: "ANTHROPIC.COM", Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, bySource, 1)
	assert.Equal(t, "Model X release", bySource[0].Title)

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

	s0After, err := store.GetStoryByID(ctx, s0)
	require.NoError(t, err)
	require.NotNil(t, s0After.DismissedAt)
	assert.True(t, s0After.DismissedAt.Equal(t2))
	assert.Nil(t, s0After.ReadAt)

	s2After, err := store.GetStoryByID(ctx, s2)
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
