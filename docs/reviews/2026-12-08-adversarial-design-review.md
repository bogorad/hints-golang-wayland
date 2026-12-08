# Adversarial design review — hints-golang-wayland v1

Date: 2026-12-08. Review start 15:45 CET, sources fetched 15:53 CET.
Status of this review: input to the maintainer. It changes no decision.

## Scope and method

Documents read in full:

- `README.md`
- `docs/PRD.md`
- `docs/ARCHITECTURE.md`
- `docs/RESEARCH.md`
- `docs/adr/0001` to `docs/adr/0005`
- `docs/beads-issues.jsonl` (8 issues; time-bounded evidence only)
- The staged `.envrc` (git index), because a document makes a claim about it.

Method:

- We tried to break each safety rule (S-1 to S-6) and the promise
  "at most one click; cancel never clicks; never click a wrong place".
- We checked load-bearing protocol and API claims against primary
  sources: protocol XML, Sway source, wlroots source, GTK source,
  Flatpak source. We read the `master`/`main` branches on
  2026-12-08. Line numbers in external files are at that time and
  can drift.
- Each claim has a label: **verified** (we read the primary source),
  **likely** (strong indirect evidence), or **unverified**.
- No code was run against a live compositor. No live test was done.

External sources read (primary):

| Short name | URL |
|---|---|
| layer-shell XML | https://github.com/swaywm/wlr-protocols/blob/master/unstable/wlr-layer-shell-unstable-v1.xml |
| virtual-pointer XML | https://github.com/swaywm/wlr-protocols/blob/master/unstable/wlr-virtual-pointer-unstable-v1.xml |
| wlroots cursor | https://gitlab.freedesktop.org/wlroots/wlroots/-/blob/master/types/wlr_cursor.c |
| Sway IPC JSON | https://github.com/swaywm/sway/blob/master/sway/ipc-json.c |
| Sway IPC man | https://github.com/swaywm/sway/blob/master/sway/sway-ipc.7.scd |
| Sway keyboard | https://github.com/swaywm/sway/blob/master/sway/input/keyboard.c |
| Sway seat | https://github.com/swaywm/sway/blob/master/sway/input/seat.c |
| Sway input manager | https://github.com/swaywm/sway/blob/master/sway/input/input-manager.c |
| Sway layer shell | https://github.com/swaywm/sway/blob/master/sway/desktop/layer_shell.c |
| Sway view | https://github.com/swaywm/sway/blob/master/sway/tree/view.c |
| Sway systemd wiki | https://github.com/swaywm/sway/wiki/Systemd-integration |
| GTK4 component | https://gitlab.gnome.org/GNOME/gtk/-/blob/main/gtk/a11y/gtkatspicomponent.c |
| GTK4 utils | https://gitlab.gnome.org/GNOME/gtk/-/blob/main/gtk/a11y/gtkatspiutils.c |
| GTK4 context | https://gitlab.gnome.org/GNOME/gtk/-/blob/main/gtk/a11y/gtkatspicontext.c |
| GTK4 a11y dir | https://gitlab.gnome.org/GNOME/gtk/-/tree/main/gtk/a11y |
| GTK4 widget | https://gitlab.gnome.org/GNOME/gtk/-/blob/main/gtk/gtkwidget.c |
| GTK3 widget a11y | https://gitlab.gnome.org/GNOME/gtk/-/blob/gtk-3-24/gtk/a11y/gtkwidgetaccessible.c |
| Flatpak a11y proxy | https://github.com/flatpak/flatpak/blob/main/common/flatpak-run-dbus.c |
| GitHub repo metadata | https://api.github.com/repos/vcaesar/go-wayland, https://api.github.com/repos/Nomadcxx/sysc-wayland, https://api.github.com/repos/rajveermalviya/go-wayland |

## Verdict summary

The design is careful about the coordinate chain, privacy, and honest
failure. It is not yet safe against a wrong-place click. The main
gap: the run re-checks only the window origin before the click. Sway
key bindings stay live while the overlay holds the keyboard, so the
user can switch workspace, and the old origin still passes the check.
Four more high gaps follow: window identity by PID only; virtual
pointer extents that ignore the layout box origin; a layer-shell
setup that shifts labels by the bar height and races keyboard focus
between its own surfaces; and a content origin that ignores CSD
shadows and Sway centering. All five are fixable in the documents
before code starts.

| Severity | Count |
|---|---|
| Critical | 1 |
| High | 4 |
| Medium | 5 |
| Low | 3 |
| Total | 13 |

## Findings table

| ID | Severity | Area | Title |
|---|---|---|---|
| F-01 | critical | Safety | Pre-click check reads only the origin; stale targets get clicked |
| F-02 | high | Window identity | PID-only match picks the wrong window or no window |
| F-03 | high | Click | `motion_absolute` maps to the layout box, not to global 0,0 |
| F-04 | high | Overlay | Layer-shell setup shifts labels and races keyboard focus |
| F-05 | high | Coordinates | Content origin ignores CSD shadow, Sway centering, pending state |
| F-06 | medium | Lifecycle | systemd user daemon is fragile; the daemon may be unnecessary |
| F-07 | medium | Keyboard | "First Latin letter across groups" types the wrong letter |
| F-08 | medium | AT-SPI | GTK4 has no Collection; query plan paths disagree |
| F-09 | medium | Diagnostics | `doctor` and `diagnose` inspect the terminal, not the target |
| F-10 | medium | Feasibility | Unmeasurable criteria, no time boxes, no CI path, thin bindings |
| F-11 | low | Security | IPC socket trust and log content are under-specified |
| F-12 | low | Labwc | Restricted-mode origin claim is wrong for maximized windows |
| F-13 | low | Click | One-frame press and release is not proven per toolkit |

---

## F-01 — Pre-click check reads only the origin; stale targets get clicked

**Severity:** critical

**Evidence:**

- The run re-reads only the origin: `docs/ARCHITECTURE.md:88-91`
  ("re-read the window origin, and cancel if the window is gone or
  moved"), `docs/PRD.md:232-234` (FR-29).
- ADR-0004 accepts a stale click: `docs/adr/0004-overlay-keyboard-and-virtual-pointer-click.md:81-82`
  ("Element gone at click time: the click still lands at the point.
  Accepted v1 risk").
- ADR-0003 says the opposite of a wrong click policy:
  `docs/adr/0003-sway-first-labwc-limited.md:44` ("Wrong clicks are
  worse than no clicks").
- Snapshot happens before the keyboard grab: `docs/ARCHITECTURE.md:78-84`
  (step 6 collect, step 8 map overlay).
- Sway runs key bindings while a layer surface holds the keyboard.
  Bindings are skipped only with an active shortcuts inhibitor.
  Verified: Sway keyboard `handle_key_event` lines 450-453 compute
  `shortcuts_inhibited` from the focused surface; there is no
  layer-shell check.
- Sway changes workspace focus under an exclusive layer and gives
  the keyboard back to the layer. Verified: Sway seat `seat_set_focus`
  lines 1256-1272.
- A hidden window keeps its `rect`. Sway IPC has a separate
  `visible` field for that. Verified: Sway IPC JSON lines 593-594;
  Sway IPC man lines 398-400.
- The layer grab takes the keyboard from the app but does not
  deactivate it. Verified: Sway seat `seat_set_focus_layer` lines
  1303-1331 call no `view_set_activated(false)`.

**Problem:** The click guard checks one fact: the window origin.
Many changes keep the origin and still move or remove the target.
The overlay hides the change from the user, because the labels stay
drawn on the old snapshot.

**Failure scenario (concrete):**

1. The user triggers hints on a browser on workspace 1.
2. The user presses `$mod+2` by habit. Sway switches to workspace 2.
   The overlay stays mapped, so the labels still show.
3. The user types a label. The daemon re-reads the browser node.
   Its `rect` is unchanged, because hidden windows keep their rect.
4. The daemon clicks. The click lands on a window on workspace 2.

Other paths with the same result (likely, not live-tested):

- A tiled sibling closes. The target grows but keeps its origin.
  Right-aligned buttons move. The click hits the old place.
- The overlay grab makes a menu or popover close (keyboard leave).
  The snapshot still holds the menu items. The click hits what was
  under the menu.
- A floating dialog or notification maps over the target.

**Recommendation:**

1. Change ADR-0004 "Failure modes": delete "Element gone at click
   time ... Accepted v1 risk". State: "any doubt cancels".
2. Change FR-29 (`docs/PRD.md:232-234`) and runtime step 10
   (`docs/ARCHITECTURE.md:88-91`). Before the click, require all of:
   same `con_id`; same full content box (origin and size); `visible`
   true; same workspace, still visible on its output; same output
   set and scales; Sway focus still on the target.
3. Subscribe to Sway IPC `window`, `workspace`, and `output` events
   for the run. Any event that touches the target, its workspace, or
   its output cancels the run at once.
4. Ask for `zwp_keyboard_shortcuts_inhibit_manager_v1` on the overlay
   surface. Sway honors it for any focused surface by default
   (verified: input-manager lines 280-330). Add it to ADR-0004.
5. Grab first, snapshot second: map a transparent exclusive overlay,
   wait for `wl_keyboard.enter`, then take the snapshot. Menus that
   close on focus loss are then gone from the snapshot. State that
   menu hinting is out of v1 if the grab closes the menu.
6. Optional, stronger: before the click, re-read `GetExtents` and
   `SHOWING` of the chosen element. This needs an opaque token in
   the element interface (`docs/adr/0002-atspi-only-element-source.md:16-19`).
   The token must never leave the element source.
7. Add a residual-risk line to the PRD: a surface that maps over the
   target between the last check and the click is not detectable.

---

## F-02 — PID-only match picks the wrong window or no window

**Severity:** high

**Evidence:**

- FR-8 matches by PID with a `window:activate` cache as the fast
  path: `docs/PRD.md:148-151`; `docs/ARCHITECTURE.md:67-77`.
- ADR-0003 adds "then `app_id` and title":
  `docs/adr/0003-sway-first-labwc-limited.md:53-55`. PRD and
  ARCHITECTURE do not.
- RESEARCH names the collision risk: `docs/RESEARCH.md:522-524`.
- No document says how the AT-SPI side gets a PID. (Verified by
  search: no `GetConnectionUnixProcessID` or other method named.)
- Flatpak connects each app to the a11y bus through an
  `xdg-dbus-proxy` process. Verified: Flatpak `flatpak-run-dbus.c`
  lines 380-475 (`a11y-bus-proxy`). The bus sees the proxy as the
  peer. A PID from bus credentials is the proxy PID (likely).
- Sway reports the Wayland client PID: Sway IPC man lines 392-394
  (verified).
- XWayland is out of scope (`docs/PRD.md:45`), but the adapter has
  no rule to reject `shell: xwayland`. Sway exposes `shell`: Sway
  IPC JSON line 613 (verified).

**Problem:** One process often owns many windows: browsers,
terminals with a server process, file managers, Electron apps. A PID
cannot tell them apart. The cache fast path accepts the last
activated frame when only the PID matches. If the ACTIVE state lags
(`docs/RESEARCH.md:450-453`), the cache holds the previous window of
the same process.

**Failure scenario (concrete):** Two Firefox windows, A and B, same
PID. The user focuses B with Sway and triggers at once. The cache
still holds A. PID matches. The daemon places A's rectangles at B's
origin. The user types a label. The click lands on B at a point that
was a button in A.

Second scenario: every Flatpak app fails the PID check. The run
fails as "focused window unknown". `doctor` gives no Flatpak cause.

**Recommendation:**

1. In FR-8 and ARCHITECTURE step 5, require more than PID. The
   accessible frame's own `GetExtents(WINDOW)` size must match the
   Sway content size within a small tolerance. Compare the frame
   name with the Sway `name` in memory only (no log).
2. Refuse when more than one candidate frame passes. Never take the
   cache entry alone. Use the cache only to order candidates.
3. Name the AT-SPI PID source in ARCHITECTURE "AT-SPI access".
4. Reject nodes with `shell` other than `xdg_shell` in the Sway
   adapter (`docs/ARCHITECTURE.md:252-258`). Add it to the PRD
   failure table.
5. Add a Flatpak check to FR-6: if the a11y peer is a proxy, say so.
   Align ADR-0003 lines 53-55 with the PRD.

---

## F-03 — `motion_absolute` maps to the layout box, not to global 0,0

**Severity:** high

**Evidence:**

- The design sends `motion_absolute` "in the same global logical
  space": `docs/ARCHITECTURE.md:239-241`; ADR-0004 lines 38-41;
  ADR-0005 lines 29-34.
- The protocol: x is in `0..x_extent`, type `uint`. Verified:
  virtual-pointer XML lines 50-62.
- wlroots maps the normalized value onto a box:
  `lx = mapping.width * x + mapping.x`. With no mapping, the box is
  the bounding box of all outputs. Verified: wlroots cursor
  `get_mapping` lines 310-340, `wlr_cursor_absolute_to_layout_coords`
  lines 385-398.
- Sway maps a pointer created with an output to that output.
  Verified: Sway input-manager lines 398-401.
- Sway applies seat input mapping (`map_to_output`,
  `map_to_region`) to devices on the seat. Verified: Sway seat lines
  720-770. That it matches the virtual pointer through a
  `type:pointer` or `*` rule is likely, not tested.
- Spike C matrix: "second output with non-zero origin":
  `docs/ARCHITECTURE.md:527-529`; ledger issue `c51.3`.

**Problem:** The click point must be `global - box.origin`, with
extents equal to the box size. The documents never say this. When an
output sits at 0,0, the bug is invisible. Spike C keeps one output at
0,0, so it can pass with the bug. Negative output positions cannot be
sent at all without the offset, because `x` is unsigned. This is the
same defect class as upstream issue #48 (`docs/RESEARCH.md:118-120`).

**Failure scenario (concrete):** Laptop panel at 0,0 is disabled.
One monitor is at 1920,0. The daemon sends x=2500 with
x_extent=4480 (a guess at "global" width). wlroots computes
`1920 * 2500/4480 + 1920`. The click lands about 845 px left of the
target, or clamps to an edge.

**Recommendation:**

1. In ADR-0004 and ARCHITECTURE "Coordinate transform" step 5, fix
   one mode: an unbound pointer; `x = gx - box.x`,
   `x_extent = box.width` (scale both by a constant, for example
   120, for sub-pixel precision); `box` read fresh from Sway outputs
   just before the click.
2. Delete "optionally bound to an output" (`docs/ARCHITECTURE.md:199-200`).
3. `doctor` must warn when a Sway input rule maps pointers.
4. Add to the Spike C and PRD matrix: no output at 0,0; an output at
   a negative position; a vertical stack.

---

## F-04 — Layer-shell setup shifts labels and races keyboard focus

**Severity:** high

**Evidence:**

- The design: one exclusive, full-output surface per output:
  `docs/ARCHITECTURE.md:191-193`; `docs/PRD.md:196-199`; ADR-0004
  lines 17-21. No document names `exclusive_zone`. (Verified by
  search.)
- Exclusive zone 0 (the default) means "move to avoid surfaces with
  a positive exclusive zone". Only -1 means "extend to the anchored
  edges". Verified: layer-shell XML lines 168-174.
- Several exclusive surfaces in one layer: "implementation-defined
  ... no guarantee ... (if ever)". Verified: layer-shell XML lines
  230-236.
- Sway picks the topmost exclusive surface per output, inside
  `arrange_layers(output)`, and sets seat focus to it. The last
  output arranged wins. Any later map or state commit on another
  output moves the focus. Verified: Sway layer_shell lines 79-139
  and 259-278.
- Focus loss cancels: `docs/PRD.md:116`, FR-22 line 203.
- ADR-0004 says multiple exclusive surfaces are handled by refusing a
  second run (lines 83-84). The tool itself creates several.

**Problem:** Three gaps.

1. With exclusive zone 0, Sway places the overlay inside the usable
   area. swaybar and waybar have positive zones. The surface origin
   then is not the output origin. Every label is off by the bar
   height. This is the upstream bar-height defect
   (`docs/RESEARCH.md:89-93`).
2. With two outputs, two exclusive surfaces compete. Keyboard focus
   can move from our surface A to our surface B. The key loop sees a
   leave and cancels. Multi-output runs can fail at random.
3. "Overlay cannot get keyboard" has no detection rule. A client
   learns of focus only from `wl_keyboard.enter`. A lock screen or
   another exclusive overlay can hold the keyboard forever.

**Failure scenario (concrete):** waybar at top, 30 px, exclusive.
The overlay maps with zone 0. Sway configures it 30 px lower. Labels
draw 30 px low. Click math uses the global chain, so the click lands
on the element, not on the label. The user sees a label over one
button and gets a click on the button above it.

**Recommendation:**

1. ADR-0004: set exclusive zone -1 and anchor all four edges. On
   each configure, check that the size equals the output logical
   size. Else cancel.
2. Only one surface gets `exclusive`: the one on the output that
   holds the target centre (or the largest part of the window).
   Other surfaces, if any, use `none`. Better for v1: draw only on
   one output and drop elements whose centre is on another output.
   Then FR-20 "one surface per relevant output" becomes "one surface".
3. Define keyboard acquisition: wait for `wl_keyboard.enter` on our
   surface with a deadline (for example 300 ms, to be measured).
   No enter means cancel with a named error.
4. Define focus loss as `wl_keyboard.leave` from all our surfaces.
5. Add the shortcuts inhibitor (see F-01).

---

## F-05 — Content origin ignores CSD shadow, Sway centering, and pending state

**Severity:** high

**Evidence:**

- The chain: `global = Sway content origin + AT-SPI WINDOW rect`:
  `docs/ARCHITECTURE.md:224-231`; ADR-0005 lines 29-34.
- Sway IPC content origin math is sound (see "Claims checked").
  But Sway places the client buffer by the client's window geometry,
  and for floating and fullscreen windows centres it when the client
  is smaller than the content box. Verified: Sway view
  `view_center_and_clip_surface` lines 1028-1043. IPC `window_rect`
  reports the content box, not the centred position. IPC `geometry`
  is only the natural size with x,y = 0. Verified: Sway IPC JSON
  lines 596-607.
- IPC reports `pending` layout, which can lead the client's drawn
  state during a transaction. Verified: Sway IPC JSON lines 597-601
  use `c->pending`.
- GTK3 WINDOW extents are relative to the toplevel GdkWindow origin.
  Verified: GTK3 `gtk_widget_accessible_get_extents` lines 566-620.
  A CSD GdkWindow includes the shadow margin (likely). So a floating
  GTK3 header-bar app has an offset equal to the shadow width.
- GTK4 WINDOW extents sum accessible-parent bounds up to the root
  widget. Verified: GTK4 utils lines 566-616; GTK4 widget lines
  9000-9040. Whether the root widget origin equals the xdg window
  geometry origin under CSD: unverified.
- Chromium and Electron WINDOW origin under their CSD: unverified.
- Spike E measures units (logical vs device pixels), not origin
  offsets: `docs/ARCHITECTURE.md:544-551`; ledger `c51.5`.

**Problem:** The chain has no term for "where the toolkit's WINDOW
origin sits in the Sway content box". That offset is zero only for
some toolkits and states. It changes between tiled (no shadow) and
floating (shadow). It also changes when a floating client refuses
the configured size.

**Failure scenario (concrete):** A GTK3 app with a header bar floats
on Sway. GTK3 reports WINDOW coordinates from the shadow corner.
Every label and click is shifted down-right by the shadow width.
Tiled, the same app is correct, so a tiled-only test passes.

**Recommendation:**

1. Add a runtime self-check to ARCHITECTURE "Coordinate transform":
   read `GetExtents(WINDOW)` of the matched frame. Expect `(0, 0)`
   and the Sway content size, within a tolerance. If the frame is
   larger by a symmetric margin, record the margin as the offset; if
   the result is not explainable, fail cleanly. Never guess.
2. Extend Spike E (ADR-0005 and ledger `c51.5`) to measure origin
   offset, not only units: tiled and floating; CSD and SSD; a
   floating client that is smaller than its box.
3. IPC cannot show whether a transaction is still pending. So read
   the tree before and after the AT-SPI snapshot. Cancel if the
   content box changed between the two reads.

---

## F-06 — systemd user daemon is fragile; the daemon may be unnecessary

**Severity:** medium

**Evidence:**

- Daemon as a systemd user unit; "restart policy handles recovery":
  `docs/ARCHITECTURE.md:627-630`; ADR-0001 line 27.
- Socket path is one per user: `docs/ARCHITECTURE.md:387`.
- Sway does not import `WAYLAND_DISPLAY` or `SWAYSOCK` into the
  systemd user manager by default. The wiki shows a manual
  `systemctl --user import-environment` line. Verified: Sway systemd
  wiki.
- RESEARCH says speed alone does not need a daemon; only the
  activate cache argues for one: `docs/RESEARCH.md:106-107`. F-02
  shows the cache cannot be trusted alone.

**Problem:** A user unit outlives a Sway session. `SWAYSOCK` holds
the Sway PID, so it changes per session. After logout and login, the
unit can hold a dead Wayland connection, or restart before the new
environment exists and hit the start limit. Two sessions of one user
(nested Sway for tests, a second seat) share one socket path. A
trigger in session 2 can reach the daemon of session 1. The cost of
the daemon (IPC, busy logic, stale state, unit lifecycle) is large;
its gain is a cache the design must re-verify anyway.

**Failure scenario (concrete):** The user logs out and in. The unit
restarted at logout without `WAYLAND_DISPLAY`. It fails five times
and stops. Every trigger now returns exit 4 "daemon unreachable"
until the user runs `systemctl --user reset-failed`.

**Recommendation:**

1. In ADR-0001, make the first build a one-shot process with a
   `flock` single-instance lock in `$XDG_RUNTIME_DIR`. Measure
   latency. Add the daemon only if a stated budget fails (see F-10).
2. If the daemon stays: start it with `exec` from the Sway config,
   or bind it with `PartOf=graphical-session.target`. Name the socket
   with `WAYLAND_DISPLAY`. The trigger sends its `WAYLAND_DISPLAY`
   and `SWAYSOCK`; the daemon refuses a mismatch. The daemon exits
   on Wayland disconnect.
3. Add the environment import to the README setup warning and to
   `doctor`.

---

## F-07 — "First Latin letter across groups" types the wrong letter

**Severity:** medium

**Evidence:**

- `docs/ARCHITECTURE.md:304-311`: scan all groups and levels, take
  "the first Latin a–z result".
- FR-25: `docs/PRD.md:215-220`.

**Problem:** The rule is correct for `us,ru`. It is wrong when two
groups both carry Latin letters at one key position: `us,fr`
(A/Q, Z/W swap) or `us,de` (Y/Z swap). Group 1 always wins, even
when group 2 is active. The user presses the key that shows the label
letter and gets another letter. Equal-length labels make a full wrong
label likely, so the run can click a different element. Also,
modifiers held from the hint key binding (for example `$mod`) are not
discussed.

**Failure scenario (concrete):** Keymap `us,fr`, French active. A
label is `qa`. On AZERTY the user presses the key printed "Q"
(QWERTY "A" position). The table gives `a`. The user then presses
"A" (QWERTY "Q") and gets `q`. Typed `aq` matches another label. One
click lands on the wrong element.

**Recommendation:** In ADR-0004 and ARCHITECTURE "Keyboard
decoding": use the active group (from `wl_keyboard.modifiers`)
first. Use other groups only when the active group gives no Latin
letter. Ignore key events while Ctrl, Alt, or Super are held. Add
`us,fr` and `us,de` keymaps to the unit tests.

---

## F-08 — GTK4 has no Collection; query plan paths disagree

**Severity:** medium

**Evidence:**

- GTK4 registers Accessible, Component, Text, EditableText, Value,
  Selection, Action, Hypertext, Hyperlink, and a Cache. There is no
  Collection. Verified: GTK4 context lines 1421-1547; GTK4 a11y dir
  (no collection file).
- GTK4 emits window events only when listeners are registered.
  Verified: GTK4 context lines 1029-1034.
- The plan: Collection first, walk as fallback:
  `docs/ARCHITECTURE.md:119-129`; FR-9 `docs/PRD.md:152-154`.
- "Identical per-element rules" in both paths
  (`docs/ARCHITECTURE.md:126-129`) but parent pruning only in the
  walk (`docs/ARCHITECTURE.md:164-167`).
- The plan also says "filter from Cache data first"
  (`docs/ARCHITECTURE.md:130-133`) without saying how Cache and
  Collection combine.
- The snapshot deadline has no number. (Verified by search.)

**Problem:** For GTK4, the "fallback" walk is the main path. The
upstream reports up to about 10 s on such apps
(`docs/RESEARCH.md:474-475`). The Collection path cannot prune by
ancestor state, so hidden-container children pass there but not in
the walk. Two paths give two answers for one window.

**Failure scenario (concrete):** A GTK4 app with a hidden stack page.
With a toolkit that has Collection, the hidden page's buttons pass
SHOWING checks and get labels on top of the visible page. The user
picks one. The click hits the visible control under it.

**Recommendation:**

1. Make the Cache the primary path in ARCHITECTURE "Query plan":
   one `GetItems`, then filter by role, state, and ancestor SHOWING
   from the parent links, then `GetExtents` for survivors. Use
   Collection only if the Cache is absent. Use the walk last.
2. Send survivor `GetExtents` calls in parallel with a bounded
   window. godbus supports concurrent calls.
3. Put a number on the snapshot deadline in the PRD.
4. Add GTK4 to Spike B exit with a large synthetic tree and a
   timing number.

---

## F-09 — `doctor` and `diagnose` inspect the terminal, not the target

**Severity:** medium

**Evidence:**

- FR-6 checks "focused-window data available" and per-app gates:
  `docs/PRD.md:139-143`.
- FR-30 lists elements "for the focused window":
  `docs/PRD.md:238-241`; IPC `diagnose` op:
  `docs/ARCHITECTURE.md:393`, 400-402.

**Problem:** A user runs `doctor` in a terminal. The focused window
is that terminal. The per-app diagnosis and the rule-writing listing
show the terminal's tree, not the app the user cares about.

**Failure scenario:** A user's Electron app gives no labels. The user
runs `hints-golang-wayland doctor`. It reports the terminal's
toolkit and gates. The Electron flag problem is not shown.

**Recommendation:** In FR-6 and FR-30, add a target selector:
`--con-id`, `--app-id`, or `--delay N` (then read Sway focus). Keep
output on the terminal only.

---

## F-10 — Unmeasurable criteria, no time boxes, no CI path, thin bindings

**Severity:** medium

**Evidence:**

- G-2 "feel instant" has no number: `docs/PRD.md:28-29`.
- "Each spike is time-boxed" (`docs/ARCHITECTURE.md:491`) and
  ADR-0005 lines 35-36 say time boxes live in ARCHITECTURE. No
  duration exists in any document or ledger issue. (Verified.)
- The blocking gates need a live Sway session
  (`docs/ARCHITECTURE.md:573-577`). No CI method is named.
- Max label count and deadline defaults are open
  (`docs/PRD.md:360`; `docs/ARCHITECTURE.md:287-289`).
- Spike A first candidate `vcaesar/go-wayland`: 0 stars, last push
  2026-10-22. Second, `Nomadcxx/sysc-wayland`: 3 stars, last push
  2026-11-26. Verified: GitHub API at 15:53 CET.

**Problem:** A gate without a number cannot fail. A spike without a
time box cannot hit its kill criterion. The core safety gate (one
click per label, zero per cancel) cannot run on every change.

**Recommendation:**

1. PRD: add numbers. Example targets (maintainer to set): trigger to
   labels p95 under 150 ms for the synthetic app; snapshot deadline
   1.5 s; default cap 500.
2. ARCHITECTURE "Spike plan": add a time box per spike in days.
3. Add a headless gate: Sway with the headless backend, a private
   session bus and a11y bus, the synthetic app, and a test client
   that logs clicks. Virtual pointer and layer shell work on a
   headless output (likely; check in Spike A).
4. Spike A: add "hand-written wire code for the 9 needed protocols"
   as an option. The needed set is small. Both candidates are thin
   and become owned code anyway (ADR-0005 lines 27-28).

---

## F-11 — IPC socket trust and log content are under-specified

**Severity:** low

**Evidence:**

- Trust rests on 0600 in a 0700 runtime dir:
  `docs/ARCHITECTURE.md:388-389`, 646.
- `diagnose` returns element names over the socket:
  `docs/ARCHITECTURE.md:400-402`.
- Logs carry `app_id` per run in the journal:
  `docs/ARCHITECTURE.md:415-419`, 439.
- Result `error` has no exit code; "window gone" cancel maps to
  exit 2 "Cancelled by user": `docs/ARCHITECTURE.md:366-376`,
  396-397, 420.

**Problem:** Any same-user process can call `diagnose` and read
element names of the focused window. An unsandboxed process can read
AT-SPI directly anyway, so the gain is small. A sandbox that is given
`xdg-run` access would gain a read path that Flatpak's a11y filter
denies it. The journal keeps a timed history of which apps the user
clicked in. No peer check is named.

**Recommendation:** Check `SO_PEERCRED` uid. Remove `diagnose` from
the socket; run it in the CLI process. Refuse to start if
`$XDG_RUNTIME_DIR` is unset or not 0700. Make `app_id` in logs
opt-in, or state the history in P-6. Add exit codes for `error` and
for "cancelled by system" (window gone, focus loss).

---

## F-12 — Labwc restricted-mode origin claim is wrong for maximized windows

**Severity:** low

**Evidence:** `docs/ARCHITECTURE.md:481-483` ("origin equals the
output origin"); README lines 43-44; ADR-0003 lines 29-31; ledger
`c51.4` names "panel offsets" as unknown.

**Problem:** A maximized window fills the usable area, not the
output. Panels with exclusive zones and a server-side title bar move
its content origin (likely). Only fullscreen matches the output
origin.

**Recommendation:** Restrict Spike D to fullscreen first. For
maximized windows, learn the usable area with a probe layer surface
(zone 0, all anchors) and treat the title bar as unknown until
measured. Correct the ARCHITECTURE sentence.

---

## F-13 — One-frame press and release is not proven per toolkit

**Severity:** low

**Evidence:** FR-27 "one frame" (`docs/PRD.md:227-229`); S-4
(`docs/PRD.md:269-270`); virtual-pointer `frame` = "events that
logically belong together" (verified: XML lines 82-86). Spike C
measures position only (`docs/ARCHITECTURE.md:527-529`).

**Problem:** Motion, enter, press, and release reach the client in
one `wl_pointer.frame`. Some clients may treat this differently from
a human click (hover-before-press logic in web content). This is
unverified. The safe failure is zero clicks, not two.

**Recommendation:** Spike C must also count activations per toolkit
(GTK3, GTK4, Qt, Chromium, Firefox). Allow, as a measured option:
motion + frame, then press + release + frame. S-4 still holds: no
repeat after a press.

---

## Contradictions between documents

| ID | Side A | Side B | Note |
|---|---|---|---|
| C-1 | `docs/PRD.md:232-234` FR-29 re-reads origin; `docs/ARCHITECTURE.md:88-91`; `docs/RESEARCH.md:482-486` | `docs/adr/0003-sway-first-labwc-limited.md:73-74` "No re-check is promised in v1" | ADR wins by the index rule (`docs/ARCHITECTURE.md:652-653`), so the weaker rule wins |
| C-2 | `docs/adr/0004-overlay-keyboard-and-virtual-pointer-click.md:81-82` "Accepted v1 risk, stated in PRD" | `docs/PRD.md:247-260` has no such statement; line 254 says cancel | Reference to a missing statement |
| C-3 | `docs/adr/0002-atspi-only-element-source.md:31-33` "drop rectangles outside the window" | `docs/PRD.md:158-163` FR-11 clamp and centre test; `docs/ARCHITECTURE.md:159-163`; `docs/RESEARCH.md:460-463` | ADR text deletes valid GTK4 corner items |
| C-4 | `docs/adr/0005-go-wayland-stack-spikes.md:77-78` "per-toolkit unit flag in config" | `docs/ARCHITECTURE.md:260-264` "never as a user knob"; `docs/ARCHITECTURE.md:248-250` | Config knob vs code fact |
| C-5 | `docs/adr/0003-sway-first-labwc-limited.md:53-55` PID, then `app_id` and title; says ARCHITECTURE names the ambiguity | `docs/PRD.md:148-151`, `docs/ARCHITECTURE.md:67-77` PID only; ARCHITECTURE has no ambiguity text (only `docs/RESEARCH.md:522-524`) | Matching rule differs |
| C-6 | `docs/adr/0001-go-single-binary-cli.md:73-74` "Daemon keeps the last good config" | `docs/PRD.md:260`, `docs/ARCHITECTURE.md:62-64` refuse the run | Does a run use the last good config or not? |
| C-7 | `docs/ARCHITECTURE.md:126-129` identical per-element rules in both paths | `docs/ARCHITECTURE.md:164-167` walk-only parent pruning | See F-08 |
| C-8 | `docs/ARCHITECTURE.md:491`, ADR-0005 lines 35-36 "time boxes live in ARCHITECTURE" | No time box in ARCHITECTURE or ledger | See F-10 |
| C-9 | `docs/adr/0004-overlay-keyboard-and-virtual-pointer-click.md:83-84` refuse multiple exclusive surfaces | `docs/PRD.md:196-199`, `docs/ARCHITECTURE.md:191-193` one exclusive surface per output | See F-04 |
| C-10 | `docs/ARCHITECTURE.md:642`, ADR-0001 lines 82-84 omit `git pull` from `.envrc`; `docs/ARCHITECTURE.md:612-614` `.envrc` only in the code phase | Staged `.envrc` line 1 is `git pull --ff-only` (git index, not committed) | Operator decision (2026-12-08): keep `git pull --ff-only` in `.envrc`. The `.envrc` is correct. The omit text in ARCHITECTURE and ADR-0001 is stale |
| C-11 | Ledger epic `hints-golang-wayland-c51` (`docs/beads-issues.jsonl:4`) "XWayland and popup extents. Each maps to a spike child" | No spike child covers XWayland; `docs/PRD.md:45` puts XWayland out of scope | Orphan unknown |
| C-12 | Coordinate test matrix `docs/ARCHITECTURE.md:266-270` (rotated output, popup, bars, empty workspace) | `docs/PRD.md:323-331` and ADR-0005 lines 59-61 list fewer cases | Breaks "one authority per fact" (`docs/ARCHITECTURE.md:587`) |
| C-13 | Spike verdict goes to ADR-0005 (ledger `c51.2`, `c51.3`; ADR-0005 lines 40-42) | Spike E table goes to a RESEARCH addendum (ledger `c51.5`) | Minor; name one home |

## Claims checked and found sound

- **Sway content origin = `rect` + `window_rect` offset.** Verified.
  IPC moves `rect.y` below the title bar (times the sibling count in
  stacked layouts), and sets `window_rect.y = 0` when a title bar
  exists. So borders and title bars count once. Sway IPC JSON lines
  596-604 and 810-824; man lines 337-345. (The F-05 limits still
  apply.)
- **Screen extents are useless on Wayland.** Verified for GTK4:
  SCREEN returns 0,0. GTK4 utils lines 576-581. FR-16 is right.
- **Extents are per-call, not cached.** Consistent with GTK4: the
  Cache carries no extents; `GetExtents` computes live. GTK4
  component lines 140-151.
- **Layer-shell exclusive gives the keyboard to the topmost
  exclusive surface in top/overlay.** Verified, XML lines 230-236.
- **Overlay layer, not top.** Sound: Sway scans overlay before top
  (layer_shell lines 104-126).
- **`motion_absolute` is normalized against declared extents.**
  Verified, XML lines 50-62 (the layout-box offset is F-03).
- **Sway exposes `pid`, `visible`, `shell`, `app_id`.** Verified,
  man lines 392-402.
- **Event listeners must register.** GTK4 emits window events only
  with listeners. Verified, GTK4 context lines 1029-1034. The design
  registers (`docs/ARCHITECTURE.md:55`).
- **`rajveermalviya/go-wayland` is archived.** Verified, GitHub API.
- **Flatpak isolates the a11y bus with a proxy.** Verified; this
  supports the "no Flatpak promise" line, and adds the PID gap (F-02).
- **GTK3 reports `G_MININT` for off-screen widgets.** Verified, GTK3
  lines 586-591. The centre-outside rule drops them. Do the clamp
  math in 64-bit to avoid overflow.
- **Serialization (S-5), no queue, refuse when busy.** Sound.
- **Snapshot once; no background cache.** Sound and matches upstream
  history (`docs/RESEARCH.md:174-177`).
- **No virtual keyboard, no uinput.** Sound for v1.
- **Shortcuts inhibitor is available on Sway for any focused
  surface.** Verified, input-manager lines 280-330. This makes the
  F-01 fix cheap.

## Open questions for the maintainer

1. Menus and popovers: if grab-first snapshot (F-01) closes them, do
   you accept "no menu hinting in v1"?
2. Which method gives the AT-SPI-side PID? Do you accept a frame-size
   check as a second identity key (F-02)?
3. What is the latency budget? Does a one-shot process meet it, so the
   daemon can wait (F-06, F-10)?
4. What are the time boxes for spikes A to E?
5. Do you support two Sway sessions for one user (nested Sway for
   tests)?
6. Does Chromium or Electron report WINDOW extents from the CSD shadow
   corner or from the window geometry? (Unverified; Spike E.)
7. GTK4 can select an AccessKit backend (`GTK_A11Y`, GTK4 atcontext
   lines 701-704). Does that backend provide the Cache interface?
   (Unverified.)
8. Qt needs `ScreenReaderEnabled`. Do you accept the side effects of
   that flag on other apps, session-wide? (Unverified scope.)
9. Should straddling windows be in v1, or should v1 label only one
   output (F-04)?

## Resolution (2026-12-08)

Documents amended in place on 2026-12-08, under operator
authorization. ADRs keep status `proposed` and carry an
"Amendments" entry. "Fixed" means fixed in the design
documents. No code exists. "Open live check" means the
design rule is written, but a claim under it still needs
a live test. This table shows the final state after
repair round 1 (rows R-1 to R-7 below). Every number in
the documents is a v1 target, accepted by the operator
on 2026-12-08, to be measured by a spike, not a fact.

| ID | Status | Where fixed |
|---|---|---|
| F-01 | fixed in design; open live checks (Sway events of the grab; inhibitor on a headless output; reactivation signal and hit test per toolkit, spike B) | ADR-0004 Decision, Failure modes; ARCHITECTURE "Runtime sequence", "Pre-click re-check"; PRD FR-29, FR-32, FR-33, FR-35, S-7 to S-9, residual risks; ADR-0002 re-check call; ADR-0003 Failure modes |
| F-02 | fixed in design; open live check (PID method and Flatpak proxy PID on the accessibility bus, spike B) | ADR-0002 Decision (ACTIVE no longer orders candidates, R-2); ADR-0003 Decision, Required practices; ARCHITECTURE "Runtime sequence" step 7, "AT-SPI access"; PRD FR-8, failure table |
| F-03 | fixed in design after repair R-1; open live check (landing check with a runtime `map_to_output` rule, spike C) | ADR-0004 Decision (landing check); ADR-0005 Decision; ARCHITECTURE "Runtime sequence" step 12, "Coordinate transform" step 6, spike C; PRD FR-27, FR-34 |
| F-04 | fixed in design; open live check (300 ms keyboard target, spike A) | ADR-0004 Decision, Rejected alternatives; ARCHITECTURE "Wayland protocols"; PRD FR-20, FR-22, FR-33 |
| F-05 | partly fixed: the design no longer guesses or claims to prove the origin (R-3), but no toolkit has a measured offset yet; open live check (spike E, including backdrop vs active) | ADR-0005 Decision (frame offset table, frame size check); ADR-0002 Decision; ARCHITECTURE "AT-SPI access" frame offset table, "Coordinate transform" step 3, pending state, spike E; PRD FR-16 |
| F-06 | fixed in design (daemon kept, per operator); open live check (lifecycle gate) | ADR-0001 Decision, Failure modes; ARCHITECTURE "Runtime sequence" steps 1-3, "Daemon IPC", "Build and packaging"; PRD FR-3, FR-5, FR-6; README setup warning |
| F-07 | fixed | ADR-0004 Decision; ARCHITECTURE "Keyboard decoding", fast gate; PRD FR-25, FR-26 |
| F-08 | fixed in design; open live check (GTK4 large-tree timing, spike B) | ADR-0002 Decision; ARCHITECTURE "AT-SPI access" query plan, spike B; PRD FR-9, FR-15 |
| F-09 | fixed | ADR-0001 Decision; ARCHITECTURE "CLI contract"; PRD FR-6, FR-30; README security note |
| F-10 | fixed in design (numbers are v1 targets accepted by the operator, each measured by a named spike); open live check (headless gate feasibility, spike A) | PRD G-2, acceptance, v1 target table; ARCHITECTURE "Spike plan" time boxes, "Test strategy and gates"; ADR-0005 binding option 3 |
| F-11 | fixed | ADR-0001 Decision, exit codes; ARCHITECTURE "Daemon IPC", "Logging"; PRD FR-31, P-7 |
| F-12 | moved to another project (TBD) — operator decision 2026-12-08; Labwc restricted mode and spike D are TBD — owned by another project; v1 keeps the unsupported error on Labwc; the fullscreen and maximized facts stay as handover notes | ADR-0003 Decision, Amendments; ADR-0005 Decision, Amendments; ARCHITECTURE "Labwc position", "Spike plan"; PRD Labwc position, scope table, acceptance; README scope note |
| F-13 | fixed in design; open live check (activation count per toolkit, spike C) | ADR-0004 Decision; ARCHITECTURE spike C; PRD FR-27, S-4, open decision 7 |
| C-1 | fixed | ADR-0003 Failure modes; PRD FR-29; ARCHITECTURE "Pre-click re-check"; RESEARCH edge cases |
| C-2 | fixed | ADR-0004 Failure modes; PRD residual risk |
| C-3 | fixed | ADR-0002 Decision (hygiene) |
| C-4 | fixed | ADR-0005 Failure modes, Rejected alternatives |
| C-5 | fixed | ADR-0002, ADR-0003, PRD FR-8, ARCHITECTURE step 7, RESEARCH risk 4 |
| C-6 | fixed (refuse the run; no last-good config) | ADR-0001 Decision, Failure modes |
| C-7 | fixed | ARCHITECTURE "AT-SPI access" query plan item 5 |
| C-8 | fixed | ARCHITECTURE "Spike plan" time-box table |
| C-9 | fixed | ADR-0004 Decision, Failure modes; PRD FR-20 |
| C-10 | fixed (`.envrc` keeps `git pull --ff-only`) | ADR-0001 Exceptions; ARCHITECTURE deviations table, package layout; RESEARCH global ADR tensions |
| C-11 | partly fixed: documents state XWayland out of scope and rejected by the `shell` check; the Beads epic text still needs the ledger change | ADR-0003 Decision; PRD failure table; Beads `hints-golang-wayland-c51` (not edited here) |
| C-12 | fixed | ARCHITECTURE "Coordinate transform" test matrix (one authority); PRD acceptance; ADR-0005 Required practices |
| C-13 | fixed | ADR-0005 Decision; ARCHITECTURE "Spike plan"; RESEARCH "Spike results" |
| R-1 | fixed in design; open live check (spike C with a runtime `map_to_output` rule) | Landing check on every run: ADR-0004 Decision; ADR-0005 Decision (`wl_pointer` in option 3); ADR-0003 Required practices (`get_config` is a `doctor` hint only); ARCHITECTURE "Runtime sequence" steps 5 and 12, "Wayland protocols", "Coordinate transform" forbidden shortcuts, spike C; PRD FR-34 |
| R-2 | fixed in design; open live checks (reactivation signal per toolkit, spike B; backdrop vs active geometry, spike E) | RESEARCH correction with source lines; ADR-0002 and ADR-0004 (ACTIVE dropped from ordering; wait for reactivation before the re-check); ARCHITECTURE steps 6, 7, 14; PRD non-goals (menu and popover hinting), FR-8, FR-29 |
| R-3 | fixed in design; open live check (spike E fills the table) | ADR-0005 Decision (frame offset only from a spike E table; size check is sanity only; symmetric-margin rule deleted); ADR-0002; ARCHITECTURE "AT-SPI access", "Coordinate transform" step 3; PRD FR-16; ADR-0001 exit 5 |
| R-4 | fixed in design; open live check (hit-test support per toolkit, spike B); residual risk for toolkits without it | ADR-0004 re-check; ADR-0002 re-check call; ARCHITECTURE "Pre-click re-check", "AT-SPI access", spike B, headless gate; PRD FR-29, failure table, residual risks |
| R-5 | partly fixed: stated as residual risk; v1 cannot detect another client's constraint (likely no public source); open live check (spike C pointer-lock page) | ADR-0004 Consequences; ARCHITECTURE "Pre-click re-check" residual risks, spike C; PRD residual risks; RESEARCH risk 12 |
| R-6 | fixed in design; open live check (integration gate) | ADR-0004 Decision (cancel on `inactive`, 30 s run deadline, pointer button cancels, escape binding); ADR-0003 and ARCHITECTURE `doctor`; README escape binding; PRD FR-35, S-9 |
| R-7 | fixed | RESEARCH video note (Cache first); README "likely" label; ADR-0004 and ARCHITECTURE release focus event now verified; Discord claim labelled unverified; PRD FR-32 to FR-35 moved to "Run safety" after FR-31 |

Open questions: Q1 accepted (no menu or popover hinting
in v1; the grab closes the target's popups). Q2 answered
(`GetConnectionUnixProcessID`; frame size accepted as a
sanity check only). Q3 and Q4 answered with v1 targets
accepted by the operator. Q5 by design
(socket and lock per Wayland display), untested. Q6, Q7,
and Q8 stay open. Q9 answered: one output in v1.
