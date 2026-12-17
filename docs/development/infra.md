# Infrastructure & Nix Packaging Guide

Reproducible packaging (`flake.nix`) and hardened NixOS service module (`nix/module.nix`).

## Flake Build & Check Graph (`flake.nix`)

- **`packages.<sys>.web`** (`pkgs.buildNpmPackage`):
  - Uses a `lib.fileset` filtered source of `./web` excluding `node_modules/`, `dist/`, and Go embed shims.
  - Runs offline quality gates in `checkPhase` (`npm run typecheck`, `oxlint`, `oxfmt --check`, `npm test`) using native `nixpkgs` `oxlint` and `oxfmt` binaries.
  - Installs Vite's `dist/` output directly to `$out`.
- **`packages.<sys>.newswatcher` / `default`** (`pkgs.buildGoModule`):
  - Uses a `lib.fileset` filtered Go source (`go.mod`, `go.sum`, `sqlc.yaml`, `cmd/`, `internal/`, `config/`, `web/embed_*.go`) with `CGO_ENABLED = 0` and `tags = [ "embedweb" ]`.
  - Copies `${web}` into `web/dist` during `preBuild` so `//go:embed all:dist` bundles the freshly checked frontend.
  - Overrides `checkPhase` to run `sqlc diff --no-remote` (mechanical drift check verifying `internal/db/sqlcgen/` matches `sqlc.yaml`, `queries.sql`, and `migrations/`) followed by `go test -tags=embedweb ./...` across all Go packages (default `buildGoModule` tests only `subPackages`).
  - Installs default `config/config.jsonc` and `config/profile.md` into `$out/share/newswatcher/`.
- **Never create `result` symlinks**: always build with `nix build --no-link --no-write-lock-file .#default`.

> **Hard invariant — No browser E2E inside `nix build`:**
> `nix build` runs hermetically offline and must **never** be gated on Playwright or headless-browser E2E suites. Keep browser E2E tests in a separate developer/CI lane outside the Nix sandbox.

## Updating Dependencies & Hashes

- **Git visibility + `lib.fileset` are independent gates**: Git-backed flakes only see Git-tracked files. Expose new clean source files with `git add -N -- <path>` (never `data/`, `web/node_modules/`, or `web/dist/`) and verify `lib.fileset` in `flake.nix` includes any new top-level files.
- **Updating `npmDepsHash`** (when `web/package-lock.json` changes) or **`vendorHash`** (when `go.mod` / `go.sum` change):
  1. Reset the affected hash to `lib.fakeHash` so Nix cannot silently reuse an old fixed-output derivation.
  2. Run `nix build --no-link --no-write-lock-file .#web` (or `.#default`), verify the mismatch corresponds to your intentional lockfile update, substitute the reported SRI hash, and re-run `nix build --no-link --no-write-lock-file .#default` to green.
- Format Nix edits with `nix fmt -- --check flake.nix nix/module.nix`.

## NixOS Module Security Contract (`nix/module.nix`)

`nixosModules.default` defines `services.newswatcher` with strict privilege and credential separation:

- **Secret path type**: `services.newswatcher.geminiApiKeyFile` **must** remain `lib.types.nullOr lib.types.str` (never `lib.types.path`, which copies Nix path literals into world-readable `/nix/store`). Module assertions reject `null`/empty strings, relative paths, and any path under `builtins.storeDir`.
- **Credential boundary**:
  - `newswatcher.service` (permanent web server, default `127.0.0.1:8088`) has **no** `LoadCredential` and cannot read the root-only (`0400`) secret file.
  - `newswatcher-run.service` (oneshot pipeline triggered by `newswatcher-run.timer`, default `*-*-* 07:00:00 Europe/Paris`) receives the secret exclusively via `LoadCredential = [ "gemini-api-key:${cfg.geminiApiKeyFile}" ]`.
- **Sandboxing**: both units run under the dedicated `newswatcher` system user/group sharing `StateDirectory = "newswatcher"` (`/var/lib/newswatcher/newswatcher.db`, `StateDirectoryMode = "0750"`, `UMask = "0027"`), with `ProtectSystem = "strict"`, `ProtectHome = true`, `NoNewPrivileges = true`, `CapabilityBoundingSet = ""`, `PrivateDevices = true`, `PrivateTmp = true`, and `RestrictAddressFamilies = [ "AF_INET" "AF_INET6" "AF_UNIX" ]`.
- **Store-path context preservation**: in `nix/module.nix`, always interpolate `configFile` and `profileFile` with `"${cfg.configFile}"` / `"${cfg.profileFile}"` — never `toString cfg.configFile`, which strips Nix string context on bare path literals (`./config.jsonc`) and omits the file from the deployed closure. Enforced alongside the `geminiApiKeyFile` assertions by `checks.<sys>.nixos-module` in `flake.nix`.

## Per-Deployment Config & Locale Overrides

This public repository ships English (`"language": "en"`) and `"UTC"` defaults in `config/config.jsonc` and `config/profile.md`. Deployments that want another supported UI/briefing language (such as `"fr"`), timezone, topic list, or personal editorial profile override `services.newswatcher.configFile` and `services.newswatcher.profileFile` (bare Nix path literals preserve store-path context automatically) in their own NixOS configuration without forking this repository:

```nix
services.newswatcher = {
  enable = true;
  configFile = ./newswatcher-config.jsonc;
  profileFile = ./newswatcher-profile.md;
  geminiApiKeyFile = "/run/secrets/newswatcher/gemini-api-key";
};
```
