// Command smoke-state prints the AT-SPI CHECKED and CHECKABLE states of one
// element. Test helper for the smoke script.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/godbus/dbus/v5"

	"github.com/bogorad/hints-golang-wayland/internal/atspi"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: smoke-state <bus-name> <object-path>")
		os.Exit(2)
	}
	ctx := context.Background()
	addr, err := atspi.BusAddress(ctx)
	if err != nil {
		fail(err)
	}
	conn, err := atspi.Dial(addr, atspi.PerCallTimeout)
	if err != nil {
		fail(err)
	}
	defer conn.Close()
	st, err := conn.State(ctx, atspi.Ref{Name: os.Args[1], Path: dbus.ObjectPath(os.Args[2])})
	if err != nil {
		fail(err)
	}
	fmt.Printf("checked=%d checkable=%d\n", boolInt(atspi.HasState(st, atspi.StateChecked)), boolInt(atspi.HasState(st, atspi.StateCheckable)))
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "smoke-state:", err)
	os.Exit(2)
}
