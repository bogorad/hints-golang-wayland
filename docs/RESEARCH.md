# Research record

This file is the evidence base for [PRD.md](PRD.md)
and [ARCHITECTURE.md](ARCHITECTURE.md). Decisions are in
[adr/](adr/). Entrypoint: [../README.md](../README.md).
It records what was learned and from where.
Facts marked unresolved are open at writing time.

## Clean-room method

Stated once, plainly: this design comes from observed
behavior of an existing tool, from its public issue
themes, and from public protocol and toolkit
documentation. The existing tool is GPL-3.0. This
repository is MIT (see the [LICENSE file](../LICENSE)).
No upstream code was ported. No upstream text was copied.
Disclosure: this is not a strict never-read-the-source
clean room. Research read upstream code to understand
behavior, and a later code review for edge cases was
expressly allowed. We reviewed the AT-SPI backend, the
default config, and the Sway adapter at `main`, plus
the author
video at https://youtu.be/b-NrnemxpBk. Independence here
means: all code and text in this repository are original
expression, written from behavior facts and public
protocol documents. Behavior facts learned from that
review are stated below in our own words, with the
upstream file roles named. Any stronger clean-room claim
is withdrawn.

## Existing behavior, in our words

The reference tool is a Python program (version 0.1.1 at
research time) that labels clickable elements in the
focused window and clicks the one whose label you type.
Repository: [AlfredoSequeida/hints](https://github.com/AlfredoSequeida/hints).

How one run behaves, as observed and reported:

- A window-manager key binding runs a small command. In
  normal hint mode that command sends one request to a
  warm daemon over a Unix socket and exits. Without the
  daemon it falls back to doing the work in-process.
- The daemon finds elements through one of two backends
  behind one interface: accessibility (AT-SPI) first,
  computer vision (OpenCV) second. An empty result from
  the first starts the second. We delete the second.
- Backends return geometry only: positions and sizes. No
  accessible object is kept, so the final action is a
  synthetic mouse click at coordinates.
- Labels all share one length per run, drawn from a
  configured alphabet whose order puts home-row keys
  first. Typing narrows by prefix and repaints. Typed
  letters are drawn in a second color. There is no
  Backspace undo.
- Extra actions exist in the reference tool and are out
  of our v1: digit repeat counts, Shift for right-click,
  a hover modifier, a grab-and-move mode, and a scroll
  mode. Overlapping labels are split into layers with a
  cycle key; dimmed layers stay typable.
- When one candidate remains, the overlay closes first
  and the click runs after a short tick, so the click
  cannot hit the overlay surface. Esc cancels with no
  click.
- Element discovery prefers the AT-SPI Collection query
  in canonical order, with a recursive tree walk as
  fallback. The active window is matched by process ID,
  helped by a `window:activate` event cache in the
  daemon. The default filter wants SENSITIVE and SHOWING
  and excludes container and static-text roles. It does
  not require an Action interface. It does no zero-size,
  bounds, duplicate, or cap hygiene. Per-app rules exist,
  keyed by application name.
- On Wayland it reads window-relative extents, applies a
  per-app scale factor, and adds the window origin. The
  click lands at the element centre.
- The overlay is a GTK window placed with GtkLayerShell:
  overlay layer, exclusive keyboard, a stable namespace
  so users can write compositor layer rules.
- Clicks go through two kernel uinput devices owned by
  the daemon (absolute and relative). Earlier versions
  used an external tool whose multi-monitor absolute
  moves broke, which is why custom devices exist.
  Reference: [#23](https://github.com/AlfredoSequeida/hints/issues/23),
  [#36](https://github.com/AlfredoSequeida/hints/pull/36).
- Compositor support is per-compositor adapter code,
  because Wayland gives clients no universal way to learn
  other windows' geometry: [#2](https://github.com/AlfredoSequeida/hints/issues/2).
  Sway data comes from `swaymsg` piped into `jq`, three
  process pairs per trigger. A bar-height subtraction and
  later re-addition in that path is a known misalignment
  source; the documented user fix is manual overlay
  offsets: [#18](https://github.com/AlfredoSequeida/hints/issues/18).
- Labwc has no backend, no issue, and no wiki mention in
  the reference project. Searches at research time found
  no evidence anyone runs it there.
- Setup is heavy: a guided root step writes environment
  variables system-wide, loads the uinput module, writes
  a udev rule, and adds the user to the `input` group.
  Keybindings are never installed by the project. That
  last split is correct and we keep it.
- A warm-daemon change (keep connections, caches, and one
  reusable overlay; reload config per trigger; refuse a
  second concurrent overlay) was reported to run 2–3×
  faster: [#104](https://github.com/AlfredoSequeida/hints/pull/104).
  Speed alone does not force a daemon in Go. The
  active-window event cache cannot decide a match alone
  (review F-02); it only orders candidates. The
  maintainer keeps the warm daemon (decision
  2026-12-08), hardened per session, with an in-process
  run when it is down. Latency is measured on both paths.

## Issue and PR themes

Counts at research time: 77 issues
(17 open, 60 closed); 30 pull requests (8 open, 20 merged,
2 closed unmerged: [#96](https://github.com/AlfredoSequeida/hints/pull/96),
[#68](https://github.com/AlfredoSequeida/hints/pull/68)).
Releases seen: 0.0.7, 0.1.0, 0.1.1.

Coordinates, scaling, multi-monitor — the largest defect
cluster. Open examples: [#48](https://github.com/AlfredoSequeida/hints/issues/48)
(warp error when no output sits at 0,0; fix attempt
[#69](https://github.com/AlfredoSequeida/hints/pull/69) still open),
[#62](https://github.com/AlfredoSequeida/hints/issues/62)
(scale 1.6 misplaces labels; fix attempt
[#64](https://github.com/AlfredoSequeida/hints/pull/64) open,
not reproduced by the maintainer),
[#67](https://github.com/AlfredoSequeida/hints/issues/67) (mixed outputs),
[#109](https://github.com/AlfredoSequeida/hints/issues/109)
(daemon mode cuts off the overlay where standalone mode
does not; root cause unresolved). Closed with workarounds:
[#18](https://github.com/AlfredoSequeida/hints/issues/18),
[#61](https://github.com/AlfredoSequeida/hints/issues/61),
[#23](https://github.com/AlfredoSequeida/hints/issues/23).
Lesson we adopt: three coordinate spaces meet here, and
manual global knobs do not model per-output scale or
non-zero origins. Our design uses one transform chain.

Accessibility gaps. [#117](https://github.com/AlfredoSequeida/hints/issues/117)
(open) reports that Chromium and Electron keep the tree
off until an assistive technology touches it; the tool
then falls back to vision with hundreds of labels.
[#118](https://github.com/AlfredoSequeida/hints/pull/118) (open) describes a
wake-up: call the attributes getter on the frame and poll
about a second; reported results include one app going
from 455 vision labels to 187 accessibility labels.
[#1](https://github.com/AlfredoSequeida/hints/issues/1) shows crowded labels
were a silent vision fallback when environment setup was
missing — with no fallback, our tool must fail visibly.
[#111](https://github.com/AlfredoSequeida/hints/issues/111) (open) and
[#116](https://github.com/AlfredoSequeida/hints/pull/116) (open) record two
daemon hazards: a stale AT-SPI socket path, and the C
library aborting the process on bus connect failure so no
Python handler can catch it; the same PR thread reports
175 leaked uinput device pairs after two weeks. Flatpak
and Snap isolation results conflict across
[#1](https://github.com/AlfredoSequeida/hints/issues/1) and
[#74](https://github.com/AlfredoSequeida/hints/pull/74); unresolved.

Keyboard layouts. [#8](https://github.com/AlfredoSequeida/hints/issues/8),
merged partial fixes
[#66](https://github.com/AlfredoSequeida/hints/pull/66) and
[#106](https://github.com/AlfredoSequeida/hints/pull/106),
[#113](https://github.com/AlfredoSequeida/hints/issues/113) (open: non-Latin
layout means the physical F key never matches), and
[#114](https://github.com/AlfredoSequeida/hints/pull/114) (open: resolve the
physical key across layouts). Our design decodes physical
keycodes through the compositor keymap from the start.

Scope decisions already settled upstream and kept here:
whole-screen hints rejected
([#39](https://github.com/AlfredoSequeida/hints/issues/39)); overlap layers
accepted ([#27](https://github.com/AlfredoSequeida/hints/issues/27),
[#103](https://github.com/AlfredoSequeida/hints/issues/103),
[#108](https://github.com/AlfredoSequeida/hints/pull/108)); label stability
improved by canonical order but not guaranteed
([#16](https://github.com/AlfredoSequeida/hints/issues/16)); background
pre-generation not built because change events do not
track visibility on scroll
([#51](https://github.com/AlfredoSequeida/hints/issues/51)); startup delay
complaints closed by the warm daemon
([#90](https://github.com/AlfredoSequeida/hints/issues/90),
[#100](https://github.com/AlfredoSequeida/hints/issues/100),
[#104](https://github.com/AlfredoSequeida/hints/pull/104)).

Packaging notes. Nix support was requested and closed by
accident with no flake in the repo
([#30](https://github.com/AlfredoSequeida/hints/issues/30)); a flake proposal
stays open ([#112](https://github.com/AlfredoSequeida/hints/pull/112)). A
single Go binary plus a user unit removes most of this
class for us.

## Verified protocol and AT-SPI facts

Each claim below keeps its source. "Inference" marks our
conclusion, not a sourced fact.

### AT-SPI buses, tree, and extents

- AT-SPI does not run on the session bus. A launcher owns
  `org.a11y.Bus` on the session bus; `GetAddress` returns
  the separate accessibility bus address and starts that
  bus on demand. `org.a11y.Status` exposes `IsEnabled` and
  `ScreenReaderEnabled`. `AT_SPI_BUS_ADDRESS` overrides
  lookup. Sources: [at-spi2-core bus README](https://github.com/GNOME/at-spi2-core/blob/main/bus/README.md),
  [launcher source](https://github.com/GNOME/at-spi2-core/blob/main/bus/at-spi-bus-launcher.c).
- The desktop root is `/org/a11y/atspi/accessible/root` on
  the registry; applications appear only after an embed
  handshake. Sources: [implementation walk-through](https://en.trycht.cz/2023/12/15/down-and-down-exploring-the-implementation-of-the-accessibility-subsystem/),
  [Go bridge example](https://github.com/go-widgets/window/blob/v0.113.0/internal/atspi/bus_linux.go).
- Every object implements the Accessible interface: role,
  states, name, children. On-screen means VISIBLE and
  SHOWING together. Source: [Accessible interface docs](https://gnome.pages.gitlab.gnome.org/at-spi2-core/devel-docs/doc-org.a11y.atspi.Accessible.html).
- The Action interface can activate controls without
  coordinates, but it sends no pointer event and is not a
  click. Source: [Action interface docs](https://gnome.pages.gitlab.gnome.org/at-spi2-core/devel-docs/doc-org.a11y.atspi.Action.html).
  Inference: not the v1 click path.
- `GetExtents` coordinate types are screen (0), toplevel
  window (1), and parent (2). Sources: [Component docs](https://gnome.pages.gitlab.gnome.org/at-spi2-core/devel-docs/doc-org.a11y.atspi.Component.html),
  [CoordType](https://docs.gtk.org/atspi2/enum.CoordType.html),
  [get_extents](https://docs.gtk.org/atspi2/method.Component.get_extents.html).
- On Wayland, global coordinates do not exist for clients;
  window frame coordinates read as 0,0, and tools needing
  a global view break. This is long-known breakage.
  Sources: [freedesktop accessibility on Wayland](https://wiki.freedesktop.org/Accessibility/Wayland/),
  [GNOME bug 797424](https://bugzilla.gnome.org/show_bug.cgi?id=797424),
  [Newton update](https://blogs.gnome.org/a11y/2024/06/18/update-on-newton-the-wayland-native-accessibility-project/),
  [reference-window note](https://valadoc.org/atspi-2/Atspi.set_reference_window.html).
  Inference: window-relative extents plus a compositor
  window origin is the only sound chain. A secondary
  implementer note says the same and calls window
  correlation the weak joint: [a11y-plan notes](https://github.com/MaxLeiter/jailbreak/blob/main/x11/docs/a11y-plan.md).
- Bulk reads exist for a reason: the Cache returns all of
  an app's objects with roles and states at once, while
  extents are never cached and cost one synchronous call
  each. Sources: [Cache docs](https://gnome.pages.gitlab.gnome.org/at-spi2-core/devel-docs/doc-org.a11y.atspi.Cache.html),
  [caching mail](https://mail.gnome.org/archives/gnome-accessibility-devel/2013-October/msg00000.html),
  [AT-SPI on D-Bus background](https://wiki.linuxfoundation.org/accessibility/atk/at-spi/at-spi_on_d-bus).
  Qt is documented to use an older Cache signature:
  [toolkits page](https://gnome.pages.gitlab.gnome.org/at-spi2-core/devel-docs/toolkits.html).

### Enablement per toolkit

- The bus starts at login only when a GNOME accessibility
  setting is on; otherwise on demand. Writing `IsEnabled`
  can persist that setting session-wide. Sources:
  [bus README](https://github.com/GNOME/at-spi2-core/blob/main/bus/README.md),
  [launcher source](https://github.com/GNOME/at-spi2-core/blob/main/bus/at-spi-bus-launcher.c).
- GTK apps publish without special flags once the bus is
  on. Sources: [GTK4 accessibility](https://blogs.gnome.org/gtk/2020/10/21/accessibility-in-gtk-4/),
  [toolkit architecture](https://gnome.pages.gitlab.gnome.org/at-spi2-core/devel-docs/architecture.html),
  [toolkit quirks survey](https://xa11y.dev/explanation/accessibility-quirks/).
- Qt needs both status flags on, or its always-on
  environment variable. Sources: [Qt QAccessible docs](https://doc.qt.io/qt-6.12/qaccessible.html),
  [Arch accessibility wiki](https://wiki.archlinux.org/title/Accessibility).
- Chromium and Electron show an empty skeleton tree
  unless launched with the renderer accessibility flag,
  and the bus must be on before the app starts. Sources:
  [Chromium testing docs](https://www.chromium.org/developers/accessibility/testing/automated-testing/ax-inspect/),
  [Arch accessibility wiki](https://wiki.archlinux.org/title/Accessibility),
  [toolkit quirks survey](https://xa11y.dev/explanation/accessibility-quirks/).
  A secondary report claims an attributes call also
  wakes the tree; treat as unverified: [trycua issue 4768](https://github.com/trycua/cua/issues/4768).
- Firefox gates on the enabled status and, since version
  131, notices mid-session changes. Sources:
  [Mozilla bug 1900668](https://bugzilla.mozilla.org/show_bug.cgi?id=1900668),
  [Mozilla bug 693343](https://bugzilla.mozilla.org/show_bug.cgi?id=693343).
  A secondary claim that an extra environment variable is
  required conflicts with the primary sources: unresolved.
- On Sway, a long-open issue and a later report show empty
  app lists with everything installed, consistent with
  enablement never being turned on in a bare session
  (inference, cause not proven): [sway issue 6427](https://github.com/swaywm/sway/issues/6427).
- Maintainer warning, kept verbatim in substance: do not
  expect all applications to implement AT-SPI completely,
  and the bus is unauthenticated, an X11-like exposure.
  Source: [GNOME discourse thread](https://discourse.gnome.org/t/accessibility-service-and-accessibility-services-suggestion-and-question/6406).

### Wayland protocols on Sway and Labwc

- Both compositors tracked wlroots 0.19 at research time
  (Sway 1.11, Labwc 0.9.0). Sources: [Sway 1.11 release](https://github.com/swaywm/sway/releases/tag/1.11),
  [Labwc 0.9.0 release](https://github.com/labwc/labwc/releases/tag/0.9.0).
- Sway provides layer-shell, foreign-toplevel, virtual
  pointer and keyboard, and xdg-output, and hides these
  privileged globals from sandboxed security-context
  clients while normal clients see them without a consent
  dialog. Sources: [sway server source](https://github.com/swaywm/sway/blob/master/sway/server.c),
  [security-context PR 7648](https://github.com/swaywm/sway/pull/7648).
- Labwc lists layer-shell, virtual pointer,
  foreign-toplevel, fractional scale, and xdg-output as
  complete, and explicitly has no IPC. Sources:
  [labwc-scope](https://github.com/labwc/labwc-scope/),
  [labwc seat source](https://github.com/labwc/labwc/blob/master/src/seat.c),
  [labwc issue 1873](https://github.com/labwc/labwc/issues/1873).
- Layer-shell exclusive keyboard gives the topmost
  exclusive surface in top or overlay layers the keyboard;
  with several in one layer the winner is not guaranteed.
  Sources: [wlr-layer-shell protocol](https://wayland.app/protocols/wlr-layer-shell-unstable-v1),
  [wlroots PR 2555](https://github.com/swaywm/wlroots/pull/2555).
  Labwc behavior is described by its maintainer as almost
  identical to Sway, with an on-demand edge case that
  argues for the overlay layer: [labwc issue 668](https://github.com/labwc/labwc/issues/668).
- The virtual-pointer protocol takes normalized absolute
  motion against declared extents, then button events,
  grouped by a frame request; wlroots ships a reference
  client doing exactly that. Sources:
  [virtual-pointer protocol](https://wayland.app/protocols/wlr-virtual-pointer-unstable-v1),
  [wlroots implementation](https://github.com/external-mirrors/wlroots/blob/2cec06a4/types/wlr_virtual_pointer_v1.c),
  [reference client](https://github.com/swaywm/wlroots/blob/master/examples/virtual-pointer.c).
- Virtual keyboard is excluded. The specific local claim
  (a named Sway version corrupting keymaps) found no
  public confirmation — unresolved as stated — but the
  failure class is publicly proven across compositors
  and years. Sources: [wtype issue 6](https://github.com/atx/wtype/issues/6),
  [labwc issue 1796](https://github.com/labwc/labwc/issues/1796),
  [labwc PR 1816](https://github.com/labwc/labwc/pull/1816),
  [niri issue 2314](https://github.com/niri-wm/niri/issues/2314),
  [cosmic-comp issue 2081](https://github.com/pop-os/cosmic-comp/issues/2081).
  Protocol facts: [virtual-keyboard protocol](https://wayland.app/protocols/virtual-keyboard-unstable-v1).
- Fractional scale sends a preferred scale as
  numerator/120 per surface; xdg-output gives logical
  position and size in global logical space. Sources:
  [fractional-scale protocol](https://wayland.app/protocols/fractional-scale-v1),
  [xdg-output protocol](https://wayland.emersion.fr/protocol/xdg-output-unstable-v1.html),
  [Wayland core spec](https://wayland.freedesktop.org/docs/html/apa.html).
  Rounding drift of a pixel or two is documented:
  [sway issue 7463](https://github.com/swaywm/sway/issues/7463),
  [xwayland-satellite issue 479](https://github.com/Supreeeme/xwayland-satellite/issues/479).
- Foreign-toplevel exposes title, app ID, and state only
  — no geometry, no process ID. Sources:
  [foreign-toplevel protocol](https://wayland.app/protocols/wlr-foreign-toplevel-management-unstable-v1),
  [wlroots header docs](https://wlroots.pages.freedesktop.org/wlroots/wlr/types/wlr_foreign_toplevel_management_v1.h.html),
  [ext-list limitation](https://github.com/pop-os/cosmic-comp/issues/3002).
- Sway IPC `GET_TREE` is the exception: absolute `rect`,
  content `window_rect`, focus, visibility, app ID.
  Sources: [sway-ipc man page source](https://github.com/swaywm/sway/blob/master/sway/sway-ipc.7.scd),
  [ipc-json source](https://github.com/swaywm/sway/blob/master/sway/ipc-json.c),
  [rect semantics history](https://github.com/swaywm/sway/issues/3821).
- Portals do not help on wlroots today: no RemoteDesktop
  or InputCapture in the wlroots portal, and even where
  they exist they give input only, never a tree or
  geometry. Sources: [portal-wlr issue 2](https://github.com/emersion/xdg-desktop-portal-wlr/issues/2),
  [portal-wlr issue 278](https://github.com/emersion/xdg-desktop-portal-wlr/issues/278),
  [RemoteDesktop docs](https://flatpak.github.io/xdg-desktop-portal/docs/doc-org.freedesktop.portal.RemoteDesktop.html),
  [InputCapture docs](https://flatpak.github.io/xdg-desktop-portal/docs/doc-org.freedesktop.portal.InputCapture.html).

### Go ecosystem fitness

Verdicts below are ours (inference). Facts keep sources.

- D-Bus client: use `github.com/godbus/dbus/v5`. Pure Go,
  actively released, goroutine-safe connections, signal
  channels. No cgo. Sources: [package page](https://pkg.go.dev/github.com/godbus/dbus/v5),
  [releases](https://github.com/godbus/dbus/releases),
  [repo](https://github.com/godbus/dbus/).
- AT-SPI client library: none standalone found. Hand-roll
  it over godbus. Internal, non-importable copies in other
  projects prove the pattern (address lookup, Cache walk,
  extents) and are reference reading only. Sources:
  [krate AT-SPI package](https://pkg.go.dev/github.com/kratejs/krate/packages/native/internal/atspi),
  [axx AT-SPI client](https://github.com/nimbusxr/axx/blob/v0.8.10/packs/desktop/internal/atspi/atspi_linux.go).
- Wayland client, pure Go: `rajveermalviya/go-wayland`
  is archived, with no recent push. Do not start
  on it. Source: [archived repo](https://github.com/rajveermalviya/go-wayland).
- Wayland client, pure Go fork: evaluate
  `vcaesar/go-wayland` first. It claims generated wlr
  bindings including layer-shell and virtual pointer.
  Risk: young fork of archived code. Audit before trust.
  Spike A (2026-12-08): v0.50.0 works with limits; see
  "Spike results".
  Source: [package page](https://pkg.go.dev/github.com/vcaesar/go-wayland).
- Wayland client plus scanner: `Nomadcxx/sysc-wayland`
  is viable with own code generation from wlr-protocols
  XML. Source: [package page](https://pkg.go.dev/github.com/Nomadcxx/sysc-wayland).
- Wayland via libwayland FFI: `lukem570/wayland-go` and
  `bnema/go-wayland-bindings` are interesting but
  immature. Fallback only. Sources: [wayland-go](https://github.com/lukem570/wayland-go),
  [go-wayland-bindings](https://pkg.go.dev/github.com/bnema/go-wayland-bindings).
- Wayland via cgo: always works for any protocol XML,
  at build cost. Last fallback, by recorded decision.
- Label text: `golang.org/x/image/font` with an embedded
  font into shared-memory buffers. No shaping is needed
  for 1-3 ASCII letters. Sources: [opentype package](https://github.com/golang/image/blob/master/font/opentype/opentype.go),
  [drawer example](https://github.com/golang/freetype/blob/master/example/drawer/main.go).
- Click fallback uinput: last resort only. It needs
  `/dev/uinput` write access, and any holder can inject
  input into every session. Strictly worse than virtual
  pointer on wlroots. Sources: [go-uinput](https://github.com/sashko/go-uinput),
  [evdev permission notes](https://github.com/kenshaw/evdev/blob/e084f314/README.md).
- Protocol XML sources for code generation:
  [wlr-protocols](https://github.com/swaywm/wlr-protocols/tree/master/unstable),
  [xdg-output XML](https://gitlab.freedesktop.org/wayland/wayland-protocols/-/blob/master/unstable/xdg-output/xdg-output-unstable-v1.xml).

## Global ADR guidance

We read the maintainer central ADR store
(readme, index, taxonomy, templates, five clusters, and
16 records) in full. No central ADR mentions Wayland,
Sway, Labwc, AT-SPI, MIT licensing, GitHub release
practice, Beads, or PRD format. No hard conflict exists
with the locked calls: Go, docs first, Sway must, Labwc
bonus, AT-SPI only, left-click only.

Binding and default decisions that shape this project:

- `go-default-language-and-packaging`: Go is the default.
  Commit `go.mod` and `go.sum`, never `vendor/`. Package
  with Nix `buildGoModule` and pinned `vendorHash`.
  Gates: `gofmt`, `go vet ./...`, `go test ./...`.
  Synthetic test data only.
- `go-cli-cobra-carapace`: person-run Go tools use Cobra
  and Carapace. Help on stdout exit 0. One local ADR per
  tool in `docs/adr`, updated with every contract change.
- `reproducible-project-dev-shell` and
  `pinned-external-sources`: Nix flake dev shell with
  committed lock. Pin every build input. No secrets in
  shell files.
- `structured-logging`: stable event names and fields,
  redaction before output.
- `stateless-sensitive-processing`: discard raw sensitive
  input. Here: AT-SPI data in memory only, one click as
  the single side effect, retries safe before it.
- `test-orchestration`: named fast and full checks.
  Report selected checks as selected. Report skips with
  reasons.
- `lsp-diagnostics-quality-gate`: language-server
  diagnostics block completion unless scoped out in an ADR.
- `hierarchical-operational-knowledge`: one owner per
  document type. Status words include `proposed`.

Named tensions, resolved in local ADRs, never by silence:
Nix-first rules vs a public MIT repo (dual build path);
the `.envrc` `git pull` default (kept, as
`git pull --ff-only`; operator decision 2026-12-08);
`DynamicUser` vs a user-session Wayland tool (rule not
applicable, no secrets); Cobra vs daemon form (Cobra
applies, a person runs the trigger); Go-only rule vs
Wayland library risk (spike-gated, ADR-0005); structured
logs vs minimal retention (redaction table in
[ARCHITECTURE.md](ARCHITECTURE.md)).

## Edge cases from code and video review

This review was expressly allowed. Scope: the upstream
AT-SPI backend, default config, and Sway adapter at
`main`, plus the author video
(https://youtu.be/b-NrnemxpBk). All statements below are
behavior facts in our words. No code or text was copied.

- Tray-hidden windows keep the ACTIVE state. A window
  minimized to a status tray (Discord is the named
  example) still looks active to AT-SPI. Only the
  compositor process ID check filters it out. This is
  the upstream code's stated reason; we did not verify
  it live (unverified). Our design keeps the PID check
  mandatory and does not use ACTIVE for the match.
- ACTIVE state lag and cold start. After a focus change
  the ACTIVE state can arrive late, and a daemon started
  after focus never receives the activate event.
  Upstream retries the search 3 times with 50 ms gaps.
  Our adapter does bounded retries the same way, for
  zero matching frames. We do not order candidates by
  ACTIVE: our grab deactivates the target first
  (verified, repair review R-2).
- A desktop shell can inject a fake focused app.
  Upstream skips a GNOME frame pseudo-application by
  description text. Irrelevant on Sway and Labwc, but it
  proves desktop children are not all real apps: null
  children also occur and are skipped one by one.
- Corner elements can report a position of -1. GTK4
  corner items do this. A hard outside-window drop would
  delete valid targets. Our hygiene clamps and tests
  the centre instead.
- Dirty tree data is normal. Hidden menus, scrolled-out
  items, and children of hidden containers appear with
  plausible states. State checks alone do not prune
  them. Our walk prunes non-SHOWING parents, and hygiene
  drops centres outside the window.
- The recursive fallback is expensive by design. It
  computes extents for every node before any filter,
  prunes a whole subtree at the first negative origin
  (the Collection path only skips that one element),
  and re-reads child counts while apps can mutate the
  tree. The author reports latency up to about
  10 seconds on apps without the Collection interface.
  Our order, after spike B: a parallel walk first (16
  calls in flight, 250 ms per call), Collection where
  the toolkit has it, Cache only as a speed-up; filter
  first, extents for survivors only; per-element skip
  and the same ancestor rule in every path; one hard
  deadline. Spike B measured the walk on widget-factory
  at 49 ms (GTK3) and 86.7 ms (GTK4), cold, single
  samples.
- Detail logging changes timing. Per-element name, role,
  and state logs cost extra D-Bus calls, so upstream
  puts them below DEBUG. Our diagnostic mode stays out
  of the collection hot path.
- Window extents are frozen at gather start upstream,
  on the stated ground that the window cannot move
  during a synchronous gather. Long gathers break that
  ground. We re-check the target window and the chosen
  element before the click, and watch Sway events for
  the whole run. Any change cancels. The origin alone is
  not enough (review F-01).
- Sway adapter traps, all from the current upstream
  adapter shape: three `swaymsg` plus `jq` process pairs
  per trigger; bar height derived as output height
  minus workspace height and subtracted from the window
  y (breaks with other bar layouts, manual offsets are
  the documented fix); the focused query can return a
  workspace or output node on an empty workspace;
  `app_id` can be null. Our adapter uses one IPC
  connection, no bar term, and explicit no-window and
  null-`app_id` handling.
- Video vs current code drift: the video describes
  `wtype` mouse simulation as hit or miss per
  compositor. Current `main` uses custom kernel uinput
  absolute and relative devices instead. Treat the video
  as design history, not as a current fact source.
- Video confirms parts of the shape we keep:
  per-compositor backends exist because Wayland has no
  universal window-geometry query; visibility filtering
  exists because the tree contains unrendered and
  off-screen elements. Upstream queries Collection
  first and walks second; our order differs (parallel
  walk first, Collection where the toolkit has it, Cache
  only as a speed-up), because GTK4 has no Collection
  and spike B found the Cache incomplete or lazy.
  The vision fallback the video describes for
  non-accessible apps is deleted in our v1 by lock.

## Top risks for AT-SPI-only v1, ranked

1. No global coordinates on Wayland (proven). Sway IPC
   is the fix. No Labwc fix is known. This defines the
   support matrix.
2. Silent empty trees (proven per toolkit): bus off at
   app start, Chromium without its flag, Qt without both
   status flags. Without `doctor`, this looks like a
   crash to the user.
3. Invisible UI stays invisible: canvas, OpenGL, games,
   terminal text, web canvas. Dead zones by design in
   v1. JEV later is the stated answer.
4. Window correlation. A PID alone cannot tell the
   windows of one process apart. Our match needs PID,
   frame size, and name together, and refuses when two
   frames pass. Flatpak apps show a proxy PID. A wrong
   match offsets every hint.
5. Extents cost and churn: many synchronous calls per
   snapshot, objects die mid-walk. Timeouts, candidate
   filtering, and a snapshot deadline are mandatory.
6. Extents units and frame origin offsets per toolkit
   under fractional scale, CSD, and floating: partly
   undocumented. Must be measured (spike E).
7. Focus steal: the overlay takes the keyboard. Sway
   then deactivates the target and closes its popups
   (verified, repair review R-2), before our snapshot.
   Menu and popover hinting is out of v1. The snapshot
   is of a backdrop window; its geometry can differ from
   the active state (unverified; spike E).
8. Privileged protocols are hidden from sandboxed
   clients on Sway. This tool must run unsandboxed.
9. The AT-SPI bus is unauthenticated. Session-wide
   enablement widens local exposure. Say so in user docs.
10. Go Wayland maturity: the chosen binding becomes
    owned code. Budget for its maintenance.
11. Stale target at click time: Sway key bindings stay
    live under a layer surface without an inhibitor, and
    hidden windows keep their rect. A re-check of the
    origin alone clicks a wrong place. Fixed in design by
    the full re-check, the event watch, and the
    inhibitor (ADR-0004).
12. Pointer re-basing and constraints: a pointer-map
    rule from any config source moves the click to one
    output; a target's pointer constraint returns at
    release. The landing check covers the first. The
    second is a stated residual risk (ADR-0004).
13. In-window occlusion: a modal or toast inside the
    target window keeps the element SHOWING with the same
    rect. The AT-SPI hit test covers it where the
    toolkit supports it. Spike B: the hit test works on
    GTK3 and GTK4 widget-factory; the modal case itself
    is not tested.

## Unresolved items

- Labwc window-origin and PID source: none found in
  public protocols or docs. Options: restricted mode
  with live proof, a future compositor feature, or no
  Labwc support in v1. See ADR-0003. Note (2026-12-08):
  Labwc work moved to another project. Labwc restricted
  mode and spike D: TBD — owned by another project. The
  Labwc evidence in this file stays as input for it.
- Local Sway keymap claim: home memory reports that
  `wtype` virtual-keyboard exit corrupts client keymaps
  on Sway 1.12. No public source confirms that exact
  version claim. The bug class is proven in public.
- AT-SPI extents units (logical vs device pixels) per
  toolkit under fractional scale: undocumented. Measure.
- Popup and menu extents reference frame (popup surface
  or parent window): untested in sources found.
- Chromium attributes wake-up reliability across
  versions: one upstream PR report and one secondary
  public report. Needs the live test.
- Firefox extra environment variable claim: secondary
  and primary sources conflict.
- Qt old Cache signature handling in a Go client: known
  deviation, no Go reference found that accepts both.
- Flatpak and Snap AT-SPI reachability: reports
  conflict. No promise in v1.
- Whether any user runs the reference tool on Labwc by
  forcing another backend: no evidence found.
- Root cause of the reference tool daemon-vs-standalone
  overlay cutoff (issue 109): unresolved upstream. We
  rebuild surfaces per run until reuse is proven safe.
- Frame origin offset under CSD for GTK3, GTK4,
  Chromium, and Electron, in active and backdrop state:
  unverified. GTK3 shadow inclusion: likely; the shadow
  may be asymmetric. Spike E measures it.
- `Component.GetAccessibleAtPoint` in WINDOW coordinates:
  works on GTK3 and GTK4 widget-factory (spike B). Qt,
  Chromium, and Firefox: not measured. Modal or banner
  over the target: not tested.
- Whether each toolkit emits `window:activate` or
  regains ACTIVE fast after the overlay release:
  unverified. Spike B did not do this check.
- Snapshot time on a large tree (about 5,000 objects):
  not measured in spike B; the operator tests it
  interactively.
- Whether any public source tells a client that another
  client holds a pointer constraint: none known (likely
  none).
- Whether the GTK4 AccessKit backend offers the Cache
  interface: unverified.
- Whether a Sway seat `map_to_output` rule applies to the
  virtual pointer: the repair review verified that seat
  map rules re-base pointer devices; a live test with
  the virtual pointer is still open. Spike C tests it
  with a rule set at runtime.
- Whether one-frame and two-frame click sequences give
  exactly one activation per toolkit: unverified.
  Spike C counts it.
- The Flatpak accessibility PID: likely the
  `xdg-dbus-proxy` PID. Spike B could not test it
  (Flatpak not available); it needs a separate test.
- Which Sway IPC events the overlay grab emits with a
  real target window: unverified. Spike A saw no
  `window` or `workspace` event during the grab or at
  release, but no other window existed in that headless
  run. The release emits a `window` `focus` event for
  the target (verified, repair review, by source).
- Side effects of setting `ScreenReaderEnabled` for Qt,
  session-wide: unverified scope.

## Adversarial review facts (2026-12-08)

The review in
[reviews/2026-12-08-adversarial-design-review.md](reviews/2026-12-08-adversarial-design-review.md)
checked claims against primary sources. Its source list
and line references are there. Facts that changed this
design, with the review's labels:

- Sway runs key bindings under a focused layer surface
  unless a shortcuts inhibitor is active; Sway honors the
  inhibitor for any focused surface by default. Verified.
- Sway keeps a hidden window's `rect` and reports a
  separate `visible` field. Verified.
- Correction (repair review R-2): a layer-surface grab
  does deactivate the app view and close its popups.
  The first review said the opposite; that was wrong.
  Sway `seat.c` (master, 2026-12-08): line 1329,
  `seat_set_focus_surface(..., true)`, calls
  `seat_send_unfocus` (line 1288), which calls
  `view_close_popups` and `view_set_activated(false)`
  (lines 1075-1076). On release, Sway focuses and
  activates the view again, and that emits a `window`
  `focus` IPC event (lines 1307-1310 and 1197-1198).
  Verified by the repair review.
- wlroots maps a normalized absolute pointer value onto
  the layout box, not onto global 0,0. Sway maps a
  pointer created with an output to that output.
  Verified.
- Layer-shell exclusive zone 0 places a surface inside
  the usable area; only -1 extends it over bars.
  Several exclusive surfaces race for the keyboard on
  Sway. Verified.
- Sway centres a floating or fullscreen client that is
  smaller than its box; IPC does not report the centred
  position; IPC reports pending layout. Verified.
- GTK3 WINDOW extents are relative to the toplevel
  GdkWindow. Verified. GTK4 has no Collection interface.
  Verified.
- Flatpak connects apps to the accessibility bus through
  a proxy. Verified.
- Sway does not import `WAYLAND_DISPLAY` or `SWAYSOCK`
  into the systemd user manager by default. Verified.

Repair review facts (2026-12-08), from Sway master
(`seat.c`, `keyboard.c`, `input-manager.c`, `cursor.c`,
`ipc-server.c`, `config.c`, `layer_shell.c`) and GTK3
`gtkwindowaccessible.c`. Labels are the repair
reviewer's:

- `get_config` returns the main config text only. It
  is filled while the main file is read, so included
  files and runtime `swaymsg input ... map_to_output`
  commands are not in it (`ipc-server.c` lines 908-917,
  `config.c` lines 737-749). Verified.
- A seat pointer-map rule re-bases pointer devices onto
  one output (`seat.c` lines 698-720). Verified.
- Sway applies lock and confine pointer constraints to
  every pointer motion, virtual pointer included
  (`cursor.c` lines 298-319). The constraint clears
  while a layer surface has focus (`seat.c` line 1083)
  and returns when the view gets focus back. Verified.
- With an active inhibitor, every Sway binding not
  marked `--inhibited` stops (`keyboard.c` lines
  451-453). Verified.
- In GTK3 the frame's WINDOW extents origin is the
  frame's own origin, so it reads `(0, 0)` by
  construction. Verified. So a frame check cannot prove
  where element extents start.

## Spike results

Home for measured data tables from spikes A, B, C, and E
(ARCHITECTURE "Spike plan"). Verdicts go to ADR-0005.
Labwc results (spike D) are not expected here: TBD —
owned by another project. Spikes C and E: not run yet.

### Spike A: Go Wayland binding (2026-12-08)

Source: [docs/spikes/spike-a-wayland.md](spikes/spike-a-wayland.md).
Headless Sway, no graphical session. Binding:
`vcaesar/go-wayland` v0.50.0, works with limits.

| Scenario | Output | map to first `kb.enter` | first commit to `kb.enter` | landing (within 1 px) |
|---|---|---|---|---|
| scale 1.0 | 1920x1080 | 156 µs | 6401 µs | 3 of 3 |
| scale 1.5 | 1280x720 | 100 µs | 4118 µs | 3 of 3 |
| dual | HEADLESS-2 1280x720 at (1920,0) | 149 µs | 6586 µs | 3 of 3 |

- Inhibitor `active`: sent on creation, about 6 ms
  before the first map. Not a grab signal.
- Binding suppression, every scenario: F9 before the
  grab fired once, F10 during the grab did not fire,
  F11 after release fired once.
- Shm pools and buffers made and destroyed: 3/3 each.
- The click is proven sent, not received.

### Spike B: AT-SPI over D-Bus from Go (2026-12-08)

Source: [docs/spikes/spike-b-atspi.md](spikes/spike-b-atspi.md).
Headless Sway 2560x1600, private AT-SPI bus,
`gtk3-widget-factory` and `gtk4-widget-factory`.
Verdict: works with limits.

| Toolkit | Cache / Collection / walk | Cache items | Cold walk | Warm Cache p50/p95 | Warm walk p50/p95 | Hit test | PID |
|---|---|---|---|---|---|---|---|
| GTK3 3.24.52 | 64 / 86 / 86 | 236 cold = warm | 49 ms | 17.0 / 49.2 ms | 46.6 / 66.3 ms | 3 of 3 return the element | yes |
| GTK4 4.24.1 | 126 / n/a / 126 | 2 cold, 277 warm | 86.7 ms | 21.4 / 33.2 ms | 73.4 / 93.7 ms | 2 descendant, 1 element | yes |

- Cold walk values are single samples.
- Frame margins (frame minus content, spike data, one
  app): GTK3 40 x 40 (`normal`), 52 x 52 (`csd`); GTK4
  0 x 0. Zero residual on all four live runs.
- Stopped app: GTK3 86 timeouts in 1504 ms, GTK4 126 in
  2004 ms, peak 16 in flight, 250 ms per call. Killed
  app: 62 partial survivors, no hang, no panic.
- Not done: large tree (about 5,000 objects, the
  operator tests it interactively); modal or banner hit
  test; Firefox; Flatpak PID; reactivation signal; Qt
  and Chromium.
