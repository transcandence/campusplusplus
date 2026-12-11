{
  description = "campus dev shell";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      system = "x86_64-linux";
      pkgs = nixpkgs.legacyPackages.${system};
      go_1_26_12 = pkgs.go_1_26.overrideAttrs (old: rec {
        version = "1.26.12";
        src = pkgs.fetchurl {
          url = "https://go.dev/dl/go${version}.src.tar.gz";
          hash = "sha256-e6hJwtfQxIXHm+RGcKNpMQbmwWrbNz2NUPkvW9EAPAE=";
        };
      });
    in {
      devShells.${system}.default = pkgs.mkShell {
        packages = [
          go_1_26_12       # patched Go toolchain
          pkgs.go-tools    # staticcheck
          pkgs.gotools     # deadcode
          pkgs.govulncheck
          pkgs.golangci-lint
        ];
        shellHook = ''
          # Use the Nix-provided Go. Overrides any stale global pin.
          export GOTOOLCHAIN=local
        '';
      };
    };
}
