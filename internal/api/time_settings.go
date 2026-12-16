package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/store"
)

// The instance's time zone (#424, docs/configuration.md#time-zone): the
// zone the dates BAM! works out for people are told in.

// TimeSettings are the instance's time zone, and the date and time it is
// there, so that whoever sets it sees what it comes to.
type TimeSettings struct {
	// TimeZone is an IANA name, such as America/Chicago; UTC until set.
	TimeZone string `json:"time_zone"`
	// Today and Now are the date, and the date and time, in that zone, as
	// a flow's {today} and {now} would have them.
	Today string `json:"today"`
	Now   string `json:"now"`
}

// handleTimeSettings reads them: GET /api/v1/settings/time, for anyone
// who reads assets, whose dates follow it.
func (s *Server) handleTimeSettings(w http.ResponseWriter, r *http.Request) {
	name, err := s.store.TimeZone()
	if err != nil {
		writeServerError(w, err, "read the time zone")
		return
	}
	now := time.Now().In(s.store.Location())
	writeJSON(w, http.StatusOK, TimeSettings{TimeZone: name, Today: now.Format("2006-01-02"), Now: now.Format("2006-01-02 15:04")})
}

// handleSetTimeSettings sets it: PUT /api/v1/settings/time with
// {"time_zone"}, an IANA name, or empty for UTC.
func (s *Server) handleSetTimeSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TimeZone *string `json:"time_zone"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.TimeZone == nil {
		writeJSONError(w, http.StatusBadRequest, "time_zone is required: a time zone's name, such as America/Chicago, or empty for UTC")
		return
	}
	switch _, err := s.store.SetTimeZone(*req.TimeZone); {
	case errors.Is(err, store.ErrTimeZone):
		writeJSONError(w, http.StatusBadRequest, "That is not a time zone BAM! knows. Write its name as the tz database has it, such as America/Chicago or Europe/London")
	case err != nil:
		writeServerError(w, err, "save the time zone")
	default:
		s.handleTimeSettings(w, r)
	}
}
