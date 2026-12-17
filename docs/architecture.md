# Architecture Overview

Newswatcher is a self-hosted daily tech briefing service delivered as a single Go binary with an embedded React SPA, backed by a local SQLite database and packaged as a Nix flake + NixOS module.

## End-to-End Flow

```text
  newswatcher-run.timer (daily)
        │
        ▼
  newswatcher run  ──(LoadCredential: gemini-api-key)──▶ Gemini API (Search Grounding)
        │                                                       │
        │  1-hop redirect resolution (canonical source URLs) ◀──┘
        ▼
  SQLite WAL (/var/lib/newswatcher/newswatcher.db)
    ├── editions   (daily edition metadata, read_at, raw_count)
    ├── stories    (tiered stories: top / standard / brief, sources_json, read_at, dismissed_at, saved_at)
    └── run_logs   (status, items_fetched, token usage, search queries, duration, error)
        ▲
        │  read/write user state only (zero LLM credentials)
        │
  newswatcher serve (127.0.0.1:8088)
    ├── /api/*     Go stdlib JSON API (stable error `code`s, /api/meta with language & timezone)
    └── /*         Embedded Vite/React SPA via go:embed (-tags embedweb) + SPA fallback
```

## Core Boundaries

### 1. Pipeline (`newswatcher run`)

- Runs once per scheduled edition (or manually/dry-run via CLI).
- Queries Gemini Search Grounding per configured topic, deduplicates against recent editions (`dedup_lookback_days`), and synthesizes ranked tiers (`top`, `standard`, `brief`).
- Resolves grounding redirect URLs through a bounded 1-hop HTTP resolver to produce canonical `story.sources`.
- Search grounding results remain **strictly internal** to the pipeline: there is no exposed `raw_items` table, no `raw_item_ids` field on stories, and no `GET /api/items` endpoint. Only deduplicated grounding source counts are persisted in `editions.raw_count` and `run_logs.items_fetched`.

### 2. HTTP API & Embedded SPA (`newswatcher serve`)

- Serves the JSON API (`/api/meta`, `/api/status`, `/api/editions/...`, `/api/stories/...`, `/api/runs`) and the built frontend bundle from `web/dist` embedded into the Go binary when compiled with `-tags embedweb` (or an explicit `--static-dir` override during local development).
- `GET /api/meta` is the single runtime source of truth for the configured `default_domain`, `timezone`, and per-domain `language` and `topics`.
- Every JSON error response carries a stable machine-readable `code` alongside an English `error` message so the frontend translates errors cleanly without coupling backend logs or errors to UI locales.
- Security headers (`X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, `X-Frame-Options: DENY`) are applied to served responses, and missing asset paths under `/assets/*` return `404` instead of falling back to `index.html`.

### 3. Frontend (`web/`)

- React 19.3 + TypeScript + CSS Modules + TanStack Query v5 + `i18next`, bundled offline by Vite with zero external CDN fonts or runtime locale fetches.
- Configured per instance from `GET /api/meta` (`language` and `timezone`) rather than a runtime language switcher.

### 4. NixOS Service Isolation (`nix/module.nix`)

- Both systemd units run hardened under the dedicated `newswatcher` system user sharing `/var/lib/newswatcher/newswatcher.db` (SQLite WAL allows concurrent reads/writes safely under one user).
- **Secret isolation**: `newswatcher.service` (permanent web server) has **no** `LoadCredential` and cannot read the root-only Gemini API key file. Only the scheduled oneshot `newswatcher-run.service` receives `LoadCredential = [ "gemini-api-key:..." ]`.

For layer-specific rules, see [Backend](development/backend.md), [Frontend](development/frontend.md), and [Infrastructure](development/infra.md).
