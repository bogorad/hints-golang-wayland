{
  description = "hints-golang-wayland: keyboard hint clicking for Sway, pure Go";

  inputs = {
    # Same pin as the operator's nix-config; nix-config overrides it with
    # inputs.nixpkgs.follows.
    nixpkgs.url = "github:nixos/nixpkgs/379dd002b492fa9f22837b9b251d9257d78f02b9";
  };

  outputs =
    { self, nixpkgs }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-linux"
      ];
      forAll = f: nixpkgs.lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});
    in
    {
      packages = forAll (pkgs: rec {
        hints-golang-wayland = pkgs.buildGoModule {
          pname = "hints-golang-wayland";
          version = "0.1.0";
          src = self;
          # Update in the same commit as go.mod or go.sum (global Go ADR).
          vendorHash = "sha256-wnmiZt8ebg1PG6HO23UOTKkVY0Hs4wYCLQpkggC1a4M=";
          subPackages = [ "cmd/hints-golang-wayland" ];
          env.CGO_ENABLED = "0";
          ldflags = [
            "-s"
            "-w"
          ];
          meta = {
            description = "Keyboard hint clicking for Sway via AT-SPI";
            homepage = "https://github.com/bogorad/hints-golang-wayland";
            license = pkgs.lib.licenses.mit;
            mainProgram = "hints-golang-wayland";
            platforms = pkgs.lib.platforms.linux;
          };
        };
        default = hints-golang-wayland;
      });

      # Standalone: `nix run github:bogorad/hints-golang-wayland`.
      apps = forAll (pkgs: {
        default = {
          type = "app";
          program = pkgs.lib.getExe self.packages.${pkgs.stdenv.hostPlatform.system}.default;
          meta.description = "Show key hints over the focused Sway window and click one";
        };
      });

      # For a NixOS or Home Manager config that prefers pkgs.hints-golang-wayland.
      overlays.default = final: _prev: {
        hints-golang-wayland = self.packages.${final.stdenv.hostPlatform.system}.default;
      };

      # Home Manager: programs.hints-golang-wayland.{enable,package,settings}.
      homeManagerModules.default = import ./nix/hm-module.nix self;

      checks = forAll (pkgs: {
        package = self.packages.${pkgs.stdenv.hostPlatform.system}.default;
      });

      devShells = forAll (pkgs: {
        default = pkgs.mkShell {
          packages = [
            pkgs.go
            pkgs.gopls
          ];
        };
      });
    };
}
