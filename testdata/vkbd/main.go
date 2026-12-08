// Command vkbd is a smoke-test helper. It holds one zwp_virtual_keyboard_v1
// device so a headless seat reports the keyboard capability, letting the
// overlay create a wl_keyboard and receive keys typed by wtype. Test only.
package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/vcaesar/go-wayland/client"
	wlr_virtual_keyboard "github.com/vcaesar/go-wayland/wlr/virtual-keyboard-v1"
	"golang.org/x/sys/unix"
)

const keymapText = `xkb_keymap {
	xkb_keycodes { include "evdev+aliases(qwerty)" };
	xkb_types { include "complete" };
	xkb_compatibility { include "complete" };
	xkb_symbols { include "pc+us+inet(evdev)" };
};
`

func main() {
	display, err := client.Connect("")
	if err != nil {
		fail("connect", err)
	}
	reg, err := display.GetRegistry()
	if err != nil {
		fail("registry", err)
	}
	var seat *client.Seat
	var mgr *wlr_virtual_keyboard.VirtualKeyboardManager
	reg.SetGlobalHandler(func(e client.RegistryGlobalEvent) {
		switch e.Interface {
		case client.SeatInterfaceName:
			seat = client.NewSeat(display.Context())
			_ = reg.Bind(e.Name, e.Interface, e.Version, seat)
		case wlr_virtual_keyboard.VirtualKeyboardManagerInterfaceName:
			mgr = wlr_virtual_keyboard.NewVirtualKeyboardManager(display.Context())
			_ = reg.Bind(e.Name, e.Interface, e.Version, mgr)
		}
	})
	if err := display.Roundtrip(); err != nil {
		fail("roundtrip", err)
	}
	if seat == nil || mgr == nil {
		fail("globals", fmt.Errorf("seat or virtual keyboard manager missing"))
	}
	vk, err := mgr.CreateVirtualKeyboard(seat)
	if err != nil {
		fail("create keyboard", err)
	}
	data := append([]byte(keymapText), 0)
	fd, err := memfdFromBytes(data)
	if err != nil {
		fail("memfd", err)
	}
	if err := vk.Keymap(1, fd, uint32(len(data))); err != nil {
		fail("keymap", err)
	}
	_ = unix.Close(fd)
	if err := display.Roundtrip(); err != nil {
		fail("roundtrip2", err)
	}
	fmt.Fprintln(os.Stderr, "vkbd: holding keyboard")

	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	<-ch
}

func memfdFromBytes(b []byte) (int, error) {
	fd, err := unix.MemfdCreate("vkbd-keymap", unix.MFD_CLOEXEC)
	if err != nil {
		return -1, err
	}
	if err := unix.Ftruncate(fd, int64(len(b))); err != nil {
		unix.Close(fd)
		return -1, err
	}
	if _, err := unix.Write(fd, b); err != nil {
		unix.Close(fd)
		return -1, err
	}
	return fd, nil
}

func fail(what string, err error) {
	fmt.Fprintf(os.Stderr, "vkbd: %s: %v\n", what, err)
	os.Exit(2)
}
