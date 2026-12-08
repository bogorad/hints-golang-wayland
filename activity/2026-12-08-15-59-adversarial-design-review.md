# Adversarial design review of the v1 design

Date: 2026-12-08, 15:59 CET.

## Change

- Added `docs/reviews/2026-12-08-adversarial-design-review.md`.
  It is one adversarial review of README, PRD, ARCHITECTURE,
  RESEARCH, ADR-0001 to ADR-0005, and the issue ledger.
- Added a "Design reviews" link to the README document list.
- Created this `activity/` directory. The operator chose it as
  the activity directory for this project.

## Decision

The review is input to the maintainer. It changes no ADR, no PRD
rule, and no architecture decision. ADRs stay `proposed` and
unchanged.

## Result

13 findings: 1 critical, 4 high, 5 medium, 3 low. Also 13
contradictions between documents. Main items:

- F-01 (critical): the pre-click check reads only the window
  origin. Sway key bindings stay live under the overlay, so a
  workspace switch can make the click land on another window.
- F-02: window match by PID only. Multi-window processes and
  Flatpak (accessibility bus proxy) break it.
- F-03: `motion_absolute` maps onto the bounding box of all
  outputs, not onto global 0,0. Spike C can pass with this bug.
- F-04: overlay exclusive zone and per-output keyboard focus are
  not specified.
- F-05: content origin ignores GTK3 CSD shadow and Sway floating
  centering.
- The staged `.envrc` holds `git pull --ff-only`. ARCHITECTURE
  and ADR-0001 say that line is omitted. Operator decision
  (2026-12-08): keep `git pull`. The `.envrc` is correct. The
  omit text in ARCHITECTURE and ADR-0001 is stale.

## Reason

The design must be safe against a wrong-place click before code
starts. Fixes in documents are cheaper than fixes in code.

## Limits

No live compositor test was done. Unverified claims are labelled
in the review (Chromium, Electron, GTK4 CSD origins; Flatpak PID
on the bus; headless Sway for CI; one-frame click per toolkit).
