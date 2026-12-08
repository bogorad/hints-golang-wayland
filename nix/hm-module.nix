# Home Manager module for hints-golang-wayland.
# Usage: imports = [ inputs.hints-golang-wayland.homeManagerModules.default ];
self:
{
  config,
  lib,
  pkgs,
  ...
}:
let
  cfg = config.programs.hints-golang-wayland;
  json = pkgs.formats.json { };
  # The config file is validated at build time with the tool's own parser,
  # so a bad setting fails the Home Manager build, not the key press.
  configFile =
    pkgs.runCommand "hints-golang-wayland-config.json"
      {
        nativeBuildInputs = [ cfg.package ];
      }
      ''
        cp ${json.generate "config.json" cfg.settings} "$out"
        hints-golang-wayland check-config --config "$out" > /dev/null
      '';
in
{
  options.programs.hints-golang-wayland = {
    enable = lib.mkEnableOption "hints-golang-wayland, keyboard hint clicking for Sway";

    package = lib.mkOption {
      type = lib.types.package;
      default = self.packages.${pkgs.stdenv.hostPlatform.system}.default;
      defaultText = lib.literalExpression "inputs.hints-golang-wayland.packages.\${system}.default";
      description = "The hints-golang-wayland package to install.";
    };

    settings = lib.mkOption {
      type = json.type;
      default = { };
      example = lib.literalExpression ''
        {
          alphabet = "asdfghjklqwertyuiopzxcvbnm";
          font_size = 16;
          apps."md-preview".hide_roles = [ "list item" ];
        }
      '';
      description = ''
        Written to {file}`$XDG_CONFIG_HOME/hints-golang-wayland/config.json`.
        Same keys as docs/config.md. Validated at build time with
        `hints-golang-wayland check-config`. Empty means built-in defaults.
      '';
    };
  };

  config = lib.mkIf cfg.enable {
    home.packages = [ cfg.package ];
    xdg.configFile."hints-golang-wayland/config.json" = lib.mkIf (cfg.settings != { }) {
      source = configFile;
    };
  };
}
