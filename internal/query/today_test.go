package query

import (
	"testing"
	"time"
)

// today is the date where now is (#424): the instance's zone, as the
// caller makes now. Its span is that date's day in UTC, which is how a
// date field's day is kept.
func TestTodayIsTheDayWhereNowIs(t *testing.T) {
	chicago, err := time.LoadLocation("America/Chicago")
	if err != nil {
		t.Fatal(err)
	}
	// 02:00 UTC on the 16th: the evening of the 15th in Chicago.
	at := time.Date(2026, 12, 16, 2, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		now  time.Time
		from string
	}{
		{at, "2026-12-16"},
		{at.In(chicago), "2026-12-15"},
	} {
		from, to, err := dateRange(Value{Text: "today"}, c.now, "=")
		if err != nil {
			t.Fatal(err)
		}
		if got := from.Format(time.RFC3339); got != c.from+"T00:00:00Z" || !to.Equal(from.AddDate(0, 0, 1)) {
			t.Errorf("today at %s is %s to %s, want the day %s in UTC", c.now.Format("2006-01-02 15:04 MST"), got, to.Format(time.RFC3339), c.from)
		}
	}
	// now is still that instant, wherever it is told.
	from, _, err := dateRange(Value{Text: "now"}, at.In(chicago), "<")
	if err != nil || !from.Equal(at) {
		t.Errorf("now: %v %v", from, err)
	}
}
