package api

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/store"
)

// leakFixture is two scopes, tools and fiber, each on a category, and
// holders narrowed to one or both (#441).
type leakFixture struct {
	srv                        *Server
	st                         *store.Store
	tools, fiber               *models.Scope
	toolsCat, fiberCat         *models.Category
	toolsOnly, both, fiberOnly *http.Cookie
}

func newLeakFixture(t *testing.T, perms ...string) *leakFixture {
	t.Helper()
	srv, _, _ := setupTestServer(t)
	st := srv.store
	f := &leakFixture{srv: srv, st: st}
	var err error
	if f.tools, err = st.CreateScope("tools"); err != nil {
		t.Fatal(err)
	}
	if f.fiber, err = st.CreateScope("fiber"); err != nil {
		t.Fatal(err)
	}
	cat := func(name string, sc *models.Scope) *models.Category {
		t.Helper()
		c, err := st.CreateCategoryFrom(store.CategoryInput{Name: name, IsConsumable: true})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.SetCategoryScopes(c.ID, []string{sc.ID}); err != nil {
			t.Fatal(err)
		}
		return c
	}
	f.toolsCat, f.fiberCat = cat("Tools", f.tools), cat("Fiber", f.fiber)
	role, err := st.CreateRole(store.RoleInput{Name: "Keepers", Permissions: perms})
	if err != nil {
		t.Fatal(err)
	}
	holder := func(email string, scopes ...string) *http.Cookie {
		t.Helper()
		u, err := st.CreateNamedUser(email, email, "UserSecret123!", true)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.SetUserRoleAssignments(u.ID, []models.RoleAssignment{{RoleID: role.ID, ScopeIDs: scopes}}); err != nil {
			t.Fatal(err)
		}
		return sessionCookie(t, srv, u.ID)
	}
	f.toolsOnly = holder("tools@hackspace.org", f.tools.ID)
	f.fiberOnly = holder("fiber@hackspace.org", f.fiber.ID)
	f.both = holder("both@hackspace.org", f.tools.ID, f.fiber.ID)
	return f
}

func (f *leakFixture) asset(t *testing.T, name string, c *models.Category) string {
	t.Helper()
	a, err := f.st.CreateAsset(name, []string{c.ID}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return a.Asset.ID
}

// TestALinkMovesNothingTheRequestMayNotChange: putting a tool into a tools
// box takes it out of the fiber box it was in. A keeper of the tools alone
// may not change the fiber box, so may not move it out (#441).
func TestALinkMovesNothingTheRequestMayNotChange(t *testing.T) {
	f := newLeakFixture(t, "assets.read", "assets.write")
	fiberBox := f.asset(t, "Fiber box", f.fiberCat)
	toolsBox := f.asset(t, "Tools box", f.toolsCat)
	tool := f.asset(t, "Awl", f.toolsCat)
	if _, err := f.st.AddLink(fiberBox, containsType, tool, true); err != nil {
		t.Fatal(err)
	}
	history := func() int {
		events, _, err := f.st.ListAssetEvents(fiberBox, "", 100)
		if err != nil {
			t.Fatal(err)
		}
		return len(events)
	}
	before := history()
	body := `{"type_id":"` + containsType + `","asset_id":"` + tool + `","outgoing":true}`
	rec := doJSON(t, f.srv, f.toolsOnly, http.MethodPost, "/api/v1/assets/"+toolsBox+"/links", body)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("a keeper of the tools moved it out of the fiber box: %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "Fiber box") {
		t.Errorf("the refusal names the box it may not see: %s", rec.Body)
	}
	// Nothing changed: still in the fiber box, nothing written on it.
	if where, err := f.st.MovedFrom(toolsBox, containsType, tool, true); err != nil || where != fiberBox {
		t.Errorf("the tool is in %q (%v), want the fiber box", where, err)
	}
	if n := history(); n != before {
		t.Errorf("the fiber box's history gained %d entries", n-before)
	}
	// A keeper of both may.
	if rec := doJSON(t, f.srv, f.both, http.MethodPost, "/api/v1/assets/"+toolsBox+"/links", body); rec.Code != http.StatusOK {
		t.Errorf("a keeper of both: %d %s", rec.Code, rec.Body)
	}
}

// TestHistoryNamesOnlyAssetsTheRequestMayRead: a tools shelf's history
// records a fiber spool once kept on it; a reader of the tools alone sees
// the shelf's history without the spool's name.
func TestHistoryNamesOnlyAssetsTheRequestMayRead(t *testing.T) {
	f := newLeakFixture(t, "assets.read", "events.read")
	shelf := f.asset(t, "Tools shelf", f.toolsCat)
	spool := f.asset(t, "Merino spool", f.fiberCat)
	if _, err := f.st.AddLink(shelf, containsType, spool, true); err != nil {
		t.Fatal(err)
	}
	for who, c := range map[string]struct {
		cookie *http.Cookie
		sees   bool
	}{"tools only": {f.toolsOnly, false}, "both": {f.both, true}} {
		rec := doJSON(t, f.srv, c.cookie, http.MethodGet, "/api/v1/assets/"+shelf+"/history", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: history %d %s", who, rec.Code, rec.Body)
		}
		if got := strings.Contains(rec.Body.String(), "Merino spool"); got != c.sees {
			t.Errorf("%s: the history names the spool: %v, want %v", who, got, c.sees)
		}
		rec = doJSON(t, f.srv, c.cookie, http.MethodGet, "/api/v1/events", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: events %d %s", who, rec.Code, rec.Body)
		}
		var events struct {
			Events []models.Event `json:"events"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &events); err != nil {
			t.Fatal(err)
		}
		named := false
		for _, e := range events.Events {
			if e.AssetID != nil && *e.AssetID == shelf && strings.Contains(mustJSON(e), "Merino spool") {
				named = true
			}
		}
		if named != c.sees {
			t.Errorf("%s: the shelf's events name the spool: %v, want %v", who, named, c.sees)
		}
	}
}

// TestRedactedEventsNameOnlyReadableAssets checks the rule every history
// applies, on the shapes that carry other assets: a link, an asset a
// contract covers, and what an order made or restocked.
func TestRedactedEventsNameOnlyReadableAssets(t *testing.T) {
	readable := func(id string) bool { return id == "mine" }
	e := models.Event{Payload: models.EventPayload{
		Changes: []models.EventChange{
			{What: "link", Key: "mine", To: "My box"},
			{What: "link", Key: "theirs", To: "Their box"},
			{What: "asset", Key: "theirs", To: "Their lathe"},
			{What: "asset", Key: "mine", To: "My lathe"},
			{What: "name", From: "Old", To: "New"},
		},
		OrderLines: []models.EventOrderLine{
			{LineID: "l1", AssetID: "theirs", Assets: []models.NamedThing{{ID: "theirs", Name: "Their bolts"}, {ID: "mine", Name: "My bolts"}}},
			{LineID: "l2", AssetID: "mine"},
		},
	}}
	got := redactEvent(e, true, readable)
	var changes []string
	for _, c := range got.Payload.Changes {
		changes = append(changes, c.What+":"+c.To)
	}
	if want := []string{"link:My box", "asset:My lathe", "name:New"}; !slices.Equal(changes, want) {
		t.Errorf("changes %v, want %v", changes, want)
	}
	l1, l2 := got.Payload.OrderLines[0], got.Payload.OrderLines[1]
	if l1.AssetID != "" || len(l1.Assets) != 1 || l1.Assets[0].Name != "My bolts" || l2.AssetID != "mine" {
		t.Errorf("order lines %+v", got.Payload.OrderLines)
	}
	// The event as stored is untouched.
	if len(e.Payload.Changes) != 5 || e.Payload.OrderLines[0].AssetID != "theirs" {
		t.Error("redacting changed the event it was given")
	}
}

// TestOrderSuggestionsCountOnlyWhatTheRequestMaySee: a running-low category
// is suggested only to those who may read it.
func TestOrderSuggestionsCountOnlyWhatTheRequestMaySee(t *testing.T) {
	f := newLeakFixture(t, "assets.read", "vendors.manage")
	if _, _, err := f.st.SetRunningLow(f.toolsCat.ID, true); err != nil {
		t.Fatal(err)
	}
	f.asset(t, "Sandpaper", f.toolsCat)
	for who, c := range map[string]struct {
		cookie *http.Cookie
		sees   bool
	}{"fiber only": {f.fiberOnly, false}, "tools only": {f.toolsOnly, true}} {
		rec := doJSON(t, f.srv, c.cookie, http.MethodGet, "/api/v1/purchase-orders/suggestions", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", who, rec.Code, rec.Body)
		}
		if got := strings.Contains(rec.Body.String(), `"name":"Tools"`); got != c.sees {
			t.Errorf("%s: suggested the tools: %v, want %v: %s", who, got, c.sees, rec.Body)
		}
	}
}

// TestACodeFindsAnAssetForOneWhoMayReadIt: finding an asset by its code
// needs reading it, not scanning, and finds only what the request may read.
func TestACodeFindsAnAssetForOneWhoMayReadIt(t *testing.T) {
	f := newLeakFixture(t, "assets.read")
	coded := func(name, code string, c *models.Category) string {
		t.Helper()
		a, err := f.st.CreateAsset(name, []string{c.ID}, []models.AssetGeneratorKey{{GeneratorType: "qr", AssignedCode: code}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return a.Asset.ID
	}
	tool := coded("Awl", "HS-200", f.toolsCat)
	coded("Spool", "HS-201", f.fiberCat)
	for code, want := range map[string]string{"HS-200": `["` + tool + `"]`, "HS-201": `[]`, "HS-999": `[]`} {
		rec := doJSON(t, f.srv, f.toolsOnly, http.MethodGet, "/api/v1/codes/"+code, "")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"asset_ids":`+want) {
			t.Errorf("%s: %d %s, want %s", code, rec.Code, rec.Body, want)
		}
	}
	// Scanning, which MCP used, cannot find it for a reader without
	// assets.scan in tools: everyone may scan, but only in public.
	if rec := doJSON(t, f.srv, f.toolsOnly, http.MethodGet, "/api/v1/scan/HS-200", ""); rec.Code != http.StatusNotFound {
		t.Errorf("scan without assets.scan in tools: %d", rec.Code)
	}
}
