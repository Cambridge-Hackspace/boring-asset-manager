package flows

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// periodCases are the cases the flow editor reads too
// (web/src/lib/flowEditor.test.ts), so that its example and its checks
// agree with what a run sets.
type periodCases struct {
	Shifts []struct {
		Day, Period, Want, Why string
	}
	Templates []struct {
		Template string
		Names    []string
		Only     bool
		Problems int
	}
}

func readPeriodCases(t *testing.T) periodCases {
	t.Helper()
	data, err := os.ReadFile("testdata/periods.json")
	if err != nil {
		t.Fatal(err)
	}
	var c periodCases
	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Shifts) < 30 || len(c.Templates) < 12 {
		t.Fatalf("testdata/periods.json has %d shifts and %d templates: cases have gone", len(c.Shifts), len(c.Templates))
	}
	return c
}

// A period comes to the day the shared cases say, at the ends of months,
// on a leap day and across a year's turn, and to nothing when it does not
// read.
func TestShiftCountsADateAsTheSharedCasesSay(t *testing.T) {
	read, refused := 0, 0
	for _, c := range readPeriodCases(t).Shifts {
		if got := Shift(c.Day, c.Period); got != c.Want {
			t.Errorf("Shift(%q, %q) = %q, want %q: %s", c.Day, c.Period, got, c.Want, c.Why)
		}
		if c.Want == "" {
			refused++
		} else {
			read++
		}
	}
	// Both halves are there: cases that only ever read, or only ever
	// refuse, would pass a Shift that always did the one.
	if read < 15 || refused < 10 {
		t.Errorf("%d cases read and %d are refused: the cases no longer try both", read, refused)
	}
}

// What Shift comes to never lands in the month after the one a month's
// count names, whatever the day: the rule the cases sample, over every
// day of four years and every count of months to four years either way.
func TestShiftNeverSlipsPastTheMonthItNames(t *testing.T) {
	start := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	checked := 0
	for d := 0; d < 4*366; d++ {
		day := start.AddDate(0, 0, d)
		for n := -48; n <= 48; n++ {
			sign := "+"
			if n < 0 {
				sign = "-"
			}
			abs := n
			if abs < 0 {
				abs = -abs
			}
			got, err := time.Parse("2006-01-02", Shift(day.Format("2006-01-02"), sign+itoa(abs)+"m"))
			if err != nil {
				t.Fatalf("%s %+dm: %v", day.Format("2006-01-02"), n, err)
			}
			// The month it names, counted here by months since year 0 and
			// not by the code under test.
			months := day.Year()*12 + int(day.Month()) - 1 + n
			if got.Year()*12+int(got.Month())-1 != months {
				t.Fatalf("%s %+dm = %s, in another month than the one %d months on", day.Format("2006-01-02"), n, got.Format("2006-01-02"), n)
			}
			// The same day, or the month's last when it has no such day.
			if got.Day() != day.Day() && !(got.Day() < day.Day() && got.AddDate(0, 0, 1).Month() != got.Month()) {
				t.Fatalf("%s %+dm = %s: neither the same day nor the month's last", day.Format("2006-01-02"), n, got.Format("2006-01-02"))
			}
			checked++
		}
	}
	if checked != 4*366*97 {
		t.Errorf("checked %d, want %d", checked, 4*366*97)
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

// A template names today for each date it counts from it, says how many of
// its periods do not read, and is told from one that is a date and nothing
// else.
func TestTemplatesNameAndCheckTheirPeriods(t *testing.T) {
	bad := 0
	for _, c := range readPeriodCases(t).Templates {
		names := References(c.Template)
		if names == nil {
			names = []string{}
		}
		if !slices.Equal(names, c.Names) {
			t.Errorf("References(%q) = %q, want %q", c.Template, names, c.Names)
		}
		if got := OnlyPeriod(c.Template); got != c.Only {
			t.Errorf("OnlyPeriod(%q) = %v, want %v", c.Template, got, c.Only)
		}
		problems := PeriodProblems(c.Template)
		if len(problems) != c.Problems {
			t.Errorf("PeriodProblems(%q) = %q, want %d of them", c.Template, problems, c.Problems)
		}
		bad += len(problems)
	}
	if bad == 0 {
		t.Error("no case has a period that does not read")
	}
	// Each says what is wrong, and how a period is written.
	if got := PeriodProblems("{today+3x}"); len(got) != 1 || !strings.Contains(got[0], "{today+3x}") || !strings.Contains(got[0], Period) {
		t.Errorf("a unit that is none: %q", got)
	}
	if got := PeriodProblems("{until+3m}"); len(got) != 1 || !strings.Contains(got[0], "only {today} can be counted from") {
		t.Errorf("counted from another value: %q", got)
	}
}

// Render counts from the run's own today, the day it began, whatever the
// day is when the step is done; leaves {today} and every other value as
// they were; and gives nothing for a date it cannot count.
func TestRenderCountsFromTheRunsOwnToday(t *testing.T) {
	// A run begun a minute before midnight.
	began := time.Date(2026, 11, 30, 23, 59, 0, 0, time.UTC)
	v := Start("Leave", "Sam", began, &Definition{CategoryIDs: []string{"a", "b"}}, func(string) string { return "" })
	v["owner"] = "Sam"
	for template, want := range map[string]string{
		"{today+3m}":                     "2027-02-28",
		"{today}":                        "2026-11-30",
		"{today} to {today+3m}":          "2026-11-30 to 2027-02-28",
		"{owner}: until {today+1w}":      "Sam: until 2026-12-07",
		"{today+3m}{today-1d}":           "2027-02-282026-11-29",
		"{owner+3m}":                     "",
		"{missing}":                      "",
		"{now}":                          "2026-11-30 23:59",
		"{today+3x} is left as it is":    "{today+3x} is left as it is",
		"no values at all, + or - signs": "no values at all, + or - signs",
	} {
		if got := Render(template, v); got != want {
			t.Errorf("Render(%q) = %q, want %q", template, got, want)
		}
	}
	// Nothing in the values moved, so a step done after midnight counts
	// from the day the run began.
	if v[ValueToday] != "2026-11-30" {
		t.Errorf("today is now %q", v[ValueToday])
	}
	// A run with no today, as one whose values were lost, counts nothing
	// rather than from some other day.
	if got := Render("{today+3m}", Values{}); got != "" {
		t.Errorf("with no today: %q", got)
	}
}

// Saving refuses a period that does not read, one counted from another
// value, and a date counted from today put where a date does not go; and
// takes one put into a date field, a date question's default, or text.
func TestCheckHoldsADateCountedFromTodayToWhatADateIs(t *testing.T) {
	catalog := Catalog{
		Categories: map[string]bool{"wood": true},
		Fields:     map[string]bool{"owner": true, "until": true, "boards": true},
		DateFields: map[string]bool{"until": true},
		Labels:     map[string]string{"owner": "Owner", "until": "Until", "boards": "Boards"},
		Suits: func(field, value string) error {
			_, err := time.Parse("2006-01-02", value)
			switch {
			case field == "until" && err != nil:
				return errNotADate
			case field == "boards":
				return errNotANumber
			}
			return nil
		},
	}
	flow := func(q Question, rows ...FieldValue) Definition {
		return Definition{Version: Version, CategoryIDs: []string{"wood"}, Steps: []Step{
			{ID: "about", Kind: KindForm, Title: "Until {today+3m}", Questions: []Question{{Key: "name", Label: "What?"}, q}},
			{ID: "set", Kind: KindSetFields, Fields: rows},
			{ID: "file", Kind: KindCreate, Name: "{name}, until {today+3m}"},
			{ID: "done", Kind: KindDone, Text: "Collect it by {today+3m}."},
		}}
	}
	ask := func(typ, def string) Question {
		return Question{Key: "back", Label: "Back by", Type: typ, Default: def}
	}
	for _, c := range []struct {
		name string
		d    Definition
		want []string // each must be in some problem; none means it saves
	}{
		{"into a date field, a date question's default, a name, a heading and text", flow(ask(QuestionDate, "{today+3m}"), FieldValue{Field: "until", Value: "{today+3m}"}), nil},
		{"into a text field, among other text", flow(ask(QuestionText, "by {today+1w}"), FieldValue{Field: "owner", Value: "{user}, until {today+3m}"}), nil},
		{"a text question takes a date as its default", flow(ask(QuestionText, "{today+3m}"), FieldValue{Field: "owner", Value: "{today+3m}"}), nil},
		{"into a number field", flow(ask(QuestionDate, ""), FieldValue{Field: "boards", Value: "{today+3m}"}), []string{"Boards cannot be {today+3m}, which is a date"}},
		{"as a number question's default", flow(ask(QuestionNumber, "{today+3m}")), []string{`the default of "back" is a date, {today+3m}, and the question's answer is a number`}},
		{"as a yes or no question's default", flow(ask(QuestionYesNo, "{today-1d}")), []string{"is yes or no"}},
		{"a unit that is none", flow(ask(QuestionDate, "{today+3x}"), FieldValue{Field: "until", Value: "{today+3q}"}), []string{"the default of back: {today+3x} is not a date counted from today", "the value of until: {today+3q} is not a date counted from today"}},
		{"counted from an answer", flow(ask(QuestionDate, ""), FieldValue{Field: "until", Value: "{name+3m}"}), []string{"the value of until: {name+3m} counts from {name}, and only {today} can be counted from"}},
		{"counted from a value no step sets", flow(ask(QuestionDate, ""), FieldValue{Field: "until", Value: "{later+3m}"}), []string{"names {later}, which no earlier step sets", "only {today} can be counted from"}},
	} {
		// A Set fields step with no rows is a problem of its own, apart
		// from what this tries: give it one.
		if len(c.d.Steps[1].Fields) == 0 {
			c.d.Steps[1].Fields = []FieldValue{{Field: "owner", Value: "{user}"}}
		}
		problems := c.d.Check(catalog)
		var said []string
		for _, p := range problems {
			said = append(said, p.String())
		}
		all := strings.Join(said, "\n")
		if len(c.want) == 0 && len(problems) > 0 {
			t.Errorf("%s: refused, with\n%s", c.name, all)
		}
		for _, w := range c.want {
			if !strings.Contains(all, w) {
				t.Errorf("%s: want %q among\n%s", c.name, w, all)
			}
		}
	}
	// A period that does not read is said once: not again as text that
	// does not suit the field or the question it was put into.
	once := flow(ask(QuestionNumber, "{today+3x}"), FieldValue{Field: "boards", Value: "{today+3q}"})
	for _, p := range once.Check(catalog) {
		if strings.Contains(p.Message, "cannot be") || strings.Contains(p.Message, "is a number") {
			t.Errorf("a period that does not read is also refused as text: %s", p)
		}
	}
	if got := len(once.Check(catalog)); got != 2 {
		t.Errorf("%d problems, want the two periods: %v", got, once.Check(catalog))
	}
	// In a heading, a name, text and a condition's neighbours too: every
	// template a step has is read.
	d := flow(ask(QuestionDate, ""), FieldValue{Field: "owner", Value: "{user}"})
	d.Steps[0].Title, d.Steps[2].Name, d.Steps[3].Text = "{today+1q}", "{today+2q}", "{today+3q}"
	var all string
	for _, p := range d.Check(catalog) {
		all += p.String() + "\n"
	}
	for _, w := range []string{"{today+1q}", "{today+2q}", "{today+3q}"} {
		if !strings.Contains(all, w+" is not a date counted from today") {
			t.Errorf("want %s refused, among\n%s", w, all)
		}
	}
}

type checkErr string

func (e checkErr) Error() string { return string(e) }

const (
	errNotADate   = checkErr("it is not a date")
	errNotANumber = checkErr("it is not a number")
)
