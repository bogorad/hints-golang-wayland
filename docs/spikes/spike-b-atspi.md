# Spike B — AT-SPI over D-Bus from Go: Result

> Spike code was deleted on 2026-12-08 after the product code replaced it.
> Only this report remains. The commands below refer to the deleted code.

## Verdict

**Works with limits.**

The Go probe finds the accessibility bus, matches the focused Sway window,
and reads the tree with no cgo and no libatspi. All three query paths work on
GTK3. GTK4 has no Collection interface, and its Cache is lazy: it shows 2
items cold and 277 items after a tree walk. A cache-first query alone sees
almost nothing on GTK4.

Cold and warm snapshots are now timed apart. The cold first snapshot is a live
parallel tree walk. Warm snapshots are the Cache path. On both toolkits the
p95 is well under the 1500 ms target. No call timed out. A stopped app forced
86 to 126 per-call timeouts with the 16-call in-flight limit held. A killed
app gave a partial result, with no hang and no panic.

## Environment

- Host spino, no graphical session. Everything ran in a private
  `dbus-run-session` with a private `XDG_RUNTIME_DIR` under `$TMPDIR`, a
  headless Sway at 2560x1600 (`WLR_BACKENDS=headless`, `WLR_RENDERER=pixman`),
  and a private AT-SPI bus from `at-spi-bus-launcher`.
- Software: Go 1.27.4, `godbus/dbus/v5` v5.2.4, Sway 1.12, at-spi2-core
  2.62.1, GTK3 3.24.52, GTK4 4.24.1.
- Test apps: `gtk3-widget-factory` and `gtk4-widget-factory`. Content is
  synthetic. Logs hold counts, roles, states, and rectangles only.

## Results per toolkit

Counts are the filtered element set for one window before hygiene, so the
paths compare like with like. "Cold" is one live parallel walk. "Warm cache"
and "warm walk" are 20 and 5 timed runs. Target p95 is 1500 ms.

| Toolkit | Cache | Collection | Cache / Collection / Walk | Set agreement | GetAccessibleAtPoint | Cold | Warm cache p50/p95 | Warm walk p50/p95 | PID |
|---|---|---|---|---|---|---|---|---|---|
| GTK3 3.24.52 | yes, signature new, 236 items cold = warm | yes | 64 / 86 / 86 | Cache vs Walk differ by 22. Collection = Walk. | yes, 3 of 3 return the element itself | 49 ms | 17.0 / 49.2 ms | 46.6 / 66.3 ms | yes |
| GTK4 4.24.1 | yes, signature new, 2 items cold, 277 warm | no, `org.a11y.atspi.Collection` absent | 126 / n/a / 126 | Cache = Walk (difference 0). Collection absent. | yes, 2 return a descendant, 1 returns the element | 86.7 ms | 21.4 / 33.2 ms | 73.4 / 93.7 ms | yes |
| Qt | skipped | skipped | n/a | n/a | n/a | n/a | n/a | n/a | n/a |
| Chromium | skipped | skipped | n/a | n/a | n/a | n/a | n/a | n/a | n/a |
| Firefox | skipped | skipped | n/a | n/a | n/a | n/a | n/a | n/a | n/a |

Additional GTK3 cache counts: 236 items, 51 dropped as not in the frame
subtree, 55 dropped by role, 65 dropped by state, 64 kept. GTK4 cache counts:
275 candidates, 128 dropped by role, 21 by state, 126 kept, 5 dropped by
hygiene.

Every live run matched exactly one frame by PID, name, and size, with a zero
residual after the margin. No run was ambiguous.

### Count difference from the review

The review numbers (GTK3 65/87/87, GTK4 warm cache 281) came from a 1280x800
run with the old match rule. At 1280x800 the GTK3 frame is larger than the
output (1415x816 against content 1276x773), so the corrected rule rejects it
as over tolerance and that window cannot be counted. At 2560x1600 the counts
are 64/86/86 and the GTK4 warm cache is 277. The small difference follows the
output and window size. The GTK3 cache gap of 22 elements is unchanged.

## Frame match and margins

The match rejects a candidate when `abs(frame - (content + margin))` exceeds
the tolerance of 2 px on either axis. The margin is keyed by toolkit major
version and Sway border mode:

| Toolkit | Border `normal` | Border `csd` |
|---|---|---|
| GTK3 | 40 x 40 | 52 x 52 |
| GTK4 | 0 x 0 | 0 x 0 |

All four live runs (GTK3 and GTK4, tiled and floating) passed with a zero
residual. A 1280x800 smoke run was rejected because the clipped frame is over
tolerance. Unit tests cover the reject, the accept-with-margin, and the
wrong-border reject.

## Extents coordinate notes

Raw numbers. No conclusion follows from them here. All are WINDOW extents.

- GTK3 tiled, Sway `normal`: Sway rect 2560x1575, content 2556x1573, frame
  2596x1613, margin 40x40, residual 0.
- GTK3 floating, Sway `csd`: content 1375x776, frame 1427x828, margin 52x52,
  residual 0.
- GTK4 tiled, Sway `normal`: content 2556x1573, frame 2556x1573, margin 0.
- GTK4 floating, Sway `csd`: content 1666x869, frame 1666x869, margin 0.
- `GetAccessibleAtPoint` centres: GTK3 (1176, 43), (1297, 43), (1419, 43) all
  return the element. GTK4 (2529, 23) and (1138, 23) return a descendant;
  (1121, 18) returns the element. The largest GTK4 x value is inside the
  2556 px content width.

## Parallel walk, timeout, and kill

- Walk and cold-walk calls run through one limiter. The peak in-flight count
  was 16 on every path. The per-call timeout is 250 ms.
- Forced timeout, GTK3: the probe stopped the real app, then ran 86 parallel
  `GetExtents` calls. Result: 86 timeouts, peak 16, 1504 ms (about six
  batches of 250 ms).
- Forced timeout, GTK4: 126 timeouts, peak 16, 2004 ms (about eight batches).
- Mid-walk kill, GTK3: the probe killed the real app during the walk. Result:
  killed true, 62 partial survivors, no panic, no hang, 34 ms.

## Reproduce

Use a private scratch `TMPDIR`. `testdata/run.sh` rebuilds the probe, starts a
headless Sway at `OUTPUT_RES` (default 2560x1600), starts the AT-SPI bus,
confirms `org.a11y.Bus.GetAddress`, starts an AT event listener and one app,
then runs the probe. A trap with per-process `timeout` kills every process it
starts.

GTK3:

    export SYSTEM_FLAKE=/persist/nix-config/nx-ago-testing
    export TMPDIR=/path/to/scratch
    export XDG_RUNTIME_DIR=$TMPDIR/run; mkdir -m700 -p $XDG_RUNTIME_DIR
    timeout 300 nix --accept-flake-config shell \
      "$SYSTEM_FLAKE#unstable.sway" "$SYSTEM_FLAKE#unstable.dbus" \
      "$SYSTEM_FLAKE#unstable.at-spi2-core" "$SYSTEM_FLAKE#unstable.gtk3.dev" \
      --command bash -c \
      'timeout 200 dbus-run-session -- bash spikes/b-atspi/testdata/run.sh gtk3 20'

GTK4 needs `gdk-pixbuf` SVG loaders and the gstreamer plugins:

    timeout 300 nix --accept-flake-config shell \
      "$SYSTEM_FLAKE#unstable.sway" "$SYSTEM_FLAKE#unstable.dbus" \
      "$SYSTEM_FLAKE#unstable.at-spi2-core" "$SYSTEM_FLAKE#unstable.gtk4.dev" \
      "$SYSTEM_FLAKE#unstable.gdk-pixbuf" "$SYSTEM_FLAKE#unstable.gdk-pixbuf.dev" \
      "$SYSTEM_FLAKE#unstable.librsvg" \
      "$SYSTEM_FLAKE#unstable.gst_all_1.gstreamer" \
      "$SYSTEM_FLAKE#unstable.gst_all_1.gst-plugins-base" \
      "$SYSTEM_FLAKE#unstable.gst_all_1.gst-plugins-good" \
      --command bash -c '
        outg=$(nix --accept-flake-config eval --raw "$SYSTEM_FLAKE#unstable.gst_all_1.gst-plugins-base.outPath")
        outgo=$(nix --accept-flake-config eval --raw "$SYSTEM_FLAKE#unstable.gst_all_1.gst-plugins-good.outPath")
        outu=$(nix --accept-flake-config eval --raw "$SYSTEM_FLAKE#unstable.gst_all_1.gstreamer.outPath")
        export GST_PLUGIN_SYSTEM_PATH_1_0="$outu/lib/gstreamer-1.0:$outg/lib/gstreamer-1.0:$outgo/lib/gstreamer-1.0"
        export LD_LIBRARY_PATH="$outg/lib:$outgo/lib:${LD_LIBRARY_PATH:-}"
        timeout 200 dbus-run-session -- bash spikes/b-atspi/testdata/run.sh gtk4 20'

Env knobs: `FLOAT=1` floats the window; `KILL=1` kills the app mid-walk;
`FREEZE=1` stops the app during one call; `OUTPUT_RES` sets the output size.

Checks:

    cd spikes/b-atspi && gofmt -l . && go vet ./... && go test ./...

## Unit tests

`internal/query/rules_test.go` covers the match rule (unique match, wrong PID,
wrong name, empty frame name, tie, nearest, no candidates, over-tolerance
reject, accept with margin, wrong-border reject), the margin table, the
ancestor rule, and hygiene (zero-area drop, centre-outside drop, partial clamp,
duplicate drop, top-to-bottom then left-to-right order, count cap).
`internal/atspi/cache_test.go` covers the current signature and, with a
synthetic reply, the legacy Cache signature. No live toolkit used the legacy
signature.

## Not done

- Large tree (about 5,000 objects): not done in this spike; the operator tests
  it interactively.
- Modal/banner hit test: not done. Opening a widget-factory dialog
  deterministically needs AT-SPI Action support, which this probe does not
  have. This was not quick to add.
- Firefox: skipped. Firefox 161.0.1 starts, but headless mode maps no window
  in the Sway tree, so the PID and window match cannot run.
- Flatpak PID: not done. Flatpak is not available. A sandboxed app reports
  the helper PID, not the app PID. This needs a separate test.
- Reactivation signal: not done. `-events` and `-listen` exist, but an
  event-triggered re-snapshot was not exercised.
- Qt and Chromium: skipped. No small deterministic sample app is cheap here.
