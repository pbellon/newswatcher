# Backend Development Guide

Go backend covering CLI orchestration (`cmd/newswatcher`), configuration (`internal/config`), SQLite persistence (`internal/db`), Gemini Search Grounding (`internal/llm`), briefing pipeline (`internal/pipeline`), and HTTP API (`internal/server`).

## Stack & Storage Invariants

- **Standard-library HTTP**: `internal/server` uses Go `net/http` `ServeMux` without external web frameworks. Keep handlers small, deterministic, and context-aware.
- **Pure-Go SQLite WAL**: persistence uses `modernc.org/sqlite` (`CGO_ENABLED=0`) in WAL mode with foreign keys enabled.
- **Embedded forward-only migrations**: SQL migrations live in `internal/db/migrations/` (`001_init.sql`, `002_story_dismissed.sql`, …) and run automatically on `db.Open`.
- **Typed SQL via `sqlc`**: all application queries live in `internal/db/queries.sql`, validated against `internal/db/migrations/` by `sqlc.yaml` (`engine: sqlite`, pure `database/sql` codegen into `internal/db/sqlcgen/`). Do not write raw application SQL strings, dynamic SQL concatenation, or manual multi-column `rows.Scan` calls in `internal/db/*.go` (only SQLite `PRAGMA` setup and `schema_migrations` DDL bootstrap stay outside `sqlc`). After changing migrations or `queries.sql`, run `sqlc generate` and verify `sqlc diff --no-remote`.
- **No exposed grounding table**: `editions`, `stories`, and `run_logs` are the persisted tables. Do not expose raw grounding URLs as a separate API resource (`GET /api/items` does not exist; `GET /api/stories/{id}` returns `{"story": Story}`). Keep `editions.raw_count` and `run_logs.items_fetched` as integer telemetry counts.

## Story Triage State Semantics

- A story is **active (unread)** iff `read_at IS NULL AND dismissed_at IS NULL`.
- `read` and `dismissed` are mutually exclusive:
  - Setting both `read: true` and `dismissed: true` in one `PATCH /api/stories/{id}/state` returns HTTP `400` (`invalid_patch`).
  - `read: true` sets `read_at` and clears `dismissed_at`; `dismissed: true` sets `dismissed_at` and clears `read_at`.
  - Parent `editions.read_at` is synchronized whenever all stories in the edition are handled (`unread_count == 0`).
- `POST /api/editions/{id}/read`:
  - `{"read": true}` marks remaining active stories read while preserving existing `dismissed_at` values.
  - `{"read": false}` clears both `read_at` and `dismissed_at` across the edition so it resets cleanly to active.
- `GET /api/stories?viewed=true` excludes dismissed stories so ignored items do not clutter read history.

## Gemini Search Grounding & Prompts

- **UTF-8 byte-offset attribution**: Gemini's `groundingSupports` segment offsets (`startIndex` / `endIndex`) are **UTF-8 byte indices**, not rune or UTF-16 code-unit indices. Slicing or matching grounding segments against response text must preserve byte-offset semantics (covered by multi-byte UTF-8 fixtures in `internal/llm/gemini_test.go`).
- **Native reasoning**: pass `thinkingLevel` natively via the Gemini request config (`minimal`, `low`, `medium`, `high`) rather than prompt hacks.
- **English prompts + output language directive**: system prompts in `internal/llm/gemini.go` are written in English and include an explicit `Mandatory output language: <language>.` directive derived from the domain configuration. Keep `config/profile.md` topic-neutral; per-topic editorial `guidelines`, optional `max_stories` overrides, `priority`, and `exclude_from_top` live in `config/config.jsonc` (omitted from `/api/meta`, with `priority` and `exclude_from_top` both prompt-guided in synthesis and enforced in `internal/pipeline/runner.go`).
- **API key resolution** (`llm.ResolveGeminiAPIKey`): `GEMINI_API_KEY_FILE` → `$CREDENTIALS_DIRECTORY/gemini-api-key` → `GEMINI_API_KEY`. `newswatcher serve` never calls `ResolveGeminiAPIKey`.

## Configuration Defaults & `/api/meta`

- Empty `domains.<id>.language` defaults to `"en"`.
- Empty `pipeline.timezone` defaults to `"UTC"`.
- `GET /api/meta` exposes `default_domain`, `timezone`, and `domains` (with resolved `language` and `topics`).

## JSON Error Contract

The backend carries **no i18n library**. All API errors return English developer messages paired with a stable machine-readable `code` translated by the frontend:

```json
{ "code": "edition_not_found", "error": "edition not found" }
```

Canonical error codes:

| HTTP | Code | Meaning |
|---|---|---|
| `400` | `invalid_domain` | Unknown domain ID |
| `400` | `invalid_date` | Malformed `YYYY-MM-DD` date (`date`, `from`, `to`) |
| `400` | `invalid_id` | Malformed numeric resource ID |
| `400` | `invalid_query` | Invalid query parameter (`limit`, `offset`, boolean, `importance`) |
| `400` | `invalid_json` | Malformed JSON request body |
| `400` | `invalid_patch` | Empty patch, conflicting `read:true` + `dismissed:true`, or invalid feedback |
| `404` | `edition_not_found` | Missing edition for latest/date/ID |
| `404` | `story_not_found` | Missing story ID |
| `404` | `not_found` | Unknown `/api/*` route |
| `405` | `method_not_allowed` | Disallowed HTTP method |
| `500` | `internal_error` | Unexpected server/database error |

## Testing Conventions

- Keep tests **colocated** (`<name>_test.go` next to `<name>.go`).
- Use `github.com/stretchr/testify` (`require` for setup, preconditions, HTTP status/length guards, and nil checks; `assert` for value assertions). Always pass **`expected` first, `actual` second** (`assert.Equal(t, want, got)`).
- Keep all Go tests **100% offline** using `httptest.NewServer`, temporary SQLite databases (`t.TempDir()`), and mock providers so `nix build` executes them hermetically inside the sandbox.
- Verification: `sqlc diff --no-remote`, `go vet ./...`, and `go test -race -count=1 ./...`.
