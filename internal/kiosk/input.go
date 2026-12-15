package kiosk

import (
	"bufio"
	"context"
	"io"
	"strings"
	"time"
)

// What a wait for a line ends with.
const (
	gotLine = iota
	// leftAlone is nothing typed for as long as the kiosk waits.
	leftAlone
	// gaveUp is Esc and Enter, or an interrupt: whoever is there is done
	// with what they were doing.
	gaveUp
	// closed is the terminal gone: nothing more will be typed.
	closed
)

// Input is what is typed at the kiosk, a line at a time: a scanner that
// types and ends with Enter is a line like any other.
type Input struct {
	lines     chan string
	done      chan struct{}
	interrupt <-chan struct{}
}

// NewInput reads lines from r until it ends. interrupt, if given, is the
// terminal's interrupt key, which gives up what is under way.
func NewInput(r io.Reader, interrupt <-chan struct{}) *Input {
	in := &Input{lines: make(chan string), done: make(chan struct{}), interrupt: interrupt}
	go func() {
		defer close(in.done)
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
		for sc.Scan() {
			in.lines <- sc.Text()
		}
	}()
	return in
}

// Next waits for a line for as long as idle, or for ever when idle is 0.
// The line comes trimmed, of spaces and of whatever is not printable.
func (in *Input) Next(ctx context.Context, idle time.Duration) (string, int) {
	var timeout <-chan time.Time
	if idle > 0 {
		t := time.NewTimer(idle)
		defer t.Stop()
		timeout = t.C
	}
	select {
	case line := <-in.lines:
		// Esc, then Enter: the key a terminal has for "never mind".
		if strings.ContainsRune(line, 0x1b) {
			return "", gaveUp
		}
		return clean(line), gotLine
	case <-in.done:
		return "", closed
	case <-in.interrupt:
		return "", gaveUp
	case <-timeout:
		return "", leftAlone
	case <-ctx.Done():
		return "", closed
	}
}

// clean is a line as it was meant: without the control characters a
// scanner or a terminal may add, and without spaces at its ends.
func clean(line string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, line))
}
