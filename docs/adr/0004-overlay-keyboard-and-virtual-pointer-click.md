# ADR-0004: Overlay, keyboard, and virtual-pointer click

Status: `proposed`

## Context

Left-click only in v1. The tool must
show labels, capture keys, and click once. Both target
compositors support wlr-layer-shell and the wlroots
virtual-pointer protocol. Virtual-keyboard input has a
proven keymap-corruption bug class across compositors,
and v1 needs no synthetic keystrokes. Evidence:
`../RESEARCH.md`.

Sway runs its key bindings while a layer surface holds
the keyboard. Only an active shortcuts inhibitor stops
them (verified, review F-01). So the user can switch
workspace under the overlay. The labels then stay drawn
over a window that is no longer visible.

The grab also deactivates the target app and closes its
popups. Sway `seat_set_focus_layer` calls
`seat_set_focus_surface(..., true)`, which calls
`seat_send_unfocus`, which calls `view_close_popups` and
`view_set_activated(false)` (verified, repair review,
Sway `seat.c` master 2026-12-08). On release, Sway
focuses and activates the view again (verified, same
source).

A Sway pointer-map rule can re-base the virtual pointer
onto one output. `get_config` cannot see rules from
included files or from runtime `swaymsg input` commands
(verified, repair review, Sway `ipc-server.c` and
`config.c`). Sway applies lock and confine pointer
constraints to virtual-pointer motion too (verified,
repair review, Sway `cursor.c`).

## Decision

- Never click a wrong place. Any doubt cancels.
- Overlay: native Wayland client. Exactly one
  wlr-layer-shell surface per run, on the target output.
  The target output is the output that holds the centre
  of the target window content box. Overlay layer,
  exclusive keyboard interactivity, stable namespace
  `hints-golang-wayland`.
- The surface anchors all four edges and sets exclusive
  zone -1. Bars then cannot move it (verified: zone 0
  places the surface inside the usable area, review
  F-04). On each `configure`, the size must equal the
  output logical size. Else cancel.
- Elements whose centre lies on another output are
  dropped and counted in the log. v1 does not label
  across outputs.
- Keyboard acquisition: after the map, wait for
  `wl_keyboard.enter` on our surface. Deadline 300 ms
  (v1 target). Spike A measured map to first enter at
  100-156 µs and first commit to enter at 4.1-6.6 ms on
  headless Sway. No enter means cancel with the named
  error `keyboard_not_acquired`. The grab signal is
  `wl_keyboard.enter` on the overlay, together with
  binding suppression by the inhibitor.
- Shortcuts inhibitor: request
  `zwp_keyboard_shortcuts_inhibit_manager_v1` for the
  overlay surface before its first commit. Sway sends
  the `active` event when the inhibitor is created,
  before the surface commits (spike A: about 6 ms before
  the first map). So `active` is not a grab signal, and
  the run uses no `active` timing. State rule, checked at
  `wl_keyboard.enter`: the inhibitor has sent `active`
  and no later `inactive`. Else cancel with the named
  error `shortcuts_not_inhibited`. Whether Sway withholds
  `active` when the seat disables inhibitors is
  unverified. Binding suppression itself is proven by
  spike A on headless Sway: a bound F9 fired before the
  grab, a bound F10 did not fire during the grab, and a
  bound F11 fired after release, in all three setups.
- An `inactive` event after `wl_keyboard.enter` cancels
  at once. This rule stays sound: `inactive` means Sway
  no longer suppresses bindings, so the target can
  change under the overlay. Sway honors the inhibitor
  for any focused surface by default (verified, review
  F-01). Bindings marked `--inhibited` still run. The
  Sway event watch covers them.
- Escape: while the inhibitor is active, every Sway
  binding not marked `--inhibited` stops (verified,
  repair review, Sway `keyboard.c`). Esc in the overlay
  cancels. As a second escape, the README setup and
  `doctor` name this user binding:
  `bindsym --inhibited $mod+Escape seat - shortcuts_inhibitor deactivate`.
  It makes the inhibitor `inactive` (likely; not tested
  in spike A), so the run cancels.
- Run deadline: a run that is still open 30 s after the
  grab cancels with the named error `run_timeout` (v1
  target; the integration tests measure it).
- Pointer input: the overlay takes pointer input on its
  output. A pointer button on the overlay cancels the
  run. It is never forwarded.
- Focus loss means `wl_keyboard.leave` from our surface.
  It cancels.
- Order is part of the decision:
  1. Create the inhibitor, then map the transparent
     overlay. Get `wl_keyboard.enter` and check the
     inhibitor state rule. Sway deactivates the target
     and closes its popups here (verified, see Context;
     spike A did not test it, because no other window
     existed in its headless run).
  2. Take the snapshot.
  3. Draw labels. Read keys.
  4. Landing check, with the overlay still mapped (rule
     below).
  5. Destroy the overlay. Wait for one `wl_display.sync`
     round trip.
  6. Wait until the target frame is active again: its
     AT-SPI `window:activate` event or its ACTIVE state,
     deadline 300 ms (v1 target). None means cancel.
     Toolkit support is unverified; spike B did not do
     this check, so it stays open.
  7. Re-check the target (below).
  8. Click: send the same `motion_absolute` and `frame`
     again, then press, release, `frame`.
  The click never lands on the overlay surface.
- Menus and popovers: Sway closes the target's popups at
  step 1. They are absent from the snapshot. Menu and
  popover hinting is a known v1 limit for all apps.
- Landing check, at step 4: send `motion_absolute` and
  `frame` for the click point, with the values of the
  click (below). Our surface must get `wl_pointer.enter`
  or `wl_pointer.motion` at the expected output-local
  point, within 1 logical pixel, inside 100 ms (v1
  target; spike C measures it). Else cancel with the
  named error `landing_mismatch`, no click. This catches
  a pointer-map rule of any source, including included
  files and runtime commands. It runs on every run.
  Spike A: 9 of 9 points landed within 1 logical pixel
  on headless Sway, including off-centre points and a
  second output at (1920,0) (scales 1.0 and 1.5). The
  landing latency was not measured. Spike A proves the
  motion is sent and reaches the overlay; that an app
  receives the click is not proven (spike C).
- Sway event watch: for the whole run, the daemon
  subscribes to Sway IPC `window`, `workspace`, and
  `output` events on a second IPC connection. Any
  `workspace` or `output` event cancels the run at once.
  Any `window` event cancels, except a `title` or `mark`
  change, and a `focus` change onto the target node
  itself. The overlay release causes that focus event
  (verified, repair review, Sway `seat.c`).
- Pre-click re-check, at step 7. All must hold, else
  cancel with no click:
  - Sway: same `con_id`; same content box, origin and
    size; `visible` true; same workspace, and that
    workspace is visible on its output; same output set,
    positions, and scales; Sway focus on the target node.
  - AT-SPI: the chosen element is still SHOWING and
    SENSITIVE. Its fresh window-relative rectangle equals
    the snapshot rectangle within 1 logical pixel (v1
    target; spike C confirms it).
  - AT-SPI hit test: `Component.GetAccessibleAtPoint`
    at the click point (WINDOW coordinates), from the
    frame down, must reach the chosen element or one of
    its descendants. This catches an in-window modal,
    banner, or toast over the target. Spike B: the hit
    test works on GTK3 and GTK4 widget-factory; Qt,
    Chromium, and Firefox not measured; the modal or
    banner case not tested. For a toolkit without it, the
    gap is a stated residual risk for that toolkit.
  - No cancelling Sway event arrived during the run.
  Any error or timeout in the re-check cancels.
- Labels: equal length in one run. Alphabet puts home-row
  keys first. Length comes from element count. Each
  keystroke narrows by prefix and repaints. Typed prefix
  letters use a second color. Esc cancels. Backspace
  removes one typed letter. Overlapping labels use
  layers with a cycle key; if schedule forces a cut,
  layers are the named fast-follow, and this ADR is
  updated in that change.
- Label text renders from an embedded font with
  `golang.org/x/image/font` into shared-memory buffers.
  No Cairo, no Pango, no fontconfig at runtime.
- Keyboard: decode by physical keycode through the
  compositor xkb keymap. Use the active group (from
  `wl_keyboard.modifiers`) first. Use the other groups,
  in group order, only when the active group gives no
  Latin a–z letter for that key. Never match only the
  active-layout character. A non-Latin active layout must
  still work. Ignore key events while Ctrl, Alt, or
  Super is held.
- Click: one unbound virtual pointer from
  `zwlr_virtual_pointer_manager_v1` (no output argument).
  Before the landing check, read the layout box fresh
  from Sway outputs: the bounding box of all active
  outputs, in logical pixels. Send `motion_absolute` with
  `x = (gx - box.x) * 120` and `x_extent = box.width * 120`,
  and the same for y. The factor 120 keeps sub-pixel
  precision. A point outside the box cancels. The
  re-check confirms the output set is unchanged, so the
  click at step 8 uses the same values.
- Click sequence, two frames: `motion_absolute`, `frame`;
  then `BTN_LEFT` press, `BTN_LEFT` release, `frame`.
  This is the safer form for clients that need hover
  before press (unverified per toolkit). Spike C counts
  activations per toolkit. A one-frame form is allowed
  only if spike C shows the two-frame form fails.
- `get_config` is read only as a `doctor` hint for
  pointer-map rules. It never decides a run.
- One user choice gives at most one click.

## Consequences

- No `input` group, no udev rule, no kernel module.
- No synthetic keyboard device exists to corrupt.
- The target app loses keyboard focus and is
  deactivated during the run. Its popups close before
  the snapshot. This is a named test case.
- A workspace switch, a window change, or an output
  change during the run cancels it. The user must
  trigger again.
- Labels show on one output only. A window that
  straddles outputs gets labels only on its main output.
- While the overlay is open, Sway bindings not marked
  `--inhibited` do not work. Esc, the run deadline, and
  the escape binding end that state.
- The cursor moves to the target before the overlay
  closes (landing check). That is visible and harmless.
- Residual risks, stated in `../PRD.md`:
  - A surface that maps over the target between the
    last check and the click is not detectable. A
    notification layer surface is one example.
  - Pointer constraints: Sway clears a constraint while
    the overlay has focus and applies it again when the
    target gets focus back (verified, repair review, Sway
    `seat.c` and `cursor.c`). The landing check runs
    before that. If the target holds a lock or confine
    constraint, the press can land at the constrained
    cursor position. No public source tells a client
    that another client holds a constraint (likely), so
    v1 cannot refuse the run. Spike C measures the case.
  - In-window occlusion for toolkits without a working
    AT-SPI hit test.

## Required practices

- Real monotonic timestamps on pointer events.
- The `motion_absolute` values use the layout-box
  offset and extents above. One space, no silent
  re-basing. The overlay and the pointer use the same
  global logical chain (ADR-0005).
- No sleep and no extra D-Bus call between the end of
  the re-check and the click.
- Cancel paths send no button events. Ever.
- After a press, only the matching release may follow.
  A partial sequence is never repeated.

## Rejected alternatives

- uinput click: root-adjacent permissions, group rules,
  leaked-device failure class. Kept only as a fallback
  if spike C fails. Not in v1 by default.
- Virtual keyboard: not needed, proven bug class.
  Rejected for v1.
- AT-SPI `DoAction` as the click: it is not a pointer
  click and has no press and release semantics.
  Rejected as the v1 click.
- `on_demand` keyboard interactivity: no grab promise.
  Rejected. Session-lock protocols: wrong lifecycle.
  Rejected.
- One exclusive surface per output: Sway gives the
  keyboard to the topmost exclusive surface of the last
  arranged output, so our own surfaces race for focus
  (verified, review F-04). Rejected.
- Exclusive zone 0: bars move the surface, and labels
  shift by the bar height. Rejected.
- Output-bound virtual pointer: Sway maps it to that
  output, so its extents leave the global chain
  (verified, review F-03). Rejected.
- Snapshot before the grab: menus close after the
  snapshot, and stale items get labels. Rejected.
- A re-check of the window origin only: hidden windows
  keep their `rect`, so a workspace switch passes it
  (verified, review F-01). Rejected.
- `get_config` as the pointer-map guard: blind to
  included files and runtime commands (verified, repair
  review R-1). Rejected as a guard; kept as a `doctor`
  hint.
- ACTIVE state to order window candidates: the grab
  deactivates the target (verified, repair review R-2).
  Rejected.

## Failure modes

- Overlay cannot get keyboard focus (no enter inside
  the deadline, for example a lock screen or another
  client's exclusive surface holds it): cancel, no
  click, named error, `doctor` finding.
- At `wl_keyboard.enter`, the inhibitor has not sent
  `active`, or has sent `inactive` after it: cancel, no
  click, named error, `doctor` finding. No timing of
  `active` is used.
- `configure` size differs from the output logical size:
  cancel, no click.
- Inhibitor becomes `inactive` mid-run (for example by
  the escape binding): cancel, no click.
- Run open longer than the run deadline: cancel, no
  click, `run_timeout`.
- Pointer button on the overlay: cancel, no click.
- Landing check: no pointer event on our surface, or an
  event at another point: cancel, no click,
  `landing_mismatch`, `doctor` finding.
- Target frame not active again inside the deadline
  after release: cancel, no click.
- Target or element changed, hit test reached another
  element, re-check failed, or a cancelling Sway event
  arrived: cancel, no click.
- The tool creates only one exclusive surface. A second
  run is refused by the run lock (ADR-0001).

## Exceptions and deviations

- None. If spike C fails, a uinput fallback needs a new
  ADR that supersedes the click part of this one.

## Verification

- Synthetic app click test on Sway, live and headless.
  Workspace switch, window close, and output change
  under the overlay each give zero clicks. Scaled and
  offset output matrix. Focus-loss menu case. Spike C
  activation count per toolkit. Spike C landing check
  with a `map_to_output` rule set at runtime: zero
  clicks. Spike C page with pointer lock active. An
  in-window modal over the target: zero clicks where the
  hit test works. See `../ARCHITECTURE.md`.

## Amendments

- 2026-12-08: amended in place after
  `../reviews/2026-12-08-adversarial-design-review.md`.
  Resolves F-01, F-03, F-04, F-07, F-13, C-2, C-9.
  Grab first, then snapshot. Full pre-click re-check and
  Sway event watch. Shortcuts inhibitor. One overlay
  surface with exclusive zone -1. Unbound pointer with
  the layout-box offset. Active group first in key
  decoding. Two-frame click. The accepted risk "element
  gone at click time" is deleted.
- 2026-12-08, repair round 1: resolves repair review
  items R-1, R-2, R-4, R-5, R-6, R-7 and completes F-03.
  Landing check on every run, with the overlay mapped.
  `get_config` is a `doctor` hint only. The grab
  deactivates the target and closes its popups
  (verified); wait for reactivation before the re-check.
  AT-SPI hit test in the re-check. Pointer-constraint
  residual risk. Cancel on inhibitor `inactive`, a 30 s
  run deadline, pointer button cancels, escape binding.
  The release focus event is verified. Numbers are v1
  targets, measured by spikes.
- 2026-12-08, Spike A and B results (operator
  authorization 2026-12-08; evidence
  `../spikes/spike-a-wayland.md`). Sway sends the
  inhibitor `active` event on creation, before the
  surface commits, so it is not a grab signal. The grab
  signal is `wl_keyboard.enter` plus binding
  suppression, which spike A proved headless (F9 before,
  F10 during, F11 after). The inhibitor rule is now a
  state check at `wl_keyboard.enter`, with no `active`
  timing. Cancel on `inactive` after enter stays.
  Measured: enter 100-156 µs after map; landing 9 of 9
  within 1 px, including a second output at (1920,0).
  Click reception stays open for spike C.

## Related

- `../PRD.md` safety rules, `../RESEARCH.md` sections
  on layer-shell, virtual pointer, and virtual keyboard.
