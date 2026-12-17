# AGENTS.md

Bootstrap instructions for contributors and AI agents working in `newswatcher`.
Durable architecture and development rules live under `docs/`; keep this file concise and free of duplicated policy.

## Context & Discovery

- Start at [docs/index.md](docs/index.md) and read only the guide(s) covering the layer you are changing.
- Treat current source, tests, and reproducible builds as authority; if documentation disagrees, update or fix the conflict.
- Before persisting new guidelines or documentation, apply [.agents/skills/maintain-knowledge/SKILL.md](.agents/skills/maintain-knowledge/SKILL.md) (default outcome: persist nothing; prefer mechanical checks over prose).

## Language Policy

- **Non-UI artifacts are 100% English**: code, comments, Go error strings, logs, CLI output, LLM system prompts, tests, commit messages, and documentation.
- **User-facing UI is localized via `i18next`** (`en` default, `fr` supported) driven by `domains.<id>.language` from `GET /api/meta`, with no runtime language switcher.

## Verification by Scope

Run commands inside `nix develop` (or `direnv exec .`):

- **Backend (`cmd/`, `internal/`, `config/`, `sqlc.yaml`)**:
  ```bash
  sqlc diff --no-remote
  go vet ./...
  go test -race -count=1 ./...
  ```
- **Frontend (`web/`)**:
  ```bash
  npm --prefix web run typecheck
  npm --prefix web run lint
  npm --prefix web run format:check
  npm --prefix web test
  npm --prefix web run build
  ```
- **Nix packaging & NixOS module (`flake.nix`, `nix/`)**:
  ```bash
  nix fmt -- --check flake.nix nix/module.nix
  nix build --no-link --no-write-lock-file .#default
  ```

Run the smallest relevant check while iterating; run the full `nix build --no-link` gate before declaring cross-layer or packaging changes ready.

## Safety & Repository Boundaries

- **Secrets**: never commit credentials, personal runtime databases (`data/`), or secret paths under `/nix/store`. `services.newswatcher.geminiApiKeyFile` must always be a runtime string path loaded solely into `newswatcher-run.service`.
- **Worktree hygiene**: never leave `result` symlinks in the repository (always pass `--no-link`). Expose newly created source files to Git-backed flake evaluation with `git add -N` only on clean sources (never `data/`, `web/node_modules/`, or `web/dist/`).
- **Git**: never commit, push, amend, rebase, or rewrite history without explicit approval.
- **No personal identifiers**: this is a public repository; keep hostnames, usernames, private vault paths, and personal deployment overrides in downstream deployment configs, never here.
