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

	"newswatcher/internal/db/sqlcgen"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// ErrNotFound is returned when a requested entity does not exist in SQLite.
var ErrNotFound = sql.ErrNoRows

// Store wraps SQLite persistence for Newswatcher.
type Store struct {
	sql *sql.DB
	q   *sqlcgen.Queries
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

// StoryInput holds a story ready to be persisted inside an edition.
type StoryInput struct {
	Topic        string
	Importance   string
	Rank         int
	Title        string
	Hook         string
	Summary      string
	WhyItMatters string
	Sources      []Source
	Tags         []string
}

// SaveEditionInput bundles an edition, its collected source count, and its curated stories for atomic persistence.
type SaveEditionInput struct {
	Domain      string
	Date        string
	GeneratedAt time.Time
	Status      string
	ModelUsed   string
	RawCount    int
	Stories     []StoryInput
}

// SaveEditionResult reports persisted identifiers and counts.
type SaveEditionResult struct {
	EditionID      int64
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

	store := &Store{
		sql: sqlDB,
		q:   sqlcgen.New(sqlDB),
	}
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
	rows, err := s.q.RecentStoryTitles(ctx, sqlcgen.RecentStoryTitlesParams{
		Domain:       domain,
		BeforeDate:   beforeDate,
		LookbackDays: int64(lookbackDays),
	})
	if err != nil {
		return nil, fmt.Errorf("query recent story titles: %w", err)
	}

	out := make([]RecentStory, 0, len(rows))
	for _, r := range rows {
		out = append(out, RecentStory{
			Date:  r.Date,
			Topic: r.Topic,
			Title: r.Title,
		})
	}
	return out, nil
}

// SaveEdition atomically upserts an edition and replaces its stories.
func (s *Store) SaveEdition(ctx context.Context, in SaveEditionInput) (SaveEditionResult, error) {
	tx, err := s.sql.BeginTx(ctx, nil)
	if err != nil {
		return SaveEditionResult{}, fmt.Errorf("begin SaveEdition tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	qtx := s.q.WithTx(tx)

	genAt := in.GeneratedAt.UTC()
	if genAt.IsZero() {
		genAt = time.Now().UTC()
	}

	editionID, err := qtx.UpsertEdition(ctx, sqlcgen.UpsertEditionParams{
		Domain:      in.Domain,
		Date:        in.Date,
		GeneratedAt: genAt.Format(time.RFC3339),
		Status:      in.Status,
		ModelUsed:   in.ModelUsed,
		RawCount:    int64(in.RawCount),
	})
	if err != nil {
		return SaveEditionResult{}, fmt.Errorf("upsert edition (%s, %s): %w", in.Domain, in.Date, err)
	}

	if err := qtx.DeleteStoriesByEdition(ctx, editionID); err != nil {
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

		tags := st.Tags
		if tags == nil {
			tags = []string{}
		}
		tagsJSON, err := json.Marshal(tags)
		if err != nil {
			return SaveEditionResult{}, fmt.Errorf("marshal tags for %q: %w", st.Title, err)
		}

		if err := qtx.InsertStory(ctx, sqlcgen.InsertStoryParams{
			EditionID:    editionID,
			Domain:       in.Domain,
			Topic:        st.Topic,
			Importance:   st.Importance,
			Rank:         int64(st.Rank),
			Title:        st.Title,
			Hook:         st.Hook,
			Summary:      st.Summary,
			WhyItMatters: st.WhyItMatters,
			SourcesJson:  string(sourcesJSON),
			TagsJson:     string(tagsJSON),
		}); err != nil {
			return SaveEditionResult{}, fmt.Errorf("insert story %q: %w", st.Title, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return SaveEditionResult{}, fmt.Errorf("commit SaveEdition tx: %w", err)
	}

	return SaveEditionResult{
		EditionID:      editionID,
		StoriesCreated: len(in.Stories),
	}, nil
}

// InsertRunLog persists a pipeline execution audit row.
func (s *Store) InsertRunLog(ctx context.Context, log RunLog) (int64, error) {
	usageJSON := log.TokenUsageJSON
	if strings.TrimSpace(usageJSON) == "" {
		usageJSON = "{}"
	}
	id, err := s.q.InsertRunLog(ctx, sqlcgen.InsertRunLogParams{
		Domain:         log.Domain,
		StartedAt:      log.StartedAt.UTC().Format(time.RFC3339),
		FinishedAt:     log.FinishedAt.UTC().Format(time.RFC3339),
		Status:         log.Status,
		ItemsFetched:   int64(log.ItemsFetched),
		StoriesCreated: int64(log.StoriesCreated),
		ModelUsed:      log.ModelUsed,
		TokenUsageJson: usageJSON,
		ErrorText:      log.ErrorText,
	})
	if err != nil {
		return 0, fmt.Errorf("insert run_log: %w", err)
	}
	return id, nil
}

// GetEditionByDate returns an edition and its ordered stories for a (domain, date) pair.
func (s *Store) GetEditionByDate(ctx context.Context, domain, date string) (*Edition, []Story, error) {
	row, err := s.q.GetEditionByDate(ctx, sqlcgen.GetEditionByDateParams{
		Domain: domain,
		Date:   date,
	})
	if err != nil {
		return nil, nil, err
	}
	ed, err := mapEdition(row)
	if err != nil {
		return nil, nil, err
	}

	storyRows, err := s.q.ListStoriesByEdition(ctx, ed.ID)
	if err != nil {
		return nil, nil, fmt.Errorf("query stories for edition %d: %w", ed.ID, err)
	}

	stories := make([]Story, 0, len(storyRows))
	for _, r := range storyRows {
		st, err := mapStoryFields(
			r.ID, r.EditionID, ed.Date, r.Domain, r.Topic, r.Importance, r.Rank,
			r.Title, r.Hook, r.Summary, r.WhyItMatters,
			r.SourcesJson, r.TagsJson,
			r.FirstViewedAt, r.LastViewedAt, r.ReadAt, r.DismissedAt, r.SavedAt,
			r.Feedback, r.FeedbackReason,
		)
		if err != nil {
			return nil, nil, err
		}
		stories = append(stories, st)
	}
	return &ed, stories, nil
}

// ListRunLogs returns the most recent run logs for a domain.
func (s *Store) ListRunLogs(ctx context.Context, domain string, limit int) ([]RunLog, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.q.ListRunLogs(ctx, sqlcgen.ListRunLogsParams{
		Domain: domain,
		Limit:  int64(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("query run_logs: %w", err)
	}

	logs := make([]RunLog, 0, len(rows))
	for _, r := range rows {
		startedAt, _ := time.Parse(time.RFC3339, r.StartedAt)
		finishedAt, _ := time.Parse(time.RFC3339, r.FinishedAt)
		logs = append(logs, RunLog{
			ID:             r.ID,
			Domain:         r.Domain,
			StartedAt:      startedAt,
			FinishedAt:     finishedAt,
			Status:         r.Status,
			ItemsFetched:   int(r.ItemsFetched),
			StoriesCreated: int(r.StoriesCreated),
			ModelUsed:      r.ModelUsed,
			TokenUsageJSON: r.TokenUsageJson,
			ErrorText:      r.ErrorText,
		})
	}
	return logs, nil
}

func mapEdition(row sqlcgen.Edition) (Edition, error) {
	genAt, err := time.Parse(time.RFC3339, row.GeneratedAt)
	if err != nil {
		return Edition{}, fmt.Errorf("parse edition generated_at: %w", err)
	}
	return Edition{
		ID:          row.ID,
		Domain:      row.Domain,
		Date:        row.Date,
		GeneratedAt: genAt,
		Status:      row.Status,
		ModelUsed:   row.ModelUsed,
		RawCount:    int(row.RawCount),
		ReadAt:      parseNullTime(row.ReadAt),
	}, nil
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
