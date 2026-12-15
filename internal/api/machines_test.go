package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/rbac"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/relay"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/store"
)

// addMachine adds a machine as an admin does, with the relay job or
// without, and returns its code and ID.
func addMachine(t *testing.T, srv *Server, cookie *http.Cookie, name string, relayJob bool) (code, id string) {
	t.Helper()
	body := `{"name":"` + name + `"}`
	if relayJob {
		body = `{"name":"` + name + `","jobs":{"relay":true}}`
	}
	rec := doJSON(t, srv, cookie, http.MethodPost, "/api/v1/machines", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("adding %s: %d %s", name, rec.Code, rec.Body)
	}
	var out struct {
		Machine machineView `json:"machine"`
		Code    string      `json:"code"`
		Command string      `json:"command"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out.Command != "bam join "+srv.cfg.Server.BaseURL+" "+out.Code || out.Machine.Paired || out.Machine.Jobs.Relay != relayJob {
		t.Fatalf("added: %+v, with the command %q", out.Machine, out.Command)
	}
	return out.Code, out.Machine.ID
}

func joinMachine(ts *httptest.Server, code string) (*relay.Pairing, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return relay.JoinMachine(ctx, ts.Client(), ts.URL, code, "test")
}

func machinesListed(t *testing.T, srv *Server, cookie *http.Cookie) map[string]machineView {
	t.Helper()
	rec := doJSON(t, srv, cookie, http.MethodGet, "/api/v1/machines", "")
	var out struct {
		Machines []machineView `json:"machines"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
		t.Fatalf("listing machines: %d %s", rec.Code, rec.Body)
	}
	by := map[string]machineView{}
	for _, m := range out.Machines {
		by[m.Name] = m
	}
	return by
}

// A machine pairs on an instance with relays off and no secret key (#411),
// which could pair nothing before: once, with the private half of its key
// staying where it was made. It is given no job, and no certificate.
func TestAMachinePairsWithRelaysOffAndNoSecretKey(t *testing.T) {
	srv, admin, _ := setupTestServer(t)
	if srv.relays != nil || srv.sealer.HasKey() {
		t.Fatal("this server has relays on, or a secret key: the test is of one with neither")
	}
	cookie := sessionCookie(t, srv, admin.ID)
	log := &bodyLog{}
	ts := httptest.NewServer(log.wrap(srv.Handler()))
	defer ts.Close()
	srv.cfg.Server.BaseURL = ts.URL

	code, id := addMachine(t, srv, cookie, "wood-shop", false)
	p, err := joinMachine(ts, code)
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "wood-shop" || !strings.HasPrefix(p.Credential, relay.CredentialPrefix) || p.HasCertificate() || p.Jobs == nil || p.Jobs.Relay || p.Main != ts.URL {
		t.Fatalf("the pairing: name %q, credential %.6s…, certificate %v, jobs %+v", p.Name, p.Credential, p.HasCertificate(), p.Jobs)
	}
	if !relay.ValidIdentityKey(p.IdentityPublic) || len(p.IdentityPrivate) == 0 {
		t.Fatal("the machine made no identity key")
	}
	if log.holds(p.IdentityPrivate) {
		t.Error("the private half of the machine's key was sent to the main node")
	}
	// What the main node keeps of the credential is its hash.
	if m, err := srv.store.MachineByCredential(store.RelayCodeKey(p.Credential)); err != nil || m.ID != id {
		t.Errorf("by its credential: %+v %v", m, err)
	}
	if m := machinesListed(t, srv, cookie)["wood-shop"]; !m.Paired || m.SeenAt == nil || m.Version != "test" || m.Jobs.Relay || m.Online {
		t.Errorf("listed: %+v", m)
	}
	// Once; and a code nobody was given, alike.
	for _, c := range []string{code, "AAAA-BBBB-CCCC-DDDD"} {
		if _, err := joinMachine(ts, c); err == nil || !strings.Contains(err.Error(), "This code is not valid, or was used already") {
			t.Errorf("joining with %s: %v", c, err)
		}
	}
	// An expired code says where to make a new one: under Machines.
	late, lateID := addMachine(t, srv, cookie, "late", false)
	if _, err := srv.store.Exec("UPDATE machines SET code_expires_at = ? WHERE id = ?", time.Now().Add(-time.Minute).UTC(), lateID); err != nil {
		t.Fatal(err)
	}
	if _, err := joinMachine(ts, late); err == nil || !strings.Contains(err.Error(), "This code has expired: make a new one under Admin › Machines") {
		t.Errorf("an expired code: %v", err)
	}
	// A key that is none is refused before the code is used.
	fresh, _ := addMachine(t, srv, cookie, "fresh", false)
	rec := doJSON(t, srv, nil, http.MethodPost, "/api/v1/machines/join", `{"code":"`+fresh+`","identity_key":"bm9wZQ==","protocol":1}`)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "ML-DSA-65") {
		t.Errorf("a key that is none: %d %s", rec.Code, rec.Body)
	}
	if _, err := joinMachine(ts, fresh); err != nil {
		t.Errorf("the code, after the refusal: %v", err)
	}

	// The relay job needs the key that seals the mesh root, as adding a
	// relay does, and is refused here; the machine stays as it is.
	rec = doJSON(t, srv, cookie, http.MethodPut, "/api/v1/machines/"+id+"/jobs", `{"relay":true}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "secret_key") {
		t.Errorf("the relay job, with no secret key: %d %s", rec.Code, rec.Body)
	}
	rec = doJSON(t, srv, cookie, http.MethodPost, "/api/v1/machines", `{"name":"press","jobs":{"relay":true}}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "secret_key") {
		t.Errorf("a machine added with the relay job, with no secret key: %d %s", rec.Code, rec.Body)
	}
	if m := machinesListed(t, srv, cookie); m["wood-shop"].Jobs.Relay || m["press"].ID != "" {
		t.Errorf("after the refusals: %+v", m)
	}
}

// Machines are an admin's to manage: listing, adding, giving codes and
// jobs and revoking each need settings.manage; and each says what is
// wrong with what it was asked.
func TestMachinesAreManagedWithSettingsManage(t *testing.T) {
	srv, admin, _ := setupTestServer(t)
	cookie := sessionCookie(t, srv, admin.ID)
	_, id := addMachine(t, srv, cookie, "wood-shop", false)
	reader := userWithPermissions(t, srv, "reader@example.com", "assets.read")
	for _, c := range [][2]string{
		{http.MethodGet, "/api/v1/machines"},
		{http.MethodPost, "/api/v1/machines"},
		{http.MethodPost, "/api/v1/machines/" + id + "/code"},
		{http.MethodPut, "/api/v1/machines/" + id + "/jobs"},
		{http.MethodDelete, "/api/v1/machines/" + id},
	} {
		if rec := doJSON(t, srv, reader, c[0], c[1], `{"name":"x"}`); rec.Code != http.StatusForbidden {
			t.Errorf("%s %s without settings.manage: %d", c[0], c[1], rec.Code)
		}
		if rec := doJSON(t, srv, nil, c[0], c[1], `{"name":"x"}`); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s signed out: %d", c[0], c[1], rec.Code)
		}
	}
	for body, why := range map[string]string{
		`{"name":"Wood Shop"}`: "A machine's name is lowercase letters, digits and hyphens",
		`{"name":"main"}`:      "and not main",
		`{"name":"wood-shop"}`: "A machine named wood-shop already exists",
	} {
		rec := doJSON(t, srv, cookie, http.MethodPost, "/api/v1/machines", body)
		if rec.Code/100 != 4 || !strings.Contains(rec.Body.String(), why) {
			t.Errorf("%s: %d %s, want %q", body, rec.Code, rec.Body, why)
		}
	}
	for _, c := range [][3]string{
		{http.MethodPost, "/api/v1/machines/nope/code", ""},
		{http.MethodPut, "/api/v1/machines/nope/jobs", `{"relay":false}`},
		{http.MethodDelete, "/api/v1/machines/nope", ""},
	} {
		if rec := doJSON(t, srv, cookie, c[0], c[1], c[2]); rec.Code != http.StatusNotFound {
			t.Errorf("%s %s: %d %s", c[0], c[1], rec.Code, rec.Body)
		}
	}
	// A new code works, and the one before it no longer does.
	first, id2 := addMachine(t, srv, cookie, "press", false)
	rec := doJSON(t, srv, cookie, http.MethodPost, "/api/v1/machines/"+id2+"/code", "")
	var again struct{ Code, Command string }
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &again) != nil || again.Code == "" || again.Code == first || !strings.HasPrefix(again.Command, "bam join ") {
		t.Fatalf("a new code: %d %s", rec.Code, rec.Body)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	if _, err := joinMachine(ts, first); err == nil {
		t.Error("the code a new one replaced still pairs")
	}
	if _, err := joinMachine(ts, again.Code); err != nil {
		t.Errorf("the new code: %v", err)
	}
	// Jobs left out are left as they are.
	if rec := doJSON(t, srv, cookie, http.MethodPut, "/api/v1/machines/"+id2+"/jobs", `{}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"jobs":{"relay":false}`) {
		t.Errorf("no jobs named: %d %s", rec.Code, rec.Body)
	}
}

// A machine given the relay job as it is added pairs once, with bam join,
// and is a relay with that one pairing: it holds its certificate, links,
// and is listed as one.
func TestAMachineGivenTheRelayJobLinksWithOneJoin(t *testing.T) {
	e := pairingServer(t)
	code, id := addMachine(t, e.srv, e.cookie, "press", true)
	p, err := joinMachine(e.ts, code)
	if err != nil {
		t.Fatal(err)
	}
	if !p.HasCertificate() || p.Jobs == nil || !p.Jobs.Relay || !p.WebSocket || p.BoneMesh == "" || p.ExpiresAt.Before(time.Now().Add(6*24*time.Hour)) {
		t.Fatalf("the pairing: certificate %v, jobs %+v, websocket %v, bonemesh %q, until %s", p.HasCertificate(), p.Jobs, p.WebSocket, p.BoneMesh, p.ExpiresAt)
	}
	if e.log.holds(p.IdentityPrivate) {
		t.Error("the private half of the machine's key was sent to the main node")
	}
	e.link(t, p, true, false)
	waitUntil(t, "the machine to link as a relay", func() bool {
		r, err := e.srv.store.GetRelay(id)
		return err == nil && r.Online
	})
	if m := machinesListed(t, e.srv, e.cookie)["press"]; !m.Online || !m.Jobs.Relay || !m.Paired {
		t.Errorf("listed among the machines: %+v", m)
	}
	// And among the relays, as one added there is.
	rec := doJSON(t, e.srv, e.cookie, http.MethodGet, "/api/v1/relays", "")
	if !strings.Contains(rec.Body.String(), `"name":"press"`) {
		t.Errorf("the relays: %s", rec.Body)
	}
}

// A machine paired without the relay job asks for its certificate once it
// is given the job, with the pairing it has: it does not pair again. The
// job taken away, it is a relay no longer, at once, and is paired still.
func TestTheRelayJobIsGivenToAPairedMachineAndTakenAway(t *testing.T) {
	e := pairingServer(t)
	code, id := addMachine(t, e.srv, e.cookie, "wood-shop", false)
	p, err := joinMachine(e.ts, code)
	if err != nil {
		t.Fatal(err)
	}
	if p.HasCertificate() {
		t.Fatal("a machine with no job was issued a certificate")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// With no job there is nothing to renew, and it is told why.
	if err := p.Renew(ctx, e.ts.Client(), "test"); err == nil || !strings.Contains(err.Error(), "(403)") || !strings.Contains(err.Error(), "has not been given the relay job") {
		t.Fatalf("renewing with no job: %v", err)
	}
	// Nor does its credential link the bus.
	if _, err := (relayTrust{e.srv}).Credential(p.Credential); !errors.Is(err, relay.ErrUntrusted) {
		t.Fatalf("its credential on the bus, with no job: %v", err)
	}

	if rec := doJSON(t, e.srv, e.cookie, http.MethodPut, "/api/v1/machines/"+id+"/jobs", `{"relay":true}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"relay":true`) {
		t.Fatalf("giving the job: %d %s", rec.Code, rec.Body)
	}
	credential := p.Credential
	if err := p.Renew(ctx, e.ts.Client(), "test"); err != nil {
		t.Fatalf("asking for its certificate: %v", err)
	}
	if !p.HasCertificate() || p.Credential != credential || !p.WebSocket {
		t.Fatalf("after asking: certificate %v, the same credential %v, websocket %v", p.HasCertificate(), p.Credential == credential, p.WebSocket)
	}
	_, stop := e.link(t, p, true, false)
	waitUntil(t, "the machine to link as a relay", func() bool {
		r, err := e.srv.store.GetRelay(id)
		return err == nil && r.Online
	})

	if rec := doJSON(t, e.srv, e.cookie, http.MethodPut, "/api/v1/machines/"+id+"/jobs", `{"relay":false}`); rec.Code != http.StatusOK {
		t.Fatalf("taking the job away: %d %s", rec.Code, rec.Body)
	}
	if _, err := (relayTrust{e.srv}).Credential(p.Credential); !errors.Is(err, relay.ErrUntrusted) {
		t.Errorf("its credential on the bus, the job taken away: %v", err)
	}
	if _, err := (relayTrust{e.srv}).IdentityKey("wood-shop"); !errors.Is(err, relay.ErrUntrusted) {
		t.Errorf("its key on the mesh, the job taken away: %v", err)
	}
	if err := p.Renew(ctx, e.ts.Client(), "test"); err == nil || !strings.Contains(err.Error(), "has not been given the relay job") {
		t.Errorf("renewing, the job taken away: %v", err)
	}
	stop()
	if m := machinesListed(t, e.srv, e.cookie)["wood-shop"]; !m.Paired || m.Jobs.Relay || m.Online {
		t.Errorf("listed after: %+v, want it paired, with no job", m)
	}
	rec := doJSON(t, e.srv, e.cookie, http.MethodGet, "/api/v1/relays", "")
	if strings.Contains(rec.Body.String(), `"name":"wood-shop"`) {
		t.Errorf("it is still among the relays: %s", rec.Body)
	}
}

// bam relay join, as a relay from before machines runs it, pairs a machine
// given the relay job, and refuses the code of one that was not, leaving
// the code to be used with bam join.
func TestARelaysJoinTakesOnlyTheCodeOfAMachineWithTheRelayJob(t *testing.T) {
	e := pairingServer(t)
	kiosk, _ := addMachine(t, e.srv, e.cookie, "wood-shop", false)
	if _, err := e.join(kiosk); err == nil || !strings.Contains(err.Error(), "(403)") || !strings.Contains(err.Error(), "was not given the relay job") {
		t.Fatalf("a relay's join with a machine's code: %v", err)
	}
	if p, err := joinMachine(e.ts, kiosk); err != nil || p.HasCertificate() {
		t.Fatalf("the same code, with bam join: %+v %v", p, err)
	}
	press, id := addMachine(t, e.srv, e.cookie, "press", true)
	p, err := e.join(press)
	if err != nil || p.Name != "press" || !p.HasCertificate() {
		t.Fatalf("a relay's join with the code of a machine that holds the job: %+v %v", p, err)
	}
	// And one added under Relays pairs with bam join, to the same end.
	code, _ := e.add(t, "front-desk")
	if p, err := joinMachine(e.ts, code); err != nil || !p.HasCertificate() || !p.Jobs.Relay {
		t.Fatalf("bam join with a relay's code: %+v %v", p, err)
	}
	if m := machinesListed(t, e.srv, e.cookie); !m["press"].Paired || m["press"].ID != id || !m["front-desk"].Jobs.Relay || m["wood-shop"].Jobs.Relay {
		t.Errorf("the machines: %+v", m)
	}
}

// Revoking a machine ends what it holds at once: its credential renews
// nothing and links nothing, and one with no certificate outstanding is
// gone from the list, its name free.
func TestRevokingAMachineEndsItAtOnce(t *testing.T) {
	e := pairingServer(t)
	code, id := addMachine(t, e.srv, e.cookie, "wood-shop", false)
	kiosk, err := joinMachine(e.ts, code)
	if err != nil {
		t.Fatal(err)
	}
	code, pressID := addMachine(t, e.srv, e.cookie, "press", true)
	press, err := joinMachine(e.ts, code)
	if err != nil {
		t.Fatal(err)
	}
	e.link(t, press, true, false)
	waitUntil(t, "the relay to link", func() bool {
		r, err := e.srv.store.GetRelay(pressID)
		return err == nil && r.Online
	})
	for _, mid := range []string{id, pressID} {
		if rec := doJSON(t, e.srv, e.cookie, http.MethodDelete, "/api/v1/machines/"+mid, ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"revoked_at"`) {
			t.Fatalf("revoking: %d %s", rec.Code, rec.Body)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for name, p := range map[string]*relay.Pairing{"the machine with no job": kiosk, "the relay": press} {
		if err := p.Renew(ctx, e.ts.Client(), "test"); err == nil || !strings.Contains(err.Error(), "(401)") {
			t.Errorf("%s, renewing after it was revoked: %v", name, err)
		}
		if _, err := (relayTrust{e.srv}).Credential(p.Credential); !errors.Is(err, relay.ErrUntrusted) {
			t.Errorf("%s, its credential on the bus: %v", name, err)
		}
	}
	listed := machinesListed(t, e.srv, e.cookie)
	if _, there := listed["wood-shop"]; there {
		t.Error("the machine with nothing outstanding is still listed")
	}
	if m := listed["press"]; m.RevokedAt == nil || m.HeldUntil == nil || m.Online {
		t.Errorf("the relay, revoked: %+v, want it held until its certificate expires", m)
	}
	if rec := doJSON(t, e.srv, e.cookie, http.MethodPost, "/api/v1/machines", `{"name":"press"}`); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "A revoked machine holds the name press until its certificate expires") {
		t.Errorf("its name, before its certificate expires: %d %s", rec.Code, rec.Body)
	}
	addMachine(t, e.srv, e.cookie, "wood-shop", false)
}

// Over MCP an assistant holding settings.manage adds a machine, reads the
// code that pairs it, gives and takes a job, and revokes it; one without
// is offered none of those tools.
func TestMCPManagesMachines(t *testing.T) {
	srv, admin, _ := setupTestServer(t)
	cs := mcpSession(t, srv, tokenWith(t, srv, admin.ID, "Admin's", rbac.PermSettingsManage))
	var added struct {
		Machine machineView `json:"machine"`
		Code    string      `json:"code"`
		Command string      `json:"command"`
	}
	res := callTool(t, cs, "add_machine", map[string]any{"name": "wood-shop"})
	structured(t, res, &added)
	if added.Machine.Name != "wood-shop" || added.Code == "" || !strings.HasPrefix(added.Command, "bam join ") || !strings.Contains(toolText(res), `Added "wood-shop"; it pairs with code `+added.Code) {
		t.Fatalf("added: %+v, %s", added, toolText(res))
	}
	var listed struct {
		Machines []machineView `json:"machines"`
	}
	res = callTool(t, cs, "list_machines", map[string]any{})
	structured(t, res, &listed)
	if len(listed.Machines) != 1 || listed.Machines[0].ID != added.Machine.ID || !strings.Contains(toolText(res), "1 machines.") {
		t.Fatalf("listed: %+v, %s", listed, toolText(res))
	}
	var again struct{ Code string }
	structured(t, callTool(t, cs, "new_machine_code", map[string]any{"id": added.Machine.ID}), &again)
	if again.Code == "" || again.Code == added.Code {
		t.Errorf("a new code: %q, after %q", again.Code, added.Code)
	}
	// This server has no secret key: the relay job is refused, in the
	// endpoint's words, and a job not named changes nothing.
	if msg := toolError(t, cs, "set_machine_jobs", map[string]any{"id": added.Machine.ID, "relay": true}); !strings.Contains(msg, "secret_key") {
		t.Errorf("the relay job with no secret key: %s", msg)
	}
	var changed struct {
		Machine machineView `json:"machine"`
	}
	structured(t, callTool(t, cs, "set_machine_jobs", map[string]any{"id": added.Machine.ID, "relay": false}), &changed)
	if changed.Machine.Jobs.Relay {
		t.Errorf("after taking away a job it did not hold: %+v", changed.Machine)
	}
	if msg := toolError(t, cs, "revoke_machine", map[string]any{"id": "nope"}); !strings.Contains(msg, "not found") {
		t.Errorf("revoking no machine: %s", msg)
	}
	if res := callTool(t, cs, "revoke_machine", map[string]any{"id": added.Machine.ID}); !strings.Contains(toolText(res), `Revoked "wood-shop"`) {
		t.Errorf("revoked: %s", toolText(res))
	}
	structured(t, callTool(t, cs, "list_machines", map[string]any{}), &listed)
	if len(listed.Machines) != 0 {
		t.Errorf("after revoking one that never paired: %+v", listed.Machines)
	}

	// Without settings.manage, none of them is offered.
	reader := mcpSession(t, srv, tokenWith(t, srv, admin.ID, "Reader's", rbac.PermAssetsRead))
	tools, err := reader.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		if strings.Contains(tool.Name, "machine") {
			t.Errorf("a token without settings.manage is offered %s", tool.Name)
		}
	}
	if len(tools.Tools) == 0 {
		t.Error("the reader is offered no tools at all: the check above read nothing")
	}
}
