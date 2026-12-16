//go:build !unix

package kiosk

import "io"

// terminalSize is zeros where the terminal cannot be asked its size: the
// environment's $COLUMNS and $LINES, or 80 by 24, stand then.
func terminalSize(io.Writer) (cols, rows int) { return 0, 0 }
