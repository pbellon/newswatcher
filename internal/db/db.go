package db

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// ErrNotFound is returned when a requested entity does not exist in SQLite.
var ErrNotFound = sql.ErrNoRows

// Store wraps SQLite persistence for Newswatcher.
type Store struct {
	sql *sql.DB
}

// Source represents a clean, user-facing citation attached to a story.
type Source struct {
	Title  string `json:"title"`
	URL    string `json:"url"`
	Domain string `json:"domain"`
}

// Edition represents a single daily generated briefing for a domain.
type Edition struct {
	ID          int64      `json:"id"`
	Domain      string     `json:"domain"`
	Date        string     `json:"date"`
	GeneratedAt time.Time  `json:"generated_at"`
	Status      string     `json:"status"`
	ModelUsed   string     `json:"model_used"`
	RawCount    int        `json:"raw_count"`
	ReadAt      *time.Time `json:"read_at,omitempty"`
}

// RawItem represents a source URL collected via grounding or (later) RSS.
type RawItem struct {
	ID           int64      `json:"id"`
	Domain       string     `json:"domain"`
	Topic        string     `json:"topic"`
	SourceKind   string     `json:"source_kind"`
	SourceName   string     `json:"source_name"`
	URL          string     `json:"url"`
	CanonicalURL string     `json:"canonical_url"`
	GUID         string     `json:"guid,omitempty"`
	Title        string     `json:"title"`
	Excerpt      string     `json:"excerpt"`
	PublishedAt  *time.Time `json:"published_at"`
	FetchedAt    time.Time  `json:"fetched_at"`
	EditionID    *int64     `json:"edition_id"`
}

// Story represents one curated news item inside an Edition.
type Story struct {
	ID             int64      `json:"id"`
	EditionID      int64      `json:"edition_id"`
	EditionDate    string     `json:"edition_date"`
	Domain         string     `json:"domain"`
	Topic          string     `json:"topic"`
	Importance     string     `json:"importance"`
	Rank           int        `json:"rank"`
	Title          string     `json:"title"`
	Hook           string     `json:"hook"`
	Summary        string     `json:"summary"`
	WhyItMatters   string     `json:"why_it_matters"`
	Sources        []Source   `json:"sources"`
	RawItemIDs     []int64    `json:"raw_item_ids"`
	Tags           []string   `json:"tags"`
	FirstViewedAt  *time.Time `json:"first_viewed_at"`
	LastViewedAt   *time.Time `json:"last_viewed_at"`
	ReadAt         *time.Time `json:"read_at"`
	DismissedAt    *time.Time `json:"dismissed_at"`
	SavedAt        *time.Time `json:"saved_at"`
	Feedback       *string    `json:"feedback"`
	FeedbackReason *string    `json:"feedback_reason"`
}

// RecentStory is a compact summary passed to the LLM for multi-day deduplication.
type RecentStory struct {
	Date  string `json:"date"`
	Topic string `json:"topic"`
	Title string `json:"title"`
}

// RunLog records metadata and token accounting for a single pipeline run.
type RunLog struct {
	ID             int64     `json:"id"`
	Domain         string    `json:"domain"`
	StartedAt      time.Time `json:"started_at"`
	FinishedAt     time.Time `json:"finished_at"`
	Status         string    `json:"status"`
	ItemsFetched   int       `json:"items_fetched"`
	StoriesCreated int       `json:"stories_created"`
	ModelUsed      string    `json:"model_used"`
	TokenUsageJSON string    `json:"token_usage_json"`
	ErrorText      string    `json:"error_text,omitempty"`
}

// StoryInput holds a story ready to be saved alongside references to raw item URLs.
type StoryInput struct {
	Topic        string
	Importance   string
	Rank         int
	Title        string
	Hook         string
	Summary      string
	WhyItMatters string
	Sources      []Source
	RawURLs      []string
	Tags         []string
}

// SaveEditionInput bundles an edition, its raw items, and its curated stories for atomic persistence.
type SaveEditionInput struct {
	Domain      string
	Date        string
	GeneratedAt time.Time
	Status      string
	ModelUsed   string
	RawItems    []RawItem
	Stories     []StoryInput
}

// SaveEditionResult reports persisted identifiers and counts.
type SaveEditionResult struct {
	EditionID      int64
	RawItemsSaved  int
	StoriesCreated int
}

// Open initializes SQLite with WAL mode and runs embedded migrations.
func Open(path string) (*Store, error) {
	if path != ":memory:" && !strings.HasPrefix(path, "file:") {
		dir := filepath.Dir(path)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o750); err != nil {
				return nil, fmt.Errorf("create db directory %q: %w", dir, err)
			}
		}
	}

	dsn := buildDSN(path)
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %q: %w", path, err)
	}
	// Single connection keeps SQLite writes serialization-free and works cleanly with :memory:.
	sqlDB.SetMaxOpenConns(1)

	if err := sqlDB.Ping(); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping sqlite %q: %w", path, err)
	}

	store := &Store{sql: sqlDB}
	if err := store.migrate(context.Background()); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	return store, nil
}

func buildDSN(path string) string {
	params := url.Values{}
	params.Add("_pragma", "busy_timeout(5000)")
	params.Add("_pragma", "foreign_keys(1)")
	params.Add("_pragma", "synchronous(NORMAL)")
	if path != ":memory:" {
		params.Add("_pragma", "journal_mode(WAL)")
	}
	if strings.HasPrefix(path, "file:") {
		sep := "?"
		if strings.Contains(path, "?") {
			sep = "&"
		}
		return path + sep + params.Encode()
	}
	if path == ":memory:" {
		return "file::memory:?" + params.Encode()
	}
	return "file:" + path + "?" + params.Encode()
}

// Close closes the underlying SQLite handle.
func (s *Store) Close() error {
	if s == nil || s.sql == nil {
		return nil
	}
	return s.sql.Close()
}

// DB exposes the underlying *sql.DB for advanced queries or tests.
func (s *Store) DB() *sql.DB {
	return s.sql
}

func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.sql.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			applied_at TEXT NOT NULL
		)
	`); err != nil {
		return fmt.Errorf("init schema_migrations: %w", err)
	}

	entries, err := fs.ReadDir(migrationsFS, "migrations")
	if err != nil {
		return fmt.Errorf("read embedded migrations: %w", err)
	}

	type migration struct {
		version int
		name    string
	}
	var migs []migration
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		prefix, _, ok := strings.Cut(e.Name(), "_")
		if !ok {
			return fmt.Errorf("invalid migration filename %q", e.Name())
		}
		ver, err := strconv.Atoi(prefix)
		if err != nil {
			return fmt.Errorf("invalid migration version in %q: %w", e.Name(), err)
		}
		migs = append(migs, migration{version: ver, name: e.Name()})
	}
	sort.Slice(migs, func(i, j int) bool { return migs[i].version < migs[j].version })

	for _, m := range migs {
		var exists int
		err := s.sql.QueryRowContext(ctx, `SELECT 1 FROM schema_migrations WHERE version = ?`, m.version).Scan(&exists)
		if err == nil {
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("check migration %d: %w", m.version, err)
		}

		body, err := migrationsFS.ReadFile("migrations/" + m.name)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", m.name, err)
		}

		tx, err := s.sql.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin migration %d: %w", m.version, err)
		}
		if _, err := tx.ExecContext(ctx, string(body)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply migration %s: %w", m.name, err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`,
			m.version, time.Now().UTC().Format(time.RFC3339),
		); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %d: %w", m.version, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d: %w", m.version, err)
		}
	}
	return nil
}

// RecentStoryTitles returns titles from the last lookbackDays editions strictly before beforeDate.
func (s *Store) RecentStoryTitles(ctx context.Context, domain, beforeDate string, lookbackDays int) ([]RecentStory, error) {
	if lookbackDays <= 0 {
		return nil, nil
	}
	rows, err := s.sql.QueryContext(ctx, `
		SELECT e.date, st.topic, st.title
		FROM stories st
		JOIN editions e ON e.id = st.edition_id
		WHERE e.domain = ?
		  AND e.date < ?
		  AND e.id IN (
			SELECT id FROM editions
			WHERE domain = ? AND date < ?
			ORDER BY date DESC
			LIMIT ?
		  )
		ORDER BY e.date DESC, st.rank ASC
	`, domain, beforeDate, domain, beforeDate, lookbackDays)
	if err != nil {
		return nil, fmt.Errorf("query recent story titles: %w", err)
	}
	defer rows.Close()

	var out []RecentStory
	for rows.Next() {
		var r RecentStory
		if err := rows.Scan(&r.Date, &r.Topic, &r.Title); err != nil {
			return nil, fmt.Errorf("scan recent story title: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SaveEdition atomically upserts an edition, upserts its raw_items, and replaces its stories.
func (s *Store) SaveEdition(ctx context.Context, in SaveEditionInput) (SaveEditionResult, error) {
	tx, err := s.sql.BeginTx(ctx, nil)
	if err != nil {
		return SaveEditionResult{}, fmt.Errorf("begin SaveEdition tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	genAt := in.GeneratedAt.UTC()
	if genAt.IsZero() {
		genAt = time.Now().UTC()
	}

	var editionID int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO editions (domain, date, generated_at, status, model_used, raw_count)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(domain, date) DO UPDATE SET
			generated_at = excluded.generated_at,
			status = excluded.status,
			model_used = excluded.model_used,
			raw_count = excluded.raw_count
		RETURNING id
	`, in.Domain, in.Date, genAt.Format(time.RFC3339), in.Status, in.ModelUsed, len(in.RawItems)).Scan(&editionID)
	if err != nil {
		return SaveEditionResult{}, fmt.Errorf("upsert edition (%s, %s): %w", in.Domain, in.Date, err)
	}

	rawIDByURL := make(map[string]int64, len(in.RawItems))
	uniqueRawIDs := make(map[int64]struct{}, len(in.RawItems))
	for _, item := range in.RawItems {
		if strings.TrimSpace(item.URL) == "" {
			continue
		}
		canonical := item.CanonicalURL
		if canonical == "" {
			canonical = item.URL
		}
		fetched := item.FetchedAt.UTC()
		if fetched.IsZero() {
			fetched = genAt
		}
		var pubAt any
		if item.PublishedAt != nil && !item.PublishedAt.IsZero() {
			pubAt = item.PublishedAt.UTC().Format(time.RFC3339)
		}

		var rawID int64
		err = tx.QueryRowContext(ctx, `
			INSERT INTO raw_items (
				domain, topic, source_kind, source_name, url, canonical_url,
				guid, title, excerpt, published_at, fetched_at, edition_id
			)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(url) DO UPDATE SET
				canonical_url = excluded.canonical_url,
				title = CASE WHEN excluded.title != '' THEN excluded.title ELSE raw_items.title END,
				fetched_at = excluded.fetched_at,
				edition_id = COALESCE(raw_items.edition_id, excluded.edition_id)
			RETURNING id
		`,
			in.Domain,
			item.Topic,
			item.SourceKind,
			item.SourceName,
			item.URL,
			canonical,
			item.GUID,
			item.Title,
			item.Excerpt,
			pubAt,
			fetched.Format(time.RFC3339),
			editionID,
		).Scan(&rawID)
		if err != nil {
			return SaveEditionResult{}, fmt.Errorf("upsert raw_item %q: %w", item.URL, err)
		}
		rawIDByURL[item.URL] = rawID
		rawIDByURL[canonical] = rawID
		uniqueRawIDs[rawID] = struct{}{}
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM stories WHERE edition_id = ?`, editionID); err != nil {
		return SaveEditionResult{}, fmt.Errorf("clear prior stories for edition %d: %w", editionID, err)
	}

	for _, st := range in.Stories {
		sources := st.Sources
		if sources == nil {
			sources = []Source{}
		}
		sourcesJSON, err := json.Marshal(sources)
		if err != nil {
			return SaveEditionResult{}, fmt.Errorf("marshal sources for %q: %w", st.Title, err)
		}

		rawIDs := make([]int64, 0, len(st.RawURLs))
		seenID := make(map[int64]struct{}, len(st.RawURLs))
		for _, u := range st.RawURLs {
			if id, ok := rawIDByURL[u]; ok {
				if _, dup := seenID[id]; !dup {
					seenID[id] = struct{}{}
					rawIDs = append(rawIDs, id)
				}
			}
		}
		rawIDsJSON, err := json.Marshal(rawIDs)
		if err != nil {
			return SaveEditionResult{}, fmt.Errorf("marshal raw_item_ids for %q: %w", st.Title, err)
		}

		tags := st.Tags
		if tags == nil {
			tags = []string{}
		}
		tagsJSON, err := json.Marshal(tags)
		if err != nil {
			return SaveEditionResult{}, fmt.Errorf("marshal tags for %q: %w", st.Title, err)
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO stories (
				edition_id, domain, topic, importance, rank,
				title, hook, summary, why_it_matters,
				sources_json, raw_item_ids_json, tags_json
			)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`,
			editionID,
			in.Domain,
			st.Topic,
			st.Importance,
			st.Rank,
			st.Title,
			st.Hook,
			st.Summary,
			st.WhyItMatters,
			string(sourcesJSON),
			string(rawIDsJSON),
			string(tagsJSON),
		); err != nil {
			return SaveEditionResult{}, fmt.Errorf("insert story %q: %w", st.Title, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return SaveEditionResult{}, fmt.Errorf("commit SaveEdition tx: %w", err)
	}

	return SaveEditionResult{
		EditionID:      editionID,
		RawItemsSaved:  len(uniqueRawIDs),
		StoriesCreated: len(in.Stories),
	}, nil
}

// InsertRunLog persists a pipeline execution audit row.
func (s *Store) InsertRunLog(ctx context.Context, log RunLog) (int64, error) {
	usageJSON := log.TokenUsageJSON
	if strings.TrimSpace(usageJSON) == "" {
		usageJSON = "{}"
	}
	var id int64
	err := s.sql.QueryRowContext(ctx, `
		INSERT INTO run_logs (
			domain, started_at, finished_at, status,
			items_fetched, stories_created, model_used, token_usage_json, error_text
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		RETURNING id
	`,
		log.Domain,
		log.StartedAt.UTC().Format(time.RFC3339),
		log.FinishedAt.UTC().Format(time.RFC3339),
		log.Status,
		log.ItemsFetched,
		log.StoriesCreated,
		log.ModelUsed,
		usageJSON,
		log.ErrorText,
	).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("insert run_log: %w", err)
	}
	return id, nil
}

// GetEditionByDate returns an edition and its ordered stories for a (domain, date) pair.
func (s *Store) GetEditionByDate(ctx context.Context, domain, date string) (*Edition, []Story, error) {
	var ed Edition
	var genAtStr string
	var readAtStr sql.NullString
	err := s.sql.QueryRowContext(ctx, `
		SELECT id, domain, date, generated_at, status, model_used, raw_count, read_at
		FROM editions
		WHERE domain = ? AND date = ?
	`, domain, date).Scan(
		&ed.ID, &ed.Domain, &ed.Date, &genAtStr, &ed.Status, &ed.ModelUsed, &ed.RawCount, &readAtStr,
	)
	if err != nil {
		return nil, nil, err
	}
	ed.GeneratedAt, err = time.Parse(time.RFC3339, genAtStr)
	if err != nil {
		return nil, nil, fmt.Errorf("parse edition generated_at: %w", err)
	}
	ed.ReadAt = parseNullTime(readAtStr)

	rows, err := s.sql.QueryContext(ctx, `
		SELECT id, edition_id, domain, topic, importance, rank,
		       title, hook, summary, why_it_matters,
		       sources_json, raw_item_ids_json, tags_json,
		       first_viewed_at, last_viewed_at, read_at, dismissed_at, saved_at,
		       feedback, feedback_reason
		FROM stories
		WHERE edition_id = ?
		ORDER BY
			CASE importance WHEN 'top' THEN 0 WHEN 'standard' THEN 1 ELSE 2 END,
			rank ASC,
			id ASC
	`, ed.ID)
	if err != nil {
		return nil, nil, fmt.Errorf("query stories for edition %d: %w", ed.ID, err)
	}
	defer rows.Close()

	stories := make([]Story, 0)
	for rows.Next() {
		var st Story
		var sourcesJSON, rawIDsJSON, tagsJSON string
		var firstViewed, lastViewed, readAt, dismissedAt, savedAt, feedback, feedbackReason sql.NullString
		if err := rows.Scan(
			&st.ID, &st.EditionID, &st.Domain, &st.Topic, &st.Importance, &st.Rank,
			&st.Title, &st.Hook, &st.Summary, &st.WhyItMatters,
			&sourcesJSON, &rawIDsJSON, &tagsJSON,
			&firstViewed, &lastViewed, &readAt, &dismissedAt, &savedAt,
			&feedback, &feedbackReason,
		); err != nil {
			return nil, nil, fmt.Errorf("scan story: %w", err)
		}
		st.EditionDate = ed.Date
		if err := populateStoryJSONFields(&st, sourcesJSON, rawIDsJSON, tagsJSON); err != nil {
			return nil, nil, err
		}
		st.FirstViewedAt = parseNullTime(firstViewed)
		st.LastViewedAt = parseNullTime(lastViewed)
		st.ReadAt = parseNullTime(readAt)
		st.DismissedAt = parseNullTime(dismissedAt)
		st.SavedAt = parseNullTime(savedAt)
		if feedback.Valid {
			v := feedback.String
			st.Feedback = &v
		}
		if feedbackReason.Valid {
			v := feedbackReason.String
			st.FeedbackReason = &v
		}
		stories = append(stories, st)
	}
	return &ed, stories, rows.Err()
}

// ListRunLogs returns the most recent run logs for a domain.
func (s *Store) ListRunLogs(ctx context.Context, domain string, limit int) ([]RunLog, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.sql.QueryContext(ctx, `
		SELECT id, domain, started_at, finished_at, status,
		       items_fetched, stories_created, model_used, token_usage_json, error_text
		FROM run_logs
		WHERE domain = ?
		ORDER BY started_at DESC, id DESC
		LIMIT ?
	`, domain, limit)
	if err != nil {
		return nil, fmt.Errorf("query run_logs: %w", err)
	}
	defer rows.Close()

	var logs []RunLog
	for rows.Next() {
		var l RunLog
		var startedStr, finishedStr string
		if err := rows.Scan(
			&l.ID, &l.Domain, &startedStr, &finishedStr, &l.Status,
			&l.ItemsFetched, &l.StoriesCreated, &l.ModelUsed, &l.TokenUsageJSON, &l.ErrorText,
		); err != nil {
			return nil, fmt.Errorf("scan run_log: %w", err)
		}
		l.StartedAt, _ = time.Parse(time.RFC3339, startedStr)
		l.FinishedAt, _ = time.Parse(time.RFC3339, finishedStr)
		logs = append(logs, l)
	}
	return logs, rows.Err()
}

func parseNullTime(ns sql.NullString) *time.Time {
	if !ns.Valid || ns.String == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, ns.String)
	if err != nil {
		return nil
	}
	return &t
}
