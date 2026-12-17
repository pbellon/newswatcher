{
  description = "Newswatcher — personal tech news briefing service";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.11";
  };

  outputs =
    { self, nixpkgs }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-linux"
      ];
      forAllSystems =
        f:
        nixpkgs.lib.genAttrs systems (
          system:
          f {
            pkgs = nixpkgs.legacyPackages.${system};
          }
        );
    in
    {
      packages = forAllSystems (
        { pkgs }:
        let
          inherit (pkgs) lib;
          version = "0.1.0";

          web = pkgs.buildNpmPackage {
            pname = "newswatcher-web";
            inherit version;
            src = lib.fileset.toSource {
              root = ./web;
              fileset = lib.fileset.unions [
                ./web/.oxfmtrc.json
                ./web/.oxlintrc.json
                ./web/index.html
                ./web/package.json
                ./web/package-lock.json
                ./web/public
                ./web/src
                ./web/tsconfig.json
                ./web/vite.config.ts
                ./web/vitest.config.ts
              ];
            };
            npmDepsHash = "sha256-xaj8ee1YJUdLyha29Si/avhR9tSb26jrgPhv3ips9qY=";
            nativeBuildInputs = [
              pkgs.oxfmt
              pkgs.oxlint
            ];
            doCheck = true;
            checkPhase = ''
              runHook preCheck
              npm run typecheck
              npm run lint
              npm run format:check
              npm test
              runHook postCheck
            '';
            installPhase = ''
              runHook preInstall
              cp -r dist "$out"
              runHook postInstall
            '';
          };

          newswatcher = pkgs.buildGoModule {
            pname = "newswatcher";
            inherit version;
            src = lib.fileset.toSource {
              root = ./.;
              fileset = lib.fileset.unions [
                ./go.mod
                ./go.sum
                ./sqlc.yaml
                ./cmd
                ./internal
                ./config
                ./web/embed_dev.go
                ./web/embed_prod.go
              ];
            };
            vendorHash = "sha256-/Rm0rpiBQzwW4KNkVR0g3/dnE3z8qK6bZEQNIKZPbJU=";
            nativeBuildInputs = [ pkgs.sqlc ];
            subPackages = [ "cmd/newswatcher" ];
            tags = [ "embedweb" ];
            env.CGO_ENABLED = 0;

            preBuild = ''
              rm -rf web/dist
              cp -r --no-preserve=mode ${web} web/dist
            '';

            # buildGoModule limits default checkPhase to subPackages; run sqlc drift check and all Go tests.
            checkPhase = ''
              runHook preCheck
              sqlc diff --no-remote
              export GOFLAGS=''${GOFLAGS//-trimpath/}
              go test -tags=embedweb -p "$NIX_BUILD_CORES" ./...
              runHook postCheck
            '';

            postInstall = ''
              install -Dm644 config/config.jsonc "$out/share/newswatcher/config.jsonc"
              install -Dm644 config/profile.md "$out/share/newswatcher/profile.md"
            '';

            meta = {
              description = "Personal tech news briefing pipeline and web UI";
              mainProgram = "newswatcher";
            };
          };
        in
        {
          inherit web newswatcher;
          default = newswatcher;
        }
      );

      nixosModules.default = import ./nix/module.nix { inherit self; };

      checks = forAllSystems (
        { pkgs }:
        let
          inherit (pkgs) lib;
          stubPkg = pkgs.writeShellScriptBin "newswatcher" "";
          evalMod =
            extra:
            (nixpkgs.lib.nixosSystem {
              inherit (pkgs.stdenv.hostPlatform) system;
              modules = [
                self.nixosModules.default
                {
                  system.stateVersion = "26.11";
                  services.newswatcher = {
                    enable = true;
                    package = stubPkg;
                    configFile = ./config/config.jsonc;
                    profileFile = ./config/profile.md;
                    geminiApiKeyFile = "/run/secrets/newswatcher/gemini-api-key";
                  }
                  // extra;
                }
              ];
            }).config;
          nwFailed =
            cfg:
            builtins.filter (a: !a.assertion && lib.hasInfix "services.newswatcher" a.message) cfg.assertions;
          okCfg = evalMod { };
          serveSvc = okCfg.systemd.services.newswatcher.serviceConfig;
          runSvc = okCfg.systemd.services.newswatcher-run.serviceConfig;
          cfgStore = builtins.unsafeDiscardStringContext "${./config/config.jsonc}";
          profStore = builtins.unsafeDiscardStringContext "${./config/profile.md}";
          assertions = [
            {
              ok = (nwFailed okCfg) == [ ];
              msg = "valid services.newswatcher config must not fail module assertions";
            }
            {
              ok =
                (nwFailed (evalMod {
                  geminiApiKeyFile = null;
                })) != [ ];
              msg = "null geminiApiKeyFile must fail module assertions";
            }
            {
              ok =
                (nwFailed (evalMod {
                  geminiApiKeyFile = "";
                })) != [ ];
              msg = "empty geminiApiKeyFile must fail module assertions";
            }
            {
              ok =
                (nwFailed (evalMod {
                  geminiApiKeyFile = "relative/key";
                })) != [ ];
              msg = "relative geminiApiKeyFile must fail module assertions";
            }
            {
              ok =
                (nwFailed (evalMod {
                  geminiApiKeyFile = "${builtins.storeDir}/secret";
                })) != [ ];
              msg = "Nix store geminiApiKeyFile must fail module assertions";
            }
            {
              ok = (serveSvc.LoadCredential or [ ]) == [ ];
              msg = "newswatcher.service must never receive LoadCredential";
            }
            {
              ok =
                (runSvc.LoadCredential or [ ]) == [
                  "gemini-api-key:/run/secrets/newswatcher/gemini-api-key"
                ];
              msg = "newswatcher-run.service must receive gemini-api-key via LoadCredential";
            }
            {
              ok = builtins.hasAttr cfgStore (builtins.getContext serveSvc.ExecStart);
              msg = "newswatcher.service ExecStart must preserve Nix store-path context for configFile";
            }
            {
              ok = builtins.hasAttr cfgStore (builtins.getContext runSvc.ExecStart);
              msg = "newswatcher-run.service ExecStart must preserve Nix store-path context for configFile";
            }
            {
              ok = builtins.hasAttr profStore (builtins.getContext runSvc.ExecStart);
              msg = "newswatcher-run.service ExecStart must preserve Nix store-path context for profileFile";
            }
          ];
          failed = builtins.filter (x: !x.ok) assertions;
        in
        {
          nixos-module =
            assert lib.assertMsg (failed == [ ]) (
              "nixos-module check failed:\n" + lib.concatMapStringsSep "\n" (x: " - " + x.msg) failed
            );
            pkgs.runCommand "newswatcher-nixos-module-check" { } ''
              touch "$out"
            '';
        }
      );

      devShells = forAllSystems (
        { pkgs }:
        {
          default = pkgs.mkShell {
            packages = [
              pkgs.go
              pkgs.gopls
              pkgs.nodejs
              pkgs.oxfmt
              pkgs.oxlint
              pkgs.sqlc
              pkgs.sqlite
            ];
          };
        }
      );

      formatter = forAllSystems ({ pkgs }: pkgs.nixfmt);
    };
}
