package api

import (
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/rbac"
)

// Giving roles in an area (#443, docs/access.md#giving-roles-in-an-area).
// roles.give held in some scopes lets its holder give and take away roles
// narrowed to those scopes. Someone's account is no area's: it stays with
// users.manage, which is never narrowed.
//
// What is theirs: an assignment narrowed to scopes that are all ones they
// give roles in. They see and change those alone; any other assignment,
// such as a role given everywhere or one reaching another area, they
// neither see nor touch, and it stays as it is when they save. So a fiber
// arts admin takes away a role given in fiber arts, never the member role
// someone holds everywhere, which reaches fiber arts too.

// managesUsers reports whether the request manages accounts: users.manage,
// which is held everywhere or not at all.
func managesUsers(r *http.Request) bool {
	return HoldsEverywhere(r.Context(), rbac.PermUsersManage)
}

// giverScopes are the names of the scopes the request gives roles in, and
// whether it gives them everywhere.
func giverScopes(r *http.Request) (scopes []string, everywhere bool) {
	perms := UserPermissions(r.Context())
	if perms[rbac.PermRolesGive] {
		return nil, true
	}
	for k, held := range perms {
		if sc, p := rbac.SplitKey(k); held && sc != "" && p == rbac.PermRolesGive {
			scopes = append(scopes, sc)
		}
	}
	sort.Strings(scopes)
	return scopes, false
}

// giver is what one giving roles may see and change of a holder's roles.
type giver struct {
	scopes     []string          // the scopes they give roles in, by name
	everywhere bool              // they give roles everywhere
	names      map[string]string // scope names, by ID
}

func (s *Server) giverOf(r *http.Request) (*giver, error) {
	scopes, everywhere := giverScopes(r)
	names, err := s.scopeNames()
	if err != nil {
		return nil, err
	}
	return &giver{scopes: scopes, everywhere: everywhere, names: names}, nil
}

// where names the scopes an assignment is narrowed to; none is everywhere.
func (g *giver) where(a models.RoleAssignment) []string {
	out := make([]string, 0, len(a.ScopeIDs))
	for _, id := range a.ScopeIDs {
		out = append(out, g.names[id])
	}
	return out
}

// theirs reports whether an assignment is theirs to see and change.
func (g *giver) theirs(a models.RoleAssignment) bool {
	if g.everywhere {
		return true
	}
	if len(a.ScopeIDs) == 0 {
		return false
	}
	for _, sc := range g.where(a) {
		if !slices.Contains(g.scopes, sc) {
			return false
		}
	}
	return true
}

// split separates a holder's assignments into theirs and the rest.
func (g *giver) split(as []models.RoleAssignment) (mine, rest []models.RoleAssignment) {
	mine, rest = []models.RoleAssignment{}, []models.RoleAssignment{}
	for _, a := range as {
		if g.theirs(a) {
			mine = append(mine, a)
		} else {
			rest = append(rest, a)
		}
	}
	return mine, rest
}

// givingProblem says why the request may not give these assignments, or "" when
// it may: each must be theirs, and each role may hold only what the request
// may do itself where it is given (everywhere, for a role given everywhere).
func (s *Server) givingProblem(r *http.Request, g *giver, given []models.RoleAssignment) (string, error) {
	perms := UserPermissions(r.Context())
	for _, a := range given {
		role, err := s.store.GetRole(a.RoleID)
		if err != nil {
			return "", err // a role that does not exist the caller refuses by name
		}
		if !g.theirs(a) {
			return fmt.Sprintf("You may give %s only narrowed to the scopes you give roles in: %s", role.Name, strings.Join(g.scopes, ", ")), nil
		}
		where := g.where(a)
		for _, k := range role.Permissions {
			sc, p := rbac.SplitKey(k)
			if sc != "" {
				continue // the public role's own scoped keys; no one is given it
			}
			if len(where) == 0 {
				if !perms[p] {
					return fmt.Sprintf("%s gives %s everywhere, which you may not do everywhere yourself", role.Name, p), nil
				}
				continue
			}
			if !rbac.Scopable(p) {
				continue // narrowed, it grants nothing
			}
			for _, w := range where {
				if !perms[p] && !perms[w+rbac.ScopeSeparator+p] {
					return fmt.Sprintf("%s gives %s, which you may not do in %s yourself", role.Name, p, w), nil
				}
			}
		}
	}
	return "", nil
}

// scopeNames maps scope IDs to names.
func (s *Server) scopeNames() (map[string]string, error) {
	scopes, err := s.store.ListScopes()
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(scopes))
	for _, sc := range scopes {
		out[sc.ID] = sc.Name
	}
	return out, nil
}

// personToGive is a user as one giving roles sees them: by name alone, and
// only the roles they could change.
type personToGive struct {
	ID    string                  `json:"id"`
	Name  string                  `json:"name"`
	Roles []models.RoleAssignment `json:"roles"`
}

// listPeopleToGive answers GET /api/v1/users for one who gives roles but
// does not manage users: every user by name, with their assignments in the
// requester's scopes.
func (s *Server) listPeopleToGive(w http.ResponseWriter, r *http.Request) {
	g, err := s.giverOf(r)
	if err != nil {
		writeServerError(w, err, "read the scopes")
		return
	}
	users, err := s.store.ListUsers()
	if err != nil {
		writeServerError(w, err, "list users")
		return
	}
	assignments, err := s.store.UserRoleAssignments()
	if err != nil {
		writeServerError(w, err, "list user roles")
		return
	}
	out := make([]personToGive, 0, len(users))
	for _, u := range users {
		mine, _ := g.split(assignments[u.ID])
		out = append(out, personToGive{ID: u.ID, Name: u.Name, Roles: mine})
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": out})
}
