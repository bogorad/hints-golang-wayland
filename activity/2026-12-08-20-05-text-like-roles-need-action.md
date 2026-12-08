# Text-like roles need an AT-SPI action

Date: 2026-12-08, 20:05 CET.

## Change

The walk filter keeps a text-like element only when it reports at least
one AT-SPI action (`org.a11y.atspi.Action.NActions > 0`), or when a per-app
`show_roles` rule names its role. Text-like roles are: label, list item,
table cell and headers, table row, text, paragraph, caption, heading,
block quote, article, static, description term and value, mark, and content
insertion and deletion. Links are not in the set.

## Reason

A live screenshot on ago (md-preview, WebKitGTK) showed labels on list
bullets, text runs in the middle of sentences, table cells, and the title
text. WebKit marks these as showing and enabled, so the state filter kept
them. The operator accepted the fix.

## Evidence

Unit test `TestNeedsAction` and the race tests pass. The headless smoke test
passes: one click per label, none for Esc. No new release (operator).
