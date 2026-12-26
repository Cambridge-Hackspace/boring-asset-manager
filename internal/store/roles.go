package store

import (
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/auth"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/rbac"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/textcheck"
	"github.com/google/uuid"
)

var (
	ErrRoleNotFound  = errors.New("role not found")
	ErrWrongPassword = errors.New("current password is incorrect")
)

// ListRoles returns every role with its permission keys, ordered by name.
func (s *Store) ListRoles() ([]models.RoleWithPermissions, error) {
	rows, err := s.Query(`
		SELECT r.id, r.name, r.description, r.requires_two_factor, p.permission_key
		FROM roles r
		LEFT JOIN role_permissions rp ON rp.role_id = r.id
		LEFT JOIN permissions p ON p.id = rp.permission_id
		ORDER BY r.name, p.permission_key
	`)
	if err != nil {
		return nil, fmt.Errorf("querying roles: %w", err)
	}
	defer rows.Close()

	var roles []models.RoleWithPermissions
	for rows.Next() {
		var (
			r         models.Role
			twoFactor bool
			key       sql.NullString
		)
		if err := rows.Scan(&r.ID, &r.Name, &r.Description, &twoFactor, &key); err != nil {
			return nil, fmt.Errorf("scanning role: %w", err)
		}
		if n := len(roles); n == 0 || roles[n-1].ID != r.ID {
			roles = append(roles, models.RoleWithPermissions{Role: r, Permissions: []string{}, RequiresTwoFactor: twoFactor})
		}
		if key.Valid {
			last := &roles[len(roles)-1]
			last.Permissions = append(last.Permissions, key.String)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	// Grants in some scopes only, as scope:key.
	scoped, err := s.Query(`SELECT rps.role_id, sc.name, p.permission_key FROM role_permission_scopes rps
		JOIN scopes sc ON sc.id = rps.scope_id
		JOIN permissions p ON p.id = rps.permission_id`)
	if err != nil {
		return nil, fmt.Errorf("querying scoped permissions: %w", err)
	}
	defer scoped.Close()
	byRole := map[string][]string{}
	for scoped.Next() {
		var roleID, scope, key string
		if err := scoped.Scan(&roleID, &scope, &key); err != nil {
			return nil, fmt.Errorf("scanning scoped permission: %w", err)
		}
		byRole[roleID] = append(byRole[roleID], scope+rbac.ScopeSeparator+key)
	}
	if err := scoped.Err(); err != nil {
		return nil, err
	}
	scoped.Close()
	for i := range roles {
		if extra := byRole[roles[i].ID]; len(extra) > 0 {
			roles[i].Permissions = append(roles[i].Permissions, extra...)
			sort.Strings(roles[i].Permissions)
		}
	}

	counts := map[string]int{}
	countRows, err := s.Query(`SELECT ur.role_id, COUNT(*) FROM user_roles ur JOIN users u ON u.id = ur.user_id
		WHERE u.archived_at IS NULL GROUP BY ur.role_id`)
	if err != nil {
		return nil, fmt.Errorf("counting role holders: %w", err)
	}
	defer countRows.Close()
	for countRows.Next() {
		var id string
		var n int
		if err := countRows.Scan(&id, &n); err != nil {
			return nil, fmt.Errorf("scanning role holders: %w", err)
		}
		counts[id] = n
	}
	for i := range roles {
		roles[i].UserCount = counts[roles[i].ID]
		roles[i].Protected = roles[i].Name == AdminRoleName
		roles[i].Public = roles[i].Name == rbac.PublicRole
	}
	// Roles made here first, by name regardless of case; then the built-in
	// ones, admin and public.
	sort.SliceStable(roles, func(i, j int) bool {
		a, b := roles[i], roles[j]
		if builtIn(a) != builtIn(b) {
			return builtIn(b)
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return roles, countRows.Err()
}

func builtIn(r models.RoleWithPermissions) bool { return r.Protected || r.Public }

// RoleNamesOf lists the names of the roles a user holds, by name.
func (s *Store) RoleNamesOf(userID string) ([]string, error) {
	rows, err := s.Query("SELECT r.name FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = ? ORDER BY r.name", userID)
	if err != nil {
		return nil, fmt.Errorf("querying the user's roles: %w", err)
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("scanning role name: %w", err)
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

// RoleScopesOf maps the name of each role a user holds narrowed to scopes
// to the names of those scopes, sorted.
func (s *Store) RoleScopesOf(userID string) (map[string][]string, error) {
	rows, err := s.Query(`SELECT r.name, sc.name FROM user_role_scopes urs
		JOIN roles r ON r.id = urs.role_id JOIN scopes sc ON sc.id = urs.scope_id
		WHERE urs.user_id = ? ORDER BY r.name, sc.name`, userID)
	if err != nil {
		return nil, fmt.Errorf("querying the user's narrowed roles: %w", err)
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var role, scope string
		if err := rows.Scan(&role, &scope); err != nil {
			return nil, fmt.Errorf("scanning narrowed role: %w", err)
		}
		out[role] = append(out[role], scope)
	}
	return out, rows.Err()
}

// UserRoleIDs maps each user with roles to their role IDs, sorted.
func (s *Store) UserRoleIDs() (map[string][]string, error) {
	assignments, err := s.UserRoleAssignments()
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for user, list := range assignments {
		for _, a := range list {
			out[user] = append(out[user], a.RoleID)
		}
	}
	return out, nil
}

// SetUserRoles replaces a user's roles with roleIDs, each in every scope,
// under the anti-lockout guard. Unknown roles are refused with
// ErrRoleNotFound.
func (s *Store) SetUserRoles(userID string, roleIDs []string) error {
	return s.SetUserRoleAssignments(userID, models.Unrestricted(roleIDs))
}

// ChangePassword sets a user's password after checking their current one,
// and ends every other session of theirs; keepToken is the session to keep.
func (s *Store) ChangePassword(userID, current, next, keepToken string) error {
	u, err := s.GetUserByID(userID)
	if err != nil {
		return err
	}
	if !auth.CheckPassword(current, u.PasswordHash) {
		return ErrWrongPassword
	}
	hash, err := auth.HashPassword(next)
	if err != nil {
		return err
	}

	tx, err := s.DB.Begin()
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()
	if _, err := s.TxExec(tx, "UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?", hash, time.Now().UTC(), userID); err != nil {
		return fmt.Errorf("updating password: %w", err)
	}
	if _, err := s.TxExec(tx, "DELETE FROM sessions WHERE user_id = ? AND id <> ?", userID, sessionKey(keepToken)); err != nil {
		return fmt.Errorf("ending other sessions: %w", err)
	}
	return tx.Commit()
}

// SetPassword sets a user's password for them, as whoever manages users
// does for someone who has forgotten theirs, and ends every session of
// theirs but keepToken, if given.
func (s *Store) SetPassword(userID, next, keepToken string) error {
	hash, err := auth.HashPassword(next)
	if err != nil {
		return err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()
	res, err := s.TxExec(tx, "UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?", hash, time.Now().UTC(), userID)
	if err != nil {
		return fmt.Errorf("updating password: %w", err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return ErrUserNotFound
	}
	// A person without an account given a password has one now.
	if _, err := s.TxExec(tx, "UPDATE users SET can_sign_in = TRUE WHERE id = ?", userID); err != nil {
		return fmt.Errorf("letting them sign in: %w", err)
	}
	if _, err := s.TxExec(tx, "DELETE FROM sessions WHERE user_id = ? AND id <> ?", userID, sessionKey(keepToken)); err != nil {
		return fmt.Errorf("ending sessions: %w", err)
	}
	return tx.Commit()
}

// AdminRoleName is the seeded role holding every permission. Seeding
// recreates it and grants it every permission at each start, so it cannot be
// renamed, edited or deleted.
const AdminRoleName = "admin"

var (
	// ErrRoleProtected is returned when changing or deleting the admin role.
	ErrRoleProtected = errors.New("the admin role always has every permission and cannot be changed or deleted")
	// ErrPublicRole is returned when renaming or deleting the public role,
	// or giving it more than reading.
	ErrPublicRole = errors.New("the public role is everyone's, signed in or not: it keeps its name, cannot be deleted, and may only read assets")
	// ErrInvalidRole wraps the reason a role cannot be saved as given.
	ErrInvalidRole = errors.New("invalid role")
)

// MaxRoleName is the longest role name, in characters.
const MaxRoleName = 64

// RoleInput is a role as created or edited.
type RoleInput struct {
	Name        string
	Description string
	Permissions []string
	// RequiresTwoFactor, when given, sets whether holders must sign in
	// with a second factor; left nil, a new role does not and a changed one
	// keeps what it had.
	RequiresTwoFactor *bool
}

// normalize trims the role and checks its name, description and
// permissions, removing repeated permissions.
func (in *RoleInput) normalize() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	if in.Name == "" {
		return fmt.Errorf("%w: a name is required", ErrInvalidRole)
	}
	if err := textcheck.Check("role name", in.Name, MaxRoleName); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidRole, err)
	}
	if err := textcheck.Check("description", in.Description, textcheck.MaxName); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidRole, err)
	}
	known := map[string]bool{}
	for _, p := range rbac.AllPermissions() {
		known[p] = true
	}
	seen := map[string]bool{}
	perms := make([]string, 0, len(in.Permissions))
	for _, p := range in.Permissions {
		scope, key := rbac.SplitKey(p)
		if !known[key] {
			return fmt.Errorf("%w: unknown permission %q", ErrInvalidRole, p)
		}
		if scope != "" && !rbac.Scopable(key) {
			return fmt.Errorf("%w: %s holds in every scope; it cannot be given in one", ErrInvalidRole, key)
		}
		if scope != "" && !rbac.ValidScopeName(scope) {
			return fmt.Errorf("%w: no scope is %q", ErrInvalidRole, scope)
		}
		seen[p] = true
	}
	for p := range seen {
		// A permission in every scope covers it in each.
		if scope, key := rbac.SplitKey(p); scope == "" || !seen[key] {
			perms = append(perms, p)
		}
	}
	sort.Strings(perms)
	in.Permissions = perms
	return nil
}

// refuseScopedKeys refuses a permission held in some scopes only: a role
// holds permissions, and the scopes it applies in are its assignments'
// (docs/access.md#narrowing-a-role-to-scopes, #440). Only the public role,
// which no one is assigned, holds permissions in scopes.
func refuseScopedKeys(perms []string) error {
	for _, p := range perms {
		if scope, key := rbac.SplitKey(p); scope != "" {
			return fmt.Errorf("%w: %s holds %s in %s only; a role holds permissions, and is given in a scope instead", ErrInvalidRole, p, key, scope)
		}
	}
	return nil
}

// GetRole returns a role with its permissions, or ErrRoleNotFound.
func (s *Store) GetRole(id string) (*models.RoleWithPermissions, error) {
	roles, err := s.ListRoles()
	if err != nil {
		return nil, err
	}
	for i := range roles {
		if roles[i].ID == id {
			return &roles[i], nil
		}
	}
	return nil, ErrRoleNotFound
}

// CreateRole creates a role granting the permissions given. A name already
// in use fails as a unique violation.
func (s *Store) CreateRole(in RoleInput) (*models.RoleWithPermissions, error) {
	if err := in.normalize(); err != nil {
		return nil, err
	}
	if err := refuseScopedKeys(in.Permissions); err != nil {
		return nil, err
	}
	id := uuid.NewString()
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()
	if _, err := s.TxExec(tx, "INSERT INTO roles (id, name, description) VALUES (?, ?, ?)", id, in.Name, in.Description); err != nil {
		return nil, fmt.Errorf("inserting role: %w", err)
	}
	if in.RequiresTwoFactor != nil && *in.RequiresTwoFactor {
		if err := s.setRoleTwoFactorTx(tx, id, in.Name, true); err != nil {
			return nil, err
		}
	}
	if err := s.setRolePermissionsTx(tx, id, in.Permissions); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("committing: %w", err)
	}
	// As saved: new, so held by no one, and neither built-in role.
	return &models.RoleWithPermissions{Role: models.Role{ID: id, Name: in.Name, Description: in.Description},
		Permissions: in.Permissions, RequiresTwoFactor: in.RequiresTwoFactor != nil && *in.RequiresTwoFactor}, nil
}

// UpdateRole renames a role and replaces its permissions, under the
// anti-lockout guard: taking users.manage from the role of the last active
// user who has it is refused.
func (s *Store) UpdateRole(id string, in RoleInput) (*models.RoleWithPermissions, error) {
	if err := in.normalize(); err != nil {
		return nil, err
	}
	err := s.withAdminGuard(func(tx *sql.Tx) error {
		name, err := s.editableRoleTx(tx, id)
		if err != nil {
			return err
		}
		if name != rbac.PublicRole {
			if err := refuseScopedKeys(in.Permissions); err != nil {
				return err
			}
		}
		if name == rbac.PublicRole {
			if in.Name != rbac.PublicRole {
				return ErrPublicRole
			}
			for _, p := range in.Permissions {
				if _, key := rbac.SplitKey(p); !rbac.PublicAllowed(key) {
					return ErrPublicRole
				}
			}
		}
		if _, err := s.TxExec(tx, "UPDATE roles SET name = ?, description = ? WHERE id = ?", in.Name, in.Description, id); err != nil {
			return fmt.Errorf("updating role: %w", err)
		}
		if in.RequiresTwoFactor != nil {
			if err := s.setRoleTwoFactorTx(tx, id, in.Name, *in.RequiresTwoFactor); err != nil {
				return err
			}
		}
		return s.setRolePermissionsTx(tx, id, in.Permissions)
	})
	if err != nil {
		return nil, err
	}
	return s.GetRole(id)
}

// SetRoleTwoFactor sets whether a role's holders must sign in with a second
// factor. It is the one thing that can be changed about the admin role.
// Turning it off is recorded in history (EventRoleTwoFactorOff).
func (s *Store) SetRoleTwoFactor(id string, on bool) (*models.RoleWithPermissions, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()
	var name string
	err = s.TxQueryRow(tx, "SELECT name FROM roles WHERE id = ?", id).Scan(&name)
	if err == sql.ErrNoRows {
		return nil, ErrRoleNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("reading role: %w", err)
	}
	if err := s.setRoleTwoFactorTx(tx, id, name, on); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("committing: %w", err)
	}
	return s.GetRole(id)
}

// setRoleTwoFactorTx sets a role's requires_two_factor, recording it when
// it is turned off. The public role, which everyone holds signed in or
// not, cannot require it.
func (s *Store) setRoleTwoFactorTx(tx *sql.Tx, id, name string, on bool) error {
	if on && name == rbac.PublicRole {
		return ErrPublicRole
	}
	var was bool
	if err := s.TxQueryRow(tx, "SELECT requires_two_factor FROM roles WHERE id = ?", id).Scan(&was); err != nil {
		return fmt.Errorf("reading role: %w", err)
	}
	if was == on {
		return nil
	}
	if _, err := s.TxExec(tx, "UPDATE roles SET requires_two_factor = ? WHERE id = ?", on, id); err != nil {
		return fmt.Errorf("updating role: %w", err)
	}
	if on {
		return nil
	}
	return s.insertEvent(tx, models.EventRoleTwoFactorOff, nil, nil, models.EventPayload{Trigger: models.TriggerManual, Note: name})
}

// RequiresTwoFactor reports whether any role a user holds requires
// two-factor sign-in.
func (s *Store) RequiresTwoFactor(userID string) (bool, error) {
	var n int
	err := s.QueryRow(`SELECT COUNT(*) FROM user_roles ur JOIN roles r ON r.id = ur.role_id
		WHERE ur.user_id = ? AND r.requires_two_factor = TRUE`, userID).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("reading the user's roles: %w", err)
	}
	return n > 0, nil
}

// DeleteRole deletes a role, taking it from everyone who holds it, under the
// anti-lockout guard.
func (s *Store) DeleteRole(id string) error {
	return s.withAdminGuard(func(tx *sql.Tx) error {
		name, err := s.editableRoleTx(tx, id)
		if err != nil {
			return err
		}
		if name == rbac.PublicRole {
			return ErrPublicRole
		}
		// Its grants and assignments go with it (ON DELETE CASCADE).
		if _, err := s.TxExec(tx, "DELETE FROM roles WHERE id = ?", id); err != nil {
			return fmt.Errorf("deleting role: %w", err)
		}
		return nil
	})
}

// editableRoleTx checks that a role exists and is not the admin role, and
// returns its name.
func (s *Store) editableRoleTx(tx *sql.Tx, id string) (string, error) {
	var name string
	err := s.TxQueryRow(tx, "SELECT name FROM roles WHERE id = ?", id).Scan(&name)
	if err == sql.ErrNoRows {
		return "", ErrRoleNotFound
	}
	if err != nil {
		return "", fmt.Errorf("reading role: %w", err)
	}
	if name == AdminRoleName {
		return "", ErrRoleProtected
	}
	return name, nil
}

// PublicPermissions are the permissions of the public role, which everyone
// holds, signed in or not.
func (s *Store) PublicPermissions() (map[string]bool, error) {
	return grantedKeys(storeQuerier{s}, "SELECT id FROM roles WHERE name = ?", rbac.PublicRole)
}

// setRolePermissionsTx replaces a role's permissions with keys, which must
// be known, each in every scope or, as scope:key, in an existing scope.
func (s *Store) setRolePermissionsTx(tx *sql.Tx, roleID string, keys []string) error {
	for _, table := range []string{"role_permissions", "role_permission_scopes"} {
		if _, err := s.TxExec(tx, "DELETE FROM "+table+" WHERE role_id = ?", roleID); err != nil {
			return fmt.Errorf("clearing permissions: %w", err)
		}
	}
	for _, p := range keys {
		scope, key := rbac.SplitKey(p)
		var permID string
		if err := s.TxQueryRow(tx, "SELECT id FROM permissions WHERE permission_key = ?", key).Scan(&permID); err != nil {
			return fmt.Errorf("finding permission %s: %w", key, err)
		}
		if scope == "" {
			if _, err := s.TxExec(tx, "INSERT INTO role_permissions (role_id, permission_id) VALUES (?, ?)", roleID, permID); err != nil {
				return fmt.Errorf("granting %s: %w", key, err)
			}
			continue
		}
		var scopeID string
		err := s.TxQueryRow(tx, "SELECT id FROM scopes WHERE name = ?", scope).Scan(&scopeID)
		if err == sql.ErrNoRows {
			return fmt.Errorf("%w: no scope is %q", ErrInvalidRole, scope)
		}
		if err != nil {
			return fmt.Errorf("finding scope %s: %w", scope, err)
		}
		if _, err := s.TxExec(tx, "INSERT INTO role_permission_scopes (role_id, permission_id, scope_id) VALUES (?, ?, ?)", roleID, permID, scopeID); err != nil {
			return fmt.Errorf("granting %s: %w", p, err)
		}
	}
	return nil
}
