{
  description = "Tools for brainium-style org-mode knowledge repositories";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
  };

  outputs =
    {
      self,
      nixpkgs,
    }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-linux"
        "aarch64-darwin"
      ];
      forAllSystems = f: nixpkgs.lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});
      commands = [
        "orglint"
        "orgparse"
        "orgtangle"
        "notesearch"
        "notestatus"
        "notetree"
        "notesearch-eval"
        "orgedit"
        "tasklog"
        "taskweb"
      ];
    in
    {
      packages = forAllSystems (
        pkgs:
        let
          # Chroma は taskweb だけで使う。ローカルの replace 先は vendorHash に含めない。
          taskweb = pkgs.buildGoLatestModule {
            pname = "taskweb";
            version = "0.1.0";
            src = self;
            modRoot = "cmd/taskweb";
            proxyVendor = true;
            vendorHash = "sha256-ydr9v0L3JBq0BwC5fVCSs+NN5TJflE3EhhruCHtbUQc=";
          };
          # subPackages を指定しないので cmd が全部 1 つの derivation に入る。
          # cmd ごとに分けると checkPhase の go test もその範囲に縮み、cmd/
          # にテストが無いぶん internal/ のテストが nix flake check から丸ご
          # と外れるため、分けずに束ねている
          brainium-tools = pkgs.buildGoLatestModule {
            pname = "brainium-tools";
            version = "0.1.0";
            src = self;
            vendorHash = null;
            excludedPackages = [
              "cmd/taskweb"
              "cmd/taskweb-tailnet"
            ];
            postInstall = ''
              ln -s ${taskweb}/bin/taskweb "$out/bin/taskweb"
            '';
            # tasklog のテストが一時リポジトリにコミットする
            nativeCheckInputs = [ pkgs.git ];
          };
          # tailscale.com の依存を root の module に入れないため、別 module の別
          # derivation にする。root は依存ゼロのまま vendorHash = null を保つ
          taskweb-tailnet = pkgs.buildGoLatestModule {
            pname = "taskweb-tailnet";
            version = "0.1.0";
            src = self;
            modRoot = "cmd/taskweb-tailnet";
            vendorHash = "sha256-6b5ZAdNGqAUXAiemNQLtasKW6fo8Ko4EvFO9Qr3NM5c=";
            meta.mainProgram = "taskweb-tailnet";
          };
        in
        {
          inherit brainium-tools taskweb-tailnet;
          default = brainium-tools;
        }
      );

      # 1 つの derivation に束ねたコマンドを nix run .#orglint のように
      # 名前で呼べるようにする
      apps = forAllSystems (
        pkgs:
        let
          brainium-tools = self.packages.${pkgs.stdenv.hostPlatform.system}.brainium-tools;
        in
        nixpkgs.lib.genAttrs commands (name: {
          type = "app";
          program = "${brainium-tools}/bin/${name}";
          meta.description = "${name} from brainium-tools";
        })
      );

      devShells = forAllSystems (pkgs: {
        default = pkgs.mkShell {
          packages = [
            pkgs.go_latest
            pkgs.gopls
          ];
        };
      });

      checks = forAllSystems (pkgs: {
        # buildGoLatestModule の checkPhase が go test ./... を実行する
        inherit (self.packages.${pkgs.stdenv.hostPlatform.system}) brainium-tools taskweb-tailnet;

        # org の parser と orgedit の操作を Emacs の org と比べる。Emacs の閉包
        # が重いので、通常のパッケージのビルドには入れずに別の check にする
        org-element-diff =
          self.packages.${pkgs.stdenv.hostPlatform.system}.brainium-tools.overrideAttrs
            (old: {
              pname = "org-element-diff";
              nativeCheckInputs = (old.nativeCheckInputs or [ ]) ++ [ pkgs.emacs-nox ];
              env = (old.env or { }) // {
                ORG_DIFF_REQUIRE = "1";
              };
              checkFlags = [ "-run=^(TestParseMatchesOrgElement|Test.*MatchesEmacs)$" ];
            });
      });

      formatter = forAllSystems (
        pkgs:
        pkgs.nixfmt-tree.override {
          runtimeInputs = [ pkgs.go_latest ];
          settings.formatter.gofmt = {
            command = "gofmt";
            options = [ "-w" ];
            includes = [ "*.go" ];
          };
        }
      );
    };
}
