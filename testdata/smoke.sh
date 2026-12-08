#!/usr/bin/env bash
# Headless smoke test for hints-golang-wayland.
#
# It starts a private headless Sway, a private D-Bus session and AT-SPI bus, a
# virtual-keyboard capability holder, and gtk3-widget-factory. It runs the
# binary, types a label to click a toggle, and checks the toggle became
# CHECKED. It then checks that Escape cancels without a click. Everything runs
# under a private XDG_RUNTIME_DIR under $TMPDIR; a trap kills every process and
# pgrep proves nothing we started survives.
set -u

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/.." && pwd)"

if [ "${HINTS_SMOKE_NIX:-0}" != 1 ]; then
  export SYSTEM_FLAKE=${SYSTEM_FLAKE:-/persist/nix-config/nx-ago-testing}
  exec nix shell --accept-flake-config \
    "$SYSTEM_FLAKE#unstable.sway" "$SYSTEM_FLAKE#unstable.dbus" \
    "$SYSTEM_FLAKE#unstable.at-spi2-core" "$SYSTEM_FLAKE#unstable.gtk3" \
    "$SYSTEM_FLAKE#unstable.gtk3.dev" "$SYSTEM_FLAKE#unstable.wtype" \
    --command env HINTS_SMOKE_NIX=1 bash "$0" "$@"
fi

if [ "${HINTS_SMOKE_DBUS:-0}" != 1 ]; then
  exec dbus-run-session -- env HINTS_SMOKE_DBUS=1 bash "$0" "$@"
fi

: "${TMPDIR:?TMPDIR must be a scratch directory}"
case "$TMPDIR" in
  /*) ;;
  *) echo "FATAL: TMPDIR must be absolute" >&2; exit 2 ;;
esac

RUN="$(mktemp -d "$TMPDIR/hints-smoke.XXXXXX")"
chmod 700 "$RUN"
export XDG_RUNTIME_DIR="$RUN/run"
rm -rf -- "$XDG_RUNTIME_DIR"
mkdir -m700 -p "$XDG_RUNTIME_DIR"

# Keep config hermetic: never read the operator's real config. When
# HINTS_SMOKE_ALPHABET is set, install a config that changes the label
# alphabet so the labels visibly change.
export XDG_CONFIG_HOME="$RUN/config"
mkdir -p "$XDG_CONFIG_HOME/hints-golang-wayland"
if [ -n "${HINTS_SMOKE_ALPHABET:-}" ]; then
  printf '{"alphabet": "%s"}\n' "$HINTS_SMOKE_ALPHABET" \
    > "$XDG_CONFIG_HOME/hints-golang-wayland/config.json"
fi

unset WAYLAND_DISPLAY SWAYSOCK AT_SPI_BUS_ADDRESS NO_AT_BRIDGE

PIDS=()
cleanup() {
  trap - EXIT INT TERM
  for p in "${PIDS[@]:-}"; do
    [ -n "$p" ] || continue
    kill -CONT "$p" 2>/dev/null
    kill "$p" 2>/dev/null
  done
  sleep 0.3
  for p in "${PIDS[@]:-}"; do
    [ -n "$p" ] || continue
    kill -KILL "$p" 2>/dev/null
  done
  wait 2>/dev/null
}
trap cleanup EXIT INT TERM

FAIL=""
fail() {
  echo "FAIL: $*" >&2
  FAIL=1
}

# at-spi-bus-launcher lives in libexec, not bin.
atspi_bin="$(printf '%s\n' "$PATH" | tr ':' '\n' | grep -m1 'at-spi2-core.*/bin$' || true)"
if [ -n "$atspi_bin" ]; then
  d="$(dirname "$atspi_bin")"
  export PATH="$d/libexec:$PATH"
  export LD_LIBRARY_PATH="$d/lib:${LD_LIBRARY_PATH:-}"
fi

echo "== build ==" >&2
if ! ( cd "$ROOT" &&
  go build -o "$RUN/hints" ./cmd/hints-golang-wayland &&
  go build -o "$RUN/vkbd" ./testdata/vkbd &&
  go build -o "$RUN/smoke-state" ./testdata/smoke-state ); then
  echo "FAIL: build" >&2
  exit 1
fi

echo "== headless sway ==" >&2
export WLR_BACKENDS=headless WLR_LIBINPUT_NO_DEVICES=1 WLR_RENDERER=pixman
export SWAYSOCK="$XDG_RUNTIME_DIR/sway.sock"
printf 'output * resolution 1920x1080\n' > "$RUN/sway.conf"
timeout 120 sway -c "$RUN/sway.conf" > "$RUN/sway.log" 2>&1 &
PIDS+=("$!")
for _ in $(seq 1 100); do [ -S "$SWAYSOCK" ] && break; sleep 0.1; done
[ -S "$SWAYSOCK" ] || { cat "$RUN/sway.log" >&2; echo "FAIL: sway socket" >&2; exit 1; }
for _ in $(seq 1 100); do
  WAYLAND_DISPLAY="$(ls "$XDG_RUNTIME_DIR" 2>/dev/null | grep -E '^wayland-[0-9]+$' | head -1)"
  [ -n "$WAYLAND_DISPLAY" ] && break
  sleep 0.1
done
export WAYLAND_DISPLAY
echo "sway ok, WAYLAND_DISPLAY=$WAYLAND_DISPLAY" >&2

echo "== a11y bus ==" >&2
timeout 120 at-spi-bus-launcher > "$RUN/a11y.log" 2>&1 &
PIDS+=("$!")
ready=0
for _ in $(seq 1 100); do
  if dbus-send --session --print-reply --dest=org.a11y.Bus /org/a11y/bus \
       org.a11y.Bus.GetAddress >/dev/null 2>&1; then ready=1; break; fi
  sleep 0.1
done
[ "$ready" = 1 ] || { cat "$RUN/a11y.log" >&2; echo "FAIL: a11y bus" >&2; exit 1; }

echo "== keyboard capability holder ==" >&2
timeout 120 "$RUN/vkbd" > "$RUN/vkbd.log" 2>&1 &
PIDS+=("$!")
sleep 0.5

echo "== gtk3-widget-factory ==" >&2
export GTK_A11Y=atspi GTK_MODULES=atk-bridge
timeout 120 "$(command -v gtk3-widget-factory)" > "$RUN/app.out" 2> "$RUN/app.err" &
PIDS+=("$!")
for _ in $(seq 1 120); do
  if swaymsg -s "$SWAYSOCK" -t get_tree 2>/dev/null | grep -qE '"pid": [0-9]'; then break; fi
  sleep 0.1
done
sleep 3

wait_ready() {
  local f=$1
  for _ in $(seq 1 400); do grep -qx READY "$f" 2>/dev/null && return 0; sleep 0.05; done
  return 1
}
checked_of() {
  "$RUN/smoke-state" "$1" "$2" | sed -n 's/^checked=\([01]\).*/\1/p'
}
all_checked() {
  local dump=$1 out=$2 line bus path chk
  : > "$out"
  while IFS= read -r line; do
    bus="$(printf '%s' "$line" | cut -f3)"
    path="$(printf '%s' "$line" | cut -f4)"
    chk="$(checked_of "$bus" "$path")"
    printf '%s\t%s\n' "$path" "$chk" >> "$out"
  done < <(awk -F'\t' 'NF==6 && ($2==62||$2==7||$2==44){print}' "$dump")
}
# pick_unchecked prints the first checkable element (toggle, check box, radio)
# whose CHECKED state is currently 0.
pick_unchecked() {
  local dump=$1 line bus path chk
  while IFS= read -r line; do
    bus="$(printf '%s' "$line" | cut -f3)"
    path="$(printf '%s' "$line" | cut -f4)"
    chk="$(checked_of "$bus" "$path")"
    if [ "$chk" = 0 ]; then
      printf '%s\n' "$line"
      return 0
    fi
  done < <(awk -F'\t' 'NF==6 && ($2==62||$2==7||$2==44){print}' "$dump")
  return 1
}

echo "== click run ==" >&2
export HINTS_DUMP="$RUN/dump1"
timeout 60 "$RUN/hints" > "$RUN/hints1.log" 2>&1 &
H1="$!"
PIDS+=("$H1")
if ! wait_ready "$RUN/dump1"; then
  fail "overlay never became ready"; cat "$RUN/hints1.log" >&2
fi
chosen="$(pick_unchecked "$RUN/dump1")"
if [ -z "$chosen" ]; then
  fail "no checkable element in hints"; cat "$RUN/dump1" >&2
else
  label="$(printf '%s' "$chosen" | cut -f1)"
  bus="$(printf '%s' "$chosen" | cut -f3)"
  path="$(printf '%s' "$chosen" | cut -f4)"
  before="$(checked_of "$bus" "$path")"
  all_checked "$RUN/dump1" "$RUN/before1"
  echo "chosen label=$label bus=$bus path=$path before_checked=$before" >&2
  if [ -n "${HINTS_SMOKE_ALPHABET:-}" ]; then
    case "$label" in
      *[!$HINTS_SMOKE_ALPHABET]*) fail "label '$label' not from alphabet '$HINTS_SMOKE_ALPHABET'" ;;
    esac
  fi
  sleep 0.3
  timeout 10 wtype "$label"
  wait "$H1"; rc1=$?
  after="$(checked_of "$bus" "$path")"
  all_checked "$RUN/dump1" "$RUN/after1"
  echo "state diff (before -> after):" >&2
  diff "$RUN/before1" "$RUN/after1" >&2 || true
  echo "click rc=$rc1 after_checked=$after" >&2
  [ "$rc1" = 0 ] || fail "click run exit $rc1"
  [ "$after" = 1 ] || fail "toggle did not become CHECKED"
  [ "$before" != "$after" ] || fail "toggle state did not change"
fi

echo "== escape run ==" >&2
export HINTS_DUMP="$RUN/dump2"
timeout 60 "$RUN/hints" > "$RUN/hints2.log" 2>&1 &
H2="$!"
PIDS+=("$H2")
if ! wait_ready "$RUN/dump2"; then
  fail "overlay never became ready (esc)"; cat "$RUN/hints2.log" >&2
fi
chosen2="$(pick_unchecked "$RUN/dump2")"
if [ -z "$chosen2" ]; then
  fail "no checkable element in esc run"
else
  bus2="$(printf '%s' "$chosen2" | cut -f3)"
  path2="$(printf '%s' "$chosen2" | cut -f4)"
  before2="$(checked_of "$bus2" "$path2")"
  sleep 0.3
  timeout 10 wtype -k Escape
  wait "$H2"; rc2=$?
  after2="$(checked_of "$bus2" "$path2")"
  echo "esc rc=$rc2 before_checked=$before2 after_checked=$after2" >&2
  [ "$rc2" = 1 ] || fail "escape run exit $rc2 (want 1)"
  [ "$before2" = "$after2" ] || fail "escape caused a state change"
fi

cleanup
sleep 0.2
echo "== pgrep (expect empty) ==" >&2
leftover="$(pgrep -af "$RUN" 2>/dev/null || true)"
extra="$(pgrep -af 'gtk3-widget-factory|at-spi-bus-launcher|at-spi2-registryd' 2>/dev/null || true)"
printf '%s\n' "$leftover" "$extra" | sed '/^$/d' >&2
[ -z "$leftover" ] || fail "processes survived: $leftover"
[ -z "$extra" ] || fail "a11y/app processes survived: $extra"

if [ -n "$FAIL" ]; then
  echo "SMOKE FAIL" >&2
  exit 1
fi
echo "SMOKE PASS"
