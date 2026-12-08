# Config and flags

Every option is defined once in `internal/config`. The JSON loader and the
Cobra flags are generated from the same table, so a key and its flag always
mean the same thing and use the same validation.

Optional config file:
`$XDG_CONFIG_HOME/hints-golang-wayland/config.json`
(default `~/.config/hints-golang-wayland/config.json`). A missing file means
built-in defaults. Run `hints-golang-wayland check-config` to print the
effective merged config as JSON (defaults + file + flags), which is itself a
valid config file. Precedence: defaults < config file < flags. A flag set to a
default value still overrides the file.

| JSON key | Flag | Default | Notes |
|---|---|---|---|
| `alphabet` | `--alphabet` | `asdfghjklqwertyuiopzxcvbnm` | 2–26 distinct lowercase a–z letters |
| `uppercase` | `--uppercase` | `true` | `--uppercase=false` disables |
| `font_size` | `--font-size` | `16` | 8–48 |
| `colors.text` | `--color-text` | `#ffff00` | `#rrggbb` or `#rrggbbaa` |
| `colors.background` | `--color-background` | `#000000c0` | `#rrggbb` or `#rrggbbaa` |
| `colors.typed` | `--color-typed` | `#ffff00` | colors an already-typed prefix |
| `timeout_seconds` | `--timeout-seconds` | `30` | 5–120 |
| `apps` | `--app-rule APP_ID={...}` (repeatable) | none | same object as one `apps` entry; same parser and checks; overrides the file per field |
| — (flag only) | `--config`, `-c` | `$XDG_CONFIG_HOME/.../config.json` | locates the file; the only flag with no JSON key |

`apps` is a map keyed by Sway `app_id` or XWayland `window_properties.class`.
On the command line, each `--app-rule` carries one entry, for example
`--app-rule 'md-preview={"hide_roles":["list item"]}'`.

```json
"apps": {
  "md-preview": {
    "hide_roles": ["push button"],
    "show_roles": ["static"],
    "descend_roles": ["scroll pane", "viewport"],
    "offset": { "x": 0, "y": 0 },
    "min_size": 0,
    "wake_chromium": false
  }
}
```

Role names are lowercase AT-SPI names with spaces (`push button`, `list item`,
`scroll pane`, `text`, `toggle button`); an unknown name fails validation with
the field path.

Default filter for text-like roles: `label`, `list item`, `table cell`,
`table column header`, `table row header`, `table row`, `text`, `paragraph`,
`caption`, `heading`, `block quote`, `article`, `static`, `description term`,
`description value`, `mark`, `content deletion`, and `content insertion` get a
hint only if the element reports at least one AT-SPI action. Web engines mark
plain text as showing and enabled, so without this rule every text run and
table cell gets a label. `link` is not in this set. To label one of these roles
in an app anyway, name it in that app's `show_roles`.

Exit codes: 0 clicked, 1 cancelled, 2 error (including usage/config errors).
Help (`-h`, `--help`) goes to stdout, exit 0. Completion: `completion bash`,
`completion zsh`, `completion fish` (Carapace). See `docs/config.example.json`.
