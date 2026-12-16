package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/flows"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
)

// daysAround are the days a run begun during a test can call today: the
// day the test started and, if midnight passed while it ran, the next. A
// day is told where started is: UTC for an instance given no time zone,
// whatever zone the tests themselves run in (#424).
func daysAround(started time.Time) []string {
	out := []string{started.Format("2006-01-02")}
	if now := time.Now().In(started.Location()).Format("2006-01-02"); now != out[0] {
		out = append(out, now)
	}
	return out
}

// A flow sets a date counted from today (#410): filed, a long board's
// date to collect by is three months from the day the run began, Confirm
// says the date and not the template, and the name and Done carry it too.
func TestAFlowFilesWithADateCountedFromToday(t *testing.T) {
	w := newWoodShop(t)
	srv := w.srv
	started := time.Now().UTC()
	w.saveFlow(t, "leave", "Leave", flows.Definition{Version: flows.Version, CategoryIDs: []string{w.long.ID}, LeaveUntil: "until", Steps: []flows.Step{
		{ID: "about", Kind: flows.KindForm, Questions: []flows.Question{
			{Key: "name", Label: "What is it?", Required: true},
			{Key: "back", Label: "Back by", Type: flows.QuestionDate, Default: "{today+2w}"},
		}},
		{ID: "confirm", Kind: flows.KindConfirm},
		{ID: "set", Kind: flows.KindSetFields, Fields: []flows.FieldValue{{Field: "owner", Value: "{user}, since {today}"}, {Field: "until", Value: "{today+3m}"}}},
		{ID: "file", Kind: flows.KindCreate, Name: "{name} (until {today+3m})"},
		{ID: "done", Kind: flows.KindDone, Text: "Collect {name} by {today+3m}, or see it again on {back}."},
	}})
	sam := sessionCookie(t, srv, w.sam.ID)
	v := runAPI(t, srv, sam, http.MethodPost, "/api/v1/flows/leave/runs", "", http.StatusCreated)
	today := v.Run.Values[flows.ValueToday]
	if days := daysAround(started); today != days[0] && today != days[len(days)-1] {
		t.Fatalf("the run's today is %q, and the day is %v", today, days)
	}
	// What the dates must come to, counted here and not by the code under
	// test: three calendar months on, on the same day or the month's last.
	day, _ := time.Parse("2006-01-02", today)
	first := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 3, 0)
	last := first.AddDate(0, 1, -1).Day()
	until := time.Date(first.Year(), first.Month(), min(day.Day(), last), 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	back := day.AddDate(0, 0, 14).Format("2006-01-02")
	if until == today || len(until) != 10 {
		t.Fatalf("three months from %s came to %q here", today, until)
	}

	// The form's default is the date, for the person to keep or change.
	if q := v.Prompt.Questions; len(q) != 2 || q[1].Default != back {
		t.Fatalf("the form asks %+v, want a default of %s", q, back)
	}
	path := "/api/v1/flows/leave/runs/" + v.Run.ID
	v = runAPI(t, srv, sam, http.MethodPost, path, `{"step":"about","answers":{"name":"Oak","back":"`+back+`"}}`, http.StatusOK)
	if v.Prompt.Kind != flows.KindConfirm {
		t.Fatalf("confirm: %+v", v.Prompt)
	}
	// Confirm says the date it comes to.
	coming := strings.Join(v.Prompt.Coming, " | ")
	if !strings.Contains(coming, "Until: "+until) || !strings.Contains(coming, "File Oak (until "+until+") in Long boards.") || strings.Contains(coming, "{today") {
		t.Errorf("confirm says %q, want the date %s and no template", coming, until)
	}
	v = runAPI(t, srv, sam, http.MethodPost, path, `{"step":"confirm"}`, http.StatusOK)
	if !v.Run.Finished || v.Prompt.Asset == nil {
		t.Fatalf("done: %+v", v)
	}
	oak, err := srv.store.GetAssetByID(v.Prompt.Asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	if oak.FieldValues["until"] != until || oak.FieldValues["owner"] != "Sam, since "+today || oak.Asset.Name != "Oak (until "+until+")" {
		t.Errorf("filed %q with %v, want until %s", oak.Asset.Name, oak.FieldValues, until)
	}
	if want := "Collect Oak by " + until + ", or see it again on " + back + "."; v.Prompt.Text != want {
		t.Errorf("done says %q, want %q", v.Prompt.Text, want)
	}
	// Three months out, it is not past its date.
	if body := doJSON(t, srv, sam, http.MethodGet, "/api/v1/flows/leave", "").Body.String(); !strings.Contains(body, `"overdue":[]`) {
		t.Errorf("the flow: %s", body)
	}
}

// Renewing (#410): a flow that finds what another filed and sets its date
// to three months from today moves the date of what was found, clears it
// from the list of what is past its date, and leaves alone the date of
// something in a category that records none.
func TestRenewingMovesTheDateOfWhatWasFound(t *testing.T) {
	w := newWoodShop(t)
	srv, st := w.srv, w.srv.store
	started := time.Now().UTC()
	leave := w.starter(t, 0, w.long.ID)
	leave.LeaveUntil = "until"
	lf := w.saveFlow(t, "leave", "Leave something", leave)
	oak, _ := st.CreateAsset("Oak", []string{w.long.ID}, nil, map[string]string{"owner": "Sam", "until": "2020-01-01"})
	offcut, _ := st.CreateAsset("Offcut", []string{w.short.ID}, nil, map[string]string{"owner": "Sam"})
	for _, a := range []*models.AssetWithDetails{oak, offcut} {
		if err := st.RecordFiling(lf.ID, a.Asset.ID, w.sam.ID); err != nil {
			t.Fatal(err)
		}
	}
	sam := sessionCookie(t, srv, w.sam.ID)
	// The precondition, before the claim: it is past its date now.
	if body := doJSON(t, srv, sam, http.MethodGet, "/api/v1/flows/leave", "").Body.String(); !strings.Contains(body, `"overdue":[{"asset_id":"`+oak.Asset.ID+`","name":"Oak","until":"2020-01-01"}]`) {
		t.Fatalf("before renewing, the flow: %s", body)
	}
	w.saveFlow(t, "renew", "Renew it", flows.Definition{Version: flows.Version, CategoryIDs: []string{w.short.ID, w.long.ID}, Steps: []flows.Step{
		{ID: "find", Kind: flows.KindFind, FindBy: []string{flows.FindList}, FiledBy: lf.ID},
		{ID: "set", Kind: flows.KindSetFields, Fields: []flows.FieldValue{{Field: "until", Value: "{today+3m}"}}},
		{ID: "done", Kind: flows.KindDone, Text: "{asset} is yours until {until}."},
	}})
	v := runAPI(t, srv, sam, http.MethodPost, "/api/v1/flows/renew/runs", `{"asset_id":"`+oak.Asset.ID+`"}`, http.StatusCreated)
	if !v.Run.Finished {
		t.Fatalf("not finished: %+v", v)
	}
	a, _ := st.GetAssetByID(oak.Asset.ID)
	got, err := time.Parse("2006-01-02", a.FieldValues["until"])
	if err != nil {
		t.Fatalf("its date is now %q: %v", a.FieldValues["until"], err)
	}
	// Three months on is 89 to 92 days on, whatever the months; a date
	// left where it was, or today's, is neither.
	if days := int(got.Sub(started.UTC().Truncate(24*time.Hour)).Hours() / 24); days < 88 || days > 93 {
		t.Errorf("its date is now %s, %d days from when the test began: want three months", a.FieldValues["until"], days)
	}
	if want := "Oak is yours until " + a.FieldValues["until"] + "."; v.Prompt.Text != want {
		t.Errorf("done says %q, want %q", v.Prompt.Text, want)
	}
	if body := doJSON(t, srv, sam, http.MethodGet, "/api/v1/flows/leave", "").Body.String(); !strings.Contains(body, `"overdue":[]`) {
		t.Errorf("after renewing, the flow: %s", body)
	}
	// A short board records no date: renewing it sets none.
	v = runAPI(t, srv, sam, http.MethodPost, "/api/v1/flows/renew/runs", `{"asset_id":"`+offcut.Asset.ID+`"}`, http.StatusCreated)
	if !v.Run.Finished {
		t.Fatalf("not finished: %+v", v)
	}
	if b, _ := st.GetAssetByID(offcut.Asset.ID); b.FieldValues["until"] != "" {
		t.Errorf("a short board was given a date: %v", b.FieldValues)
	}
}

// Saving refuses a date counted from today that does not read, one counted
// from another value, and one put where a date does not go, each naming
// the step and saying what is wrong; and takes one written well.
func TestSavingChecksDatesCountedFromToday(t *testing.T) {
	w := newWoodShop(t)
	w.withGrain(t)
	admin := sessionCookie(t, w.srv, w.admin.ID)
	n := 0
	save := func(want int, value string) string {
		n++
		body, _ := json.Marshal(map[string]any{"slug": "x" + string(rune('a'+n)), "name": "X", "definition": flows.Definition{Version: flows.Version, CategoryIDs: []string{w.long.ID}, Steps: []flows.Step{
			{ID: "set", Kind: flows.KindSetFields, Fields: []flows.FieldValue{{Field: "owner", Value: "{user}"}, value2(value)}},
			{ID: "file", Kind: flows.KindCreate, Name: "Board"},
			{ID: "done", Kind: flows.KindDone},
		}}})
		rec := doJSON(t, w.srv, admin, http.MethodPost, "/api/v1/flows", string(body))
		if rec.Code != want {
			t.Errorf("%s: %d, want %d: %s", value, rec.Code, want, rec.Body)
		}
		return rec.Body.String()
	}
	save(http.StatusCreated, "until={today+3m}")
	save(http.StatusCreated, "until={today-1d}")
	for value, why := range map[string]string{
		"until={today+3x}": `{"step":"set","message":"the value of until: {today+3x} is not a date counted from today: after today comes a sign, a whole number and d, w, m or y, such as {today+3m}"}`,
		"until={today+}":   "{today+} is not a date counted from today",
		"until={user+3m}":  "{user+3m} counts from {user}, and only {today} can be counted from",
		"grain={today+3m}": "Grain cannot be {today+3m}, which is a date",
	} {
		if body := save(http.StatusBadRequest, value); !strings.Contains(body, why) {
			t.Errorf("%s: %s, want %q", value, body, why)
		}
	}
}

// value2 reads "field=value" as a Set fields row.
func value2(s string) flows.FieldValue {
	field, value, _ := strings.Cut(s, "=")
	return flows.FieldValue{Field: field, Value: value}
}
