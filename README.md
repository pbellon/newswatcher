# Newswatcher

Personal tech news briefing pipeline, local web UI, and NixOS service.

Newswatcher runs a scheduled daily briefing pipeline using the Gemini API with Google Search grounding, stores structured editions and source links in SQLite (pure Go via `modernc.org/sqlite`), and serves a React + TypeScript web interface embedded directly into a single Go binary via `go:embed`.

## Architecture

- **Pipeline (`newswatcher run`)**: fetches current stories per configured topic via Gemini Search Grounding, deduplicates against recent editions, synthesizes ranked tiers (`top`, `standard`, `brief`), resolves canonical source URLs, and persists everything in SQLite.
- **Web server & API (`newswatcher serve`)**: serves the JSON API (`/api/meta`, `/api/status`, `/api/editions/...`, `/api/stories/...`, `/api/runs`) and the embedded React SPA. The web server never loads or accesses the Gemini API key.
- **Nix flake & NixOS module**: builds and tests the frontend (`packages.<sys>.web`) and single-binary server (`packages.<sys>.default`) reproducibly offline, and exports `nixosModules.default` with separate hardened systemd units for serving and scheduled generation.

See [docs/index.md](docs/index.md) for architecture and layer-specific development guides.

## Quick Start

Enter the development shell with Nix:

```bash
nix develop
```

Run a briefing edition (dry run or persisted to SQLite):

```bash
export GEMINI_API_KEY="your-key"
go run ./cmd/newswatcher run --dry-run
go run ./cmd/newswatcher run --config config/config.jsonc --profile config/profile.md --db data/newswatcher.db
```

Build the frontend and start the web server:

```bash
(cd web && npm ci && npm run build)
go run -tags embedweb ./cmd/newswatcher serve --config config/config.jsonc --db data/newswatcher.db --listen 127.0.0.1:8088
```

Or run the self-contained Nix package directly:

```bash
nix run .#default -- serve --config config/config.jsonc --db data/newswatcher.db --listen 127.0.0.1:8088
```

## Gemini API Key Precedence

`newswatcher run` resolves the Gemini API key in the following order:

1. `GEMINI_API_KEY_FILE` — path to a file containing the key
2. `$CREDENTIALS_DIRECTORY/gemini-api-key` — systemd `LoadCredential`
3. `GEMINI_API_KEY` — environment variable (convenient for local development)

`newswatcher serve` does not require or read any API key.

## Configuration

- `config/config.jsonc`: LLM provider/model settings, pipeline parameters (timezone, dedup lookback, story counts, URL resolver timeouts), default listen address, and domains/topics. Defaults to `"language": "en"` and `"timezone": "UTC"`; setting `domains.<id>.language` to `"en"` or `"fr"` configures both generated briefings and the web UI (`i18next`) for that instance.
- `config/profile.md`: editorial guidelines (language, tone, inclusion/exclusion rules, summary structure, and tier ranking criteria).

Both files are installed into `$out/share/newswatcher/` by the Nix package as defaults and can be overridden via CLI flags or NixOS module options.

## NixOS Module

Add this repository as a flake input and import `nixosModules.default`:

```nix
{ config, inputs, ... }:
{
  imports = [ inputs.newswatcher.nixosModules.default ];

  services.newswatcher = {
    enable = true;
    listenAddress = "127.0.0.1:8088";
    schedule = "*-*-* 07:00:00 Europe/Paris";
    # Runtime path to a secret file (for example, managed by sops-nix or agenix).
    # Must be an absolute runtime path outside /nix/store.
    geminiApiKeyFile = "/run/secrets/newswatcher/gemini-api-key";
  };

  # Optional LAN reverse proxy (example with Caddy):
  services.caddy.virtualHosts."http://news.example.lan".extraConfig = ''
    reverse_proxy 127.0.0.1:8088
  '';
}
```

The module runs two isolated systemd units under a dedicated `newswatcher` system user sharing `/var/lib/newswatcher/newswatcher.db`:

- `newswatcher.service`: permanent hardened web server with **no** `LoadCredential` access to the Gemini API key.
- `newswatcher-run.service` + `newswatcher-run.timer`: hardened oneshot pipeline unit that loads the key exclusively through `LoadCredential = [ "gemini-api-key:..." ]`.

## Development Checks

```bash
nix develop -c go vet ./...
nix develop -c go test -race -count=1 ./...
nix develop -c npm --prefix web run typecheck
nix develop -c npm --prefix web run lint
nix develop -c npm --prefix web run format:check
nix develop -c npm --prefix web test
nix develop -c npm --prefix web run build
nix build --no-link --no-write-lock-file .#default
```
