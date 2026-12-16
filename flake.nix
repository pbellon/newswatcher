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
                ./web/index.html
                ./web/package.json
                ./web/package-lock.json
                ./web/public
                ./web/src
                ./web/tsconfig.json
                ./web/vite.config.ts
              ];
            };
            npmDepsHash = "sha256-uBC3UKXLNXqnJhmV3Odgd4LPZSIA1EswhtxWmbZGA0g=";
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
                ./cmd
                ./internal
                ./config
                ./web/embed_dev.go
                ./web/embed_prod.go
              ];
            };
            vendorHash = "sha256-blpiczp2Gkx6CH9mfUZtAqFxOhOgrpkxddTeFNOsGAk=";
            subPackages = [ "cmd/newswatcher" ];
            tags = [ "embedweb" ];
            env.CGO_ENABLED = 0;

            preBuild = ''
              rm -rf web/dist
              cp -r --no-preserve=mode ${web} web/dist
            '';

            # buildGoModule limits default checkPhase to subPackages; run all Go tests.
            checkPhase = ''
              runHook preCheck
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
              pkgs.sqlite
            ];
          };
        }
      );

      formatter = forAllSystems ({ pkgs }: pkgs.nixfmt);
    };
}
