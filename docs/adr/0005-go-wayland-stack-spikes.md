# ADR-0005: Go Wayland stack is spike-gated

Status: `proposed`

## Context

Go has a strong D-Bus client and no dominant Wayland
client. `rajveermalviya/go-wayland` is archived.
Forks and scanners exist but are young. The coordinate
chain is the largest defect cluster in every prior
tool: AT-SPI window space, compositor logical space,
and output scale meet in one transform. This ADR makes
the stack choice a measured step, not a guess.
Evidence and library verdicts: `../RESEARCH.md`.

## Decision

- D-Bus: `github.com/godbus/dbus/v5`. Accepted now.
- Wayland binding: spike-gated, in this order.
  1. `vcaesar/go-wayland` (pure Go, generated wlr
     protocols). Audit file-descriptor passing,
     `delete_id` handling, and concurrency first.
  2. `Nomadcxx/sysc-wayland` plus own binding generation
     from wlr-protocols XML.
  3. Hand-written pure-Go wire code for the small
     needed protocol set: Wayland core (`wl_compositor`,
     `wl_shm`, `wl_seat`, `wl_keyboard`, `wl_pointer`,
     `wl_output`),
     `xdg-output`, `xdg-shell` (types only),
     `wlr-layer-shell`, `wlr-virtual-pointer`,
     `fractional-scale`, `viewporter`, and
     `keyboard-shortcuts-inhibit`. Both candidates above
     are thin and become owned code anyway.
  4. cgo against libwayland-client with `wayland-scanner`
     output. Best protocol fidelity, worst build cost.
- The winner is treated as owned code. Protocol XML is
  vendored with its license notices when code lands.
- Coordinate chain, one place only:
  `global logical = Sway content origin + (AT-SPI window-relative rect - frame offset)`.
  Content origin means `rect` plus the `window_rect`
  offset, so borders and title bars count once. Scale
  applies in exactly one step. The overlay and the
  virtual pointer use this same logical space.
- Frame offset: it comes only from a per-toolkit table
  in the element source code. Spike E data fills the
  table. The key is the toolkit (AT-SPI `Application`
  toolkit name) and the window state: tiled or
  floating, CSD or SSD, and active or backdrop. The
  snapshot is taken while the target is deactivated, so
  the backdrop state applies to it. A toolkit or window
  state not in the table fails the run cleanly. Never
  guess. The table starts empty; only the synthetic test
  app's toolkit gets an entry before spike E ends.
- Frame size check, every run: the match rejects a frame
  whose own `GetExtents(WINDOW)` size differs from the
  Sway content size plus the toolkit margin by more than
  2 px on either axis. The margin table is keyed by
  toolkit major version and Sway border mode (`normal`
  or `csd`). It comes from spike data. Spike B values
  (spike data, one app, widget-factory): GTK3 40 x 40
  (`normal`) and 52 x 52 (`csd`); GTK4 0 x 0 (both). All
  four live runs, tiled and floating, had zero residual.
  A key not in the table fails cleanly. This is an
  identity and sanity check only. It does not prove the
  origin: in
  GTK3 the frame's WINDOW origin is its own origin, so it
  reads `(0, 0)` by construction (verified, repair review
  R-3, GTK3 `gtkwindowaccessible.c`). A frame smaller
  than the content box (Sway centring) fails in v1.
- Pending state: Sway IPC cannot show whether a layout
  transaction is still pending. The run reads the tree
  before and after the AT-SPI snapshot. A changed
  content box cancels the run.
- Virtual pointer: unbound, with the layout-box offset
  (ADR-0004): `x = (gx - box.x) * 120`,
  `x_extent = box.width * 120`, same for y. `box` is the
  bounding box of all active outputs, read fresh from
  Sway before the landing check. A Sway input rule that
  maps pointers (`map_to_output`, `map_to_region`)
  re-bases the pointer onto one output (verified, repair
  review R-1, Sway `seat.c`). `get_config` cannot see
  rules from included files or runtime commands
  (verified, same review). So the guard is the landing
  check in ADR-0004, on every run: the pointer must reach
  our overlay at the expected point before the overlay
  closes. `get_config` stays a `doctor` hint only.
- Four spikes gate this project's design, in this
  order. Full text, time boxes, and kill criteria live
  in `../ARCHITECTURE.md`:
  A: Wayland binding. B: AT-SPI over D-Bus from Go.
  C: virtual pointer on scaled, offset outputs.
  E: extents units and origin offsets per toolkit.
  Spike D (Labwc geometry): TBD — owned by another
  project. The letter D stays reserved, so E keeps its
  name.
- No spike result, no support claim. A failed spike
  moves to the next option or cuts the feature.
- One home per spike output. The verdict (works, works
  with limits, or dead) goes into this ADR. Measured
  data tables go into the "Spike results" section of
  `../RESEARCH.md`.

## Spike verdicts

Spike A, Wayland binding (2026-12-08, headless Sway;
`../spikes/spike-a-wayland.md`):

- Candidate 1, `github.com/vcaesar/go-wayland` v0.50.0:
  works with limits. It passed every spike A exit
  criterion on headless Sway. Limits: the dispatch loop
  reads on one goroutine only; object-creating requests
  must run on one goroutine; the caller owns received
  file descriptors (the keymap handler must close the
  fd); the library is thin and young, so it is owned
  code. The audit found the fd passing and `delete_id`
  code correct. The shm pool and buffer leak in the
  spike code was fixed in the spike (repair item A4:
  pool destroyed after `CreateBuffer`, old buffers
  destroyed after release; created and destroyed counts
  balance, 3/3 in each run).
- The click is proven sent, not received. Spike C
  confirms reception.
- Candidates 2 to 4: not tried. The order stops at the
  first candidate that passes.
- Not done, as recorded in RESULT.md: fallback
  candidates 2 to 4; cgo; click reception (spike C);
  descriptor-leak stress test (no long churn run, no
  `/proc` fd count); `delete_id` stress test (audited by
  code reading only); window deactivation or popup close
  by the grab (no other window in the headless run).

Spike B, AT-SPI over D-Bus from Go (2026-12-08, headless
Sway 2560x1600, private AT-SPI bus;
`../spikes/spike-b-atspi.md`):

- `godbus/dbus/v5` plus a hand-rolled AT-SPI layer:
  works with limits (the RESULT.md verdict). No cgo, no
  libatspi. GTK3 and GTK4 widget-factory: bus found,
  focused window matched by PID, name, and size, all
  available query paths ran. GTK4 has no Collection and
  a lazy Cache, so a Cache-first query alone sees almost
  nothing there. The query order changed (ADR-0002).
- Not done, as recorded in RESULT.md: large tree (about
  5,000 objects), not done in this spike, the operator
  tests it interactively; modal or banner hit test, not
  done; Firefox, skipped (headless mode maps no window in
  the Sway tree); Flatpak PID, not done (Flatpak not
  available); reactivation signal, not done; Qt and
  Chromium, skipped.

## Consequences

- First code is throwaway spike code by design. It is
  deleted or kept behind the spike report, not merged
  as product code by inertia.
- The project owns its Wayland layer either way. Budget
  for that maintenance.
- Toolkits or window states with no measured frame
  offset fail cleanly instead of clicking off target.
  Before spike E ends, only the synthetic test app works.

## Required practices

- Each spike ends with a short written verdict: works,
  works with limits, or dead. Limits go into `../PRD.md`
  acceptance criteria in the same change.
- Extents units (logical or device pixels) and origin
  offsets are measured per toolkit. Never assumed.
- Coordinate tests cover the full matrix in
  `../ARCHITECTURE.md` "Coordinate transform". That
  section is the one authority for the matrix.

## Rejected alternatives

- Start on the archived `rajveermalviya/go-wayland`:
  unmaintained base. Rejected.
- FFI loaders for libwayland as the first choice: more
  moving parts than pure-Go wire code. Fallback only.
- Manual per-monitor offset knobs as the scaling model:
  that is the upstream defect pattern. Rejected.
- Per-toolkit unit or offset flags in user config:
  breaks "measured fact, never a user knob". Rejected.

## Failure modes

- All pure-Go options fail audit: cgo path takes over.
  Build and packaging sections of ADR-0001 change in
  the same commit.
- One toolkit reports device-pixel extents: a
  per-toolkit factor in the element source code,
  recorded as measured fact from spike E. Never a
  config field.
- A spike exceeds its time box: its kill criterion
  applies.
- Labwc: no spike in this project (TBD — owned by
  another project). v1 ships the ADR-0003 unsupported
  error on Labwc.

## Exceptions and deviations

- If a required step proves impossible in Go, the
  global Go ADR exception path applies: named reason,
  maintainer approval, and an ADR update first. No silent
  Python or shell fallback.

## Verification

- Spike verdicts with live Sway evidence. Coordinate
  matrix in `../ARCHITECTURE.md` passes before the
  architecture stops being `proposed` on those points.

## Amendments

- 2026-12-08: amended in place after
  `../reviews/2026-12-08-adversarial-design-review.md`.
  Resolves F-03, F-05, F-10 (binding option 3, time
  boxes in `../ARCHITECTURE.md`), F-12 (spike D scope),
  F-13 (spike C scope), C-4, C-8, C-12, C-13. Frame
  offset and pending-state check join the chain. Pointer
  uses the layout-box offset. Spike E measures origin
  offsets. One home per spike output.
- 2026-12-08, repair round 1: resolves repair review
  items R-1 and R-3 and completes F-03 and F-05.
  `wl_pointer` joins the protocol set. The pointer-map
  guard is the landing check (ADR-0004); `get_config` is
  a `doctor` hint only. The frame offset comes only from
  a spike E table in code, keyed by toolkit and window
  state; unknown keys fail cleanly. The frame size check
  no longer claims to prove the origin. The symmetric
  margin rule is deleted.
- 2026-12-08, Labwc scope moved to another project
  (operator decision and authorization 2026-12-08).
  Spike D is TBD — owned by another project. This
  project's spikes are A, B, C, E. The "Labwc spike
  fails" failure mode is replaced: v1 ships the
  unsupported error on Labwc.
- 2026-12-08, Spike A and B results (operator
  authorization 2026-12-08). Verdicts recorded under
  "Spike verdicts": spike A, `vcaesar/go-wayland`
  v0.50.0, works with limits; spike B, godbus plus
  hand-rolled AT-SPI, works with limits. "Not done"
  items copied from the two RESULT.md files. The frame
  size check uses the spike B margin table (spike data,
  one app). Spikes C and E stay open.

## Related

- `../ARCHITECTURE.md` spike plan and coordinate spec.
- Global: `go-default-language-and-packaging`,
  `pinned-external-sources`.
