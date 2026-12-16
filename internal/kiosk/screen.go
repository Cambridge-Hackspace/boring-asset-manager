package kiosk

import (
	"io"
	"os"
	"os/exec"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Screen is the terminal the kiosk draws on: one color, no mouse, and
// only what the terminal says it can do. Plain, it is drawn a line at a
// time, so a serial terminal, an emulator and a teletype all show it.
// Framed (#425), it fills the terminal: a bar across the top, the page in
// a column in the middle, the question always on the same row near the
// bottom, and a line of help under it.
type Screen struct {
	Out io.Writer
	// Width and Height are the room a page has: plain, the terminal's
	// size, 80 by 24 when it does not say; framed, the column the page
	// is set in, and the terminal's rows.
	Width, Height int
	// Frame says it is drawn framed, which takes a terminal that places
	// its cursor and reverses its colors as ANSI terminals do. Cols and
	// Rows are then the terminal's own size.
	Frame      bool
	Cols, Rows int
	// Measure, when given, is asked the terminal's size before each
	// page is drawn, so a terminal that changes size is filled again
	// from the next page. Zeros leave the size as it was.
	Measure func() (cols, rows int)
	// Clear is what clears it, as $TERM's terminfo has it; empty, a
	// screen's worth of blank lines takes its place.
	Clear string
	// ASCII says it shows nothing but ASCII: other letters are written
	// without their marks, and what has no such form as "?".
	ASCII bool
}

// widest is the widest column a framed page is set in: wider, a line is
// too long to read across, so a wide terminal has margins instead.
const widest = 96

// NewScreen is the screen the environment describes: its size as the
// terminal out is says it, or from $COLUMNS and $LINES; what clears it
// from `tput clear`, which reads $TERM's terminfo; and whether it shows
// more than ASCII from the locale. It is framed where what clears it is an
// ANSI sequence, so the terminal places its cursor as one, unless plain
// asks for a line at a time.
func NewScreen(out io.Writer, plain bool) *Screen {
	s := &Screen{Out: out}
	cols, rows := 80, 24
	if n := atoi(os.Getenv("COLUMNS")); n >= 20 {
		cols = n
	}
	if n := atoi(os.Getenv("LINES")); n >= 8 {
		rows = n
	}
	if c, r := terminalSize(out); c >= 20 && r >= 8 {
		cols, rows = c, r
		s.Measure = func() (int, int) { return terminalSize(out) }
	}
	if term := os.Getenv("TERM"); term != "" && term != "dumb" {
		if clear, err := exec.Command("tput", "clear").Output(); err == nil {
			s.Clear = string(clear)
		}
	}
	s.Frame = framedBy(s.Clear, plain)
	s.fit(cols, rows)
	locale := os.Getenv("LC_ALL")
	if locale == "" {
		locale = os.Getenv("LC_CTYPE")
	}
	if locale == "" {
		locale = os.Getenv("LANG")
	}
	locale = strings.ToLower(locale)
	s.ASCII = !strings.Contains(locale, "utf-8") && !strings.Contains(locale, "utf8")
	return s
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}

// plain are the letters and marks a terminal that shows only ASCII is
// given in place of those it cannot show.
var plain = map[rune]string{
	'“': `"`, '”': `"`, '‘': "'", '’': "'", '–': "-", '—': "-", '…': "...", '›': ">", '×': "x", '·': ".",
	'ß': "ss", 'æ': "ae", 'Æ': "AE", 'ø': "o", 'Ø': "O", 'œ': "oe", 'Œ': "OE", 'ð': "d", 'þ': "th", 'ł': "l", 'Ł': "L",
	'µ': "u", 'Ω': "ohm", '°': " deg", '±': "+/-", '€': "EUR", '£': "GBP", ' ': " ",
}

// marked are letters with a mark, by the letter without it.
var marked = map[rune]string{}

func init() {
	for letter, with := range map[rune]string{
		'a': "àáâãäåāăą", 'c': "çćĉċč", 'd': "ďđ", 'e': "èéêëēĕėęě", 'g': "ĝğġģ", 'h': "ĥ", 'i': "ìíîïĩīĭįı", 'j': "ĵ", 'k': "ķ",
		'l': "ĺļľ", 'n': "ñńņň", 'o': "òóôõöōŏő", 'r': "ŕŗř", 's': "śŝşš", 't': "ţť", 'u': "ùúûüũūŭůűų", 'w': "ŵ", 'y': "ýÿŷ", 'z': "źżž",
	} {
		for _, r := range with {
			marked[r] = string(letter)
			if up := unicode.ToUpper(r); up != r {
				marked[up] = strings.ToUpper(string(letter))
			}
		}
	}
}

// text is s as the screen can show it.
func (s *Screen) text(in string) string {
	if !s.ASCII {
		return in
	}
	var out strings.Builder
	for _, r := range in {
		switch {
		case r == '\n' || r == '\t' || (r >= 0x20 && r < 0x7f):
			out.WriteRune(r)
		case plain[r] != "":
			out.WriteString(plain[r])
		case marked[r] != "":
			out.WriteString(marked[r])
		case unicode.Is(unicode.Mn, r):
			// A mark of its own, after its letter: dropped.
		default:
			out.WriteByte('?')
		}
	}
	return out.String()
}

// wrap breaks text into lines no wider than width, at spaces, each after
// the first indented by indent. A word wider than a line is cut.
func wrap(text string, width, indent int) []string {
	if width < 10 {
		width = 10
	}
	var lines []string
	for _, para := range strings.Split(text, "\n") {
		line := ""
		room := width
		for _, word := range strings.Fields(para) {
			for utf8.RuneCountInString(word) > room && line == "" {
				r := []rune(word)
				lines = append(lines, strings.Repeat(" ", width-room)+string(r[:room]))
				word = string(r[room:])
				room = width - indent
			}
			switch {
			case line == "":
				line = word
			case utf8.RuneCountInString(line)+1+utf8.RuneCountInString(word) <= room:
				line += " " + word
			default:
				lines = append(lines, strings.Repeat(" ", width-room)+line)
				line, room = word, width-indent
			}
		}
		lines = append(lines, strings.TrimRight(strings.Repeat(" ", width-room)+line, " "))
	}
	return lines
}

// framedBy reports whether a terminal cleared by clear is drawn framed:
// where that is an ANSI sequence, so it places its cursor and reverses
// its colors as one, and plain was not asked for.
func framedBy(clear string, plain bool) bool {
	return !plain && strings.Contains(clear, "\x1b[")
}

// fit sets the room a page has from the terminal's size. A terminal too
// small to frame, under 40 columns or 12 rows, is drawn plain.
func (s *Screen) fit(cols, rows int) {
	if cols < 20 || rows < 8 {
		return
	}
	s.Cols, s.Rows = cols, rows
	s.Width, s.Height = cols, rows
	if s.framed() {
		s.Width = min(cols-4, widest)
	}
}

// framed reports whether the screen is drawn framed at the size it has.
func (s *Screen) framed() bool { return s.Frame && s.Cols >= 40 && s.Rows >= 12 }

// page is a screen's worth of what to show: a heading, lines under it,
// and what is asked on its last line. foot is a line of help, shown at
// the foot of a framed screen.
type page struct {
	head  string
	right string
	lines []string
	ask   string
	foot  string
}

// add adds text, wrapped to the screen.
func (p *page) add(width int, text string) { p.lines = append(p.lines, wrap(text, width, 0)...) }

// item adds a numbered thing to choose, its text wrapped beside its number.
func (p *page) item(width, n int, text string) {
	label := "  " + itoa(n) + "  "
	if n < 10 {
		label = "   " + itoa(n) + "  "
	}
	for i, line := range wrap(text, width-len(label), 0) {
		if i == 0 {
			p.lines = append(p.lines, label+line)
		} else {
			p.lines = append(p.lines, strings.Repeat(" ", len(label))+line)
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

// Draw clears the screen and shows a page: its heading over a rule, its
// lines, and what it asks, with the cursor after it. What does not fit
// above the question is cut at the bottom, saying how much.
func (s *Screen) Draw(p page) {
	if s.Measure != nil {
		s.fit(s.Measure())
	}
	if s.framed() {
		s.drawFramed(p)
		return
	}
	var b strings.Builder
	if s.Clear != "" {
		b.WriteString(s.Clear)
	} else {
		b.WriteString(strings.Repeat("\n", s.Height))
	}
	head := p.head
	if gap := s.Width - utf8.RuneCountInString(head) - utf8.RuneCountInString(p.right); p.right != "" && gap >= 2 {
		head += strings.Repeat(" ", gap) + p.right
	}
	b.WriteString(s.text(clip(head, s.Width)) + "\n")
	b.WriteString(strings.Repeat("-", s.Width) + "\n")
	// The heading, its rule, a blank line before the question, and the
	// question itself are always there.
	room := s.Height - 4
	lines := p.lines
	if len(lines) > room && room > 1 {
		more := len(lines) - (room - 1)
		lines = append(append([]string{}, lines[:room-1]...), "... and "+itoa(more)+" more line(s)")
	}
	for _, l := range lines {
		b.WriteString(s.text(clip(l, s.Width)) + "\n")
	}
	b.WriteString("\n" + s.text(p.ask))
	_, _ = io.WriteString(s.Out, b.String())
}

// clip cuts a line to the screen's width.
func clip(line string, width int) string {
	if utf8.RuneCountInString(line) <= width {
		return line
	}
	return string([]rune(line)[:width])
}

// at places the cursor, rows and columns counted from 1.
func at(row, col int) string { return "\x1b[" + itoa(row) + ";" + itoa(col) + "H" }

// drawFramed fills the terminal with a page: its heading in a bar across
// the top row, its lines in a column in the middle, what it asks on the
// third row from the bottom, wherever the lines end, and its help on the
// last. Each line is placed by row and column, and none reaches the last
// column, so a terminal that wraps there is not pushed up a row. What does
// not fit above the question is cut, saying how much.
func (s *Screen) drawFramed(p page) {
	var b strings.Builder
	b.WriteString(s.Clear)
	left := (s.Cols-s.Width)/2 + 1
	// The bar: the heading at the column's left edge, what is on its
	// right at the column's right edge, reversed from edge to edge.
	head, right := s.text(p.head), s.text(p.right)
	if gap := s.Width - utf8.RuneCountInString(head) - utf8.RuneCountInString(right); right != "" && gap >= 2 {
		head += strings.Repeat(" ", gap) + right
	}
	head = clip(head, s.Width)
	bar := strings.Repeat(" ", left-1) + head
	bar += strings.Repeat(" ", s.Cols-1-utf8.RuneCountInString(bar))
	b.WriteString(at(1, 1) + "\x1b[7m" + bar + "\x1b[0m")
	// Rows 3 to Rows-4 are the page's; a blank row is above the question.
	room := s.Rows - 6
	lines := p.lines
	if len(lines) > room && room > 1 {
		more := len(lines) - (room - 1)
		lines = append(append([]string{}, lines[:room-1]...), "... and "+itoa(more)+" more line(s)")
	}
	for i, l := range lines {
		if i >= room {
			break
		}
		b.WriteString(at(3+i, left) + s.text(clip(l, s.Width)))
	}
	if p.foot != "" {
		b.WriteString(at(s.Rows, left) + s.text(clip(p.foot, s.Width)))
	}
	b.WriteString(at(s.Rows-2, left) + s.text(p.ask))
	_, _ = io.WriteString(s.Out, b.String())
}
