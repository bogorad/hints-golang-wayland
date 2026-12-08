// Command hints-golang-wayland shows key hints over the focused Sway window
// and clicks the chosen element.
package main

import (
	"os"

	"github.com/bogorad/hints-golang-wayland/internal/cli"
)

func main() {
	os.Exit(cli.Execute())
}
