package store

import (
	"errors"
	"testing"
	"time"
)

// The instance's time zone (#424) is UTC until one is set; a name that is
// no zone is refused and changes nothing; and what is kept that no zone
// answers to reads as UTC rather than failing whatever needs a date.
func TestTheInstancesTimeZone(t *testing.T) {
	st := setupTestStore(t)
	if name, err := st.TimeZone(); err != nil || name != "UTC" || st.Location() != time.UTC {
		t.Fatalf("with none set: %q %v %v", name, err, st.Location())
	}
	if name, err := st.SetTimeZone("  America/Chicago "); err != nil || name != "America/Chicago" {
		t.Fatalf("setting one: %q %v", name, err)
	}
	// The zone itself, not only its name: 02:00 UTC on 16 December is the
	// evening of the 15th there.
	at := time.Date(2026, 12, 16, 2, 0, 0, 0, time.UTC).In(st.Location())
	if got := at.Format("2006-01-02 15:04"); got != "2026-12-15 20:00" {
		t.Errorf("02:00 UTC on the 16th is %s in the zone set", got)
	}
	for _, bad := range []string{"Local", "Nowhere/Land", "america/chicago ", "+05:00"} {
		if _, err := st.SetTimeZone(bad); !errors.Is(err, ErrTimeZone) {
			t.Errorf("setting %q: %v", bad, err)
		}
	}
	if name, _ := st.TimeZone(); name != "America/Chicago" {
		t.Errorf("after refusals it is %q", name)
	}
	if name, err := st.SetTimeZone(""); err != nil || name != "UTC" || st.Location() != time.UTC {
		t.Errorf("setting none: %q %v", name, err)
	}
	// Kept by something other than SetTimeZone, as a restored archive's
	// settings are.
	for _, kept := range []string{"Nowhere/Land", "Local"} {
		if err := st.SetSetting(TimeZoneSetting, kept); err != nil {
			t.Fatal(err)
		}
		if loc := st.Location(); loc != time.UTC {
			t.Errorf("with %q kept, the zone is %v", kept, loc)
		}
	}
}

// A date to collect by passes when the day after it begins where the
// space is, not in UTC (#424).
func TestPastDueIsTheSpacesDay(t *testing.T) {
	chicago, err := time.LoadLocation("America/Chicago")
	if err != nil {
		t.Fatal(err)
	}
	tokyo, _ := time.LoadLocation("Asia/Tokyo")
	// 02:00 UTC on the 16th: still the 15th in Chicago, the 16th in Tokyo.
	at := time.Date(2026, 12, 16, 2, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		due  string
		now  time.Time
		past bool
	}{
		{"2026-12-15", at, true},
		{"2026-12-15", at.In(chicago), false},
		{"2026-12-14", at.In(chicago), true},
		{"2026-12-15", at.In(tokyo), true},
		// 20:00 UTC on the 15th is the 16th in Tokyo already.
		{"2026-12-15", at.Add(-6 * time.Hour), false},
		{"2026-12-15", at.Add(-6 * time.Hour).In(tokyo), true},
		{"not a date", at, false},
	} {
		if got := pastDue(c.due, c.now); got != c.past {
			t.Errorf("due %s at %s: past %v, want %v", c.due, c.now.Format("2006-01-02 15:04 MST"), got, c.past)
		}
	}
}
