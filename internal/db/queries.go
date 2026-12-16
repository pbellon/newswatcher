package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// EditionSummary is an edition row enriched with story and unread counts for API responses.
type EditionSummary struct {
	ID          int64      `json:"id"`
	Domain      string     `json:"domain"`
	Date        string     `json:"date"`
	GeneratedAt time.Time  `json:"generated_at"`
	Status      string     `json:"status"`
	ModelUsed   string     `json:"model_used"`
	RawCount    int        `json:"raw_count"`
	StoryCount  int        `json:"story_count"`
	UnreadCount int        `json:"unread_count"`
	ReadAt      *time.Time `json:"read_at"`
}

// EditionDetail bundles an edition summary, neighboring edition dates, and its ordered stories.
type EditionDetail struct {
	Edition  EditionSummary `json:"edition"`
	PrevDate *string        `json:"prev_date"`
	NextDate *string        `json:"next_date"`
	Stories  []Story        `json:"stories"`
}

// SetEditionReadResult reports the updated read state of an edition.
type SetEditionReadResult struct {
	EditionID   int64      `json:"edition_id"`
	ReadAt      *time.Time `json:"read_at"`
	UnreadCount int        `json:"unread_count"`
}

// StoryFilter controls filtering and pagination for ListStories.
type StoryFilter struct {
	Domain     string
	Saved      bool
	Viewed     bool
	Topic      string
	Importance string
	From       string
	To         string
	Query      string
	Limit      int
	Offset     int
}

// StoryStatePatch holds partial state updates for a single story.
type StoryStatePatch struct {
	Read           *bool
	Dismissed      *bool
	Viewed         *bool
	Saved          *bool
	Feedback       *string
	FeedbackReason *string
}

// RawItemFilter controls filtering and pagination for ListRawItems.
type RawItemFilter struct {
	Domain string
	Topic  string
	Source string
	Query  string
	From   string
	To     string
	Limit  int
	Offset int
}

// ListEditions returns editions for a domain ordered by date DESC with story/unread counts.
func (s *Store) ListEditions(ctx context.Context, domain string, limit int) ([]EditionSummary, error) {
	if limit <= 0 {
		limit = 30
	}
	rows, err := s.sql.QueryContext(ctx, `
		SELECT
			e.id, e.domain, e.date, e.generated_at, e.status, e.model_used, e.raw_count, e.read_at,
			COUNT(st.id) AS story_count,
			COALESCE(SUM(CASE WHEN st.read_at IS NULL AND st.dismissed_at IS NULL AND st.id IS NOT NULL THEN 1 ELSE 0 END), 0) AS unread_count
		FROM editions e
		LEFT JOIN stories st ON st.edition_id = e.id
		WHERE e.domain = ?
		GROUP BY e.id
		ORDER BY e.date DESC, e.id DESC
		LIMIT ?
	`, domain, limit)
	if err != nil {
		return nil, fmt.Errorf("list editions: %w", err)
	}
	defer rows.Close()

	out := make([]EditionSummary, 0)
	for rows.Next() {
		var ed EditionSummary
		var genAtStr string
		var readAtStr sql.NullString
		if err := rows.Scan(
			&ed.ID, &ed.Domain, &ed.Date, &genAtStr, &ed.Status, &ed.ModelUsed, &ed.RawCount, &readAtStr,
			&ed.StoryCount, &ed.UnreadCount,
		); err != nil {
			return nil, fmt.Errorf("scan edition summary: %w", err)
		}
		ed.GeneratedAt, err = time.Parse(time.RFC3339, genAtStr)
		if err != nil {
			return nil, fmt.Errorf("parse edition generated_at: %w", err)
		}
		ed.ReadAt = parseNullTime(readAtStr)
		out = append(out, ed)
	}
	return out, rows.Err()
}

// GetLatestEdition returns the most recent edition (by date DESC) for a domain, along with
// prev/next dates and ordered stories. Returns ErrNotFound if no edition exists.
func (s *Store) GetLatestEdition(ctx context.Context, domain string) (*EditionDetail, error) {
	var date string
	err := s.sql.QueryRowContext(ctx, `
		SELECT date
		FROM editions
		WHERE domain = ?
		ORDER BY date DESC, id DESC
		LIMIT 1
	`, domain).Scan(&date)
	if err != nil {
		return nil, err
	}
	return s.GetEditionDetailByDate(ctx, domain, date)
}

// GetEditionDetailByDate returns the full edition detail for a (domain, date) pair.
// Returns ErrNotFound if no matching edition exists.
func (s *Store) GetEditionDetailByDate(ctx context.Context, domain, date string) (*EditionDetail, error) {
	ed, stories, err := s.GetEditionByDate(ctx, domain, date)
	if err != nil {
		return nil, err
	}

	unread := 0
	for _, st := range stories {
		if st.ReadAt == nil && st.DismissedAt == nil {
			unread++
		}
	}

	prevDate, err := s.adjacentEditionDate(ctx, domain, date, true)
	if err != nil {
		return nil, err
	}
	nextDate, err := s.adjacentEditionDate(ctx, domain, date, false)
	if err != nil {
		return nil, err
	}

	return &EditionDetail{
		Edition: EditionSummary{
			ID:          ed.ID,
			Domain:      ed.Domain,
			Date:        ed.Date,
			GeneratedAt: ed.GeneratedAt,
			Status:      ed.Status,
			ModelUsed:   ed.ModelUsed,
			RawCount:    ed.RawCount,
			StoryCount:  len(stories),
			UnreadCount: unread,
			ReadAt:      ed.ReadAt,
		},
		PrevDate: prevDate,
		NextDate: nextDate,
		Stories:  stories,
	}, nil
}

func (s *Store) adjacentEditionDate(ctx context.Context, domain, date string, prev bool) (*string, error) {
	query := `SELECT date FROM editions WHERE domain = ? AND date > ? ORDER BY date ASC LIMIT 1`
	if prev {
		query = `SELECT date FROM editions WHERE domain = ? AND date < ? ORDER BY date DESC LIMIT 1`
	}
	var adj string
	err := s.sql.QueryRowContext(ctx, query, domain, date).Scan(&adj)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query adjacent edition date: %w", err)
	}
	return &adj, nil
}

// SetEditionRead marks an edition and all of its stories as read or unread in a transaction.
// Returns ErrNotFound if editionID does not exist.
func (s *Store) SetEditionRead(ctx context.Context, editionID int64, read bool, now time.Time) (*SetEditionReadResult, error) {
	tx, err := s.sql.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin SetEditionRead tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var exists int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM editions WHERE id = ?`, editionID).Scan(&exists); err != nil {
		return nil, err
	}

	if read {
		ts := now.UTC().Format(time.RFC3339)
		if _, err := tx.ExecContext(ctx,
			`UPDATE editions SET read_at = COALESCE(read_at, ?) WHERE id = ?`, ts, editionID,
		); err != nil {
			return nil, fmt.Errorf("mark edition read: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE stories SET read_at = COALESCE(read_at, ?) WHERE edition_id = ? AND dismissed_at IS NULL`, ts, editionID,
		); err != nil {
			return nil, fmt.Errorf("mark edition stories read: %w", err)
		}
	} else {
		if _, err := tx.ExecContext(ctx,
			`UPDATE editions SET read_at = NULL WHERE id = ?`, editionID,
		); err != nil {
			return nil, fmt.Errorf("mark edition unread: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE stories SET read_at = NULL, dismissed_at = NULL WHERE edition_id = ?`, editionID,
		); err != nil {
			return nil, fmt.Errorf("mark edition stories unread: %w", err)
		}
	}

	var readAtStr sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT read_at FROM editions WHERE id = ?`, editionID).Scan(&readAtStr); err != nil {
		return nil, fmt.Errorf("read updated edition read_at: %w", err)
	}
	var unreadCount int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM stories WHERE edition_id = ? AND read_at IS NULL AND dismissed_at IS NULL`, editionID).Scan(&unreadCount); err != nil {
		return nil, fmt.Errorf("count edition unread stories: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit SetEditionRead tx: %w", err)
	}

	return &SetEditionReadResult{
		EditionID:   editionID,
		ReadAt:      parseNullTime(readAtStr),
		UnreadCount: unreadCount,
	}, nil
}

// GetStoryByID returns a single story (with edition_date) and its linked raw_items.
// Returns ErrNotFound if storyID does not exist.
func (s *Store) GetStoryByID(ctx context.Context, storyID int64) (*Story, []RawItem, error) {
	row := s.sql.QueryRowContext(ctx, `
		SELECT st.id, st.edition_id, e.date, st.domain, st.topic, st.importance, st.rank,
		       st.title, st.hook, st.summary, st.why_it_matters,
		       st.sources_json, st.raw_item_ids_json, st.tags_json,
		       st.first_viewed_at, st.last_viewed_at, st.read_at, st.dismissed_at, st.saved_at,
		       st.feedback, st.feedback_reason
		FROM stories st
		JOIN editions e ON e.id = st.edition_id
		WHERE st.id = ?
	`, storyID)

	st, err := scanStoryWithDate(row)
	if err != nil {
		return nil, nil, err
	}

	rawItems, err := s.getRawItemsByIDs(ctx, st.RawItemIDs)
	if err != nil {
		return nil, nil, err
	}

	return &st, rawItems, nil
}

func (s *Store) getRawItemsByIDs(ctx context.Context, ids []int64) ([]RawItem, error) {
	if len(ids) == 0 {
		return make([]RawItem, 0), nil
	}

	placeholders := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}

	query := fmt.Sprintf(`
		SELECT id, domain, topic, source_kind, source_name, url, canonical_url,
		       guid, title, excerpt, published_at, fetched_at, edition_id
		FROM raw_items
		WHERE id IN (%s)
	`, strings.Join(placeholders, ","))

	rows, err := s.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query raw_items by ids: %w", err)
	}
	defer rows.Close()

	byID := make(map[int64]RawItem, len(ids))
	for rows.Next() {
		item, err := scanRawItem(rows)
		if err != nil {
			return nil, err
		}
		byID[item.ID] = item
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]RawItem, 0, len(byID))
	for _, id := range ids {
		if item, ok := byID[id]; ok {
			out = append(out, item)
		}
	}
	return out, nil
}

// ListStories queries stories across editions with optional saved/viewed/topic/search filters.
func (s *Store) ListStories(ctx context.Context, filter StoryFilter) ([]Story, int, error) {
	if filter.Limit <= 0 {
		filter.Limit = 50
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}

	where := []string{"st.domain = ?"}
	args := []any{filter.Domain}

	if filter.Saved {
		where = append(where, "st.saved_at IS NOT NULL")
	}
	if filter.Viewed {
		where = append(where, "(st.last_viewed_at IS NOT NULL OR st.read_at IS NOT NULL) AND st.dismissed_at IS NULL")
	}
	if t := strings.TrimSpace(filter.Topic); t != "" {
		where = append(where, "st.topic = ?")
		args = append(args, t)
	}
	if imp := strings.TrimSpace(filter.Importance); imp != "" {
		where = append(where, "st.importance = ?")
		args = append(args, imp)
	}
	if filter.From != "" {
		where = append(where, "e.date >= ?")
		args = append(args, filter.From)
	}
	if filter.To != "" {
		where = append(where, "e.date <= ?")
		args = append(args, filter.To)
	}
	if q := strings.ToLower(strings.TrimSpace(filter.Query)); q != "" {
		where = append(where, `(
			instr(lower(st.title), ?) > 0
			OR instr(lower(st.hook), ?) > 0
			OR instr(lower(st.summary), ?) > 0
			OR instr(lower(st.why_it_matters), ?) > 0
			OR instr(lower(st.tags_json), ?) > 0
			OR instr(lower(st.sources_json), ?) > 0
		)`)
		args = append(args, q, q, q, q, q, q)
	}

	whereSQL := strings.Join(where, " AND ")

	var total int
	countQuery := `SELECT COUNT(*) FROM stories st JOIN editions e ON e.id = st.edition_id WHERE ` + whereSQL
	if err := s.sql.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count stories: %w", err)
	}

	orderBy := `e.date DESC, CASE st.importance WHEN 'top' THEN 0 WHEN 'standard' THEN 1 ELSE 2 END, st.rank ASC, st.id ASC`
	switch {
	case filter.Saved:
		orderBy = `st.saved_at DESC, st.id DESC`
	case filter.Viewed:
		orderBy = `COALESCE(st.last_viewed_at, st.read_at) DESC, st.id DESC`
	}

	selectQuery := fmt.Sprintf(`
		SELECT st.id, st.edition_id, e.date, st.domain, st.topic, st.importance, st.rank,
		       st.title, st.hook, st.summary, st.why_it_matters,
		       st.sources_json, st.raw_item_ids_json, st.tags_json,
		       st.first_viewed_at, st.last_viewed_at, st.read_at, st.dismissed_at, st.saved_at,
		       st.feedback, st.feedback_reason
		FROM stories st
		JOIN editions e ON e.id = st.edition_id
		WHERE %s
		ORDER BY %s
		LIMIT ? OFFSET ?
	`, whereSQL, orderBy)

	queryArgs := append(append([]any(nil), args...), filter.Limit, filter.Offset)
	rows, err := s.sql.QueryContext(ctx, selectQuery, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list stories: %w", err)
	}
	defer rows.Close()

	stories := make([]Story, 0)
	for rows.Next() {
		st, err := scanStoryWithDate(rows)
		if err != nil {
			return nil, 0, err
		}
		stories = append(stories, st)
	}
	return stories, total, rows.Err()
}

// UpdateStoryState atomically applies partial state changes to a story and synchronizes its
// parent edition's read_at timestamp when all stories become handled (read or dismissed) or
// any story becomes active again.
func (s *Store) UpdateStoryState(ctx context.Context, storyID int64, patch StoryStatePatch, now time.Time) (*Story, error) {
	if patch.Read != nil && *patch.Read && patch.Dismissed != nil && *patch.Dismissed {
		return nil, errors.New("read and dismissed cannot both be true")
	}
	if patch.Feedback != nil {
		switch *patch.Feedback {
		case "", "up", "down":
		default:
			return nil, fmt.Errorf("invalid feedback value %q", *patch.Feedback)
		}
	}

	tx, err := s.sql.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin UpdateStoryState tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var editionID int64
	if err := tx.QueryRowContext(ctx, `SELECT edition_id FROM stories WHERE id = ?`, storyID).Scan(&editionID); err != nil {
		return nil, err
	}

	ts := now.UTC().Format(time.RFC3339)
	setClauses := make([]string, 0, 7)
	args := make([]any, 0, 8)

	readSetNow := patch.Read != nil && *patch.Read
	readClear := (patch.Read != nil && !*patch.Read) || (patch.Dismissed != nil && *patch.Dismissed)
	dismissedSetNow := patch.Dismissed != nil && *patch.Dismissed
	dismissedClear := (patch.Dismissed != nil && !*patch.Dismissed) || (patch.Read != nil && *patch.Read)

	if readSetNow {
		setClauses = append(setClauses, "read_at = COALESCE(read_at, ?)")
		args = append(args, ts)
	} else if readClear {
		setClauses = append(setClauses, "read_at = NULL")
	}

	if dismissedSetNow {
		setClauses = append(setClauses, "dismissed_at = COALESCE(dismissed_at, ?)")
		args = append(args, ts)
	} else if dismissedClear {
		setClauses = append(setClauses, "dismissed_at = NULL")
	}

	if patch.Viewed != nil && *patch.Viewed {
		setClauses = append(setClauses, "first_viewed_at = COALESCE(first_viewed_at, ?)", "last_viewed_at = ?")
		args = append(args, ts, ts)
	}

	if patch.Saved != nil {
		if *patch.Saved {
			setClauses = append(setClauses, "saved_at = COALESCE(saved_at, ?)")
			args = append(args, ts)
		} else {
			setClauses = append(setClauses, "saved_at = NULL")
		}
	}

	clearingFeedback := false
	if patch.Feedback != nil {
		if *patch.Feedback == "" {
			clearingFeedback = true
			setClauses = append(setClauses, "feedback = NULL", "feedback_reason = NULL")
		} else {
			setClauses = append(setClauses, "feedback = ?")
			args = append(args, *patch.Feedback)
		}
	}

	if patch.FeedbackReason != nil && !clearingFeedback {
		if *patch.FeedbackReason == "" {
			setClauses = append(setClauses, "feedback_reason = NULL")
		} else {
			setClauses = append(setClauses, "feedback_reason = ?")
			args = append(args, *patch.FeedbackReason)
		}
	}

	if len(setClauses) > 0 {
		args = append(args, storyID)
		query := fmt.Sprintf("UPDATE stories SET %s WHERE id = ?", strings.Join(setClauses, ", "))
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return nil, fmt.Errorf("update story state: %w", err)
		}
	}

	if patch.Read != nil || patch.Dismissed != nil {
		var totalStories, unhandledStories int
		if err := tx.QueryRowContext(ctx, `
			SELECT COUNT(*), COALESCE(SUM(CASE WHEN read_at IS NULL AND dismissed_at IS NULL THEN 1 ELSE 0 END), 0)
			FROM stories
			WHERE edition_id = ?
		`, editionID).Scan(&totalStories, &unhandledStories); err != nil {
			return nil, fmt.Errorf("count edition stories for read sync: %w", err)
		}
		if totalStories > 0 && unhandledStories == 0 {
			if _, err := tx.ExecContext(ctx,
				`UPDATE editions SET read_at = COALESCE(read_at, ?) WHERE id = ?`, ts, editionID,
			); err != nil {
				return nil, fmt.Errorf("sync edition read_at set: %w", err)
			}
		} else if unhandledStories > 0 {
			if _, err := tx.ExecContext(ctx,
				`UPDATE editions SET read_at = NULL WHERE id = ?`, editionID,
			); err != nil {
				return nil, fmt.Errorf("sync edition read_at clear: %w", err)
			}
		}
	}

	row := tx.QueryRowContext(ctx, `
		SELECT st.id, st.edition_id, e.date, st.domain, st.topic, st.importance, st.rank,
		       st.title, st.hook, st.summary, st.why_it_matters,
		       st.sources_json, st.raw_item_ids_json, st.tags_json,
		       st.first_viewed_at, st.last_viewed_at, st.read_at, st.dismissed_at, st.saved_at,
		       st.feedback, st.feedback_reason
		FROM stories st
		JOIN editions e ON e.id = st.edition_id
		WHERE st.id = ?
	`, storyID)

	updated, err := scanStoryWithDate(row)
	if err != nil {
		return nil, fmt.Errorf("reload updated story: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit UpdateStoryState tx: %w", err)
	}
	return &updated, nil
}

// ListRawItems lists raw_items for a domain with optional filters, total count, and distinct sources.
func (s *Store) ListRawItems(ctx context.Context, filter RawItemFilter) ([]RawItem, int, []string, error) {
	if filter.Limit <= 0 {
		filter.Limit = 100
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}

	where := []string{"domain = ?"}
	args := []any{filter.Domain}

	if t := strings.TrimSpace(filter.Topic); t != "" {
		where = append(where, "topic = ?")
		args = append(args, t)
	}
	if src := strings.TrimSpace(filter.Source); src != "" {
		where = append(where, "source_name = ?")
		args = append(args, src)
	}
	if q := strings.ToLower(strings.TrimSpace(filter.Query)); q != "" {
		where = append(where, `(
			instr(lower(title), ?) > 0
			OR instr(lower(source_name), ?) > 0
			OR instr(lower(canonical_url), ?) > 0
			OR instr(lower(excerpt), ?) > 0
		)`)
		args = append(args, q, q, q, q)
	}
	if filter.From != "" {
		where = append(where, "substr(fetched_at, 1, 10) >= ?")
		args = append(args, filter.From)
	}
	if filter.To != "" {
		where = append(where, "substr(fetched_at, 1, 10) <= ?")
		args = append(args, filter.To)
	}

	whereSQL := strings.Join(where, " AND ")

	var total int
	if err := s.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM raw_items WHERE `+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, nil, fmt.Errorf("count raw_items: %w", err)
	}

	selectQuery := fmt.Sprintf(`
		SELECT id, domain, topic, source_kind, source_name, url, canonical_url,
		       guid, title, excerpt, published_at, fetched_at, edition_id
		FROM raw_items
		WHERE %s
		ORDER BY fetched_at DESC, id DESC
		LIMIT ? OFFSET ?
	`, whereSQL)
	queryArgs := append(append([]any(nil), args...), filter.Limit, filter.Offset)

	rows, err := s.sql.QueryContext(ctx, selectQuery, queryArgs...)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("list raw_items: %w", err)
	}
	defer rows.Close()

	items := make([]RawItem, 0)
	for rows.Next() {
		item, err := scanRawItem(rows)
		if err != nil {
			return nil, 0, nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, nil, err
	}

	srcRows, err := s.sql.QueryContext(ctx, `
		SELECT DISTINCT source_name
		FROM raw_items
		WHERE domain = ? AND source_name != ''
		ORDER BY source_name ASC
	`, filter.Domain)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("list available raw_item sources: %w", err)
	}
	defer srcRows.Close()

	sources := make([]string, 0)
	for srcRows.Next() {
		var name string
		if err := srcRows.Scan(&name); err != nil {
			return nil, 0, nil, fmt.Errorf("scan available source: %w", err)
		}
		sources = append(sources, name)
	}
	if err := srcRows.Err(); err != nil {
		return nil, 0, nil, err
	}

	return items, total, sources, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanStoryWithDate(sc rowScanner) (Story, error) {
	var st Story
	var sourcesJSON, rawIDsJSON, tagsJSON string
	var firstViewed, lastViewed, readAt, dismissedAt, savedAt, feedback, feedbackReason sql.NullString
	if err := sc.Scan(
		&st.ID, &st.EditionID, &st.EditionDate, &st.Domain, &st.Topic, &st.Importance, &st.Rank,
		&st.Title, &st.Hook, &st.Summary, &st.WhyItMatters,
		&sourcesJSON, &rawIDsJSON, &tagsJSON,
		&firstViewed, &lastViewed, &readAt, &dismissedAt, &savedAt,
		&feedback, &feedbackReason,
	); err != nil {
		return Story{}, err
	}
	if err := populateStoryJSONFields(&st, sourcesJSON, rawIDsJSON, tagsJSON); err != nil {
		return Story{}, err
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
	return st, nil
}

func populateStoryJSONFields(st *Story, sourcesJSON, rawIDsJSON, tagsJSON string) error {
	if err := json.Unmarshal([]byte(sourcesJSON), &st.Sources); err != nil {
		return fmt.Errorf("unmarshal sources_json: %w", err)
	}
	if st.Sources == nil {
		st.Sources = make([]Source, 0)
	}
	if err := json.Unmarshal([]byte(rawIDsJSON), &st.RawItemIDs); err != nil {
		return fmt.Errorf("unmarshal raw_item_ids_json: %w", err)
	}
	if st.RawItemIDs == nil {
		st.RawItemIDs = make([]int64, 0)
	}
	if err := json.Unmarshal([]byte(tagsJSON), &st.Tags); err != nil {
		return fmt.Errorf("unmarshal tags_json: %w", err)
	}
	if st.Tags == nil {
		st.Tags = make([]string, 0)
	}
	return nil
}

func scanRawItem(sc rowScanner) (RawItem, error) {
	var item RawItem
	var pubAtStr sql.NullString
	var fetchedAtStr string
	var editionID sql.NullInt64
	if err := sc.Scan(
		&item.ID, &item.Domain, &item.Topic, &item.SourceKind, &item.SourceName,
		&item.URL, &item.CanonicalURL, &item.GUID, &item.Title, &item.Excerpt,
		&pubAtStr, &fetchedAtStr, &editionID,
	); err != nil {
		return RawItem{}, fmt.Errorf("scan raw_item: %w", err)
	}
	item.PublishedAt = parseNullTime(pubAtStr)
	item.FetchedAt, _ = time.Parse(time.RFC3339, fetchedAtStr)
	if editionID.Valid {
		v := editionID.Int64
		item.EditionID = &v
	}
	return item, nil
}
