package store

import (
	"bytes"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/config"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/store/migrations"
)

func machineNames(t *testing.T, st *Store) (machines, relays []string) {
	t.Helper()
	ms, err := st.ListMachines()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ms {
		machines = append(machines, m.Name)
	}
	rs, err := st.ListRelays()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rs {
		relays = append(relays, r.Name)
	}
	return machines, relays
}

func same(a []string, b ...string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// A machine pairs once, within its hour, whatever its jobs (#411); and
// one without the relay job is no relay to anything that asks: it is not
// listed as one, its credential links no bus, and its key is not trusted
// on the mesh.
func TestAMachinePairsOnceAndIsNoRelayWithoutTheJob(t *testing.T) {
	st := setupTestStore(t)
	m, err := st.CreateMachine("wood-shop", "code-1", time.Now().Add(time.Hour), false)
	if err != nil {
		t.Fatal(err)
	}
	if m.Paired || m.CodeExpiresAt == nil || m.Jobs.Relay || m.SeenAt != nil {
		t.Fatalf("a new machine: %+v", m)
	}
	key := bytes.Repeat([]byte{7}, 32)
	join := MachineJoin{CodeHash: "code-1", IdentityKey: key, CredentialHash: "cred-1", Version: "v1.2.0", Address: "192.0.2.7"}
	m, err = st.JoinMachine(join)
	if err != nil {
		t.Fatal(err)
	}
	if !m.Paired || m.CodeExpiresAt != nil || m.PairedAt == nil || m.SeenAt == nil || m.Version != "v1.2.0" || m.Address != "192.0.2.7" || m.Jobs.Relay {
		t.Fatalf("paired: %+v", m)
	}
	// Once.
	if _, err := st.JoinMachine(join); !errors.Is(err, ErrRelayCodeInvalid) {
		t.Fatalf("a used code: %v", err)
	}
	if got, err := st.MachineByCredential("cred-1"); err != nil || got.ID != m.ID {
		t.Fatalf("by its credential: %+v %v", got, err)
	}
	if _, err := st.MachineByCredential("cred-2"); !errors.Is(err, ErrMachineNotFound) {
		t.Fatalf("by a credential nobody holds: %v", err)
	}
	// It is no relay: each thing a relay is known by refuses it.
	if machines, relays := machineNames(t, st); !same(machines, "wood-shop") || len(relays) != 0 {
		t.Errorf("machines %v, relays %v: want it among the machines alone", machines, relays)
	}
	if _, err := st.GetRelay(m.ID); !errors.Is(err, ErrRelayNotFound) {
		t.Errorf("read as a relay: %v", err)
	}
	if _, err := st.RelayByName("wood-shop"); !errors.Is(err, ErrRelayNotFound) {
		t.Errorf("read as a relay by name: %v", err)
	}
	if _, err := st.RelayByCredential("cred-1"); !errors.Is(err, ErrRelayNotFound) {
		t.Errorf("its credential, as a relay's: %v", err)
	}
	if _, err := st.RelayIdentityKey("wood-shop"); !errors.Is(err, ErrRelayNotFound) {
		t.Errorf("its key, as a relay's: %v", err)
	}
	if on, err := st.SetRelayOnline("wood-shop", true); err != nil || on {
		t.Errorf("marked online as a relay: %v %v", on, err)
	}
	if err := st.RenewRelay(m.ID, time.Now().Add(time.Hour), "v9", "203.0.113.9"); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.GetMachine(m.ID); got.Version != "v1.2.0" || got.HeldUntil != nil {
		t.Errorf("renewed as a relay, it changed: %+v", got)
	}
	// And within its hour.
	if _, err := st.CreateMachine("late", "code-3", time.Now().Add(-time.Second), false); err != nil {
		t.Fatal(err)
	}
	join.CodeHash = "code-3"
	if _, err := st.JoinMachine(join); !errors.Is(err, ErrRelayCodeExpired) {
		t.Fatalf("an expired code: %v", err)
	}
}

// A relay's join does not take the code of a machine that was not given
// the relay job, and leaves the code to be used as what it is.
func TestARelayJoinLeavesAMachinesCodeAlone(t *testing.T) {
	st := setupTestStore(t)
	if _, err := st.CreateMachine("wood-shop", "code-1", time.Now().Add(time.Hour), false); err != nil {
		t.Fatal(err)
	}
	asRelay := RelayJoin{CodeHash: "code-1", IdentityKey: bytes.Repeat([]byte{7}, 32), CredentialHash: "cred-relay", CertExpiresAt: time.Now().Add(time.Hour)}
	if _, err := st.JoinRelay(asRelay); !errors.Is(err, ErrMachineNotRelay) {
		t.Fatalf("a relay's join with a machine's code: %v", err)
	}
	if _, err := st.MachineByCredential("cred-relay"); !errors.Is(err, ErrMachineNotFound) {
		t.Fatalf("the refused join left a credential: %v", err)
	}
	m, err := st.JoinMachine(MachineJoin{CodeHash: "code-1", IdentityKey: bytes.Repeat([]byte{8}, 32), CredentialHash: "cred-1"})
	if err != nil || !m.Paired {
		t.Fatalf("the code, used as a machine's after: %+v %v", m, err)
	}
	// A machine given the relay job pairs either way.
	if _, err := st.CreateMachine("press", "code-2", time.Now().Add(time.Hour), true); err != nil {
		t.Fatal(err)
	}
	asRelay.CodeHash, asRelay.CredentialHash = "code-2", "cred-2"
	if r, err := st.JoinRelay(asRelay); err != nil || !r.Paired || r.CertExpiresAt == nil {
		t.Fatalf("a relay's join with the code of a machine that holds the job: %+v %v", r, err)
	}
}

// The relay job is given and taken apart from pairing: given, the
// machine is a relay to everything that asks; taken away, it is none at
// once, and is paired still.
func TestTheRelayJobIsGivenAndTakenApartFromPairing(t *testing.T) {
	st := setupTestStore(t)
	key := bytes.Repeat([]byte{7}, 32)
	m, _ := st.CreateMachine("wood-shop", "code-1", time.Now().Add(time.Hour), false)
	if _, err := st.JoinMachine(MachineJoin{CodeHash: "code-1", IdentityKey: key, CredentialHash: "cred-1"}); err != nil {
		t.Fatal(err)
	}
	got, changed, err := st.SetMachineRelayJob(m.ID, true)
	if err != nil || !changed || !got.Jobs.Relay || !got.Paired {
		t.Fatalf("given the job: %+v %v %v", got, changed, err)
	}
	if _, changed, _ := st.SetMachineRelayJob(m.ID, true); changed {
		t.Error("given it twice, it changed twice")
	}
	if k, err := st.RelayIdentityKey("wood-shop"); err != nil || !bytes.Equal(k, key) {
		t.Fatalf("its key, as a relay's: %v %v", k, err)
	}
	if r, err := st.RelayByCredential("cred-1"); err != nil || r.Name != "wood-shop" || r.CertExpiresAt != nil {
		t.Fatalf("its credential, as a relay's: %+v %v", r, err)
	}
	// It renews, and is issued its first certificate so.
	until := time.Now().Add(7 * 24 * time.Hour)
	if err := st.RenewRelay(m.ID, until, "v2", "192.0.2.9"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetRelayStatus("wood-shop", "v2", []string{"192.168.1.40"}); err != nil {
		t.Fatal(err)
	}
	if on, err := st.SetRelayOnline("wood-shop", true); err != nil || !on {
		t.Fatalf("online: %v %v", on, err)
	}
	if r, _ := st.GetRelay(m.ID); r.CertExpiresAt == nil || !r.Online || len(r.Allowlist) != 1 {
		t.Fatalf("as a relay: %+v", r)
	}

	got, changed, err = st.SetMachineRelayJob(m.ID, false)
	if err != nil || !changed || got.Jobs.Relay {
		t.Fatalf("the job taken away: %+v %v %v", got, changed, err)
	}
	if _, err := st.RelayIdentityKey("wood-shop"); !errors.Is(err, ErrRelayNotFound) {
		t.Errorf("its key is still a relay's: %v", err)
	}
	if _, err := st.RelayByCredential("cred-1"); !errors.Is(err, ErrRelayNotFound) {
		t.Errorf("its credential is still a relay's: %v", err)
	}
	if got, err := st.MachineByCredential("cred-1"); err != nil || !got.Paired {
		t.Errorf("it is no longer paired: %+v %v", got, err)
	}
	// Given the job again, it starts as a relay with nothing carried
	// over: no certificate, offline, its allowlist to be said again.
	if _, _, err := st.SetMachineRelayJob(m.ID, true); err != nil {
		t.Fatal(err)
	}
	if r, _ := st.GetRelay(m.ID); r.CertExpiresAt != nil || r.Online || len(r.Allowlist) != 0 {
		t.Errorf("given the job again: %+v", r)
	}
}

// Revoking a machine ends every job it has. With no certificate
// outstanding it is forgotten at once and its name is free; issued one as
// a relay, it holds its name, refusing its key, until that expires.
func TestRevokingAMachineEndsEveryJob(t *testing.T) {
	st := setupTestStore(t)
	kiosk, _ := st.CreateMachine("wood-shop", "code-1", time.Now().Add(time.Hour), false)
	if _, err := st.JoinMachine(MachineJoin{CodeHash: "code-1", IdentityKey: bytes.Repeat([]byte{7}, 32), CredentialHash: "cred-1"}); err != nil {
		t.Fatal(err)
	}
	if m, err := st.RevokeMachine(kiosk.ID); err != nil || m.RevokedAt == nil {
		t.Fatalf("revoked: %+v %v", m, err)
	}
	if _, err := st.MachineByCredential("cred-1"); !errors.Is(err, ErrMachineNotFound) {
		t.Errorf("its credential still works: %v", err)
	}
	if _, err := st.GetMachine(kiosk.ID); !errors.Is(err, ErrMachineNotFound) {
		t.Errorf("with nothing outstanding, it is still there: %v", err)
	}
	if _, err := st.CreateMachine("wood-shop", "code-2", time.Now().Add(time.Hour), false); err != nil {
		t.Errorf("its name is not free: %v", err)
	}

	press, _ := st.CreateMachine("press", "code-3", time.Now().Add(time.Hour), true)
	until := time.Now().Add(7 * 24 * time.Hour)
	if _, err := st.JoinRelay(RelayJoin{CodeHash: "code-3", IdentityKey: bytes.Repeat([]byte{8}, 32), CredentialHash: "cred-3", CertExpiresAt: until}); err != nil {
		t.Fatal(err)
	}
	m, err := st.RevokeMachine(press.ID)
	if err != nil || m.RevokedAt == nil || m.HeldUntil == nil || m.HeldUntil.Sub(until).Abs() > time.Second {
		t.Fatalf("a relay revoked: %+v %v", m, err)
	}
	for what, err := range map[string]error{
		"its credential, as a machine's": func() error { _, err := st.MachineByCredential("cred-3"); return err }(),
		"its credential, as a relay's":   func() error { _, err := st.RelayByCredential("cred-3"); return err }(),
		"its key":                        func() error { _, err := st.RelayIdentityKey("press"); return err }(),
	} {
		if !errors.Is(err, ErrMachineNotFound) && !errors.Is(err, ErrRelayNotFound) {
			t.Errorf("%s still works: %v", what, err)
		}
	}
	var taken *RelayNameTakenError
	if _, err := st.CreateMachine("press", "code-4", time.Now().Add(time.Hour), false); !errors.As(err, &taken) || taken.Until == nil {
		t.Errorf("its name was given away before its certificate expired: %v", err)
	}
	if _, _, err := st.SetMachineRelayJob(press.ID, false); !errors.Is(err, ErrMachineRevoked) {
		t.Errorf("a revoked machine's jobs changed: %v", err)
	}
	if _, err := st.SetMachineCode(press.ID, "code-5", time.Now().Add(time.Hour)); !errors.Is(err, ErrMachineRevoked) {
		t.Errorf("a revoked machine was given a code: %v", err)
	}
	// One that never paired is removed.
	never, _ := st.CreateMachine("never", "code-6", time.Now().Add(time.Hour), false)
	if _, err := st.RevokeMachine(never.ID); err != nil {
		t.Fatal(err)
	}
	if machines, _ := machineNames(t, st); !same(machines, "press", "wood-shop") {
		t.Errorf("the machines are %v", machines)
	}
}

// A name is one machine's, whatever its jobs and however it was added.
func TestAMachinesNameIsItsAloneWhateverItsJobs(t *testing.T) {
	st := setupTestStore(t)
	if _, err := st.CreateRelay("press", "code-1", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateMachine("wood-shop", "code-2", time.Now().Add(time.Hour), false); err != nil {
		t.Fatal(err)
	}
	var taken *RelayNameTakenError
	if _, err := st.CreateMachine("press", "code-3", time.Now().Add(time.Hour), false); !errors.As(err, &taken) {
		t.Errorf("a machine named as a relay is: %v", err)
	}
	if _, err := st.CreateRelay("wood-shop", "code-4", time.Now().Add(time.Hour)); !errors.As(err, &taken) {
		t.Errorf("a relay named as a machine is: %v", err)
	}
	if machines, relays := machineNames(t, st); !same(machines, "press", "wood-shop") || !same(relays, "press") {
		t.Errorf("machines %v, relays %v", machines, relays)
	}
}

// Rotating the mesh root unpairs every machine that holds the relay job,
// as it always unpaired every relay, and leaves a machine without it
// paired: nothing it holds came from the mesh root.
func TestRotatingTheMeshRootUnpairsRelaysAndNoOtherMachine(t *testing.T) {
	st := setupTestStore(t)
	if _, err := st.CreateRelayMesh(RelayMesh{Mesh: "one", RootPublic: []byte{1}, RootPrivate: "sealed", MainPublic: []byte{2}, MainPrivate: "sealed"}); err != nil {
		t.Fatal(err)
	}
	st.CreateMachine("wood-shop", "code-1", time.Now().Add(time.Hour), false)
	st.CreateMachine("press", "code-2", time.Now().Add(time.Hour), true)
	if _, err := st.JoinMachine(MachineJoin{CodeHash: "code-1", IdentityKey: bytes.Repeat([]byte{7}, 32), CredentialHash: "cred-1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.JoinRelay(RelayJoin{CodeHash: "code-2", IdentityKey: bytes.Repeat([]byte{8}, 32), CredentialHash: "cred-2", CertExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := st.RotateRelayMesh(RelayMesh{Mesh: "two", RootPublic: []byte{3}, RootPrivate: "sealed", MainPublic: []byte{4}, MainPrivate: "sealed"}); err != nil {
		t.Fatal(err)
	}
	if m, err := st.MachineByCredential("cred-1"); err != nil || !m.Paired || m.Name != "wood-shop" {
		t.Errorf("the machine without the relay job: %+v %v, want it paired still", m, err)
	}
	if _, err := st.MachineByCredential("cred-2"); !errors.Is(err, ErrMachineNotFound) {
		t.Errorf("the relay's credential still works: %v", err)
	}
	if r, err := st.RelayByName("press"); err != nil || r.Paired || r.CertExpiresAt != nil {
		t.Errorf("the relay: %+v %v, want it there by name and unpaired", r, err)
	}
}

// Migration 088 makes each relay there was a machine with the relay job,
// holding what it held: a paired one links without pairing again, one
// waiting keeps its code, and a revoked one keeps its name until its
// certificate expires.
func TestRelaysFromBeforeMachinesAreMachinesWithTheRelayJob(t *testing.T) {
	st, err := Open(&config.DatabaseConfig{Type: "sqlite", DSN: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := migrations.MigrateTo(st.DB, st.Dialect, 87); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	in := func(d time.Duration) any { return dbTime(now.Add(d)) }
	for _, row := range [][]any{
		{"id-paired", "press", nil, nil, "a2V5", "cred-paired", in(72 * time.Hour), in(-time.Hour), nil, true, in(-time.Minute), "v0.21.0", "192.0.2.7", `["192.168.1.40"]`},
		{"id-waiting", "front-desk", "code-waiting", in(time.Hour), nil, nil, nil, nil, nil, false, nil, "", "", nil},
		{"id-revoked", "old-press", nil, nil, "b2xk", nil, in(48 * time.Hour), in(-48 * time.Hour), in(-time.Hour), false, in(-time.Hour), "v0.20.0", "192.0.2.8", nil},
	} {
		if _, err := st.Exec("INSERT INTO relays (id, name, code_hash, code_expires_at, identity_key, credential_hash, cert_expires_at, paired_at, revoked_at, online, status_at, version, address, allowlist, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
			append(row, in(-96*time.Hour))...); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	if machines, relays := machineNames(t, st); !same(machines, "front-desk", "old-press", "press") || !same(relays, "front-desk", "old-press", "press") {
		t.Fatalf("machines %v, relays %v: want all three, each a relay", machines, relays)
	}
	// The paired one is what it was, to the bus and to the mesh.
	r, err := st.RelayByCredential("cred-paired")
	if err != nil || r.ID != "id-paired" || !r.Paired || !r.Online || r.Version != "v0.21.0" || r.Address != "192.0.2.7" || len(r.Allowlist) != 1 || r.CertExpiresAt == nil {
		t.Errorf("the paired relay: %+v %v", r, err)
	}
	if k, err := st.RelayIdentityKey("press"); err != nil || string(k) != "key" {
		t.Errorf("its key: %q %v", k, err)
	}
	if m, _ := st.GetMachine("id-paired"); !m.Jobs.Relay || !m.Paired || m.SeenAt != nil {
		t.Errorf("as a machine: %+v", m)
	}
	// The one waiting pairs with the code it had.
	if r, err := st.JoinRelay(RelayJoin{CodeHash: "code-waiting", IdentityKey: bytes.Repeat([]byte{7}, 32), CredentialHash: "cred-new", CertExpiresAt: now.Add(time.Hour)}); err != nil || r.Name != "front-desk" {
		t.Errorf("the relay waiting to pair: %+v %v", r, err)
	}
	// The revoked one holds its name, and its key is refused.
	var taken *RelayNameTakenError
	if _, err := st.CreateMachine("old-press", "code-x", now.Add(time.Hour), false); !errors.As(err, &taken) || taken.Until == nil {
		t.Errorf("the revoked relay's name: %v", err)
	}
	if _, err := st.RelayIdentityKey("old-press"); !errors.Is(err, ErrRelayNotFound) {
		t.Errorf("the revoked relay's key: %v", err)
	}
}

// Revoking answers with the machine it revoked even while something else
// sweeps revoked machines: listing relays, as the server does whenever one
// links, forgets a revoked machine with no certificate outstanding, and
// once did so between RevokeMachine's write and its reading the row back,
// so a revoke that had worked answered "Machine not found".
func TestRevokingAMachineAnswersWhileOthersSweep(t *testing.T) {
	st := setupTestStore(t)
	stop := make(chan struct{})
	swept := make(chan struct{})
	go func() {
		defer close(swept)
		for {
			select {
			case <-stop:
				return
			default:
				if _, err := st.ListRelays(); err != nil {
					t.Error(err)
					return
				}
			}
		}
	}()
	defer func() { close(stop); <-swept }()
	for i := 0; i < 200; i++ {
		name := fmt.Sprintf("kiosk-%d", i)
		m, err := st.CreateMachine(name, "code-"+name, time.Now().Add(time.Hour), false)
		if err != nil {
			t.Fatal(err)
		}
		key := bytes.Repeat([]byte{byte(i)}, 32)
		if _, err := st.JoinMachine(MachineJoin{CodeHash: "code-" + name, IdentityKey: key, CredentialHash: "cred-" + name}); err != nil {
			t.Fatal(err)
		}
		got, err := st.RevokeMachine(m.ID)
		if err != nil || got.RevokedAt == nil {
			t.Fatalf("revoking %s while relays are listed: %+v %v", name, got, err)
		}
	}
}
