package archive

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestTheGeneratorKnowsEveryTable: tables.go is written by
// tools/archive/tables.py, from the list of tables that file keeps by hand.
// Tables were once added to tables.go alone, and running the generator
// again would have dropped them from every backup. This reads the
// generator's list and holds it to the registry: the same tables, of the
// same kinds, in the same order.
//
// It does not run the generator, which needs Python and a migrated
// database: that its columns and comments match is not checked here.
func TestTheGeneratorKnowsEveryTable(t *testing.T) {
	src, err := os.ReadFile("../../tools/archive/tables.py")
	if err != nil {
		t.Fatal(err)
	}
	_, list, ok := strings.Cut(string(src), "\nORDER = [\n")
	if !ok {
		t.Fatal("tools/archive/tables.py has no ORDER list")
	}
	list, _, ok = strings.Cut(list, "\n]\n")
	if !ok {
		t.Fatal("tools/archive/tables.py's ORDER list does not end")
	}
	// The kinds by the names the generator writes, written out here so a
	// kind renamed in one place and not the other is caught.
	kinds := map[string]Kind{
		"KindReports": KindReports, "KindCatalog": KindCatalog, "KindLabels": KindLabels, "KindIcons": KindIcons,
		"KindPeople": KindPeople, "KindAssets": KindAssets, "KindFlows": KindFlows, "KindSettings": KindSettings,
		"KindAuth": KindAuth, "KindConversations": KindConversations,
	}
	found := regexp.MustCompile(`\('([a-z_]+)', '(Kind[A-Za-z]+)'\)`).FindAllStringSubmatch(list, -1)
	if len(found) < 50 {
		t.Fatalf("read only %d tables from the generator's list", len(found))
	}
	if len(found) != len(Tables) {
		t.Errorf("the generator lists %d tables and the registry has %d", len(found), len(Tables))
	}
	for i, m := range found {
		if i >= len(Tables) {
			t.Errorf("the generator lists %s, which the registry lacks", m[1])
			continue
		}
		kind, known := kinds[m[2]]
		if !known {
			t.Errorf("the generator gives %s the kind %s, which this test does not know", m[1], m[2])
		}
		if Tables[i].Name != m[1] || Tables[i].Kind != kind {
			t.Errorf("table %d: the generator has %s (%s), the registry %s (%v): add it to ORDER in tools/archive/tables.py and run it", i, m[1], m[2], Tables[i].Name, Tables[i].Kind)
		}
	}
	for _, table := range Tables[min(len(found), len(Tables)):] {
		t.Errorf("the registry has %s, which the generator does not list: add it to ORDER in tools/archive/tables.py", table.Name)
	}
}
