package migrations

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strings"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/rbac"
	"github.com/google/uuid"
)

// ScopesOntoAssignmentsVersion is the migration that moved scopes out of
// roles and onto the assignments that give them (#440,
// docs/access.md#narrowing-a-role-to-scopes). Before it, a role could hold
// a permission in some scopes only (kitchen:assets.write) and an assignment
// could narrow the role again; the two intersected. After it, a role holds
// permissions, and where it applies is the assignment's. The public role,
// which no one is assigned, keeps its scopes.
const ScopesOntoAssignmentsVersion = 91

// providerRule is a sign-in provider's rule as stored.
type providerRule struct {
	id, provider, claim, value string
	position                   int
}

// holderTables are the assignments a holder can have: the role table, its
// narrowing table, and the holder column.
var holderTables = []struct{ kind, roles, scopes, holder string }{
	{"user", "user_roles", "user_role_scopes", "user_id"},
	{"token", "api_token_roles", "api_token_role_scopes", "token_id"},
	{"hook", "incoming_hook_roles", "incoming_hook_role_scopes", "hook_id"},
}

// moveScopesOntoAssignments plans the move with rbac.SplitPlan, which
// refuses any plan under which a holder's effective permissions would
// differ, and writes it in one transaction. Every holder is planned for:
// users, API tokens (kiosks too), incoming hooks, the rules sign-in
// providers give roles by, and their default roles. Run again, it finds no
// role holding a scope and changes nothing.
func moveScopesOntoAssignments(db *sql.DB, dialect, _ string) error {
	q := func(query string) string { return rebind(query, dialect) }

	scopeName, scopeID, err := readScopes(db)
	if err != nil {
		return err
	}
	roles, publicID, err := readRoles(db, scopeName)
	if err != nil {
		return err
	}
	if !anyScoped(roles) {
		return nil
	}

	var assignments []rbac.PlanAssignment
	grantedBy := map[string]sql.NullString{} // user:id|role -> provider
	for _, t := range holderTables {
		narrowed := map[string][]string{}
		rows, err := db.Query("SELECT " + t.holder + ", role_id, scope_id FROM " + t.scopes)
		if err != nil {
			return fmt.Errorf("reading %s: %w", t.scopes, err)
		}
		for rows.Next() {
			var holder, role, scope string
			if err := rows.Scan(&holder, &role, &scope); err != nil {
				rows.Close()
				return fmt.Errorf("reading %s: %w", t.scopes, err)
			}
			narrowed[holder+"|"+role] = append(narrowed[holder+"|"+role], scopeName[scope])
		}
		if err := closeRows(rows); err != nil {
			return err
		}
		cols := t.holder + ", role_id, NULL"
		if t.kind == "user" {
			cols = "user_id, role_id, granted_by"
		}
		rows, err = db.Query("SELECT " + cols + " FROM " + t.roles)
		if err != nil {
			return fmt.Errorf("reading %s: %w", t.roles, err)
		}
		for rows.Next() {
			var holder, role string
			var by sql.NullString
			if err := rows.Scan(&holder, &role, &by); err != nil {
				rows.Close()
				return fmt.Errorf("reading %s: %w", t.roles, err)
			}
			if role == publicID {
				continue
			}
			key := t.kind + ":" + holder
			grantedBy[key+"|"+role] = by
			scopes := narrowed[holder+"|"+role]
			sort.Strings(scopes)
			assignments = append(assignments, rbac.PlanAssignment{Holder: key, RoleID: role, Scopes: scopes})
		}
		if err := closeRows(rows); err != nil {
			return err
		}
	}

	// Sign-in providers' rules give roles too, and their default roles are
	// given to the accounts they make: each is planned as a holder.
	rules := map[string]providerRule{}
	rows, err := db.Query("SELECT id, provider_id, position, claim, claim_value, role_id, scope_ids FROM auth_provider_rules")
	if err != nil {
		return fmt.Errorf("reading sign-in rules: %w", err)
	}
	for rows.Next() {
		var r providerRule
		var role, scopesJSON string
		if err := rows.Scan(&r.id, &r.provider, &r.position, &r.claim, &r.value, &role, &scopesJSON); err != nil {
			rows.Close()
			return fmt.Errorf("reading sign-in rules: %w", err)
		}
		var ids []string
		_ = json.Unmarshal([]byte(scopesJSON), &ids)
		rules[r.id] = r
		assignments = append(assignments, rbac.PlanAssignment{Holder: "rule:" + r.id, RoleID: role, Scopes: namesOf(ids, scopeName)})
	}
	if err := closeRows(rows); err != nil {
		return err
	}
	defaults := map[string][]string{} // provider -> default role ids as stored
	fromConfig := map[string]string{} // provider id -> key, for those set in the configuration
	rows, err = db.Query("SELECT id, default_role_ids, default_role_scopes, from_config, provider_key FROM auth_providers")
	if err != nil {
		return fmt.Errorf("reading sign-in providers: %w", err)
	}
	for rows.Next() {
		var id, idsJSON, key string
		var scopesJSON sql.NullString
		var config bool
		if err := rows.Scan(&id, &idsJSON, &scopesJSON, &config, &key); err != nil {
			rows.Close()
			return fmt.Errorf("reading sign-in providers: %w", err)
		}
		var ids []string
		_ = json.Unmarshal([]byte(idsJSON), &ids)
		narrowed := map[string][]string{}
		if scopesJSON.Valid {
			_ = json.Unmarshal([]byte(scopesJSON.String), &narrowed)
		}
		defaults[id] = ids
		if config {
			fromConfig[id] = key
		}
		for _, role := range ids {
			assignments = append(assignments, rbac.PlanAssignment{Holder: "default:" + id, RoleID: role, Scopes: namesOf(narrowed[role], scopeName)})
		}
	}
	if err := closeRows(rows); err != nil {
		return err
	}

	plan, err := rbac.SplitPlan(roles, assignments, uuid.NewString)
	if err != nil {
		return err
	}

	warnConfigProviders(plan, assignments, rules, fromConfig, roles)

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	exec := func(query string, args ...any) error {
		_, err := tx.Exec(q(query), args...)
		return err
	}
	permID := map[string]string{}
	prows, err := tx.Query("SELECT id, permission_key FROM permissions")
	if err != nil {
		return fmt.Errorf("reading permissions: %w", err)
	}
	for prows.Next() {
		var id, key string
		if err := prows.Scan(&id, &key); err != nil {
			prows.Close()
			return err
		}
		permID[key] = id
	}
	if err := closeRows(prows); err != nil {
		return err
	}
	byID := map[string]rbac.PlanRole{}
	for _, r := range roles {
		byID[r.ID] = r
	}
	setKeys := func(role string, keys []string) error {
		if err := exec("DELETE FROM role_permissions WHERE role_id = ?", role); err != nil {
			return fmt.Errorf("clearing a role's permissions: %w", err)
		}
		if err := exec("DELETE FROM role_permission_scopes WHERE role_id = ?", role); err != nil {
			return fmt.Errorf("clearing a role's scopes: %w", err)
		}
		for _, k := range keys {
			if err := exec("INSERT INTO role_permissions (role_id, permission_id) VALUES (?, ?)", role, permID[k]); err != nil {
				return fmt.Errorf("granting %s: %w", k, err)
			}
		}
		return nil
	}
	for role, keys := range plan.Kept {
		if err := setKeys(role, keys); err != nil {
			return err
		}
	}
	twoFactor := map[string]bool{}
	trows, err := tx.Query("SELECT id, requires_two_factor FROM roles")
	if err != nil {
		return fmt.Errorf("reading roles: %w", err)
	}
	for trows.Next() {
		var id string
		var required bool
		if err := trows.Scan(&id, &required); err != nil {
			trows.Close()
			return err
		}
		twoFactor[id] = required
	}
	if err := closeRows(trows); err != nil {
		return err
	}
	for _, nr := range plan.New {
		var description string
		if err := tx.QueryRow(q("SELECT description FROM roles WHERE id = ?"), nr.Of).Scan(&description); err != nil {
			return fmt.Errorf("reading role %s: %w", nr.Of, err)
		}
		if description == "" {
			description = fmt.Sprintf("Part of %s, held in some scopes only (made when scopes moved onto assignments).", byID[nr.Of].Name)
		}
		if len(description) > 255 {
			description = description[:255]
		}
		if err := exec("INSERT INTO roles (id, name, description, requires_two_factor) VALUES (?, ?, ?, ?)", nr.ID, nr.Name, description, twoFactor[nr.Of]); err != nil {
			return fmt.Errorf("making role %s: %w", nr.Name, err)
		}
		if err := setKeys(nr.ID, nr.Keys); err != nil {
			return err
		}
	}

	// Every assignment as the plan has it: the holder's roles and their
	// narrowing are replaced whole.
	byHolder := map[string][]rbac.PlanAssignment{}
	for _, a := range assignments {
		byHolder[a.Holder] = nil
	}
	for _, a := range plan.Assignments {
		byHolder[a.Holder] = append(byHolder[a.Holder], a)
	}
	ruleScopes := func(names []string) string {
		ids := []string{}
		for _, n := range names {
			ids = append(ids, scopeID[n])
		}
		b, _ := json.Marshal(ids)
		return string(b)
	}
	for holder, as := range byHolder {
		kind, id, _ := strings.Cut(holder, ":")
		switch kind {
		case "user", "token", "hook":
			var t struct{ kind, roles, scopes, holder string }
			for _, h := range holderTables {
				if h.kind == kind {
					t = h
				}
			}
			if err := exec("DELETE FROM "+t.scopes+" WHERE "+t.holder+" = ?", id); err != nil {
				return fmt.Errorf("clearing %s: %w", t.scopes, err)
			}
			if err := exec("DELETE FROM "+t.roles+" WHERE "+t.holder+" = ?", id); err != nil {
				return fmt.Errorf("clearing %s: %w", t.roles, err)
			}
			for _, a := range as {
				if kind == "user" {
					by := grantedBy[holder+"|"+a.RoleID]
					if !by.Valid {
						by = grantedBy[holder+"|"+originOf(plan, a.RoleID)]
					}
					if err := exec("INSERT INTO user_roles (user_id, role_id, granted_by) VALUES (?, ?, ?)", id, a.RoleID, by); err != nil {
						return fmt.Errorf("giving a role: %w", err)
					}
				} else if err := exec("INSERT INTO "+t.roles+" ("+t.holder+", role_id) VALUES (?, ?)", id, a.RoleID); err != nil {
					return fmt.Errorf("giving a role: %w", err)
				}
				for _, s := range a.Scopes {
					if err := exec("INSERT INTO "+t.scopes+" ("+t.holder+", role_id, scope_id) VALUES (?, ?, ?)", id, a.RoleID, scopeID[s]); err != nil {
						return fmt.Errorf("narrowing a role: %w", err)
					}
				}
			}
		case "rule":
			r := rules[id]
			if err := exec("DELETE FROM auth_provider_rules WHERE id = ?", id); err != nil {
				return fmt.Errorf("clearing a sign-in rule: %w", err)
			}
			for i, a := range as {
				ruleID := id
				if i > 0 {
					ruleID = uuid.NewString()
				}
				if err := exec("INSERT INTO auth_provider_rules (id, provider_id, position, claim, claim_value, role_id, scope_ids) VALUES (?, ?, ?, ?, ?, ?, ?)",
					ruleID, r.provider, r.position, r.claim, r.value, a.RoleID, ruleScopes(a.Scopes)); err != nil {
					return fmt.Errorf("writing a sign-in rule: %w", err)
				}
			}
		case "default":
			ids := []string{}
			narrowed := map[string][]string{}
			for _, a := range as {
				ids = append(ids, a.RoleID)
				if len(a.Scopes) > 0 {
					var scopeIDs []string
					for _, s := range a.Scopes {
						scopeIDs = append(scopeIDs, scopeID[s])
					}
					narrowed[a.RoleID] = scopeIDs
				}
			}
			idsJSON, _ := json.Marshal(ids)
			scopesJSON, _ := json.Marshal(narrowed)
			if err := exec("UPDATE auth_providers SET default_role_ids = ?, default_role_scopes = ? WHERE id = ?", string(idsJSON), string(scopesJSON), id); err != nil {
				return fmt.Errorf("writing a provider's default roles: %w", err)
			}
		}
	}
	return tx.Commit()
}

// warnConfigProviders says, for each provider set in the configuration file
// whose rules or default roles the move changed, what to write there: the
// server sets those providers from the file at every start, so the file
// must say what the database now does.
func warnConfigProviders(plan *rbac.Plan, before []rbac.PlanAssignment, rules map[string]providerRule,
	fromConfig map[string]string, roles []rbac.PlanRole) {
	name := map[string]string{}
	for _, r := range roles {
		name[r.ID] = r.Name
	}
	for _, nr := range plan.New {
		name[nr.ID] = nr.Name
	}
	describe := func(as []rbac.PlanAssignment) string {
		var parts []string
		for _, a := range as {
			if len(a.Scopes) == 0 {
				parts = append(parts, fmt.Sprintf("%q", name[a.RoleID]))
			} else {
				parts = append(parts, fmt.Sprintf("%q in %s", name[a.RoleID], strings.Join(a.Scopes, ", ")))
			}
		}
		if len(parts) == 0 {
			return "no role"
		}
		return strings.Join(parts, "; ")
	}
	by := func(as []rbac.PlanAssignment) map[string][]rbac.PlanAssignment {
		out := map[string][]rbac.PlanAssignment{}
		for _, a := range as {
			out[a.Holder] = append(out[a.Holder], a)
		}
		return out
	}
	was, now := by(before), by(plan.Assignments)
	for holder, old := range was {
		kind, id, _ := strings.Cut(holder, ":")
		provider := id
		switch kind {
		case "rule":
			provider = rules[id].provider
		case "default":
		default:
			continue
		}
		key, ok := fromConfig[provider]
		if !ok || describe(old) == describe(now[holder]) {
			continue
		}
		what := "its default roles"
		if kind == "rule" {
			what = fmt.Sprintf("its rule giving a role to %s = %q", rules[id].claim, rules[id].value)
		}
		log.Printf("Scopes moved onto assignments (#440): identity provider %q is set in the configuration file, and %s gave %s; it now gives %s. Write that into the configuration file (rules take scopes; default roles take default_role_scopes), or the next start sets it back.",
			key, what, describe(old), describe(now[holder]))
	}
}

// originOf is the role a role the plan made is a part of, or the role itself.
func originOf(p *rbac.Plan, role string) string {
	for _, nr := range p.New {
		if nr.ID == role {
			return nr.Of
		}
	}
	return role
}

func readScopes(db *sql.DB) (nameOf, idOf map[string]string, err error) {
	nameOf, idOf = map[string]string{}, map[string]string{}
	rows, err := db.Query("SELECT id, name FROM scopes")
	if err != nil {
		return nil, nil, fmt.Errorf("reading scopes: %w", err)
	}
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			rows.Close()
			return nil, nil, err
		}
		nameOf[id], idOf[name] = name, id
	}
	return nameOf, idOf, closeRows(rows)
}

// readRoles reads every role with its keys, perm or scope:perm, and says
// which is the public role.
func readRoles(db *sql.DB, scopeName map[string]string) ([]rbac.PlanRole, string, error) {
	keys := map[string][]string{}
	rows, err := db.Query(`SELECT rp.role_id, p.permission_key FROM role_permissions rp JOIN permissions p ON p.id = rp.permission_id`)
	if err != nil {
		return nil, "", fmt.Errorf("reading roles' permissions: %w", err)
	}
	for rows.Next() {
		var role, key string
		if err := rows.Scan(&role, &key); err != nil {
			rows.Close()
			return nil, "", err
		}
		keys[role] = append(keys[role], key)
	}
	if err := closeRows(rows); err != nil {
		return nil, "", err
	}
	rows, err = db.Query(`SELECT rps.role_id, rps.scope_id, p.permission_key FROM role_permission_scopes rps JOIN permissions p ON p.id = rps.permission_id`)
	if err != nil {
		return nil, "", fmt.Errorf("reading roles' scopes: %w", err)
	}
	for rows.Next() {
		var role, scope, key string
		if err := rows.Scan(&role, &scope, &key); err != nil {
			rows.Close()
			return nil, "", err
		}
		keys[role] = append(keys[role], scopeName[scope]+rbac.ScopeSeparator+key)
	}
	if err := closeRows(rows); err != nil {
		return nil, "", err
	}
	var roles []rbac.PlanRole
	var publicID string
	rows, err = db.Query("SELECT id, name FROM roles ORDER BY name")
	if err != nil {
		return nil, "", fmt.Errorf("reading roles: %w", err)
	}
	for rows.Next() {
		var r rbac.PlanRole
		if err := rows.Scan(&r.ID, &r.Name); err != nil {
			rows.Close()
			return nil, "", err
		}
		r.Keys = keys[r.ID]
		r.Public = r.Name == rbac.PublicRole
		if r.Public {
			publicID = r.ID
		}
		roles = append(roles, r)
	}
	return roles, publicID, closeRows(rows)
}

func anyScoped(roles []rbac.PlanRole) bool {
	for _, r := range roles {
		if r.Public {
			continue
		}
		for _, k := range r.Keys {
			if s, _ := rbac.SplitKey(k); s != "" {
				return true
			}
		}
	}
	return false
}

func namesOf(ids []string, scopeName map[string]string) []string {
	var out []string
	for _, id := range ids {
		if n, ok := scopeName[id]; ok {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

func closeRows(rows *sql.Rows) error {
	if err := rows.Close(); err != nil {
		return err
	}
	return rows.Err()
}
