package db

import (
	"context"
	"errors"
	"testing"
	"time"
)

func boolPtr(v bool) *bool       { return &v }
func strPtr(v string) *string    { return &v }
func openMemoryStore(t *testing.T) *Store {
	t.Helper()
	store, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open(:memory:) failed: %v", err)
	}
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
	if err != nil {
		t.Fatalf("seed edition 1 failed: %v", err)
	}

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
	if err != nil {
		t.Fatalf("seed edition 2 failed: %v", err)
	}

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
	if err != nil {
		t.Fatalf("seed edition 3 failed: %v", err)
	}

	return r1.EditionID, r2.EditionID, r3.EditionID
}

func TestEmptyDatabaseQueries(t *testing.T) {
	ctx := context.Background()
	store := openMemoryStore(t)

	editions, err := store.ListEditions(ctx, "tech", 30)
	if err != nil {
		t.Fatalf("ListEditions empty failed: %v", err)
	}
	if editions == nil || len(editions) != 0 {
		t.Fatalf("expected non-nil empty editions slice, got %#v", editions)
	}

	if _, err := store.GetLatestEdition(ctx, "tech"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for latest edition on empty DB, got %v", err)
	}
	if _, err := store.GetEditionDetailByDate(ctx, "tech", "2026-12-16"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for edition by date, got %v", err)
	}
	if _, _, err := store.GetStoryByID(ctx, 42); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for story by ID, got %v", err)
	}
	if _, err := store.SetEditionRead(ctx, 99, true, time.Now()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for SetEditionRead, got %v", err)
	}
	if _, err := store.UpdateStoryState(ctx, 99, StoryStatePatch{Read: boolPtr(true)}, time.Now()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for UpdateStoryState, got %v", err)
	}

	stories, total, err := store.ListStories(ctx, StoryFilter{Domain: "tech", Limit: 50})
	if err != nil || total != 0 || stories == nil || len(stories) != 0 {
		t.Fatalf("unexpected ListStories empty result: stories=%#v total=%d err=%v", stories, total, err)
	}

	items, itemTotal, sources, err := store.ListRawItems(ctx, RawItemFilter{Domain: "tech", Limit: 100})
	if err != nil || itemTotal != 0 || items == nil || len(items) != 0 || sources == nil || len(sources) != 0 {
		t.Fatalf("unexpected ListRawItems empty result: items=%#v total=%d sources=%#v err=%v", items, itemTotal, sources, err)
	}
}

func TestEditionsNavigationAndCounts(t *testing.T) {
	ctx := context.Background()
	store := openMemoryStore(t)
	seedSampleEditions(t, store)

	editions, err := store.ListEditions(ctx, "tech", 10)
	if err != nil {
		t.Fatalf("ListEditions failed: %v", err)
	}
	if len(editions) != 3 {
		t.Fatalf("expected 3 editions, got %d", len(editions))
	}
	if editions[0].Date != "2026-12-16" || editions[1].Date != "2026-12-15" || editions[2].Date != "2026-12-14" {
		t.Fatalf("unexpected edition ordering: %+v", editions)
	}
	if editions[1].StoryCount != 3 || editions[1].UnreadCount != 3 {
		t.Fatalf("expected edition 2026-12-15 counts 3/3, got %d/%d", editions[1].StoryCount, editions[1].UnreadCount)
	}

	// Latest edition (2026-12-16): prev=2026-12-15, next=nil.
	latest, err := store.GetLatestEdition(ctx, "tech")
	if err != nil {
		t.Fatalf("GetLatestEdition failed: %v", err)
	}
	if latest.Edition.Date != "2026-12-16" {
		t.Fatalf("expected latest date 2026-12-16, got %s", latest.Edition.Date)
	}
	if latest.PrevDate == nil || *latest.PrevDate != "2026-12-15" || latest.NextDate != nil {
		t.Fatalf("unexpected latest prev/next: prev=%v next=%v", latest.PrevDate, latest.NextDate)
	}

	// Middle edition (2026-12-15): prev=2026-12-14, next=2026-12-16, 3 stories with non-nil slices.
	mid, err := store.GetEditionDetailByDate(ctx, "tech", "2026-12-15")
	if err != nil {
		t.Fatalf("GetEditionDetailByDate failed: %v", err)
	}
	if mid.PrevDate == nil || *mid.PrevDate != "2026-12-14" {
		t.Fatalf("expected prev_date=2026-12-14, got %v", mid.PrevDate)
	}
	if mid.NextDate == nil || *mid.NextDate != "2026-12-16" {
		t.Fatalf("expected next_date=2026-12-16, got %v", mid.NextDate)
	}
	if len(mid.Stories) != 3 {
		t.Fatalf("expected 3 stories, got %d", len(mid.Stories))
	}
	if mid.Stories[0].Importance != "top" || mid.Stories[1].Importance != "standard" || mid.Stories[2].Importance != "brief" {
		t.Fatalf("unexpected story importance order: %+v", mid.Stories)
	}
	// Story 3 has empty sources/raw_item_ids/tags; slices must be non-nil for JSON [].
	brief := mid.Stories[2]
	if brief.EditionDate != "2026-12-15" {
		t.Fatalf("expected edition_date 2026-12-15, got %q", brief.EditionDate)
	}
	if brief.Sources == nil || brief.RawItemIDs == nil || brief.Tags == nil {
		t.Fatalf("expected non-nil empty slices on story, got sources=%#v rawIDs=%#v tags=%#v",
			brief.Sources, brief.RawItemIDs, brief.Tags)
	}
}

func TestSetEditionReadAndStoryStateSync(t *testing.T) {
	ctx := context.Background()
	store := openMemoryStore(t)
	_, ed2ID, _ := seedSampleEditions(t, store)

	mid, err := store.GetEditionDetailByDate(ctx, "tech", "2026-12-15")
	if err != nil {
		t.Fatalf("GetEditionDetailByDate failed: %v", err)
	}
	s0, s1, s2 := mid.Stories[0].ID, mid.Stories[1].ID, mid.Stories[2].ID

	t1 := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	t2 := t1.Add(10 * time.Minute)
	t3 := t2.Add(10 * time.Minute)

	// View story 0 twice: first_viewed_at stays t1, last_viewed_at advances to t2.
	st, err := store.UpdateStoryState(ctx, s0, StoryStatePatch{Viewed: boolPtr(true)}, t1)
	if err != nil {
		t.Fatalf("UpdateStoryState view 1 failed: %v", err)
	}
	if st.FirstViewedAt == nil || !st.FirstViewedAt.Equal(t1) || st.LastViewedAt == nil || !st.LastViewedAt.Equal(t1) {
		t.Fatalf("unexpected view timestamps after 1st view: %+v", st)
	}
	st, err = store.UpdateStoryState(ctx, s0, StoryStatePatch{Viewed: boolPtr(true)}, t2)
	if err != nil {
		t.Fatalf("UpdateStoryState view 2 failed: %v", err)
	}
	if !st.FirstViewedAt.Equal(t1) || !st.LastViewedAt.Equal(t2) {
		t.Fatalf("expected first=%v last=%v, got first=%v last=%v", t1, t2, st.FirstViewedAt, st.LastViewedAt)
	}

	// Mark stories 0, 1, 2 read one by one; edition read_at should only become non-nil after the last one.
	if _, err := store.UpdateStoryState(ctx, s0, StoryStatePatch{Read: boolPtr(true)}, t1); err != nil {
		t.Fatalf("mark s0 read failed: %v", err)
	}
	if _, err := store.UpdateStoryState(ctx, s1, StoryStatePatch{Read: boolPtr(true)}, t2); err != nil {
		t.Fatalf("mark s1 read failed: %v", err)
	}
	mid, _ = store.GetEditionDetailByDate(ctx, "tech", "2026-12-15")
	if mid.Edition.ReadAt != nil || mid.Edition.UnreadCount != 1 {
		t.Fatalf("expected edition still unread with unread_count=1, got read_at=%v unread=%d", mid.Edition.ReadAt, mid.Edition.UnreadCount)
	}

	if _, err := store.UpdateStoryState(ctx, s2, StoryStatePatch{Read: boolPtr(true)}, t3); err != nil {
		t.Fatalf("mark s2 read failed: %v", err)
	}
	mid, _ = store.GetEditionDetailByDate(ctx, "tech", "2026-12-15")
	if mid.Edition.ReadAt == nil || !mid.Edition.ReadAt.Equal(t3) || mid.Edition.UnreadCount != 0 {
		t.Fatalf("expected edition synced to read_at=%v unread=0, got read_at=%v unread=%d", t3, mid.Edition.ReadAt, mid.Edition.UnreadCount)
	}

	// Unread one story -> parent edition read_at must clear to nil.
	if _, err := store.UpdateStoryState(ctx, s1, StoryStatePatch{Read: boolPtr(false)}, t3.Add(time.Minute)); err != nil {
		t.Fatalf("unread s1 failed: %v", err)
	}
	mid, _ = store.GetEditionDetailByDate(ctx, "tech", "2026-12-15")
	if mid.Edition.ReadAt != nil || mid.Edition.UnreadCount != 1 {
		t.Fatalf("expected edition read_at cleared and unread=1, got read_at=%v unread=%d", mid.Edition.ReadAt, mid.Edition.UnreadCount)
	}

	// Feedback & saved transitions.
	st, err = store.UpdateStoryState(ctx, s0, StoryStatePatch{
		Saved:          boolPtr(true),
		Feedback:       strPtr("up"),
		FeedbackReason: strPtr("Très utile"),
	}, t2)
	if err != nil {
		t.Fatalf("save + feedback failed: %v", err)
	}
	if st.SavedAt == nil || st.Feedback == nil || *st.Feedback != "up" || st.FeedbackReason == nil || *st.FeedbackReason != "Très utile" {
		t.Fatalf("unexpected saved/feedback state: %+v", st)
	}

	// Empty feedback clears both feedback and feedback_reason.
	st, err = store.UpdateStoryState(ctx, s0, StoryStatePatch{
		Saved:    boolPtr(false),
		Feedback: strPtr(""),
	}, t3)
	if err != nil {
		t.Fatalf("clear saved + feedback failed: %v", err)
	}
	if st.SavedAt != nil || st.Feedback != nil || st.FeedbackReason != nil {
		t.Fatalf("expected saved/feedback cleared, got %+v", st)
	}

	// Invalid feedback rejected.
	if _, err := store.UpdateStoryState(ctx, s0, StoryStatePatch{Feedback: strPtr("meh")}, t3); err == nil {
		t.Fatalf("expected error for invalid feedback")
	}

	// SetEditionRead marks all stories read, preserving earlier read_at timestamps on already-read stories.
	t4 := t3.Add(time.Hour)
	res, err := store.SetEditionRead(ctx, ed2ID, true, t4)
	if err != nil {
		t.Fatalf("SetEditionRead(true) failed: %v", err)
	}
	if res.ReadAt == nil || !res.ReadAt.Equal(t4) || res.UnreadCount != 0 {
		t.Fatalf("unexpected SetEditionRead(true) result: %+v", res)
	}
	s0After, _, _ := store.GetStoryByID(ctx, s0)
	if s0After.ReadAt == nil || !s0After.ReadAt.Equal(t1) {
		t.Fatalf("expected s0 read_at preserved at %v, got %v", t1, s0After.ReadAt)
	}

	// SetEditionRead(false) clears edition and all stories.
	res, err = store.SetEditionRead(ctx, ed2ID, false, t4.Add(time.Minute))
	if err != nil {
		t.Fatalf("SetEditionRead(false) failed: %v", err)
	}
	if res.ReadAt != nil || res.UnreadCount != 3 {
		t.Fatalf("unexpected SetEditionRead(false) result: %+v", res)
	}
}

func TestGetStoryByIDListStoriesAndListRawItems(t *testing.T) {
	ctx := context.Background()
	store := openMemoryStore(t)
	seedSampleEditions(t, store)

	// Fetch story with linked raw_item.
	mid, _ := store.GetEditionDetailByDate(ctx, "tech", "2026-12-15")
	story, rawItems, err := store.GetStoryByID(ctx, mid.Stories[0].ID)
	if err != nil {
		t.Fatalf("GetStoryByID failed: %v", err)
	}
	if story.EditionDate != "2026-12-15" || len(rawItems) != 1 || rawItems[0].SourceName != "cert.ssi.gouv.fr" {
		t.Fatalf("unexpected GetStoryByID result: story=%+v rawItems=%+v", story, rawItems)
	}

	// Mark two stories saved/viewed at different times to test ordering.
	t1 := time.Date(2026, 12, 16, 8, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Hour)
	_, _ = store.UpdateStoryState(ctx, mid.Stories[0].ID, StoryStatePatch{Saved: boolPtr(true), Read: boolPtr(true)}, t1)
	_, _ = store.UpdateStoryState(ctx, mid.Stories[1].ID, StoryStatePatch{Saved: boolPtr(true), Viewed: boolPtr(true)}, t2)

	saved, total, err := store.ListStories(ctx, StoryFilter{Domain: "tech", Saved: true, Limit: 10})
	if err != nil || total != 2 || len(saved) != 2 {
		t.Fatalf("ListStories(saved) unexpected: len=%d total=%d err=%v", len(saved), total, err)
	}
	if saved[0].ID != mid.Stories[1].ID || saved[1].ID != mid.Stories[0].ID {
		t.Fatalf("expected saved ordered by saved_at DESC, got [%d, %d]", saved[0].ID, saved[1].ID)
	}

	viewed, total, err := store.ListStories(ctx, StoryFilter{Domain: "tech", Viewed: true, Limit: 10})
	if err != nil || total != 2 || len(viewed) != 2 {
		t.Fatalf("ListStories(viewed) unexpected: len=%d total=%d err=%v", len(viewed), total, err)
	}
	if viewed[0].ID != mid.Stories[1].ID {
		t.Fatalf("expected most recently viewed story first, got %d", viewed[0].ID)
	}

	// Substring match across tags_json (case-insensitive).
	byTag, total, err := store.ListStories(ctx, StoryFilter{Domain: "tech", Query: "GOLANG", Limit: 10})
	if err != nil || total != 1 || len(byTag) != 1 || byTag[0].Title != "Go 1.27 disponible" {
		t.Fatalf("ListStories(q=GOLANG) unexpected: %+v total=%d err=%v", byTag, total, err)
	}

	// Substring match across sources_json (case-insensitive domain/URL).
	bySource, total, err := store.ListStories(ctx, StoryFilter{Domain: "tech", Query: "ANTHROPIC.COM", Limit: 10})
	if err != nil || total != 1 || len(bySource) != 1 || bySource[0].Title != "Sortie de Model X" {
		t.Fatalf("ListStories(q=ANTHROPIC.COM) unexpected: %+v total=%d err=%v", bySource, total, err)
	}

	// Filter by importance and date range (from/to on edition_date).
	byImp, total, err := store.ListStories(ctx, StoryFilter{Domain: "tech", Importance: "brief", Limit: 10})
	if err != nil || total != 1 || len(byImp) != 1 || byImp[0].Importance != "brief" {
		t.Fatalf("ListStories(importance=brief) unexpected: %+v total=%d err=%v", byImp, total, err)
	}
	byDateRange, total, err := store.ListStories(ctx, StoryFilter{
		Domain:     "tech",
		Importance: "top",
		From:       "2026-12-15",
		To:         "2026-12-16",
		Limit:      10,
	})
	if err != nil || total != 2 || len(byDateRange) != 2 {
		t.Fatalf("ListStories(top+from/to) unexpected: len=%d total=%d err=%v", len(byDateRange), total, err)
	}
	if byDateRange[0].EditionDate != "2026-12-16" || byDateRange[1].EditionDate != "2026-12-15" {
		t.Fatalf("unexpected date ordering for filtered top stories: %+v", byDateRange)
	}

	// ListRawItems filtering + available_sources.
	items, total, sources, err := store.ListRawItems(ctx, RawItemFilter{
		Domain: "tech",
		From:   "2026-12-15",
		To:     "2026-12-15",
		Limit:  50,
	})
	if err != nil {
		t.Fatalf("ListRawItems failed: %v", err)
	}
	if total != 2 || len(items) != 2 {
		t.Fatalf("expected 2 raw items on 2026-12-15, got len=%d total=%d", len(items), total)
	}
	// available_sources should include all distinct sources for domain "tech", sorted alphabetically.
	wantSources := []string{"anthropic.com", "blog.google", "cert.ssi.gouv.fr", "go.dev"}
	if len(sources) != len(wantSources) {
		t.Fatalf("expected sources %v, got %v", wantSources, sources)
	}
	for i, w := range wantSources {
		if sources[i] != w {
			t.Fatalf("expected sources[%d]=%q, got %q", i, w, sources[i])
		}
	}

	// Filter by source + query.
	filtered, total, _, err := store.ListRawItems(ctx, RawItemFilter{
		Domain: "tech",
		Source: "go.dev",
		Query:  "STDLIB",
		Limit:  50,
	})
	if err != nil || total != 1 || len(filtered) != 1 || filtered[0].SourceName != "go.dev" {
		t.Fatalf("ListRawItems(source+q) unexpected: %+v total=%d err=%v", filtered, total, err)
	}
}

func TestDismissedStateMutualExclusivityEditionSyncAndViewedFilter(t *testing.T) {
	ctx := context.Background()
	store := openMemoryStore(t)
	_, ed2ID, _ := seedSampleEditions(t, store)

	// Confirm migration 002 was applied.
	var ver int
	if err := store.DB().QueryRowContext(ctx, `SELECT MAX(version) FROM schema_migrations`).Scan(&ver); err != nil {
		t.Fatalf("query schema_migrations failed: %v", err)
	}
	if ver < 2 {
		t.Fatalf("expected schema migration version >= 2, got %d", ver)
	}

	mid, err := store.GetEditionDetailByDate(ctx, "tech", "2026-12-15")
	if err != nil {
		t.Fatalf("GetEditionDetailByDate failed: %v", err)
	}
	s0, s1, s2 := mid.Stories[0].ID, mid.Stories[1].ID, mid.Stories[2].ID

	t1 := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	t2 := t1.Add(5 * time.Minute)
	t3 := t2.Add(5 * time.Minute)
	t4 := t3.Add(5 * time.Minute)
	t5 := t4.Add(5 * time.Minute)

	// Reject read=true AND dismissed=true together.
	if _, err := store.UpdateStoryState(ctx, s0, StoryStatePatch{
		Read:      boolPtr(true),
		Dismissed: boolPtr(true),
	}, t1); err == nil {
		t.Fatalf("expected error when both read=true and dismissed=true")
	}

	// Mark s0 viewed + read, then dismiss -> read_at must clear and dismissed_at be set.
	st, err := store.UpdateStoryState(ctx, s0, StoryStatePatch{Viewed: boolPtr(true), Read: boolPtr(true)}, t1)
	if err != nil || st.ReadAt == nil || st.DismissedAt != nil {
		t.Fatalf("unexpected s0 after read: st=%+v err=%v", st, err)
	}
	st, err = store.UpdateStoryState(ctx, s0, StoryStatePatch{Dismissed: boolPtr(true)}, t2)
	if err != nil || st.DismissedAt == nil || !st.DismissedAt.Equal(t2) || st.ReadAt != nil {
		t.Fatalf("expected s0 dismissed_at=%v and read_at=nil, got %+v err=%v", t2, st, err)
	}

	// Mark s1 read, dismiss s2 -> all 3 stories handled => edition read_at set & unread_count == 0.
	if _, err := store.UpdateStoryState(ctx, s1, StoryStatePatch{Read: boolPtr(true)}, t2); err != nil {
		t.Fatalf("mark s1 read failed: %v", err)
	}
	if _, err := store.UpdateStoryState(ctx, s2, StoryStatePatch{Dismissed: boolPtr(true)}, t3); err != nil {
		t.Fatalf("dismiss s2 failed: %v", err)
	}

	mid, _ = store.GetEditionDetailByDate(ctx, "tech", "2026-12-15")
	if mid.Edition.UnreadCount != 0 || mid.Edition.ReadAt == nil || !mid.Edition.ReadAt.Equal(t3) {
		t.Fatalf("expected edition read_at=%v unread=0 when all stories read/dismissed, got %+v", t3, mid.Edition)
	}
	edList, err := store.ListEditions(ctx, "tech", 10)
	if err != nil {
		t.Fatalf("ListEditions failed: %v", err)
	}
	for _, ed := range edList {
		if ed.ID == ed2ID && (ed.UnreadCount != 0 || ed.ReadAt == nil) {
			t.Fatalf("expected ListEditions unread=0 read_at!=nil for ed2, got %+v", ed)
		}
	}

	// ListStories(Viewed: true) must exclude dismissed s0 even though last_viewed_at is set.
	viewed, total, err := store.ListStories(ctx, StoryFilter{Domain: "tech", Viewed: true, Limit: 20})
	if err != nil || total != 1 || len(viewed) != 1 || viewed[0].ID != s1 {
		t.Fatalf("expected only non-dismissed read story s1 in viewed list, got %+v total=%d err=%v", viewed, total, err)
	}

	// Un-dismiss s2 -> edition read_at clears and unread_count becomes 1.
	st, err = store.UpdateStoryState(ctx, s2, StoryStatePatch{Dismissed: boolPtr(false)}, t4)
	if err != nil || st.DismissedAt != nil || st.ReadAt != nil {
		t.Fatalf("expected s2 active after un-dismiss, got %+v err=%v", st, err)
	}
	mid, _ = store.GetEditionDetailByDate(ctx, "tech", "2026-12-15")
	if mid.Edition.UnreadCount != 1 || mid.Edition.ReadAt != nil {
		t.Fatalf("expected edition read_at=nil unread=1 after un-dismissing s2, got %+v", mid.Edition)
	}

	// SetEditionRead(true): marks remaining active s2 read while preserving dismissed_at on s0.
	readRes, err := store.SetEditionRead(ctx, ed2ID, true, t4)
	if err != nil || readRes.UnreadCount != 0 || readRes.ReadAt == nil {
		t.Fatalf("SetEditionRead(true) failed: res=%+v err=%v", readRes, err)
	}
	s0After, _, _ := store.GetStoryByID(ctx, s0)
	if s0After.DismissedAt == nil || !s0After.DismissedAt.Equal(t2) || s0After.ReadAt != nil {
		t.Fatalf("expected s0 dismissed_at preserved and read_at nil after SetEditionRead(true), got %+v", s0After)
	}
	s2After, _, _ := store.GetStoryByID(ctx, s2)
	if s2After.ReadAt == nil || !s2After.ReadAt.Equal(t4) || s2After.DismissedAt != nil {
		t.Fatalf("expected s2 marked read at %v, got %+v", t4, s2After)
	}

	// Mutual exclusivity reverse: read=true on dismissed s0 clears dismissed_at.
	st, err = store.UpdateStoryState(ctx, s0, StoryStatePatch{Read: boolPtr(true)}, t5)
	if err != nil || st.ReadAt == nil || st.DismissedAt != nil {
		t.Fatalf("expected read=true to clear dismissed_at on s0, got %+v err=%v", st, err)
	}

	// Combined restore {read:false, dismissed:false} works cleanly without duplicate SET clauses.
	st, err = store.UpdateStoryState(ctx, s0, StoryStatePatch{Read: boolPtr(false), Dismissed: boolPtr(false)}, t5)
	if err != nil || st.ReadAt != nil || st.DismissedAt != nil {
		t.Fatalf("expected combined restore to clear both timestamps, got %+v err=%v", st, err)
	}

	// Re-dismiss s0, then SetEditionRead(false) must clear BOTH read_at and dismissed_at on all stories.
	_, _ = store.UpdateStoryState(ctx, s0, StoryStatePatch{Dismissed: boolPtr(true)}, t5)
	unreadRes, err := store.SetEditionRead(ctx, ed2ID, false, t5)
	if err != nil || unreadRes.ReadAt != nil || unreadRes.UnreadCount != 3 {
		t.Fatalf("SetEditionRead(false) unexpected: res=%+v err=%v", unreadRes, err)
	}
	mid, _ = store.GetEditionDetailByDate(ctx, "tech", "2026-12-15")
	for _, st := range mid.Stories {
		if st.ReadAt != nil || st.DismissedAt != nil {
			t.Fatalf("expected story %d active after SetEditionRead(false), got read_at=%v dismissed_at=%v",
				st.ID, st.ReadAt, st.DismissedAt)
		}
	}
}
