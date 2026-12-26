package store

import (
	"errors"
	"fmt"
	"slices"
	"sort"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/rbac"
)

// Holder kinds whose access can be read (docs/access.md#effective-access).
// A kiosk is its token; a personal token is its user.
const (
	HolderUser  = "user"
	HolderToken = "token"
	HolderHook  = "hook"
)

// ErrHolderKind is a holder kind that is none of user, token or hook.
var ErrHolderKind = errors.New("holder kind must be user, token or hook")

// Access says what a holder can do, where, and which of its assignments
// gives each: the sum the server enforces on every request, laid out.
//
// The grants come from the same functions that build a request's
// permissions (GetUserPermissions, tokenKeys, IncomingHookKeys, and the
// public role's, which every request adds), not from a second reckoning of
// them; the assignments are read beside them only to say where each grant
// comes from.
func (s *Store) Access(kind, id string) (*models.Access, error) {
	a := &models.Access{Kind: kind, ID: id, Active: true}
	var (
		effective map[string]bool
		holder    assignmentTables
		holderID  string
	)
	// asUser reads a user's own access: theirs, or a personal token's.
	asUser := func(userID string) error {
		u, err := s.GetUserByID(userID)
		if err != nil {
			return err
		}
		if a.Name == "" {
			a.Name = u.Name
		}
		a.Active = a.Active && u.IsActive && u.ArchivedAt == nil
		holder, holderID = userAssignments, u.ID
		effective, err = s.GetUserPermissions(u.ID)
		return err
	}
	switch kind {
	case HolderUser:
		if err := asUser(id); err != nil {
			return nil, err
		}
	case HolderToken:
		t, err := s.GetToken(id)
		if err != nil {
			return nil, err
		}
		a.Name = t.Name
		a.Active = t.RevokedAt == nil
		if t.UserID != "" {
			// A personal token holds no roles and acts as its user.
			a.ActsAsUser = t.UserID
			if err := asUser(t.UserID); err != nil {
				return nil, err
			}
			break
		}
		holder, holderID = tokenAssignments, t.ID
		if effective, err = s.tokenKeys(t.ID); err != nil {
			return nil, err
		}
	case HolderHook:
		h, err := s.GetIncomingHook(id)
		if err != nil {
			return nil, err
		}
		a.Name = h.Name
		a.Active = h.Enabled
		holder, holderID = incomingAssignments, h.ID
		if effective, err = s.IncomingHookKeys(h.ID); err != nil {
			return nil, err
		}
	default:
		return nil, ErrHolderKind
	}

	public, err := s.PublicPermissions()
	if err != nil {
		return nil, err
	}

	assignments, err := s.holderAssignments(holder, holderID)
	if err != nil {
		return nil, err
	}
	publicRole, err := s.publicAssignment()
	if err != nil {
		return nil, err
	}
	assignments = append(assignments, publicRole)
	a.Assignments = assignments

	if !a.Active {
		// Nothing it holds is honoured: no request is made as it.
		a.Grants = []models.AccessGrant{}
		return a, nil
	}
	for k := range public {
		effective[k] = true
	}
	a.Grants = grantsOf(effective, assignments)
	return a, nil
}

// holderAssignments lists the roles a holder is given, each with the scopes
// it is narrowed to, what it grants so narrowed, and what narrowing leaves
// out, by role name.
func (s *Store) holderAssignments(t assignmentTables, holder string) ([]models.AccessAssignment, error) {
	rows, err := s.Query(`SELECT r.id, r.name FROM `+t.roles+` x JOIN roles r ON r.id = x.role_id
		WHERE x.`+t.holder+` = ? ORDER BY r.name`, holder)
	if err != nil {
		return nil, fmt.Errorf("reading assignments: %w", err)
	}
	var out []models.AccessAssignment
	var ids []string
	for rows.Next() {
		var a models.AccessAssignment
		if err := rows.Scan(&a.RoleID, &a.RoleName); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scanning assignment: %w", err)
		}
		out = append(out, a)
		ids = append(ids, a.RoleID)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	narrowed, err := assignmentScopeNames(storeQuerier{s}, t, holder)
	if err != nil {
		return nil, err
	}
	for i := range out {
		scopes := narrowed[out[i].RoleID]
		sort.Strings(scopes)
		if out[i], err = s.assignmentOf(out[i].RoleID, out[i].RoleName, scopes); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// AccessPreview says what roles would grant, each narrowed to the scopes
// given, before they are given to anyone: the same answer Access gives for
// a holder, for assignments not saved yet (#437). They are checked as
// assignments are when saved (unknown roles and scopes, the public role
// narrowed), and merged as saving merges them.
func (s *Store) AccessPreview(assignments []models.RoleAssignment) (*models.Access, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, fmt.Errorf("beginning transaction: %w", err)
	}
	merged, err := s.mergeAssignments(tx, assignments)
	_ = tx.Rollback()
	if err != nil {
		return nil, err
	}
	effective, err := s.AssignmentKeys(merged)
	if err != nil {
		return nil, err
	}
	public, err := s.PublicPermissions()
	if err != nil {
		return nil, err
	}
	for k := range public {
		effective[k] = true
	}
	scopes, err := s.ListScopes()
	if err != nil {
		return nil, err
	}
	scopeName := map[string]string{}
	for _, sc := range scopes {
		scopeName[sc.ID] = sc.Name
	}
	a := &models.Access{Kind: "preview", Active: true}
	for _, m := range merged {
		var name string
		if err := s.QueryRow("SELECT name FROM roles WHERE id = ?", m.RoleID).Scan(&name); err != nil {
			return nil, fmt.Errorf("reading role: %w", err)
		}
		var names []string
		for _, id := range m.ScopeIDs {
			names = append(names, scopeName[id])
		}
		sort.Strings(names)
		as, err := s.assignmentOf(m.RoleID, name, names)
		if err != nil {
			return nil, err
		}
		a.Assignments = append(a.Assignments, as)
	}
	sort.Slice(a.Assignments, func(i, j int) bool { return a.Assignments[i].RoleName < a.Assignments[j].RoleName })
	publicRole, err := s.publicAssignment()
	if err != nil {
		return nil, err
	}
	a.Assignments = append(a.Assignments, publicRole)
	a.Grants = grantsOf(effective, a.Assignments)
	return a, nil
}

// assignmentOf is a role given narrowed to scopes (names; none for every
// scope): what it grants so narrowed, and what narrowing leaves out.
func (s *Store) assignmentOf(roleID, roleName string, scopes []string) (models.AccessAssignment, error) {
	keys, err := s.roleKeysOf(roleID)
	if err != nil {
		return models.AccessAssignment{}, err
	}
	return models.AccessAssignment{RoleID: roleID, RoleName: roleName, Scopes: scopes,
		Grants: rbac.Narrow(keys, scopes), LeftOut: rbac.NarrowedOut(keys, scopes)}, nil
}

// publicAssignment is the public role, which everyone holds unnarrowed.
func (s *Store) publicAssignment() (models.AccessAssignment, error) {
	a := models.AccessAssignment{RoleName: rbac.PublicRole, Public: true}
	if err := s.QueryRow("SELECT id FROM roles WHERE name = ?", rbac.PublicRole).Scan(&a.RoleID); err != nil {
		return a, fmt.Errorf("reading the public role: %w", err)
	}
	keys, err := s.roleKeysOf(a.RoleID)
	if err != nil {
		return a, err
	}
	a.Grants = rbac.Narrow(keys, nil)
	return a, nil
}

// roleKeysOf reads one role's keys, as roleKeys reads several.
func (s *Store) roleKeysOf(roleID string) ([]string, error) {
	byRole, err := roleKeys(storeQuerier{s}, "?", roleID)
	if err != nil {
		return nil, err
	}
	keys := byRole[roleID]
	sort.Strings(keys)
	return keys, nil
}

// grantsOf lays effective keys out by permission, in the order the
// permissions are listed: held everywhere, or in some scopes, and which
// assignments give it.
func grantsOf(effective map[string]bool, assignments []models.AccessAssignment) []models.AccessGrant {
	grants := []models.AccessGrant{}
	for _, perm := range rbac.AllPermissions() {
		g := models.AccessGrant{Permission: perm, Everywhere: effective[perm]}
		if !g.Everywhere {
			for k := range effective {
				if scope, p := rbac.SplitKey(k); scope != "" && p == perm {
					g.Scopes = append(g.Scopes, scope)
				}
			}
			sort.Strings(g.Scopes)
		}
		if !g.Everywhere && len(g.Scopes) == 0 {
			continue
		}
		for _, a := range assignments {
			if slices.ContainsFunc(a.Grants, func(k string) bool { _, p := rbac.SplitKey(k); return p == perm }) {
				g.From = append(g.From, models.AccessSource{RoleID: a.RoleID, RoleName: a.RoleName, Scopes: a.Scopes})
			}
		}
		grants = append(grants, g)
	}
	return grants
}
