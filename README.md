# hints-golang-wayland

Keyboard hint clicking for Sway and labwc, in pure Go.

Press a key. Short labels appear on the clickable parts of the focused
window. Type a label. The labels go away, and the tool clicks that spot once.
Esc cancels, and a cancel never clicks.

Status: v0.1.0 plus labwc mode. It works on Sway, and on labwc for
maximized or fullscreen windows. It works with GTK, Qt, WebKitGTK, and
Electron apps that have accessibility turned on. It is used daily on one
machine. Expect rough edges with other apps.

## How it works

- The tool reads the element list of the focused window from the
  accessibility bus (AT-SPI over D-Bus). It takes no screenshots and does no
  image recognition.
- Sway gives the window position. The tool adds the element positions to it.
- A Wayland layer-shell overlay shows the labels and takes the keyboard.
- A wlroots virtual pointer sends one left-click.
- The tool runs once per key press and then exits. There is no background
  service.

## Install

### Nix flake

Run it once:

```sh
nix run github:bogorad/hints-golang-wayland
```

The flake gives:

| Output | Use |
|---|---|
| `packages.<system>.default` | The binary (`x86_64-linux`, `aarch64-linux`) |
| `apps.<system>.default` | `nix run` |
| `homeManagerModules.default` | Home Manager module (see below) |
| `overlays.default` | Adds `pkgs.hints-golang-wayland` |
| `devShells.<system>.default` | Go and gopls for development |

### Home Manager

```nix
{
  inputs.hints-golang-wayland = {
    url = "github:bogorad/hints-golang-wayland";
    inputs.nixpkgs.follows = "nixpkgs";
  };
}
```

```nix
{ inputs, ... }:
{
  imports = [ inputs.hints-golang-wayland.homeManagerModules.default ];

  programs.hints-golang-wayland = {
    enable = true;
    settings = {
      font_size = 18;
      apps."md-preview".hide_roles = [ "list item" ];
    };
  };

  wayland.windowManager.sway.config.keybindings."Mod4+i" =
    "exec hints-golang-wayland";
}
```

`settings` becomes `~/.config/hints-golang-wayland/config.json`. The build
checks the file with the tool's own parser, so a wrong key stops the build.

### Release binaries

Each GitHub release has static binaries for `linux-amd64` and `linux-arm64`.
They need no libraries.

### From source

```sh
go build ./cmd/hints-golang-wayland
```

## Bind a key

The tool installs no key binding. Add one to your Sway config:

```
bindsym Mod4+i exec hints-golang-wayland
```

## Make your apps visible

An app must be on the accessibility bus, or the tool finds nothing in it.
The tool then shows a desktop notification with the reason.

| Toolkit | What to do |
|---|---|
| GTK 3 and GTK 4 | Nothing, if the AT-SPI bus runs in your session |
| WebKitGTK | Nothing |
| Electron and Chromium (Signal, Joplin, ...) | Start the app with `ACCESSIBILITY_ENABLED=1` in its environment |
| Qt | Set `QT_LINUX_ACCESSIBILITY_ALWAYS_ON=1` in the session, then log in again |
| WezTerm | Not possible: it has no accessibility support |

An app reads these settings only when it starts. Restart the app after you
change them.

## labwc

What works:

- Windows that are maximized or fullscreen on one output.
- One labwc, for example a nested labwc.

What it needs:

- `AT_SPI_BUS_ADDRESS`, or a session bus that has `org.a11y.Bus`.
- `LABWC_PID` or `XDG_CURRENT_DESKTOP` with `labwc`. labwc sets them itself.

Key binding in `rc.xml`:

```xml
<keybind key="W-i"><action name="Execute" command="hints-golang-wayland" /></keybind>
```

Limits. The tool refuses, with no click, in these cases:

- The window is not maximized or fullscreen on exactly one output.
- Another window has the same title.
- The app is not on the accessibility bus, or no single frame has the
  window title and the size of the output.
- The window, its title, its output, or the window list changes during the
  run.

labwc runs its own key bindings under the overlay. The tool cancels the run
on such a key, but labwc may still move or switch the window.

Set `HINTS_DEBUG=1` to write the match reasons per frame to stderr. It never
writes names or text.

## Configure

Each option exists both as a config-file key and as a command-line flag. The
two come from one table in the code, so they always mean the same thing.
Order: built-in default, then the config file, then the flag.

| Config key | Flag | Default |
|---|---|---|
| `alphabet` | `--alphabet` | `asdfghjklqwertyuiopzxcvbnm` |
| `uppercase` | `--uppercase` | `true` |
| `font_size` | `--font-size` | `16` |
| `colors.text` | `--color-text` | `#ffff00` |
| `colors.background` | `--color-background` | `#000000c0` |
| `colors.typed` | `--color-typed` | `#ffff00` |
| `timeout_seconds` | `--timeout-seconds` | `30` |
| `apps` | `--app-rule 'APP_ID={...}'` | none |

The config file is `~/.config/hints-golang-wayland/config.json`. It is
optional. A path that you give with `--config` must exist.

`apps` holds fixes for single apps, keyed by the Sway `app_id`:
`hide_roles`, `show_roles`, `descend_roles`, `offset`, `min_size`, and
`wake_chromium`. All keys are in [docs/config.md](docs/config.md).

Useful commands:

```sh
hints-golang-wayland check-config        # print the final settings as JSON
hints-golang-wayland --help
hints-golang-wayland completion zsh      # also bash and fish
```

Exit codes: 0 clicked, 1 cancelled, 2 error.

## Safety

- One completed label gives at most one click. Esc, focus loss, and timeout
  give no click.
- The tool reads the focused window again before it shows the labels. If the
  window moved, changed, or lost focus, it stops with no click.
- If two windows of one app match equally, the tool refuses instead of
  guessing.
- The overlay cancels on a new Ctrl, Alt, or Super press, and on any key
  press while one of those is held. A modifier held when the overlay opens
  (for example Super from Super+I) does not count. This holds on Sway too.
- A watchdog ends a stuck run. Sway then removes the overlay and frees the
  keyboard.
- The tool never writes element names or text to logs or notifications.

Privacy note: the AT-SPI bus has no access control. Any local program can
read the accessibility tree of your apps while accessibility is on.

## Limits

- Sway, and labwc for maximized or fullscreen windows only.
- Left-click only.
- Menus and pop-ups that close when they lose focus cannot get labels.
- Chrome web pages are not a target.

## Development

```sh
nix develop
go test ./...
bash testdata/smoke.sh   # end-to-end test in a private headless Sway
```

Design documents: [PRD](docs/PRD.md), [architecture](docs/ARCHITECTURE.md),
[ADRs](docs/adr/), [research](docs/RESEARCH.md),
[design reviews](docs/reviews/), [spike reports](docs/spikes/).

## Credits and license

This is a clean-room rewrite. It exists because of the research and
engineering in [hints by Alfredo Sequeida](https://github.com/AlfredoSequeida/hints).
That project proved the interaction model and mapped the hard parts. It is
GPL-3.0. This repository contains no code and no text from it.

MIT license. See [LICENSE](LICENSE).
