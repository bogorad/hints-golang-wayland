# ADR-0002: AT-SPI is the only v1 element source

Status: `proposed`

## Context

Locked project call: version 1 uses accessibility only. No OpenCV. No screenshots. No OCR.
A later source named JEV replaces the vision role, later.
Evidence: `../RESEARCH.md`. Upstream hints tools show
two facts. AT-SPI gives clean semantic targets. Silent
vision fallback gives crowded, wrong targets and hides
setup faults.

GTK4 has no Collection interface. It has the Cache
(verified, review F-08). One process often owns many
windows, so a PID alone cannot name a window (review
F-02).

Spike B (`../spikes/spike-b-atspi.md`, headless
Sway, widget-factory apps only) showed that the Cache
cannot be the source of the element set. GTK3
`Cache.GetItems` omits objects the walk finds:
64 / 86 / 86 elements for Cache / Collection / walk at
2560x1600, a gap of 22. The GTK4 Cache is lazy: 2 items
cold, 277 only after a tree walk. GTK4 has no
Collection (verified again by spike B).

## Decision

- The element source interface returns rectangles only:
  window-relative rectangle, size, and diagnostic fields
  (name, role, toolkit) for debug output. No live
  accessible object crosses the interface.
- The source also returns the matched frame's own
  `GetExtents(WINDOW)` size, for the frame size check,
  and the frame offset from its per-toolkit table
  (ADR-0005). The table lives in the source code and
  holds only spike E data. An unknown toolkit or window
  state returns "unknown", and the run fails cleanly.
- Re-check call: the interface has one more call. It
  re-reads one chosen element by its index in the
  current run: SHOWING, SENSITIVE, a fresh
  window-relative rectangle, and a hit test.
  The hit test calls `Component.GetAccessibleAtPoint` at
  the click point (WINDOW coordinates), from the frame
  down, and passes only when it reaches the chosen
  element or one of its descendants. Spike B: works on
  GTK3 (3 of 3 points return the element) and GTK4 (2
  return a descendant, 1 the element), widget-factory
  only. Qt, Chromium, and Firefox: not measured. A
  modal or banner over the target: not tested. The
  source also reports
  whether the frame is active again after the overlay
  release (`window:activate` event or ACTIVE state).
  The source keeps the
  accessible references inside itself for the run and
  drops them at run end. No reference or token leaves
  the source.
- The only v1 implementation is AT-SPI over D-Bus.
  Client: `github.com/godbus/dbus/v5` plus a hand-rolled
  AT-SPI layer. No cgo to libatspi.
- Query order:
  1. Parallel tree walk first. It is the source of the
     element set. At most 16 calls in flight, 250 ms
     timeout per call.
  2. Collection where the toolkit has it. It may stand
     in for the walk only for a toolkit where spike data
     shows its set equals the walk set (GTK3: 86 = 86,
     spike data, one app).
  3. Cache only as a speed-up after the tree is known,
     for example to read role and states of objects the
     walk found. Never the only source. An object the
     walk finds and the Cache omits stays in the set.
  Every path applies the same per-element rules,
  including the ancestor SHOWING rule (a child of a
  non-SHOWING ancestor is dropped).
- Window match: all of these, never one alone:
  - The app's PID equals the Sway node PID. The source
    reads the PID with `GetConnectionUnixProcessID` on
    the accessibility bus, for the app's bus name.
  - The frame size check: the match rejects a frame
    whose `GetExtents(WINDOW)` size differs from the
    Sway content size plus the toolkit margin by more
    than 2 px on either axis. The margin table is keyed
    by toolkit major version and Sway border mode, and
    comes from spike data. Spike B values (spike data,
    one app, widget-factory): GTK3 40 x 40 with border
    `normal`, 52 x 52 with border `csd`; GTK4 0 x 0 for
    both. A toolkit or border mode not in the table
    fails cleanly. See ADR-0005.
  - The frame name equals the Sway `name`, compared in
    memory only, never logged. An empty frame name skips
    this test.
  More than one passing frame refuses the run.
  Labwc variant (no PID, ADR-0003): the title must be
  unique among the compositor windows. The source takes
  the frames whose name equals the title. If more than
  one remains, it keeps the ACTIVE ones. Exactly one
  must remain, and its size must be within 2 px of the
  output logical size. Else the run refuses. ACTIVE is a
  preference only: Chromium on labwc never sets it.
  AT-SPI `Name` is a D-Bus property, not a `GetName`
  method. The name test reads the property. On Sway, a
  unique name match must also pass the 60 px size check.
  The `window:activate` cache only orders the candidates.
  It never decides alone. The ACTIVE state is not used:
  the overlay grab deactivates the target before the
  match (verified, repair review R-2, Sway `seat.c`).
  Spike B: the PID path worked on GTK3 and GTK4, and
  every live run matched exactly one frame by PID, name,
  and size, with zero residual after the margin.
- Flatpak apps reach the accessibility bus through an
  `xdg-dbus-proxy` process (verified, review F-02). The
  bus PID is then the proxy PID (likely; spike B did not
  test it, because Flatpak was not available). Such a run
  fails cleanly with the named class `flatpak_proxy`.
  No Flatpak promise in v1.
- Default filter: states `SENSITIVE` and `SHOWING`.
  Container and static-text roles are excluded. The
  AT-SPI Action interface is not required in v1.
- Hygiene on every result: drop zero-area rectangles,
  clamp partly-outside rectangles to the window, drop a
  rectangle whose centre lies outside the window, remove
  exact duplicates, cap the label count, sort ties top
  to bottom and left to right. Clamp math is 64-bit.
- Empty result is a clean failure: no labels, no click,
  one structured log event, and a `doctor` finding that
  names the app, the toolkit, and the likely gate.
- Chromium and Electron: on an empty first pass, one
  bounded wake-up attempt (`GetAttributes` on the frame,
  poll at most about 1 second), then one retry. This step
  needs a live test before it is trusted.
- Per-app rules, keyed by `app_id`, may override the
  filter. Values are string names, never numbers.
- JEV later implements the same rectangles interface.
  V1 assumes nothing else about JEV.

## Consequences

- Apps with no accessible tree are dead zones in v1.
  This is accepted v1 scope.
- Setup faults are visible at once. The `doctor` command
  is a required part of v1, not an extra.
- Hand-rolled AT-SPI is real work. Budget for Qt Cache
  signature drift, defunct objects, and null references.
- Two windows of one app with equal size and equal name
  refuse the run. That is a safe failure.
- Flatpak apps fail cleanly in v1.

## Required practices

- Every D-Bus call has a timeout. One dead object never
  kills the full snapshot. The snapshot deadline is
  1.5 s (v1 target, `../PRD.md` FR-15). Spike B: met on
  widget-factory (cold walk 49 ms GTK3, 86.7 ms GTK4,
  single samples); large trees untested.
- All walk and `GetExtents` calls run through one
  limiter: at most 16 in flight, 250 ms per call. Spike
  B observed both limits held under a stopped app (86
  timeouts in 1504 ms on GTK3, 126 in 2004 ms on GTK4,
  peak 16), and a partial result with no hang when the
  app was killed mid-walk.
- Snapshot once per run. No background hint cache.
- Verbose diagnostic mode lists name, role, states, and
  toolkit. It must not dump full trees or element text
  by default. It runs in the CLI process only.

## Rejected alternatives

- Vision fallback: crowded wrong targets, hides setup
  faults, needs screenshots. Rejected.
- cgo libatspi: the C library can abort the process
  when the bus is unreachable. A D-Bus client can log
  and no-op instead. Rejected for v1.
- Action-interface filter: raises precision but drops
  clickable custom controls. Rejected for v1. A per-app
  opt-in may come later.
- PID-only window match with the activate cache as the
  fast path: picks the wrong window of a multi-window
  process (review F-02). Rejected.
- Collection as the primary query: absent on GTK4, and
  it cannot prune by ancestor state (review F-08).
  Rejected.
- Drop every rectangle that is partly outside the
  window: deletes valid GTK4 corner items. Rejected.
- Cache as the first or only query path: GTK3 Cache
  omits 22 of 86 walk elements, and the GTK4 Cache is
  lazy (2 items cold) (spike B). Rejected; the Cache is
  a speed-up only.

## Failure modes

- Bus off at app start: app never registers. `doctor`
  says restart the app after accessibility is on.
- Stale bus address: probe the address before the first
  desktop call. On failure, log and no-op. Never abort.
- Busy app stalls the walk: snapshot deadline ends the
  run as a clean failure, or a truncated snapshot that
  is logged as truncated.
- No frame or more than one frame passes the window
  match: clean failure, "focused window unknown".
- Flatpak proxy peer: clean failure, `flatpak_proxy`.
- Re-check call fails, times out, or sees a change:
  the run cancels with no click (ADR-0004).

## Exceptions and deviations

- None. No app gets a silent non-AT-SPI path in v1.

## Verification

- Synthetic accessible app test on Sway is a blocking
  gate. Per-toolkit live checks: GTK, Qt, Chromium,
  Firefox. Spike B covered GTK3 and GTK4 widget-factory
  only. Still open from spike B: a large tree (about
  5,000 objects; the operator tests it interactively);
  Qt, Chromium, and Firefox; the modal or banner hit
  test; the Flatpak PID; the reactivation signal. See
  `../ARCHITECTURE.md`.

## Amendments

- 2026-12-08: amended in place after
  `../reviews/2026-12-08-adversarial-design-review.md`.
  Resolves F-01 (element re-check call), F-02, F-05
  (frame extents for the self-check), F-08, C-3, C-5,
  C-7. Window match needs PID, frame size, and name;
  ambiguity refuses. Cache-first query with one rule set
  for all paths. Hygiene clamps and tests the centre.
- 2026-12-08, repair round 1: resolves repair review
  items R-2, R-3, R-4. ACTIVE no longer orders window
  candidates (the grab deactivates the target,
  verified). The frame offset comes from a per-toolkit
  spike E table in the source; unknown keys fail
  cleanly. The re-check call adds a
  `GetAccessibleAtPoint` hit test and a reactivation
  report. The 1.5 s deadline is a v1 target.
- 2026-12-08, Spike A and B results (operator
  authorization 2026-12-08; evidence
  `../spikes/spike-b-atspi.md`). Query order is now:
  parallel walk first (16 in flight, 250 ms per call),
  Collection where the toolkit has it, Cache only as a
  speed-up and never the only source. The frame size
  check uses a margin table from spike data (GTK3 40 /
  52, GTK4 0; one app). Hit test, PID, timeout, and
  limiter results recorded. Open items from spike B are
  listed under Verification.

- 2026-12-09, labwc variant of the window match
  (operator decision and authorization 2026-12-09, see
  ADR-0003). No PID: unique title, exactly one
  same-name frame, and a size match. Fix for both paths:
  `Name` is a property, not a `GetName` method. Before
  the fix every frame name was empty, so on Sway the
  title step never narrowed anything. Now a unique name
  match on Sway must also pass the 60 px size check.
  `HINTS_DEBUG=1` writes per-frame match reasons to
  stderr, never names or text.

## Related

- `../PRD.md` FR-1 to FR-16, `../RESEARCH.md` sections
  on AT-SPI enablement and coordinates.
- Global: `stateless-sensitive-processing`,
  `structured-logging`.
