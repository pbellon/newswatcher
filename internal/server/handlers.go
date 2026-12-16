package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"newswatcher/internal/config"
	"newswatcher/internal/db"
)

const maxJSONBodyBytes = 1 << 20 // 1 MiB

// --- Response types ---

type metaResponse struct {
	DefaultDomain string           `json:"default_domain"`
	Domains       []metaDomainItem `json:"domains"`
}

type metaDomainItem struct {
	ID       string               `json:"id"`
	Name     string               `json:"name"`
	Language string               `json:"language"`
	Topics   []config.TopicConfig `json:"topics"`
}

type statusTopStory struct {
	ID         int64  `json:"id"`
	Topic      string `json:"topic"`
	Category   string `json:"category"`
	Title      string `json:"title"`
	Hook       string `json:"hook"`
	PrimaryURL string `json:"primary_url"`
}

type statusResponse struct {
	EditionID    *int64           `json:"edition_id"`
	Domain       string           `json:"domain"`
	Date         *string          `json:"date"`
	GeneratedAt  *time.Time       `json:"generated_at"`
	Status       *string          `json:"status"`
	TotalStories int              `json:"total_stories"`
	UnreadCount  int              `json:"unread_count"`
	IsRead       bool             `json:"is_read"`
	TopStories   []statusTopStory `json:"top_stories"`
}

type editionsListResponse struct {
	Editions []db.EditionSummary `json:"editions"`
}

type storyDetailResponse struct {
	Story    *db.Story    `json:"story"`
	RawItems []db.RawItem `json:"raw_items"`
}

type storiesListResponse struct {
	Stories []db.Story `json:"stories"`
	Total   int        `json:"total"`
}

type storyPatchResponse struct {
	Story *db.Story `json:"story"`
}

type itemsListResponse struct {
	Items            []db.RawItem `json:"items"`
	Total            int          `json:"total"`
	AvailableSources []string     `json:"available_sources"`
}

type runTokenUsage struct {
	PromptTokens    int `json:"prompt_tokens"`
	CandidateTokens int `json:"candidate_tokens"`
	ThoughtTokens   int `json:"thought_tokens"`
	TotalTokens     int `json:"total_tokens"`
	SearchQueries   int `json:"search_queries"`
}

type runItemResponse struct {
	ID             int64         `json:"id"`
	Domain         string        `json:"domain"`
	StartedAt      time.Time     `json:"started_at"`
	FinishedAt     time.Time     `json:"finished_at"`
	DurationMs     int64         `json:"duration_ms"`
	Status         string        `json:"status"`
	ItemsFetched   int           `json:"items_fetched"`
	StoriesCreated int           `json:"stories_created"`
	ModelUsed      string        `json:"model_used"`
	TokenUsage     runTokenUsage `json:"token_usage"`
	ErrorText      string        `json:"error_text"`
}

type runsListResponse struct {
	Runs []runItemResponse `json:"runs"`
}

// --- Handlers ---

func (s *Server) handleAPINotFound(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotFound, "not found")
}

// 1. GET /api/meta
func (s *Server) handleMeta(w http.ResponseWriter, r *http.Request) {
	ids := make([]string, 0, len(s.cfg.Domains))
	for id := range s.cfg.Domains {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	domains := make([]metaDomainItem, 0, len(ids))
	for _, id := range ids {
		dom := s.cfg.Domains[id]
		lang := dom.Language
		if lang == "" {
			lang = "fr"
		}
		topics := make([]config.TopicConfig, len(dom.Topics))
		copy(topics, dom.Topics)
		domains = append(domains, metaDomainItem{
			ID:       id,
			Name:     dom.Name,
			Language: lang,
			Topics:   topics,
		})
	}

	writeJSON(w, http.StatusOK, metaResponse{
		DefaultDomain: s.cfg.DefaultDomain,
		Domains:       domains,
	})
}

// 2. GET /api/status?domain=<opt>
func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	domainID, domCfg, err := s.cfg.Domain(strings.TrimSpace(r.URL.Query().Get("domain")))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	detail, err := s.store.GetLatestEdition(r.Context(), domainID)
	if errors.Is(err, db.ErrNotFound) {
		writeJSON(w, http.StatusOK, statusResponse{
			EditionID:    nil,
			Domain:       domainID,
			Date:         nil,
			GeneratedAt:  nil,
			Status:       nil,
			TotalStories: 0,
			UnreadCount:  0,
			IsRead:       true,
			TopStories:   make([]statusTopStory, 0),
		})
		return
	}
	if err != nil {
		s.logger.Error("get latest edition for status failed", "domain", domainID, "err", err)
		writeError(w, http.StatusInternalServerError, "failed to load status")
		return
	}

	topicNames := make(map[string]string, len(domCfg.Topics))
	for _, t := range domCfg.Topics {
		topicNames[t.ID] = t.Name
	}

	topStories := make([]statusTopStory, 0)
	for _, st := range detail.Stories {
		if st.Importance != "top" {
			continue
		}
		cat := topicNames[st.Topic]
		if cat == "" {
			cat = st.Topic
		}
		primaryURL := ""
		if len(st.Sources) > 0 {
			primaryURL = st.Sources[0].URL
		}
		topStories = append(topStories, statusTopStory{
			ID:         st.ID,
			Topic:      st.Topic,
			Category:   cat,
			Title:      st.Title,
			Hook:       st.Hook,
			PrimaryURL: primaryURL,
		})
	}

	edID := detail.Edition.ID
	edDate := detail.Edition.Date
	genAt := detail.Edition.GeneratedAt
	edStatus := detail.Edition.Status
	isRead := detail.Edition.ReadAt != nil || detail.Edition.UnreadCount == 0

	writeJSON(w, http.StatusOK, statusResponse{
		EditionID:    &edID,
		Domain:       domainID,
		Date:         &edDate,
		GeneratedAt:  &genAt,
		Status:       &edStatus,
		TotalStories: detail.Edition.StoryCount,
		UnreadCount:  detail.Edition.UnreadCount,
		IsRead:       isRead,
		TopStories:   topStories,
	})
}

// 3. GET /api/editions?domain=<opt>&limit=<default 30, max 100>
func (s *Server) handleListEditions(w http.ResponseWriter, r *http.Request) {
	domainID, _, err := s.cfg.Domain(strings.TrimSpace(r.URL.Query().Get("domain")))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	limit, err := parseLimit(r.URL.Query().Get("limit"), 30, 100)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	editions, err := s.store.ListEditions(r.Context(), domainID, limit)
	if err != nil {
		s.logger.Error("list editions failed", "domain", domainID, "err", err)
		writeError(w, http.StatusInternalServerError, "failed to list editions")
		return
	}
	writeJSON(w, http.StatusOK, editionsListResponse{Editions: editions})
}

// 4a. GET /api/editions/latest?domain=<opt>
func (s *Server) handleLatestEdition(w http.ResponseWriter, r *http.Request) {
	domainID, _, err := s.cfg.Domain(strings.TrimSpace(r.URL.Query().Get("domain")))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	detail, err := s.store.GetLatestEdition(r.Context(), domainID)
	if errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusNotFound, "no edition found")
		return
	}
	if err != nil {
		s.logger.Error("get latest edition failed", "domain", domainID, "err", err)
		writeError(w, http.StatusInternalServerError, "failed to load edition")
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

// 4b. GET /api/editions/{date}?domain=<opt>
func (s *Server) handleEditionByDate(w http.ResponseWriter, r *http.Request) {
	domainID, _, err := s.cfg.Domain(strings.TrimSpace(r.URL.Query().Get("domain")))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	date := r.PathValue("date")
	if !isValidDate(date) {
		writeError(w, http.StatusBadRequest, "invalid date format, expected YYYY-MM-DD")
		return
	}

	detail, err := s.store.GetEditionDetailByDate(r.Context(), domainID, date)
	if errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusNotFound, "edition not found")
		return
	}
	if err != nil {
		s.logger.Error("get edition by date failed", "domain", domainID, "date", date, "err", err)
		writeError(w, http.StatusInternalServerError, "failed to load edition")
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

// 5. POST /api/editions/{id}/read
func (s *Server) handleEditionRead(w http.ResponseWriter, r *http.Request) {
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid edition id")
		return
	}

	readVal := true
	rawBody, err := io.ReadAll(io.LimitReader(r.Body, maxJSONBodyBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read request body")
		return
	}
	if len(rawBody) > maxJSONBodyBytes {
		writeError(w, http.StatusBadRequest, "request body too large")
		return
	}
	if len(bytes.TrimSpace(rawBody)) > 0 {
		var body struct {
			Read *bool `json:"read"`
		}
		if err := decodeStrictJSON(rawBody, &body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
			return
		}
		if body.Read != nil {
			readVal = *body.Read
		}
	}

	res, err := s.store.SetEditionRead(r.Context(), id, readVal, s.now())
	if errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusNotFound, "edition not found")
		return
	}
	if err != nil {
		s.logger.Error("set edition read failed", "edition_id", id, "err", err)
		writeError(w, http.StatusInternalServerError, "failed to update edition read state")
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// 6. GET /api/stories/{id}
func (s *Server) handleStoryByID(w http.ResponseWriter, r *http.Request) {
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid story id")
		return
	}

	story, rawItems, err := s.store.GetStoryByID(r.Context(), id)
	if errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusNotFound, "story not found")
		return
	}
	if err != nil {
		s.logger.Error("get story by id failed", "story_id", id, "err", err)
		writeError(w, http.StatusInternalServerError, "failed to load story")
		return
	}
	writeJSON(w, http.StatusOK, storyDetailResponse{
		Story:    story,
		RawItems: rawItems,
	})
}

// 7. GET /api/stories?domain=<opt>&saved=true&viewed=true&topic=<opt>&importance=<opt>&from=<YYYY-MM-DD>&to=<YYYY-MM-DD>&q=<opt>&limit=<50,200>&offset=<0>
func (s *Server) handleListStories(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	domainID, _, err := s.cfg.Domain(strings.TrimSpace(q.Get("domain")))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	saved, err := parseBoolParam(q.Get("saved"), "saved")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	viewed, err := parseBoolParam(q.Get("viewed"), "viewed")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	importance := strings.TrimSpace(q.Get("importance"))
	if importance != "" {
		switch importance {
		case "top", "standard", "brief":
		default:
			writeError(w, http.StatusBadRequest, `invalid importance parameter, expected "top", "standard", or "brief"`)
			return
		}
	}
	from := strings.TrimSpace(q.Get("from"))
	if from != "" && !isValidDate(from) {
		writeError(w, http.StatusBadRequest, "invalid from date, expected YYYY-MM-DD")
		return
	}
	to := strings.TrimSpace(q.Get("to"))
	if to != "" && !isValidDate(to) {
		writeError(w, http.StatusBadRequest, "invalid to date, expected YYYY-MM-DD")
		return
	}
	limit, err := parseLimit(q.Get("limit"), 50, 200)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	offset, err := parseOffset(q.Get("offset"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	stories, total, err := s.store.ListStories(r.Context(), db.StoryFilter{
		Domain:     domainID,
		Saved:      saved,
		Viewed:     viewed,
		Topic:      strings.TrimSpace(q.Get("topic")),
		Importance: importance,
		From:       from,
		To:         to,
		Query:      strings.TrimSpace(q.Get("q")),
		Limit:      limit,
		Offset:     offset,
	})
	if err != nil {
		s.logger.Error("list stories failed", "domain", domainID, "err", err)
		writeError(w, http.StatusInternalServerError, "failed to list stories")
		return
	}
	writeJSON(w, http.StatusOK, storiesListResponse{
		Stories: stories,
		Total:   total,
	})
}

// 8. PATCH /api/stories/{id}/state
func (s *Server) handlePatchStoryState(w http.ResponseWriter, r *http.Request) {
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid story id")
		return
	}

	rawBody, err := io.ReadAll(io.LimitReader(r.Body, maxJSONBodyBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read request body")
		return
	}
	if len(rawBody) > maxJSONBodyBytes {
		writeError(w, http.StatusBadRequest, "request body too large")
		return
	}
	if len(bytes.TrimSpace(rawBody)) == 0 {
		writeError(w, http.StatusBadRequest, "request body is required")
		return
	}

	var body struct {
		Read           *bool   `json:"read"`
		Dismissed      *bool   `json:"dismissed"`
		Viewed         *bool   `json:"viewed"`
		Saved          *bool   `json:"saved"`
		Feedback       *string `json:"feedback"`
		FeedbackReason *string `json:"feedback_reason"`
	}
	if err := decodeStrictJSON(rawBody, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}

	if body.Read != nil && *body.Read && body.Dismissed != nil && *body.Dismissed {
		writeError(w, http.StatusBadRequest, "read and dismissed cannot both be true")
		return
	}

	if body.Feedback != nil {
		switch *body.Feedback {
		case "", "up", "down":
		default:
			writeError(w, http.StatusBadRequest, `invalid feedback value, expected "up", "down", or ""`)
			return
		}
	}

	updated, err := s.store.UpdateStoryState(r.Context(), id, db.StoryStatePatch{
		Read:           body.Read,
		Dismissed:      body.Dismissed,
		Viewed:         body.Viewed,
		Saved:          body.Saved,
		Feedback:       body.Feedback,
		FeedbackReason: body.FeedbackReason,
	}, s.now())
	if errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusNotFound, "story not found")
		return
	}
	if err != nil {
		s.logger.Error("update story state failed", "story_id", id, "err", err)
		writeError(w, http.StatusInternalServerError, "failed to update story state")
		return
	}
	writeJSON(w, http.StatusOK, storyPatchResponse{Story: updated})
}

// 9. GET /api/items?domain=<opt>&topic=<opt>&source=<opt>&q=<opt>&from=<YYYY-MM-DD>&to=<YYYY-MM-DD>&limit=<100,500>&offset=<0>
func (s *Server) handleListItems(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	domainID, _, err := s.cfg.Domain(strings.TrimSpace(q.Get("domain")))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	from := strings.TrimSpace(q.Get("from"))
	if from != "" && !isValidDate(from) {
		writeError(w, http.StatusBadRequest, "invalid from date, expected YYYY-MM-DD")
		return
	}
	to := strings.TrimSpace(q.Get("to"))
	if to != "" && !isValidDate(to) {
		writeError(w, http.StatusBadRequest, "invalid to date, expected YYYY-MM-DD")
		return
	}
	limit, err := parseLimit(q.Get("limit"), 100, 500)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	offset, err := parseOffset(q.Get("offset"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	items, total, sources, err := s.store.ListRawItems(r.Context(), db.RawItemFilter{
		Domain: domainID,
		Topic:  strings.TrimSpace(q.Get("topic")),
		Source: strings.TrimSpace(q.Get("source")),
		Query:  strings.TrimSpace(q.Get("q")),
		From:   from,
		To:     to,
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		s.logger.Error("list raw items failed", "domain", domainID, "err", err)
		writeError(w, http.StatusInternalServerError, "failed to list items")
		return
	}
	writeJSON(w, http.StatusOK, itemsListResponse{
		Items:            items,
		Total:            total,
		AvailableSources: sources,
	})
}

// 10. GET /api/runs?domain=<opt>&limit=<default 30, max 100>
func (s *Server) handleListRuns(w http.ResponseWriter, r *http.Request) {
	domainID, _, err := s.cfg.Domain(strings.TrimSpace(r.URL.Query().Get("domain")))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	limit, err := parseLimit(r.URL.Query().Get("limit"), 30, 100)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	logs, err := s.store.ListRunLogs(r.Context(), domainID, limit)
	if err != nil {
		s.logger.Error("list run logs failed", "domain", domainID, "err", err)
		writeError(w, http.StatusInternalServerError, "failed to list runs")
		return
	}

	runs := make([]runItemResponse, 0, len(logs))
	for _, l := range logs {
		durMs := l.FinishedAt.Sub(l.StartedAt).Milliseconds()
		if durMs < 0 {
			durMs = 0
		}
		var usage runTokenUsage
		if strings.TrimSpace(l.TokenUsageJSON) != "" {
			_ = json.Unmarshal([]byte(l.TokenUsageJSON), &usage)
		}
		runs = append(runs, runItemResponse{
			ID:             l.ID,
			Domain:         l.Domain,
			StartedAt:      l.StartedAt,
			FinishedAt:     l.FinishedAt,
			DurationMs:     durMs,
			Status:         l.Status,
			ItemsFetched:   l.ItemsFetched,
			StoriesCreated: l.StoriesCreated,
			ModelUsed:      l.ModelUsed,
			TokenUsage:     usage,
			ErrorText:      l.ErrorText,
		})
	}
	writeJSON(w, http.StatusOK, runsListResponse{Runs: runs})
}

// --- JSON & query helpers ---

func writeJSON(w http.ResponseWriter, status int, payload any) {
	buf, err := json.Marshal(payload)
	if err != nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"failed to encode JSON response"}`))
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeStrictJSON(raw []byte, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("unexpected trailing data")
	}
	return nil
}

func parsePositiveID(raw string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, nil
}

func parseLimit(raw string, def, max int) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return def, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("invalid limit %q", raw)
	}
	if n > max {
		return max, nil
	}
	return n, nil
}

func parseOffset(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("invalid offset %q", raw)
	}
	return n, nil
}

func parseBoolParam(raw, name string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "false":
		return false, nil
	case "true":
		return true, nil
	default:
		return false, fmt.Errorf("invalid %s parameter %q, expected true or false", name, raw)
	}
}

func isValidDate(s string) bool {
	if len(s) != 10 {
		return false
	}
	t, err := time.Parse("2006-01-02", s)
	return err == nil && t.Format("2006-01-02") == s
}
