package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"newswatcher/internal/config"
	"newswatcher/internal/db"
)

func testConfig() *config.Config {
	return &config.Config{
		DefaultDomain: "tech",
		LLM: config.LLMConfig{
			Provider: "gemini",
			Model:    "gemini-4-hydrogen",
		},
		Pipeline: config.PipelineConfig{
			Timezone: "Europe/Paris",
		},
		Server: config.ServerConfig{
			ListenAddr: "127.0.0.1:8080",
		},
		Domains: map[string]config.DomainConfig{
			"tech": {
				Name:     "Veille Tech",
				Language: "fr",
				Topics: []config.TopicConfig{
					{ID: "ia", Name: "Intelligence artificielle", Description: "IA"},
					{ID: "dev", Name: "Développement informatique", Description: "Dev"},
					{ID: "secu", Name: "Sécurité informatique", Description: "Sécu"},
				},
			},
			"alpha": {
				Name:     "Alpha Watch",
				Language: "", // verify fallback to "fr"
				Topics: []config.TopicConfig{
					{ID: "core", Name: "Core", Description: "Core news"},
				},
			},
		},
	}
}

func newTestServer(t *testing.T, staticFS fs.FS, now time.Time) (*Server, *db.Store, *time.Time) {
	t.Helper()
	store, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open(:memory:) failed: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	curNow := now
	srv, err := New(Options{
		Config:   testConfig(),
		Store:    store,
		StaticFS: staticFS,
		NowFunc:  func() time.Time { return curNow },
	})
	if err != nil {
		t.Fatalf("server.New failed: %v", err)
	}
	return srv, store, &curNow
}

func doReq(t *testing.T, h http.Handler, method, target string, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reqBody *bytes.Reader
	if body != "" {
		reqBody = bytes.NewReader([]byte(body))
	} else {
		reqBody = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, target, reqBody)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func assertJSONContentType(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	ct := rec.Header().Get("Content-Type")
	if ct != "application/json; charset=utf-8" {
		t.Fatalf("expected Content-Type application/json; charset=utf-8, got %q (body=%s)", ct, rec.Body.String())
	}
}

func seedTestData(t *testing.T, store *db.Store) (ed1ID, ed2ID int64) {
	t.Helper()
	ctx := context.Background()

	t1 := time.Date(2026, 12, 15, 6, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 12, 16, 6, 0, 0, 0, time.UTC)

	r1, err := store.SaveEdition(ctx, db.SaveEditionInput{
		Domain:      "tech",
		Date:        "2026-12-15",
		GeneratedAt: t1,
		Status:      "ok",
		ModelUsed:   "gemini-4-hydrogen",
		RawItems: []db.RawItem{
			{
				Topic:        "dev",
				SourceKind:   "grounding",
				SourceName:   "go.dev",
				URL:          "https://go.dev/blog/1.27",
				CanonicalURL: "https://go.dev/blog/1.27",
				Title:        "Go 1.27 release notes",
				Excerpt:      "Standard library improvements",
				FetchedAt:    t1,
			},
		},
		Stories: []db.StoryInput{
			{
				Topic:        "dev",
				Importance:   "top",
				Rank:         1,
				Title:        "Go 1.27 est sorti",
				Hook:         "Améliorations stdlib.",
				Summary:      "Résumé Go 1.27.",
				WhyItMatters: "Plus rapide.",
				Sources:      []db.Source{{Title: "Go Blog", URL: "https://go.dev/blog/1.27", Domain: "go.dev"}},
				RawURLs:      []string{"https://go.dev/blog/1.27"},
				Tags:         []string{"go"},
			},
		},
	})
	if err != nil {
		t.Fatalf("seed edition 1 failed: %v", err)
	}

	r2, err := store.SaveEdition(ctx, db.SaveEditionInput{
		Domain:      "tech",
		Date:        "2026-12-16",
		GeneratedAt: t2,
		Status:      "ok",
		ModelUsed:   "gemini-4-hydrogen",
		RawItems: []db.RawItem{
			{
				Topic:        "ia",
				SourceKind:   "grounding",
				SourceName:   "blog.google",
				URL:          "https://blog.google/gemini",
				CanonicalURL: "https://blog.google/gemini",
				Title:        "Gemini 4 announcement",
				Excerpt:      "Structured outputs with search grounding",
				FetchedAt:    t2,
			},
			{
				Topic:        "secu",
				SourceKind:   "grounding",
				SourceName:   "cert.ssi.gouv.fr",
				URL:          "https://cert.ssi.gouv.fr/cve-2026",
				CanonicalURL: "https://cert.ssi.gouv.fr/cve-2026",
				Title:        "Alerte CVE-2026-0001",
				Excerpt:      "Patch critique",
				FetchedAt:    t2.Add(time.Minute),
			},
		},
		Stories: []db.StoryInput{
			{
				Topic:        "ia",
				Importance:   "top",
				Rank:         1,
				Title:        "Gemini 4 arrive",
				Hook:         "Grounding + JSON strict.",
				Summary:      "Synthèse Gemini 4.",
				WhyItMatters: "Veille fiable.",
				Sources:      []db.Source{{Title: "Google Blog", URL: "https://blog.google/gemini", Domain: "blog.google"}},
				RawURLs:      []string{"https://blog.google/gemini"},
				Tags:         []string{"gemini", "ai"},
			},
			{
				Topic:        "secu",
				Importance:   "top",
				Rank:         2,
				Title:        "CVE critique sans source",
				Hook:         "Alerte importante.",
				Summary:      "Détails de l'alerte.",
				WhyItMatters: "Action immédiate.",
				Sources:      nil,
				RawURLs:      []string{"https://cert.ssi.gouv.fr/cve-2026"},
				Tags:         nil,
			},
			{
				Topic:        "dev",
				Importance:   "brief",
				Rank:         3,
				Title:        "Note en bref",
				Hook:         "Petite news dev.",
				Summary:      "Résumé court.",
				WhyItMatters: "Bon à savoir.",
				Sources:      []db.Source{},
				RawURLs:      []string{},
				Tags:         []string{},
			},
		},
	})
	if err != nil {
		t.Fatalf("seed edition 2 failed: %v", err)
	}

	_, err = store.InsertRunLog(ctx, db.RunLog{
		Domain:         "tech",
		StartedAt:      t2.Add(-60 * time.Second),
		FinishedAt:     t2,
		Status:         "ok",
		ItemsFetched:   54,
		StoriesCreated: 3,
		ModelUsed:      "gemini-4-hydrogen",
		TokenUsageJSON: `{"prompt_tokens":1200,"candidate_tokens":800,"thought_tokens":300,"total_tokens":2300,"search_queries":4}`,
		ErrorText:      "",
	})
	if err != nil {
		t.Fatalf("seed run log failed: %v", err)
	}

	return r1.EditionID, r2.EditionID
}

func TestMetaAndEmptyDBEndpoints(t *testing.T) {
	srv, _, _ := newTestServer(t, nil, time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC))

	// 1. GET /api/meta
	rec := doReq(t, srv.Handler(), http.MethodGet, "/api/meta", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/meta status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertJSONContentType(t, rec)
	var meta metaResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &meta); err != nil {
		t.Fatalf("decode meta failed: %v", err)
	}
	if meta.DefaultDomain != "tech" || len(meta.Domains) != 2 {
		t.Fatalf("unexpected meta: %+v", meta)
	}
	if meta.Domains[0].ID != "alpha" || meta.Domains[0].Language != "fr" || meta.Domains[1].ID != "tech" {
		t.Fatalf("domains not deterministically sorted or language defaulted: %+v", meta.Domains)
	}
	if len(meta.Domains[1].Topics) != 3 || meta.Domains[1].Topics[0].ID != "ia" || meta.Domains[1].Topics[2].ID != "secu" {
		t.Fatalf("topic order not preserved: %+v", meta.Domains[1].Topics)
	}

	// Wrong method -> JSON 405.
	rec = doReq(t, srv.Handler(), http.MethodPost, "/api/meta", "")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
	assertJSONContentType(t, rec)
	if !strings.Contains(rec.Header().Get("Allow"), "GET") {
		t.Fatalf("expected Allow header on 405, got %q", rec.Header().Get("Allow"))
	}

	// 2. GET /api/status on empty DB -> HTTP 200 with exact empty shape.
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/status", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/status empty status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertJSONContentType(t, rec)
	var rawStatus map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &rawStatus); err != nil {
		t.Fatalf("decode empty status failed: %v", err)
	}
	if rawStatus["edition_id"] != nil || rawStatus["date"] != nil || rawStatus["generated_at"] != nil || rawStatus["status"] != nil {
		t.Fatalf("expected null edition fields in empty status, got %v", rawStatus)
	}
	if rawStatus["domain"] != "tech" || rawStatus["is_read"] != true || rawStatus["total_stories"] != float64(0) || rawStatus["unread_count"] != float64(0) {
		t.Fatalf("unexpected empty status scalars: %v", rawStatus)
	}
	if ts, ok := rawStatus["top_stories"].([]any); !ok || len(ts) != 0 {
		t.Fatalf("expected empty array top_stories, got %#v", rawStatus["top_stories"])
	}

	// Unknown domain -> 400.
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/status?domain=unknown", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unknown domain, got %d", rec.Code)
	}
	assertJSONContentType(t, rec)

	// 3. GET /api/editions on empty DB -> []
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/editions", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"editions":[]`) {
		t.Fatalf("unexpected empty editions response: %d %s", rec.Code, rec.Body.String())
	}

	// 4. GET /api/editions/latest on empty DB -> 404 JSON
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/editions/latest", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on empty latest, got %d", rec.Code)
	}
	assertJSONContentType(t, rec)

	// 5. GET /api/runs on empty DB -> []
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/runs", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"runs":[]`) {
		t.Fatalf("unexpected empty runs response: %d %s", rec.Code, rec.Body.String())
	}
}

func TestEditionsStatusStoriesItemsAndRuns(t *testing.T) {
	baseNow := time.Date(2026, 12, 16, 9, 30, 0, 0, time.UTC)
	srv, store, curNow := newTestServer(t, nil, baseNow)
	_, ed2ID := seedTestData(t, store)

	// GET /api/status with populated DB.
	rec := doReq(t, srv.Handler(), http.MethodGet, "/api/status", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/status status=%d body=%s", rec.Code, rec.Body.String())
	}
	var stResp statusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &stResp); err != nil {
		t.Fatalf("decode status failed: %v", err)
	}
	if stResp.EditionID == nil || *stResp.EditionID != ed2ID || stResp.TotalStories != 3 || stResp.UnreadCount != 3 || stResp.IsRead {
		t.Fatalf("unexpected status response: %+v", stResp)
	}
	if len(stResp.TopStories) != 2 {
		t.Fatalf("expected 2 top stories, got %d", len(stResp.TopStories))
	}
	if stResp.TopStories[0].Category != "Intelligence artificielle" || stResp.TopStories[0].PrimaryURL != "https://blog.google/gemini" {
		t.Fatalf("unexpected top_stories[0]: %+v", stResp.TopStories[0])
	}
	if stResp.TopStories[1].Category != "Sécurité informatique" || stResp.TopStories[1].PrimaryURL != "" {
		t.Fatalf("unexpected top_stories[1]: %+v", stResp.TopStories[1])
	}

	// GET /api/editions
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/editions?limit=500", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/editions status=%d body=%s", rec.Code, rec.Body.String())
	}
	var edList editionsListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &edList); err != nil {
		t.Fatalf("decode editions failed: %v", err)
	}
	if len(edList.Editions) != 2 || edList.Editions[0].Date != "2026-12-16" || edList.Editions[1].Date != "2026-12-15" {
		t.Fatalf("unexpected editions list: %+v", edList.Editions)
	}

	// Invalid limit -> 400
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/editions?limit=0", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for limit=0, got %d", rec.Code)
	}

	// GET /api/editions/latest & verify Story JSON fields are present with non-null slices.
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/editions/latest", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/editions/latest status=%d body=%s", rec.Code, rec.Body.String())
	}
	var rawLatest struct {
		Edition  map[string]any   `json:"edition"`
		PrevDate *string          `json:"prev_date"`
		NextDate *string          `json:"next_date"`
		Stories  []map[string]any `json:"stories"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rawLatest); err != nil {
		t.Fatalf("decode latest raw failed: %v", err)
	}
	if rawLatest.PrevDate == nil || *rawLatest.PrevDate != "2026-12-15" || rawLatest.NextDate != nil {
		t.Fatalf("unexpected prev/next dates: prev=%v next=%v", rawLatest.PrevDate, rawLatest.NextDate)
	}
	if len(rawLatest.Stories) != 3 {
		t.Fatalf("expected 3 stories, got %d", len(rawLatest.Stories))
	}
	requiredKeys := []string{
		"id", "edition_id", "edition_date", "domain", "topic", "importance", "rank",
		"title", "hook", "summary", "why_it_matters", "sources", "raw_item_ids", "tags",
		"first_viewed_at", "last_viewed_at", "read_at", "dismissed_at", "saved_at", "feedback", "feedback_reason",
	}
	for _, key := range requiredKeys {
		if _, ok := rawLatest.Stories[2][key]; !ok {
			t.Fatalf("missing required story JSON key %q in %v", key, rawLatest.Stories[2])
		}
	}
	for _, sliceKey := range []string{"sources", "raw_item_ids", "tags"} {
		if _, ok := rawLatest.Stories[2][sliceKey].([]any); !ok {
			t.Fatalf("expected %q to be JSON array [], got %#v", sliceKey, rawLatest.Stories[2][sliceKey])
		}
	}

	// GET /api/editions/{date} invalid date -> 400, missing date -> 404, valid date -> 200.
	if r := doReq(t, srv.Handler(), http.MethodGet, "/api/editions/not-a-date", ""); r.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid date, got %d", r.Code)
	}
	if r := doReq(t, srv.Handler(), http.MethodGet, "/api/editions/2026-02-30", ""); r.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for impossible date, got %d", r.Code)
	}
	if r := doReq(t, srv.Handler(), http.MethodGet, "/api/editions/2026-12-01", ""); r.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing date, got %d", r.Code)
	}
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/editions/2026-12-15", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/editions/2026-12-15 status=%d", rec.Code)
	}
	var ed1Detail db.EditionDetail
	_ = json.Unmarshal(rec.Body.Bytes(), &ed1Detail)
	if ed1Detail.PrevDate != nil || ed1Detail.NextDate == nil || *ed1Detail.NextDate != "2026-12-16" {
		t.Fatalf("unexpected nav dates for 2026-12-15: prev=%v next=%v", ed1Detail.PrevDate, ed1Detail.NextDate)
	}

	// GET /api/stories/{id}
	storyID := int64(rawLatest.Stories[0]["id"].(float64))
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/stories/"+itoa(storyID), "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/stories/%d status=%d body=%s", storyID, rec.Code, rec.Body.String())
	}
	var sd storyDetailResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &sd); err != nil {
		t.Fatalf("decode story detail failed: %v", err)
	}
	if sd.Story.EditionDate != "2026-12-16" || len(sd.RawItems) != 1 || sd.RawItems[0].SourceName != "blog.google" {
		t.Fatalf("unexpected story detail: %+v", sd)
	}
	if r := doReq(t, srv.Handler(), http.MethodGet, "/api/stories/9999", ""); r.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown story, got %d", r.Code)
	}
	if r := doReq(t, srv.Handler(), http.MethodGet, "/api/stories/abc", ""); r.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-int story id, got %d", r.Code)
	}

	// PATCH /api/stories/{id}/state validation & edition read_at synchronization.
	if r := doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(storyID)+"/state", `{"feedback":"invalid"}`); r.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid feedback, got %d", r.Code)
	}
	if r := doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(storyID)+"/state", `{}`); r.Code != http.StatusOK {
		t.Fatalf("expected 200 for empty patch object, got %d", r.Code)
	}
	if r := doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(storyID)+"/state", ""); r.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty body on PATCH, got %d", r.Code)
	}

	// Mark all 3 stories of edition 2 read via PATCH -> edition 2 read_at becomes set and /api/status is_read=true.
	for i, stMap := range rawLatest.Stories {
		id := int64(stMap["id"].(float64))
		body := `{"read":true,"viewed":true}`
		if i == 0 {
			body = `{"read":true,"viewed":true,"saved":true,"feedback":"up","feedback_reason":"Pertinent"}`
		}
		*curNow = baseNow.Add(time.Duration(i+1) * time.Minute)
		rec = doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(id)+"/state", body)
		if rec.Code != http.StatusOK {
			t.Fatalf("PATCH story %d failed: %d %s", id, rec.Code, rec.Body.String())
		}
	}

	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/status", "")
	_ = json.Unmarshal(rec.Body.Bytes(), &stResp)
	if !stResp.IsRead || stResp.UnreadCount != 0 {
		t.Fatalf("expected status is_read=true unread=0 after reading all stories, got %+v", stResp)
	}

	// Mark one story unread -> parent edition read_at clears and /api/status flips back to is_read=false.
	rec = doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(storyID)+"/state", `{"read":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH read=false failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/status", "")
	_ = json.Unmarshal(rec.Body.Bytes(), &stResp)
	if stResp.IsRead || stResp.UnreadCount != 1 {
		t.Fatalf("expected status is_read=false unread=1 after unreading one story, got %+v", stResp)
	}

	// Clear feedback with "" -> both feedback and feedback_reason become null.
	rec = doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(storyID)+"/state", `{"feedback":""}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("clear feedback failed: %d %s", rec.Code, rec.Body.String())
	}
	var patched storyPatchResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &patched)
	if patched.Story.Feedback != nil || patched.Story.FeedbackReason != nil {
		t.Fatalf("expected feedback & feedback_reason cleared, got %+v", patched.Story)
	}

	// POST /api/editions/{id}/read with {"read":false}, then empty body (defaults to true).
	rec = doReq(t, srv.Handler(), http.MethodPost, "/api/editions/"+itoa(ed2ID)+"/read", `{"read":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST read=false failed: %d %s", rec.Code, rec.Body.String())
	}
	var readRes db.SetEditionReadResult
	_ = json.Unmarshal(rec.Body.Bytes(), &readRes)
	if readRes.ReadAt != nil || readRes.UnreadCount != 3 {
		t.Fatalf("unexpected read=false result: %+v", readRes)
	}

	rec = doReq(t, srv.Handler(), http.MethodPost, "/api/editions/"+itoa(ed2ID)+"/read", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST read default failed: %d %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &readRes)
	if readRes.ReadAt == nil || readRes.UnreadCount != 0 {
		t.Fatalf("unexpected default read=true result: %+v", readRes)
	}

	if r := doReq(t, srv.Handler(), http.MethodPost, "/api/editions/9999/read", ""); r.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown edition read, got %d", r.Code)
	}

	// GET /api/stories filters.
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/stories?saved=true&topic=ia&q=gemini", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/stories failed: %d %s", rec.Code, rec.Body.String())
	}
	var stList storiesListResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &stList)
	if stList.Total != 1 || len(stList.Stories) != 1 || stList.Stories[0].ID != storyID {
		t.Fatalf("unexpected filtered stories: %+v", stList)
	}
	if r := doReq(t, srv.Handler(), http.MethodGet, "/api/stories?saved=invalid", ""); r.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid saved param, got %d", r.Code)
	}
	if r := doReq(t, srv.Handler(), http.MethodGet, "/api/stories?importance=urgent", ""); r.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid importance param, got %d", r.Code)
	}
	if r := doReq(t, srv.Handler(), http.MethodGet, "/api/stories?from=2026-99-99", ""); r.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid from param, got %d", r.Code)
	}
	if r := doReq(t, srv.Handler(), http.MethodGet, "/api/stories?to=not-a-date", ""); r.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid to param, got %d", r.Code)
	}

	// GET /api/stories with importance, from/to date range, and sources_json substring search.
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/stories?importance=top&from=2026-12-15&to=2026-12-15&q=GO.DEV", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/stories archive search failed: %d %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &stList)
	if stList.Total != 1 || len(stList.Stories) != 1 || stList.Stories[0].EditionDate != "2026-12-15" || stList.Stories[0].Title != "Go 1.27 est sorti" {
		t.Fatalf("unexpected archive filtered stories: %+v", stList)
	}

	// GET /api/items filters & available_sources.
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/items?from=2026-12-16&to=2026-12-16&topic=ia", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/items failed: %d %s", rec.Code, rec.Body.String())
	}
	var itemList itemsListResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &itemList)
	if itemList.Total != 1 || len(itemList.Items) != 1 || itemList.Items[0].SourceName != "blog.google" {
		t.Fatalf("unexpected items list: %+v", itemList)
	}
	if len(itemList.AvailableSources) != 3 || itemList.AvailableSources[0] != "blog.google" || itemList.AvailableSources[2] != "go.dev" {
		t.Fatalf("unexpected available_sources: %v", itemList.AvailableSources)
	}
	if r := doReq(t, srv.Handler(), http.MethodGet, "/api/items?from=bad", ""); r.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for bad from date, got %d", r.Code)
	}

	// GET /api/runs
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/runs", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/runs failed: %d %s", rec.Code, rec.Body.String())
	}
	var runs runsListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &runs); err != nil {
		t.Fatalf("decode runs failed: %v", err)
	}
	if len(runs.Runs) != 1 || runs.Runs[0].DurationMs != 60000 || runs.Runs[0].TokenUsage.TotalTokens != 2300 || runs.Runs[0].TokenUsage.SearchQueries != 4 {
		t.Fatalf("unexpected runs response: %+v", runs.Runs)
	}
	if !strings.Contains(rec.Body.String(), `"error_text":""`) {
		t.Fatalf("expected error_text field always serialized, got %s", rec.Body.String())
	}
}

func TestSPAServingAndAPINotFoundIsolation(t *testing.T) {
	// Case 1: StaticFS == nil -> clean 200 on / and JSON 404 on /api/*.
	srvNoStatic, _, _ := newTestServer(t, nil, time.Now())
	rec := doReq(t, srvNoStatic.Handler(), http.MethodGet, "/", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on / when StaticFS is nil, got %d", rec.Code)
	}
	rec = doReq(t, srvNoStatic.Handler(), http.MethodGet, "/api/does-not-exist", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on /api/does-not-exist, got %d", rec.Code)
	}
	assertJSONContentType(t, rec)

	// Case 2: StaticFS attached.
	memFS := fstest.MapFS{
		"index.html":        {Data: []byte("<!doctype html><html><body>SPA</body></html>")},
		"favicon.svg":       {Data: []byte("<svg></svg>")},
		"assets/app-123.js": {Data: []byte("console.log('ok');")},
	}
	srv, _, _ := newTestServer(t, memFS, time.Now())

	// Root serves index.html with no-cache.
	rec = doReq(t, srv.Handler(), http.MethodGet, "/", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "SPA") {
		t.Fatalf("expected index.html on /, got %d %q", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Fatalf("expected Cache-Control: no-cache on /, got %q", cc)
	}

	// Direct asset under /assets/* gets immutable cache header.
	rec = doReq(t, srv.Handler(), http.MethodGet, "/assets/app-123.js", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "console.log") {
		t.Fatalf("expected asset content, got %d %q", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Fatalf("expected immutable Cache-Control on /assets/*, got %q", cc)
	}

	// Missing hashed chunk under /assets/* MUST return 404 (never index.html).
	rec = doReq(t, srv.Handler(), http.MethodGet, "/assets/missing-chunk.js", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing /assets/* file, got %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "SPA") {
		t.Fatalf("missing /assets/* file leaked index.html SPA fallback!")
	}

	// SPA client-side routes fallback to index.html with no-cache.
	for _, route := range []string{"/explore", "/memory", "/runs", "/editions/2026-12-16"} {
		rec = doReq(t, srv.Handler(), http.MethodGet, route, "")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "SPA") {
			t.Fatalf("expected SPA fallback for %s, got %d %q", route, rec.Code, rec.Body.String())
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
			t.Fatalf("expected Cache-Control: no-cache on %s, got %q", route, cc)
		}
	}

	// Unmatched /api and /api/* MUST return JSON 404, NEVER SPA HTML.
	for _, apiPath := range []string{"/api", "/api/", "/api/unknown", "/api/editions/2026-12-16/unknown"} {
		rec = doReq(t, srv.Handler(), http.MethodGet, apiPath, "")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404 for %s, got %d", apiPath, rec.Code)
		}
		assertJSONContentType(t, rec)
		if strings.Contains(rec.Body.String(), "SPA") {
			t.Fatalf("unmatched API route %s leaked SPA HTML!", apiPath)
		}
	}
}

func TestSecurityHeaders(t *testing.T) {
	memFS := fstest.MapFS{
		"index.html":        {Data: []byte("<!doctype html><html><body>SPA</body></html>")},
		"assets/app-123.js": {Data: []byte("console.log('ok');")},
	}
	srv, _, _ := newTestServer(t, memFS, time.Now())

	paths := []string{"/api/meta", "/api/nonexistent", "/", "/assets/app-123.js", "/assets/missing.js"}
	for _, p := range paths {
		rec := doReq(t, srv.Handler(), http.MethodGet, p, "")
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Fatalf("%s: expected X-Content-Type-Options=nosniff, got %q", p, got)
		}
		if got := rec.Header().Get("Referrer-Policy"); got != "no-referrer" {
			t.Fatalf("%s: expected Referrer-Policy=no-referrer, got %q", p, got)
		}
		if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
			t.Fatalf("%s: expected X-Frame-Options=DENY, got %q", p, got)
		}
	}
}

func TestGracefulShutdown(t *testing.T) {
	srv, _, _ := newTestServer(t, nil, time.Now())

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Serve(ctx, ln)
	}()

	resp, err := http.Get("http://" + ln.Addr().String() + "/api/meta")
	if err != nil {
		cancel()
		t.Fatalf("GET /api/meta on live listener failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		cancel()
		t.Fatalf("expected 200 from live server, got %d", resp.StatusCode)
	}

	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("expected clean shutdown, got error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("server did not shut down within 3s")
	}
}

func TestDismissedTransitionsEditionReadAndViewedFilter(t *testing.T) {
	baseNow := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	srv, store, curNow := newTestServer(t, nil, baseNow)
	_, ed2ID := seedTestData(t, store)

	// Fetch latest edition stories.
	rec := doReq(t, srv.Handler(), http.MethodGet, "/api/editions/latest", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/editions/latest failed: %d %s", rec.Code, rec.Body.String())
	}
	var detail db.EditionDetail
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil {
		t.Fatalf("unmarshal latest failed: %v", err)
	}
	s0, s1, s2 := detail.Stories[0].ID, detail.Stories[1].ID, detail.Stories[2].ID

	// Reject read:true + dismissed:true with HTTP 400.
	rec = doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(s0)+"/state", `{"read":true,"dismissed":true}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for read:true + dismissed:true, got %d %s", rec.Code, rec.Body.String())
	}
	assertJSONContentType(t, rec)

	// View & read s0, then dismiss s0 -> dismissed_at set, read_at cleared.
	rec = doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(s0)+"/state", `{"viewed":true,"read":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH s0 read failed: %d %s", rec.Code, rec.Body.String())
	}
	*curNow = baseNow.Add(time.Minute)
	rec = doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(s0)+"/state", `{"dismissed":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH s0 dismissed failed: %d %s", rec.Code, rec.Body.String())
	}
	var p storyPatchResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	if p.Story.DismissedAt == nil || p.Story.ReadAt != nil {
		t.Fatalf("expected s0 dismissed_at!=nil and read_at==nil, got %+v", p.Story)
	}

	// Read s1 and dismiss s2 -> all 3 handled => /api/status is_read=true, unread_count=0.
	*curNow = baseNow.Add(2 * time.Minute)
	if r := doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(s1)+"/state", `{"read":true}`); r.Code != http.StatusOK {
		t.Fatalf("PATCH s1 read failed: %d", r.Code)
	}
	*curNow = baseNow.Add(3 * time.Minute)
	if r := doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(s2)+"/state", `{"dismissed":true}`); r.Code != http.StatusOK {
		t.Fatalf("PATCH s2 dismissed failed: %d", r.Code)
	}

	var stResp statusResponse
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/status", "")
	_ = json.Unmarshal(rec.Body.Bytes(), &stResp)
	if !stResp.IsRead || stResp.UnreadCount != 0 {
		t.Fatalf("expected status is_read=true unread=0 after read+dismiss, got %+v", stResp)
	}

	// GET /api/stories?viewed=true excludes dismissed s0 even though viewed=true was sent on it.
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/stories?viewed=true", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/stories?viewed=true failed: %d %s", rec.Code, rec.Body.String())
	}
	var stList storiesListResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &stList)
	if stList.Total != 1 || len(stList.Stories) != 1 || stList.Stories[0].ID != s1 {
		t.Fatalf("expected only s1 in viewed stories (excluding dismissed s0), got %+v", stList)
	}

	// Un-dismiss s2 -> status flips back to unread_count=1, is_read=false.
	*curNow = baseNow.Add(4 * time.Minute)
	if r := doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(s2)+"/state", `{"dismissed":false}`); r.Code != http.StatusOK {
		t.Fatalf("PATCH s2 undismiss failed: %d", r.Code)
	}
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/status", "")
	_ = json.Unmarshal(rec.Body.Bytes(), &stResp)
	if stResp.IsRead || stResp.UnreadCount != 1 {
		t.Fatalf("expected status is_read=false unread=1 after un-dismiss, got %+v", stResp)
	}

	// POST /api/editions/{id}/read (read:true) preserves dismissed_at on s0 while marking active s2 read.
	*curNow = baseNow.Add(5 * time.Minute)
	rec = doReq(t, srv.Handler(), http.MethodPost, "/api/editions/"+itoa(ed2ID)+"/read", `{"read":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST edition read=true failed: %d %s", rec.Code, rec.Body.String())
	}
	var s0Detail storyDetailResponse
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/stories/"+itoa(s0), "")
	_ = json.Unmarshal(rec.Body.Bytes(), &s0Detail)
	if s0Detail.Story.DismissedAt == nil || s0Detail.Story.ReadAt != nil {
		t.Fatalf("expected s0 dismissed_at preserved after edition read=true, got %+v", s0Detail.Story)
	}

	// POST /api/editions/{id}/read (read:false) resets BOTH read_at and dismissed_at on all stories.
	rec = doReq(t, srv.Handler(), http.MethodPost, "/api/editions/"+itoa(ed2ID)+"/read", `{"read":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST edition read=false failed: %d %s", rec.Code, rec.Body.String())
	}
	var readRes db.SetEditionReadResult
	_ = json.Unmarshal(rec.Body.Bytes(), &readRes)
	if readRes.ReadAt != nil || readRes.UnreadCount != 3 {
		t.Fatalf("expected edition reset to unread_count=3 read_at=nil, got %+v", readRes)
	}
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/stories/"+itoa(s0), "")
	_ = json.Unmarshal(rec.Body.Bytes(), &s0Detail)
	if s0Detail.Story.DismissedAt != nil || s0Detail.Story.ReadAt != nil {
		t.Fatalf("expected s0 cleared after edition read=false, got %+v", s0Detail.Story)
	}
}

func itoa(n int64) string {
	return strconv.FormatInt(n, 10)
}
