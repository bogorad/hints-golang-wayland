# ADR-0001: Go, one binary, Cobra CLI

Status: `proposed`

## Context

One person-run tool must be fast to trigger from a Sway
key binding. Global ADR `go-default-language-and-packaging`
makes Go the default for new tools. Global ADR
`go-cli-cobra-carapace` binds person-run Go tools to Cobra
and Carapace, with a local ADR per tool. This ADR is that
tool ADR in `proposed` form. No code exists yet.

A user daemon can outlive its Sway session. Sway does
not import `WAYLAND_DISPLAY` or `SWAYSOCK` into the
systemd user manager by default (verified, Sway systemd
wiki, review F-06).

## Decision

- Language: Go. Module: `github.com/bogorad/hints-golang-wayland`.
- One binary: `hints-golang-wayland`.
- Subcommands: `trigger` (bare-run default), `daemon`,
  `doctor`, plus generated `completion` and `help`.
- `doctor` flags: `--con-id N` (Sway container ID),
  `--app-id ID`, `--delay N` (wait N seconds, then read
  Sway focus), and `--elements` (list elements of the
  target on the terminal). A selector picks the target
  window for per-app checks. Without one, per-app checks
  are skipped, and the output names the selectors.
- `-h` and `--help` write to stdout, exit 0. Usage errors
  write to stderr, exit non-zero. Old short flags stay
  when flags change.
- Warm daemon plus thin trigger. IPC is newline JSON on
  `$XDG_RUNTIME_DIR/hints-golang-wayland-<WAYLAND_DISPLAY>.sock`.
  The socket name carries the `WAYLAND_DISPLAY` value.
  A value with a `/` is refused.
- Session binding: the trigger sends its
  `WAYLAND_DISPLAY` and `SWAYSOCK`. The daemon refuses a
  request whose values differ from its own
  (`session_mismatch`). The daemon checks the peer uid
  with `SO_PEERCRED` and refuses other users.
- The daemon exits with status 0 when its Wayland
  connection or the Sway IPC socket closes. The restart
  policy then does not loop.
- Daemon start: by `exec` from the Sway config, or by a
  systemd user unit with `PartOf=graphical-session.target`
  and `After=graphical-session.target`, wanted by that
  target. The unit path needs the session to start
  `graphical-session.target` and to import
  `WAYLAND_DISPLAY` and `SWAYSOCK` first. The README
  setup warning and `doctor` say so.
- Daemon down: the trigger runs the same run engine
  in-process. It is the same code path and the same
  safety rules. The trigger logs `run_inprocess` with
  the reason.
- One run at a time per Wayland display. A run lock,
  `flock` on
  `$XDG_RUNTIME_DIR/hints-golang-wayland-<WAYLAND_DISPLAY>.lock`,
  serializes daemon runs and in-process runs. A held
  lock gives `busy`. Nothing queues.
- The daemon and the in-process run refuse to start when
  `$XDG_RUNTIME_DIR` is unset, not owned by the user, or
  not mode 0700.
- Config is reloaded on each trigger. Invalid config
  refuses the run. There is no last-good fallback.
- Config: `$XDG_CONFIG_HOME/hints-golang-wayland/config.json`,
  standard-library JSON, string enum values only, strict
  validation with field-path errors, merge never mutates
  the built-in defaults.
- Build: plain `go build` is the public path. A Nix flake
  (`buildGoModule`, dev shell, committed `flake.lock`) is
  added in the same change as the first code. Commit
  `go.mod` and `go.sum`. Never commit `vendor/`. Keep the
  `go` directive at or below the pinned nixpkgs Go.
- Logs: structured events with stable names and fields.
  AT-SPI element text never enters logs. `app_id` enters
  logs only with the opt-in config field `log_app_id`.
  See the log table in `../ARCHITECTURE.md`.

Exit codes. This ADR is the authority:

| Code | Meaning |
|---|---|
| 0 | Success (clicked, or help shown) |
| 1 | Usage error (stderr) |
| 2 | Cancelled by user (Esc, or a pointer button on the overlay); no click |
| 3 | No elements; clean failure |
| 4 | Busy, or daemon accepted the connection but did not acknowledge |
| 5 | Unsupported: compositor, origin unknown, toolkit or window state with no measured frame offset, XWayland window, Flatpak proxy |
| 6 | Config invalid |
| 7 | Cancelled by system: target changed, focus lost, keyboard or inhibitor not acquired, inhibitor inactive mid-run, run deadline, landing check failed, target not reactivated, re-check or hit test failed; no click |
| 8 | Internal error (AT-SPI, Wayland, IPC); no click |

Output streams: help and `doctor` output go to stdout.
Usage errors go to stderr. `trigger` prints nothing on
success. On failure it prints one line to stderr.

## Consequences

- One binary keeps install, packaging, and updates simple.
- The daemon keeps the AT-SPI connection and render state
  warm. Trigger latency stays low.
- A dead or missing daemon does not block the user. The
  in-process run is slower but equal in safety.
- Two Sway sessions of one user (for example a nested
  test session) get separate sockets and locks by
  design. This is untested.
- Cobra and Carapace add two dependencies. Both are
  accepted by global ADR.

## Required practices

- Update this ADR in the same change as any command,
  flag, exit-code, or output change.
- Gates: `gofmt` clean, `go vet ./...`, `go test ./...`,
  zero unresolved Go language-server diagnostics.
- CLI gate: help on stdout exit 0; bad flag on stderr
  non-zero; completion matches real flags.
- Test data is synthetic only. No real desktop data.

## Rejected alternatives

- `flag` package: allowed only for tools with no
  person-run CLI. A person runs this tool. Rejected.
- Two binaries: more packaging and version skew. Rejected.
- TOML or YAML config: extra parser dependency for no
  gain over standard-library JSON. Rejected for v1.
- One socket path per user: two sessions share it, and a
  trigger can reach the daemon of another session
  (review F-06). Rejected.
- One-shot process only, no daemon: the review offered
  it. The maintainer keeps the warm daemon (decision
  2026-12-08). The in-process path keeps the one-shot
  benefit when the daemon is down.
- `diagnose` over the daemon socket: any same-user
  process could read element names. Rejected. The
  listing runs in the CLI process (`doctor --elements`).

## Failure modes

- Daemon down (no socket, or connect refused): the
  trigger runs in-process under the run lock. No silent
  path: it logs `run_inprocess` with the reason.
- Session mismatch (stale daemon of an old session): the
  daemon refuses. The trigger runs in-process and logs
  the mismatch. `doctor` names the stale daemon.
- Daemon accepts the connection but sends no `accepted`
  line inside 500 ms (v1 target): the trigger exits 4 with
  `daemon_unresponsive`. It does not run in-process. The
  daemon drops a request whose client has gone.
- Stale socket: daemon unlinks its own socket at exit;
  trigger treats a dead socket as daemon down.
- Bad config: the run is refused before any overlay,
  with a field-path error. Daemon and in-process run act
  the same. No last-good config is used.
- Session ends: the daemon loses Wayland, exits with
  status 0, and the unit stops with
  `graphical-session.target`.

## Exceptions and deviations

- The global `DynamicUser` service rule does not apply.
  This tool must run in the user session to reach Wayland
  and AT-SPI. A dynamic system user cannot do that.
- V1 has no secret. SOPS and `LoadCredential` are not used.
- The systemd user unit uses no network target.
- The dev-shell `.envrc` keeps the global default pull
  line in a stricter form: `git pull --ff-only`. On a
  diverged branch it stops and merges nothing. The
  `use flake` line joins when the flake lands.

## Verification

- Fast, CLI, full, integration, privacy, and docs gates
  are defined in `../ARCHITECTURE.md`. This ADR is
  verified when the CLI gate passes on real code.
- Lifecycle tests: logout and login; daemon killed
  mid-idle; a second nested Sway session; a request with
  wrong `SWAYSOCK`. Each gives a correct run or a named
  refusal, never a run in the wrong session.

## Amendments

- 2026-12-08: amended in place after
  `../reviews/2026-12-08-adversarial-design-review.md`.
  Resolves F-06, F-09, F-11, C-6, C-10. Daemon kept and
  hardened: unit bound to `graphical-session.target` or
  Sway `exec`; socket and lock per `WAYLAND_DISPLAY`;
  session check; exit on Wayland disconnect; in-process
  run under a lock when the daemon is down. `doctor`
  target selectors and `--elements`. Peer uid check.
  `app_id` logging is opt-in. Exit codes 7 and 8 added;
  exit code table moved here. Bad config refuses the run.
  The `.envrc` deviation is removed: `.envrc` keeps
  `git pull --ff-only` (operator decision 2026-12-08).
- 2026-12-08, repair round 1: resolves repair review
  items R-1, R-3, R-6 for the exit codes. Exit 2 adds a
  pointer button on the overlay. Exit 5 adds a toolkit or
  window state with no measured frame offset and drops
  the pointer-map rule. Exit 7 adds inhibitor inactive,
  run deadline, landing check, and reactivation. The
  500 ms acknowledgement is a v1 target.

## Related

- `../PRD.md`, `../ARCHITECTURE.md`, `../RESEARCH.md`
- Global: `go-default-language-and-packaging`,
  `go-cli-cobra-carapace`, `reproducible-project-dev-shell`,
  `pinned-external-sources`, `structured-logging`,
  `test-orchestration`, `lsp-diagnostics-quality-gate`.

- 2026-12-08, Cobra adoption: the shipped v1 is a single-shot tool with no
  daemon and no IPC (operator decision). Commands: bare run (default, one
  hints run), `check-config`, `completion [bash|zsh|fish]`, and generated
  `help`. Flags come 1:1 from the option table in `internal/config`:
  `--config/-c`, `--alphabet`, `--uppercase`, `--font-size`,
  `--color-text`, `--color-background`, `--color-typed`,
  `--timeout-seconds`, and `--app-rule APP_ID={...}` (repeatable) for the
  `apps` map, using the same parser and checks as the file. Precedence is
  defaults < file < flags, per field. Actual exit codes: 0 clicked or help, 1 cancelled (Esc/focus
  loss/timeout), 2 error including usage and invalid config. This keeps the
  earlier smoke contract (Esc stays 1) instead of the proposed table above;
  the daemon, `doctor`, and exit codes 3–8 are not implemented in v1.
