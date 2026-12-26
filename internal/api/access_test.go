package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/rbac"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/store"
)

// accessFixture is a small instance with two scopes, two roles and a holder
// of each shape the effective-access answer has to get right.
type accessFixture struct {
	srv                   *Server
	admin                 *http.Cookie
	keepers, kitchen      *models.RoleWithPermissions
	tools, kitchenScope   *models.Scope
	whole, narrow, both   *models.User
	inactive              *models.User
	token, personal, hook string
	personalSecret        string
}

func newAccessFixture(t *testing.T) *accessFixture {
	t.Helper()
	srv, admin, _ := setupTestServer(t)
	st := srv.store
	f := &accessFixture{srv: srv, admin: sessionCookie(t, srv, admin.ID)}
	var err error
	if f.tools, err = st.CreateScope("tools"); err != nil {
		t.Fatal(err)
	}
	if f.kitchenScope, err = st.CreateScope("kitchen"); err != nil {
		t.Fatal(err)
	}
	// Keepers hold three permissions, one of them unscopable; kitchen staff
	// hold two. Where each applies is its assignment's (#440).
	keepers, err := st.CreateRole(store.RoleInput{Name: "Keepers", Permissions: []string{rbac.PermAssetsRead, rbac.PermAssetsWrite, rbac.PermSettingsManage}})
	if err != nil {
		t.Fatal(err)
	}
	kitchen, err := st.CreateRole(store.RoleInput{Name: "Kitchen staff", Permissions: []string{rbac.PermAssetsWrite, rbac.PermStockRecord}})
	if err != nil {
		t.Fatal(err)
	}
	f.keepers, f.kitchen = keepers, kitchen
	user := func(email string, roles ...models.RoleAssignment) *models.User {
		t.Helper()
		u, err := st.CreateNamedUser(email, strings.Split(email, "@")[0], "UserSecret123!", true)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.SetUserRoleAssignments(u.ID, roles); err != nil {
			t.Fatal(err)
		}
		return u
	}
	inTools := []string{f.tools.ID}
	f.whole = user("whole@hackspace.org", models.RoleAssignment{RoleID: keepers.ID})
	f.narrow = user("narrow@hackspace.org", models.RoleAssignment{RoleID: keepers.ID, ScopeIDs: inTools})
	f.both = user("both@hackspace.org", models.RoleAssignment{RoleID: keepers.ID, ScopeIDs: inTools}, models.RoleAssignment{RoleID: kitchen.ID, ScopeIDs: []string{f.kitchenScope.ID}})
	f.inactive = user("gone@hackspace.org", models.RoleAssignment{RoleID: keepers.ID})
	if err := st.UpdateUserStatus(f.inactive.ID, false); err != nil {
		t.Fatal(err)
	}
	tok, _, err := st.CreateTokenWithRoles("Shelf scanner", []models.RoleAssignment{{RoleID: keepers.ID, ScopeIDs: []string{f.kitchenScope.ID}}}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	f.token = tok.ID
	pt, secret, err := st.CreatePersonalToken(f.narrow.ID, "Narrow's laptop", nil)
	if err != nil {
		t.Fatal(err)
	}
	f.personal, f.personalSecret = pt.ID, secret
	h, _, err := st.CreateIncomingHook(store.IncomingInput{Name: "Pantry sensor", Enabled: true, Auth: models.IncomingBearer,
		Action: models.IncomingQuantity, RateLimit: store.MaxIncomingRate,
		Settings: models.IncomingSettings{Asset: models.IncomingAsset{By: models.IncomingAssetFixed, AssetID: assetForHook(t, st)}},
		Roles:    []models.RoleAssignment{{RoleID: kitchen.ID}, {RoleID: keepers.ID, ScopeIDs: []string{f.kitchenScope.ID}}}}, "")
	if err != nil {
		t.Fatal(err)
	}
	f.hook = h.ID
	return f
}

// assetForHook is the one asset an incoming hook needs to exist.
func assetForHook(t *testing.T, st *store.Store) string {
	t.Helper()
	cat, err := st.CreateCategoryFrom(store.CategoryInput{Name: "Pantry"})
	if err != nil {
		t.Fatal(err)
	}
	a, err := st.CreateAsset("Flour", []string{cat.ID}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return a.Asset.ID
}

func (f *accessFixture) access(t *testing.T, kind, id string) models.Access {
	t.Helper()
	rec := doJSON(t, f.srv, f.admin, http.MethodGet, "/api/v1/access/"+kind+"/"+id, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("access %s %s: %d %s", kind, id, rec.Code, rec.Body)
	}
	var out struct {
		Access models.Access `json:"access"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out.Access
}

// keysOf turns grants back into the keys a request holds: perm, or scope:perm.
func keysOf(a models.Access) []string {
	var keys []string
	for _, g := range a.Grants {
		if g.Everywhere {
			keys = append(keys, g.Permission)
			continue
		}
		for _, s := range g.Scopes {
			keys = append(keys, s+rbac.ScopeSeparator+g.Permission)
		}
	}
	sort.Strings(keys)
	return keys
}

// The public role's grants, as seeded: reading, scanning and seeing prices
// in the public scope. Restated here rather than read from the store, so a
// change to what everyone holds is a change this test has to be told about.
var seededPublic = []string{"public:" + rbac.PermAssetsRead, "public:" + rbac.PermAssetsScan, "public:" + rbac.PermPurchasesRead}

func with(keys ...string) []string {
	return covered(append(slices.Clone(seededPublic), keys...))
}

// covered drops each scope:perm whose perm is also held everywhere, and
// sorts. A permission held in every scope covers each scope (docs/access.md),
// so the effective-access answer says "everywhere" and no more, while a
// request's keys may carry both forms. This is the only normalisation the
// comparisons make: it removes keys that grant nothing the bare key does
// not, and nothing else.
func covered(keys []string) []string {
	held := map[string]bool{}
	for _, k := range keys {
		held[k] = true
	}
	var out []string
	for _, k := range keys {
		if scope, perm := rbac.SplitKey(k); scope != "" && held[perm] {
			continue
		}
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// TestAccessSaysWhatEachHolderHolds states, by hand, what each holder can do,
// and checks the answer against it.
func TestAccessSaysWhatEachHolderHolds(t *testing.T) {
	f := newAccessFixture(t)
	for _, c := range []struct {
		name, kind, id string
		want           []string
	}{
		// Everywhere, including the unscopable settings.manage.
		{"held everywhere", store.HolderUser, f.whole.ID, with(rbac.PermAssetsRead, rbac.PermAssetsWrite, rbac.PermSettingsManage)},
		// Narrowed to tools: tools only, and settings.manage dropped.
		{"narrowed", store.HolderUser, f.narrow.ID, with("tools:"+rbac.PermAssetsRead, "tools:"+rbac.PermAssetsWrite)},
		// Keepers in tools plus kitchen staff in the kitchen: assets.write in
		// both scopes. (A role held in some scopes, narrowed to others, so
		// granting nothing, was a shape until #440 took scopes off roles.)
		{"two roles", store.HolderUser, f.both.ID, with("kitchen:"+rbac.PermAssetsWrite, "kitchen:"+rbac.PermStockRecord, "tools:"+rbac.PermAssetsRead, "tools:"+rbac.PermAssetsWrite)},
		{"a deactivated user", store.HolderUser, f.inactive.ID, nil},
		{"an API token", store.HolderToken, f.token, with("kitchen:"+rbac.PermAssetsRead, "kitchen:"+rbac.PermAssetsWrite)},
		{"a personal token", store.HolderToken, f.personal, with("tools:"+rbac.PermAssetsRead, "tools:"+rbac.PermAssetsWrite)},
		// Kitchen staff everywhere plus keepers in the kitchen: assets.write
		// everywhere covers it in the kitchen, and settings.manage is dropped.
		{"an incoming hook", store.HolderHook, f.hook, with(rbac.PermAssetsWrite, rbac.PermStockRecord, "kitchen:"+rbac.PermAssetsRead)},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := f.access(t, c.kind, c.id)
			if got := keysOf(a); !slices.Equal(got, c.want) {
				t.Errorf("grants %v, want %v", got, c.want)
			}
		})
	}
}

// TestAccessAgreesWithWhatRequestsGet checks the answer against the second
// way a holder's permissions are put together: the one a request is given.
// /api/v1/auth/me lists the permissions the request middleware gave the
// caller, so for every person (and a personal token) the two must agree.
func TestAccessAgreesWithWhatRequestsGet(t *testing.T) {
	f := newAccessFixture(t)
	for _, u := range []*models.User{f.whole, f.narrow, f.both} {
		t.Run(u.Email, func(t *testing.T) {
			got := keysOf(f.access(t, store.HolderUser, u.ID))
			if want := mePermissions(t, f.srv, sessionCookie(t, f.srv, u.ID), ""); !slices.Equal(got, want) {
				t.Errorf("access says %v, a request is given %v", got, want)
			}
		})
	}
	t.Run("a personal token", func(t *testing.T) {
		got := keysOf(f.access(t, store.HolderToken, f.personal))
		if want := mePermissions(t, f.srv, nil, f.personalSecret); !slices.Equal(got, want) {
			t.Errorf("access says %v, a request is given %v", got, want)
		}
	})
}

func mePermissions(t *testing.T, srv *Server, cookie *http.Cookie, bearerSecret string) []string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if bearerSecret != "" {
		req.Header.Set("Authorization", "Bearer "+bearerSecret)
	}
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("auth/me: %d %s", rec.Code, rec.Body)
	}
	var me struct {
		Permissions []string `json:"permissions"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &me); err != nil {
		t.Fatal(err)
	}
	return covered(me.Permissions)
}

func TestAccessNamesWhereEachGrantComesFrom(t *testing.T) {
	f := newAccessFixture(t)
	a := f.access(t, store.HolderUser, f.both.ID)
	from := map[string][]string{}
	for _, g := range a.Grants {
		for _, s := range g.From {
			from[g.Permission] = append(from[g.Permission], s.RoleName)
		}
	}
	// assets.write comes from both roles: keepers in tools, kitchen staff in the kitchen.
	if got := from[rbac.PermAssetsWrite]; !slices.Equal(got, []string{"Keepers", "Kitchen staff"}) {
		t.Errorf("assets.write from %v, want both roles", got)
	}
	if got := from[rbac.PermStockRecord]; !slices.Equal(got, []string{"Kitchen staff"}) {
		t.Errorf("stock.record from %v", got)
	}
	// The public role is named where it gives something.
	if got := from[rbac.PermAssetsScan]; !slices.Equal(got, []string{rbac.PublicRole}) {
		t.Errorf("assets.scan from %v, want the public role", got)
	}
	// The narrowed keepers say what narrowing left out.
	var keepers *models.AccessAssignment
	for i := range a.Assignments {
		if a.Assignments[i].RoleName == "Keepers" {
			keepers = &a.Assignments[i]
		}
	}
	if keepers == nil || !slices.Equal(keepers.Scopes, []string{"tools"}) || !slices.Equal(keepers.LeftOut, []string{rbac.PermSettingsManage}) {
		t.Errorf("keepers assignment %+v, want narrowed to tools, leaving out settings.manage", keepers)
	}
	// And what it grants so narrowed: tools only, nothing everywhere.
	if want := []string{"tools:" + rbac.PermAssetsRead, "tools:" + rbac.PermAssetsWrite}; keepers == nil || !slices.Equal(keepers.Grants, want) {
		t.Errorf("keepers narrowed to tools grant %v, want %v", keepers.Grants, want)
	}
	if last := a.Assignments[len(a.Assignments)-1]; !last.Public {
		t.Errorf("the public role is not listed last: %+v", last)
	}
}

func TestAccessOfAnInactiveHolderGrantsNothing(t *testing.T) {
	f := newAccessFixture(t)
	a := f.access(t, store.HolderUser, f.inactive.ID)
	if a.Active || len(a.Grants) != 0 {
		t.Errorf("deactivated: active %v, grants %v", a.Active, a.Grants)
	}
	if len(a.Assignments) == 0 || a.Assignments[0].RoleName != "Keepers" {
		t.Errorf("what they hold is still listed: %+v", a.Assignments)
	}
}

func TestAccessIsRefusedOrNotFound(t *testing.T) {
	f := newAccessFixture(t)
	if rec := doJSON(t, f.srv, sessionCookie(t, f.srv, f.whole.ID), http.MethodGet, "/api/v1/access/user/"+f.narrow.ID, ""); rec.Code != http.StatusForbidden {
		t.Errorf("without users.manage: %d", rec.Code)
	}
	for path, want := range map[string]int{
		"/api/v1/access/user/no-such-user":   http.StatusNotFound,
		"/api/v1/access/token/no-such-token": http.StatusNotFound,
		"/api/v1/access/hook/no-such-hook":   http.StatusNotFound,
		"/api/v1/access/printer/" + f.hook:   http.StatusBadRequest,
	} {
		if rec := doJSON(t, f.srv, f.admin, http.MethodGet, path, ""); rec.Code != want {
			t.Errorf("%s: %d, want %d: %s", path, rec.Code, want, rec.Body)
		}
	}
}

// TestAccessPreviewIsWhatSavingWouldGive checks the preview against the
// saved path: for each holder's assignments, previewing them before they
// are given answers what Access answers once they are.
func TestAccessPreviewIsWhatSavingWouldGive(t *testing.T) {
	f := newAccessFixture(t)
	assignments, err := f.srv.store.UserRoleAssignments()
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range []*models.User{f.whole, f.narrow, f.both} {
		t.Run(u.Email, func(t *testing.T) {
			body, _ := json.Marshal(map[string]any{"roles": assignments[u.ID]})
			rec := doJSON(t, f.srv, f.admin, http.MethodPost, "/api/v1/access/preview", string(body))
			if rec.Code != http.StatusOK {
				t.Fatalf("preview: %d %s", rec.Code, rec.Body)
			}
			var out struct {
				Access models.Access `json:"access"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
			saved := f.access(t, store.HolderUser, u.ID)
			if got, want := keysOf(out.Access), keysOf(saved); !slices.Equal(got, want) {
				t.Errorf("preview %v, saved %v", got, want)
			}
			// And each assignment as saving would narrow it.
			describe := func(as []models.AccessAssignment) []string {
				var out []string
				for _, a := range as {
					out = append(out, a.RoleName+"@"+strings.Join(a.Scopes, ",")+"="+strings.Join(a.Grants, "+")+"-"+strings.Join(a.LeftOut, "+"))
				}
				return out
			}
			if got, want := describe(out.Access.Assignments), describe(saved.Assignments); !slices.Equal(got, want) {
				t.Errorf("preview's assignments %v, saved %v", got, want)
			}
		})
	}
}

func TestAccessPreviewRefusesWhatSavingWould(t *testing.T) {
	f := newAccessFixture(t)
	var public string
	if err := f.srv.store.QueryRow("SELECT id FROM roles WHERE name = ?", rbac.PublicRole).Scan(&public); err != nil {
		t.Fatal(err)
	}
	for what, c := range map[string]struct {
		body string
		want int
	}{
		"an unknown role":           {`{"roles":[{"role_id":"no-such-role"}]}`, http.StatusBadRequest},
		"an unknown scope":          {`{"roles":[{"role_id":"` + f.keepers.ID + `","scope_ids":["no-such-scope"]}]}`, http.StatusBadRequest},
		"the public role, narrowed": {`{"roles":[{"role_id":"` + public + `","scope_ids":["` + f.tools.ID + `"]}]}`, http.StatusBadRequest},
		"no body":                   {`not json`, http.StatusBadRequest},
	} {
		if rec := doJSON(t, f.srv, f.admin, http.MethodPost, "/api/v1/access/preview", c.body); rec.Code != c.want {
			t.Errorf("%s: %d, want %d: %s", what, rec.Code, c.want, rec.Body)
		}
	}
	if rec := doJSON(t, f.srv, sessionCookie(t, f.srv, f.whole.ID), http.MethodPost, "/api/v1/access/preview", `{"roles":[]}`); rec.Code != http.StatusForbidden {
		t.Errorf("without users.manage: %d", rec.Code)
	}
}
