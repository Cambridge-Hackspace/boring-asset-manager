package kiosk

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// glass is a terminal's screen as these tests read it: what a framed page
// leaves on each row, where it left the cursor, and what was reversed. It
// knows only what a framed page writes: the clear it was given, placing
// the cursor, reversing and restoring colors, and text. Anything else
// fails the test, so a page cannot lean on something no test looks at.
type glass struct {
	rows      [][]rune
	reversed  [][]bool
	row, col  int // the cursor, from 1
	overran   bool
	scrolled  bool
	cleared   int
	unhandled []string
}

var escape = regexp.MustCompile(`^\x1b\[([0-9;]*)([A-Za-z])`)

func show(t *testing.T, out string, clear string, cols, rows int) *glass {
	t.Helper()
	g := &glass{row: 1, col: 1}
	for r := 0; r < rows; r++ {
		g.rows = append(g.rows, []rune(strings.Repeat(" ", cols)))
		g.reversed = append(g.reversed, make([]bool, cols))
	}
	rev := false
	for len(out) > 0 {
		switch {
		case strings.HasPrefix(out, clear):
			out = out[len(clear):]
			g.cleared++
			for r := range g.rows {
				g.rows[r] = []rune(strings.Repeat(" ", cols))
				g.reversed[r] = make([]bool, cols)
			}
			g.row, g.col = 1, 1
		case out[0] == 0x1b:
			m := escape.FindStringSubmatch(out)
			if m == nil {
				t.Fatalf("an escape this glass does not know: %q", out[:min(len(out), 12)])
			}
			out = out[len(m[0]):]
			switch m[2] {
			case "H":
				at := strings.Split(m[1], ";")
				if len(at) != 2 {
					t.Fatalf("placing the cursor with %q", m[1])
				}
				g.row, _ = strconv.Atoi(at[0])
				g.col, _ = strconv.Atoi(at[1])
				if g.row < 1 || g.row > rows || g.col < 1 || g.col > cols {
					t.Fatalf("the cursor placed at %d,%d on a screen of %d by %d", g.row, g.col, cols, rows)
				}
			case "m":
				switch m[1] {
				case "7":
					rev = true
				case "0":
					rev = false
				default:
					g.unhandled = append(g.unhandled, m[0])
				}
			default:
				g.unhandled = append(g.unhandled, m[0])
			}
		case out[0] == '\n':
			out = out[1:]
			g.scrolled = g.scrolled || g.row == rows
			g.row, g.col = min(g.row+1, rows), 1
		default:
			r := []rune(out)[0]
			out = out[len(string(r)):]
			if g.col > cols {
				g.overran = true
				continue
			}
			g.rows[g.row-1][g.col-1], g.reversed[g.row-1][g.col-1] = r, rev
			g.col++
		}
	}
	if rev {
		t.Errorf("the page ends with its colors still reversed")
	}
	if len(g.unhandled) > 0 {
		t.Errorf("escapes no test looks at: %q", g.unhandled)
	}
	return g
}

func (g *glass) line(row int) string { return strings.TrimRight(string(g.rows[row-1]), " ") }

const ansiClear = "\x1b[H\x1b[2J"

// A framed page fills its terminal (#425): the heading in a bar across the
// top, the page in a column in the middle of a wide screen, what it asks
// on the third row from the bottom with the cursor after it, and its help
// on the last row. Nothing reaches the last column or scrolls the screen.
func TestAFramedPageFillsItsTerminal(t *testing.T) {
	var out bytes.Buffer
	s := &Screen{Out: &out, Clear: ansiClear, Frame: true}
	s.fit(170, 48)
	if s.Width != 96 || s.Height != 48 {
		t.Fatalf("on 170 by 48 a page has %d by %d", s.Width, s.Height)
	}
	p := page{head: "Leave something", right: "step 2 of 3", ask: "> ", foot: "Esc, then Enter, gives this up."}
	p.add(s.Width, "What is it?")
	p.item(s.Width, 1, "A board")
	s.Draw(p)
	g := show(t, out.String(), ansiClear, 170, 48)
	if g.cleared != 1 || g.overran || g.scrolled {
		t.Fatalf("cleared %d times, overran %v, scrolled %v", g.cleared, g.overran, g.scrolled)
	}
	// The column: 96 wide, in the middle, so from column 38 to 133.
	const left, right = 38, 133
	bar := string(g.rows[0])
	if strings.Index(bar, "Leave something") != left-1 || strings.Index(bar, "step 2 of 3")+len("step 2 of 3") != right {
		t.Errorf("the bar: %q", g.line(1))
	}
	// Reversed from the first column to the one before the last, and
	// nowhere else.
	for r := range g.reversed {
		for c, rev := range g.reversed[r] {
			if want := r == 0 && c < 169; rev != want {
				t.Fatalf("row %d column %d reversed %v", r+1, c+1, rev)
			}
		}
	}
	margin := strings.Repeat(" ", left-1)
	if g.line(2) != "" || g.line(3) != margin+"What is it?" || g.line(4) != margin+"   1  A board" {
		t.Errorf("the page:\n%q\n%q\n%q", g.line(2), g.line(3), g.line(4))
	}
	for row := 5; row <= 45; row++ {
		if g.line(row) != "" {
			t.Errorf("row %d: %q", row, g.line(row))
		}
	}
	if g.line(46) != margin+">" || g.row != 46 || g.col != left+2 {
		t.Errorf("the question: %q, with the cursor at %d,%d", g.line(46), g.row, g.col)
	}
	if g.line(47) != "" || g.line(48) != margin+"Esc, then Enter, gives this up." {
		t.Errorf("the foot:\n%q\n%q", g.line(47), g.line(48))
	}

	// On a screen no wider than a page may be, the column is the screen
	// less a margin of two each side: 85 by 24 gives 81.
	out.Reset()
	s.fit(85, 24)
	if s.Width != 81 {
		t.Fatalf("on 85 columns a page has %d", s.Width)
	}
	p = page{head: "BAM!", right: "wood-shop", ask: "> "}
	for i := 1; i <= 30; i++ {
		p.item(s.Width, i, "Thing "+itoa(i))
	}
	s.Draw(p)
	g = show(t, out.String(), ansiClear, 85, 24)
	if g.overran || g.scrolled {
		t.Fatalf("overran %v, scrolled %v", g.overran, g.scrolled)
	}
	// Rows 3 to 20 are the page's: seventeen things, and what is left out.
	if g.line(1) != "  BAM!"+strings.Repeat(" ", 81-4-9)+"wood-shop" || g.line(19) != "    17  Thing 17" || g.line(20) != "  ... and 13 more line(s)" || g.line(21) != "" {
		t.Errorf("a page too long for it:\n%q\n%q\n%q\n%q", g.line(1), g.line(19), g.line(20), g.line(21))
	}
	if g.line(22) != "  >" || g.row != 22 || g.line(24) != "" {
		t.Errorf("its question: %q at row %d; its foot %q", g.line(22), g.row, g.line(24))
	}
}

// A screen is framed only where it can be: one too small, or one asked to
// be plain, is drawn a line at a time, exactly as one that never was
// framed; and a terminal that changes size is filled again from the next
// page.
func TestAScreenIsFramedOnlyWhereItCanBe(t *testing.T) {
	p := page{head: "BAM!", right: "wood-shop", ask: "> ", foot: "help"}
	p.add(30, "Scan something.")
	draw := func(s *Screen) string {
		var out bytes.Buffer
		s.Out = &out
		s.Draw(p)
		return out.String()
	}
	plain := &Screen{Clear: ansiClear}
	plain.fit(30, 10)
	want := draw(plain)
	if strings.Contains(want, "\x1b[7m") || strings.Contains(want, "help") || !strings.HasSuffix(want, "\n\n> ") {
		t.Fatalf("plain: %q", want)
	}
	small := &Screen{Clear: ansiClear, Frame: true}
	small.fit(30, 10)
	if got := draw(small); got != want || small.Width != 30 {
		t.Errorf("too small to frame, %d wide: %q, want %q", small.Width, got, want)
	}
	// Measured before each page: it grows, and the next page is framed.
	size := [2]int{30, 10}
	small.Measure = func() (int, int) { return size[0], size[1] }
	if got := draw(small); got != want {
		t.Errorf("measured small: %q", got)
	}
	size = [2]int{60, 20}
	g := show(t, draw(small), ansiClear, 60, 20)
	if small.Width != 56 || g.line(1) != "  BAM!"+strings.Repeat(" ", 56-4-9)+"wood-shop" || g.line(18) != "  >" || g.line(20) != "  help" {
		t.Errorf("grown to 60 by 20, a page has %d:\n%q\n%q\n%q", small.Width, g.line(1), g.line(18), g.line(20))
	}
	// A size the terminal does not say leaves it as it was.
	size = [2]int{0, 0}
	draw(small)
	if small.Cols != 60 || small.Rows != 20 {
		t.Errorf("after a size of nothing: %d by %d", small.Cols, small.Rows)
	}
}

// What clears the terminal decides whether it can be framed: an ANSI
// sequence can, a form feed or nothing cannot, and plain is plain.
func TestNewScreenFramesAnANSITerminal(t *testing.T) {
	for _, c := range []struct {
		clear string
		plain bool
		frame bool
	}{
		{ansiClear, false, true},
		{ansiClear, true, false},
		{"\f", false, false},
		{"", false, false},
	} {
		if got := framedBy(c.clear, c.plain); got != c.frame {
			t.Errorf("cleared by %q, plain %v: framed %v", c.clear, c.plain, got)
		}
	}
}

// A framed page is shown as the terminal can show it, as a plain one is.
func TestAFramedPageIsShownAsTheTerminalCan(t *testing.T) {
	var out bytes.Buffer
	s := &Screen{Out: &out, Clear: ansiClear, Frame: true, ASCII: true}
	s.fit(60, 20)
	p := page{head: "Zoë’s shelf", right: "café", ask: "Naïve? ", foot: "Łódź…"}
	p.add(s.Width, "10kΩ")
	s.Draw(p)
	for _, r := range out.String() {
		if r > 0x7e {
			t.Fatalf("it still holds %q: %q", r, out.String())
		}
	}
	g := show(t, out.String(), ansiClear, 60, 20)
	if g.line(1) != "  Zoe's shelf"+strings.Repeat(" ", 56-11-4)+"cafe" || g.line(3) != "  10kohm" || g.line(18) != "  Naive?" || g.line(20) != "  Lodz..." {
		t.Errorf("as ASCII:\n%q\n%q\n%q\n%q", g.line(1), g.line(3), g.line(18), g.line(20))
	}
}

// A heading wider than the page is cut to it, in its bar, rather than
// running past the screen's edge.
func TestAFramedHeadingWiderThanThePageIsCut(t *testing.T) {
	var out bytes.Buffer
	s := &Screen{Out: &out, Clear: ansiClear, Frame: true}
	s.fit(60, 20)
	s.Draw(page{head: strings.Repeat("A very long flow name ", 6), ask: "> "})
	g := show(t, out.String(), ansiClear, 60, 20)
	if want := "  " + strings.Repeat("A very long flow name ", 6)[:56]; g.overran || g.line(1) != strings.TrimRight(want, " ") {
		t.Errorf("overran %v: %q, want %q", g.overran, g.line(1), want)
	}
}
