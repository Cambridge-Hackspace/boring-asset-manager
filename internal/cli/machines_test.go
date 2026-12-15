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

// A pairing is one file, read by every command (#411): each looks first
// where it always kept its own, and then where the other keeps its.
func TestEveryCommandReadsTheOnePairing(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv(RelayStateEnv, "")
	t.Setenv(MachineStateEnv, "")
	touch := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(when, wantRelay, wantMachine string) {
		t.Helper()
		if r, m := RelayStatePath(""), MachineStatePath(""); r != wantRelay || m != wantMachine {
			t.Errorf("%s: bam relay reads %q and bam join keeps %q; want %q and %q", when, r, m, wantRelay, wantMachine)
		}
	}
	check("with no pairing kept", "relay.json", "machine.json")
	touch("machine.json")
	check("with a machine's pairing", "machine.json", "machine.json")
	touch("relay.json")
	check("with both", "relay.json", "machine.json")
	if err := os.Remove(filepath.Join(dir, "machine.json")); err != nil {
		t.Fatal(err)
	}
	check("with a relay's pairing", "relay.json", "relay.json")

	// The environment names it for both, each its own first.
	t.Setenv(MachineStateEnv, "/var/lib/bam/machine.json")
	check("named for machines", "/var/lib/bam/machine.json", "/var/lib/bam/machine.json")
	t.Setenv(RelayStateEnv, "/var/lib/bam/relay.json")
	check("named for both", "/var/lib/bam/relay.json", "/var/lib/bam/machine.json")
	t.Setenv(MachineStateEnv, "")
	check("named for relays", "/var/lib/bam/relay.json", "/var/lib/bam/relay.json")
	if r, m := RelayStatePath("here.json"), MachineStatePath("here.json"); r != "here.json" || m != "here.json" {
		t.Errorf("given a path: %q and %q", r, m)
	}
}

// mainNode is a main node as bam join sees one: it pairs whoever joins as
// name, with the jobs given, and counts what it was asked.
type mainNode struct {
	ts     *httptest.Server
	jobs   *relay.Jobs
	joined int
	renews int
	key    []byte
}

func newMainNode(t *testing.T, jobs *relay.Jobs) *mainNode {
	t.Helper()
	m := &mainNode{jobs: jobs}
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+relay.MachineJoinPath, func(w http.ResponseWriter, r *http.Request) {
		var in relay.JoinRequest
		_ = json.NewDecoder(r.Body).Decode(&in)
		m.joined++
		m.key = in.IdentityKey
		if in.Code != "ABCDEFGHJKMNPQRS" {
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "This code is not valid, or was used already"})
			return
		}
		_ = json.NewEncoder(w).Encode(relay.Issued{Name: "wood-shop", Credential: "bamr_secret", Jobs: m.jobs})
	})
	mux.HandleFunc("POST "+relay.RenewPath, func(w http.ResponseWriter, r *http.Request) {
		m.renews++
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "This machine has not been given the relay job: give it the job under Admin › Machines"})
	})
	m.ts = httptest.NewServer(mux)
	t.Cleanup(m.ts.Close)
	return m
}

// bam join pairs this machine and keeps one pairing, readable by its owner
// alone, with the key it made here; says what the machine may now do; and
// will not replace a pairing kept.
func TestMachineJoinKeepsOnePairing(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv(RelayStateEnv, "")
	t.Setenv(MachineStateEnv, "")
	main := newMainNode(t, &relay.Jobs{})
	var out strings.Builder
	if err := MachineJoin(context.Background(), "", "", "", "test", &out); err == nil || !strings.Contains(err.Error(), "bam join https://bam.example.org <code>") {
		t.Fatalf("with nothing to join: %v", err)
	}
	if err := MachineJoin(context.Background(), main.ts.URL, "WRNG-WRNG-WRNG-WRNG", "", "test", &out); err == nil || !strings.Contains(err.Error(), "not valid, or was used already") {
		t.Fatalf("a code that pairs nothing: %v", err)
	}
	if _, err := os.Stat("machine.json"); err == nil {
		t.Fatal("a refused join kept a pairing")
	}
	// As typed: in lower case, with its hyphens.
	if err := MachineJoin(context.Background(), main.ts.URL+"/", "abcd-efgh-jkmn-pqrs", "", "test", &out); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat("machine.json")
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the pairing kept: %v %v", info, err)
	}
	p, err := relay.LoadPairing("machine.json")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "wood-shop" || p.Credential != "bamr_secret" || p.Main != main.ts.URL || p.HasCertificate() || len(p.IdentityPrivate) == 0 || string(p.IdentityPublic) != string(main.key) {
		t.Errorf("the pairing: %+v", p)
	}
	if got := out.String(); !strings.Contains(got, "Paired as wood-shop with "+main.ts.URL+". The pairing is kept in machine.json.") || !strings.Contains(got, "It holds no job yet: give it one under Admin › Machines.") {
		t.Errorf("it said:\n%s", got)
	}
	joined := main.joined
	if err := MachineJoin(context.Background(), main.ts.URL, "ABCD-EFGH-JKMN-PQRS", "", "test", &out); err == nil || !strings.Contains(err.Error(), "machine.json already holds a pairing") {
		t.Fatalf("over a pairing kept: %v", err)
	}
	if main.joined != joined {
		t.Error("the main node was asked again, over a pairing kept")
	}

	// bam relay reads that pairing, asks for the certificate it lacks,
	// and says why it has none: nothing is run without one.
	err = RelayRun(context.Background(), "", "", true, true, "test")
	if err == nil || !strings.Contains(err.Error(), "this machine is paired as wood-shop, and holds no relay certificate yet") || !strings.Contains(err.Error(), "has not been given the relay job") {
		t.Fatalf("bam relay, on a machine with no relay job: %v", err)
	}
	if main.renews != 1 {
		t.Errorf("the main node was asked for a certificate %d times, want once", main.renews)
	}
}

// What bam join says of a machine given the relay job where the main node
// could issue no certificate yet.
func TestMachineJoinSaysWhatTheRelayJobWaitsFor(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv(RelayStateEnv, "")
	t.Setenv(MachineStateEnv, "")
	main := newMainNode(t, &relay.Jobs{Relay: true})
	var out strings.Builder
	if err := MachineJoin(context.Background(), main.ts.URL, "ABCD-EFGH-JKMN-PQRS", "kept.json", "test", &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "It holds the relay job, and the main node could issue no certificate for it yet: bam relay asks again as it starts.") || !strings.Contains(out.String(), "kept in kept.json") {
		t.Errorf("it said:\n%s", out.String())
	}
}
