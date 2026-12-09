# Architecture — hints-golang-wayland

Status of every behavior below: `proposed`. No code exists yet.
Requirements are in [PRD.md](PRD.md). Evidence is in
[RESEARCH.md](RESEARCH.md). Entrypoint: [../README.md](../README.md).

## Overview

One Go binary, `hints-golang-wayland`, module
`github.com/bogorad/hints-golang-wayland`. A warm daemon in
the user session does the work. A thin trigger asks it to
run once. When no daemon serves the session, the trigger
runs the same run engine in-process, under the same run
lock. The run collects element rectangles from AT-SPI,
shows labels on a Wayland layer-shell overlay, re-checks
the target, and sends one left-click through the wlroots
virtual-pointer protocol. Sway supplies window geometry
and change events over its IPC socket. Everything else is
behind interfaces so later work (a JEV element source)
does not rewrite
the core.

The first rule: never click a wrong place. Any doubt
cancels the run with no click.

## Components and boundaries

| Component | Job | Must not do |
|---|---|---|
| CLI (Cobra + Carapace) | Parse subcommands, help, completion, exit codes | Talk to Wayland or AT-SPI directly |
| Trigger client | Send one IPC request, report outcome; run the engine in-process when no daemon serves the session | Keep state across runs; skip the run lock; run a different engine |
| Daemon | Own connections, take the run lock, reload config per trigger | Serve two overlays at once; serve another session |
| Run engine | One hint run, shared by daemon and in-process trigger | Click without the pre-click re-check |
| Compositor adapter | Focused window identity, content box, visibility, outputs, scale, change events | Know AT-SPI; run subprocesses |
| Element source | Return rectangles for one window; re-check one chosen element | Return live accessible objects |
| AT-SPI client | D-Bus to the accessibility bus | Use cgo libatspi |
| Hint engine | Filter, hygiene, label assignment | Know compositor or protocol details |
| Overlay | One layer-shell surface, keyboard grab, shortcuts inhibitor, paint labels, read keys | Decide clicks; hold element text |
| Click executor | One virtual-pointer click sequence | Retry after press |
| Config loader | Strict JSON, deep merge, validation | Mutate defaults |
| Log emitter | Structured events, redaction | Log names or text by default |
| Doctor | Read-only diagnosis with printed fixes | Edit any file or setting |

Boundaries that matter most:

- The element source returns rectangles only. No component
  downstream ever sees an accessible object reference.
  JEV later implements the same interface and nothing else
  changes. The re-check call takes an element index. The
  source keeps its accessible references inside itself
  for one run and drops them at run end.
- The compositor adapter is the only Sway-aware part. Its
  interface asks for: focused window identity (`con_id`),
  content box, `visible`, workspace and its visibility,
  shell type, app ID, process ID, window name, output
  list with logical geometry and scale, and a change
  event stream for one run. Labwc mode (restricted, see
  "Labwc position") does not use this interface.
- The overlay never decides a click. It returns a chosen
  element index or a cancel. The run engine destroys the
  surface first, re-checks the target, then calls the
  click executor.

## Runtime sequence

1. Daemon start. The Sway config starts it with `exec`,
   or a systemd user unit starts it (see "Build and
   packaging"). It refuses to start when
   `$XDG_RUNTIME_DIR` is unset, not owned by the user, or
   not mode 0700, or when `WAYLAND_DISPLAY` or `SWAYSOCK`
   is unset. It connects to the accessibility bus,
   registers for `window:activate` events, connects to
   Wayland, reads the global registry, and warms its
   label font. It listens on
   `$XDG_RUNTIME_DIR/hints-golang-wayland-<WAYLAND_DISPLAY>.sock`.
   It exits with status 0 when the Wayland connection or
   the Sway IPC socket closes.
2. User keybinding runs the trigger. The trigger connects
   to the socket for its own `WAYLAND_DISPLAY` and sends
   one `trigger` request with its `WAYLAND_DISPLAY` and
   `SWAYSOCK`. The daemon checks the peer uid
   (`SO_PEERCRED`) and both values. It replies `accepted`
   at once, or `busy`, or `session_mismatch`.
   - No socket, a refused connect, or `session_mismatch`:
     the trigger runs steps 3 to 17 in-process and logs
     `run_inprocess` with the reason.
   - Connected, but no `accepted` line inside 500 ms
     (v1 target):
     the trigger exits 4 (`daemon_unresponsive`). It does
     not run in-process.
   - Else the trigger waits for the one result line and
     exits with the matching code (ADR-0001).
3. Take the run lock: non-blocking `flock` on
   `$XDG_RUNTIME_DIR/hints-golang-wayland-<WAYLAND_DISPLAY>.lock`.
   A held lock gives `busy`. Reload config and validate
   it. Invalid config ends the run before any overlay
   exists.
4. Sway event watch: open a second Sway IPC connection
   and subscribe to `window`, `workspace`, and `output`
   events. Subscribe before the first tree read, so no
   change falls between them. From now until the click,
   a cancelling event ends the run (rule in "Pre-click
   re-check").
5. Tree read 1. The compositor adapter reports the
   focused node: `con_id`, content box, `visible`,
   workspace, output, output set and scales, `shell`,
   process ID, `app_id`, name. Clean failure when the
   workspace is empty, the node has no process ID, or
   `shell` is not `xdg_shell`. Pointer-map rules are not
   read here: `get_config` is blind to included files and
   runtime commands (verified, repair review R-1). The
   landing check at step 12 is the guard.
6. Grab. Create the shortcuts inhibitor for one
   transparent overlay surface on the target output (the
   output that holds the centre of the content box), then
   map it. Check the `configure` size. Wait for
   `wl_keyboard.enter` on the overlay, deadline 300 ms
   (v1 target; spike A measured 100-156 µs after map).
   That enter is the grab signal. At enter, check the
   inhibitor state rule: it has sent `active` and no
   later `inactive`. Sway sends `active` on creation,
   before the surface commits, so its timing proves
   nothing (spike A). Else cancel with a named error. Sway
   deactivates the target and closes its popups here
   (verified, repair review R-2, Sway `seat.c`; spike A
   did not test it), so menus and popovers are gone
   before the snapshot. The run
   deadline starts: 30 s (v1 target). From now on, an
   inhibitor `inactive` event, a pointer button on the
   overlay, or the run deadline cancels.
7. Element source finds the matching accessible window.
   Candidates are frames whose app PID equals the Sway
   PID. A candidate passes only when its frame size
   matches the content size (frame size check in
   "Coordinate transform") and, when the frame has a
   name, the name equals the Sway `name` (in memory, no
   log). The `window:activate` cache only orders the
   candidates. The ACTIVE state is not used: the grab has
   just deactivated the target. Spike B: every live run
   on GTK3 and GTK4 matched exactly one frame by PID,
   name, and size. Zero passing frames: a
   bounded retry (3 tries, 50 ms gaps, as upstream), then
   clean failure. More than one: clean failure, never a
   guess. Tray-hidden windows (upstream reports Discord
   as an example; unverified here) fail the PID test or
   the size test.
8. Collector queries elements (next section), applies the
   filter and hygiene, and returns window-relative
   rectangles. Elements whose global centre lies on
   another output are dropped and counted. Empty result
   ends the run cleanly: the transparent surface is
   destroyed, no label shows.
9. Tree read 2. The content box must equal read 1. Else
   cancel: a layout change was pending.
10. Hint engine assigns equal-length labels. The overlay
    draws them.
11. Key loop: decode physical keycode to a Latin letter,
    narrow candidates, repaint. Esc, Backspace, focus
    loss (`wl_keyboard.leave`), inhibitor `inactive`, a
    pointer button on the overlay, the run deadline, and
    cancelling Sway events are handled here.
12. Landing check, on a single remaining candidate, with
    the overlay still mapped. Read the layout box fresh.
    Send `motion_absolute` and `frame` for the click
    point ("Coordinate transform" step 6). Our surface
    must get `wl_pointer.enter` or `wl_pointer.motion` at
    the expected output-local point, within 1 logical
    pixel, inside 100 ms (v1 target; spike C measures
    the latency). Spike A: 9 of 9 points within 1 pixel,
    including a second output at (1920,0). Else cancel
    with `landing_mismatch`, no click.
    This catches any pointer-map rule (`map_to_output`,
    `map_to_region`), from any source, which would
    re-base the pointer onto one output (verified, repair
    review R-1, Sway `seat.c`).
13. Destroy the overlay surface. Wait for one
    `wl_display.sync` round trip.
14. Wait until the target frame is active again: its
    AT-SPI `window:activate` event or its ACTIVE state,
    deadline 300 ms (v1 target). Else cancel. This keeps
    the re-check from reading pre-reactivation geometry
    (unverified risk; spike E measures backdrop vs
    active). Toolkit support for the event is unverified;
    spike B did not do this check. It stays open.
15. Pre-click re-check (rule below). Any failure, error,
    or timeout cancels with no click.
16. Click: send the same `motion_absolute` and `frame`
    again, then `BTN_LEFT` press, release, `frame`.
17. Discard the snapshot and the accessible references.
    Release the run lock. Log the outcome event. Reply to
    the trigger. The daemon returns to idle.

## Pre-click re-check

This is the click guard. All must hold, else the run
cancels with no click:

- Sway, from a fresh tree and output read: same
  `con_id`; same content box, origin and size; `visible`
  true; same workspace, and that workspace is visible on
  its output; same output set, positions, and scales;
  Sway focus on the target node.
- AT-SPI, through the element source re-check call: the
  chosen element is still SHOWING and SENSITIVE, and its
  fresh window-relative rectangle equals the snapshot
  rectangle within 1 logical pixel (v1 target; spike C
  confirms it).
- AT-SPI hit test: `Component.GetAccessibleAtPoint` at
  the click point in WINDOW coordinates, from the frame
  down, must reach the chosen element or one of its
  descendants. This catches an in-window modal, banner,
  or toast over the target: the element then stays
  SHOWING and SENSITIVE with the same rectangle, and
  Sway sends no event. Spike B: the hit test works on
  GTK3 and GTK4 widget-factory (GTK3 3 of 3 points return
  the element; GTK4 2 return a descendant, 1 the
  element). Qt, Chromium, and Firefox: not measured. A
  modal or banner over the target: not tested in spike B,
  so the occlusion case stays unproven. For a toolkit
  without a working hit test, in-window occlusion is a
  stated residual risk for that toolkit.
- Event watch: no cancelling Sway event since step 4.
  Any `workspace` or `output` event cancels. Any
  `window` event cancels, except a `title` or `mark`
  change, and a `focus` change onto the target node
  itself. The overlay release causes that focus event
  (verified, repair review R-7, Sway `seat.c`).
- Landing check at step 12 passed, and the target frame
  was active again at step 14.

The shortcuts inhibitor keeps Sway key bindings from
acting under the overlay (verified, repair review R-6,
Sway `keyboard.c`; proven headless by spike A: a bound
F9 fired before the grab, F10 did not fire during it,
F11 fired after release, in all three setups).
Bindings marked `--inhibited` still run; the event
watch and the re-check cover their
effects. The inhibitor also stops every other Sway
binding, so three exits exist: Esc, the 30 s run
deadline, and the user's escape binding
`bindsym --inhibited $mod+Escape seat - shortcuts_inhibitor deactivate`,
which makes the inhibitor `inactive` (likely; not
tested) and cancels the run. Cancel on `inactive` after
`wl_keyboard.enter` stays sound: it means Sway no longer
suppresses bindings. README setup and `doctor` name
that binding. There
is no sleep and no extra D-Bus call between the end of
the re-check and the click.

Why the origin alone is not enough (verified, review
F-01): a hidden window keeps its `rect`; Sway runs key
bindings under a layer surface unless an inhibitor is
active; and a tiled sibling that closes can grow the
target while its origin stays.

Residual risks, stated in [PRD.md](PRD.md):

- A surface that maps over the target between the last
  check and the click is not detectable. A notification
  layer surface is one example; it sends no Sway window
  event.
- Pointer constraints: Sway applies lock and confine
  constraints to virtual-pointer motion too (verified,
  repair review R-5, Sway `cursor.c`). A constraint is
  cleared while the overlay has focus and applies again
  when the target gets focus at release (verified, Sway
  `seat.c`). The landing check runs before release, so
  it does not see this. The press can then land at the
  constrained cursor position. No public source tells a
  client that another client holds a constraint
  (likely), so v1 cannot refuse the run. Spike C
  measures a page with pointer lock active.
- In-window occlusion for toolkits without a working
  hit test.

## AT-SPI access

Hand-rolled client over `godbus/dbus/v5`. No cgo libatspi:
the C library aborts the whole process when the bus is
unreachable, and a daemon must instead log and no-op.

Discovery: call `org.a11y.Bus.GetAddress` on the session
bus (object `/org/a11y/bus`) to get the accessibility bus
address; `AT_SPI_BUS_ADDRESS` overrides. Read
`org.a11y.Status` (`IsEnabled`, `ScreenReaderEnabled`) for
doctor output. The registry `org.a11y.atspi.Registry` and
the desktop root `/org/a11y/atspi/accessible/root` live on
the accessibility bus.

PID source: each application has a unique bus name on
the accessibility bus. The client calls the standard bus
method `org.freedesktop.DBus.GetConnectionUnixProcessID`
for that name (a D-Bus specification method; spike B
used it on the accessibility bus for GTK3 and GTK4).
Flatpak apps reach the bus through an `xdg-dbus-proxy`
process (verified, review F-02), so the PID is then the
proxy PID (likely). The run and `doctor` detect that
case: the peer process is `xdg-dbus-proxy`, or the Sway
PID has a `/.flatpak-info` file in its root (likely;
not tested: spike B had no Flatpak). The run then
fails cleanly with the class `flatpak_proxy`. No
Flatpak promise in v1.

| Interface | Used for |
|---|---|
| `org.a11y.atspi.Accessible` | Role, states, name, children, interfaces |
| `org.a11y.atspi.Cache` | Speed-up only: role and states of objects the walk found. Never the only source |
| `org.a11y.atspi.Collection` | Match-rule query, where the toolkit has it and spike data shows it equals the walk |
| `org.a11y.atspi.Component` | `GetExtents` with window coordinate type |
| `org.a11y.atspi.Application` | Toolkit name and version |
| `org.a11y.atspi.Registry` | Desktop root; `window:activate` events |
| `org.a11y.atspi.Action` | Not required in v1; read only for diagnostics |

Query plan per trigger:

1. Snapshot once. Never walk per keystroke.
2. Walk path, first: a parallel depth-first walk from
   the matched frame. It is the source of the element
   set. All walk calls go through one limiter: at most
   16 in flight, 250 ms timeout per call. A parent that
   is not SHOWING prunes its subtree (the ancestor rule).
3. Collection path, where the toolkit has it: one match
   rule built from states, excluded roles, and match
   modes, in canonical order, no count limit, then the
   ancestor rule on each survivor through its parent
   chain. It may stand in for the walk only for a
   toolkit where spike data shows its set equals the
   walk set. Spike B: GTK3 Collection = walk (86 = 86,
   spike data, one app). GTK4 has no Collection
   (verified, review F-08 and spike B).
4. Cache, only as a speed-up after the tree is known:
   for example, role and states of objects the walk
   found, read in one `GetItems`. Never the only source.
   An object the walk finds and the Cache omits stays in
   the set. Spike B: GTK3 `Cache.GetItems` omits objects
   the walk finds (64 / 86 / 86 Cache / Collection / walk
   at 2560x1600, a gap of 22); the GTK4 Cache is lazy
   (2 items cold, 277 only after a walk). Whether the
   GTK4 AccessKit backend offers the Cache is unverified.
5. All paths apply identical per-element rules: the same
   filter, the same ancestor rule, and a per-element skip
   on a negative origin (never a subtree prune for that
   cause).
6. Then call `GetExtents` only for survivors. Extents are
   not cached by AT-SPI. The calls run in parallel
   through the same limiter. godbus supports concurrent
   calls on one connection.
7. Every call has a timeout of 250 ms (v1 target). Spike
   B observed the 250 ms timeout and the limit of 16 held
   under a stopped app (GTK3: 86 timeouts in 1504 ms;
   GTK4: 126 in 2004 ms; peak 16), and a partial result
   with no hang when the app was killed mid-walk.
   Defunct-object errors skip that element.
   A hard snapshot deadline of 1.5 s (v1 target, PRD
   FR-15; met on widget-factory, large trees untested)
   ends
   collection with what it has, or a clean failure if it
   has nothing. A truncated snapshot is logged as its own
   event and never presented as complete. The walk can
   take seconds on large trees (the upstream author
   reports up to about 10 seconds), so the deadline is a
   user-facing bound, not an internal detail.
   Per-element detail logging stays out of the hot path:
   each detail line costs extra D-Bus calls and changes
   collection timing.
8. Accept both Cache `GetItems` signatures; Qt is a known
   deviation. Spike B: GTK3 and GTK4 used the current
   signature; the legacy one is covered by a synthetic
   unit test only. Live Qt handling stays open.
9. Chromium wake-up: on an empty first pass for a
   Chromium-family toolkit, call the attributes getter on
   the frame and poll briefly (bounded, about 1 s), then
   retry once. Flagged needs-live-test. The wake-up
   counts against the snapshot deadline.

Filter defaults: states must include SENSITIVE and SHOWING
(match all). Roles use match-none against an exclusion list
of container and static roles: panel, section, HTML
container, frame, menu bar, tool bar, list, page tab list,
description list, scroll pane, table, grouping, static,
heading, paragraph, description value, landmark, filler,
description term. Hygiene then drops zero-area
rectangles, clamps partly-outside rectangles to the
window bounds, drops a rectangle when its centre lies
outside the window (scrolled-out and hidden-menu
elements fail here, corner elements off by a pixel
survive), removes exact duplicates, caps the count, and
tie-sorts top-to-bottom, left-to-right. Clamp math is
64-bit: GTK3 reports a minimum integer for off-screen
widgets (verified, review). Hidden container children
must not leak through state checks alone; the ancestor
rule removes them in every path.

Element re-check call: for the chosen element index,
read SHOWING, SENSITIVE, and a fresh `GetExtents(WINDOW)`
with the per-call timeout. Then run the hit test:
`Component.GetAccessibleAtPoint` at the click point
(WINDOW coordinates) on the frame, then on each result,
until it returns the chosen element, a descendant of it,
or another object with no deeper hit. Only the first two
pass. Objects compare by bus name and path. The result
feeds the pre-click re-check. The call also reports
whether the frame is active again after release
(`window:activate` event or ACTIVE state).

Frame offset table: the element source holds, in code,
one table of frame offsets keyed by toolkit name and
window state (tiled or floating; CSD or SSD; active or
backdrop). Only spike E data fills it. A missing key
returns "unknown", and the run fails cleanly.

Frame margin table: a second table in code holds the
frame size margin (frame size minus Sway content size)
per toolkit major version and Sway border mode. The
window match rejects a frame whose size differs from the
content size plus this margin by more than 2 px on
either axis. Spike B values (spike data, one app,
widget-factory):

| Toolkit | Border `normal` | Border `csd` |
|---|---|---|
| GTK3 | 40 x 40 | 52 x 52 |
| GTK4 | 0 x 0 | 0 x 0 |

All four spike B live runs (tiled and floating) had
zero residual. A toolkit or border mode not in the table
fails cleanly. The margin is not the origin offset; that
stays with the frame offset table and spike E.

Coordinate types: 0 screen, 1 toplevel window, 2 parent.
v1 uses type 1 only. Type 0 is forbidden on Wayland.

## Wayland protocols: Sway vs Labwc

Both targets are wlroots-based. Protocol facts and sources
are in [RESEARCH.md](RESEARCH.md).

| Need | Sway | Labwc |
|---|---|---|
| Layer-shell overlay | Yes | Yes |
| Exclusive keyboard via layer-shell | Yes | Yes |
| Keyboard shortcuts inhibitor | Yes, for any focused surface (verified, review) | Unverified |
| Virtual pointer | Yes | Yes |
| Fractional scale + viewporter | Yes | Yes |
| xdg-output logical layout | Yes | Yes |
| Foreign-toplevel (title, app ID, state) | Yes | Yes |
| Window origin and process ID source | Yes: Sway IPC | No public source |
| Window, workspace, output change events | Yes: Sway IPC subscribe | Foreign-toplevel state only |
| Portal input injection | No usable path | No usable path |
| Virtual keyboard | Exists; forbidden in v1 | Exists; forbidden in v1 |

Consequences:

- Overlay: `zwlr_layer_shell_v1`, overlay layer, exclusive
  keyboard interactivity, namespace `hints-golang-wayland`.
  Exactly one surface per run, on the target output. It
  anchors all four edges and sets exclusive zone -1, so
  bars cannot move it. Zone 0 would place it inside the
  usable area and shift every label by the bar height
  (verified, review F-04). On each `configure`, the size
  must equal the output logical size; else cancel. Only
  one surface, because several exclusive surfaces race
  for the keyboard: Sway gives it to the topmost
  exclusive surface of the last arranged output
  (verified, review F-04). Overlay layer, not top: Labwc
  can starve a later exclusive surface otherwise, and one
  rule for both compositors is simpler. Destroying the
  surface releases focus. Sway then focuses and
  activates the target view again (verified, repair
  review R-7, Sway `seat.c`). The re-check confirms Sway
  focus.
- The grab deactivates the target and closes its popups
  (verified, repair review R-2, Sway `seat.c`:
  `seat_send_unfocus` calls `view_close_popups` and
  `view_set_activated(false)`). The snapshot is of a
  deactivated window. Menu and popover hinting is a
  known v1 limit.
- Keyboard: acquisition means `wl_keyboard.enter` on our
  surface inside 300 ms (v1 target; spike A measured
  100-156 µs after map, 4.1-6.6 ms after the first
  commit). This enter, with binding suppression, is the
  grab signal. Focus loss means `wl_keyboard.leave` from
  it. Both are named in the run log.
- Shortcuts inhibitor:
  `zwp_keyboard_shortcuts_inhibit_manager_v1` on the
  overlay surface, created before the first commit. Sway
  sends `active` on creation, before the surface commits
  (spike A: about 6 ms before the first map), so
  `active` is not a grab signal and its timing is not
  used. State rule at `wl_keyboard.enter`: `active` was
  sent and no later `inactive`; else cancel. An
  `inactive` event after enter cancels at once. A seat
  config of `shortcuts_inhibitor disable` likely makes
  every run cancel (unverified); `doctor` names it (from
  `get_config`, hint only).
- Pointer: the overlay takes pointer input on its output
  through `wl_pointer`. A button on the overlay cancels
  the run and is never forwarded. Pointer `enter` and
  `motion` events serve the landing check.
- Click: `zwlr_virtual_pointer_manager_v1`, one unbound
  pointer per seat (no output argument). Sequence, two
  frames: `motion_absolute`, `frame` (sent first for the
  landing check, then again after the re-check); then
  `button` press with `BTN_LEFT`, `button` release,
  `frame`. The values use the layout-box offset
  ("Coordinate transform" step 6). An output-bound
  pointer is not used: Sway maps it to that output
  (verified, review F-03).
- Foreign-toplevel gives title, app ID, state (including
  activated), and output, but no geometry and no process
  ID. On Sway it is redundant with IPC. On Labwc it
  identifies the window and watches it; the geometry
  comes from the output box (see "Labwc position").
- Portals give no element tree and no window geometry on
  wlroots, and input portals are not implemented there.
  Portals are not part of this design.
- Virtual keyboard is excluded: v1 needs no synthetic
  keystrokes, and the protocol carries a proven class of
  keymap-corruption bugs across compositors when a
  virtual keyboard is destroyed.

## Coordinate transform

One chain. Scale is applied in exactly one place. Every
step is in logical pixels unless stated.

1. `rect`: AT-SPI `GetExtents(window)`, relative to the
   toolkit's WINDOW origin.
2. `origin`: Sway IPC content origin = node `rect` origin
   plus the `window_rect` offset within the node. `rect`
   excludes decorations but includes borders; the
   difference between the two fields carries border and
   title-bar offsets. Mixing them shifts every hint.
3. `frame offset`: where the toolkit's WINDOW origin sits
   relative to the Sway content box. It comes only from
   the element source's frame offset table ("AT-SPI
   access"), filled from spike E data, keyed by toolkit
   and window state (tiled or floating, CSD or SSD,
   active or backdrop; the snapshot is backdrop). A key
   not in the table fails the run cleanly. Never guess.
   Frame size check, every run: the match rejects a
   frame whose own `GetExtents(WINDOW)` size differs from
   the Sway content size plus the toolkit margin (frame
   margin table, "AT-SPI access") by more than 2 px on
   either axis. This check is for identity and sanity
   only. It cannot prove the origin: in GTK3 the frame's
   WINDOW origin is its own origin, so it reads `(0, 0)`
   by construction (verified, repair review R-3, GTK3
   `gtkwindowaccessible.c`). Known facts: GTK3 element
   extents are relative to the toplevel GdkWindow
   (verified, review F-05); that a CSD GdkWindow includes
   the shadow, and that the shadow can be asymmetric, is
   likely. Sway centres a floating or fullscreen client
   that is smaller than its box, and IPC does not report
   the centred position (verified, review F-05); a frame
   smaller than the box fails in v1. GTK4, Chromium, and
   Electron under CSD are unverified; spike E measures
   them. CSD vs SSD comes from the Sway node `border`
   value (`normal` or `csd`). Spike B keyed its margin
   table this way, and all four live runs matched
   (spike data, one app); spike E confirms it for the
   origin offset.
4. `global = origin + rect - frame offset`. The centre of
   `global` is the click point, in global logical layout
   space.
5. Overlay drawing: subtract the target output's logical
   position (from Sway IPC / xdg-output) to get
   output-local logical points. Draw labels there. The
   surface buffer is rendered at logical size times the
   surface fractional scale (`preferred_scale / 120`),
   with the viewport destination set to the logical size.
6. Click: read the layout box fresh from Sway outputs
   just before the landing check. `box` is the bounding
   box of all active outputs, in logical pixels. wlroots maps
   the normalized value onto that box when the pointer
   has no mapping (verified, review F-03). Send
   `x = (gx - box.x) * 120`, `x_extent = box.width * 120`,
   and the same for y. The factor 120 keeps sub-pixel
   precision. `x` is unsigned, so the offset is needed
   for outputs at negative positions. A point outside
   the box cancels.

Pending state: Sway IPC reports the `pending` layout,
which can lead the client's drawn state during a
transaction (verified, review F-05). IPC cannot show
whether a transaction is still open. So the run reads
the tree before and after the snapshot (runtime steps 5
and 9) and cancels if the content box changed.

Forbidden shortcuts, each a known defect source:

- Reading screen-coordinate extents on Wayland.
- Subtracting a bar height in one place and adding it
  back in another.
- Per-app manual scale or offset knobs as the primary
  mechanism. (Diagnostic offsets may exist for debugging,
  default zero, and a needed non-zero value is a bug.)
- Declaring "global" extents without the layout-box
  offset, or binding the pointer to an output.
- Shelling out to `swaymsg` or `jq`. Sway data comes from
  the IPC socket at `$SWAYSOCK`: one query connection for
  tree, outputs, workspaces, and config, plus one event
  connection per run. Adapter edge cases: an empty
  workspace has no focused window node (clean failure,
  never use a workspace or output rectangle); a focused
  node without a process ID is not a window (clean
  failure); a node with `shell` other than `xdg_shell`
  is refused (XWayland is out of scope); `app_id` may be
  null, and per-app rules then fall back to the default
  rule.
- Clicking without the landing check. A Sway input rule
  that maps pointers (`map_to_output`, `map_to_region`)
  re-bases the virtual pointer onto one output (verified,
  repair review R-1, Sway `seat.c`). `get_config` cannot
  see rules from included files or runtime commands
  (verified, same review), so it is a `doctor` hint only.
  The landing check is the guard.

Open empirical item: whether each toolkit reports extents
in logical or device pixels under fractional scale is not
documented. It must be measured per toolkit in spike E,
and any per-toolkit factor lands in the element source,
recorded as measured fact, never as a user knob.

Required test matrix for this chain. This list is the one
authority; the PRD and ADR-0005 point here:

- Gaps on and off. Borders. Title bars, including a
  stacked or tabbed container.
- Tiled and floating windows. A floating client smaller
  than its box. CSD and SSD apps.
- Second output with a non-zero origin. No output at
  0,0. An output at a negative position. A vertical
  stack of outputs.
- Fractional scales 1.25, 1.5, 2. Mixed-scale outputs.
- Window straddling outputs (labels only on the target
  output). Rotated output.
- Bar at top and at bottom, with exclusive zones.
- Popup surface. Empty workspace (clean failure).

## Label engine

- Input: ordered rectangles, configured alphabet.
- Label length `L`: smallest value with
  `len(alphabet)^L >= count`.
- Labels are generated in alphabet product order and
  paired with elements in snapshot order.
- All labels in a run share length `L`. Prefix narrowing
  is therefore exact: after `k` correct letters, exactly
  the labels with that prefix remain.
- Typed letters are drawn over labels in a distinct
  pressed-prefix color.
- Backspace pops one typed letter and restores the prior
  candidate set. (This is new; the reference behavior has
  no undo.)
- If the count exceeds the configured cap, the run takes
  the first `cap` elements in snapshot order and logs the
  truncation. The cap default is 500 (v1 target, PRD
  G-2; spike B timing checks it).
- Overlap: label boxes that overlap are colored into
  layers (greedy assignment with a spatial grid). The
  active layer draws last at full opacity; other layers
  draw dimmed but stay typable. The cycle key raises the
  next layer. Status v1-should with an explicit cut line
  (see FR-23 in [PRD.md](PRD.md)).

Labels are 1–3 ASCII letters in boxes. Text rendering
needs no shaping engine: a pure-Go font drawer into the
shared-memory buffer with an embedded font is the plan.
No fontconfig, no Cairo, no Pango.

## Keyboard decoding

The compositor sends an xkb keymap with the keyboard
object. The run builds, once per keymap, a table from
(physical evdev keycode, group) to the Latin a–z letter
at that position in that group, scanning its levels.
The active group comes from `wl_keyboard.modifiers`.
For a key event, the run uses the active group first.
It uses the other groups, in group order, only when the
active group gives no Latin letter for that key. So
`us,ru` with Russian active still gives `f` on the
physical F key, and `us,fr` with French active gives the
AZERTY letter, not the QWERTY one. Key events are matched
through this table, never through the active-layout
character alone. Key events while Ctrl, Alt, or Super is
held are ignored; a modifier still held from the hint
key binding then cannot change a letter. The alphabet
config stays useful for Latin non-QWERTY layouts such as
Dvorak. Unit tests use recorded `us,ru`, `us,fr`, and
`us,de` keymaps.

## Config

Path: `$XDG_CONFIG_HOME/hints-golang-wayland/config.json`
(stdlib JSON decoding). User values deep-merge over a copy
of the defaults; the built-in defaults are never mutated.
Unknown keys and wrong types are errors with field paths.
Enums are strings: role names, state names, key names,
match modes. Numbers standing for toolkit constants are
rejected.

Example (draft schema, `proposed`):

```json
{
  "alphabet": "asdfghjklqwertyuiopzxcvbnm",
  "max_labels": 500,
  "exit_key": "Escape",
  "layer_cycle_key": "space",
  "log_app_id": false,
  "style": {
    "font_size": 14,
    "text_color": "#000000",
    "pressed_color": "#cc0000",
    "background_color": "#f9e2af",
    "inactive_layer_opacity": 0.7
  },
  "filter": {
    "require_states": ["sensitive", "showing"],
    "exclude_roles": ["panel", "frame", "static"]
  },
  "apps": {
    "some-app-id": {
      "exclude_roles_add": ["push button menu"]
    }
  }
}
```

The full exclusion list ships as the default; the example
shows shape, not the final values. All fields are optional.

## CLI contract

Cobra with Carapace completion, per the global ADR for Go
CLIs. One binary. Bare run is `trigger`.

| Command | Job |
|---|---|
| `trigger` | One hint run via the daemon, or in-process when no daemon serves the session (default) |
| `daemon` | Run the warm user-session daemon |
| `doctor` | Read-only checks; prints fixes |
| `completion` | Generated shell completion |
| `help` | Generated help |

`doctor` target selectors: `--con-id N`, `--app-id ID`,
or `--delay N` (wait N seconds, then read Sway focus).
A user runs `doctor` in a terminal, so the focused
window is the terminal. Per-app checks therefore need a
selector. Without one, they are skipped with a reason
that names the selectors. An `--app-id` that matches
more than one window is refused; use `--con-id`.
`doctor --elements` lists name, role, states, and
toolkit of the target's elements on the terminal only
(PRD FR-30). It runs in the CLI process, never over the
daemon socket.

`doctor` checks, read-only: daemon reachable for this
`WAYLAND_DISPLAY`, and its session values match; the
systemd user manager environment holds `WAYLAND_DISPLAY`
and `SWAYSOCK` equal to the shell's (read over D-Bus from
the systemd manager, no subprocess); `$XDG_RUNTIME_DIR`
owner and mode; accessibility bus and status flags;
Wayland globals, including the shortcuts inhibitor
manager; hints from the main Sway config (`get_config`,
which cannot see included files or runtime commands):
pointer-map rules, a seat `shortcuts_inhibitor disable`
setting, and whether an `--inhibited` escape binding
exists. `doctor` always prints the suggested escape
binding
`bindsym --inhibited $mod+Escape seat - shortcuts_inhibitor deactivate`.
For a selected target: toolkit and gates, `shell` type,
Flatpak proxy, window match, frame size check, whether
the frame offset table has the toolkit and window state,
and whether the toolkit answers the hit test.

Exit codes: the table in
[ADR-0001](adr/0001-go-single-binary-cli.md) is the one
authority. In short: 2 user cancel, 7 system cancel,
8 internal error; every non-zero code means no click.

Help and `-h`/`--help` go to stdout, exit 0. Usage errors
go to stderr with a non-zero code. Old flags are kept when
flags change. Local ADRs live in `docs/adr` now
([ADR-0001](adr/0001-go-single-binary-cli.md) is the tool
ADR). Update them in the same change as any contract
change.

## Daemon IPC

- Socket:
  `$XDG_RUNTIME_DIR/hints-golang-wayland-<WAYLAND_DISPLAY>.sock`.
  One socket per Wayland display, so two sessions of one
  user never share it. A `WAYLAND_DISPLAY` value with a
  `/` is refused.
- The daemon refuses to start when `$XDG_RUNTIME_DIR` is
  unset, not owned by the user, or not mode 0700. The
  socket is created with mode 0600.
- Peer check: the daemon reads `SO_PEERCRED` on each
  connection and refuses a uid other than its own.
- Framing: newline-delimited JSON. One request line. One
  `accepted` line at once (or a final refusal line), then
  one result line. No pickle, no binary object formats.
- Request sketch:
  `{"op":"trigger","id":"<uuid>","wayland_display":"wayland-1","swaysock":"<path>"}`.
  `trigger` is the only op. There is no `diagnose` op:
  the element listing runs in the CLI process.
- Session check: `wayland_display` and `swaysock` must
  equal the daemon's own values. Else the reply is
  `session_mismatch` and the trigger runs in-process.
- Reply sketch: `{"id":"<uuid>","result":"accepted"}`, then
  `{"id":"<uuid>","result":"clicked"}` or
  `{"id":"<uuid>","result":"no_elements","app_id":"..."}`.
  Result values: `accepted`, `clicked`, `cancelled`,
  `cancelled_by_system`, `no_elements`, `busy`, `error`,
  `unsupported`, `config_invalid`, `session_mismatch`.
- The run lock serializes runs of the daemon and of
  in-process triggers. A request during an active run
  gets `busy` at once. Nothing queues.
- Replies carry no element names or text.
- A stale socket file at startup is replaced only after a
  failed connect proves no live daemon owns it.
- The daemon drops a request whose client closed the
  connection before the run started.

## Logging

Structured events with stable names and fields. Every run
carries a correlation ID. Destination: the user journal
when run as a unit, stderr when run by hand.

`app_id` enters a log event only when the config field
`log_app_id` is `true` (default `false`). With it on, the
journal keeps a timed history of the apps where hints
ran. Fields marked "app_id*" below follow this rule.

| Event | Fields (no element text) |
|---|---|
| `daemon_start` | version, compositor, socket path |
| `run_start` | run ID, app_id*, toolkit, mode (daemon or in-process) |
| `run_inprocess` | run ID, reason class (no socket, refused, session mismatch) |
| `session_mismatch` | which value differed (never the values) |
| `run_no_elements` | run ID, app_id*, toolkit, reason class |
| `snapshot_truncated` | run ID, app_id*, elements kept, deadline hit |
| `run_overlay` | run ID, element count, label length, elements dropped off-output |
| `run_clicked` | run ID, app_id* (never coordinates of content) |
| `run_cancelled` | run ID, cause: esc, pointer_button |
| `run_aborted` | run ID, cause class: focus_lost, keyboard_not_acquired, shortcuts_not_inhibited, inhibitor_inactive, run_timeout, configure_mismatch, sway_event, landing_mismatch, not_reactivated, recheck_failed, hit_test_failed, pending_layout, window_ambiguous, frame_offset_unknown, flatpak_proxy |
| `run_busy_refused` | run ID of the active run |
| `config_error` | field path, message class |
| `atspi_error` | stage, error class |
| `daemon_stop` | reason class (wayland_disconnect, sway_gone, signal) |

Redaction table: element `Name`, description, text
interfaces, window titles, and page content are never
logged at any level by default. The diagnostic listing is
terminal output, not a log, and excludes text content.
There is no full-tree dump mode.

## State

| Kind | Content | Lifetime |
|---|---|---|
| Declared | Config file, user unit, keybindings | User-owned, versionable |
| Runtime | Socket, run lock, cached active window, keymap table, current snapshot, accessible references for the re-check | Process or one run |
| Discarded | AT-SPI names, roles beyond the run, rectangles, labels | End of each run, success or failure |
| Persisted | Logs only, under journal retention | System policy |

No database. No element cache across runs. Nothing is
written to disk by a hint run except log events.

## Failure modes

- Accessibility bus unreachable: daemon logs at startup
  and per run; runs fail cleanly. The daemon must not
  crash or abort on bus failure (this is why the client
  is hand-rolled D-Bus, not cgo).
- Stale AT-SPI bus address after session changes:
  re-resolve the address on reconnect; never trust a
  cached address across a failed connection.
- App tree empty until woken: one bounded wake-up retry,
  then clean failure naming the app and toolkit, so the
  user reads a setup problem, not a crash.
- Objects defunct mid-snapshot: skip per element.
- Reused overlay surface with stale size or output: a
  known defect class in the reference behavior. Surfaces
  are rebuilt per run against current output data until
  a test proves safe reuse.
- Focus loss mid-run: cancel, no click. The grab closes
  the target's popups before the snapshot (verified,
  repair review R-2). Menu and popover hinting is out of
  v1. The case is tested explicitly.
- Inhibitor `inactive` mid-run, the 30 s run deadline,
  or a pointer button on the overlay: cancel, no click.
- Landing check fails (pointer re-based by a map rule,
  or no pointer event): cancel, no click.
- Target frame not active again after release: cancel,
  no click.
- Hit test reaches another element (in-window modal,
  banner, toast): cancel, no click.
- Output set changes mid-run: the event watch cancels,
  no click.
- Workspace switch, window close, move, or resize
  mid-run: the event watch or the pre-click re-check
  cancels, no click.
- Overlay cannot obtain exclusive keyboard, or the
  shortcuts inhibitor stays inactive: cancel with a
  named error. Never click blind.
- Window match finds zero or several frames: clean
  failure. Never guess a window.
- Toolkit or window state not in the frame offset
  table, or the frame size check fails: clean failure.
- Daemon down or of another session: the trigger runs
  in-process under the run lock.
- Session ends: the daemon loses Wayland and exits with
  status 0.
- Click sequence interrupted after press: emit the
  matching release if the protocol object still lives;
  never repeat the sequence.

## Labwc position

The protocol path (layer-shell, virtual pointer,
fractional scale) exists on Labwc. The geometry path does
not: foreign-toplevel reports no origin and no process
ID, and Labwc has no IPC. Labwc mode (operator decision
2026-12-09, ADR-0003) is therefore restricted:

- Mode choice: `$SWAYSOCK` set means Sway. Else
  `LABWC_PID` non-empty or `XDG_CURRENT_DESKTOP`
  containing `labwc` means labwc mode. Else the explicit
  unsupported error (exit 2).
- Labwc mode reads the activated window with
  foreign-toplevel. It needs the window maximized or
  fullscreen on exactly one output, and a title that no
  other window has.
- The AT-SPI frame is the one frame whose name equals the
  title (ACTIVE frames preferred when several match).
  Exactly one must remain, and its size must be within
  2 px of the output logical size. The origin is the
  output logical origin and the frame offset is 0. The
  size check proves there is no title bar, shadow, or
  exclusive zone.
- The foreign-toplevel connection stays open for the run.
  An event for the target, a new window, or an output
  change cancels the run, also right before the click
  (overlay `BeforeClick`).
- Labwc runs its own key bindings under the overlay. The
  overlay cancels on a new Ctrl, Alt, or Super press and
  on any key press while one is held. Modifiers held at
  open are a baseline. This guard also runs on Sway.
- Limits: no non-maximized windows. Labwc may still move
  or switch the window after the cancel.

## Spike plan

Each spike is time-boxed, has an exit criterion and a kill
criterion, and ends in a written result before the related
production code starts. Spike code is throwaway unless a
result note promotes it. Time boxes are in working days
(v1 targets, accepted by the operator on 2026-12-08).
When a spike exceeds its time box, its kill criterion
applies.

Every number in this document marked "v1 target" is a
target, not a fact. The named spike measures it. A
spike result that misses a target goes back to the
maintainer.

This project runs four spikes in this order: A,
B, C, E. Spike D (Labwc geometry) was not run: Labwc mode
uses the output logical box and a size proof. The letter
D stays reserved, so E keeps its name.

One home per output: the verdict (works, works with
limits, or dead) goes into
[ADR-0005](adr/0005-go-wayland-stack-spikes.md).
Measured data tables go into the "Spike results" section
of [RESEARCH.md](RESEARCH.md).

| Spike | Time box |
|---|---|
| A: Go Wayland binding | 5 days |
| B: AT-SPI over D-Bus | 5 days |
| C: virtual pointer accuracy and activation | 3 days |
| E: extents units and origin offsets | 3 days |
| D: Labwc geometry | not run; see "Labwc position" |

### Spike A: Go Wayland binding

Order: evaluate `vcaesar/go-wayland` first; fallback to
the `sysc-wayland` transport with our own generated
bindings from protocol XML; fallback to hand-written
pure-Go wire code for the small needed protocol set
(listed in ADR-0005); fallback to cgo against
libwayland as the last resort. The older
`rajveermalviya/go-wayland` is archived and is not a base.
Both pure-Go candidates are thin (0 and 3 GitHub stars at
review time, verified, review F-10) and become owned
code anyway.

- Exit: a layer-shell overlay surface with exclusive
  keyboard, exclusive zone -1, and the shortcuts
  inhibitor active; a fractional-scale buffer; and one
  virtual-pointer click, all on Sway, from pure Go or the
  chosen fallback, with file-descriptor passing audited.
  Record the time from map to `wl_keyboard.enter` and to
  inhibitor `active` (checks the 300 ms target). Record
  which Sway IPC events the grab and its release emit.
  Record the `wl_pointer` events our overlay gets for
  one `motion_absolute` (input for the landing check).
  Check that layer shell, virtual pointer, and the
  inhibitor work on a headless Sway output (for the
  headless gate).
- Kill: any candidate that cannot do all of that, leaks
  descriptors, or deadlocks its dispatch loop is dropped
  to the next fallback. If all pure-Go routes die, cgo
  is adopted by recorded decision, not by drift.
- Result (2026-12-08, done; headless Sway;
  [RESULT.md](spikes/spike-a-wayland.md)):
  `vcaesar/go-wayland` v0.50.0 works with limits
  (verdict in ADR-0005). Map to `wl_keyboard.enter`
  100-156 µs. The inhibitor `active` event comes on
  creation, before the surface commits, so it is not a
  grab signal; binding suppression is proven (F9, F10,
  F11). Landing: 9 of 9 points within 1 px, including a
  second output at (1920,0). During the grab and at
  release: no `window` or `workspace` event (no other
  window existed in that run). Layer shell, virtual
  pointer, inhibitor, and fractional scale work on a
  headless output. A bare headless Sway seat has no
  pointer or keyboard capability, so the harness creates
  test-only virtual devices first. Not done: candidates
  2 to 4; cgo; click reception (spike C); fd-leak and
  `delete_id` stress tests; grab deactivation of a
  target window.

### Spike B: AT-SPI over D-Bus from Go

- Exit: connect via `GetAddress`, read the desktop, read
  the app PID with `GetConnectionUnixProcessID`, match
  the focused window by PID, frame size, and name, and
  refuse two equal candidates. Compare Cache,
  Collection, and walk sets on one window, with the
  ancestor rule. Parallel `GetExtents` for
  survivors. The element re-check call. Tolerate a killed
  app mid-walk. Both Cache signatures handled. Observe a
  Flatpak app and record what the bus reports as its PID.
- Exit, re-check support per toolkit (GTK3, GTK4, Qt,
  Chromium, Firefox): does `GetAccessibleAtPoint` work
  in WINDOW coordinates, and does a modal or banner over
  the target change its answer? Does the frame emit
  `window:activate` or regain ACTIVE after the overlay
  release, and how fast? Record a table. A toolkit
  without a working hit test gets the in-window
  occlusion residual risk. A toolkit without a
  reactivation signal fails the run cleanly in v1.
- Exit, timing: a GTK4 synthetic app with a large tree
  (about 5,000 accessible objects) gives a full snapshot
  inside the 1.5 s target. Record p50 and p95. Check the
  250 ms call timeout and 16 calls in flight.
- Kill: if the D-Bus surface proves unbuildable in the
  time box, record the fact and take it to a decision:
  cgo libatspi with a bus pre-flight probe, or stop.
  No silent shell or Python fallback is allowed.
- Result (2026-12-08, done with open items; headless
  Sway 2560x1600, private AT-SPI bus, GTK3 and GTK4
  widget-factory; [RESULT.md](spikes/spike-b-atspi.md)):
  godbus plus hand-rolled AT-SPI works with limits
  (verdict in ADR-0005). Sets: GTK3 64 / 86 / 86
  (Cache / Collection / walk); GTK4 126 / n/a / 126,
  Cache 2 items cold and 277 warm. So the query order
  is now walk first (ADR-0002). Cold walk 49 ms GTK3,
  86.7 ms GTK4 (single samples); warm Cache p95 49.2 /
  33.2 ms; warm walk p95 66.3 / 93.7 ms. Limiter and
  timeout held under a stopped app; a killed app gave a
  partial result. PID, frame match, and hit test worked
  on both toolkits. Not done, as in RESULT.md: large
  tree (about 5,000 objects; the operator tests it
  interactively); modal or banner hit test; Firefox
  (skipped); Flatpak PID; reactivation signal; Qt and
  Chromium (skipped).

### Spike C: virtual pointer on scaled, offset outputs

- Exit, accuracy: clicks land within 2 device pixels of
  the target centre on: second output with non-zero
  origin; no output at 0,0 (one output at 1920,0 only);
  an output at a negative position; a vertical stack;
  scales 1.25, 1.5, 2; mixed scales; per the coordinate
  chain with the layout-box offset.
- Exit, activation: exactly one activation per click,
  counted in test apps for GTK3, GTK4, Qt, Chromium, and
  Firefox. Test the two-frame sequence first. Test the
  one-frame sequence only if the two-frame form fails.
- Exit, landing check: set a `map_to_output` rule at
  runtime (`swaymsg input type:pointer map_to_output
  <name>`, and a `*` rule). The landing check must cancel
  with zero clicks. Without a rule it must pass on the
  whole matrix. Check the 100 ms target.
- Exit, pointer constraints: a test page with pointer
  lock active, and one with a confine region. Record
  where the press lands. A wrong-place press keeps the
  residual risk open and goes to the maintainer.
- Exit, re-check: confirm the 1 logical pixel element
  re-check tolerance on the matrix.
- Kill: systematic misses beyond that bound, or a double
  activation with both sequences. Only then is uinput
  reconsidered, as a recorded rejected-fallback reversal
  with its permission costs stated. uinput is otherwise
  out of v1.

### Spike E: extents units and origin offsets per toolkit

- Exit: measured tables for GTK4, GTK3, Qt, Chromium,
  Electron, and Firefox, compared against Sway IPC
  geometry:
  - units (logical vs device pixels) at scales 1, 1.5,
    and 2;
  - the frame offset (where the WINDOW origin sits in
    the Sway content box) for tiled and floating windows,
    CSD and SSD, and a floating client smaller than its
    box;
  - backdrop vs active: element extents while the target
    is deactivated by the grab, and after reactivation
    (GTK CSD shadow size can change with the state;
    unverified);
  - the frame size margins per key;
  - whether the Sway `border` value tells CSD from SSD.
  These tables fill the frame offset table in code.
- Kill: none — measurement always produces the table. A
  toolkit or window state with unusable extents or an
  unexplained offset is listed unsupported with the
  measurement attached.

### Spike D: Labwc geometry

Not run. Labwc mode needs no geometry spike: the output
logical box is the origin, and the size check proves it
(see "Labwc position").

## Test strategy and gates

Selected checks are reported as selected, never as full
proof. Every skipped check is reported with a reason.
Test data is synthetic only.

- Fast gate (every change): `gofmt` clean, `go vet ./...`,
  `go test ./...`, Go language-server diagnostics at zero
  unresolved warnings. Unit tests cover: label generation
  and narrowing, Backspace restore, filter and hygiene,
  config merge without default mutation, config validation
  field paths, coordinate transform math (frame offset,
  layout-box offset, negative output positions),
  keycode-to-Latin resolution from recorded `us,ru`,
  `us,fr`, and `us,de` keymaps with the active group and
  held modifiers, re-check decision table, Sway event
  filter, window-match ambiguity, IPC framing and session
  check.
- Headless safety gate (every change in CI): Sway with
  the headless backend, a private session bus and
  accessibility bus, the synthetic app, and a test client
  that logs clicks. Cases: one click per completed label,
  zero per cancel, and zero after a workspace switch,
  window close, or output change under the overlay; zero
  with a runtime `map_to_output` rule (landing check);
  zero when the synthetic app shows a modal over the
  target (hit test); zero after the run deadline and
  after inhibitor deactivation. The test harness types
  labels through a virtual keyboard; that is test-only
  and never ships. Spike A showed that layer shell,
  virtual pointer, the inhibitor, and fractional scale
  work on a headless output. A bare headless seat has no
  pointer or keyboard capability, so the harness must
  create its test-only virtual pointer and keyboard
  first (spike A). Spike B showed the private session
  bus and accessibility bus setup works headless.
- CLI gate: help on stdout exit 0; bad flag on stderr
  non-zero; completion output matches real flags; the
  local ADR matches real flags and exit codes.
- Full gate (release): plain `go build` from a clean
  checkout, and the Nix `buildGoModule` build with the
  pinned `vendorHash` and check phase on. Both paths are
  tested or the docs stop promising both.
- Integration gate (blocking on Sway): the synthetic
  accessible app and the coordinate matrix from the
  transform section, run on a real Sway session. Click
  count observed in the test app: exactly one per
  completed label, zero per cancel, zero per system
  cancel. Latency: trigger to labels p95 over 100 runs
  on the daemon path (PRD G-2); the in-process path is
  measured and reported.
- Lifecycle gate (release): logout and login, daemon
  killed, nested second Sway session, wrong `SWAYSOCK` in
  a request. Each gives a correct run or a named refusal.
- Labwc gate: unit tests for mode choice, refusals, and
  the modifier guard. Live proof on HPE (labwc 0.20.2,
  nested labwc room, Chromium in a container). The fast
  gate also has one unit test: no Sway and no labwc gives
  the unsupported error, no overlay, no click.
- Privacy gate: log scan over sample runs proves no
  element name or text appears; cleanup tests cover
  success and failure; a test with a throwing store is
  not applicable (nothing is stored), replaced by a test
  that a failed click emits no second click and a visible
  error result.
- Docs gate (this phase and after): relative links
  resolve, one authority per fact, `proposed` status
  correct, every PRD acceptance item traces to a planned
  test or a Beads issue.

## Package layout (when code lands)

`proposed`; no files are created in this phase.

- `cmd/hints-golang-wayland/`: `main`, Cobra commands.
- `internal/cli/`: command definitions, exit-code mapping.
- `internal/daemon/`: IPC server, session check.
- `internal/run/`: run engine, run lock, pre-click
  re-check; shared by daemon and in-process trigger.
- `internal/ipc/`: newline-JSON protocol types.
- `internal/compositor/`: adapter interface; `sway/`
  implementation over the IPC socket.
- `internal/element/`: source interface and rectangle type.
- `internal/atspi/`: hand-rolled D-Bus client.
- `internal/hints/`: filter, hygiene, label engine.
- `internal/overlay/`: layer-shell surface, shortcuts
  inhibitor, painting, key loop, keymap table.
- `internal/click/`: virtual-pointer executor.
- `internal/config/`: load, merge, validate.
- `internal/logx/`: structured events and redaction.
- `internal/doctor/`: read-only checks.
- `testdata/`: synthetic fixtures only.

Root also gains, in the code phase only: `go.mod` and
`go.sum` (never `vendor/`), and the Nix flake and lock.
The `.envrc` exists now with `git pull --ff-only`; its
`use flake` line joins with the flake. Local ADRs
already live in `docs/adr/`.

## Build and packaging

- Public path: plain `go build`. This is the supported
  path for contributors without Nix.
- Nix path, added when code lands: `buildGoModule` with
  `vendorHash` updated in the same commit as `go.mod` or
  `go.sum`; the `go` directive stays at or below the
  pinned nixpkgs Go version; a flake dev shell provides
  tools from pinned inputs; the check phase stays on.
- External inputs are pinned by hash. Nothing is fetched
  at start time. No floating `latest` source.
- The daemon ships as a systemd user unit. It runs in the
  user session because it must reach Wayland, the session
  bus, and the accessibility bus. The unit sets
  `PartOf=graphical-session.target` and
  `After=graphical-session.target`, and is wanted by
  that target. It uses no network target ordering. The
  daemon exits with status 0 on Wayland disconnect, so
  `Restart=on-failure` does not loop at logout.
- Sway does not import `WAYLAND_DISPLAY` or `SWAYSOCK`
  into the systemd user manager by default (verified,
  Sway systemd wiki, review F-06). It does not start
  `graphical-session.target` by itself (likely; the same
  wiki shows a manual target). The unit path needs
  the user's Sway config to import both and start that
  target, as the Sway wiki shows. The other supported
  start is `exec hints-golang-wayland daemon` in the
  Sway config, which inherits the right environment.
  README and `doctor` state this.
- Keybinding examples ship as documentation. The package
  never edits compositor config.

## Deviations and non-adoptions vs global ADRs

Global ADR guidance is summarized in
[RESEARCH.md](RESEARCH.md). Local deviations are recorded,
never silent:

| Item | Position | Reason |
|---|---|---|
| `.envrc` with `git pull` | Adopted, as `git pull --ff-only` | Follows the global default (operator decision 2026-12-08). `--ff-only` merges nothing on a diverged branch. `use flake` joins with the flake. Recorded in ADR-0001 |
| `DynamicUser` + `LoadCredential` service rule | Not applicable | That rule binds services with secrets. v1 has no secrets, and a dynamic system user cannot reach the user Wayland session |
| SOPS/Age secret management | Not adopted | v1 has no secret. If one appears, SOPS applies from that change |
| Operational notifications | Not adopted | A local user tool; no notification surface in v1 |
| Capability-based access control | Not applicable in v1 | No second actor can request a privileged action; the IPC socket is user-only (0600 in a checked 0700 runtime dir, `SO_PEERCRED` uid check), and it carries no element names. Revisit if IPC gains privileged ops |
| Nix-only packaging | Deviation: dual path | Public MIT repo needs plain `go build`; Nix is an added, tested path. Both are gated |
| Local ADRs created in the design phase, status `proposed` | Early, deliberate | ADR form is required for this project. Update each ADR in the same change as any contract change, per the global CLI ADR |

## ADR index

All decisions: status `proposed`. The ADR text wins over
this index on any difference.

| ADR | Decision |
|---|---|
| [0001](adr/0001-go-single-binary-cli.md) | Go; one binary; Cobra + Carapace; warm daemon + thin trigger, socket and lock per Wayland display, in-process run when the daemon is down; exit codes; JSON config; plain `go build` plus Nix; structured logs; systemd user unit bound to `graphical-session.target` |
| [0002](adr/0002-atspi-only-element-source.md) | AT-SPI over D-Bus is the only v1 element source; rectangles-only interface plus element re-check; window match by PID, frame size with a spike-data margin table, and name; parallel walk first, Collection where present, Cache only as a speed-up; empty result fails; JEV later |
| [0003](adr/0003-sway-first-labwc-limited.md) | Sway mandatory via direct IPC plus a per-run event watch; `xdg_shell` only; compositor-neutral adapter seam; Labwc has a restricted mode (maximized or fullscreen only); other compositors get the unsupported error (exit 2) |
| [0004](adr/0004-overlay-keyboard-and-virtual-pointer-click.md) | One layer-shell overlay surface, zone -1; shortcuts inhibitor with escape binding and run deadline; landing check; hit test; grab before snapshot; active-group Latin keycode decoding; labels; full pre-click re-check; unbound virtual pointer, two-frame click after overlay close |
| [0005](adr/0005-go-wayland-stack-spikes.md) | Go Wayland binding is spike-gated; coordinate chain with a measured per-toolkit frame offset and the layout-box offset; exit and kill criteria per spike; one home per spike output |

Rejected alternatives, recorded in one line each:
vision fallback (wrong, crowded results; hides setup
faults); uinput click (root-adjacent permissions, leaked
device class); virtual keyboard (keymap corruption class);
AT-SPI DoAction as click (not a pointer click); cgo
libatspi (process abort on bus failure); `swaymsg`/`jq`
subprocesses (process churn, fragile parsing); numeric
config constants (unusable, error-prone); whole-screen
hints (rejected scope; window switching is the WM's job);
background hint cache (goes stale; snapshot instead);
origin-only pre-click check (hidden windows keep their
rect); PID-only window match (multi-window processes);
one exclusive surface per output (keyboard race);
output-bound pointer (leaves the global chain).
