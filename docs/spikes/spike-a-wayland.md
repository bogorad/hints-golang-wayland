# Spike A result: Go Wayland binding

> Spike code was deleted on 2026-12-08 after the product code replaced it.
> Only this report remains. The commands below refer to the deleted code.

Date: 2026-12-08. Host: spino. No graphical session. All tests use a headless
Sway that this spike starts and stops. Repair round 1 applies the review
items A1 to A5.

## Binding verdict

Candidates come from ADR-0005, in order.

- Candidate 1, `github.com/vcaesar/go-wayland` v0.50.0: **works with
  limits**. It passes every Spike A exit criterion on headless Sway. The
  limits are below.
- Candidate 2 (`sysc-wayland`), candidate 3 (hand-written wire code), and
  candidate 4 (cgo): **not tried**. The order says stop at the first
  candidate that passes. Candidate 1 passed.

### Candidate 1 limits

- The dispatch loop reads on one goroutine only. The library states this
  in `client/context.go:26-31`.
- Object-creating requests must run on one goroutine. The id is allocated
  and written under separate locks. The library states this in
  `client/context.go:29-31`.
- The caller owns received file descriptors. The keymap handler must close
  the fd. The library does this only when no handler is set
  (`client/client.go:6246-6249`).
- The library is thin and young. The project treats it as owned code
  (ADR-0005). The audit below shows the fd and `delete_id` code is correct.

## Audit of candidate 1

- File-descriptor passing, send side: `wl_shm.create_pool` passes the pool
  fd with `unix.UnixRights` at `client/client.go:742-758`. `wl_keyboard`
  and `wl_shm` fd events are declared with `FdEvents`
  (`client/client.go:6239`, `client/context.go:22`). The virtual keyboard
  `keymap` request also passes an fd with `unix.UnixRights`
  (`client/client.go:1962`).
- File-descriptor passing, receive side: each read appends received fds to
  a queue (`client/event.go:60-69`). `popFd` hands the oldest fd to the
  event that owns it (`client/context.go:219`). The dispatch path gives an
  fd only to an `FdEventer` whose opcode bit is set
  (`client/context.go:208-214`). Truncated control messages are an error
  (`client/event.go:76`).
- `delete_id` handling: the context keeps `zombies`, `deleted`, and a
  reuse `free` list (`client/context.go:32-41`). `wl_display.delete_id`
  is handled in dispatch (`client/context.go:187-189`). `deleteID`
  promotes a zombie or marks a registered id (`client/context.go:111-122`).
  `release` returns client ids to the LIFO free list
  (`client/context.go:124-129`). Events for a destroyed id close their fd
  instead of erroring (`client/context.go:190-198`).
- Dispatch-loop concurrency: registering, lookup, and writing use mutexes
  (`client/context.go:32-49`). Reading must be single-goroutine
  (`client/context.go:26-28`). A zombie fd is closed, never leaked
  (`client/context.go:192-196`).
- Live evidence: this spike received a real xkb keymap fd, format 1,
  size 35730 bytes (its own test keymap), on all three scenarios. It
  received shm buffer releases and destroyed every buffer and pool. The
  server accepted the shm pool fd and mapped the solid buffer. See the JSON
  log events `keymap_event`, `buffer_release`, `buffer_destroyed`, and
  `map`.

## Repair round 1 changes

- A1: the inhibitor `active` event arrives right after the inhibitor
  object is created (about `t_us` 4089, while the first buffer map is at
  about `t_us` 10230 in the scale 1 run). Sway sends it on creation, before
  any surface commit. This spike keeps the log line but labels it
  `sent_on_creation_not_a_grab_signal`. The grab signal is
  `wl_keyboard.enter` plus the binding-suppression check.
- A2: the harness now proves binding suppression with a key sent from a
  separate `wtype` virtual-keyboard client (see below).
- A3: all timing is in microseconds (`t_us`, signed). The code records the
  first map and the first `wl_keyboard.enter` only. Later configures do not
  overwrite them.
- A4: the shm pool is destroyed right after `CreateBuffer`. An old buffer
  is retired and destroyed after its release event (or at once if it is
  already released). The summary shows the created and destroyed counts
  balance.
- A5: the landing check uses three points, including off-centre points, and
  a second headless output with a non-zero layout origin.

## Measured numbers

All numbers are in microseconds. "Map" is the first buffer commit. "Commit"
is the first bufferless surface commit. The 300 ms target is on map to
`wl_keyboard.enter`. The inhibitor number is not a grab measure (A1).

| Scenario | Output size | map to first kb.enter | commit to kb.enter | kb enter count | fractional scale | pools (made/destroyed) | buffers (made/destroyed) |
|---|---|---|---|---|---|---|---|
| scale 1.0 | 1920x1080 | 156 us | 6401 us | 1 | 120 | 3/3 | 3/3 |
| scale 1.5 | 1280x720 | 100 us | 4118 us | 1 | 180 | 3/3 | 3/3 |
| dual | HEADLESS-2 1280x720 at (1920,0) | 149 us | 6586 us | 1 | 120 | 3/3 | 3/3 |

All three are far below the 300 ms target. `wl_keyboard.enter` arrives about
0.1 ms after the map. The inhibitor `active` event arrives about 6 ms before
the map, because Sway sends it on creation. It is not the grab signal.

### Landing check

The expected local point is computed independently: `local = global - output
origin`. The motion uses the layout box `x = (gx - box.x) * 120`, `x_extent
= box.width * 120`. The overlay then reports its surface-local `wl_pointer`
coordinate. A point passes if it is within 1 logical pixel.

| Scenario | sent global | expected local | received local | pass |
|---|---|---|---|---|
| scale 1.0 | (960,540) | (960,540) | (960,540) | yes |
| scale 1.0 | (101,203) | (101,203) | (101,203) | yes |
| scale 1.0 | (1913,1075) | (1913,1075) | (1913,1075) | yes |
| scale 1.5 | (640,360) | (640,360) | (640,360) | yes |
| scale 1.5 | (101,203) | (101,203) | (101,203) | yes |
| scale 1.5 | (1273,715) | (1273,715) | (1273,715) | yes |
| dual | (2560,360) | (640,360) | (640,360) | yes |
| dual | (2021,203) | (101,203) | (101,203) | yes |
| dual | (3193,715) | (1273,715) | (1273,715) | yes |

For the dual run the layout box is origin (0,0), size 3200x1080. The target
output HEADLESS-2 sits at (1920,0). The sent motion for the (101,203) point
is `x=242520`, `x_extent=384000`. That is exactly `(1920+101)*120` and
`3200*120`.

Limit: this spike proves the click is **sent**, not **received**. No
application window receives the button. Spike C confirms reception.

## Binding-suppression proof (A2)

The Sway test config binds `F9`, `F10`, and `F11` to `exec true`. The
harness sends each key from a separate `wtype` virtual-keyboard client:

- F9 before the grab. Expect one IPC `binding` event.
- F10 during the grab, while the overlay holds exclusive keyboard for about
  3 s. Expect no `binding` event.
- F11 after the grab is released. Expect one `binding` event.

Result in every scenario: `binding_before_F9=1 binding_during_F10=0
binding_after_F11=1`. So the shortcuts inhibitor suppresses Sway bindings
while the overlay holds the keyboard focus, and releases them again after
the grab.

Root cause of the earlier false negative: the first attempt ran `swaymsg -t
subscribe` without `-m`. That form exits after the first event, so later
bindings were not seen. The harness now uses `swaymsg -m -t subscribe
'["window","workspace","binding","input"]'`. The first attempt also used
`nop` bindings, which Sway does not report as `binding` runs; the config now
uses `exec true`.

## Sway IPC events from the grab and release

The harness subscribed to `window`, `workspace`, `binding`, and `input`
during the whole run.

- During the grab: no `binding` event (F10 was suppressed). No `window` or
  `workspace` event.
- At the release: one `binding` event for F11. No `window` or `workspace`
  event.
- The `input` "removed" events are the test-only `wtype` and spike virtual
  keyboard and pointer devices. They are test devices, not the grab.

## Headless check

- Layer shell: works. One overlay-layer surface, all four anchors,
  exclusive zone -1, exclusive keyboard interactivity, namespace
  `hints-golang-wayland`. The configure size equals the output logical size
  at scale 1.0, 1.5, and on the offset second output.
- Virtual pointer: works. Every `motion_absolute`, including off-centre
  points and a non-zero layout origin, reached the overlay at the expected
  point within 1 logical pixel.
- Shortcuts inhibitor: works. It suppresses bindings during the grab and the
  bindings return after release. The `active` event is sent on creation, so
  it is not used as the grab signal.
- Fractional scale: works. The manager is present and the preferred-scale
  event is `scale_120=120` at scale 1.0 and `scale_120=180` at scale 1.5.
- Headless seat capabilities: a bare headless Sway has no pointer or
  keyboard capability. `wl_seat.get_pointer` is then a protocol error. The
  spike makes a test-only virtual pointer and virtual keyboard first. They
  do not ship (ADR-0004: test harness only).

## Reproduce

```
cd spikes/a-wayland
gofmt -l . && go vet ./... && go test ./...
./run-headless.sh scale1
./run-headless.sh scale15
./run-headless.sh dual
```

`run-headless.sh` makes a private `XDG_RUNTIME_DIR`, starts headless Sway
under `timeout 90`, sets only its own `WAYLAND_DISPLAY`, builds the spike,
subscribes to Sway IPC, sends F9/F10/F11 with `wtype` from a separate
client, runs the spike under `timeout 20`, then kills Sway and the
subscriber. It needs `~/.local/bin/nix-do` for `sway`, `swaymsg`, and
`wtype`. The default grab hold is 3 s; override with `GRAB_HOLD=3s`.

## Not done, and why

- Fallback candidates 2 to 4: not tried. Candidate 1 passed, so the order
  says stop.
- cgo: not tried. Not needed.
- Click reception: not tested here. This spike only proves the click is
  sent. Spike C confirms reception.
- Descriptor-leak stress test: not done. The audit shows correct fd
  ownership in code, and one run showed clean buffer release and keymap fd
  handoff. A long churn run and `/proc` fd count were not measured.
- `delete_id` stress test: not done. It is audited by code reading only.
- Window deactivation or popup close by the grab: not tested. There is no
  other window in this headless run. Spike B and the integration gate cover
  focused-window behavior.
