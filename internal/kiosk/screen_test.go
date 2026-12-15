package kiosk

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"
)

// What is scanned or typed is looked up as it stands, unless it is the
// address of an asset's page or scan page on this server, which is that
// asset: so labels that carry an address work as those that carry a code.
func TestAScannedAddressOfThisServerIsItsAsset(t *testing.T) {
	const base = "https://bam.example.org"
	for line, want := range map[string]string{
		"WM-0042": "WM-0042",
		"https://bam.example.org/assets/0e0d2b27-b48f": "0e0d2b27-b48f",
		"https://bam.example.org/scan/0e0d2b27-b48f":   "0e0d2b27-b48f",
		"https://bam.example.org/scan/WM-0042":         "WM-0042",
		"https://BAM.example.org/assets/abc":           "abc",
		// Another server's is no asset of this one: a code, as it stands.
		"https://bam.elsewhere.org/assets/abc": "https://bam.elsewhere.org/assets/abc",
		// Nor is any other page of this one, or an address with more to it.
		"https://bam.example.org/flows":             "https://bam.example.org/flows",
		"https://bam.example.org/assets/abc/photos": "https://bam.example.org/assets/abc/photos",
		"https://bam.example.org/assets/":           "https://bam.example.org/assets/",
		"/assets/abc":                               "/assets/abc",
		"04:A2:3B:1C":                               "04:A2:3B:1C",
	} {
		if got := scanned(base, line); got != want {
			t.Errorf("scanned(%q) = %q, want %q", line, got, want)
		}
	}
	// A server at a path of its own.
	if got := scanned("https://example.org/bam/", "https://example.org/bam/assets/abc"); got != "abc" {
		t.Errorf("under a path: %q", got)
	}
}

// A terminal that shows only ASCII is given letters without their marks,
// plain quotes and dashes, and "?" for what has no such form; one that
// shows more is given the text as it is.
func TestTextIsShownAsTheTerminalCan(t *testing.T) {
	const in = "Zoë’s “café” – 4.7µF, 10kΩ, naïve Łódź… 日本"
	ascii := &Screen{ASCII: true}
	if got, want := ascii.text(in), `Zoe's "cafe" - 4.7uF, 10kohm, naive Lodz... ??`; got != want {
		t.Errorf("as ASCII: %q, want %q", got, want)
	}
	for _, r := range ascii.text(in) {
		if r > 0x7e {
			t.Fatalf("as ASCII, it still holds %q", r)
		}
	}
	if got := (&Screen{}).text(in); got != in {
		t.Errorf("as it is: %q", got)
	}
}

// Text is wrapped at spaces to the screen's width, a word wider than a
// line is cut rather than lost, and a page that does not fit says how
// much of it is not shown, keeping its question on the last line.
func TestAPageFitsItsScreen(t *testing.T) {
	got := wrap("one two three four five six seven eight nine ten", 14, 0)
	want := []string{"one two three", "four five six", "seven eight", "nine ten"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("wrapped: %q, want %q", got, want)
	}
	if got := wrap("abcdefghijklmnopqrstuvwxyz ok", 10, 0); strings.Join(got, "|") != "abcdefghij|klmnopqrst|uvwxyz ok" {
		t.Errorf("a word wider than the line: %q", got)
	}
	for _, l := range wrap(strings.Repeat("word ", 200), 80, 0) {
		if len(l) > 80 {
			t.Fatalf("a line of %d", len(l))
		}
	}

	var out bytes.Buffer
	s := &Screen{Out: &out, Width: 40, Height: 10, Clear: "<clear>"}
	p := page{head: "Leave something", right: "step 2 of 3", ask: "> "}
	for i := 1; i <= 9; i++ {
		p.item(s.Width, i, "Thing "+itoa(i))
	}
	s.Draw(p)
	lines := strings.Split(out.String(), "\n")
	if lines[0] != "<clear>Leave something"+strings.Repeat(" ", 14)+"step 2 of 3" || len(lines[0]) != len("<clear>")+40 || lines[1] != strings.Repeat("-", 40) {
		t.Errorf("its heading:\n%s\n%s", lines[0], lines[1])
	}
	// Ten rows: heading, rule, six lines of the nine with the last saying
	// what is left out, a blank, and the question.
	if len(lines) != 10 || lines[7] != "... and 4 more line(s)" || lines[8] != "" || lines[9] != "> " {
		t.Errorf("drawn in %d rows:\n%s", len(lines), out.String())
	}
	// With no way to clear it, a screen's worth of blank lines does.
	out.Reset()
	s.Clear = ""
	s.Draw(page{head: "BAM!", ask: "> "})
	if !strings.HasPrefix(out.String(), strings.Repeat("\n", 10)+"BAM!\n") {
		t.Errorf("with nothing to clear it with: %q", out.String())
	}
}

// A line is what was typed, trimmed and without control characters; Esc
// and an interrupt give up; nothing typed for the time waited is being
// left alone; and the terminal going away is the end.
func TestInputIsALineOrAReasonThereIsNone(t *testing.T) {
	r, w := io.Pipe()
	interrupt := make(chan struct{}, 1)
	in := NewInput(r, interrupt)
	ctx := context.Background()
	go func() { _, _ = io.WriteString(w, "  WM-0042\r\n\x1b\n\n") }()
	if line, what := in.Next(ctx, 5*time.Second); what != gotLine || line != "WM-0042" {
		t.Fatalf("a scanned line: %q %d", line, what)
	}
	if _, what := in.Next(ctx, 5*time.Second); what != gaveUp {
		t.Fatalf("Esc and Enter: %d", what)
	}
	if line, what := in.Next(ctx, 5*time.Second); what != gotLine || line != "" {
		t.Fatalf("Enter alone: %q %d", line, what)
	}
	started := time.Now()
	if _, what := in.Next(ctx, 50*time.Millisecond); what != leftAlone || time.Since(started) < 50*time.Millisecond {
		t.Fatalf("left alone: %d after %s", what, time.Since(started))
	}
	interrupt <- struct{}{}
	if _, what := in.Next(ctx, 5*time.Second); what != gaveUp {
		t.Fatalf("an interrupt: %d", what)
	}
	w.Close()
	if _, what := in.Next(ctx, 5*time.Second); what != closed {
		t.Fatalf("the terminal gone: %d", what)
	}
	done, cancel := context.WithCancel(ctx)
	cancel()
	if _, what := NewInput(strings.NewReader(""), nil).Next(done, 0); what != closed {
		t.Fatalf("stopped: %d", what)
	}
}
