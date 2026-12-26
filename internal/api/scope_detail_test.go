package api

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/rbac"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/store"
)

// TestAScopesPage follows a scope's page (#438): what it covers, and who
// holds what in it, written by hand from the setup below.
func TestAScopesPage(t *testing.T) {
	srv, admin, _ := setupTestServer(t)
	cookie := sessionCookie(t, srv, admin.ID)
	st := srv.store
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	tools, err := st.CreateScope("tools")
	must(err)
	garden, err := st.CreateScope("garden")
	must(err)
	toolsCat, err := st.CreateCategoryFrom(store.CategoryInput{Name: "Tools"})
	must(err)
	_, err = st.SetCategoryScopes(toolsCat.ID, []string{tools.ID})
	must(err)
	drills, err := st.CreateCategoryFrom(store.CategoryInput{Name: "Drills", ParentID: &toolsCat.ID})
	must(err)
	kitchen, err := st.CreateCategoryFrom(store.CategoryInput{Name: "Kitchen"})
	must(err)
	_, err = st.CreateAsset("Drill", []string{drills.ID}, nil, nil)
	must(err)
	_, err = st.CreateAsset("Saw", []string{toolsCat.ID}, nil, nil)
	must(err)
	gone, err := st.CreateAsset("Old saw", []string{toolsCat.ID}, nil, nil)
	must(err)
	must(st.DeleteAsset(gone.Asset.ID))
	_, err = st.CreateAsset("Kettle", []string{kitchen.ID}, nil, nil)
	must(err)
	_, err = st.CreateVendor(store.VendorInput{Name: "Tool shop", ScopeIDs: []string{tools.ID}})
	must(err)

	keepers, err := st.CreateRole(store.RoleInput{Name: "Keepers", Permissions: []string{rbac.PermAssetsRead, rbac.PermAssetsWrite, rbac.PermSettingsManage}})
	must(err)
	members, err := st.CreateRole(store.RoleInput{Name: "Members", Permissions: []string{rbac.PermAssetsRead}})
	must(err)
	cooks, err := st.CreateRole(store.RoleInput{Name: "Cooks", Permissions: []string{rbac.PermStockRecord}})
	must(err)
	user := func(email string, roles ...models.RoleAssignment) *models.User {
		t.Helper()
		u, err := st.CreateNamedUser(email, email, "UserSecret123!", true)
		must(err)
		must(st.SetUserRoleAssignments(u.ID, roles))
		return u
	}
	inTools := []string{tools.ID}
	keeper := user("keeper@hackspace.org", models.RoleAssignment{RoleID: keepers.ID, ScopeIDs: inTools})
	// The member holds reading everywhere, and keepers' roles in the garden:
	// only the first gives anything in tools.
	member := user("member@hackspace.org", models.RoleAssignment{RoleID: members.ID}, models.RoleAssignment{RoleID: keepers.ID, ScopeIDs: []string{garden.ID}})
	user("cook@hackspace.org", models.RoleAssignment{RoleID: cooks.ID, ScopeIDs: []string{garden.ID}})
	gone2 := user("gone@hackspace.org", models.RoleAssignment{RoleID: keepers.ID, ScopeIDs: inTools})
	must(st.UpdateUserStatus(gone2.ID, false))
	tok, _, err := st.CreateTokenWithRoles("Tool scanner", []models.RoleAssignment{{RoleID: members.ID, ScopeIDs: inTools}}, nil, "")
	must(err)
	_, _, err = st.CreatePersonalToken(keeper.ID, "Keeper laptop", nil)
	must(err)

	get := func(id string) models.ScopeDetail {
		t.Helper()
		rec := doJSON(t, srv, cookie, http.MethodGet, "/api/v1/scopes/"+id, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("scope %s: %d %s", id, rec.Code, rec.Body)
		}
		var d models.ScopeDetail
		must(json.Unmarshal(rec.Body.Bytes(), &d))
		return d
	}
	d := get(tools.ID)
	var cats []string
	for _, c := range d.Categories {
		own := "from above"
		if c.Own {
			own = "own"
		}
		cats = append(cats, c.Name+" "+own)
	}
	slices.Sort(cats)
	if want := []string{"Drills from above", "Tools own"}; !slices.Equal(cats, want) {
		t.Errorf("categories %v, want %v", cats, want)
	}
	if d.Assets != 2 {
		t.Errorf("%d assets, want 2: the drill and the saw, not the archived saw nor the kettle", d.Assets)
	}
	if len(d.Vendors) != 1 || d.Vendors[0].Name != "Tool shop" {
		t.Errorf("vendors %+v", d.Vendors)
	}
	holders := map[string]string{}
	for _, h := range d.Holders {
		var roles []string
		for _, r := range h.Roles {
			roles = append(roles, r.Name+" "+r.Where)
		}
		holders[h.Kind+" "+h.Name] = strings.Join(h.Permissions, ",") + " by " + strings.Join(roles, ",")
	}
	// The keeper, narrowed here (settings.manage is not given in a scope); the
	// member, given everywhere; the token, narrowed here. Not the cook
	// (garden), the deactivated keeper, or the personal token (its user's).
	want := map[string]string{
		"user keeper@hackspace.org": "assets.read,assets.write by Keepers here",
		"user member@hackspace.org": "assets.read by Members everywhere",
		"token Tool scanner":        "assets.read by Members here",
	}
	for k, v := range want {
		if holders[k] != v {
			t.Errorf("%s holds %q, want %q", k, holders[k], v)
		}
	}
	for k := range holders {
		if _, ok := want[k]; !ok && k != "user "+admin.Email {
			t.Errorf("%s is listed, and should not be", k)
		}
	}
	_ = tok

	// An empty scope says so.
	if e := get(garden.ID); len(e.Categories) != 0 || e.Assets != 0 {
		t.Errorf("garden: %+v", e)
	}

	// Put on the kitchen alone: off the tools, which takes the drills with them.
	rec := doJSON(t, srv, cookie, http.MethodPut, "/api/v1/scopes/"+tools.ID+"/categories", `{"category_ids":["`+kitchen.ID+`"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("setting categories: %d %s", rec.Code, rec.Body)
	}
	d = get(tools.ID)
	if len(d.Categories) != 1 || d.Categories[0].Name != "Kitchen" || !d.Categories[0].Own || d.Assets != 1 {
		t.Errorf("after: %+v, %d assets", d.Categories, d.Assets)
	}
	if own, _ := st.CategoryScopes(toolsCat.ID); len(own) != 0 {
		t.Errorf("the tools category kept the scope: %v", own)
	}

	var defaultID string
	must(st.QueryRow("SELECT id FROM scopes WHERE name = ?", rbac.DefaultScope).Scan(&defaultID))
	for what, c := range map[string]struct {
		method, path, body string
		want               int
	}{
		"the default scope on a category": {http.MethodPut, "/api/v1/scopes/" + defaultID + "/categories", `{"category_ids":["` + kitchen.ID + `"]}`, http.StatusConflict},
		"an unknown category":             {http.MethodPut, "/api/v1/scopes/" + tools.ID + "/categories", `{"category_ids":["no-such"]}`, http.StatusNotFound},
		"no list":                         {http.MethodPut, "/api/v1/scopes/" + tools.ID + "/categories", `{}`, http.StatusBadRequest},
		"an unknown scope":                {http.MethodGet, "/api/v1/scopes/no-such", "", http.StatusNotFound},
	} {
		if rec := doJSON(t, srv, cookie, c.method, c.path, c.body); rec.Code != c.want {
			t.Errorf("%s: %d, want %d: %s", what, rec.Code, c.want, rec.Body)
		}
	}
	// A refused change changes nothing.
	if d := get(tools.ID); len(d.Categories) != 1 || d.Categories[0].Name != "Kitchen" {
		t.Errorf("a refused change changed the scope: %+v", d.Categories)
	}
	if rec := doJSON(t, srv, sessionCookie(t, srv, member.ID), http.MethodGet, "/api/v1/scopes/"+tools.ID, ""); rec.Code != http.StatusForbidden {
		t.Errorf("without users.manage: %d", rec.Code)
	}
}
