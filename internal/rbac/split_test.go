package rbac

import (
	"fmt"
	"math/rand"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func counter() func() string {
	n := 0
	return func() string { n++; return fmt.Sprintf("new-%d", n) }
}

func TestSplitPlanMovesScopesOntoAssignments(t *testing.T) {
	roles := []PlanRole{
		{ID: "editor", Name: "Editor", Keys: []string{PermAssetsRead, "kitchen:" + PermAssetsWrite, "kitchen:" + PermAssetsDelete, "tools:" + PermStockRecord, "kitchen:" + PermStockRecord}},
		{ID: "plain", Name: "Plain", Keys: []string{PermAssetsRead}},
		{ID: "public", Name: PublicRole, Public: true, Keys: []string{"public:" + PermAssetsRead}},
	}
	assignments := []PlanAssignment{
		{Holder: "user:a", RoleID: "editor"},
		{Holder: "user:b", RoleID: "editor", Scopes: []string{"tools"}},
		{Holder: "user:c", RoleID: "editor", Scopes: []string{"garden"}},
		{Holder: "user:d", RoleID: "plain", Scopes: []string{"tools"}},
	}
	p, err := SplitPlan(roles, assignments, counter())
	if err != nil {
		t.Fatal(err)
	}
	// Editor keeps what it held everywhere; one role per distinct scope set.
	if got := p.Kept["editor"]; !slices.Equal(got, []string{PermAssetsRead}) {
		t.Errorf("editor keeps %v", got)
	}
	var names []string
	for _, nr := range p.New {
		names = append(names, nr.Name+"="+strings.Join(nr.Keys, "+"))
	}
	want := []string{"Editor (kitchen)=" + PermAssetsDelete + "+" + PermAssetsWrite, "Editor (kitchen, tools)=" + PermStockRecord}
	if !slices.Equal(names, want) {
		t.Errorf("new roles %v, want %v", names, want)
	}
	if _, ok := p.Kept["plain"]; ok {
		t.Error("a role held everywhere only is changed")
	}
	if _, ok := p.Kept["public"]; ok {
		t.Error("the public role is changed")
	}
	// a: everywhere -> each part in its own scopes. b: tools -> only the part
	// that meets tools. c: garden meets neither part.
	got := map[string][]string{}
	for _, a := range p.Assignments {
		got[a.Holder] = append(got[a.Holder], a.RoleID+"@"+strings.Join(a.Scopes, ","))
	}
	for holder, w := range map[string][]string{
		"user:a": {"editor@", "new-1@kitchen", "new-2@kitchen,tools"},
		"user:b": {"editor@tools", "new-2@tools"},
		"user:c": {"editor@garden"},
		"user:d": {"plain@tools"},
	} {
		if !slices.Equal(got[holder], w) {
			t.Errorf("%s: %v, want %v", holder, got[holder], w)
		}
	}
}

// A role held in one set of scopes only keeps its name and ID: it holds
// those permissions plainly, and its assignments carry the scopes. One whose
// scopes never meet an assignment's is taken from that holder, as it granted
// them nothing.
func TestSplitPlanMovesARoleHeldInOneSetOfScopes(t *testing.T) {
	roles := []PlanRole{{ID: "kiosk", Name: "Print kiosk", Keys: []string{"printing:" + PermAssetsRead, "printing:" + PermStockRecord}}}
	assignments := []PlanAssignment{
		{Holder: "token:k", RoleID: "kiosk"},
		{Holder: "user:a", RoleID: "kiosk", Scopes: []string{"printing", "tools"}},
		{Holder: "user:b", RoleID: "kiosk", Scopes: []string{"tools"}},
	}
	p, err := SplitPlan(roles, assignments, counter())
	if err != nil {
		t.Fatal(err)
	}
	if len(p.New) != 0 {
		t.Errorf("a role held in one set of scopes was split: %+v", p.New)
	}
	if got := p.Kept["kiosk"]; !slices.Equal(got, []string{PermAssetsRead, PermStockRecord}) {
		t.Errorf("kiosk keeps %v", got)
	}
	var got []string
	for _, a := range p.Assignments {
		got = append(got, a.Holder+"@"+strings.Join(a.Scopes, ","))
	}
	if want := []string{"token:k@printing", "user:a@printing"}; !slices.Equal(got, want) {
		t.Errorf("assignments %v, want %v", got, want)
	}
}

func TestSplitPlanNamesFitTheTable(t *testing.T) {
	long := strings.Repeat("x", 60)
	roles := []PlanRole{
		{ID: "e", Name: long, Keys: []string{PermAssetsRead, "kitchen:" + PermAssetsWrite, "tools:" + PermAssetsDelete}},
		{ID: "f", Name: long[:58] + " (kitchen)"[:6], Keys: []string{PermAssetsRead}},
	}
	p, err := SplitPlan(roles, nil, counter())
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, nr := range p.New {
		if n := len([]rune(nr.Name)); n > MaxRoleName {
			t.Errorf("%q is %d long", nr.Name, n)
		}
		if seen[nr.Name] || nr.Name == roles[1].Name {
			t.Errorf("%q is taken", nr.Name)
		}
		seen[nr.Name] = true
	}
}

// A permission held everywhere and in some scopes too is held everywhere:
// nothing to split.
func TestSplitPlanLeavesWhatIsHeldEverywhere(t *testing.T) {
	roles := []PlanRole{{ID: "e", Name: "Editor", Keys: []string{PermAssetsWrite, "kitchen:" + PermAssetsWrite, PermAssetsRead}}}
	p, err := SplitPlan(roles, []PlanAssignment{{Holder: "user:a", RoleID: "e"}}, counter())
	if err != nil {
		t.Fatal(err)
	}
	// Unchanged: no part made, and not among the roles whose keys change.
	if _, changed := p.Kept["e"]; len(p.New) != 0 || changed {
		t.Errorf("new %+v, kept %v", p.New, p.Kept["e"])
	}
}

// A key that never granted anything, an unscopable permission held in a
// scope, is dropped without the proof calling it a loss.
func TestSplitPlanDropsAKeyThatGrantedNothing(t *testing.T) {
	roles := []PlanRole{{ID: "e", Name: "Editor", Keys: []string{PermAssetsRead, "tools:" + PermLabelsPrint, "tools:" + PermAssetsWrite}}}
	if _, err := SplitPlan(roles, []PlanAssignment{{Holder: "user:a", RoleID: "e"}}, counter()); err != nil {
		t.Fatalf("refused over a key that granted nothing: %v", err)
	}
}

// SplitPlan proves what it plans: given IDs that collide, the plan it makes
// is wrong, and it refuses it rather than returning it.
func TestSplitPlanRefusesAPlanItGotWrong(t *testing.T) {
	roles := []PlanRole{{ID: "e", Name: "Editor", Keys: []string{PermAssetsRead, "kitchen:" + PermAssetsWrite, "tools:" + PermStockRecord}}}
	same := func() string { return "same" }
	if _, err := SplitPlan(roles, []PlanAssignment{{Holder: "user:a", RoleID: "e"}}, same); err == nil {
		t.Fatal("a plan whose new roles share an ID was returned")
	}
}

func TestSplitPlanNamesDoNotCollide(t *testing.T) {
	roles := []PlanRole{
		{ID: "e", Name: "Editor", Keys: []string{PermAssetsRead, "kitchen:" + PermAssetsWrite}},
		{ID: "x", Name: "Editor (kitchen)", Keys: []string{PermAssetsRead}},
	}
	p, err := SplitPlan(roles, nil, counter())
	if err != nil {
		t.Fatal(err)
	}
	if p.New[0].Name != "Editor (kitchen) 2" {
		t.Errorf("new role named %q", p.New[0].Name)
	}
}

// The proof is an oracle, so it is fed a broken plan to see it fire.
func TestSplitPlanProofRefusesAChangedHolder(t *testing.T) {
	roles := []PlanRole{{ID: "e", Name: "Editor", Keys: []string{"kitchen:" + PermAssetsWrite}}}
	before := []PlanAssignment{{Holder: "user:a", RoleID: "e", Scopes: []string{"kitchen", "tools"}}}
	p, err := SplitPlan(roles, before, counter())
	if err != nil {
		t.Fatal(err)
	}
	// Drop the narrowing the move gave the assignment: it would grant
	// assets.write everywhere.
	if len(p.Assignments) != 1 || !slices.Equal(p.Assignments[0].Scopes, []string{"kitchen"}) {
		t.Fatalf("expected one assignment narrowed to kitchen, got %+v", p.Assignments)
	}
	p.Assignments[0].Scopes = nil
	err = p.prove(roles, before)
	if err == nil || !strings.Contains(err.Error(), "user:a") || !strings.Contains(err.Error(), PermAssetsWrite) {
		t.Fatalf("a plan granting more was not refused: %v", err)
	}
	// And one granting less.
	p, _ = SplitPlan(roles, before, counter())
	p.Assignments = nil
	if err := p.prove(roles, before); err == nil || !strings.Contains(err.Error(), "lose") {
		t.Fatalf("a plan granting less was not refused: %v", err)
	}
}

// TestSplitPlanKeepsEveryoneAsTheyWere generates instances and checks the
// plan for each: SplitPlan proves it, and this test proves it again with a
// second reckoning, so a proof that agreed with itself would still be caught.
// BAM_SPLIT_SEED replays a run; the seed is printed either way.
func TestSplitPlanKeepsEveryoneAsTheyWere(t *testing.T) {
	seed := time.Now().UnixNano()
	if s := os.Getenv("BAM_SPLIT_SEED"); s != "" {
		var err error
		if seed, err = strconv.ParseInt(s, 10, 64); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("seed %d (BAM_SPLIT_SEED=%d to replay)", seed, seed)
	rng := rand.New(rand.NewSource(seed))
	scopes := []string{"default", "tools", "kitchen", "garden", "public"}
	perms := AllPermissions()
	pick := func(from []string, max int) []string {
		var out []string
		for _, s := range from {
			if rng.Intn(max) == 0 {
				out = append(out, s)
			}
		}
		return out
	}
	for run := 0; run < 300; run++ {
		var roles []PlanRole
		for r := 0; r < 1+rng.Intn(5); r++ {
			var keys []string
			for _, perm := range perms {
				switch rng.Intn(6) {
				case 0:
					keys = append(keys, perm)
				case 1:
					if Scopable(perm) {
						for _, s := range pick(scopes, 2) {
							keys = append(keys, s+ScopeSeparator+perm)
						}
					}
				}
			}
			roles = append(roles, PlanRole{ID: fmt.Sprintf("r%d", r), Name: fmt.Sprintf("Role %d", r), Keys: keys})
		}
		var assignments []PlanAssignment
		for h := 0; h < 6; h++ {
			for _, r := range roles {
				if rng.Intn(2) == 0 {
					assignments = append(assignments, PlanAssignment{Holder: fmt.Sprintf("h%d", h), RoleID: r.ID, Scopes: pick(scopes, 3)})
				}
			}
		}
		p, err := SplitPlan(roles, assignments, counter())
		if err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		// The second reckoning: every holder, every permission, every scope,
		// asked through Allows rather than by comparing keys.
		oldKeys, newKeys := map[string][]string{}, map[string][]string{}
		for _, r := range roles {
			oldKeys[r.ID], newKeys[r.ID] = r.Keys, r.Keys
		}
		for id, k := range p.Kept {
			newKeys[id] = k
		}
		for _, nr := range p.New {
			newKeys[nr.ID] = nr.Keys
			if slices.ContainsFunc(nr.Keys, func(k string) bool { s, _ := SplitKey(k); return s != "" }) {
				t.Fatalf("run %d: new role %s holds a scope", run, nr.Name)
			}
		}
		for id, k := range p.Kept {
			if slices.ContainsFunc(k, func(k string) bool { s, _ := SplitKey(k); return s != "" }) {
				t.Fatalf("run %d: kept role %s still holds a scope", run, id)
			}
		}
		was, now := Effective(oldKeys, assignments), Effective(newKeys, p.Assignments)
		for h := 0; h < 6; h++ {
			holder := fmt.Sprintf("h%d", h)
			for _, perm := range perms {
				for _, s := range scopes {
					a, b := Allows(was[holder], perm, []string{s}), Allows(now[holder], perm, []string{s})
					if a != b {
						t.Fatalf("run %d: %s %s in %s was %v, now %v", run, holder, perm, s, a, b)
					}
				}
				if HasPermission(was[holder], perm) != HasPermission(now[holder], perm) {
					t.Fatalf("run %d: %s %s reach changed", run, holder, perm)
				}
			}
		}
	}
}
