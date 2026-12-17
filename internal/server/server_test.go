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
				Name:     "Tech Briefing",
				Language: "fr",
				Topics: []config.TopicConfig{
					{ID: "ia", Name: "Artificial Intelligence", Description: "AI", Priority: 1},
					{ID: "dev", Name: "Software Development", Description: "Dev", Priority: 2},
					{
						ID:             "secu",
						Name:           "Security",
						Description:    "Security",
						MaxStories:     2,
						ExcludeFromTop: true,
						Guidelines:     []string{"Internal prompt rule that must not leak."},
					},
				},
			},
			"alpha": {
				Name:     "Alpha Watch",
				Language: "", // verify fallback to "en"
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

func assertAPIError(t *testing.T, rec *httptest.ResponseRecorder, expectedStatus int, expectedCode string) {
	t.Helper()
	assert.Equal(t, expectedStatus, rec.Code, "body=%s", rec.Body.String())
	assertJSONContentType(t, rec)
	var payload struct {
		Code  string `json:"code"`
		Error string `json:"error"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload), "body=%s", rec.Body.String())
	assert.Equal(t, expectedCode, payload.Code, "body=%s", rec.Body.String())
	assert.NotEmpty(t, payload.Error, "body=%s", rec.Body.String())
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
		RawCount:    1,
		Stories: []db.StoryInput{
			{
				Topic:        "dev",
				Importance:   "top",
				Rank:         1,
				Title:        "Go 1.27 released",
				Hook:         "Standard library improvements.",
				Summary:      "Go 1.27 summary.",
				WhyItMatters: "Faster builds.",
				Sources:      []db.Source{{Title: "Go Blog", URL: "https://go.dev/blog/1.27", Domain: "go.dev"}},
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
		RawCount:    2,
		Stories: []db.StoryInput{
			{
				Topic:        "ia",
				Importance:   "top",
				Rank:         1,
				Title:        "Gemini 4 launches",
				Hook:         "Grounding + strict JSON.",
				Summary:      "Gemini 4 summary.",
				WhyItMatters: "Reliable briefing runs.",
				Sources:      []db.Source{{Title: "Google Blog", URL: "https://blog.google/gemini", Domain: "blog.google"}},
				Tags:         []string{"gemini", "ai"},
			},
			{
				Topic:        "secu",
				Importance:   "top",
				Rank:         2,
				Title:        "Critical CVE without sources",
				Hook:         "Important alert.",
				Summary:      "Advisory details.",
				WhyItMatters: "Immediate action.",
				Sources:      nil,
				Tags:         nil,
			},
			{
				Topic:        "dev",
				Importance:   "brief",
				Rank:         3,
				Title:        "Brief dev note",
				Hook:         "Short developer update.",
				Summary:      "Short summary.",
				WhyItMatters: "Good to know.",
				Sources:      []db.Source{},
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
	assert.Equal(t, "Europe/Paris", meta.Timezone)
	require.Len(t, meta.Domains, 2)
	assert.Equal(t, "alpha", meta.Domains[0].ID)
	assert.Equal(t, "en", meta.Domains[0].Language, "empty domain language must default to en")
	assert.Equal(t, "tech", meta.Domains[1].ID)
	assert.Equal(t, "fr", meta.Domains[1].Language)
	require.Len(t, meta.Domains[1].Topics, 3)
	assert.Equal(t, "ia", meta.Domains[1].Topics[0].ID)
	assert.Equal(t, "secu", meta.Domains[1].Topics[2].ID)
	assert.NotContains(t, rec.Body.String(), "guidelines", "/api/meta must omit internal topic guidelines")
	assert.NotContains(t, rec.Body.String(), "max_stories", "/api/meta must omit internal topic max_stories")
	assert.NotContains(t, rec.Body.String(), "priority", "/api/meta must omit internal topic priority")
	assert.NotContains(t, rec.Body.String(), "exclude_from_top", "/api/meta must omit internal topic exclude_from_top")
	assert.NotContains(t, rec.Body.String(), "Internal prompt rule")

	// Wrong method -> JSON 405 with method_not_allowed code.
	rec = doReq(t, srv.Handler(), http.MethodPost, "/api/meta", "")
	assertAPIError(t, rec, http.StatusMethodNotAllowed, "method_not_allowed")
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

	// Unknown domain -> 400 invalid_domain.
	assertAPIError(t, doReq(t, srv.Handler(), http.MethodGet, "/api/status?domain=unknown", ""), http.StatusBadRequest, "invalid_domain")

	// 3. GET /api/editions on empty DB -> []
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/editions", "")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"editions":[]`)

	// 4. GET /api/editions/latest on empty DB -> 404 edition_not_found
	assertAPIError(t, doReq(t, srv.Handler(), http.MethodGet, "/api/editions/latest", ""), http.StatusNotFound, "edition_not_found")

	// 5. GET /api/items removed -> 404 not_found
	assertAPIError(t, doReq(t, srv.Handler(), http.MethodGet, "/api/items", ""), http.StatusNotFound, "not_found")

	// 6. GET /api/runs on empty DB -> []
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/runs", "")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"runs":[]`)
}

func TestEditionsStatusStoriesAndRuns(t *testing.T) {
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
	assert.Equal(t, "Artificial Intelligence", stResp.TopStories[0].Category)
	assert.Equal(t, "https://blog.google/gemini", stResp.TopStories[0].PrimaryURL)
	assert.Equal(t, "Security", stResp.TopStories[1].Category)
	assert.Empty(t, stResp.TopStories[1].PrimaryURL)

	// GET /api/editions
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/editions?limit=500", "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

	var edList editionsListResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &edList))
	require.Len(t, edList.Editions, 2)
	assert.Equal(t, "2026-12-16", edList.Editions[0].Date)
	assert.Equal(t, "2026-12-15", edList.Editions[1].Date)

	// Invalid limit -> 400 invalid_query
	assertAPIError(t, doReq(t, srv.Handler(), http.MethodGet, "/api/editions?limit=0", ""), http.StatusBadRequest, "invalid_query")

	// GET /api/editions/latest & verify Story JSON fields are present with non-null slices and no raw_item_ids.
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
		"title", "hook", "summary", "why_it_matters", "sources", "tags",
		"first_viewed_at", "last_viewed_at", "read_at", "dismissed_at", "saved_at", "feedback", "feedback_reason",
	}
	for _, key := range requiredKeys {
		assert.Contains(t, rawLatest.Stories[2], key)
	}
	assert.NotContains(t, rawLatest.Stories[2], "raw_item_ids")
	for _, sliceKey := range []string{"sources", "tags"} {
		_, ok := rawLatest.Stories[2][sliceKey].([]any)
		assert.True(t, ok, "expected %q to be JSON array [], got %#v", sliceKey, rawLatest.Stories[2][sliceKey])
	}

	// GET /api/editions/{date} invalid date -> 400 invalid_date, missing date -> 404 edition_not_found, valid -> 200.
	assertAPIError(t, doReq(t, srv.Handler(), http.MethodGet, "/api/editions/not-a-date", ""), http.StatusBadRequest, "invalid_date")
	assertAPIError(t, doReq(t, srv.Handler(), http.MethodGet, "/api/editions/2026-02-30", ""), http.StatusBadRequest, "invalid_date")
	assertAPIError(t, doReq(t, srv.Handler(), http.MethodGet, "/api/editions/2026-12-01", ""), http.StatusNotFound, "edition_not_found")

	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/editions/2026-12-15", "")
	require.Equal(t, http.StatusOK, rec.Code)
	var ed1Detail db.EditionDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &ed1Detail))
	assert.Nil(t, ed1Detail.PrevDate)
	require.NotNil(t, ed1Detail.NextDate)
	assert.Equal(t, "2026-12-16", *ed1Detail.NextDate)

	// GET /api/stories/{id} returns {"story": ...} only (no raw_items).
	storyID := int64(rawLatest.Stories[0]["id"].(float64))
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/stories/"+itoa(storyID), "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

	var rawStoryDetail map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &rawStoryDetail))
	assert.Contains(t, rawStoryDetail, "story")
	assert.NotContains(t, rawStoryDetail, "raw_items")

	var sd storyDetailResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &sd))
	require.NotNil(t, sd.Story)
	assert.Equal(t, "2026-12-16", sd.Story.EditionDate)
	require.Len(t, sd.Story.Sources, 1)
	assert.Equal(t, "blog.google", sd.Story.Sources[0].Domain)

	assertAPIError(t, doReq(t, srv.Handler(), http.MethodGet, "/api/stories/9999", ""), http.StatusNotFound, "story_not_found")
	assertAPIError(t, doReq(t, srv.Handler(), http.MethodGet, "/api/stories/abc", ""), http.StatusBadRequest, "invalid_id")

	// PATCH /api/stories/{id}/state validation & edition read_at synchronization.
	assertAPIError(t, doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/abc/state", `{"read":true}`), http.StatusBadRequest, "invalid_id")
	assertAPIError(t, doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(storyID)+"/state", `{"feedback":"invalid"}`), http.StatusBadRequest, "invalid_patch")
	assertAPIError(t, doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(storyID)+"/state", ""), http.StatusBadRequest, "invalid_patch")
	assertAPIError(t, doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(storyID)+"/state", `{not-json`), http.StatusBadRequest, "invalid_json")
	assertAPIError(t, doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/9999/state", `{"read":true}`), http.StatusNotFound, "story_not_found")
	assert.Equal(t, http.StatusOK, doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(storyID)+"/state", `{}`).Code)

	// Mark all 3 stories of edition 2 read via PATCH -> edition 2 read_at becomes set and /api/status is_read=true.
	for i, stMap := range rawLatest.Stories {
		id := int64(stMap["id"].(float64))
		body := `{"read":true,"viewed":true}`
		if i == 0 {
			body = `{"read":true,"viewed":true,"saved":true,"feedback":"up","feedback_reason":"Relevant"}`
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
	assertAPIError(t, doReq(t, srv.Handler(), http.MethodPost, "/api/editions/abc/read", ""), http.StatusBadRequest, "invalid_id")
	assertAPIError(t, doReq(t, srv.Handler(), http.MethodPost, "/api/editions/"+itoa(ed2ID)+"/read", `{bad`), http.StatusBadRequest, "invalid_json")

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

	assertAPIError(t, doReq(t, srv.Handler(), http.MethodPost, "/api/editions/9999/read", ""), http.StatusNotFound, "edition_not_found")

	// GET /api/stories filters.
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/stories?saved=true&topic=ia&q=gemini", "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

	var stList storiesListResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &stList))
	assert.Equal(t, 1, stList.Total)
	require.Len(t, stList.Stories, 1)
	assert.Equal(t, storyID, stList.Stories[0].ID)

	assertAPIError(t, doReq(t, srv.Handler(), http.MethodGet, "/api/stories?saved=invalid", ""), http.StatusBadRequest, "invalid_query")
	assertAPIError(t, doReq(t, srv.Handler(), http.MethodGet, "/api/stories?importance=urgent", ""), http.StatusBadRequest, "invalid_query")
	assertAPIError(t, doReq(t, srv.Handler(), http.MethodGet, "/api/stories?from=2026-99-99", ""), http.StatusBadRequest, "invalid_date")
	assertAPIError(t, doReq(t, srv.Handler(), http.MethodGet, "/api/stories?to=not-a-date", ""), http.StatusBadRequest, "invalid_date")

	// GET /api/stories with importance, from/to date range, and sources_json substring search.
	rec = doReq(t, srv.Handler(), http.MethodGet, "/api/stories?importance=top&from=2026-12-15&to=2026-12-15&q=GO.DEV", "")
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &stList))
	assert.Equal(t, 1, stList.Total)
	require.Len(t, stList.Stories, 1)
	assert.Equal(t, "2026-12-15", stList.Stories[0].EditionDate)
	assert.Equal(t, "Go 1.27 released", stList.Stories[0].Title)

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

	assertAPIError(t, doReq(t, srvNoStatic.Handler(), http.MethodGet, "/api/does-not-exist", ""), http.StatusNotFound, "not_found")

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

	// Unmatched /api and /api/* MUST return JSON 404 with code not_found, NEVER SPA HTML.
	for _, apiPath := range []string{"/api", "/api/", "/api/items", "/api/unknown", "/api/editions/2026-12-16/unknown"} {
		rec = doReq(t, srv.Handler(), http.MethodGet, apiPath, "")
		assertAPIError(t, rec, http.StatusNotFound, "not_found")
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

	// Reject read:true + dismissed:true with HTTP 400 invalid_patch.
	rec = doReq(t, srv.Handler(), http.MethodPatch, "/api/stories/"+itoa(s0)+"/state", `{"read":true,"dismissed":true}`)
	assertAPIError(t, rec, http.StatusBadRequest, "invalid_patch")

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
