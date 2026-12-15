package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/flows"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
)

// code128Of is an asset's Code 128 code, or "".
func code128Of(a *models.AssetWithDetails) string {
	for _, k := range a.GeneratorKeys {
		if k.GeneratorType == "code128" {
			return k.AssignedCode
		}
	}
	return ""
}

// The API gives an asset the next code of a series as it creates it
// (#409), and says what that would be without taking it.
func TestTheAPIGivesTheNextCodeOfASeries(t *testing.T) {
	srv, admin, _ := setupTestServer(t)
	cookie := sessionCookie(t, srv, admin.ID)
	for _, c := range []string{"WM-0041", "HS-105"} {
		if _, err := srv.store.CreateAsset(c, nil, []models.AssetGeneratorKey{{GeneratorType: "code128", AssignedCode: c}}, nil); err != nil {
			t.Fatal(err)
		}
	}
	next := func(genType, like string) (int, string) {
		rec := doJSON(t, srv, cookie, http.MethodGet, "/api/v1/generators/"+genType+"/next-code?like="+like, "")
		var resp struct{ Code, Error string }
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		return rec.Code, resp.Code + resp.Error
	}
	// Its own series; one not begun; and asked twice, the same: asking
	// takes nothing.
	for like, want := range map[string]string{"WM-0001": "WM-0042", "KIT-001": "KIT-001", "HS-1": "HS-106"} {
		for range 2 {
			if code, got := next("code128", like); code != http.StatusOK || got != want {
				t.Errorf("the next like %s: %d %q, want %q", like, code, got, want)
			}
		}
	}
	if code, got := next("code128", "WM-"); code != http.StatusBadRequest || !strings.Contains(got, "does not end in a number") {
		t.Errorf("like a code ending in no number: %d %q", code, got)
	}
	// Without like, it is as it was: the highest of all.
	rec := doJSON(t, srv, cookie, http.MethodGet, "/api/v1/generators/code128/next-code", "")
	if !strings.Contains(rec.Body.String(), `"code":"HS-106"`) {
		t.Errorf("without like: %s", rec.Body)
	}

	create := func(body string) (int, string, *models.AssetWithDetails) {
		rec := doJSON(t, srv, cookie, http.MethodPost, "/api/v1/assets", body)
		var resp struct {
			Asset models.AssetWithDetails `json:"asset"`
			Error string                  `json:"error"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		return rec.Code, resp.Error, &resp.Asset
	}
	code, _, a := create(`{"name":"Oak","next_codes":[{"generator_type":"code128","like":"WM-0001"}]}`)
	if code != http.StatusCreated || code128Of(a) != "WM-0042" {
		t.Fatalf("created: %d with %+v, want WM-0042", code, a.GeneratorKeys)
	}
	// The one it was told it would get is the one it got, and the next
	// has moved on.
	if _, got := next("code128", "WM-0001"); got != "WM-0043" {
		t.Errorf("after Oak, the next is %q", got)
	}
	for body, why := range map[string]string{
		`{"name":"Tag","next_codes":[{"generator_type":"nfc","like":"04:A2:3B:1C"}]}`:                                                                       "nfc codes do not run in series",
		`{"name":"Odd","next_codes":[{"generator_type":"code128","like":"ODD"}]}`:                                                                           "does not end in a number",
		`{"name":"Two","generator_keys":[{"generator_type":"code128","assigned_code":"X-1"}],"next_codes":[{"generator_type":"code128","like":"WM-0001"}]}`: "duplicate generator type",
	} {
		if code, said, _ := create(body); code != http.StatusBadRequest || !strings.Contains(said, why) {
			t.Errorf("%s: %d %q, want 400 saying %q", body, code, said, why)
		}
	}
	if _, got := next("code128", "WM-0001"); got != "WM-0043" {
		t.Errorf("after three refusals, the next is %q, want WM-0043 still", got)
	}
}

// A flow's Create gives what it files the next code of its series (#409):
// {code} is that code, Confirm says which series, Done says the code, each
// run takes the next, and a flow without the setting files with no code as
// before.
func TestAFlowFilesWithTheNextCodeOfItsSeries(t *testing.T) {
	w := newWoodShop(t)
	srv := w.srv
	leave := func(code *flows.CodeSeries) flows.Definition {
		return flows.Definition{Version: flows.Version, CategoryIDs: []string{w.short.ID}, Steps: []flows.Step{
			{ID: "about", Kind: flows.KindForm, Questions: []flows.Question{{Key: "name", Label: "What is it?", Required: true}}},
			{ID: "confirm", Kind: flows.KindConfirm},
			{ID: "set", Kind: flows.KindSetFields, Fields: []flows.FieldValue{{Field: "owner", Value: "{user}"}}},
			{ID: "file", Kind: flows.KindCreate, Name: "{name}", Code: code},
			{ID: "done", Kind: flows.KindDone, Text: "Write {code} on {asset}."},
		}}
	}
	w.saveFlow(t, "leave", "Leave", leave(&flows.CodeSeries{Type: "code128", Like: "WM-0001"}))
	w.saveFlow(t, "plain", "Leave, no code", leave(nil))
	sam := sessionCookie(t, srv, w.sam.ID)
	run := func(slug, name string) (FlowRunView, *models.AssetWithDetails) {
		t.Helper()
		v := runAPI(t, srv, sam, http.MethodPost, "/api/v1/flows/"+slug+"/runs", "", http.StatusCreated)
		path := "/api/v1/flows/" + slug + "/runs/" + v.Run.ID
		v = runAPI(t, srv, sam, http.MethodPost, path, `{"step":"about","answers":{"name":"`+name+`"}}`, http.StatusOK)
		if v.Prompt.Kind != flows.KindConfirm {
			t.Fatalf("%s: confirm: %+v", slug, v.Prompt)
		}
		coming := strings.Join(v.Prompt.Coming, " | ")
		v = runAPI(t, srv, sam, http.MethodPost, path, `{"step":"confirm"}`, http.StatusOK)
		if !v.Run.Finished || v.Prompt.Asset == nil {
			t.Fatalf("%s: done: %+v", slug, v)
		}
		a, err := srv.store.GetAssetByID(v.Prompt.Asset.ID)
		if err != nil {
			t.Fatal(err)
		}
		v.Prompt.Coming = []string{coming}
		return v, a
	}
	// A label whose barcode is the asset's Code 128 code: what a flow's
	// Label step would print for what it filed.
	admin := sessionCookie(t, srv, w.admin.ID)
	const barcode = `{"id":"bar","name":"Bar","units":"mm","width":60,"height":20,"dpi":300,"layering":"list","elements":[` +
		`{"type":"generator","generator_type":"code128","x":1,"y":1,"width":58,"height":12,"content_binding":"{{asset.code.code128}}"}]}`
	label := func(a *models.AssetWithDetails) (int, string) {
		rec := doJSON(t, srv, admin, http.MethodPost, "/api/v1/templates/preview", `{"template":`+barcode+`,"asset_id":"`+a.Asset.ID+`"}`)
		return rec.Code, rec.Body.String()
	}
	drawn := map[string]bool{}
	for i, want := range []string{"WM-0001", "WM-0002"} {
		name := []string{"Oak", "Ash"}[i]
		v, a := run("leave", name)
		// Its label draws: a barcode, and not the one another got.
		if code, svg := label(a); code != http.StatusOK || !strings.HasPrefix(svg, "<?xml") || drawn[svg] {
			t.Errorf("%s's label: %d %.120s (drawn before: %v)", name, code, svg, drawn[svg])
		} else {
			drawn[svg] = true
		}
		if got := code128Of(a); got != want || len(a.GeneratorKeys) != 1 {
			t.Fatalf("%s was filed with %+v, want the code %s alone", name, a.GeneratorKeys, want)
		}
		if !strings.Contains(v.Prompt.Coming[0], "File "+name+" in Short boards, with the next code after WM-0001.") {
			t.Errorf("confirm said %q", v.Prompt.Coming[0])
		}
		if v.Run.Values[flows.ValueCode] != want || v.Prompt.Text != "Write "+want+" on "+name+"." {
			t.Errorf("{code} is %q and done says %q, want %s", v.Run.Values[flows.ValueCode], v.Prompt.Text, want)
		}
		if said := v.Prompt.Done; len(said) == 0 || said[0].Said != "Filed "+name+" in Short boards, as "+want+"." {
			t.Errorf("done: %+v", said)
		}
		// Found by the code it was given, as a label scanned would find it.
		var scanned ScanResponse
		if rec := doJSON(t, srv, sam, http.MethodGet, "/api/v1/scan/"+want, ""); rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &scanned) != nil || scanned.Asset.ID != a.Asset.ID {
			t.Errorf("scanning %s: %d, found %q", want, rec.Code, scanned.Asset.ID)
		}
	}
	// Without the setting, nothing changes: no code, and Done says none.
	v, a := run("plain", "Pine")
	if len(a.GeneratorKeys) != 0 || v.Run.Values[flows.ValueCode] != "" {
		t.Errorf("with no code asked for, Pine has %+v and {code} is %q", a.GeneratorKeys, v.Run.Values[flows.ValueCode])
	}
	if said := v.Prompt.Done; len(said) == 0 || said[0].Said != "Filed Pine in Short boards." || !strings.Contains(v.Prompt.Coming[0], "File Pine in Short boards.") {
		t.Errorf("done: %+v; confirm: %q", said, v.Prompt.Coming[0])
	}
	// Which is the gap this closes: with no code, that label cannot be made.
	if code, body := label(a); code != http.StatusUnprocessableEntity || !strings.Contains(body, "content binding resolved to an empty payload") {
		t.Errorf("Pine's label, with no code to draw: %d %s", code, body)
	}
}

// A Create that fails gives no code, and tried again gives the one it
// would have: the code is taken with the filing, not before it.
func TestAFlowsFailedFilingTakesNoCode(t *testing.T) {
	w := newWoodShop(t)
	srv := w.srv
	// The owner is required, and this flow leaves it to an answer that
	// may be empty: the filing is refused by the endpoint behind it.
	w.saveFlow(t, "leave", "Leave", flows.Definition{Version: flows.Version, CategoryIDs: []string{w.short.ID}, Steps: []flows.Step{
		{ID: "about", Kind: flows.KindForm, Questions: []flows.Question{{Key: "whose", Label: "Whose?"}}},
		{ID: "set", Kind: flows.KindSetFields, Fields: []flows.FieldValue{{Field: "owner", Value: "{whose}"}}},
		{ID: "file", Kind: flows.KindCreate, Name: "Board", Code: &flows.CodeSeries{Type: "code128", Like: "WM-0001"}},
		{ID: "done", Kind: flows.KindDone},
	}})
	sam := sessionCookie(t, srv, w.sam.ID)
	v := runAPI(t, srv, sam, http.MethodPost, "/api/v1/flows/leave/runs", "", http.StatusCreated)
	path := "/api/v1/flows/leave/runs/" + v.Run.ID
	bad := runAPI(t, srv, sam, http.MethodPost, path, `{"step":"about","answers":{"whose":""}}`, http.StatusBadRequest)
	if !strings.Contains(bad.Error, "Owner") || bad.Run.Finished {
		t.Fatalf("with no owner: %q, finished %v", bad.Error, bad.Run.Finished)
	}
	// Another run files meanwhile, and is the first of the series.
	v2 := runAPI(t, srv, sam, http.MethodPost, "/api/v1/flows/leave/runs", "", http.StatusCreated)
	v2 = runAPI(t, srv, sam, http.MethodPost, "/api/v1/flows/leave/runs/"+v2.Run.ID, `{"step":"about","answers":{"whose":"Sam"}}`, http.StatusOK)
	if !v2.Run.Finished || v2.Run.Values[flows.ValueCode] != "WM-0001" {
		t.Fatalf("the run that filed: finished %v with %q, want WM-0001", v2.Run.Finished, v2.Run.Values[flows.ValueCode])
	}
	all, _ := srv.store.ListAssets("", "")
	if len(all) != 1 {
		t.Errorf("%d assets, want the one that was filed", len(all))
	}
}

// Saving refuses a Create whose code cannot be given: a type that does not
// run in series, and an example that ends in no number or is no code of
// the type. One written well saves.
func TestSavingChecksACreatesCode(t *testing.T) {
	w := newWoodShop(t)
	admin := sessionCookie(t, w.srv, w.admin.ID)
	n := 0
	save := func(want int, genType, like string) string {
		n++
		body, _ := json.Marshal(map[string]any{"slug": "c" + string(rune('a'+n)), "name": "C", "definition": flows.Definition{Version: flows.Version, CategoryIDs: []string{w.short.ID}, Steps: []flows.Step{
			{ID: "set", Kind: flows.KindSetFields, Fields: []flows.FieldValue{{Field: "owner", Value: "{user}"}}},
			{ID: "file", Kind: flows.KindCreate, Name: "Board", Code: &flows.CodeSeries{Type: genType, Like: like}},
			{ID: "done", Kind: flows.KindDone},
		}}})
		rec := doJSON(t, w.srv, admin, http.MethodPost, "/api/v1/flows", string(body))
		if rec.Code != want {
			t.Errorf("%s like %q: %d, want %d: %s", genType, like, rec.Code, want, rec.Body)
		}
		return rec.Body.String()
	}
	for _, ok := range [][2]string{{"code128", "WM-0001"}, {"qr", "S-1"}, {"micro_qr", "7"}} {
		body := save(http.StatusCreated, ok[0], ok[1])
		if !strings.Contains(body, `"code":{"type":"`+ok[0]+`","like":"`+ok[1]+`"}`) {
			t.Errorf("saved, it reads back as %s", body)
		}
	}
	for _, bad := range [][3]string{
		{"nfc", "04:A2:3B:1C", `{"step":"file","message":"its code: nfc codes do not run in series, so there is no next one"}`},
		{"code128", "WM-", `its code: \"WM-\" does not end in a number, so nothing comes after it`},
		{"code128", "", "its code: give an example of the series, such as WM-0001"},
		{"barcode", "WM-1", `its code: \"barcode\" is no type of code`},
		{"code128", "Wöod-1", "is not a code128 code"},
	} {
		if body := save(http.StatusBadRequest, bad[0], bad[1]); !strings.Contains(body, bad[2]) {
			t.Errorf("%s like %q: %s, want %q", bad[0], bad[1], body, bad[2])
		}
	}
}
