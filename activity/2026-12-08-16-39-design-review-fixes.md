# Design review fixes applied to v1 documents

Date: 2026-12-08, 16:39 CET.

## Change

- Amended README, PRD, ARCHITECTURE, RESEARCH, and ADR-0001 to
  ADR-0005. Each ADR has dated "Amendments" entries that name the
  review IDs. ADR status stays `proposed`.
- The review file has a "Resolution (2026-12-08)" table for
  F-01..F-13, C-1..C-13, and R-1..R-7 (second review round).
- Beads contracts c51 and c51.1..c51.7 updated to match. All stay
  `open`. `docs/beads-issues.jsonl` is not regenerated (export is
  not allowed outside migration mode), so it is now stale.

## Decisions

- Operator authorized amending all five ADRs in place.
- Operator decision: keep the warm daemon, hardened. It binds to
  `graphical-session.target`, uses a socket per `WAYLAND_DISPLAY`,
  refuses a display mismatch, and exits on Wayland disconnect.
  When the daemon is down, the trigger runs in-process under a run
  lock.
- Operator decision: `.envrc` keeps `git pull --ff-only`. The
  "omit the pull" deviation is removed from ADR-0001 and
  ARCHITECTURE.
- Operator left the numbers to the agent. They are v1 targets, each
  measured by a named spike: 150 ms p95 latency, 500 labels, 300 ms
  keyboard deadline, 1.5 s snapshot deadline, 250 ms per D-Bus call,
  30 s run deadline, 100 ms landing check. Time boxes: A=5, B=5,
  C=3, D=3, E=3 days.

## Main design changes

- Safety: the overlay takes the keyboard before the snapshot, with
  the shortcuts inhibitor. Sway window, workspace, and output
  events cancel the run. A full window and element re-check runs
  before the click, with a `GetAccessibleAtPoint` hit test.
- Click: a landing check on every run. The pointer moves while the
  overlay is mapped, and the overlay must see it at the expected
  point. Reason: Sway `get_config` does not show map rules from
  included files or runtime commands.
- Window match: PID, frame size, and name. Ambiguity is refused.
  Flatpak and XWayland fail with a named error.
- Overlay: one surface on one output, exclusive zone -1.
- Coordinates: the frame offset comes only from a per-toolkit
  table filled from Spike E data. Unknown toolkit fails cleanly.
- AT-SPI: Cache first, one ancestor rule, parallel extents.
- Menus and popovers are a v1 non-goal. The keyboard grab
  deactivates the target window and closes its popups.

## Reason

The review found that a wrong-place click was possible. Fixes in
the documents are cheaper than fixes in code.

## Limits

No live compositor test was done. Most fixes need spike evidence.
Partly fixed: F-05 (no measured toolkit offsets before Spike E)
and R-5 (v1 cannot detect a pointer constraint held by another
client). Process note: the fix agent used `sed` and one Python
edit against the shell rules in the first round. It redid the
Python edit with the Edit tool. A later review checked the files.
