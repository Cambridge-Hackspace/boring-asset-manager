package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/flows"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/rbac"
)

// aZoneOnAnotherDay names a time zone whose date differs from UTC's right
// now, and will for the next two hours: one twelve hours behind while it
// is morning in UTC, fourteen ahead once it is afternoon. A test that sets
// it can then tell a date told in the instance's zone from one told in UTC,
// whatever time it runs.
func aZoneOnAnotherDay(t *testing.T) (string, *time.Location) {
	t.Helper()
	name := "Etc/GMT+12"
	if time.Now().UTC().Hour() >= 11 {
		name = "Pacific/Kiritimati"
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	if loc == time.UTC || time.Now().In(loc).Format("2006-01-02") == time.Now().UTC().Format("2006-01-02") {
		t.Fatalf("%s is on UTC's day at %s", name, time.Now().UTC().Format(time.RFC3339))
	}
	return name, loc
}

// The instance's time zone (#424): UTC until an admin sets one, read by
// anyone who reads assets with the date it is there, and refused when it
// is no zone.
func TestTheTimeZoneSetting(t *testing.T) {
	srv, admin, _ := setupTestServer(t)
	adminC := sessionCookie(t, srv, admin.ID)
	reader := userWithPermissions(t, srv, "reader@test.org", rbac.PermAssetsRead)
	name, loc := aZoneOnAnotherDay(t)

	read := func(c *http.Cookie) (int, TimeSettings) {
		rec := doJSON(t, srv, c, http.MethodGet, "/api/v1/settings/time", "")
		var out TimeSettings
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	before := time.Now().UTC()
	if code, got := read(reader); code != http.StatusOK || got.TimeZone != "UTC" || !oneOf(got.Today, daysAround(before)) {
		t.Fatalf("the default: %d %+v", code, got)
	}
	if rec := doJSON(t, srv, reader, http.MethodPut, "/api/v1/settings/time", `{"time_zone":"`+name+`"}`); rec.Code != http.StatusForbidden {
		t.Errorf("set without settings.manage: %d", rec.Code)
	}
	for _, bad := range []string{`{}`, `nope`, `{"time_zone":"Local"}`, `{"time_zone":"Nowhere/Land"}`, `{"time_zone":5}`} {
		if rec := doJSON(t, srv, adminC, http.MethodPut, "/api/v1/settings/time", bad); rec.Code != http.StatusBadRequest {
			t.Errorf("setting %s: %d %s", bad, rec.Code, rec.Body)
		}
	}
	if code, got := read(reader); code != http.StatusOK || got.TimeZone != "UTC" {
		t.Errorf("after refusals: %d %+v", code, got)
	}
	started := time.Now().In(loc)
	rec := doJSON(t, srv, adminC, http.MethodPut, "/api/v1/settings/time", `{"time_zone":"`+name+`"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"time_zone":"`+name+`"`) {
		t.Fatalf("setting it: %d %s", rec.Code, rec.Body)
	}
	code, got := read(reader)
	if code != http.StatusOK || got.TimeZone != name || !oneOf(got.Today, daysAround(started)) || !strings.HasPrefix(got.Now, got.Today+" ") {
		t.Errorf("once set: %d %+v, and the day there is %v", code, got, daysAround(started))
	}
	if got.Today == time.Now().UTC().Format("2006-01-02") {
		t.Errorf("today there is UTC's day, %s", got.Today)
	}
	// Empty is UTC again.
	if rec := doJSON(t, srv, adminC, http.MethodPut, "/api/v1/settings/time", `{"time_zone":""}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"time_zone":"UTC"`) {
		t.Errorf("setting none: %d %s", rec.Code, rec.Body)
	}
}

func oneOf(s string, of []string) bool {
	for _, o := range of {
		if s == o {
			return true
		}
	}
	return false
}

// A flow's {today}, and so a date counted from it, is the day where the
// space is (#424): with a zone set that is on another day than UTC, a run
// begins on that zone's day, and files with it.
func TestAFlowsTodayIsTheSpacesDay(t *testing.T) {
	w := newWoodShop(t)
	srv := w.srv
	name, loc := aZoneOnAnotherDay(t)
	if _, err := srv.store.SetTimeZone(name); err != nil {
		t.Fatal(err)
	}
	w.saveFlow(t, "leave", "Leave", flows.Definition{Version: flows.Version, CategoryIDs: []string{w.long.ID}, LeaveUntil: "until", Steps: []flows.Step{
		{ID: "set", Kind: flows.KindSetFields, Fields: []flows.FieldValue{{Field: "owner", Value: "{user}"}, {Field: "until", Value: "{today+1d}"}}},
		{ID: "file", Kind: flows.KindCreate, Name: "Left {today} at {now}"},
		{ID: "done", Kind: flows.KindDone},
	}})
	started := time.Now().In(loc)
	v := runAPI(t, srv, sessionCookie(t, srv, w.sam.ID), http.MethodPost, "/api/v1/flows/leave/runs", "", http.StatusCreated)
	today := v.Run.Values[flows.ValueToday]
	if !oneOf(today, daysAround(started)) {
		t.Fatalf("the run's today is %q; in %s the day is %v", today, name, daysAround(started))
	}
	if utc := time.Now().UTC().Format("2006-01-02"); today == utc {
		t.Fatalf("the run's today is UTC's day, %s", utc)
	}
	if now := v.Run.Values[flows.ValueNow]; !strings.HasPrefix(now, today+" ") {
		t.Errorf("the run's now is %q on %s", now, today)
	}
	day, _ := time.Parse("2006-01-02", today)
	if until := v.Run.Values["until"]; until != day.AddDate(0, 0, 1).Format("2006-01-02") {
		t.Errorf("a day from %s came to %q", today, until)
	}
	if !v.Run.Finished || v.Prompt.Asset == nil || !strings.HasPrefix(v.Prompt.Asset.Name, "Left "+today+" at ") {
		t.Errorf("filed as %+v", v.Prompt.Asset)
	}
}

// Dates printed for people are the space's (#424): a loan due at the end
// of 15 December in Chicago, which is 05:59 UTC on the 16th, is due on the
// 15th on a label and an asset's sheet, as its review's dates are.
func TestPrintedDatesAreTheSpacesDay(t *testing.T) {
	chicago, err := time.LoadLocation("America/Chicago")
	if err != nil {
		t.Fatal(err)
	}
	due := time.Date(2026, 12, 16, 5, 59, 0, 0, time.UTC)
	out := time.Date(2026, 12, 2, 3, 0, 0, 0, time.UTC)
	a := &models.AssetWithDetails{
		Loan:   &models.Loan{CheckedOutAt: out, DueAt: &due},
		Review: &models.AssetReview{DueAt: &due, ConfirmedAt: &out},
	}
	for _, c := range []struct {
		loc                      *time.Location
		due, confirmed, lentLine string
	}{
		{time.UTC, "2026-12-16", "2026-12-02", "on 2026-12-02, due 2026-12-16"},
		{chicago, "2026-12-15", "2026-12-01", "on 2026-12-01, due 2026-12-15"},
	} {
		d := bindingData(a, "https://bam.example.org", c.loc)
		if d.Due != c.due || d.Review.Due != c.due || d.Review.ConfirmedAt != c.confirmed {
			t.Errorf("in %s a label says due %s, review due %s, confirmed %s", c.loc, d.Due, d.Review.Due, d.Review.ConfirmedAt)
		}
		if line := loanOf(a.Loan, c.loc); !strings.Contains(line, c.lentLine) {
			t.Errorf("in %s a sheet says %q, want %q", c.loc, line, c.lentLine)
		}
	}
}

// A document says when it was made in the space's time, and names the
// zone (#424).
func TestADocumentIsMadeInTheSpacesTime(t *testing.T) {
	srv, _, _ := setupTestServer(t)
	name, loc := aZoneOnAnotherDay(t)
	made := func() string {
		req, ok := srv.documentOptions(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x", nil), "Assets")
		if !ok {
			t.Fatal("no options")
		}
		return req.opts.Made
	}
	if got := made(); !strings.HasSuffix(got, " UTC") || !strings.Contains(got, "Made "+time.Now().UTC().Format("2006-01-02")) {
		t.Errorf("with no zone set: %q", got)
	}
	if _, err := srv.store.SetTimeZone(name); err != nil {
		t.Fatal(err)
	}
	started := time.Now().In(loc)
	got := made()
	if !strings.HasSuffix(got, started.Format(" MST")) || strings.HasSuffix(got, " UTC") {
		t.Errorf("in %s: %q, want it to end %q", name, got, started.Format(" MST"))
	}
	if !strings.Contains(got, "Made "+daysAround(started)[0]) && !strings.Contains(got, "Made "+daysAround(started)[len(daysAround(started))-1]) {
		t.Errorf("in %s: %q, and the day there is %v", name, got, daysAround(started))
	}
}

// A search's today is the day where the space is (#424): with a zone set
// that is on another day than UTC, what is due today there is found by
// `until = today`, and what is due on UTC's day is not.
func TestASearchsTodayIsTheSpacesDay(t *testing.T) {
	w := newWoodShop(t)
	srv := w.srv
	name, loc := aZoneOnAnotherDay(t)
	there, utc := time.Now().In(loc).Format("2006-01-02"), time.Now().UTC().Format("2006-01-02")
	for board, until := range map[string]string{"Due there": there, "Due in UTC": utc} {
		if _, err := srv.store.CreateAsset(board, []string{w.long.ID}, nil, map[string]string{"owner": "Sam", "until": until}); err != nil {
			t.Fatal(err)
		}
	}
	adminC := sessionCookie(t, srv, w.admin.ID)
	found := func() string {
		rec := doJSON(t, srv, adminC, http.MethodGet, "/api/v1/assets?search="+url.QueryEscape("field.until = today"), "")
		if rec.Code != http.StatusOK {
			t.Fatalf("searching: %d %s", rec.Code, rec.Body)
		}
		var out struct{ Assets []models.AssetWithDetails }
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, a := range out.Assets {
			names = append(names, a.Asset.Name)
		}
		return strings.Join(names, ", ")
	}
	if got := found(); got != "Due in UTC" {
		t.Fatalf("with no zone set, due today: %q", got)
	}
	if _, err := srv.store.SetTimeZone(name); err != nil {
		t.Fatal(err)
	}
	if got := found(); got != "Due there" {
		t.Errorf("in %s, due today: %q", name, got)
	}
}
