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

- **Decoupled grounded prose + inline `[S#]` attribution & 1-hop URL resolution**: never combine `google_search` with `responseMimeType: "application/json"` / `responseSchema` in `SearchTopic` — Gemini's Preview structured-outputs-with-tools mode intermittently omits `groundingMetadata` (`webSearchQueries` and `groundingChunks` empty even when searches executed during reasoning). Pass 1 (`SearchTopic`) collects concise plain-text research notes using `google_search` only (enforced in `internal/llm/gemini_test.go`); Pass 2 resolves `vertexaisearch.cloud.google.com` redirects strictly via 1-hop `Location` header inspection (`http.ErrUseLastResponse`, `HEAD` with `GET` fallback in `internal/pipeline/resolver.go` — never contacts destination publisher sites), assigns deduplicated global `[S#]` IDs, and injects `[S#]` markers at `groundingSupports` UTF-8 byte `EndIndex` offsets (`annotateNotesWithCitations`, covered by multi-byte UTF-8 fixtures in `internal/pipeline/runner_test.go`); Pass 3 (`SynthesizeEdition`) runs strict JSON `responseSchema` without `google_search` and links stories via integer `source_ids` against a domain-only Source Legend (no raw URLs in LLM input or output).
- **Native `thinkingLevel`, missing-source retry, and `partial` guardrails**: pass `thinkingLevel` natively via `thinkingConfig` (`minimal`, `low`, `medium`, `high`; synthesis uses `LOW`) and omit legacy `thinkingBudget` and custom `temperature` (setting `thinkingBudget` on Gemini 3/4 silently throttled `google_search` to zero queries). `SearchTopic` retries once whenever non-empty notes return zero valid grounding sources (even if `webSearchQueries` is non-empty), while verified quiet topics responding `NONE` skip the retry. `internal/pipeline/runner.go` logs `WARN` and marks the edition/run `partial` if any topic with notes or any synthesized story ends up with zero verified sources.
- **Per-topic search isolation & deterministic guardrails**: system prompts in `internal/llm/prompts.go` are written in English and include an explicit `Mandatory output language: <language>.` directive derived from the domain configuration. Keep `config/profile.md` strictly topic-neutral: domain-specific vocabulary (e.g. `CVE`, `zero-day`) in the shared profile leaks into unrelated `SearchTopic` passes ("pink elephant" effect). Keep one parallel `SearchTopic` call per configured topic with isolated `guidelines`, optional `max_stories`, `priority`, and `exclude_from_top` in `config/config.jsonc` (omitted from `/api/meta`) and pass full cross-topic `RecentStoryTitles` to avoid cross-topic repeat drift — token cost is dominated by output and thinking tokens rather than repeated input prompts, so tune cost via `thinking_level` or `synthesis_model` before merging topic searches. Because the model can ignore prompt-only caps or Top exclusions, `internal/pipeline/runner.go` enforces `exclude_from_top` and priority-ordered Top backfill deterministically after synthesis.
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
