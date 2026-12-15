package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/flows"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/rbac"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/store"
)

// pairedMachine adds a machine and pairs it, in the store, and returns its
// ID and the credential it would present.
func pairedMachine(t *testing.T, srv *Server, name string) (id, credential string) {
	t.Helper()
	m, err := srv.store.CreateMachine(name, "code-"+name, time.Now().Add(time.Hour), false)
	if err != nil {
		t.Fatal(err)
	}
	credential = "bamr_" + name
	if _, err := srv.store.JoinMachine(store.MachineJoin{CodeHash: "code-" + name, IdentityKey: bytes.Repeat([]byte{7}, 32), CredentialHash: store.RelayCodeKey(credential)}); err != nil {
		t.Fatal(err)
	}
	return m.ID, credential
}

// asMachine makes a request presenting a machine's credential.
func asMachine(t *testing.T, srv *Server, credential, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Machine "+credential)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	return rec
}

func runAsMachine(t *testing.T, srv *Server, credential, method, path, body string, want int) FlowRunView {
	t.Helper()
	rec := asMachine(t, srv, credential, method, path, body)
	if rec.Code != want {
		t.Fatalf("%s %s: %d, want %d: %s", method, path, rec.Code, want, rec.Body)
	}
	var v FlowRunView
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// giveKiosk gives a machine the kiosk job as an admin signed in does, with
// a role narrowed to scopes.
func giveKiosk(t *testing.T, srv *Server, cookie *http.Cookie, machineID, roleID string, scopeIDs ...string) *httptest.ResponseRecorder {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"kiosk": map[string]any{"roles": []models.RoleAssignment{{RoleID: roleID, ScopeIDs: scopeIDs}}}})
	return doJSON(t, srv, cookie, http.MethodPut, "/api/v1/machines/"+machineID+"/jobs", string(body))
}

// leaveAndCollect saves a flow that files a board, and one that finds and
// archives what it filed.
func (w *woodShop) leaveAndCollect(t *testing.T) {
	t.Helper()
	leave := w.saveFlow(t, "leave", "Leave something", flows.Definition{Version: flows.Version, CategoryIDs: []string{w.short.ID}, Steps: []flows.Step{
		{ID: "about", Kind: flows.KindForm, Questions: []flows.Question{
			{Key: "name", Label: "What is it?", Required: true},
			{Key: "whose", Label: "Whose is it?", Default: "{user}", Required: true},
		}},
		{ID: "set", Kind: flows.KindSetFields, Fields: []flows.FieldValue{{Field: "owner", Value: "{whose}"}}},
		{ID: "file", Kind: flows.KindCreate, Name: "{name}"},
		{ID: "done", Kind: flows.KindDone, Text: "{user} filed {asset}."},
	}})
	w.saveFlow(t, "collect", "Collect it", flows.Definition{Version: flows.Version, CategoryIDs: []string{w.short.ID}, Steps: []flows.Step{
		{ID: "find", Kind: flows.KindFind, FindBy: []string{flows.FindScan, flows.FindList}, FiledBy: leave.ID},
		{ID: "gone", Kind: flows.KindChange, Changes: []flows.Change{{Kind: flows.ChangeArchive}}},
		{ID: "done", Kind: flows.KindDone},
	}})
}

// A machine given the kiosk job runs flows as itself (#412): with its own
// credential, held to its roles' scopes; the run is its alone; {user} is
// its name; and history says the kiosk did it, through the flow.
func TestAKioskRunsFlowsAsItself(t *testing.T) {
	w := newWoodShop(t)
	srv, st := w.srv, w.srv.store
	w.leaveAndCollect(t)
	admin := sessionCookie(t, srv, w.admin.ID)
	id, credential := pairedMachine(t, srv, "wood-shop")

	// Paired, with no job, it is nobody to the API: told why, at once.
	rec := asMachine(t, srv, credential, http.MethodPost, "/api/v1/flows/leave/runs", "")
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "has not been given the kiosk job") {
		t.Fatalf("with no kiosk job: %d %s", rec.Code, rec.Body)
	}
	if rec := asMachine(t, srv, "bamr_nobody", http.MethodPost, "/api/v1/flows/leave/runs", ""); rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "no paired machine's") {
		t.Fatalf("a credential nobody holds: %d %s", rec.Code, rec.Body)
	}

	if rec := giveKiosk(t, srv, admin, id, w.members.ID, w.scope.ID); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"kiosk":{"token_id":"`) {
		t.Fatalf("giving the kiosk job: %d %s", rec.Code, rec.Body)
	}
	// It is told what it is, and what it may do: its role, in its scope.
	rec = asMachine(t, srv, credential, http.MethodGet, "/api/v1/auth/me", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"kind":"machine"`) || !strings.Contains(rec.Body.String(), `"name":"wood-shop"`) ||
		!strings.Contains(rec.Body.String(), `"woodshop:flows.run"`) || strings.Contains(rec.Body.String(), `"user"`) {
		t.Fatalf("who it is: %d %s", rec.Code, rec.Body)
	}

	v := runAsMachine(t, srv, credential, http.MethodPost, "/api/v1/flows/leave/runs", "", http.StatusCreated)
	// {user} is the kiosk's name: the default of a question worth asking.
	if q := v.Prompt.Questions; len(q) != 2 || q[1].Default != "wood-shop" {
		t.Fatalf("the form: %+v", v.Prompt.Questions)
	}
	path := "/api/v1/flows/leave/runs/" + v.Run.ID
	// The run is the kiosk's alone: not a person's, nor another kiosk's.
	if rec := doJSON(t, srv, sessionCookie(t, srv, w.sam.ID), http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
		t.Errorf("the kiosk's run, read by a person: %d", rec.Code)
	}
	if rec := doJSON(t, srv, admin, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
		t.Errorf("the kiosk's run, read by an admin: %d", rec.Code)
	}
	other, otherCred := pairedMachine(t, srv, "metal-shop")
	if rec := giveKiosk(t, srv, admin, other, w.members.ID, w.scope.ID); rec.Code != http.StatusOK {
		t.Fatal(rec.Body)
	}
	if rec := asMachine(t, srv, otherCred, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
		t.Errorf("the kiosk's run, read by another kiosk: %d", rec.Code)
	}
	if rec := asMachine(t, srv, credential, http.MethodGet, path, ""); rec.Code != http.StatusOK {
		t.Errorf("the kiosk's run, read by the kiosk: %d %s", rec.Code, rec.Body)
	}

	v = runAsMachine(t, srv, credential, http.MethodPost, path, `{"step":"about","answers":{"name":"Oak","whose":"Sam"}}`, http.StatusOK)
	if !v.Run.Finished || v.Prompt.Asset == nil || v.Prompt.Text != "wood-shop filed Oak." {
		t.Fatalf("done: %+v", v)
	}
	oak, err := st.GetAssetByID(v.Prompt.Asset.ID)
	if err != nil || oak.FieldValues["owner"] != "Sam" {
		t.Fatalf("filed: %+v %v", oak, err)
	}
	// What it filed is recorded as the kiosk's, by the token its job is.
	m, _ := st.GetMachine(id)
	var filedBy, filedByUser any
	if err := st.QueryRow("SELECT token_id, user_id FROM flow_filings WHERE asset_id = ?", oak.Asset.ID).Scan(&filedBy, &filedByUser); err != nil || filedBy != m.Jobs.Kiosk.TokenID || filedByUser != nil {
		t.Errorf("filed by token %v, user %v (%v), want the kiosk's token %s", filedBy, filedByUser, err, m.Jobs.Kiosk.TokenID)
	}
	// History names the kiosk, as itself, through the flow.
	events, err := st.EventsSince(time.Now().Add(-time.Hour), 1000)
	if err != nil {
		t.Fatal(err)
	}
	named := 0
	for _, e := range events {
		if a := e.Payload.Actor; a != nil && e.Payload.Asset != nil && e.Payload.Asset.ID == oak.Asset.ID {
			if a.Name != "wood-shop" || !a.Token || !a.Machine || a.Email != "" {
				t.Errorf("%s was done by %+v, want the kiosk wood-shop", e.Kind, a)
			}
			named++
		}
	}
	if named == 0 {
		t.Error("no event about what the kiosk filed names who did it: the check above read nothing")
	}

	// A scanned asset offers the kiosk the flows that start from it, and
	// starting one there skips the finding.
	var scanned struct {
		Flows []FlowLink `json:"flows"`
	}
	rec = asMachine(t, srv, credential, http.MethodGet, "/api/v1/assets/"+oak.Asset.ID+"/flows", "")
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &scanned) != nil || len(scanned.Flows) != 1 || scanned.Flows[0].Slug != "collect" {
		t.Fatalf("the flows from what it filed: %d %s", rec.Code, rec.Body)
	}
	v = runAsMachine(t, srv, credential, http.MethodPost, "/api/v1/flows/collect/runs", `{"asset_id":"`+oak.Asset.ID+`"}`, http.StatusCreated)
	if !v.Run.Finished {
		t.Fatalf("collecting: %+v", v)
	}
	if a, _ := st.GetAssetByID(oak.Asset.ID); a.Asset.ArchivedAt == nil {
		t.Error("collected, it is not archived")
	}

	// Outside its scopes it finds nothing and is offered nothing: a thing
	// in the kitchen is not the wood shop kiosk's.
	kettle, _ := st.CreateAsset("Kettle", []string{w.kitchen.ID}, []models.AssetGeneratorKey{{GeneratorType: "qr", AssignedCode: "K-1"}}, nil)
	rec = asMachine(t, srv, credential, http.MethodGet, "/api/v1/assets/"+kettle.Asset.ID+"/flows", "")
	if rec.Code == http.StatusOK && !strings.Contains(rec.Body.String(), `"flows":[]`) {
		t.Errorf("the flows from an asset outside its scopes: %d %s", rec.Code, rec.Body)
	}
	if rec := asMachine(t, srv, credential, http.MethodGet, "/api/v1/assets/"+kettle.Asset.ID, ""); rec.Code != http.StatusNotFound {
		t.Errorf("an asset outside its scopes: %d", rec.Code)
	}
	// And a flow over the kitchen is no flow, to it.
	w.saveFlow(t, "tea", "Tea", flows.Definition{Version: flows.Version, CategoryIDs: []string{w.kitchen.ID}, Steps: []flows.Step{
		{ID: "file", Kind: flows.KindCreate, Name: "Tea"}, {ID: "done", Kind: flows.KindDone}}})
	if rec := asMachine(t, srv, credential, http.MethodPost, "/api/v1/flows/tea/runs", ""); rec.Code != http.StatusNotFound {
		t.Errorf("a flow outside its scopes: %d %s", rec.Code, rec.Body)
	}
}

// A kiosk is no person: whatever needs one refuses it, as it refuses a
// token holding roles; it is lent nothing; and a token holding the same
// roles, with nobody at it, still runs no flow.
func TestAKioskIsNoPerson(t *testing.T) {
	w := newWoodShop(t)
	srv, st := w.srv, w.srv.store
	admin := sessionCookie(t, srv, w.admin.ID)
	id, credential := pairedMachine(t, srv, "wood-shop")
	// Every permission there is, to show what holds it back is not one.
	all, err := st.CreateRole(store.RoleInput{Name: "Everything", Permissions: rbac.AllPermissions()})
	if err != nil {
		t.Fatal(err)
	}
	if rec := giveKiosk(t, srv, admin, id, all.ID); rec.Code != http.StatusOK {
		t.Fatal(rec.Body)
	}
	for _, c := range [][3]string{
		{http.MethodGet, "/api/v1/auth/tokens", ""},
		{http.MethodPost, "/api/v1/auth/tokens", `{"name":"mine"}`},
		{http.MethodPost, "/api/v1/tokens", `{"name":"way back in","role_ids":["` + all.ID + `"]}`},
		{http.MethodPut, "/api/v1/auth/password", `{"current_password":"x","new_password":"y"}`},
		{http.MethodPut, "/api/v1/machines/" + id + "/jobs", `{"kiosk":{"role_ids":["` + all.ID + `"]}}`},
	} {
		rec := asMachine(t, srv, credential, c[0], c[1], c[2])
		if rec.Code != http.StatusForbidden && rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s as a kiosk: %d %s, want it refused", c[0], c[1], rec.Code, rec.Body)
		}
	}
	// It holds the permission to manage machines, and may: but it gives
	// no kiosk job, its own or another's, which needs a person signed in.
	if rec := asMachine(t, srv, credential, http.MethodGet, "/api/v1/machines", ""); rec.Code != http.StatusOK {
		t.Errorf("listing machines, holding settings.manage: %d", rec.Code)
	}

	// Lent to whoever runs the flow, a thing is lent to nobody here.
	board, _ := st.CreateAsset("Walnut", []string{w.short.ID}, nil, map[string]string{"owner": "Sam"})
	w.saveFlow(t, "borrow", "Borrow it", flows.Definition{Version: flows.Version, CategoryIDs: []string{w.short.ID}, Steps: []flows.Step{
		{ID: "find", Kind: flows.KindFind, FindBy: []string{flows.FindList}},
		{ID: "lend", Kind: flows.KindChange, Changes: []flows.Change{{Kind: flows.ChangeBorrow}}},
		{ID: "done", Kind: flows.KindDone},
	}})
	// Saved where there is a kiosk, such a flow says a kiosk cannot run
	// that step; one that lends nothing says nothing.
	save := func(slug string, change flows.Change) string {
		body, _ := json.Marshal(map[string]any{"slug": slug, "name": slug, "definition": flows.Definition{Version: flows.Version, CategoryIDs: []string{w.short.ID}, Steps: []flows.Step{
			{ID: "find", Kind: flows.KindFind, FindBy: []string{flows.FindList}},
			{ID: "change", Kind: flows.KindChange, Changes: []flows.Change{change}},
			{ID: "done", Kind: flows.KindDone},
		}}})
		rec := doJSON(t, srv, admin, http.MethodPost, "/api/v1/flows", string(body))
		if rec.Code != http.StatusCreated {
			t.Fatalf("saving %s: %d %s", slug, rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	if body := save("lend", flows.Change{Kind: flows.ChangeBorrow}); !strings.Contains(body, `"warnings":["This flow lends what it finds to whoever runs it, and a kiosk is not a person`) {
		t.Errorf("a flow that lends, saved where there is a kiosk: %s", body)
	}
	if body := save("give-back", flows.Change{Kind: flows.ChangeReturn}); strings.Contains(body, "warnings") {
		t.Errorf("a flow that lends nothing: %s", body)
	}
	bad := runAsMachine(t, srv, credential, http.MethodPost, "/api/v1/flows/borrow/runs", `{"asset_id":"`+board.Asset.ID+`"}`, http.StatusBadRequest)
	if !strings.Contains(bad.Error, "lends Walnut to whoever runs the flow, and a kiosk is not a person") {
		t.Errorf("borrowing at a kiosk: %q", bad.Error)
	}
	if a, _ := st.GetAssetByID(board.Asset.ID); a.Loan != nil {
		t.Errorf("the kiosk was lent it: %+v", a.Loan)
	}
	// A person is lent it, by the same flow: the refusal is the kiosk's.
	sam := sessionCookie(t, srv, w.sam.ID)
	if err := st.SetUserRoleAssignments(w.sam.ID, []models.RoleAssignment{{RoleID: all.ID}}); err != nil {
		t.Fatal(err)
	}
	if v := runAPI(t, srv, sam, http.MethodPost, "/api/v1/flows/borrow/runs", `{"asset_id":"`+board.Asset.ID+`"}`, http.StatusCreated); !v.Run.Finished {
		t.Errorf("a person, borrowing: %+v", v)
	}

	// With no kiosk left, a flow that lends says nothing of one.
	if rec := doJSON(t, srv, admin, http.MethodPut, "/api/v1/machines/"+id+"/jobs", `{"kiosk":null}`); rec.Code != http.StatusOK {
		t.Fatal(rec.Body)
	}
	if body := save("lend-again", flows.Change{Kind: flows.ChangeBorrow}); strings.Contains(body, "warnings") {
		t.Errorf("a flow that lends, saved where there is no kiosk: %s", body)
	}

	// A token holding the kiosk's roles is still nobody to a flow.
	token := tokenWith(t, srv, w.admin.ID, "Script", rbac.PermFlowsRun, rbac.PermAssetsRead, rbac.PermAssetsWrite)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/flows/borrow/runs", strings.NewReader(""))
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "someone signed in, or a kiosk") {
		t.Errorf("a token holding roles, running a flow: %d %s", rec.Code, rec.Body)
	}
}

// The kiosk job is given by a person signed in who may make API tokens,
// since it holds roles as one does; it is changed, and taken away, apart
// from pairing; and it ends at once, with the runs it had under way.
func TestTheKioskJobIsGivenAndTakenLikeAToken(t *testing.T) {
	w := newWoodShop(t)
	srv, st := w.srv, w.srv.store
	w.leaveAndCollect(t)
	admin := sessionCookie(t, srv, w.admin.ID)
	id, credential := pairedMachine(t, srv, "wood-shop")
	give := `{"kiosk":{"roles":[{"role_id":"` + w.members.ID + `","scope_ids":["` + w.scope.ID + `"]}]}}`

	// With settings.manage alone, machines are managed and no kiosk made.
	settings := userWithPermissions(t, srv, "settings@example.com", rbac.PermSettingsManage)
	if rec := doJSON(t, srv, settings, http.MethodPut, "/api/v1/machines/"+id+"/jobs", give); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "users.manage") {
		t.Errorf("without users.manage: %d %s", rec.Code, rec.Body)
	}
	// Nor by a token, whatever it holds: a person signs in to give it.
	req := httptest.NewRequest(http.MethodPut, "/api/v1/machines/"+id+"/jobs", strings.NewReader(give))
	req.Header.Set("Authorization", "Bearer "+tokenWith(t, srv, w.admin.ID, "Admin's script", rbac.PermSettingsManage, rbac.PermUsersManage))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "needs a person signed in") {
		t.Errorf("given by a token: %d %s", rec.Code, rec.Body)
	}
	for body, why := range map[string]string{
		`{"kiosk":{"roles":[]}}`:          "A kiosk needs at least one role",
		`{"kiosk":{"role_ids":["nope"]}}`: "nope",
		`{"kiosk":"yes"}`:                 "kiosk is {roles: [{role_id, scope_ids}]}",
		`{"kiosk":{"roles":[{"role_id":"` + w.members.ID + `","scope_ids":["nope"]}]}}`: "nope",
	} {
		if rec := doJSON(t, srv, admin, http.MethodPut, "/api/v1/machines/"+id+"/jobs", body); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), why) {
			t.Errorf("%s: %d %s, want 400 saying %q", body, rec.Code, rec.Body, why)
		}
	}
	if m, _ := st.GetMachine(id); m.Jobs.Kiosk != nil {
		t.Fatalf("after the refusals, it holds the job: %+v", m.Jobs.Kiosk)
	}

	if rec := doJSON(t, srv, admin, http.MethodPut, "/api/v1/machines/"+id+"/jobs", give); rec.Code != http.StatusOK {
		t.Fatalf("given: %d %s", rec.Code, rec.Body)
	}
	m, _ := st.GetMachine(id)
	if k := m.Jobs.Kiosk; k == nil || len(k.Roles) != 1 || k.Roles[0].RoleID != w.members.ID || len(k.Roles[0].ScopeIDs) != 1 || m.Jobs.Relay {
		t.Fatalf("its jobs: %+v", m.Jobs)
	}
	first := m.Jobs.Kiosk.TokenID
	// Its job is no token to list, or to revoke as one.
	body := doJSON(t, srv, admin, http.MethodGet, "/api/v1/tokens", "").Body.String()
	if strings.Contains(body, first) || strings.Contains(body, `"name":"wood-shop"`) {
		t.Errorf("the kiosk job is listed among the tokens: %s", body)
	}
	if rec := doJSON(t, srv, admin, http.MethodDelete, "/api/v1/tokens/"+first, ""); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "a machine's kiosk job") {
		t.Errorf("revoking the kiosk job as a token: %d %s", rec.Code, rec.Body)
	}

	v := runAsMachine(t, srv, credential, http.MethodPost, "/api/v1/flows/leave/runs", "", http.StatusCreated)
	path := "/api/v1/flows/leave/runs/" + v.Run.ID
	// Its roles changed, it is the same kiosk, with the run it had, and
	// may now do less: a role that runs no flows.
	nothing, _ := st.CreateRole(store.RoleInput{Name: "Readers", Permissions: []string{rbac.PermAssetsRead}})
	if rec := giveKiosk(t, srv, admin, id, nothing.ID); rec.Code != http.StatusOK {
		t.Fatal(rec.Body)
	}
	if m, _ := st.GetMachine(id); m.Jobs.Kiosk == nil || m.Jobs.Kiosk.TokenID != first || m.Jobs.Kiosk.Roles[0].RoleID != nothing.ID {
		t.Errorf("its roles changed: %+v", m.Jobs.Kiosk)
	}
	if rec := asMachine(t, srv, credential, http.MethodPost, "/api/v1/flows/leave/runs", ""); rec.Code != http.StatusForbidden {
		t.Errorf("starting a run with a role that runs none: %d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, srv, admin, http.MethodPut, "/api/v1/machines/"+id+"/jobs", give); rec.Code != http.StatusOK {
		t.Fatal(rec.Body)
	}
	if rec := asMachine(t, srv, credential, http.MethodGet, path, ""); rec.Code != http.StatusOK {
		t.Errorf("the run it had, its roles changed and changed back: %d %s", rec.Code, rec.Body)
	}

	// Taken away by whoever manages machines: it is nobody at once, its
	// run is gone, and it is paired still.
	if rec := doJSON(t, srv, settings, http.MethodPut, "/api/v1/machines/"+id+"/jobs", `{"kiosk":null}`); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"kiosk"`) {
		t.Fatalf("taking it away: %d %s", rec.Code, rec.Body)
	}
	if rec := asMachine(t, srv, credential, http.MethodGet, path, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("after the job was taken away: %d %s", rec.Code, rec.Body)
	}
	if _, err := st.GetFlowRun(v.Run.ID); err == nil {
		t.Error("the run it had under way is still there")
	}
	if m, _ := st.GetMachine(id); !m.Paired || m.Jobs.Kiosk != nil {
		t.Errorf("after: %+v", m)
	}
	// Given again, it is a new job, and what the old one did is its still.
	if rec := doJSON(t, srv, admin, http.MethodPut, "/api/v1/machines/"+id+"/jobs", give); rec.Code != http.StatusOK {
		t.Fatal(rec.Body)
	}
	if m, _ := st.GetMachine(id); m.Jobs.Kiosk == nil || m.Jobs.Kiosk.TokenID == first {
		t.Errorf("given again: %+v", m.Jobs.Kiosk)
	}
	if old, err := st.GetToken(first); err != nil || old.RevokedAt == nil || old.Name != "wood-shop" {
		t.Errorf("the job it had before: %+v %v", old, err)
	}

	// Revoking the machine ends the job with it.
	if rec := doJSON(t, srv, settings, http.MethodDelete, "/api/v1/machines/"+id, ""); rec.Code != http.StatusOK {
		t.Fatal(rec.Body)
	}
	if rec := asMachine(t, srv, credential, http.MethodGet, "/api/v1/auth/me", ""); rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "no paired machine's") {
		t.Errorf("after the machine was revoked: %d %s", rec.Code, rec.Body)
	}
	var live int
	if err := st.QueryRow("SELECT COUNT(*) FROM api_tokens WHERE machine_id = ? AND revoked_at IS NULL", id).Scan(&live); err != nil || live != 0 {
		t.Errorf("%d kiosk job(s) of the revoked machine not ended (%v)", live, err)
	}
}

// Over MCP an assistant managing machines sees a kiosk's job and may take
// it away; no tool gives it, which stays with a person signed in.
func TestMCPTakesTheKioskJobAndNeverGivesIt(t *testing.T) {
	w := newWoodShop(t)
	srv, st := w.srv, w.srv.store
	id, credential := pairedMachine(t, srv, "wood-shop")
	if rec := giveKiosk(t, srv, sessionCookie(t, srv, w.admin.ID), id, w.members.ID, w.scope.ID); rec.Code != http.StatusOK {
		t.Fatal(rec.Body)
	}
	cs := mcpSession(t, srv, tokenWith(t, srv, w.admin.ID, "Admin's", rbac.PermSettingsManage, rbac.PermUsersManage))
	var listed struct {
		Machines []machineView `json:"machines"`
	}
	structured(t, callTool(t, cs, "list_machines", map[string]any{}), &listed)
	if len(listed.Machines) != 1 || listed.Machines[0].Jobs.Kiosk == nil || listed.Machines[0].Jobs.Kiosk.Roles[0].RoleID != w.members.ID {
		t.Fatalf("listed: %+v", listed.Machines)
	}
	// A job not named is left as it is.
	callTool(t, cs, "set_machine_jobs", map[string]any{"id": id})
	if m, _ := st.GetMachine(id); m.Jobs.Kiosk == nil {
		t.Fatal("naming no job took the kiosk job away")
	}
	callTool(t, cs, "set_machine_jobs", map[string]any{"id": id, "take_kiosk": true})
	if m, _ := st.GetMachine(id); m.Jobs.Kiosk != nil {
		t.Errorf("after take_kiosk: %+v", m.Jobs.Kiosk)
	}
	if rec := asMachine(t, srv, credential, http.MethodGet, "/api/v1/auth/me", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("the machine, its kiosk job taken away over MCP: %d", rec.Code)
	}
	// What the tool takes says nothing that could give the job.
	tools, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, tool := range tools.Tools {
		if tool.Name != "set_machine_jobs" {
			continue
		}
		found = true
		schema, _ := json.Marshal(tool.InputSchema)
		if strings.Contains(string(schema), "role") || !strings.Contains(string(schema), "take_kiosk") {
			t.Errorf("set_machine_jobs takes %s: want take_kiosk, and nothing of roles", schema)
		}
	}
	if !found {
		t.Error("set_machine_jobs is not offered: the check above read nothing")
	}
}
