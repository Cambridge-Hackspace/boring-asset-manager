package store

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
)

// codeOf is an asset's code of a type, or "".
func codeOf(a *models.AssetWithDetails, genType string) string {
	for _, k := range a.GeneratorKeys {
		if k.GeneratorType == genType {
			return k.AssignedCode
		}
	}
	return ""
}

// An asset created with a next code is given the next of that series (#409):
// its own prefix and padding, however high another series goes, in its own
// type; and the example itself when nothing has begun the series.
func TestCreatingWithANextCodeContinuesItsSeries(t *testing.T) {
	st := setupTestStore(t)
	defer st.Close()
	for genType, codes := range map[string][]string{
		"code128": {"WM-0041", "WM-0007", "HS-105", "ODD"},
		"qr":      {"WM-0900"},
	} {
		for _, c := range codes {
			if _, err := st.CreateAsset(genType+" "+c, nil, []models.AssetGeneratorKey{{GeneratorType: genType, AssignedCode: c}}, nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	file := func(name, genType, like string) string {
		t.Helper()
		a, err := st.CreateAssetWithNextCodes(name, nil, nil, []models.NextCode{{GeneratorType: genType, Like: like}}, nil, nil, "", nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(a.GeneratorKeys) != 1 {
			t.Fatalf("%s has %d codes: %+v", name, len(a.GeneratorKeys), a.GeneratorKeys)
		}
		return codeOf(a, genType)
	}
	for _, c := range []struct{ name, genType, like, want string }{
		// Its own series, past HS-105 and whatever the QR codes have.
		{"oak", "code128", "WM-0001", "WM-0042"},
		{"ash", "code128", "WM-0001", "WM-0043"},
		// Named by any of its codes, the series is the same one.
		{"elm", "code128", "WM-0007", "WM-0044"},
		// A series nothing has begun starts at its example, then goes on.
		{"first", "code128", "KIT-001", "KIT-001"},
		{"second", "code128", "KIT-001", "KIT-002"},
		// A series is its type's: the QR codes go their own way.
		{"sticker", "qr", "WM-0001", "WM-0901"},
		// The example is kept as codes are: trimmed.
		{"spaced", "code128", "  KIT-001 ", "KIT-003"},
		// Counting on carries past the padding.
		{"nine", "code128", "T-9", "T-9"},
		{"ten", "code128", "T-9", "T-10"},
	} {
		if got := file(c.name, c.genType, c.like); got != c.want {
			t.Errorf("%s, like %s: given %q, want %q", c.name, c.like, got, c.want)
		}
	}
}

// A next code is taken with the asset, in one transaction: a creation that
// fails takes none, and peeking at what would be given takes none either.
func TestANextCodeIsTakenOnlyByTheAssetItIsGivenTo(t *testing.T) {
	st := setupTestStore(t)
	defer st.Close()
	if _, err := st.CreateAsset("Held", nil, []models.AssetGeneratorKey{{GeneratorType: "qr", AssignedCode: "HELD"}, {GeneratorType: "code128", AssignedCode: "WM-0041"}}, nil); err != nil {
		t.Fatal(err)
	}
	series := models.NextCode{GeneratorType: "code128", Like: "WM-0001"}
	peek := func() string {
		t.Helper()
		got, err := st.PeekNextCode(series)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if a, b := peek(), peek(); a != "WM-0042" || b != "WM-0042" {
		t.Fatalf("peeking twice: %q then %q, want WM-0042 both times", a, b)
	}
	// It fails as it is written, on a QR code another asset has, after its
	// next code was worked out.
	_, err := st.CreateAssetWithNextCodes("Clash", nil, []models.AssetGeneratorKey{{GeneratorType: "qr", AssignedCode: "HELD"}}, []models.NextCode{series}, nil, nil, "", nil)
	if !errors.Is(err, ErrGeneratorCodeExists) {
		t.Fatalf("a clashing code: %v, want ErrGeneratorCodeExists", err)
	}
	// And before anything is written, on a name it cannot have.
	if _, err := st.CreateAssetWithNextCodes("  ", nil, nil, []models.NextCode{series}, nil, nil, "", nil); err == nil {
		t.Fatal("an asset with no name was created")
	}
	if got := peek(); got != "WM-0042" {
		t.Errorf("after two creations that failed, the next is %q, want WM-0042 still", got)
	}
	a, err := st.CreateAssetWithNextCodes("Oak", nil, []models.AssetGeneratorKey{{GeneratorType: "qr", AssignedCode: "OAK"}}, []models.NextCode{series}, nil, nil, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if codeOf(a, "code128") != "WM-0042" || codeOf(a, "qr") != "OAK" || len(a.GeneratorKeys) != 2 {
		t.Errorf("Oak's codes: %+v, want WM-0042 beside the QR code it was given", a.GeneratorKeys)
	}
	if got := peek(); got != "WM-0043" {
		t.Errorf("once Oak has it, the next is %q, want WM-0043", got)
	}
	// Nothing was left behind by the two that failed.
	all, err := st.ListAssets("", "")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, x := range all {
		names = append(names, x.Asset.Name)
	}
	sort.Strings(names)
	if got := strings.Join(names, ","); got != "Held,Oak" {
		t.Errorf("the assets are %s, want Held,Oak", got)
	}
}

// Many created at once are each given a code of their own, with none
// missed: the next forty of the series, whatever order they landed in.
func TestAssetsCreatedAtOnceNeverShareANextCode(t *testing.T) {
	st := setupTestStore(t)
	defer st.Close()
	const n = 40
	codes := make([]string, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a, err := st.CreateAssetWithNextCodes(fmt.Sprintf("Board %d", i), nil, nil, []models.NextCode{{GeneratorType: "code128", Like: "WM-0001"}}, nil, nil, "", nil)
			if errs[i] = err; err == nil {
				codes[i] = codeOf(a, "code128")
			}
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("board %d: %v", i, err)
		}
	}
	sort.Strings(codes)
	for i, got := range codes {
		if want := fmt.Sprintf("WM-%04d", i+1); got != want {
			t.Fatalf("the codes given, in order, are %v: want WM-0001 to WM-%04d, each once", codes, n)
		}
	}
}

// What cannot be asked for is refused, saying why, and creates nothing: a
// type that does not run in series, no type at all, an example that is no
// code of the type or ends in no number, a type named twice, and a series
// whose next code would be longer than a code may be.
func TestANextCodeThatCannotBeGivenIsRefused(t *testing.T) {
	st := setupTestStore(t)
	defer st.Close()
	full := strings.Repeat("A", 79) + "9"
	if _, err := st.CreateAsset("Full", nil, []models.AssetGeneratorKey{{GeneratorType: "code128", AssignedCode: full}}, nil); err != nil {
		t.Fatal(err)
	}
	wm := models.NextCode{GeneratorType: "code128", Like: "WM-0001"}
	for _, c := range []struct {
		name string
		keys []models.AssetGeneratorKey
		next []models.NextCode
		is   error
		says string
	}{
		{"an NFC tag", nil, []models.NextCode{{GeneratorType: "nfc", Like: "04:A2:3B:1C"}}, ErrNextCode, "nfc codes do not run in series"},
		{"no such type", nil, []models.NextCode{{GeneratorType: "barcode", Like: "WM-0001"}}, ErrNextCode, `"barcode" is no type of code`},
		{"no example", nil, []models.NextCode{{GeneratorType: "code128", Like: "  "}}, ErrNextCode, "give an example of the series"},
		{"ending in no number", nil, []models.NextCode{{GeneratorType: "code128", Like: "WM-"}}, ErrNextCode, `"WM-" does not end in a number`},
		{"not a code of its type", nil, []models.NextCode{{GeneratorType: "code128", Like: "Wöod-1"}}, ErrNextCode, "is not a code128 code"},
		{"the type twice", nil, []models.NextCode{wm, {GeneratorType: "code128", Like: "KIT-1"}}, ErrDuplicateGenType, "code128"},
		{"the type among its codes too", []models.AssetGeneratorKey{{GeneratorType: "code128", AssignedCode: "MINE"}}, []models.NextCode{wm}, ErrDuplicateGenType, "code128"},
		{"a series with no room left", nil, []models.NextCode{{GeneratorType: "code128", Like: full}}, ErrNextCode, "has run out"},
	} {
		_, err := st.CreateAssetWithNextCodes("Refused: "+c.name, nil, c.keys, c.next, nil, nil, "", nil)
		if !errors.Is(err, c.is) || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want %v saying %q", c.name, err, c.is, c.says)
		}
	}
	all, err := st.ListAssets("", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || all[0].Asset.Name != "Full" {
		t.Errorf("%d assets, want only the one made to begin with: a refusal created something", len(all))
	}
	// With none asked for, an asset is created as it always was.
	a, err := st.CreateAssetWithNextCodes("Plain", nil, nil, nil, nil, nil, "", nil)
	if err != nil || len(a.GeneratorKeys) != 0 {
		t.Errorf("with no next code: %v, codes %+v", err, a.GeneratorKeys)
	}
}
