# ADR-0003: Sway first, Labwc limited

Status: `proposed`

## Context

Locked project call: Sway is mandatory.
Labwc work belongs to another project (operator
decision 2026-12-08). Both are wlroots compositors.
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
- Labwc restricted mode and spike D: TBD — owned by
  another project. This project builds no Labwc adapter,
  runs no Labwc spike, and has no Labwc gate.
- v1 on Labwc, and on any compositor without the Sway
  IPC socket: the adapter probe finds no Sway IPC, and
  the tool exits with one clear unsupported error
  (exit 5). It never guesses an origin.
- Handover notes for the other project (facts, not v1
  work): only a fullscreen window has its origin at the
  output origin. A maximized window fills the usable
  area, not the output; panels and a server-side title
  bar move its content origin (likely, review F-12). A
  probe layer surface (zone 0, all anchors) can give the
  usable area size. Any Labwc mode needs a pre-click
  re-check of equal strength (ADR-0004), for example
  from foreign-toplevel state.
- Foreign-toplevel data (title, `app_id`, activated
  state) may support window matching. It never replaces
  a geometry source, because it carries none.

## Consequences

- Sway users get correct hints for tiled, floating, and
  multi-output windows, as far as AT-SPI data is sound.
- Labwc users get the unsupported error in v1. That is
  honest and testable. Wrong clicks are worse than no
  clicks.
- Labwc support, its acceptance criteria, and its spike
  are TBD — owned by another project. That project uses
  the adapter seam. A future Labwc geometry source (new
  protocol, new compositor feature) needs no core
  rewrite.
- XWayland windows get a clear unsupported error.

## Required practices

- This project makes no Labwc support claim in code,
  docs, or release notes.
- Window matching follows ADR-0002: PID, frame size,
  and in-memory name, all together. More than one
  passing frame refuses the run. `../ARCHITECTURE.md`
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
- No Sway IPC socket (for example on Labwc): unsupported
  error, no overlay.

## Exceptions and deviations

- None for Sway. Labwc: TBD — owned by another project.

## Verification

- Sway integration gate is blocking. A unit test checks
  that a compositor without Sway IPC gives the
  unsupported error. Labwc gate: TBD — owned by another
  project. See `../ARCHITECTURE.md`.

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

## Related

- `../PRD.md` scope table, `../RESEARCH.md` protocol
  matrix and coordinate risks.
