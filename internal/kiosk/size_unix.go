//go:build unix

package kiosk

import (
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// terminalSize is the size the terminal out is says it has, in columns
// and rows, or zeros where out is no terminal or does not say.
func terminalSize(out io.Writer) (cols, rows int) {
	f, ok := out.(*os.File)
	if !ok {
		return 0, 0
	}
	ws, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return 0, 0
	}
	return int(ws.Col), int(ws.Row)
}
