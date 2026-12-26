package store

import (
	"errors"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/rbac"
)

func TestAssetsAreInTheScopesOfTheirCategories(t *testing.T) {
	st := setupTestStore(t)
	defer st.Close()
	workshop, err := st.CreateScope("workshop")
	if err != nil {
		t.Fatal(err)
	}
	power, _ := st.CreateScope("power")
	tools, _ := st.CreateCategory("Tools", nil, "", false, false)
	drills, _ := st.CreateCategory("Drills", &tools.ID, "", false, false)
	food, _ := st.CreateCategory("Food", nil, "", false, false)
	if _, err := st.SetCategoryScopes(tools.ID, []string{workshop.ID}); err != nil {
		t.Fatal(err)
	}
	if got, err := st.SetCategoryScopes(drills.ID, []string{power.ID, power.ID}); err != nil || len(got) != 1 {
		t.Fatalf("drills: %v, %v", got, err)
	}

	for name, c := range map[string]struct {
		cats []string
		want []string
	}{
		"a drill, from its category and the one above": {[]string{drills.ID}, []string{"power", "workshop"}},
		"in a category with no scope":                  {[]string{food.ID}, []string{rbac.DefaultScope}},
		"in no category":                               {nil, []string{rbac.DefaultScope}},
		"in both":                                      {[]string{food.ID, tools.ID}, []string{"workshop"}},
	} {
		a, err := st.CreateAsset(name, c.cats, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(a.Scopes, c.want) {
			t.Errorf("%s: read alone, %v", name, a.Scopes)
		}
		list, _ := st.ListAssets("", name)
		if len(list) != 1 || !reflect.DeepEqual(list[0].Scopes, c.want) {
			t.Errorf("%s: in a list, %+v", name, list)
		}
		if got, _ := st.AssetScopes([]string{a.Asset.ID, "nobody"}); !reflect.DeepEqual(got[a.Asset.ID], c.want) || len(got) != 1 {
			t.Errorf("%s: AssetScopes %v", name, got)
		}
		if got, _ := st.ScopesForCategories(c.cats); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: ScopesForCategories %v", name, got)
		}
	}

	// Taking the label off the parent leaves the drill in power alone.
	if _, err := st.SetCategoryScopes(tools.ID, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.ScopesForCategories([]string{drills.ID}); !reflect.DeepEqual(got, []string{"power"}) {
		t.Errorf("after unlabeling: %v", got)
	}
}

func TestManagingScopes(t *testing.T) {
	st := setupTestStore(t)
	defer st.Close()
	scopes, err := st.ListScopes()
	// Built in: default, and public, which the public role reads in.
	if err != nil || len(scopes) != 2 || scopes[0].Name != rbac.DefaultScope || scopes[1].Name != rbac.PublicScope ||
		!scopes[0].Reserved || !scopes[1].Reserved || scopes[1].RoleCount != 1 || scopes[1].CategoryCount != 0 {
		t.Fatalf("seeded: %+v, %v", scopes, err)
	}
	def, public := scopes[0], scopes[1]
	for what, err := range map[string]error{
		"renaming public": func() error { _, err := st.RenameScope(public.ID, "other"); return err }(),
		"deleting public": st.DeleteScope(public.ID),
	} {
		if !errors.Is(err, ErrScopeReserved) {
			t.Errorf("%s: %v", what, err)
		}
	}
	// Unlike default, public goes on categories: that is how things become public.
	shelf, _ := st.CreateCategory("Shelf", nil, "", false, false)
	if _, err := st.SetCategoryScopes(shelf.ID, []string{public.ID}); err != nil {
		t.Errorf("public on a category: %v", err)
	}
	for _, name := range []string{"", "Tools", "a b", "a:b", strings.Repeat("a", 65)} {
		if _, err := st.CreateScope(name); !errors.Is(err, ErrInvalidScope) {
			t.Errorf("%q: %v", name, err)
		}
	}
	if _, err := st.CreateScope(rbac.DefaultScope); !IsUniqueViolation(err) {
		t.Errorf("a second default: %v", err)
	}
	for what, err := range map[string]error{
		"rename": func() error { _, err := st.RenameScope(def.ID, "other"); return err }(),
		"delete": st.DeleteScope(def.ID),
		"put on category": func() error {
			c, _ := st.CreateCategory("C", nil, "", false, false)
			_, err := st.SetCategoryScopes(c.ID, []string{def.ID})
			return err
		}(),
	} {
		if !errors.Is(err, ErrScopeReserved) {
			t.Errorf("the default scope, %s: %v", what, err)
		}
	}

	// A scope in use stays until nothing uses it; renaming carries
	// assignments along. Since #440 only the public role holds permissions
	// in a scope (its RoleCount above), so a role is given in one instead.
	tools, _ := st.CreateScope(" tools ")
	cat, _ := st.CreateCategory("Tools", nil, "", false, false)
	if _, err := st.SetCategoryScopes(cat.ID, []string{tools.ID}); err != nil {
		t.Fatal(err)
	}
	role, err := st.CreateRole(RoleInput{Name: "Tool keepers", Permissions: []string{rbac.PermAssetsWrite}})
	if err != nil {
		t.Fatal(err)
	}
	u, err := st.CreateNamedUser("ada@hackspace.org", "Ada", "a long enough password", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetUserRoleAssignments(u.ID, []models.RoleAssignment{{RoleID: role.ID, ScopeIDs: []string{tools.ID}}}); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.GetScope(tools.ID); got.Name != "tools" || got.CategoryCount != 1 || got.AssignmentCount != 1 || got.RoleCount != 0 {
		t.Errorf("counts: %+v", got)
	}
	if err := st.DeleteScope(tools.ID); !errors.Is(err, ErrScopeInUse) {
		t.Errorf("deleting in use: %v", err)
	}
	if _, err := st.RenameScope(tools.ID, "workshop"); err != nil {
		t.Fatal(err)
	}
	if perms, _ := st.GetUserPermissions(u.ID); !reflect.DeepEqual(perms, map[string]bool{"workshop:" + rbac.PermAssetsWrite: true}) {
		t.Errorf("after renaming: %v", perms)
	}
	if _, err := st.SetCategoryScopes(cat.ID, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.SetUserRoleAssignments(u.ID, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteScope(tools.ID); err != nil {
		t.Errorf("deleting unused: %v", err)
	}
	if _, err := st.GetScope(tools.ID); !errors.Is(err, ErrScopeNotFound) {
		t.Errorf("after deleting: %v", err)
	}
}

// TestARoleHoldsPermissionsOnly: since #440 a role holds permissions and
// its assignments say where it applies, so making or editing a role refuses
// a permission written in a scope. The public role, which no one is
// assigned, alone still holds permissions in scopes.
func TestARoleHoldsPermissionsOnly(t *testing.T) {
	st := setupTestStore(t)
	defer st.Close()
	if _, err := st.CreateScope("tools"); err != nil {
		t.Fatal(err)
	}
	for what, perms := range map[string][]string{
		"a scoped permission":      {rbac.PermAssetsRead, "tools:" + rbac.PermAssetsWrite},
		"a scoped default":         {"default:" + rbac.PermAssetsLend},
		"an unscopable permission": {"tools:" + rbac.PermUsersManage},
		"an unknown scope":         {"kitchen:" + rbac.PermAssetsRead},
		"an unknown permission":    {"tools:assets.fly"},
	} {
		if _, err := st.CreateRole(RoleInput{Name: what, Permissions: perms}); !errors.Is(err, ErrInvalidRole) {
			t.Errorf("making a role with %s: %v", what, err)
		}
	}
	if roles, _ := st.ListRoles(); len(roles) != 2 {
		t.Errorf("a refused role was made: %+v", roles)
	}

	role, err := st.CreateRole(RoleInput{Name: "Keepers", Permissions: []string{rbac.PermAssetsRead, rbac.PermAssetsWrite}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpdateRole(role.ID, RoleInput{Name: "Keepers", Permissions: []string{rbac.PermAssetsRead, "tools:" + rbac.PermAssetsWrite}}); !errors.Is(err, ErrInvalidRole) {
		t.Errorf("editing a role to hold a scoped permission: %v", err)
	}
	if r, _ := st.GetRole(role.ID); !reflect.DeepEqual(r.Permissions, []string{rbac.PermAssetsRead, rbac.PermAssetsWrite}) {
		t.Errorf("a refused edit changed the role: %v", r.Permissions)
	}

	public, err := st.GetRoleByName(rbac.PublicRole)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := st.UpdateRole(public.ID, RoleInput{Name: rbac.PublicRole, Permissions: []string{"public:" + rbac.PermAssetsRead}}); err != nil || !reflect.DeepEqual(r.Permissions, []string{"public:" + rbac.PermAssetsRead}) {
		t.Errorf("the public role in its scope: %+v, %v", r, err)
	}
	if perms, err := st.PublicPermissions(); err != nil || !reflect.DeepEqual(perms, map[string]bool{"public:" + rbac.PermAssetsRead: true}) {
		t.Errorf("public permissions: %v, %v", perms, err)
	}
}

func TestPermissionKeysAreDotted(t *testing.T) {
	st := setupTestStore(t)
	defer st.Close()
	var colons int
	if err := st.QueryRow("SELECT COUNT(*) FROM permissions WHERE permission_key LIKE '%:%'").Scan(&colons); err != nil || colons != 0 {
		t.Errorf("keys with colons: %d, %v", colons, err)
	}
	admin, _ := st.GetRoleByName(AdminRoleName)
	if r, _ := st.GetRole(admin.ID); !reflect.DeepEqual(r.Permissions, sortedCopy(rbac.AllPermissions())) {
		t.Errorf("admin: %v", r.Permissions)
	}
	var desc string
	if err := st.QueryRow("SELECT description FROM permissions WHERE permission_key = ?", rbac.PermStockRecord).Scan(&desc); err != nil || desc != "Core permission: stock.record" {
		t.Errorf("description: %q, %v", desc, err)
	}
}

func sortedCopy(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

// TestAssetsTrackIsGrantedToRolesThatRead runs migration 020 again on roles
// made before it, as an upgrade would: whoever read assets keeps seeing the
// people around them, in the same scopes.
func TestAssetsTrackIsGrantedToRolesThatRead(t *testing.T) {
	st := setupTestStore(t)
	defer st.Close()
	if _, err := st.CreateScope("tools"); err != nil {
		t.Fatal(err)
	}
	readers, _ := st.CreateRole(RoleInput{Name: "Readers", Permissions: []string{rbac.PermAssetsRead}})
	keepers := roleFromBefore(t, st, "Keepers", "tools:"+rbac.PermAssetsRead, rbac.PermLabelsPrint)
	printers, _ := st.CreateRole(RoleInput{Name: "Printers", Permissions: []string{rbac.PermLabelsPrint}})

	for _, stmt := range []string{
		"DELETE FROM permissions WHERE permission_key = 'assets.track'",
		"DELETE FROM schema_migrations WHERE version = 20",
	} {
		if _, err := st.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ { // and again, changing nothing more
		if err := st.Migrate(); err != nil {
			t.Fatal(err)
		}
		if _, err := st.Exec("DELETE FROM schema_migrations WHERE version = 20"); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		id   string
		want []string
	}{
		{readers.ID, []string{rbac.PermAssetsRead, rbac.PermAssetsTrack}},
		{keepers.ID, []string{rbac.PermLabelsPrint, "tools:" + rbac.PermAssetsRead, "tools:" + rbac.PermAssetsTrack}},
		{printers.ID, []string{rbac.PermLabelsPrint}},
	} {
		if r, _ := st.GetRole(c.id); !reflect.DeepEqual(r.Permissions, c.want) {
			t.Errorf("%s: %v", r.Name, r.Permissions)
		}
	}
}

// TestAPublicRoleFromBeforeStaysTheirs runs migration 021 on a database
// where someone had named a role and a scope public: theirs are renamed,
// so what they allowed never passes to everyone.
func TestAPublicRoleFromBeforeStaysTheirs(t *testing.T) {
	st := setupTestStore(t)
	defer st.Close()
	for _, stmt := range []string{
		"DELETE FROM roles WHERE name = 'public'",
		"DELETE FROM scopes WHERE name = 'public'",
		"DELETE FROM schema_migrations WHERE version = 21",
	} {
		if _, err := st.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	theirScope, err := st.CreateScope("public")
	if err != nil {
		t.Fatal(err)
	}
	theirs := roleFromBefore(t, st, "public", rbac.PermAssetsWrite, "public:"+rbac.PermAssetsDelete)
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	if r, _ := st.GetRole(theirs.ID); r.Name != "public (renamed)" || !reflect.DeepEqual(r.Permissions, []string{rbac.PermAssetsWrite, "public-renamed:" + rbac.PermAssetsDelete}) {
		t.Errorf("theirs: %+v", r)
	}
	if sc, _ := st.GetScope(theirScope.ID); sc.Name != "public-renamed" {
		t.Errorf("their scope: %+v", sc)
	}
	public, err := st.PublicPermissions()
	if err != nil || !reflect.DeepEqual(public, map[string]bool{"public:" + rbac.PermAssetsRead: true}) {
		t.Errorf("the public role: %v, %v", public, err)
	}
}
