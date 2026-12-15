package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/relay"
)

// bam kiosk acts as the machine paired here, with its credential, or as a
// person with the token a variable holds; and says plainly what is missing
// for either, before it draws anything.
func TestKioskRunsAsTheMachineOrAPerson(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv(RelayStateEnv, "")
	t.Setenv(MachineStateEnv, "")
	var asked []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Header.Get("Authorization")+" "+r.URL.Path)
		switch r.Header.Get("Authorization") {
		case "Machine bamr_secret", "Bearer bam_mine":
			_ = json.NewEncoder(w).Encode(map[string]any{"kind": "machine", "machine": map[string]string{"name": "wood-shop"}})
		default:
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "This machine has not been given the kiosk job: give it the job under Admin › Machines"})
		}
	}))
	defer ts.Close()
	run := func(o KioskOptions) error {
		// A terminal that is already gone: it asks who it is, and ends.
		return KioskRun(context.Background(), o, strings.NewReader(""), &strings.Builder{}, nil)
	}

	// Nothing paired, and no token.
	if err := run(KioskOptions{}); err == nil || !strings.Contains(err.Error(), "no pairing is kept at machine.json: pair this machine first, with bam join") || !strings.Contains(err.Error(), "--token-env") {
		t.Fatalf("with no pairing: %v", err)
	}
	// As a person: the variable must hold a token, and the address be given.
	t.Setenv("BAM_TEST_TOKEN", "")
	if err := run(KioskOptions{TokenEnv: "BAM_TEST_TOKEN", URL: ts.URL}); err == nil || !strings.Contains(err.Error(), "$BAM_TEST_TOKEN is empty") {
		t.Fatalf("with an empty token: %v", err)
	}
	t.Setenv("BAM_TEST_TOKEN", " bam_mine\n")
	if err := run(KioskOptions{TokenEnv: "BAM_TEST_TOKEN"}); err == nil || !strings.Contains(err.Error(), "give BAM!'s address with a token") {
		t.Fatalf("with no address: %v", err)
	}
	if err := run(KioskOptions{TokenEnv: "BAM_TEST_TOKEN", URL: ts.URL + "/"}); err != nil {
		t.Fatalf("as a person: %v", err)
	}
	if len(asked) == 0 || asked[0] != "Bearer bam_mine /api/v1/auth/me" {
		t.Fatalf("it asked %q first, want who it is, as the person", asked)
	}

	// As the machine: its pairing's address and credential, and no other.
	p := &relay.Pairing{Main: ts.URL}
	p.Name, p.Credential = "wood-shop", "bamr_secret"
	if err := p.Save(filepath.Join(dir, "machine.json")); err != nil {
		t.Fatal(err)
	}
	asked = nil
	if err := run(KioskOptions{}); err != nil {
		t.Fatalf("as the machine: %v", err)
	}
	if len(asked) == 0 || asked[0] != "Machine bamr_secret /api/v1/auth/me" {
		t.Fatalf("it asked %q first, want who it is, as the machine", asked)
	}
	if err := run(KioskOptions{URL: "https://bam.elsewhere.org"}); err == nil || !strings.Contains(err.Error(), "this machine is paired with "+ts.URL+", not https://bam.elsewhere.org") {
		t.Fatalf("with another address than its pairing's: %v", err)
	}
	// A machine not given the kiosk job is told so, in BAM!'s words.
	p.Credential = "bamr_other"
	if err := p.Save(filepath.Join(dir, "other.json")); err != nil {
		t.Fatal(err)
	}
	if err := run(KioskOptions{State: "other.json"}); err == nil || !strings.Contains(err.Error(), "refused this kiosk (401): This machine has not been given the kiosk job") {
		t.Fatalf("a machine without the job: %v", err)
	}
	// A pairing with nothing to act with.
	if err := os.WriteFile(filepath.Join(dir, "empty.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(KioskOptions{State: "empty.json"}); err == nil || !strings.Contains(err.Error(), "holds no pairing to act with") {
		t.Fatalf("an empty pairing: %v", err)
	}
}
