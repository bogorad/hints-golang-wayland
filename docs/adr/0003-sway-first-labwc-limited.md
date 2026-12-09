# ADR-0003: Sway first, Labwc limited

Status: `proposed`

## Context

Locked project call: Sway is mandatory.
Labwc has a restricted mode in this project (operator
decision 2026-12-09). Both are wlroots compositors.
One asymmetry decides the support matrix. AT-SPI screen
coordinates are invalid on Wayland: the window origin
is reported as 0,0. Only window-relative extents are
sound. A global point needs the window origin from the
compositor. Sway gives it. Labwc gives no public window
geometry or PID source. Evidence: `../RESEARCH.md`.

## Decision

- All compositor data goes through one adapter interface:
  focused window identity (`con_id`), content box origin
  and size, `visible`, workspace and its visibility,
  shell type, focused PID, `app_id`, window name, output
  list with logical positions and scales, and a change
  event stream for one run.
- The first and only full v1 implementation is Sway.
  It speaks to the Sway IPC socket (`$SWAYSOCK`)
  directly: `get_tree`, `get_outputs`, `get_workspaces`
  on one query connection. A second connection per run
  subscribes to `window`, `workspace`, and `output`
  events (ADR-0004). No `swaymsg` or `jq` subprocesses.
- The Sway adapter accepts only nodes with
  `shell` = `xdg_shell`. Any other value (for example
  `xwayland`) fails cleanly with an unsupported error.
- The core never imports Sway IPC types. Sway is never
  hard-coded into the hint engine. The adapter interface
  stays compositor-neutral, so another project can add
  a Labwc adapter without core changes.
- Mode choice: `$SWAYSOCK` set means the Sway path, as
  before. Else `LABWC_PID` non-empty, or
  `XDG_CURRENT_DESKTOP` containing `labwc`, means labwc
  mode. Else the tool exits with one clear unsupported
  error (exit 2). It never guesses an origin. The code
  never used exit 5.
- Labwc restricted mode reads the activated window with
  the wlroots foreign-toplevel protocol
  (`internal/toplevel`). It runs only when that window
  is maximized or fullscreen on exactly one output.
  Any other state is refused.
- Labwc has no window PID. The window match uses the
  title. The title must be unique among the compositor
  windows. If another window has the same title, the
  run refuses ("two windows have the same title; close
  one or rename it"). On the AT-SPI bus the source takes
  the frames whose name equals the title. If more than
  one remains, it keeps the ACTIVE ones. Exactly one
  frame must remain. ACTIVE is a preference, not a need:
  Chromium on labwc never sets ACTIVE on its frame.
- The size proof: the frame size must be within 2 px of
  the output logical size. Else the run refuses. The
  origin is the output logical origin. The frame offset
  is 0. The size check proves that there is no title
  bar, shadow, or exclusive zone.
- The tool keeps the foreign-toplevel connection open
  for the whole run. Any event for the target window
  (title, `app_id`, state, output, closed), any new
  window, or any output change cancels the run. The same
  check runs right before the click (overlay
  `Options.BeforeClick`).
- Labwc has no keyboard-shortcuts-inhibit, so the
  inhibitor is optional. Labwc runs its own key bindings
  under the overlay, and reports focus changes only
  after the overlay ends. Therefore the overlay cancels
  on any new Ctrl, Alt, or Super press after it opens,
  and on any key press while one of those is held.
  Modifiers held when the overlay opens (for example
  Super from Super+I) are a baseline. This guard runs on
  Sway too.
- Limits: no click on windows that are not maximized or
  fullscreen. Labwc bindings still run under the
  overlay. The tool cancels, but labwc may still move or
  switch the window.
- Foreign-toplevel data (title, `app_id`, state, output)
  gives the window match and the watch. It carries no
  geometry. In labwc mode the geometry is the output
  logical box, proven by the size check.

## Consequences

- Sway users get correct hints for tiled, floating, and
  multi-output windows, as far as AT-SPI data is sound.
- Labwc users get hints for maximized and fullscreen
  windows. Other windows get a clear refusal. Wrong
  clicks are worse than no clicks.
- A compositor that is neither Sway nor labwc gets the
  unsupported error (exit 2).
- A future Labwc geometry source (new protocol, new
  compositor feature) could lift the maximized limit
  with no core rewrite.
- XWayland windows get a clear unsupported error.

## Required practices

- Labwc support claims say "maximized or fullscreen
  only" in code, docs, and release notes.
- On Sway, window matching follows ADR-0002: PID, frame
  size, and in-memory name, all together. More than one
  passing frame refuses the run. On labwc, the variant
  in ADR-0002 applies.
- `HINTS_DEBUG=1` writes per-frame match reasons to
  stderr. It never writes names or text. `../ARCHITECTURE.md`
  names this ambiguity rule.
- `doctor` warns when the main Sway config, read with
  `get_config`, has a rule that maps pointers
  (`map_to_output`, `map_to_region`). This is a hint
  only: `get_config` cannot see included files or
  runtime commands (verified, repair review R-1). The
  run guard is the landing check (ADR-0004), which
  cancels when the pointer does not land as expected.
- `doctor` also names the escape binding
  `bindsym --inhibited $mod+Escape seat - shortcuts_inhibitor deactivate`
  and says whether the main config has an `--inhibited`
  binding (hint only, same limit).

## Rejected alternatives

- Screen-coordinate AT-SPI extents on Labwc: proven
  invalid on Wayland. Rejected.
- Full-output overlay with a guessed origin: gives
  wrong clicks on floating windows. Rejected.
- xdg-desktop-portal RemoteDesktop or InputCapture:
  the wlroots portal does not implement them, and they
  give no window geometry. Rejected.
- Process-name compositor detection: fragile. Use the
  adapter probe instead. Rejected.

## Failure modes

- Sway IPC socket missing: clear error, no overlay.
- Focused window closes mid-run: the event watch
  cancels, no click.
- Window moves, resizes, or leaves the visible
  workspace between snapshot and click: the event watch
  or the pre-click re-check cancels, no click
  (ADR-0004). The re-check is mandatory in v1.
- Content box differs between the tree reads before and
  after the snapshot: cancel, no click.
- Focused node is not `xdg_shell`: unsupported error.
- Neither Sway nor labwc detected: unsupported error
  (exit 2), no overlay.
- Labwc: the window is not maximized or fullscreen on
  exactly one output: refusal, no overlay.
- Labwc: another window has the same title: refusal.
- Labwc: no frame, more than one frame, or a frame whose
  size is not within 2 px of the output size: refusal.
- Labwc: any foreign-toplevel event for the target, a
  new window, or an output change: cancel, no click.
- A new Ctrl, Alt, or Super press, or any key press
  while one is held: cancel, no click. Labwc may still
  act on that key.

## Exceptions and deviations

- None for Sway. Labwc: restricted mode only, as above.
  Labwc has no spike D and no non-maximized mode.

## Verification

- Sway integration gate is blocking. A unit test checks
  that a compositor that is neither Sway nor labwc gives
  the unsupported error. Labwc gate: unit tests for mode
  choice, refusals, and the modifier guard. Live proof
  on HPE (labwc 0.20.2, nested labwc room, Chromium in a
  container, private accessibility bus): 17 labels at
  the element centres (0 px in the dump, 1 px or less on
  screen); a typed label clicked the right button; Esc
  gave exit 1 with no click; not maximized, app not on
  the bus, and same title twice all refused; Alt+Tab,
  bare Super, and Super held with an arrow key under the
  overlay all cancelled with no click. See
  `../ARCHITECTURE.md`.

## Amendments

- 2026-12-08: amended in place after
  `../reviews/2026-12-08-adversarial-design-review.md`.
  Resolves F-01 (adapter data for the re-check and the
  event watch), F-02 (window match and `shell` check),
  F-03 (pointer map rule warning), F-12, C-1, C-5.
  "No re-check is promised in v1" is deleted. Labwc
  restricted mode starts with fullscreen only.
- 2026-12-08, repair round 1: resolves repair review
  items R-1 and R-6 for the adapter. A `get_config`
  pointer-map rule is a `doctor` hint only, never a run
  guard. `doctor` names the escape binding.
- 2026-12-08, Labwc scope moved to another project
  (operator decision and authorization 2026-12-08).
  Labwc restricted mode, spike D, and the Labwc gate are
  TBD — owned by another project. v1 keeps the clear
  unsupported error on Labwc and never guesses an
  origin. The compositor-neutral adapter seam stays.
  The fullscreen and maximized facts stay as handover
  notes. The title is unchanged.

- 2026-12-09, labwc mode merged into this project
  (operator decision and authorization 2026-12-09).
  The 2026-12-08 move of Labwc to another project is
  reversed. Labwc restricted mode is maximized or
  fullscreen only, with title uniqueness, a size proof,
  a foreign-toplevel watch, and a modifier guard. The
  unsupported error is exit 2, not exit 5. The title and
  the status line are unchanged.

## Related

- `../PRD.md` scope table, `../RESEARCH.md` protocol
  matrix and coordinate risks.
