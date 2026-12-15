{
  description = "terraform-provider-doit local dev environment";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/a349d4b3ce421fa2a68b233bf13609665ebf0884"; # includes Go 1.27.4
    flake-utils.url = "github:numtide/flake-utils";
  };

  outputs = { self, nixpkgs, flake-utils }:
    flake-utils.lib.eachDefaultSystem (system:
      let
        pkgs = import nixpkgs {
          inherit system;
          config.allowUnfree = true;
        };

        go = pkgs.go_1_27;                # Go 1.27.4 (go.mod toolchain fetched via GOTOOLCHAIN=auto)

        buildInputs = with pkgs; [
          go
          golangci-lint  # Go linter v2.16.0
          terraform      # v1.17.3
        ];

      in
      {
        devShells.default = pkgs.mkShell {
          inherit buildInputs;

          shellHook = ''
            # Show versions
            echo "  Go: $(go version | cut -d' ' -f3)"
            echo "  Terraform: $(terraform -v)"
            echo "  golangci-lint: $(golangci-lint version --format short 2>/dev/null || echo 'unknown')"
          '';
        };
      }
    );
}
