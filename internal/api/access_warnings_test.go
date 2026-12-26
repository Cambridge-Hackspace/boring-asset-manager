package api

import (
	"encoding/json"
	"net/http"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/rbac"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/store"
)

// TestAccessWarningsCatchTheSpacesThreeAdmins builds the three narrowed
// admins found at the space when the access epic (#444) was filed, and
// checks each raises the warning that explains it: the warnings' oracle,
// fed the broken setups they exist for.
func TestAccessWarningsCatchTheSpacesThreeAdmins(t *testing.T) {
	srv, admin, _ := setupTestServer(t)
	cookie := sessionCookie(t, srv, admin.ID)
	st := srv.store
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	scope := func(name string, onCategory bool) *models.Scope {
		t.Helper()
		sc, err := st.CreateScope(name)
		must(err)
		if onCategory {
			c, err := st.CreateCategoryFrom(store.CategoryInput{Name: name + " things"})
			must(err)
			_, err = st.SetCategoryScopes(c.ID, []string{sc.ID})
			must(err)
		}
		return sc
	}
	printing, fiber, machining := scope("printing", true), scope("fiber_arts", true), scope("machining", false)
	var adminRole string
	must(st.QueryRow("SELECT id FROM roles WHERE name = ?", store.AdminRoleName).Scan(&adminRole))
	member, err := st.CreateRole(store.RoleInput{Name: "member", Permissions: []string{rbac.PermAssetsRead, rbac.PermAssetsWrite, rbac.PermLabelsPrint}})
	must(err)
	user := func(email string, roles ...models.RoleAssignment) {
		t.Helper()
		u, err := st.CreateNamedUser(email, strings.Split(email, "@")[0], "UserSecret123!", true)
		must(err)
		must(st.SetUserRoleAssignments(u.ID, roles))
	}
	user("ash@hackspace.org", models.RoleAssignment{RoleID: adminRole, ScopeIDs: []string{printing.ID}})
	user("abby@hackspace.org", models.RoleAssignment{RoleID: adminRole, ScopeIDs: []string{fiber.ID}}, models.RoleAssignment{RoleID: member.ID})
	user("matteo@hackspace.org", models.RoleAssignment{RoleID: adminRole, ScopeIDs: []string{machining.ID}})

	rec := doJSON(t, srv, cookie, http.MethodGet, "/api/v1/access/warnings", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("warnings: %d %s", rec.Code, rec.Body)
	}
	var out struct {
		Warnings []models.AccessWarning `json:"warnings"`
	}
	must(json.Unmarshal(rec.Body.Bytes(), &out))
	got := map[string]models.AccessWarning{}
	var keys []string
	for _, w := range out.Warnings {
		who := ""
		if w.Holder != nil {
			who = w.Holder.Name
		}
		k := w.Kind + " " + who + " " + strings.Join(w.Scopes, ",")
		got[k] = w
		keys = append(keys, k)
	}
	sort.Strings(keys)
	want := []string{
		"dropped abby fiber_arts",
		"dropped ash printing",
		"dropped matteo machining",
		"empty_scope  machining",
		"outranked abby fiber_arts",
	}
	if !slices.Equal(keys, want) {
		t.Fatalf("warnings %v, want %v", keys, want)
	}
	// The member role, held everywhere, outranks abby's admin in fiber arts
	// for what both give, label printing among them since it can be given in
	// a scope (#442).
	o := got["outranked abby fiber_arts"]
	if !slices.Equal(o.By, []string{"member"}) || !slices.Equal(o.Permissions, []string{rbac.PermAssetsRead, rbac.PermAssetsWrite, rbac.PermLabelsPrint}) {
		t.Errorf("outranked: %+v", o)
	}
	if !strings.Contains(o.Message, "member already gives") || !strings.Contains(o.Message, "Narrow member too") {
		t.Errorf("the message does not say what to change: %s", o.Message)
	}
	// What narrowing drops, named: labels and categories among them.
	d := got["dropped ash printing"]
	for _, p := range []string{rbac.PermSettingsManage, rbac.PermUsersManage, rbac.PermIconsManage} {
		if !slices.Contains(d.Permissions, p) {
			t.Errorf("dropped does not name %s: %v", p, d.Permissions)
		}
	}
	e := got["empty_scope  machining"]
	if e.ScopeID != machining.ID || len(e.Holders) != 1 || e.Holders[0].Name != "matteo" || !strings.Contains(e.Message, "Put it on the categories it is for") {
		t.Errorf("empty scope: %+v", e)
	}
}

// TestAccessWarningsSayNothingWhenAllIsAsItLooks: a role of scopable
// permissions given in a scope on a category, beside nothing that outranks
// it, raises no warning.
func TestAccessWarningsSayNothingWhenAllIsAsItLooks(t *testing.T) {
	srv, admin, _ := setupTestServer(t)
	cookie := sessionCookie(t, srv, admin.ID)
	st := srv.store
	sc, err := st.CreateScope("tools")
	if err != nil {
		t.Fatal(err)
	}
	c, _ := st.CreateCategoryFrom(store.CategoryInput{Name: "Tools"})
	if _, err := st.SetCategoryScopes(c.ID, []string{sc.ID}); err != nil {
		t.Fatal(err)
	}
	// A scope on a vendor only is not empty; default holds every asset in
	// no other scope, though it is on no category.
	stores, err := st.CreateScope("stores")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateVendor(store.VendorInput{Name: "Timber yard", ScopeIDs: []string{stores.ID}}); err != nil {
		t.Fatal(err)
	}
	var defaultID, publicID string
	if err := st.QueryRow("SELECT id FROM scopes WHERE name = ?", rbac.DefaultScope).Scan(&defaultID); err != nil {
		t.Fatal(err)
	}
	if err := st.QueryRow("SELECT id FROM roles WHERE name = ?", rbac.PublicRole).Scan(&publicID); err != nil {
		t.Fatal(err)
	}
	// Everyone may scan everywhere: that is the public role's, not this
	// holder's to narrow, so it outranks nothing here.
	if _, err := st.UpdateRole(publicID, store.RoleInput{Name: rbac.PublicRole, Permissions: []string{"public:" + rbac.PermAssetsRead, rbac.PermAssetsScan}}); err != nil {
		t.Fatal(err)
	}
	keepers, _ := st.CreateRole(store.RoleInput{Name: "Keepers", Permissions: []string{rbac.PermAssetsRead, rbac.PermAssetsWrite, rbac.PermAssetsScan}})
	readers, _ := st.CreateRole(store.RoleInput{Name: "Readers", Permissions: []string{rbac.PermAssetsTrack}})
	// Two roles narrowed to different scopes share assets.read: neither is
	// given everywhere, so neither outranks the other.
	buyers, _ := st.CreateRole(store.RoleInput{Name: "Buyers", Permissions: []string{rbac.PermAssetsRead}})
	u, _ := st.CreateNamedUser("k@hackspace.org", "K", "UserSecret123!", true)
	if err := st.SetUserRoleAssignments(u.ID, []models.RoleAssignment{
		{RoleID: keepers.ID, ScopeIDs: []string{sc.ID}},
		{RoleID: readers.ID},
		{RoleID: buyers.ID, ScopeIDs: []string{stores.ID, defaultID}},
	}); err != nil {
		t.Fatal(err)
	}
	rec := doJSON(t, srv, cookie, http.MethodGet, "/api/v1/access/warnings", "")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"warnings":[]}` {
		t.Errorf("warnings: %d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, srv, sessionCookie(t, srv, u.ID), http.MethodGet, "/api/v1/access/warnings", ""); rec.Code != http.StatusForbidden {
		t.Errorf("without users.manage: %d", rec.Code)
	}
}
