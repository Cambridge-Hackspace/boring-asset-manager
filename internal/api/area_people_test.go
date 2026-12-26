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

// giverFixture is the area fixture with roles.give in tools: Alice, an admin
// of the tools area who gives roles, writes and reads there (and reads
// everywhere, as Readers). Bob reaches tools by holding Readers everywhere;
// Charlie by holding Readers narrowed to tools.
type giverFixture struct {
	*areaFixture
	bob, charlie               *models.User
	adminID                    string
	readers, writers, deleters *models.RoleWithPermissions
}

func newGiverFixture(t *testing.T) *giverFixture {
	t.Helper()
	f := &giverFixture{areaFixture: newAreaFixture(t, rbac.PermRolesGive, rbac.PermAssetsWrite, rbac.PermAssetsRead)}
	st := f.st
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	roles, err := st.ListRoles()
	must(err)
	for i := range roles {
		if roles[i].Name == "Readers" {
			f.readers = &roles[i]
		}
	}
	f.writers, err = st.CreateRole(store.RoleInput{Name: "Writers", Permissions: []string{rbac.PermAssetsWrite}})
	must(err)
	f.deleters, err = st.CreateRole(store.RoleInput{Name: "Deleters", Permissions: []string{rbac.PermAssetsDelete}})
	must(err)
	f.bob, err = st.CreateNamedUser("bob@hackspace.org", "Bob", "UserSecret123!", true)
	must(err)
	must(st.SetUserRoleAssignments(f.bob.ID, []models.RoleAssignment{{RoleID: f.readers.ID}}))
	f.charlie, err = st.CreateNamedUser("charlie@hackspace.org", "Charlie", "UserSecret123!", true)
	must(err)
	must(st.SetUserRoleAssignments(f.charlie.ID, []models.RoleAssignment{{RoleID: f.readers.ID, ScopeIDs: []string{f.tools.ID}}}))
	users, err := st.ListUsers()
	must(err)
	for _, u := range users {
		if !strings.HasSuffix(u.Email, "@hackspace.org") {
			f.adminID = u.ID
		}
	}
	return f
}

func (f *giverFixture) in(r *models.RoleWithPermissions, scopes ...*models.Scope) models.RoleAssignment {
	a := models.RoleAssignment{RoleID: r.ID, ScopeIDs: []string{}}
	for _, sc := range scopes {
		a.ScopeIDs = append(a.ScopeIDs, sc.ID)
	}
	return a
}

func rolesBody(as ...models.RoleAssignment) string {
	if as == nil {
		as = []models.RoleAssignment{}
	}
	b, _ := json.Marshal(map[string]any{"roles": as})
	return string(b)
}

// held is a user's assignments as role name and scope names, sorted, to
// compare: "Readers", "Writers in tools".
func (f *giverFixture) held(t *testing.T, id string) []string {
	t.Helper()
	all, err := f.st.UserRoleAssignments()
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	roles, err := f.st.ListRoles()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range roles {
		names[r.ID] = r.Name
	}
	scopes := map[string]string{f.tools.ID: "tools", f.fiber.ID: "fiber"}
	out := []string{}
	for _, a := range all[id] {
		s := names[a.RoleID]
		if len(a.ScopeIDs) > 0 {
			ws := []string{}
			for _, sid := range a.ScopeIDs {
				ws = append(ws, scopes[sid])
			}
			sort.Strings(ws)
			s += " in " + strings.Join(ws, "+")
		}
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func same(a []string, b ...string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestAliceGivesRolesInHerArea: roles.give in tools gives a role narrowed to
// tools, and takes away what is narrowed to tools, never a role given
// everywhere: she removes Charlie from tools, not Bob (#443).
func TestAliceGivesRolesInHerArea(t *testing.T) {
	f := newGiverFixture(t)
	alice := f.areaAdmin
	roles := func(u *models.User) string { return "/api/v1/users/" + u.ID + "/roles" }

	// Bob: Writers in tools added; his Readers everywhere, which she does
	// not see, stays.
	f.expect(t, "give Bob Writers in tools", alice, http.MethodPut, roles(f.bob), rolesBody(f.in(f.writers, f.tools)), http.StatusOK)
	if got := f.held(t, f.bob.ID); !same(got, "Readers", "Writers in tools") {
		t.Errorf("Bob holds %v", got)
	}
	perms, err := f.st.GetUserPermissions(f.bob.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !rbac.Allows(perms, rbac.PermAssetsWrite, []string{"tools"}) || rbac.Allows(perms, rbac.PermAssetsWrite, []string{"fiber"}) {
		t.Errorf("Bob writes in tools %v, in fiber %v; want tools alone", rbac.Allows(perms, rbac.PermAssetsWrite, []string{"tools"}), rbac.Allows(perms, rbac.PermAssetsWrite, []string{"fiber"}))
	}
	// Taking away all she sees takes away Writers in tools, and leaves Bob a
	// member everywhere, so of tools too.
	f.expect(t, "take Bob's roles in tools away", alice, http.MethodPut, roles(f.bob), rolesBody(), http.StatusOK)
	if got := f.held(t, f.bob.ID); !same(got, "Readers") {
		t.Errorf("after taking his roles in tools away, Bob holds %v; want Readers everywhere, untouched", got)
	}
	// Charlie's Readers is narrowed to tools: hers to take away.
	f.expect(t, "take Charlie's roles in tools away", alice, http.MethodPut, roles(f.charlie), rolesBody(), http.StatusOK)
	if got := f.held(t, f.charlie.ID); len(got) != 0 {
		t.Errorf("Charlie still holds %v", got)
	}
}

// TestAliceCannotGivePastHerArea: each way past her own reach is refused, and
// the roles stay as they were (#443).
func TestAliceCannotGivePastHerArea(t *testing.T) {
	f := newGiverFixture(t)
	alice, path := f.areaAdmin, "/api/v1/users/"+f.bob.ID+"/roles"
	for _, c := range []struct {
		what  string
		given models.RoleAssignment
	}{
		{"a role holding what she does not do in tools", f.in(f.deleters, f.tools)},
		{"a role in tools and fiber", f.in(f.writers, f.tools, f.fiber)},
		{"a role in fiber", f.in(f.writers, f.fiber)},
		{"a role everywhere", f.in(f.writers)},
		// She reads everywhere, so only her giving no roles in fiber refuses it.
		{"Readers in fiber, where she reads but gives no roles", f.in(f.readers, f.fiber)},
	} {
		f.expect(t, c.what, alice, http.MethodPut, path, rolesBody(c.given), http.StatusForbidden)
		if got := f.held(t, f.bob.ID); !same(got, "Readers") {
			t.Errorf("%s changed Bob's roles: %v", c.what, got)
		}
	}
	// A role reaching tools and fiber is not hers: unseen, and kept.
	if err := f.st.SetUserRoleAssignments(f.bob.ID, []models.RoleAssignment{f.in(f.readers), f.in(f.writers, f.tools, f.fiber)}); err != nil {
		t.Fatal(err)
	}
	editors, err := f.st.CreateRole(store.RoleInput{Name: "Editors", Permissions: []string{rbac.PermAssetsRead, rbac.PermAssetsWrite}})
	if err != nil {
		t.Fatal(err)
	}
	f.expect(t, "give Bob Editors in tools beside it", alice, http.MethodPut, path, rolesBody(f.in(editors, f.tools)), http.StatusOK)
	if got := f.held(t, f.bob.ID); !same(got, "Editors in tools", "Readers", "Writers in fiber+tools") {
		t.Errorf("Bob holds %v; want Editors in tools added and his role in tools and fiber kept", got)
	}
	f.expect(t, "a role that does not exist", alice, http.MethodPut, path, rolesBody(models.RoleAssignment{RoleID: "nope", ScopeIDs: []string{f.tools.ID}}), http.StatusBadRequest)
	f.expect(t, "someone who does not exist", alice, http.MethodPut, "/api/v1/users/nope/roles", rolesBody(f.in(f.writers, f.tools)), http.StatusNotFound)
}

// TestAliceLeavesAccountsAlone: giving roles in an area reaches no one's
// account; users.manage, held everywhere or not at all, keeps all of it
// (#443).
func TestAliceLeavesAccountsAlone(t *testing.T) {
	f := newGiverFixture(t)
	alice, b := f.areaAdmin, "/api/v1/users/"+f.bob.ID
	for _, c := range []struct{ what, method, path, body string }{
		{"make an account", http.MethodPost, "/api/v1/users", `{"email":"new@hackspace.org","name":"New","invite":true}`},
		{"invite", http.MethodPost, b + "/invite", `{}`},
		{"set a password", http.MethodPut, b + "/password", `{"password":"AnotherSecret123!"}`},
		{"reset second factors", http.MethodDelete, b + "/factors", ""},
		{"clear a sign-in delay", http.MethodDelete, b + "/sign-in-delay", ""},
		{"list identities", http.MethodGet, b + "/identities", ""},
		{"rename", http.MethodPut, b + "/name", `{"name":"Renamed"}`},
		{"disable", http.MethodPatch, b + "/status", `{"is_active":false}`},
		{"archive", http.MethodDelete, b, ""},
		{"merge", http.MethodPost, b + "/merge", `{"into":"` + f.adminID + `"}`},
		{"make a role", http.MethodPost, "/api/v1/roles", `{"name":"Mine","permissions":["assets.delete"]}`},
		{"change a role", http.MethodPut, "/api/v1/roles/" + f.writers.ID, `{"name":"Writers","permissions":["assets.delete"]}`},
		{"make a scope", http.MethodPost, "/api/v1/scopes", `{"name":"mine"}`},
		{"put a scope on a category", http.MethodPut, "/api/v1/categories/" + f.toolsSub.ID + "/scopes", `{"scope_ids":["` + f.tools.ID + `"]}`},
		{"a scope's page", http.MethodGet, "/api/v1/scopes/" + f.tools.ID, ""},
		{"API tokens", http.MethodGet, "/api/v1/tokens", ""},
		{"what someone can do", http.MethodGet, "/api/v1/access/user/" + f.bob.ID, ""},
		{"the access warnings", http.MethodGet, "/api/v1/access/warnings", ""},
	} {
		f.expect(t, c.what, alice, c.method, c.path, c.body, http.StatusForbidden)
	}
	// And users.manage cannot be given in an area: narrowed, it is dropped.
	if !slices.Contains(rbac.NarrowedOut([]string{rbac.PermUsersManage}, []string{"tools"}), rbac.PermUsersManage) {
		t.Error("users.manage narrowed to tools is kept")
	}
}

// TestAliceSeesNamesAlone: the list of users, to her, is every user by name,
// with only the roles she could change; no email, two-factor or sign-in
// delay (#443).
func TestAliceSeesNamesAlone(t *testing.T) {
	f := newGiverFixture(t)
	if err := f.st.SetUserRoleAssignments(f.charlie.ID, []models.RoleAssignment{f.in(f.readers, f.tools), f.in(f.writers, f.fiber)}); err != nil {
		t.Fatal(err)
	}
	rec := doJSON(t, f.srv, f.areaAdmin, http.MethodGet, "/api/v1/users", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "@hackspace.org") || strings.Contains(rec.Body.String(), "two_factor") {
		t.Errorf("the list shows emails or second factors: %s", rec.Body)
	}
	var got struct {
		Users []struct {
			ID    string                  `json:"id"`
			Name  string                  `json:"name"`
			Roles []models.RoleAssignment `json:"roles"`
		} `json:"users"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	byName := map[string][]models.RoleAssignment{}
	for _, u := range got.Users {
		byName[u.Name] = u.Roles
	}
	for _, n := range []string{"Area", "Bob", "Charlie"} {
		if _, ok := byName[n]; !ok {
			t.Errorf("%s is not listed: %s", n, rec.Body)
		}
	}
	if len(byName["Bob"]) != 0 {
		t.Errorf("Bob's Readers everywhere is shown to her: %+v", byName["Bob"])
	}
	if c := byName["Charlie"]; len(c) != 1 || c[0].RoleID != f.readers.ID {
		t.Errorf("Charlie shows %+v; want only Readers in tools, not Writers in fiber", c)
	}
	// The scopes, to narrow what she gives.
	if rec := doJSON(t, f.srv, f.areaAdmin, http.MethodGet, "/api/v1/scopes", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"fiber"`) {
		t.Errorf("the scopes, to her: %d %s", rec.Code, rec.Body)
	}
	// Whoever manages users still sees everything.
	rec = doJSON(t, f.srv, f.everywhere, http.MethodGet, "/api/v1/users", "")
	if !strings.Contains(rec.Body.String(), "bob@hackspace.org") || !strings.Contains(rec.Body.String(), `"two_factor"`) {
		t.Errorf("the user manager's list: %s", rec.Body)
	}
}

// TestGivingRolesEverywhere: roles.give held everywhere, without
// users.manage, gives roles anywhere, still only holding what the giver
// holds where it is given (#443).
func TestGivingRolesEverywhere(t *testing.T) {
	f := newGiverFixture(t)
	giver, err := f.st.CreateRole(store.RoleInput{Name: "Giver", Permissions: []string{rbac.PermRolesGive, rbac.PermAssetsWrite, rbac.PermAssetsRead}})
	if err != nil {
		t.Fatal(err)
	}
	dana, err := f.st.CreateNamedUser("dana@hackspace.org", "Dana", "UserSecret123!", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.st.SetUserRoleAssignments(dana.ID, []models.RoleAssignment{{RoleID: giver.ID}}); err != nil {
		t.Fatal(err)
	}
	d, path := sessionCookie(t, f.srv, dana.ID), "/api/v1/users/"+f.bob.ID+"/roles"
	f.expect(t, "Writers everywhere", d, http.MethodPut, path, rolesBody(f.in(f.readers), f.in(f.writers)), http.StatusOK)
	f.expect(t, "Deleters everywhere", d, http.MethodPut, path, rolesBody(f.in(f.readers), f.in(f.deleters)), http.StatusForbidden)
	f.expect(t, "an account", d, http.MethodPut, "/api/v1/users/"+f.bob.ID+"/password", `{"password":"AnotherSecret123!"}`, http.StatusForbidden)
	if got := f.held(t, f.bob.ID); !same(got, "Readers", "Writers") {
		t.Errorf("Bob holds %v", got)
	}
}
