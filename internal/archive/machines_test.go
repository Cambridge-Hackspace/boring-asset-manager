package archive

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/filestore"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/store"
)

// TestArchivesFromBeforeMachines: a backup written before machines
// (migration 088), holding relays, still restores, each relay as a machine
// with the relay job, holding the credential it held; and at this schema
// relays is no table an archive may hold.
func TestArchivesFromBeforeMachines(t *testing.T) {
	ctx := context.Background()
	src := setupStore(t)
	blobs := filestore.NewLocal(t.TempDir())
	if _, err := src.CreateRelay("press", "code-1", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(7 * 24 * time.Hour)
	paired, err := src.JoinRelay(store.RelayJoin{CodeHash: "code-1", IdentityKey: bytes.Repeat([]byte{7}, 32), CredentialHash: "cred-1", CertExpiresAt: until, Version: "v0.21.0", Address: "192.0.2.7"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.CreateRelay("front-desk", "code-2", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	now := backup(t, src, blobs, Options{Secrets: true})
	old := olderArchive(t, now, MachinesVersion-1)
	// The archive is one from before: it holds relays, and no machines.
	held := map[string]bool{}
	for _, m := range unpack(t, old) {
		for _, table := range []string{"relays", "machines"} {
			if bytes.Contains([]byte(m.name), []byte("/"+table+"/")) {
				held[table] = true
			}
		}
	}
	if !held["relays"] || held["machines"] {
		t.Fatalf("the older archive holds %v: want relays, and no machines", held)
	}
	if _, err := Check(bytes.NewReader(old)); err != nil {
		t.Fatalf("an archive from before machines: %v", err)
	}
	dst := emptyStore(t, envDialect())
	sum, err := Restore(ctx, dst, filestore.NewLocal(t.TempDir()), opener(old), RestoreOptions{Secrets: true})
	if err != nil {
		t.Fatal(err)
	}
	if !sum.Migrated {
		t.Errorf("not migrated: %+v", sum)
	}
	machines, err := dst.ListMachines()
	if err != nil || len(machines) != 2 || !machines[0].Jobs.Relay || !machines[1].Jobs.Relay {
		t.Fatalf("restored: %+v %v, want both relays as machines with the relay job", machines, err)
	}
	// The paired one is the relay it was, by the credential it held.
	r, err := dst.RelayByCredential("cred-1")
	if err != nil || r.ID != paired.ID || r.Name != "press" || !r.Paired || r.Version != "v0.21.0" || r.CertExpiresAt == nil {
		t.Errorf("the paired relay, restored: %+v %v", r, err)
	}
	if key, err := dst.RelayIdentityKey("press"); err != nil || !bytes.Equal(key, bytes.Repeat([]byte{7}, 32)) {
		t.Errorf("its key: %v %v", key, err)
	}
	// And the one waiting pairs with the code it had.
	if r, err := dst.JoinRelay(store.RelayJoin{CodeHash: "code-2", IdentityKey: bytes.Repeat([]byte{8}, 32), CredentialHash: "cred-2", CertExpiresAt: until}); err != nil || r.Name != "front-desk" {
		t.Errorf("the relay waiting to pair, restored: %+v %v", r, err)
	}

	// At this schema, relays is refused.
	stale := pack(t, reseal(t, unpack(t, old), func(h *Header, man *Manifest) {
		h.SchemaVersion = MachinesVersion
		man.Header.SchemaVersion = h.SchemaVersion
	}))
	if _, err := Check(bytes.NewReader(stale)); err == nil {
		t.Error("relays at this schema checked out")
	}

	// What an import makes of one of its rows: a machine with the relay job.
	got := retiredTable("relays").Convert(map[string]any{"id": "x", "name": "press", "online": true})
	if got["relay_job"] != true || got["id"] != "x" || got["name"] != "press" || got["online"] != true {
		t.Errorf("a relay's row, converted: %v", got)
	}
	if _, there := got["seen_at"]; !there {
		t.Errorf("a relay's row, converted, has no seen_at: %v", got)
	}
}
