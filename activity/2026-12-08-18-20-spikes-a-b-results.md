# Spikes A and B: results merged and recorded

Date: 2026-12-08, 18:20 CET.

## Change

- Merged branches `spike-a` and `spike-b` into `main` (merge commits
  `9923250`, `14d09f6`). Code stays under `spikes/a-wayland/` and
  `spikes/b-atspi/` as separate Go modules. It is evidence, not
  product code. Branches and worktrees are removed.
- Amended ADR-0002, ADR-0004, ADR-0005 in place (operator
  authorized). Updated ARCHITECTURE, PRD (FR-9, FR-33, target table
  with a "Measured" column), and RESEARCH "Spike results".

## Decisions

- AT-SPI query plan: parallel tree walk first (16 calls in flight,
  250 ms per call). Collection where the toolkit has it. Cache only
  as a speed-up, never the only source. Reason: GTK3 Cache omits
  objects (64/86/86 Cache/Collection/walk); GTK4 Cache is lazy
  (about 2 items cold).
- Grab signal: `wl_keyboard.enter` on the overlay plus binding
  suppression. Sway sends the inhibitor `active` event on creation,
  so `active` alone is not a grab signal. Cancel on `inactive` after
  enter stays.
- Frame match rejects a size more than 2 px off Sway content size
  plus a toolkit margin (spike data, one app: GTK3 40/52, GTK4 0).
- Verdicts: Spike A `vcaesar/go-wayland` v0.50.0 works with limits.
  Spike B godbus plus hand-rolled AT-SPI works with limits.
- Operator decision: the large tree test (about 5,000 objects) is
  cut from worker scope. The operator tests it interactively.

## Evidence

Headless Sway on spino only. Keyboard enter 3.9-6.6 ms after
commit (target 300 ms). Landing 9 of 9 points within 1 px,
including a second output at 1920,0. Cold walk 49 ms GTK3,
86.7 ms GTK4 (single samples); warm p95 49.2 / 33.2 ms (target
1.5 s). One Opus review re-ran both spikes; two repair rounds on
Spike B, one on Spike A.

## Limits

Click proven sent, not received (Spike C). Not measured: Qt,
Chromium, Firefox, modal hit test, Flatpak PID, reactivation
signal, large trees. No test in a graphical session yet.
