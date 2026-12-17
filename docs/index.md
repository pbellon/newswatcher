# Documentation Index

Single catalog of durable engineering documentation in `newswatcher`. Before adding or editing docs, apply [.agents/skills/maintain-knowledge/SKILL.md](../.agents/skills/maintain-knowledge/SKILL.md).

## Architecture & Planning

- [Architecture Overview](architecture.md) — End-to-end data flow, storage model, API boundaries, embedded SPA delivery, and NixOS secret isolation.
- [Roadmap & Deferred Scope](roadmap.md) — Planned next capabilities with adoption triggers, optional extensions, and explicit non-goals.

## Development Guides

- [Backend Guide](development/backend.md) — Go HTTP server, SQLite WAL migrations, Gemini Search Grounding attribution, JSON error codes, and `testify` testing conventions.
- [Frontend Guide](development/frontend.md) — React 19.3, TanStack Query Suspense + `useDeferredValue`, `<StaleRegion>`, presentational purity (`oxlint`/`oxfmt`), instance-configured `i18next`, and Vitest/RTL/MSW testing.
- [Infrastructure & Packaging Guide](development/infra.md) — `flake.nix` offline build/check graph, hash updates, NixOS module security contract, and per-deployment config/locale overrides.
