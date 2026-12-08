# Product Requirements — hints-golang-wayland

Status of every behavior below: `proposed`. No code exists yet.
Architecture is in [ARCHITECTURE.md](ARCHITECTURE.md).
Decisions are in [docs/adr](adr/). Evidence is in
[RESEARCH.md](RESEARCH.md). The entrypoint is
[../README.md](../README.md).

## Problem

Pointing with a mouse is slow for keyboard-driven desktop
users. Existing hint tools solve this by labeling on-screen
targets and clicking the one whose label you type. The known
implementation for Linux is written in Python, is GPL-3.0,
depends on root-level input devices, and falls back to
computer vision when accessibility data is missing. That
vision fallback produces crowded, wrong labels and hides the
real setup problem.

We want the same user experience with different rules: a Go
binary, Sway first, accessibility data only, one left-click,
and an honest failure when accessibility data is absent.

## Goals

- G-1: One keypress sequence turns into at most one
  left-click, at the centre of the chosen element. The
  tool never clicks a wrong place: any doubt cancels.
- G-2: Labels appear fast. v1 targets (accepted by the
  operator on 2026-12-08; each is a target to be
  measured by a spike, not a fact): trigger to labels
  p95 under 150 ms for the synthetic app on Sway, daemon
  path, one output, scale 1 (integration gate); snapshot
  deadline 1.5 s and default label cap 500 (spike B).
  A warm daemon holds the
  expensive connections. The in-process path is measured
  and reported, not gated.
- G-3: Failure is explicit. No elements means no overlay, no
  click, and a diagnosable reason.
- G-4: No vision. No screenshot is ever taken.
- G-5: No root setup. No kernel input device. No group
  membership change.
- G-6: The design leaves a clean seam for a future JEV
  element source and for later compositor work.

## Non-goals for v1

- Right-click, middle-click, double-click, repeat counts.
- Hover, drag and drop, grab-and-move, scroll mode.
- Synthetic typing or any virtual-keyboard use.
- Whole-screen hints across windows. One focused window
  only. Switch windows with the window manager, then hint.
- X11, XWayland windows, GNOME, KDE, Hyprland, Niri, or
  any compositor other than Sway. X11 is out of scope
  fully. Labwc support: TBD — owned by another project
  (below); v1 gives the unsupported error there.
- Background pre-computation of hints. Snapshot on trigger
  only; cached trees go stale.
- Labels on more than one output in one run.
- Menu and popover hinting. Sway closes the target's
  popups and deactivates it when the overlay takes the
  keyboard (verified, repair review R-2, Sway `seat.c`).
- Flatpak apps (their accessibility peer is a proxy).
- Reading or storing element text, names, or page content
  beyond an opt-in diagnostic listing.
- Installing keybindings, editing system files, or any
  guided root setup step.

## Scope table

| Item | v1 |
|---|---|
| Sway | Must work. Blocking acceptance gate |
| Labwc | Explicit unsupported error in v1. Restricted mode and acceptance criteria: TBD — owned by another project |
| Element source | AT-SPI only |
| Fallback source | None |
| Action | One left-click per completed label |
| Overlay | Wayland layer-shell, one surface on the target output |
| Click device | wlroots virtual pointer, unbound |
| Config | One JSON file, string enums |
| Daemon | Warm; Sway `exec` or systemd user unit bound to `graphical-session.target`; in-process run when down |
| JEV | Interface seam only. Not built |

## Definitions

**Click** means a synthetic pointer event sequence from the
wlroots virtual-pointer protocol: absolute move to the
element centre in its own frame, then left button press
and left button release in one frame. It does not mean
the AT-SPI Action
interface. AT-SPI activation sends no pointer event and has
different semantics, so it is not the v1 click.

**Element** means one accessible object that passes the v1
filter and hygiene rules and yields a usable rectangle.
An element is geometry only for the rest of the system:
a window-relative rectangle plus diagnostic metadata.

**Labwc position** means: the core must be
compositor-neutral; Sway must not be hard-coded into the
hint engine, so another project can add a Labwc adapter
without core changes. In this project, v1 on Labwc gives
the explicit unsupported error and never guesses an
origin. Labwc restricted mode, its spike, and its
acceptance criteria: TBD — owned by another project.
Labwc never blocks the Sway release.

**Fail cleanly** means: the invocation ends with no labels
and no click (a transparent grab surface, if already
mapped, is destroyed at once), the trigger exits non-zero
or reports a named
error class, a structured log event records the reason
without element text, and `doctor` can reproduce the same
diagnosis on demand.

**Snapshot** means the one-time element collection taken at
trigger time. Hints never refresh from change events while
the overlay is open.

## User flow

1. The user presses a compositor key binding that executes
   `hints-golang-wayland` (bare run means `trigger`).
2. The trigger sends one request to the daemon of its
   session over a Unix socket and reports the outcome,
   then exits. If no daemon serves the session, the
   trigger does the same run in-process.
3. The run identifies the focused window and starts a
   watch on Sway window, workspace, and output events.
4. The run maps one transparent overlay surface on the
   target output and takes exclusive keyboard input, with
   Sway key bindings inhibited.
5. The run collects an AT-SPI snapshot, filters it, and
   assigns labels. If the snapshot is empty, the run fails
   cleanly.
6. Each typed letter keeps only labels with that prefix and
   repaints. The typed prefix is drawn in a distinct color.
7. Backspace removes the last typed letter. Esc cancels.
   Losing keyboard focus also cancels. A workspace switch,
   a window change, an output change, a pointer button on
   the overlay, or the run deadline also cancels.
8. When exactly one candidate remains, the run moves the
   pointer to the target and checks that it landed on the
   overlay at the expected point. Then it destroys the
   overlay surface, waits for the target to be active
   again, re-checks the target, then clicks once. A
   failed check cancels.
9. The user is back in the target window. No state persists
   from the run except logs.

## Functional requirements

Status `proposed` applies to every FR below.

### Trigger and daemon

- FR-1: Bare `hints-golang-wayland` behaves as `trigger`.
- FR-2: `trigger` is thin when a daemon serves its
  session: it forwards one request to the daemon and
  surfaces refusal or failure honestly.
- FR-3: `daemon` runs in the user session, holds the AT-SPI
  and Wayland connections warm, and serves one overlay at
  a time. A second trigger during an active run is
  refused, not queued. The daemon serves one session
  only: its socket name carries `WAYLAND_DISPLAY`, it
  refuses a request whose `WAYLAND_DISPLAY` or `SWAYSOCK`
  differs from its own, it refuses other users
  (`SO_PEERCRED`), and it exits when its Wayland
  connection closes. It starts by Sway `exec`, or as a
  systemd user unit bound to `graphical-session.target`.
- FR-4: Config is reloaded on each trigger.
- FR-5: If no daemon serves the session (no socket, a
  refused connect, or a session mismatch), `trigger` runs
  the same run engine in-process, under the same run
  lock and the same safety rules. It logs `run_inprocess`
  with the reason. A daemon that accepts the connection
  but does not acknowledge inside 500 ms (v1 target)
  gives a named
  error and no in-process run.
- FR-6: `doctor` checks, without changing anything: daemon
  reachable for this session and its session values;
  `WAYLAND_DISPLAY` and `SWAYSOCK` present in the systemd
  user manager environment; `$XDG_RUNTIME_DIR` owner and
  mode; accessibility bus reachable; accessibility
  enabled status; required Wayland globals present,
  including the shortcuts inhibitor manager; hints from
  the main Sway config only (pointer-map rules, a
  disabled shortcuts inhibitor, an `--inhibited` escape
  binding); the suggested escape binding (FR-35).
  Per-app checks need a target selector: `--con-id`,
  `--app-id`, or `--delay N` (then read Sway focus).
  They report toolkit, per-app gate hints, XWayland, a
  Flatpak proxy peer, the window match, the frame size
  check, whether the frame offset table knows the
  toolkit and window state, and hit-test support.
  Without a selector, per-app
  checks are skipped with a reason. It prints fixes as
  text to the terminal only. It edits nothing.

### Element collection

- FR-7: The only v1 element source is AT-SPI over D-Bus.
- FR-8: Collection targets the focused window only. The
  Sway node must have `shell` = `xdg_shell`; any other
  shell (for example XWayland) fails cleanly. An
  accessible frame matches only when all hold: its app
  PID (from `GetConnectionUnixProcessID` on the
  accessibility bus) equals the Sway PID; its own
  `GetExtents(WINDOW)` size differs from the Sway content
  size plus the toolkit margin by at most 2 px on each
  axis (frame size check; margin table from spike data,
  ARCHITECTURE); its name equals the
  Sway `name` when it has one (compared in memory, never
  logged). More than one matching frame fails cleanly.
  The `window:activate` event cache only orders
  candidates; it never decides alone. The ACTIVE state
  is not used: the grab deactivates the target first
  (verified, repair review R-2). A
  Flatpak app (proxy peer) fails cleanly with a named
  class.
- FR-9: The query uses a parallel tree walk first (at
  most 16 calls in flight, 250 ms per call); it is the
  source of the element set. Collection is used where
  the toolkit has it. The Cache is only a speed-up after
  the tree is known, never the only source. All paths
  apply the same per-element rules, including the
  ancestor rule: an element with a non-SHOWING ancestor
  is dropped. GTK4 has no Collection. Spike B found the
  GTK3 Cache omits elements the walk finds (64 vs 86)
  and the GTK4 Cache lazy (2 items cold).
- FR-10: The default filter requires states SENSITIVE and
  SHOWING, and excludes container and static-text roles.
  VISIBLE is not required by default.
- FR-11: Hygiene after filtering: drop zero-area
  rectangles, clamp partly-outside rectangles to the
  window, drop a rectangle whose centre lies outside the
  window or on another output than the target output,
  remove exact duplicate rectangles, cap the label count
  (default 500), and break ties with a stable
  top-to-bottom, left-to-right sort.
- FR-12: v1 does not require the AT-SPI Action interface.
  Many clickable controls lack it and must still appear.
- FR-13: On an empty first pass for a Chromium-family
  toolkit, the collector performs one bounded wake-up
  attempt and retries once. This needs a live test before
  it is trusted; see the spike plan in
  [ARCHITECTURE.md](ARCHITECTURE.md).
- FR-14: Per-application rules, keyed by `app_id`, may
  override the default filter. Rule values are strings.
- FR-15: Every D-Bus call in collection has a timeout
  (250 ms, v1 target), and the whole snapshot has one
  deadline (1.5 s, v1 target). Spike B observed the
  timeout under a stopped app, and the 1.5 s target met
  on widget-factory; large trees untested. The recursive
  fallback on a large tree can take seconds; the deadline
  bounds it. A truncated snapshot is logged as truncated
  and never presented as complete. Defunct objects and
  mid-walk errors are tolerated element by element, never
  fatal to the whole snapshot unless the window is gone.
- FR-16: Coordinates come from window-relative extents
  only. Screen-coordinate extents are never used on
  Wayland; they silently assume the window sits at 0,0.
  Where the toolkit's WINDOW origin sits in the Sway
  content box comes only from a per-toolkit frame offset
  table in code, filled from spike E data and keyed by
  toolkit and window state (ARCHITECTURE "Coordinate
  transform"). An unknown toolkit or window state fails
  cleanly. The frame size check is a sanity check; it
  does not prove the origin. The Sway content box must
  be equal in the tree reads before and after the
  snapshot. Else the run cancels.

### Labels and overlay

- FR-17: Labels in one run all have equal length. Length
  is the smallest that gives every element a unique label
  from the configured alphabet.
- FR-18: The alphabet is configurable, letters only, no
  duplicates. Its order sets label priority. The default
  puts home-row keys first.
- FR-19: Labels are assigned in snapshot order, which is
  canonical first and tie-sorted second, so repeated runs
  on an unchanged window give the same labels. This is
  best effort, not a guarantee for live-changing trees.
- FR-20: The overlay is one native Wayland layer-shell
  surface in the overlay layer, on the target output
  (the output that holds the centre of the window
  content box), with exclusive keyboard interactivity
  and the stable namespace `hints-golang-wayland`. It
  anchors all four edges with exclusive zone -1. Its
  configured size must equal the output logical size.
  Else the run cancels. It is mapped before the
  snapshot, transparent until labels are drawn.
- FR-21: Each keystroke repaints only matching labels. A
  keystroke that matches nothing changes nothing.
- FR-22: Esc cancels. Backspace undoes one typed letter.
  Focus loss (`wl_keyboard.leave` from our surface)
  cancels. Esc and focus loss end with no click. Keyboard
  acquisition means `wl_keyboard.enter` on our surface
  inside 300 ms (v1 target, spike A); no enter cancels
  with a named error.
- FR-23: Overlapping labels should be split into layers
  with a cycle key that raises one layer at a time;
  dimmed labels stay typable. This is v1-should: include
  if schedule allows, else it is the named fast-follow.
  The cut must be explicit in the release notes, not
  silent.
- FR-24: The click runs only after the overlay surface
  is destroyed. The click must never land on the overlay.

### Keyboard

- FR-25: Keys are decoded from physical keycodes through
  the compositor-supplied xkb keymap. The active group
  (from `wl_keyboard.modifiers`) is used first. Other
  groups, in group order, are used only when the active
  group gives no Latin letter for that key. Matching only
  the active-layout character is forbidden: with a
  Cyrillic layout active, the physical F key must still
  type label letter `f`. With `us,fr` and French active,
  the key printed "A" types `a`.
- FR-26: Only label letters, Esc, Backspace, and the
  layer-cycle key act during hint mode. Everything else
  is ignored. Key events while Ctrl, Alt, or Super is
  held are ignored. Case has no special meaning in v1.

### Click

- FR-27: The click is one virtual-pointer sequence from
  an unbound pointer: absolute move to the element
  centre, `frame`; then left press, left release,
  `frame`. Spike C counts activations per toolkit; a
  one-frame form is allowed only if the two-frame form
  fails there. The absolute move uses the layout-box
  offset: `x = (gx - box.x) * 120`,
  `x_extent = box.width * 120` (same for y), with `box`
  read fresh from Sway outputs. The same move is sent
  first for the landing check (FR-34), with the overlay
  mapped, and again before the press. Timestamps are
  real and monotonic.
- FR-28: No uinput device is created in v1. No
  virtual-keyboard object is created in v1.
- FR-29: Before the click, after the overlay surface is
  destroyed, the run re-checks the target. All must
  hold: same Sway `con_id`; same content box, origin and
  size; `visible` true; same workspace, still visible on
  its output; same output set, positions, and scales;
  Sway focus on the target; the chosen element still
  SHOWING and SENSITIVE, with its rectangle unchanged
  within 1 logical pixel (v1 target, spike C); the AT-SPI
  hit test (`GetAccessibleAtPoint` at the click point)
  reaches the chosen element or a descendant; no
  cancelling Sway event during the run. Before the
  re-check, the run waits until the target frame is
  active again (deadline 300 ms, v1 target). Any
  failure, error, or timeout cancels with no click. Any
  doubt cancels. Hit-test support per toolkit is
  unverified (spike B); for a toolkit without it,
  in-window occlusion is a stated residual risk.

### Diagnostics

- FR-30: A verbose diagnostic mode, `doctor --elements`,
  lists element name, role, states, and toolkit for a
  selected target window (`--con-id`, `--app-id`, or
  `--delay N`), so users can write per-app rules. It runs
  in the CLI process and prints to the terminal only.
  It is never served over the daemon socket. It never
  dumps a full tree or element text content by default.
- FR-31: Logs are structured events with stable names.
  Element names and text never enter logs. `app_id`
  enters logs only with the opt-in config field
  `log_app_id`. Exit codes separate user cancel, system
  cancel, and internal error (ADR-0001).

### Run safety

- FR-32: For the whole run, the run watches Sway IPC
  `window`, `workspace`, and `output` events. Any
  `workspace` or `output` event cancels at once. Any
  `window` event cancels, except a `title` or `mark`
  change and a `focus` change onto the target itself.
- FR-33: The overlay surface requests the keyboard
  shortcuts inhibitor before its first commit. The grab
  signal is `wl_keyboard.enter` on the overlay (FR-22),
  with binding suppression. Sway sends the inhibitor
  `active` event on creation, before the surface
  commits, so its timing is not used (spike A). At
  `wl_keyboard.enter` the inhibitor must have sent
  `active` and no later `inactive`; else the run cancels
  with a named error. An `inactive` event after enter
  cancels at once. Sway key bindings then cannot act
  under the overlay (spike A proved suppression
  headless); bindings marked `--inhibited` are covered
  by FR-32 and FR-29.
- FR-34: Landing check, on every run. With the overlay
  still mapped, the run sends the click's
  `motion_absolute` and `frame`. The overlay must get a
  `wl_pointer` event at the expected output-local point,
  within 1 logical pixel, inside 100 ms (v1 target,
  spike C). Else the run cancels with no click. This
  guards against Sway pointer-map rules from any source.
  `get_config` is only a `doctor` hint: it cannot see
  included files or runtime commands (verified, repair
  review R-1).
- FR-35: Exits from hint mode. A run that is still open
  30 s after the grab cancels (v1 target). A pointer
  button on the overlay cancels and is never forwarded.
  README setup and `doctor` name the escape binding
  `bindsym --inhibited $mod+Escape seat - shortcuts_inhibitor deactivate`;
  it makes the inhibitor `inactive`, so the run cancels.

## Failure cases

| Case | Required behavior |
|---|---|
| No accessibility bus | Fail cleanly; `doctor` names the missing bus and the fix |
| Accessibility off at app start | Fail cleanly; message says the app must restart after enablement |
| App exposes no tree (canvas, game) | Fail cleanly; dead zone by design, say so |
| Empty filter result | Fail cleanly; no fallback source runs |
| Focused window unknown, or more than one frame matches | Fail cleanly; never guess a window |
| XWayland window (`shell` not `xdg_shell`) | Fail cleanly; unsupported error |
| Flatpak app (accessibility peer is a proxy) | Fail cleanly; named class; `doctor` says so |
| Toolkit or window state not in the frame offset table | Fail cleanly; never guess an offset |
| Window closes, moves, resizes, or is hidden mid-run | Cancel; no click |
| Workspace switch or output change under the overlay | Cancel; no click |
| Element gone or changed at click time | Re-check cancels; no click |
| In-window modal, banner, or toast over the target | Hit test cancels; no click (residual risk for toolkits without a hit test) |
| Target not active again after release | Cancel; no click |
| Pointer does not land at the expected point (map rule) | Landing check cancels; no click |
| Inhibitor `inactive` mid-run, pointer button on overlay, run deadline | Cancel; no click |
| No Cache, no Collection, huge tree | Deadline bounds the walk; truncated result is logged as truncated |
| Overlay cannot get keyboard, or inhibitor inactive | Cancel; no click; named error |
| Daemon down or of another session | Trigger runs in-process under the run lock; logged |
| Daemon accepts but does not acknowledge | Named error; no in-process run |
| Second trigger while active | Refused; active run unaffected |
| Labwc, or any compositor without Sway IPC | Explicit unsupported error; never a guessed origin |
| Config invalid | Refuse to start the run; field-path error; no last-good fallback |

## Safety rules

- S-1: One completed label choice produces at most one
  click. There is no path that clicks twice.
- S-2: Cancel produces no click, in every cancel path.
- S-3: A retry of any internal step happens before the
  click or not at all. Nothing retries after a press.
- S-4: The press and release are one framed group. A
  partial sequence must not be repeated. After a press,
  only the matching release may follow.
- S-5: One run at a time per Wayland display. A run lock
  in `$XDG_RUNTIME_DIR` serializes daemon runs and
  in-process runs, so two triggers can never race into
  two clicks.
- S-6: The click point is always the centre of a rectangle
  that passed hygiene. No unvalidated coordinate is used.
- S-7: Any doubt cancels. The click runs only after the
  landing check (FR-34) and the full pre-click re-check
  (FR-29) pass. A failed, slow, or ambiguous check
  cancels with no click.
- S-8: Sway key bindings cannot change the target
  unnoticed under the overlay: the shortcuts inhibitor
  must be active (FR-33), and the event watch cancels on
  any relevant change (FR-32).
- S-9: The user can always leave hint mode: Esc, a
  pointer button on the overlay, the 30 s run deadline,
  and the escape binding (FR-35).

Residual risks, accepted and stated:

- A surface that maps over the target between the last
  check and the click is not detectable. A notification
  layer surface is one example; it sends no Sway window
  event. The time between the re-check and the click is
  kept minimal: no sleep and no extra D-Bus call between
  them.
- Pointer constraints: if the target holds a pointer
  lock or confine constraint, Sway applies it again when
  the target gets focus at release (verified, repair
  review R-5, Sway `cursor.c` and `seat.c`). The press
  can then land at the constrained cursor position. The
  landing check runs before release and does not see
  it. No public source tells a client that another
  client holds a constraint (likely), so v1 cannot
  refuse the run. Spike C measures it.
- In-window occlusion (a modal, banner, or toast inside
  the target window) for toolkits where the AT-SPI hit
  test does not work. Spike B lists those toolkits.

## Privacy rules

- P-1: AT-SPI data lives in memory for one snapshot only
  and is discarded when the run ends, on success and on
  failure alike.
- P-2: Element names, descriptions, and text are never
  logged, persisted, or sent anywhere by default.
- P-3: The diagnostic listing (FR-30) is explicit user
  opt-in, goes to the user's terminal only, and excludes
  text content.
- P-4: No screenshot exists at any point. There is no
  image artifact to leak.
- P-5: Tests and documentation examples use synthetic data
  only. No real desktop content in fixtures, ever.
- P-6: Documentation must state the AT-SPI exposure plainly:
  the bus is unauthenticated and any local process can read
  application trees. Enabling it is the user's decision.
- P-7: `app_id` enters logs only when the user sets
  `log_app_id`. With it on, the journal keeps a timed
  history of the apps where hints ran. The daemon socket
  never carries element names or text.

## Config and UX surface

- One JSON file: `$XDG_CONFIG_HOME/hints-golang-wayland/`
  `config.json`, deep-merged over built-in defaults.
- String enums only for roles, states, keys, and match
  modes. Numeric toolkit constants in user config are a
  defect and are forbidden.
- Invalid config fails with a field-path error before any
  overlay opens. Defaults are never mutated by a merge.
- Style surface: font size, label box size,
  colors for text, pressed prefix, and background,
  dimmed-layer opacity.
- Input surface: alphabet, exit key, layer-cycle key.
- Rule surface: per-`app_id` filter overrides.
- Log surface: `log_app_id` (default `false`).
- CLI surface: `trigger`, `daemon`, `doctor` (with
  `--con-id`, `--app-id`, `--delay`, `--elements`), plus
  generated `completion` and `help`. Help goes to stdout
  with exit 0. Usage errors go to stderr, non-zero. Exit
  codes are in ADR-0001.
- Keybindings are user-owned compositor config. The tool
  ships examples as documentation, never as edits.

## Acceptance criteria

All criteria are `proposed` until code exists and passes.

Base case, blocking: a synthetic accessible test
application with known buttons, on Sway, one output, scale
1. Trigger, type a label, observe exactly one activation
of the intended button. Esc produces zero activations.

Sway matrix, blocking:

- The coordinate test matrix in
  [ARCHITECTURE.md](ARCHITECTURE.md) "Coordinate
  transform", in full. That list is the one authority.
- Non-Latin active keyboard layout; `us,fr` and `us,de`
  with the second group active.
- Target window closed between snapshot and completion.
- Workspace switch (`$mod+2` style binding), tiled
  sibling closed, and output change under the overlay:
  zero activations each.
- Two windows of one app: the run picks the focused one
  or refuses; never the other one.
- Latency: trigger to labels p95 under 150 ms over 100
  runs on the daemon path (G-2).

Headless safety gate, blocking, every change: one
activation per completed label, zero per cancel, zero
per system cancel, zero with a runtime `map_to_output`
rule, zero with a modal over the target, on Sway with
the headless backend (ARCHITECTURE "Test strategy and
gates").

App classes, reported individually, synthetic base first:

- GTK4, GTK3, Qt: expected to work when their gates are on.
- Chromium and Electron: expected to work with the launch
  flag; the wake-up path is reported separately until the
  spike proves it.
- Firefox: expected to work when the enabled status is on.
- Canvas, OpenGL, and terminal-content targets: expected
  clean failure. A label flood is a defect.

Labwc acceptance criteria: TBD — owned by another
project. This project has no Labwc gate and no Labwc
pass or fail report. Its only Labwc check, blocking: a
compositor without Sway IPC gives the explicit
unsupported error, no overlay, and no click.

## Open decisions

These must close before or during the matching spike.
Owner and exit criteria live in
[ARCHITECTURE.md](ARCHITECTURE.md) and
[ADR-0005](adr/0005-go-wayland-stack-spikes.md).

1. Go Wayland binding choice: closed by spike A
   (`vcaesar/go-wayland` v0.50.0, works with limits;
   ADR-0005). Click reception stays open for spike C.
2. AT-SPI extents units and frame origin offsets per
   toolkit under fractional scale, CSD, and floating
   (must be measured, not assumed; spike E).
3. Chromium wake-up reliability across versions.
4. Labwc restricted mode: TBD — owned by another
   project. Not open in this project; v1 stays
   unsupported on Labwc.
5. Overlap layers in v1 or fast-follow (FR-23).
6. Popup and menu surfaces: extents reference frame.
7. Click frame form: two frames by default; spike C
   confirms per toolkit (FR-27).

v1 targets, accepted by the operator on 2026-12-08.
Each is a target to be measured, not a fact:

| Target | Value | Measured by | Measured (2026-12-08, headless Sway) |
|---|---|---|---|
| Trigger to labels, p95 | 150 ms | Integration gate | Not measured |
| Snapshot deadline | 1.5 s | Spike B | Met on widget-factory; large trees untested. Cold walk 49 ms GTK3, 86.7 ms GTK4 (single samples); warm Cache p95 49.2 / 33.2 ms; warm walk p95 66.3 / 93.7 ms |
| Per-call D-Bus timeout | 250 ms | Spike B | Observed under a stopped app: GTK3 86 timeouts in 1504 ms, GTK4 126 in 2004 ms |
| Calls in flight | 16 | Spike B | Observed: peak 16 on every path, also under a stopped app |
| Default label cap (first `cap` kept) | 500 | Spike B timing | Not measured (largest filtered set in spike B: 126 elements) |
| Keyboard deadline (map to `wl_keyboard.enter`) | 300 ms | Spike A | Map to enter 156 / 100 / 149 µs; first commit to enter 6401 / 4118 / 6586 µs (scale 1.0, 1.5, dual) |
| Frame size tolerance | 2 px | Spike B | Zero residual on 4 live runs (GTK3, GTK4; tiled, floating) |
| Reactivation deadline after release | 300 ms | Spike B | Not done in spike B; open |
| Landing check accuracy | 1 px | Spike A | 9 of 9 points, including a second output at (1920,0) |
| Landing check deadline | 100 ms | Spike C | Not measured |
| Run deadline | 30 s | Integration gate | Not measured |
| Daemon acknowledgement | 500 ms | Lifecycle gate | Not measured |
| Spike time boxes A, B, C, E | 5, 5, 3, 3 days | Each spike | Not recorded in the spike results |

The inhibitor `active` event is not in this table. Sway
sends it on creation, so it is not a grab measure
(spike A).

Locked decisions are not open: Go, Sway mandatory, AT-SPI
only, left-click only, no vision, MIT, public repository,
documentation before code. See the ADR index in
[ARCHITECTURE.md](ARCHITECTURE.md).
