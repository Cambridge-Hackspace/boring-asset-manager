package store

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/rbac"
)

// Warning kinds (docs/access.md#warnings).
const (
	WarnEmptyScope = "empty_scope"
	WarnOutranked  = "outranked"
	WarnDropped    = "dropped"
)

// AccessWarnings lists what makes access other than it looks (#439): a
// scope that someone is given a role in but that is on no category and no
// vendor, so allows nothing; a role given in some scopes whose permissions
// another of the holder's roles already gives everywhere; and a role given
// in some scopes that leaves permissions out. Each names who, what and what
// to change. Holders that are not active are left out: nothing is done as
// them.
func (s *Store) AccessWarnings() ([]models.AccessWarning, error) {
	out := []models.AccessWarning{}
	scopes, err := s.ListScopes()
	if err != nil {
		return nil, err
	}
	empty := map[string]bool{}
	for _, sc := range scopes {
		if !sc.Reserved && sc.CategoryCount == 0 && sc.VendorCount == 0 {
			empty[sc.Name] = true
		}
	}

	type ref struct{ kind, id string }
	var refs []ref
	users, err := s.ListUsers()
	if err != nil {
		return nil, err
	}
	email := map[string]string{}
	for _, u := range users {
		if u.IsActive && u.ArchivedAt == nil {
			refs = append(refs, ref{HolderUser, u.ID})
			email[u.ID] = u.Email
		}
	}
	tokens, err := s.ListTokens()
	if err != nil {
		return nil, err
	}
	for _, t := range tokens {
		if t.RevokedAt == nil && t.UserID == "" {
			refs = append(refs, ref{HolderToken, t.ID})
		}
	}
	hooks, err := s.ListIncomingHooks()
	if err != nil {
		return nil, err
	}
	for _, h := range hooks {
		if h.Enabled {
			refs = append(refs, ref{HolderHook, h.ID})
		}
	}

	emptyHolders := map[string][]models.WarningHolder{}
	for _, r := range refs {
		a, err := s.Access(r.kind, r.id)
		if err != nil {
			return nil, err
		}
		holder := models.WarningHolder{Kind: r.kind, ID: r.id, Name: a.Name}
		if holder.Name == "" && r.kind == HolderUser {
			holder.Name = email[r.id]
		}
		for _, as := range a.Assignments {
			if as.Public || len(as.Scopes) == 0 {
				continue
			}
			for _, sc := range as.Scopes {
				if empty[sc] {
					emptyHolders[sc] = append(emptyHolders[sc], holder)
				}
			}
			if outranked, by := outrankedBy(as, a.Assignments); len(outranked) > 0 {
				out = append(out, models.AccessWarning{
					Kind: WarnOutranked, Holder: &holder, Role: as.RoleName, Scopes: as.Scopes, Permissions: outranked, By: by,
					Message: fmt.Sprintf("%s holds %s in %s only, but %s already gives %s in every scope. Narrow %s too, or take it away, for %s to be limited to %s.",
						holder.Name, as.RoleName, strings.Join(as.Scopes, ", "), strings.Join(by, " and "), strings.Join(outranked, ", "),
						strings.Join(by, " and "), as.RoleName, strings.Join(as.Scopes, ", ")),
				})
			}
			if len(as.LeftOut) > 0 {
				out = append(out, models.AccessWarning{
					Kind: WarnDropped, Holder: &holder, Role: as.RoleName, Scopes: as.Scopes, Permissions: as.LeftOut,
					Message: fmt.Sprintf("%s holds %s in %s only, which does not give %s: those cannot be limited to a scope.",
						holder.Name, as.RoleName, strings.Join(as.Scopes, ", "), strings.Join(as.LeftOut, ", ")),
				})
			}
		}
	}
	names := make([]string, 0, len(emptyHolders))
	for sc := range emptyHolders {
		names = append(names, sc)
	}
	sort.Strings(names)
	for _, sc := range names {
		hs := emptyHolders[sc]
		var who []string
		for _, h := range hs {
			who = append(who, h.Name)
		}
		var id string
		for _, x := range scopes {
			if x.Name == sc {
				id = x.ID
			}
		}
		out = append(out, models.AccessWarning{
			Kind: WarnEmptyScope, Scopes: []string{sc}, ScopeID: id, Holders: hs,
			Message: fmt.Sprintf("The scope %s is on no category and no vendor, so no asset is in it: what %s %s given there allows nothing. Put it on the categories it is for.",
				sc, strings.Join(who, ", "), map[bool]string{true: "is", false: "are"}[len(who) == 1]),
		})
	}
	return out, nil
}

// outrankedBy lists the permissions a narrowed assignment grants that the
// holder's other assignments already give in every scope, and those roles.
func outrankedBy(narrowed models.AccessAssignment, all []models.AccessAssignment) (perms, by []string) {
	seen := map[string]bool{}
	byRole := map[string]bool{}
	for _, k := range narrowed.Grants {
		_, perm := rbac.SplitKey(k)
		if seen[perm] {
			continue
		}
		for _, other := range all {
			if other.RoleID == narrowed.RoleID || other.Public || len(other.Scopes) > 0 {
				continue
			}
			if slices.Contains(other.Grants, perm) {
				seen[perm] = true
				byRole[other.RoleName] = true
			}
		}
	}
	for p := range seen {
		perms = append(perms, p)
	}
	for r := range byRole {
		by = append(by, r)
	}
	sort.Strings(perms)
	sort.Strings(by)
	return perms, by
}
