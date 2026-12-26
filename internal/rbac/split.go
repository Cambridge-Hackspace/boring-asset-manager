package rbac

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Moving scopes out of roles (#440). A role used to hold each permission
// either everywhere (assets.write) or in some scopes (kitchen:assets.write),
// and an assignment could narrow it again; the two intersected. Now a role
// holds permissions only, and where it applies is the assignment's.
//
// SplitPlan works out the change for one instance, in memory, and proves it
// before anything is written: every holder's effective permissions, worked
// out with Narrow as requests have always been, are the same before and after.

// PlanRole is a role as stored: its keys, each perm or scope:perm.
type PlanRole struct {
	ID, Name string
	Keys     []string
	// Public is the role everyone holds. No one is assigned it, so there is
	// no assignment to carry where it applies: it alone keeps its scopes.
	Public bool
}

// PlanAssignment is a role given to a holder, narrowed to Scopes (names), or
// everywhere when there are none.
type PlanAssignment struct {
	Holder string // kind:id, opaque here
	RoleID string
	Scopes []string
}

// PlanNewRole is a role the split makes: a part of Of, holding Keys everywhere.
type PlanNewRole struct {
	ID, Name, Of string
	Keys         []string
}

// Plan is the change: roles whose keys change, roles made, and every
// assignment as it will stand.
type Plan struct {
	// Kept are the roles that stay, with only the keys they held everywhere.
	Kept map[string][]string
	New  []PlanNewRole
	// Assignments replace every assignment given.
	Assignments []PlanAssignment
}

// SplitPlan plans the move for roles and assignments. newID mints the IDs
// of roles it makes; taken holds role names already in use.
func SplitPlan(roles []PlanRole, assignments []PlanAssignment, newID func() string) (*Plan, error) {
	byID := map[string]PlanRole{}
	taken := map[string]bool{}
	for _, r := range roles {
		byID[r.ID] = r
		taken[strings.ToLower(r.Name)] = true
	}
	p := &Plan{Kept: map[string][]string{}}
	// parts maps a role to its parts held in some scopes: the scope set and
	// the role made to hold those permissions everywhere.
	type part struct {
		scopes []string
		roleID string
	}
	parts := map[string][]part{}
	// moved are roles held in one set of scopes and nowhere else: the role
	// itself becomes that part, keeping its name and ID, and each of its
	// assignments is narrowed to where it applied.
	moved := map[string]bool{}
	for _, r := range roles {
		if r.Public {
			continue
		}
		everywhere, byScopes := splitKeys(r.Keys)
		if len(byScopes) == 0 {
			continue
		}
		if len(everywhere) == 0 && len(byScopes) == 1 {
			for set, perms := range byScopes {
				p.Kept[r.ID] = perms
				parts[r.ID] = []part{{scopes: strings.Split(set, ","), roleID: r.ID}}
			}
			moved[r.ID] = true
			continue
		}
		p.Kept[r.ID] = everywhere
		sets := make([]string, 0, len(byScopes))
		for s := range byScopes {
			sets = append(sets, s)
		}
		sort.Strings(sets)
		for _, set := range sets {
			scopes := strings.Split(set, ",")
			name := uniqueName(fmt.Sprintf("%s (%s)", r.Name, strings.Join(scopes, ", ")), taken)
			nr := PlanNewRole{ID: newID(), Name: name, Of: r.ID, Keys: byScopes[set]}
			p.New = append(p.New, nr)
			parts[r.ID] = append(parts[r.ID], part{scopes: scopes, roleID: nr.ID})
		}
	}
	for _, a := range assignments {
		r, ok := byID[a.RoleID]
		if !ok {
			return nil, fmt.Errorf("an assignment names role %s, which does not exist", a.RoleID)
		}
		if r.Public {
			return nil, fmt.Errorf("an assignment names the public role, which no one is assigned")
		}
		if !moved[a.RoleID] {
			p.Assignments = append(p.Assignments, a)
		}
		for _, pt := range parts[a.RoleID] {
			where := pt.scopes
			if len(a.Scopes) > 0 {
				where = intersect(pt.scopes, a.Scopes)
				if len(where) == 0 {
					// These scopes never met the assignment's: the part
					// granted nothing through it, and still does not.
					continue
				}
			}
			p.Assignments = append(p.Assignments, PlanAssignment{Holder: a.Holder, RoleID: pt.roleID, Scopes: where})
		}
	}
	if err := p.prove(roles, assignments); err != nil {
		return nil, err
	}
	return p, nil
}

// splitKeys separates keys held everywhere from those held in some scopes,
// grouped by the set of scopes each permission is held in (joined, sorted).
// A permission held everywhere and in some scopes is held everywhere.
func splitKeys(keys []string) (everywhere []string, byScopes map[string][]string) {
	whole := map[string]bool{}
	where := map[string][]string{}
	for _, k := range keys {
		scope, perm := SplitKey(k)
		if scope == "" {
			whole[perm] = true
		} else {
			where[perm] = append(where[perm], scope)
		}
	}
	byScopes = map[string][]string{}
	for perm, scopes := range where {
		if whole[perm] {
			continue
		}
		sort.Strings(scopes)
		scopes = slices.Compact(scopes)
		set := strings.Join(scopes, ",")
		byScopes[set] = append(byScopes[set], perm)
	}
	for set := range byScopes {
		sort.Strings(byScopes[set])
	}
	for perm := range whole {
		everywhere = append(everywhere, perm)
	}
	sort.Strings(everywhere)
	return everywhere, byScopes
}

func intersect(a, b []string) []string {
	var out []string
	for _, s := range a {
		if slices.Contains(b, s) {
			out = append(out, s)
		}
	}
	return out
}

// MaxRoleName is the longest role name the roles table holds.
const MaxRoleName = 64

// uniqueName is name, or name with a number after it, cut to fit
// MaxRoleName, that no role has yet.
func uniqueName(name string, taken map[string]bool) string {
	fit := func(base, suffix string) string {
		r := []rune(base)
		if room := MaxRoleName - len([]rune(suffix)); len(r) > room {
			r = r[:room]
		}
		return string(r) + suffix
	}
	candidate := fit(name, "")
	for n := 2; taken[strings.ToLower(candidate)]; n++ {
		candidate = fit(name, fmt.Sprintf(" %d", n))
	}
	taken[strings.ToLower(candidate)] = true
	return candidate
}

// prove refuses a plan under which any holder's effective permissions differ
// from what they were, naming the first such holder and the difference.
func (p *Plan) prove(roles []PlanRole, before []PlanAssignment) error {
	oldKeys := map[string][]string{}
	for _, r := range roles {
		oldKeys[r.ID] = r.Keys
	}
	newKeys := map[string][]string{}
	for id, keys := range oldKeys {
		newKeys[id] = keys
	}
	for id, keys := range p.Kept {
		newKeys[id] = keys
	}
	for _, nr := range p.New {
		newKeys[nr.ID] = nr.Keys
	}
	was := Effective(oldKeys, before)
	now := Effective(newKeys, p.Assignments)
	holders := map[string]bool{}
	for h := range was {
		holders[h] = true
	}
	for h := range now {
		holders[h] = true
	}
	names := make([]string, 0, len(holders))
	for h := range holders {
		names = append(names, h)
	}
	sort.Strings(names)
	for _, h := range names {
		if lost, gained := diff(was[h], now[h]); len(lost)+len(gained) > 0 {
			return fmt.Errorf("refusing to move scopes out of roles: %s would lose %v and gain %v", h, lost, gained)
		}
	}
	return nil
}

// Effective is what each holder holds through assignments, each narrowed as
// requests narrow it, in the covered form: a scope:perm whose perm is held
// everywhere is dropped, since it grants nothing more, and so is a scope:perm
// whose perm is not scopable, which never granted anything (HasPermission
// and Allows ignore it).
func Effective(roleKeys map[string][]string, assignments []PlanAssignment) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, a := range assignments {
		if out[a.Holder] == nil {
			out[a.Holder] = map[string]bool{}
		}
		for _, k := range Narrow(roleKeys[a.RoleID], a.Scopes) {
			out[a.Holder][k] = true
		}
	}
	for _, keys := range out {
		for k := range keys {
			if scope, perm := SplitKey(k); scope != "" && (keys[perm] || !Scopable(perm)) {
				delete(keys, k)
			}
		}
	}
	return out
}

func diff(was, now map[string]bool) (lost, gained []string) {
	for k := range was {
		if !now[k] {
			lost = append(lost, k)
		}
	}
	for k := range now {
		if !was[k] {
			gained = append(gained, k)
		}
	}
	sort.Strings(lost)
	sort.Strings(gained)
	return lost, gained
}
