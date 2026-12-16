package store

import (
	"errors"
	"strings"
	"time"

	// The zones are built in, so a server without the system's database of
	// them, as a container often is, still knows every zone.
	_ "time/tzdata"
)

// TimeZoneSetting is the instance's time zone (#424): the IANA name of the
// zone the space is in, such as America/Chicago. Dates BAM! works out for
// people are that zone's: a flow's {today}, a search's today, the day
// something left past its date becomes overdue, and the dates printed on
// labels and documents. Times are kept and sent as instants, as ever.
const TimeZoneSetting = "instance.time_zone"

// UTC is the zone an instance has until it is given one.
const UTC = "UTC"

// ErrTimeZone is returned for a name that is no time zone.
var ErrTimeZone = errors.New("not a time zone")

// TimeZone is the instance's time zone, by name: UTC until one is set.
func (s *Store) TimeZone() (string, error) {
	return s.Setting(TimeZoneSetting, UTC)
}

// SetTimeZone sets the instance's time zone, and answers the name kept.
// Empty is UTC. "Local", which would be wherever the server happens to
// run, is refused, as is any name that is no zone.
func (s *Store) SetTimeZone(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = UTC
	}
	if name == "Local" {
		return "", ErrTimeZone
	}
	if _, err := time.LoadLocation(name); err != nil {
		return "", ErrTimeZone
	}
	return name, s.SetSetting(TimeZoneSetting, name)
}

// Location is the instance's time zone, to tell the date in. It is UTC
// where none is set, and where what is kept cannot be read or is no zone
// this build knows: a date is then a day out at worst, as it was before
// there was a setting, and nothing that needs a date fails for want of one.
func (s *Store) Location() *time.Location {
	name, err := s.TimeZone()
	if err != nil || name == "Local" {
		return time.UTC
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}
