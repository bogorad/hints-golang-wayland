# Labels at the left edge; app discovery by PID on the bus

Date: 2026-12-08, 21:40 CET.

## Change

- Labels are drawn at the element's left edge, vertically centred, so
  they do not hide the element's text. The click point is still the
  element centre (`63bd64e`).
- The tool now finds the app of the focused window by asking the
  accessibility bus for all names (`ListNames`). It keeps those whose PID
  matches, and reads each app root with a 1 s timeout. The registry's app
  list is only a second source (`257590f`).

## Reason

Live checks on ago found:

- The AT-SPI registry restarted at 21:17, probably after a suspend. Qt apps
  (Dux Files, komai) did not register again, so the tool said "app not on
  accessibility bus" for a visible Dux Files window.
- The registry hid md-preview for about two minutes after the app answered
  slowly once.
- One Quickshell process owns two bus names: a GTK root with no windows,
  and the real Qt root.

## Related

- The operator gave standing permission to commit, deploy, and rebuild ago
  for this repo.
- In nix-config, the Dux Files and Dux Calendar launch wrappers set
  `QT_LINUX_ACCESSIBILITY_ALWAYS_ON=1` and then exec the real program.

## Limits

Dux Shell pickers are layer-shell surfaces, not Sway windows, so the tool
cannot target them.
