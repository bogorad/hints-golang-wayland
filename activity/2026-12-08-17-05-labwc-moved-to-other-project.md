# Labwc scope moved to another project

Date: 2026-12-08, 17:05 CET.

## Decision

Operator decision: Labwc work belongs to another project. In this
project, the Labwc acceptance criteria are "TBD — owned by another
project". The operator authorized amending ADR-0003 and ADR-0005
in place for this.

## Change

- README, PRD, ARCHITECTURE, RESEARCH, ADR-0003, ADR-0005, and the
  review resolution table use the phrase "TBD — owned by another
  project" for Labwc restricted mode and Spike D.
- This project runs spikes A, B, C, E. The letter D stays reserved.
- v1 on Labwc, or on any compositor without Sway IPC, gives the
  clear unsupported error: no overlay, no click. A unit test
  replaces the old non-blocking Labwc gate.
- The compositor-neutral core and the adapter seam stay. The other
  project can add a Labwc adapter without core changes. Labwc facts
  stay as handover notes.
- Beads: Spike D `c51.4` is `deferred` with a decision comment.
  Epic `c51` scope, locked calls, acceptance, and unknowns updated.

## Reason

Keep this project focused on Sway. Do not block v1 on a compositor
that has no public window-geometry source.
