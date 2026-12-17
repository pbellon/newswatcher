-- Editions

-- name: UpsertEdition :one
INSERT INTO editions (domain, date, generated_at, status, model_used, raw_count)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(domain, date) DO UPDATE SET
    generated_at = excluded.generated_at,
    status = excluded.status,
    model_used = excluded.model_used,
    raw_count = excluded.raw_count
RETURNING id;

-- name: DeleteStoriesByEdition :exec
DELETE FROM stories
WHERE edition_id = ?;

-- name: InsertStory :exec
INSERT INTO stories (
    edition_id, domain, topic, importance, rank,
    title, hook, summary, why_it_matters,
    sources_json, tags_json
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: GetEditionByDate :one
SELECT id, domain, date, generated_at, status, model_used, raw_count, read_at
FROM editions
WHERE domain = ? AND date = ?;

-- name: GetLatestEdition :one
SELECT id, domain, date, generated_at, status, model_used, raw_count, read_at
FROM editions
WHERE domain = ?
ORDER BY date DESC, id DESC
LIMIT 1;

-- name: GetEditionByID :one
SELECT id, domain, date, generated_at, status, model_used, raw_count, read_at
FROM editions
WHERE id = ?;

-- name: GetPrevEditionDate :one
SELECT date
FROM editions
WHERE domain = ? AND date < ?
ORDER BY date DESC
LIMIT 1;

-- name: GetNextEditionDate :one
SELECT date
FROM editions
WHERE domain = ? AND date > ?
ORDER BY date ASC
LIMIT 1;

-- name: ListEditions :many
SELECT
    e.id, e.domain, e.date, e.generated_at, e.status, e.model_used, e.raw_count, e.read_at,
    COUNT(st.id) AS story_count,
    CAST(COALESCE(SUM(CASE WHEN st.read_at IS NULL AND st.dismissed_at IS NULL AND st.id IS NOT NULL THEN 1 ELSE 0 END), 0) AS INTEGER) AS unread_count
FROM editions e
LEFT JOIN stories st ON st.edition_id = e.id
WHERE e.domain = ?
GROUP BY e.id
ORDER BY e.date DESC, e.id DESC
LIMIT ?;

-- name: CountActiveStoriesByEdition :one
SELECT
    COUNT(*) AS total_count,
    CAST(COALESCE(SUM(CASE WHEN read_at IS NULL AND dismissed_at IS NULL THEN 1 ELSE 0 END), 0) AS INTEGER) AS active_count
FROM stories
WHERE edition_id = ?;

-- name: SetEditionReadAt :exec
UPDATE editions
SET read_at = COALESCE(read_at, ?)
WHERE id = ?;

-- name: ClearEditionReadAt :exec
UPDATE editions
SET read_at = NULL
WHERE id = ?;

-- name: MarkEditionStoriesRead :exec
UPDATE stories
SET read_at = COALESCE(read_at, ?)
WHERE edition_id = ? AND dismissed_at IS NULL;

-- name: ResetEditionStoriesState :exec
UPDATE stories
SET read_at = NULL, dismissed_at = NULL
WHERE edition_id = ?;

-- Stories

-- name: ListStoriesByEdition :many
SELECT
    id, edition_id, domain, topic, importance, rank,
    title, hook, summary, why_it_matters,
    sources_json, tags_json,
    first_viewed_at, last_viewed_at, read_at, dismissed_at, saved_at,
    feedback, feedback_reason
FROM stories
WHERE edition_id = ?
ORDER BY
    CASE importance WHEN 'top' THEN 0 WHEN 'standard' THEN 1 ELSE 2 END,
    rank ASC,
    id ASC;

-- name: GetStoryByID :one
SELECT
    st.id, st.edition_id, e.date AS edition_date, st.domain, st.topic, st.importance, st.rank,
    st.title, st.hook, st.summary, st.why_it_matters,
    st.sources_json, st.tags_json,
    st.first_viewed_at, st.last_viewed_at, st.read_at, st.dismissed_at, st.saved_at,
    st.feedback, st.feedback_reason
FROM stories st
JOIN editions e ON e.id = st.edition_id
WHERE st.id = ?;

-- name: GetStoryEditionID :one
SELECT edition_id
FROM stories
WHERE id = ?;

-- name: RecentStoryTitles :many
SELECT e.date, st.topic, st.title
FROM stories st
JOIN editions e ON e.id = st.edition_id
WHERE e.domain = @domain
  AND e.date < @before_date
  AND e.id IN (
      SELECT id FROM editions
      WHERE domain = @domain AND date < @before_date
      ORDER BY date DESC
      LIMIT @lookback_days
  )
ORDER BY e.date DESC, st.rank ASC;

-- Filtered story search (zero SQL string concatenation)

-- name: CountStoriesFiltered :one
SELECT COUNT(*)
FROM stories st
JOIN editions e ON e.id = st.edition_id
WHERE st.domain = @domain
  AND (CAST(@only_saved AS INTEGER) = 0 OR st.saved_at IS NOT NULL)
  AND (CAST(@only_viewed AS INTEGER) = 0 OR ((st.last_viewed_at IS NOT NULL OR st.read_at IS NOT NULL) AND st.dismissed_at IS NULL))
  AND (CAST(sqlc.narg('topic') AS TEXT) IS NULL OR st.topic = CAST(sqlc.narg('topic') AS TEXT))
  AND (CAST(sqlc.narg('importance') AS TEXT) IS NULL OR st.importance = CAST(sqlc.narg('importance') AS TEXT))
  AND (CAST(sqlc.narg('from_date') AS TEXT) IS NULL OR e.date >= CAST(sqlc.narg('from_date') AS TEXT))
  AND (CAST(sqlc.narg('to_date') AS TEXT) IS NULL OR e.date <= CAST(sqlc.narg('to_date') AS TEXT))
  AND (
      CAST(sqlc.narg('query') AS TEXT) IS NULL
      OR instr(lower(st.title), CAST(sqlc.narg('query') AS TEXT)) > 0
      OR instr(lower(st.hook), CAST(sqlc.narg('query') AS TEXT)) > 0
      OR instr(lower(st.summary), CAST(sqlc.narg('query') AS TEXT)) > 0
      OR instr(lower(st.why_it_matters), CAST(sqlc.narg('query') AS TEXT)) > 0
      OR instr(lower(st.tags_json), CAST(sqlc.narg('query') AS TEXT)) > 0
      OR instr(lower(st.sources_json), CAST(sqlc.narg('query') AS TEXT)) > 0
  );

-- name: ListStoriesFilteredArchive :many
SELECT
    st.id, st.edition_id, e.date AS edition_date, st.domain, st.topic, st.importance, st.rank,
    st.title, st.hook, st.summary, st.why_it_matters,
    st.sources_json, st.tags_json,
    st.first_viewed_at, st.last_viewed_at, st.read_at, st.dismissed_at, st.saved_at,
    st.feedback, st.feedback_reason
FROM stories st
JOIN editions e ON e.id = st.edition_id
WHERE st.domain = @domain
  AND (CAST(@only_saved AS INTEGER) = 0 OR st.saved_at IS NOT NULL)
  AND (CAST(@only_viewed AS INTEGER) = 0 OR ((st.last_viewed_at IS NOT NULL OR st.read_at IS NOT NULL) AND st.dismissed_at IS NULL))
  AND (CAST(sqlc.narg('topic') AS TEXT) IS NULL OR st.topic = CAST(sqlc.narg('topic') AS TEXT))
  AND (CAST(sqlc.narg('importance') AS TEXT) IS NULL OR st.importance = CAST(sqlc.narg('importance') AS TEXT))
  AND (CAST(sqlc.narg('from_date') AS TEXT) IS NULL OR e.date >= CAST(sqlc.narg('from_date') AS TEXT))
  AND (CAST(sqlc.narg('to_date') AS TEXT) IS NULL OR e.date <= CAST(sqlc.narg('to_date') AS TEXT))
  AND (
      CAST(sqlc.narg('query') AS TEXT) IS NULL
      OR instr(lower(st.title), CAST(sqlc.narg('query') AS TEXT)) > 0
      OR instr(lower(st.hook), CAST(sqlc.narg('query') AS TEXT)) > 0
      OR instr(lower(st.summary), CAST(sqlc.narg('query') AS TEXT)) > 0
      OR instr(lower(st.why_it_matters), CAST(sqlc.narg('query') AS TEXT)) > 0
      OR instr(lower(st.tags_json), CAST(sqlc.narg('query') AS TEXT)) > 0
      OR instr(lower(st.sources_json), CAST(sqlc.narg('query') AS TEXT)) > 0
  )
ORDER BY
    e.date DESC,
    CASE st.importance WHEN 'top' THEN 0 WHEN 'standard' THEN 1 ELSE 2 END,
    st.rank ASC,
    st.id ASC
LIMIT @limit_rows OFFSET @offset_rows;

-- name: ListStoriesFilteredSaved :many
SELECT
    st.id, st.edition_id, e.date AS edition_date, st.domain, st.topic, st.importance, st.rank,
    st.title, st.hook, st.summary, st.why_it_matters,
    st.sources_json, st.tags_json,
    st.first_viewed_at, st.last_viewed_at, st.read_at, st.dismissed_at, st.saved_at,
    st.feedback, st.feedback_reason
FROM stories st
JOIN editions e ON e.id = st.edition_id
WHERE st.domain = @domain
  AND (CAST(@only_saved AS INTEGER) = 0 OR st.saved_at IS NOT NULL)
  AND (CAST(@only_viewed AS INTEGER) = 0 OR ((st.last_viewed_at IS NOT NULL OR st.read_at IS NOT NULL) AND st.dismissed_at IS NULL))
  AND (CAST(sqlc.narg('topic') AS TEXT) IS NULL OR st.topic = CAST(sqlc.narg('topic') AS TEXT))
  AND (CAST(sqlc.narg('importance') AS TEXT) IS NULL OR st.importance = CAST(sqlc.narg('importance') AS TEXT))
  AND (CAST(sqlc.narg('from_date') AS TEXT) IS NULL OR e.date >= CAST(sqlc.narg('from_date') AS TEXT))
  AND (CAST(sqlc.narg('to_date') AS TEXT) IS NULL OR e.date <= CAST(sqlc.narg('to_date') AS TEXT))
  AND (
      CAST(sqlc.narg('query') AS TEXT) IS NULL
      OR instr(lower(st.title), CAST(sqlc.narg('query') AS TEXT)) > 0
      OR instr(lower(st.hook), CAST(sqlc.narg('query') AS TEXT)) > 0
      OR instr(lower(st.summary), CAST(sqlc.narg('query') AS TEXT)) > 0
      OR instr(lower(st.why_it_matters), CAST(sqlc.narg('query') AS TEXT)) > 0
      OR instr(lower(st.tags_json), CAST(sqlc.narg('query') AS TEXT)) > 0
      OR instr(lower(st.sources_json), CAST(sqlc.narg('query') AS TEXT)) > 0
  )
ORDER BY st.saved_at DESC, st.id DESC
LIMIT @limit_rows OFFSET @offset_rows;

-- name: ListStoriesFilteredViewed :many
SELECT
    st.id, st.edition_id, e.date AS edition_date, st.domain, st.topic, st.importance, st.rank,
    st.title, st.hook, st.summary, st.why_it_matters,
    st.sources_json, st.tags_json,
    st.first_viewed_at, st.last_viewed_at, st.read_at, st.dismissed_at, st.saved_at,
    st.feedback, st.feedback_reason
FROM stories st
JOIN editions e ON e.id = st.edition_id
WHERE st.domain = @domain
  AND (CAST(@only_saved AS INTEGER) = 0 OR st.saved_at IS NOT NULL)
  AND (CAST(@only_viewed AS INTEGER) = 0 OR ((st.last_viewed_at IS NOT NULL OR st.read_at IS NOT NULL) AND st.dismissed_at IS NULL))
  AND (CAST(sqlc.narg('topic') AS TEXT) IS NULL OR st.topic = CAST(sqlc.narg('topic') AS TEXT))
  AND (CAST(sqlc.narg('importance') AS TEXT) IS NULL OR st.importance = CAST(sqlc.narg('importance') AS TEXT))
  AND (CAST(sqlc.narg('from_date') AS TEXT) IS NULL OR e.date >= CAST(sqlc.narg('from_date') AS TEXT))
  AND (CAST(sqlc.narg('to_date') AS TEXT) IS NULL OR e.date <= CAST(sqlc.narg('to_date') AS TEXT))
  AND (
      CAST(sqlc.narg('query') AS TEXT) IS NULL
      OR instr(lower(st.title), CAST(sqlc.narg('query') AS TEXT)) > 0
      OR instr(lower(st.hook), CAST(sqlc.narg('query') AS TEXT)) > 0
      OR instr(lower(st.summary), CAST(sqlc.narg('query') AS TEXT)) > 0
      OR instr(lower(st.why_it_matters), CAST(sqlc.narg('query') AS TEXT)) > 0
      OR instr(lower(st.tags_json), CAST(sqlc.narg('query') AS TEXT)) > 0
      OR instr(lower(st.sources_json), CAST(sqlc.narg('query') AS TEXT)) > 0
  )
ORDER BY COALESCE(st.last_viewed_at, st.read_at) DESC, st.id DESC
LIMIT @limit_rows OFFSET @offset_rows;

-- Partial story state mutation (zero SQL string concatenation)
-- Action flags: 0 = keep current value, 1 = set/coalesce, -1 = clear to NULL.

-- name: UpdateStoryState :exec
UPDATE stories
SET
    read_at = CASE CAST(@read_action AS INTEGER)
        WHEN 1 THEN COALESCE(read_at, CAST(@ts AS TEXT))
        WHEN -1 THEN NULL
        ELSE read_at
    END,
    dismissed_at = CASE CAST(@dismissed_action AS INTEGER)
        WHEN 1 THEN COALESCE(dismissed_at, CAST(@ts AS TEXT))
        WHEN -1 THEN NULL
        ELSE dismissed_at
    END,
    first_viewed_at = CASE WHEN CAST(@mark_viewed AS INTEGER) = 1
        THEN COALESCE(first_viewed_at, CAST(@ts AS TEXT))
        ELSE first_viewed_at
    END,
    last_viewed_at = CASE WHEN CAST(@mark_viewed AS INTEGER) = 1
        THEN CAST(@ts AS TEXT)
        ELSE last_viewed_at
    END,
    saved_at = CASE CAST(@saved_action AS INTEGER)
        WHEN 1 THEN COALESCE(saved_at, CAST(@ts AS TEXT))
        WHEN -1 THEN NULL
        ELSE saved_at
    END,
    feedback = CASE CAST(@feedback_action AS INTEGER)
        WHEN 1 THEN CAST(sqlc.narg('feedback_value') AS TEXT)
        WHEN -1 THEN NULL
        ELSE feedback
    END,
    feedback_reason = CASE CAST(@feedback_reason_action AS INTEGER)
        WHEN 1 THEN CAST(sqlc.narg('feedback_reason_value') AS TEXT)
        WHEN -1 THEN NULL
        ELSE feedback_reason
    END
WHERE id = @id;

-- Run logs

-- name: InsertRunLog :one
INSERT INTO run_logs (
    domain, started_at, finished_at, status,
    items_fetched, stories_created, model_used, token_usage_json, error_text
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: ListRunLogs :many
SELECT
    id, domain, started_at, finished_at, status,
    items_fetched, stories_created, model_used, token_usage_json, error_text
FROM run_logs
WHERE domain = ?
ORDER BY started_at DESC, id DESC
LIMIT ?;
