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
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })

	curNow := now
	srv, err := New(Options{
		Config:   testConfig(),
		Store:    store,
		StaticFS: staticFS,
		NowFunc:  func() time.Time { return curNow },
	})
	require.NoError(t, err)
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
	assert.Equal(t, "application/json; charset=utf-8", rec.Header().Get("Content-Type"), "body=%s", rec.Body.String())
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
	require.NoError(t, err, "seed edition 1")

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
	require.NoError(t, err, "seed edition 2")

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
	require.NoError(t, err, "seed run log")

	return r1.EditionID, r2.EditionID
}

func TestMetaAndEmptyDBEndpoints(t *testing.T) {
	srv, _, _ := newTestServer(t, nil, time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC))

	// 1. GET /api/meta
	rec := doReq(t, srv.Handler(), http.MethodGet, "/api/meta", "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	assertJSONContentType(t, rec)

	var meta metaResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &meta))
	assert.Equal(t, "tech", meta.DefaultDomain)
	require.Len(t, meta.Domains, 2)
	assert.Equal(t, "alpha", meta.Domains[0].ID)
	assert.Equal(t, "fr", meta.Domains[0].Language)
	assert.Equal(t, "tech", meta.Domains[1].ID)
	require.Len(t, meta.Domains[1].Topics, 3)
	assert.Equal(t, "ia", meta.Domains[1].Topics[0].ID)
	assert.Equal(t, "secu", meta.Domains[1].Topics[2].ID)

	// Wrong method -> JSON 405.
	rec = doReq(t, srv.Handler(), http.MethodPost, "/api/meta", "")
	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	assertJSONContentType(t, rec)
	assert.Contains(t, rec.Header().Get("Allow"), "GET")

	// 2. GET /api/status on empty DB -> HTTP 200 with exact empty shape.
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/status", "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	assertJSONContentType(t, rec)

	var rawStatus map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &rawStatus))
	assert.Nil(t, rawStatus["edition_id"])
	assert.Nil(t, rawStatus["date"])
	assert.Nil(t, rawStatus["generated_at"])
	assert.Nil(t, rawStatus["status"])
	assert.Equal(t, "tech", rawStatus["domain"])
	assert.Equal(t, true, rawStatus["is_read"])
	assert.Equal(t, float64(0), rawStatus["total_stories"])
	assert.Equal(t, float64(0), rawStatus["unread_count"])
	ts, ok := rawStatus["top_stories"].([]any)
	require.True(t, ok, "expected JSON array for top_stories, got %#v", rawStatus["top_stories"])
	assert.Empty(t, ts)

	// Unknown domain -> 400.
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/status?domain=unknown", "")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assertJSONContentType(t, rec)

	// 3. GET /api/editions on empty DB -> []
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/editions", "")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"editions":[]`)

	// 4. GET /api/editions/latest on empty DB -> 404 JSON
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/editions/latest", "")
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assertJSONContentType(t, rec)

	// 5. GET /api/runs on empty DB -> []
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/runs", "")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"runs":[]`)
}

func TestEditionsStatusStoriesItemsAndRuns(t *testing.T) {
	baseNow := time.Date(2026, 12, 16, 9, 30, 0, 0, time.UTC)
	srv, store, curNow := newTestServer(t, nil, baseNow)
	_, ed2ID := seedTestData(t, store)

	// GET /api/status with populated DB.
	rec := doReq(t, srv.Handler(), http.MethodGet, "/api/status", "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

	var stResp statusResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &stResp))
	require.NotNil(t, stResp.EditionID)
	assert.Equal(t, ed2ID, *stResp.EditionID)
	assert.Equal(t, 3, stResp.TotalStories)
	assert.Equal(t, 3, stResp.UnreadCount)
	assert.False(t, stResp.IsRead)
	require.Len(t, stResp.TopStories, 2)
	assert.Equal(t, "Intelligence artificielle", stResp.TopStories[0].Category)
	assert.Equal(t, "https://blog.google/gemini", stResp.TopStories[0].PrimaryURL)
	assert.Equal(t, "Sécurité informatique", stResp.TopStories[1].Category)
	assert.Empty(t, stResp.TopStories[1].PrimaryURL)

	// GET /api/editions
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/editions?limit=500", "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

	var edList editionsListResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &edList))
	require.Len(t, edList.Editions, 2)
	assert.Equal(t, "2026-12-16", edList.Editions[0].Date)
	assert.Equal(t, "2026-12-15", edList.Editions[1].Date)

	// Invalid limit -> 400
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/editions?limit=0", "")
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	// GET /api/editions/latest & verify Story JSON fields are present with non-null slices.
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/editions/latest", "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

	var rawLatest struct {
		Edition  map[string]any   `json:"edition"`
		PrevDate *string          `json:"prev_date"`
		NextDate *string          `json:"next_date"`
		Stories  []map[string]any `json:"stories"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &rawLatest))
	require.NotNil(t, rawLatest.PrevDate)
	assert.Equal(t, "2026-12-15", *rawLatest.PrevDate)
	assert.Nil(t, rawLatest.NextDate)
	require.Len(t, rawLatest.Stories, 3)

	requiredKeys := []string{
		"id", "edition_id", "edition_date", "domain", "topic", "importance", "rank",
		"title", "hook", "summary", "why_it_matters", "sources", "raw_item_ids", "tags",
		"first_viewed_at", "last_viewed_at", "read_at", "dismissed_at", "saved_at", "feedback", "feedback_reason",
	}
	for _, key := range requiredKeys {
		assert.Contains(t, rawLatest.Stories[2], key)
	}
	for _, sliceKey := range []string{"sources", "raw_item_ids", "tags"} {
		_, ok := rawLatest.Stories[2][sliceKey].([]any)
		assert.True(t, ok, "expected %q to be JSON array [], got %#v", sliceKey, rawLatest.Stories[2][sliceKey])
	}

	// GET /api/editions/{date} invalid date -> 400, missing date -> 404, valid date -> 200.
	assert.Equal(t, http.StatusBadRequest, doReq(t, srv.Handler(), http.MethodGet, "/api/editions/not-a-date", "").Code)
	assert.Equal(t, http.StatusBadRequest, doReq(t, srv.Handler(), http.MethodGet, "/api/editions/2026-02-30", "").Code)
	assert.Equal(t, http.StatusNotFound, doReq(t, srv.Handler(), http.MethodGet, "/api/editions/2026-12-01", "").Code)

	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/editions/2026-12-15", "")
	require.Equal(t, http.StatusOK, rec.Code)
	var ed1Detail db.EditionDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &ed1Detail))
	assert.Nil(t, ed1Detail.PrevDate)
	require.NotNil(t, ed1Detail.NextDate)
	assert.Equal(t, "2026-12-16", *ed1Detail.NextDate)

	// GET /api/stories/{id}
	storyID := int64(rawLatest.Stories[0]["id"].(float64))
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/stories/"+itoa(storyID), "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

	var sd storyDetailResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &sd))
	require.NotNil(t, sd.Story)
	assert.Equal(t, "2026-12-16", sd.Story.EditionDate)
	require.Len(t, sd.RawItems, 1)
	assert.Equal(t, "blog.google", sd.RawItems[0].SourceName)

	assert.Equal(t, http.StatusNotFound, doReq(t, srv.Handler(), http.MethodGet, "/api/stories/9999", "").Code)
	assert.Equal(t, http.StatusBadRequest, doReq(t, srv.Handler(), http.MethodGet, "/api/stories/abc", "").Code)

	// PATCH /api/stories/{id}/state validation & edition read_at synchronization.
	assert.Equal(t, http.StatusBadRequest, doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(storyID)+"/state", `{"feedback":"invalid"}`).Code)
	assert.Equal(t, http.StatusOK, doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(storyID)+"/state", `{}`).Code)
	assert.Equal(t, http.StatusBadRequest, doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(storyID)+"/state", "").Code)

	// Mark all 3 stories of edition 2 read via PATCH -> edition 2 read_at becomes set and /api/status is_read=true.
	for i, stMap := range rawLatest.Stories {
		id := int64(stMap["id"].(float64))
		body := `{"read":true,"viewed":true}`
		if i == 0 {
			body = `{"read":true,"viewed":true,"saved":true,"feedback":"up","feedback_reason":"Pertinent"}`
		}
		*curNow = baseNow.Add(time.Duration(i+1) * time.Minute)
		rec = doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(id)+"/state", body)
		require.Equal(t, http.StatusOK, rec.Code, "story=%d body=%s", id, rec.Body.String())
	}

	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/status", "")
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &stResp))
	assert.True(t, stResp.IsRead)
	assert.Zero(t, stResp.UnreadCount)

	// Mark one story unread -> parent edition read_at clears and /api/status flips back to is_read=false.
	rec = doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(storyID)+"/state", `{"read":false}`)
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/status", "")
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &stResp))
	assert.False(t, stResp.IsRead)
	assert.Equal(t, 1, stResp.UnreadCount)

	// Clear feedback with "" -> both feedback and feedback_reason become null.
	rec = doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(storyID)+"/state", `{"feedback":""}`)
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

	var patched storyPatchResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &patched))
	require.NotNil(t, patched.Story)
	assert.Nil(t, patched.Story.Feedback)
	assert.Nil(t, patched.Story.FeedbackReason)

	// POST /api/editions/{id}/read with {"read":false}, then empty body (defaults to true).
	rec = doReq(t, srv.Handler(), http.MethodPost, "/api/editions/"+itoa(ed2ID)+"/read", `{"read":false}`)
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

	var readRes db.SetEditionReadResult
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &readRes))
	assert.Nil(t, readRes.ReadAt)
	assert.Equal(t, 3, readRes.UnreadCount)

	rec = doReq(t, srv.Handler(), http.MethodPost, "/api/editions/"+itoa(ed2ID)+"/read", "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &readRes))
	assert.NotNil(t, readRes.ReadAt)
	assert.Zero(t, readRes.UnreadCount)

	assert.Equal(t, http.StatusNotFound, doReq(t, srv.Handler(), http.MethodPost, "/api/editions/9999/read", "").Code)

	// GET /api/stories filters.
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/stories?saved=true&topic=ia&q=gemini", "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

	var stList storiesListResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &stList))
	assert.Equal(t, 1, stList.Total)
	require.Len(t, stList.Stories, 1)
	assert.Equal(t, storyID, stList.Stories[0].ID)

	assert.Equal(t, http.StatusBadRequest, doReq(t, srv.Handler(), http.MethodGet, "/api/stories?saved=invalid", "").Code)
	assert.Equal(t, http.StatusBadRequest, doReq(t, srv.Handler(), http.MethodGet, "/api/stories?importance=urgent", "").Code)
	assert.Equal(t, http.StatusBadRequest, doReq(t, srv.Handler(), http.MethodGet, "/api/stories?from=2026-99-99", "").Code)
	assert.Equal(t, http.StatusBadRequest, doReq(t, srv.Handler(), http.MethodGet, "/api/stories?to=not-a-date", "").Code)

	// GET /api/stories with importance, from/to date range, and sources_json substring search.
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/stories?importance=top&from=2026-12-15&to=2026-12-15&q=GO.DEV", "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &stList))
	assert.Equal(t, 1, stList.Total)
	require.Len(t, stList.Stories, 1)
	assert.Equal(t, "2026-12-15", stList.Stories[0].EditionDate)
	assert.Equal(t, "Go 1.27 est sorti", stList.Stories[0].Title)

	// GET /api/items filters & available_sources.
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/items?from=2026-12-16&to=2026-12-16&topic=ia", "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

	var itemList itemsListResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &itemList))
	assert.Equal(t, 1, itemList.Total)
	require.Len(t, itemList.Items, 1)
	assert.Equal(t, "blog.google", itemList.Items[0].SourceName)
	require.Len(t, itemList.AvailableSources, 3)
	assert.Equal(t, "blog.google", itemList.AvailableSources[0])
	assert.Equal(t, "go.dev", itemList.AvailableSources[2])

	assert.Equal(t, http.StatusBadRequest, doReq(t, srv.Handler(), http.MethodGet, "/api/items?from=bad", "").Code)

	// GET /api/runs
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/runs", "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

	var runs runsListResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &runs))
	require.Len(t, runs.Runs, 1)
	assert.Equal(t, int64(60000), runs.Runs[0].DurationMs)
	assert.Equal(t, 2300, runs.Runs[0].TokenUsage.TotalTokens)
	assert.Equal(t, 4, runs.Runs[0].TokenUsage.SearchQueries)
	assert.Contains(t, rec.Body.String(), `"error_text":""`)
}

func TestSPAServingAndAPINotFoundIsolation(t *testing.T) {
	// Case 1: StaticFS == nil -> clean 200 on / and JSON 404 on /api/*.
	srvNoStatic, _, _ := newTestServer(t, nil, time.Now())
	rec := doReq(t, srvNoStatic.Handler(), http.MethodGet, "/", "")
	assert.Equal(t, http.StatusOK, rec.Code)

	rec = doReq(t, srvNoStatic.Handler(), http.MethodGet, "/api/does-not-exist", "")
	assert.Equal(t, http.StatusNotFound, rec.Code)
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
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "SPA")
	assert.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))

	// Direct asset under /assets/* gets immutable cache header.
	rec = doReq(t, srv.Handler(), http.MethodGet, "/assets/app-123.js", "")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "console.log")
	assert.Equal(t, "public, max-age=31536000, immutable", rec.Header().Get("Cache-Control"))

	// Missing hashed chunk under /assets/* MUST return 404 (never index.html).
	rec = doReq(t, srv.Handler(), http.MethodGet, "/assets/missing-chunk.js", "")
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.NotContains(t, rec.Body.String(), "SPA")

	// SPA client-side routes fallback to index.html with no-cache.
	for _, route := range []string{"/explore", "/memory", "/runs", "/editions/2026-12-16"} {
		rec = doReq(t, srv.Handler(), http.MethodGet, route, "")
		assert.Equal(t, http.StatusOK, rec.Code, "route=%s", route)
		assert.Contains(t, rec.Body.String(), "SPA", "route=%s", route)
		assert.Equal(t, "no-cache", rec.Header().Get("Cache-Control"), "route=%s", route)
	}

	// Unmatched /api and /api/* MUST return JSON 404, NEVER SPA HTML.
	for _, apiPath := range []string{"/api", "/api/", "/api/unknown", "/api/editions/2026-12-16/unknown"} {
		rec = doReq(t, srv.Handler(), http.MethodGet, apiPath, "")
		assert.Equal(t, http.StatusNotFound, rec.Code, "path=%s", apiPath)
		assertJSONContentType(t, rec)
		assert.NotContains(t, rec.Body.String(), "SPA", "path=%s", apiPath)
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
		assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"), "path=%s", p)
		assert.Equal(t, "no-referrer", rec.Header().Get("Referrer-Policy"), "path=%s", p)
		assert.Equal(t, "DENY", rec.Header().Get("X-Frame-Options"), "path=%s", p)
	}
}

func TestGracefulShutdown(t *testing.T) {
	srv, _, _ := newTestServer(t, nil, time.Now())

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Serve(ctx, ln)
	}()

	resp, err := http.Get("http://" + ln.Addr().String() + "/api/meta")
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	cancel()
	select {
	case err := <-errCh:
		assert.NoError(t, err)
	case <-time.After(3 * time.Second):
		require.Fail(t, "server did not shut down within 3s")
	}
}

func TestDismissedTransitionsEditionReadAndViewedFilter(t *testing.T) {
	baseNow := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	srv, store, curNow := newTestServer(t, nil, baseNow)
	_, ed2ID := seedTestData(t, store)

	// Fetch latest edition stories.
	rec := doReq(t, srv.Handler(), http.MethodGet, "/api/editions/latest", "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

	var detail db.EditionDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &detail))
	require.Len(t, detail.Stories, 3)
	s0, s1, s2 := detail.Stories[0].ID, detail.Stories[1].ID, detail.Stories[2].ID

	// Reject read:true + dismissed:true with HTTP 400.
	rec = doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(s0)+"/state", `{"read":true,"dismissed":true}`)
	assert.Equal(t, http.StatusBadRequest, rec.Code, "body=%s", rec.Body.String())
	assertJSONContentType(t, rec)

	// View & read s0, then dismiss s0 -> dismissed_at set, read_at cleared.
	rec = doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(s0)+"/state", `{"viewed":true,"read":true}`)
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

	*curNow = baseNow.Add(time.Minute)
	rec = doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(s0)+"/state", `{"dismissed":true}`)
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

	var p storyPatchResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &p))
	require.NotNil(t, p.Story)
	assert.NotNil(t, p.Story.DismissedAt)
	assert.Nil(t, p.Story.ReadAt)

	// Read s1 and dismiss s2 -> all 3 handled => /api/status is_read=true, unread_count=0.
	*curNow = baseNow.Add(2 * time.Minute)
	require.Equal(t, http.StatusOK, doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(s1)+"/state", `{"read":true}`).Code)
	*curNow = baseNow.Add(3 * time.Minute)
	require.Equal(t, http.StatusOK, doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(s2)+"/state", `{"dismissed":true}`).Code)

	var stResp statusResponse
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/status", "")
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &stResp))
	assert.True(t, stResp.IsRead)
	assert.Zero(t, stResp.UnreadCount)

	// GET /api/stories?viewed=true excludes dismissed s0 even though viewed=true was sent on it.
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/stories?viewed=true", "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

	var stList storiesListResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &stList))
	assert.Equal(t, 1, stList.Total)
	require.Len(t, stList.Stories, 1)
	assert.Equal(t, s1, stList.Stories[0].ID)

	// Un-dismiss s2 -> status flips back to unread_count=1, is_read=false.
	*curNow = baseNow.Add(4 * time.Minute)
	require.Equal(t, http.StatusOK, doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(s2)+"/state", `{"dismissed":false}`).Code)

	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/status", "")
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &stResp))
	assert.False(t, stResp.IsRead)
	assert.Equal(t, 1, stResp.UnreadCount)

	// POST /api/editions/{id}/read (read:true) preserves dismissed_at on s0 while marking active s2 read.
	*curNow = baseNow.Add(5 * time.Minute)
	rec = doReq(t, srv.Handler(), http.MethodPost, "/api/editions/"+itoa(ed2ID)+"/read", `{"read":true}`)
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

	var s0Detail storyDetailResponse
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/stories/"+itoa(s0), "")
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &s0Detail))
	require.NotNil(t, s0Detail.Story)
	assert.NotNil(t, s0Detail.Story.DismissedAt)
	assert.Nil(t, s0Detail.Story.ReadAt)

	// POST /api/editions/{id}/read (read:false) resets BOTH read_at and dismissed_at on all stories.
	rec = doReq(t, srv.Handler(), http.MethodPost, "/api/editions/"+itoa(ed2ID)+"/read", `{"read":false}`)
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

	var readRes db.SetEditionReadResult
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &readRes))
	assert.Nil(t, readRes.ReadAt)
	assert.Equal(t, 3, readRes.UnreadCount)

	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/stories/"+itoa(s0), "")
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &s0Detail))
	require.NotNil(t, s0Detail.Story)
	assert.Nil(t, s0Detail.Story.DismissedAt)
	assert.Nil(t, s0Detail.Story.ReadAt)
}

func itoa(n int64) string {
	return strconv.FormatInt(n, 10)
}
