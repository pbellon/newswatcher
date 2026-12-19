# Roadmap & Deferred Scope

Planned capabilities and explicit non-goals for `newswatcher`. Entries capture user-facing triggers and architectural boundaries rather than premature implementation details; remove or update an entry once delivered or permanently dropped.

## Current Baseline

Newswatcher delivers a daily scheduled briefing pipeline (`newswatcher run` via Gemini Search Grounding with per-topic guidelines, priority, and top exclusions), pure-Go SQLite WAL storage with typed `sqlc` queries, a single-binary Go HTTP API + embedded React 19 / TypeScript / TanStack Query / `i18next` SPA (Briefing triage, Explore search, Memory, Runs), and a hardened Nix flake + NixOS module (`newswatcher.service` isolated from `newswatcher-run.service` credentials).

## Next Planned Capabilities

Prioritized based on real daily briefing usage:

| Capability | Trigger | Architectural Boundary |
|---|---|---|
| **Hybrid RSS / Atom ingestion** | Grounding misses niche sources or daily use calls for raw-feed serendipity beyond synthesized briefings | Add a Go feed collector (`ETag` / `Last-Modified`) configured in `config.jsonc` behind `internal/pipeline` with its own dedicated table (keep Gemini grounding strictly internal to the pipeline); high-volume raw-feed pre-filtering (hundreds of items/day) is also the natural trigger to adopt a zero-output-token classifier such as Gemini Decisions API (`gemini-decision-2`) ahead of generative synthesis, which is unnecessary at the current ~17-story daily search volume |
| **Lightweight story feedback (`up` / `down`)** | Recurring relevance drift appears across editions that static per-topic `guidelines` cannot cleanly express | Wire UI controls to the existing `stories.feedback` / `feedback_reason` schema and `PATCH /api/stories/{id}/state`, then inject recent signals into editorial prompts |
| **Full-text search (SQLite FTS5)** | The archive grows to the point where substring matching (`instr(lower(...))`) limits recall or ranking | Add a forward-only SQLite migration for an FTS5 virtual table while preserving `sqlc` query coverage and offline tests |
| **Agent & export surface** | Saved stories are regularly handed off to AI agents for deeper research or drafting | Expose structured export endpoints (e.g. Markdown + optional source extraction) and/or a lightweight `newswatcher mcp` subcommand built on the existing Go store/API |
| **Browser E2E lane (Playwright)** | Interactive UI flows outgrow Vitest + RTL + MSW page integration coverage | Run against a real `newswatcher serve` binary on a temporary SQLite DB as an out-of-sandbox lane only — never gate offline `nix build` on headless browsers |

## Optional Future Extensions

- **Additional editorial domains**: enable extra domains in `config.jsonc` (the schema, pipeline, and API are already domain-scoped).
- **Weekly digests & multi-day story threads**: roll up recurring stories across editions.
- **Additional source adapters & push alerts**: GitHub releases, YouTube Atom feeds, newsletters, or lightweight webhook/`ntfy` notifications on new editions.

## Explicit Non-Goals

- **No external runtime infrastructure**: no Postgres, Redis, or external job-queue stack — stay a single Go binary + local SQLite WAL database.
- **No web admin CRUD for configuration**: `config.jsonc` and `profile.md` stay declarative files managed outside the web UI.
- **No runtime UI language switcher**: `domains.<id>.language` from `GET /api/meta` remains the single locale source of truth so UI chrome and generated briefing text stay aligned.
