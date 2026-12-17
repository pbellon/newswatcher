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
