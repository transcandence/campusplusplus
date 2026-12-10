{
  description = "campus dev shell";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      system = "x86_64-linux";
      pkgs = nixpkgs.legacyPackages.${system};
    in {
      devShells.${system}.default = pkgs.mkShell {
        packages = with pkgs; [
          go_1_26          # the Go toolchain itself
          go-tools         # staticcheck
          gotools          # deadcode
          govulncheck
          golangci-lint
        ];
        shellHook = ''
          # Use the Nix-provided Go. Overrides any stale global pin.
          export GOTOOLCHAIN=local
        '';
      };
    };
}
