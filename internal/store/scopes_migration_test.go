package store

import (
	"sort"
	"strings"
	"testing"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/rbac"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/store/migrations"
)

// TestScopesMoveOntoAssignments puts an instance in the shape it could have
// before #440 (roles holding permissions in some scopes, given to every kind
// of holder, narrowed and not), runs the migration, and checks what each
// holder can do through the same functions requests use: nothing changes,
// no role but the public one holds a scope, and a second run changes nothing.
func TestScopesMoveOntoAssignments(t *testing.T) {
	st := setupTestStore(t)
	scope := map[string]string{}
	for _, name := range []string{"tools", "kitchen", "printing", "garden"} {
		sc, err := st.CreateScope(name)
		if err != nil {
			t.Fatal(err)
		}
		scope[name] = sc.ID
	}
	role := func(name string, everywhere []string, scoped ...string) string {
		t.Helper()
		r, err := st.CreateRole(RoleInput{Name: name, Permissions: everywhere})
		if err != nil {
			t.Fatal(err)
		}
		// A role-level scope, as could be saved before #440: written as the
		// tables held it, since the store refuses one now.
		for _, k := range scoped {
			s, perm := rbac.SplitKey(k)
			if _, err := st.Exec(`INSERT INTO role_permission_scopes (role_id, permission_id, scope_id)
				SELECT ?, id, ? FROM permissions WHERE permission_key = ?`, r.ID, scope[s], perm); err != nil {
				t.Fatal(err)
			}
		}
		return r.ID
	}
	editor := role("Editor", []string{rbac.PermAssetsRead, rbac.PermSettingsManage}, "kitchen:"+rbac.PermAssetsWrite, "kitchen:"+rbac.PermAssetsDelete, "tools:"+rbac.PermStockRecord, "kitchen:"+rbac.PermStockRecord)
	kiosk := role("Print kiosk", nil, "printing:"+rbac.PermAssetsRead, "printing:"+rbac.PermStockRecord)
	plain := role("Plain", []string{rbac.PermAssetsRead})

	user := func(email string, roles ...models.RoleAssignment) string {
		t.Helper()
		u, err := st.CreateNamedUser(email, strings.Split(email, "@")[0], "UserSecret123!", true)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.SetUserRoleAssignments(u.ID, roles); err != nil {
			t.Fatal(err)
		}
		return u.ID
	}
	in := func(names ...string) []string {
		var ids []string
		for _, n := range names {
			ids = append(ids, scope[n])
		}
		return ids
	}
	users := map[string]string{
		"everywhere": user("a@hackspace.org", models.RoleAssignment{RoleID: editor}),
		"in tools":   user("b@hackspace.org", models.RoleAssignment{RoleID: editor, ScopeIDs: in("tools")}),
		"in garden":  user("c@hackspace.org", models.RoleAssignment{RoleID: editor, ScopeIDs: in("garden")}),
		"kiosk role": user("d@hackspace.org", models.RoleAssignment{RoleID: kiosk}, models.RoleAssignment{RoleID: plain, ScopeIDs: in("tools")}),
		"kiosk away": user("e@hackspace.org", models.RoleAssignment{RoleID: kiosk, ScopeIDs: in("garden")}),
	}
	tok, _, err := st.CreateTokenWithRoles("Printer kiosk", []models.RoleAssignment{{RoleID: kiosk}}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	cat, _ := st.CreateCategoryFrom(CategoryInput{Name: "Pantry"})
	flour, _ := st.CreateAsset("Flour", []string{cat.ID}, nil, nil)
	hook, _, err := st.CreateIncomingHook(IncomingInput{Name: "Pantry scale", Enabled: true, Auth: models.IncomingBearer, Action: models.IncomingQuantity,
		Settings: models.IncomingSettings{Asset: models.IncomingAsset{By: models.IncomingAssetFixed, AssetID: flour.Asset.ID}},
		Roles:    []models.RoleAssignment{{RoleID: editor, ScopeIDs: in("kitchen", "tools")}}}, "")
	if err != nil {
		t.Fatal(err)
	}
	provider, err := st.CreateProvider(ProviderInput{Key: "hackspace", Name: "Hackspace", Protocol: "test", Enabled: true,
		Settings: map[string]string{"subject": "s"}, DefaultRoleIDs: []string{editor, kiosk},
		Rules: []ProviderRule{{Claim: "groups", Value: "stewards", RoleID: editor, ScopeIDs: in("tools", "kitchen")}}})
	if err != nil {
		t.Fatal(err)
	}
	// One of the roles a user holds was given by the provider's rule.
	byRule := user("f@hackspace.org", models.RoleAssignment{RoleID: editor, ScopeIDs: in("tools", "kitchen")})
	users["by rule"] = byRule
	if _, err := st.Exec("UPDATE user_roles SET granted_by = ? WHERE user_id = ?", provider.ID, byRule); err != nil {
		t.Fatal(err)
	}

	// What each holder holds, through the functions requests use.
	holdings := func() map[string]string {
		t.Helper()
		out := map[string]string{}
		put := func(name string, keys map[string]bool, err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
			out[name] = coveredKeys(keys)
		}
		for name, id := range users {
			keys, err := st.GetUserPermissions(id)
			put("user "+name, keys, err)
		}
		keys, err := st.tokenKeys(tok.ID)
		put("token", keys, err)
		keys, err = st.IncomingHookKeys(hook.ID)
		put("hook", keys, err)
		p, err := st.GetProvider(provider.ID)
		if err != nil {
			t.Fatal(err)
		}
		keys, err = st.AssignmentKeys(p.DefaultRoles())
		put("provider defaults", keys, err)
		var rules []models.RoleAssignment
		for _, r := range p.Rules {
			rules = append(rules, models.RoleAssignment{RoleID: r.RoleID, ScopeIDs: r.ScopeIDs})
		}
		keys, err = st.AssignmentKeys(rules)
		put("provider rules", keys, err)
		// And what everyone holds, through the public role.
		keys, err = st.PublicPermissions()
		put("public", keys, err)
		return out
	}
	before := holdings()
	// The test's own reading of before: the shapes the move must keep.
	for name, want := range map[string]string{
		"user everywhere": "assets.read kitchen:assets.delete kitchen:assets.write kitchen:stock.record settings.manage tools:stock.record",
		"user in tools":   "tools:assets.read tools:stock.record",
		"user in garden":  "garden:assets.read",
		"user kiosk away": "",
		"token":           "printing:assets.read printing:stock.record",
		"public":          "public:assets.read public:assets.scan public:purchases.read",
	} {
		if got := before[name]; got != want {
			t.Fatalf("set up wrong: %s holds %q, want %q", name, got, want)
		}
	}

	migrate := func() {
		t.Helper()
		if _, err := st.Exec("DELETE FROM schema_migrations WHERE version = ?", migrations.ScopesOntoAssignmentsVersion); err != nil {
			t.Fatal(err)
		}
		if err := st.Migrate(); err != nil {
			t.Fatal(err)
		}
	}
	migrate()

	after := holdings()
	for name, was := range before {
		if after[name] != was {
			t.Errorf("%s held %q, holds %q after the move", name, was, after[name])
		}
	}
	var scoped int
	if err := st.QueryRow(`SELECT COUNT(*) FROM role_permission_scopes rps JOIN roles r ON r.id = rps.role_id WHERE r.name <> ?`, rbac.PublicRole).Scan(&scoped); err != nil {
		t.Fatal(err)
	}
	if scoped != 0 {
		t.Errorf("%d role permissions still held in scopes", scoped)
	}
	roles, err := st.ListRoles()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range roles {
		names = append(names, r.Name+"="+strings.Join(r.Permissions, "+"))
	}
	sort.Strings(names)
	got := strings.Join(names, " | ")
	for _, want := range []string{
		"Editor=assets.read+settings.manage",
		"Editor (kitchen)=assets.delete+assets.write",
		"Editor (kitchen, tools)=stock.record",
		"Print kiosk=assets.read+stock.record", // moved, not split
	} {
		if !strings.Contains(got, want) {
			t.Errorf("roles after the move do not include %q: %s", want, got)
		}
	}
	// A part of a role given by a provider's rule is given by it too, so the
	// next sign-in through it neither takes it away nor gives it twice.
	var unmarked int
	if err := st.QueryRow("SELECT COUNT(*) FROM user_roles WHERE user_id = ? AND (granted_by IS NULL OR granted_by <> ?)", byRule, provider.ID).Scan(&unmarked); err != nil {
		t.Fatal(err)
	}
	if unmarked != 0 {
		t.Errorf("%d of the rule-given roles lost their provider", unmarked)
	}
	// The kiosk narrowed to a scope it was never in no longer holds it.
	if as := userAssignmentsOf(t, st, users["kiosk away"]); len(as) != 0 {
		t.Errorf("a role that granted nothing where it was given is still held: %v", as)
	}

	// Again: nothing to move, nothing changes.
	migrate()
	again, err := st.ListRoles()
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != len(roles) {
		t.Errorf("a second run made roles: %d, then %d", len(roles), len(again))
	}
	if final := holdings(); len(final) != len(after) {
		t.Error("a second run changed the holders")
	} else {
		for name, was := range after {
			if final[name] != was {
				t.Errorf("a second run changed %s: %q, then %q", name, was, final[name])
			}
		}
	}
}

// coveredKeys lists keys sorted, dropping scope:perm where perm is held
// everywhere: it grants nothing more.
func coveredKeys(keys map[string]bool) string {
	var out []string
	for k := range keys {
		if s, perm := rbac.SplitKey(k); s != "" && keys[perm] {
			continue
		}
		out = append(out, k)
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

// roleFromBefore makes a role as it could be saved before #440: keys held
// everywhere through the store, and keys held in some scopes written as the
// tables held them, since the store refuses those now. For the tests of
// migrations that ran on such roles.
func roleFromBefore(t *testing.T, st *Store, name string, keys ...string) *models.RoleWithPermissions {
	t.Helper()
	var plain, scoped []string
	for _, k := range keys {
		if s, _ := rbac.SplitKey(k); s != "" {
			scoped = append(scoped, k)
		} else {
			plain = append(plain, k)
		}
	}
	r, err := st.CreateRole(RoleInput{Name: name, Permissions: plain})
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range scoped {
		s, perm := rbac.SplitKey(k)
		res, err := st.Exec(`INSERT INTO role_permission_scopes (role_id, permission_id, scope_id)
			SELECT ?, p.id, sc.id FROM permissions p, scopes sc WHERE p.permission_key = ? AND sc.name = ?`, r.ID, perm, s)
		if err != nil {
			t.Fatal(err)
		}
		if n, _ := res.RowsAffected(); n != 1 {
			t.Fatalf("no permission %s or no scope %s to write %s with", perm, s, k)
		}
	}
	return r
}
