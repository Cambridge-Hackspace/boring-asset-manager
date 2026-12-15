package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/rbac"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/relay"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/store"
)

// Machines (#411, docs/machines.md): a machine pairs once, with a code that
// works once, for an hour, and is then given jobs, each apart from the
// others and from pairing. Relaying is one (relays.go).
//
// Pairing needs neither a relay transport nor the mesh: a machine makes
// its own identity key, sends the public half with its code, and is given
// a credential, of which only the SHA-256 is kept here. A machine that
// holds the relay job is issued its certificate too, where this server
// can issue one, and otherwise asks for it as it renews.

// machineView is a machine as the API shows it.
type machineView struct {
	models.Machine
	// Online says whether it is linked to this BAM! as a relay now.
	Online bool `json:"online"`
}

func (s *Server) machineView(m models.Machine) machineView {
	v := machineView{Machine: m}
	if m.Jobs.Relay && m.Paired && m.RevokedAt == nil {
		if r, err := s.store.GetRelay(m.ID); err == nil {
			v.Online = r.Online
		}
	}
	return v
}

// handleListMachines lists the machines, and what giving the relay job
// needs: GET /api/v1/machines
func (s *Server) handleListMachines(w http.ResponseWriter, r *http.Request) {
	machines, err := s.store.ListMachines()
	if err != nil {
		writeServerError(w, err, "list machines")
		return
	}
	views := make([]machineView, len(machines))
	for i, m := range machines {
		views[i] = s.machineView(m)
	}
	writeJSON(w, http.StatusOK, map[string]any{"machines": views, "url": s.cfg.Server.BaseURL,
		"relays": s.relays != nil, "secret_key": s.sealer.HasKey()})
}

// machineCode answers with a machine, the code it pairs with, and the
// command that pairs it.
func (s *Server) machineCode(w http.ResponseWriter, status int, m *models.Machine, code string) {
	writeJSON(w, status, map[string]any{"machine": s.machineView(*m), "code": code, "expires_at": m.CodeExpiresAt,
		"command": fmt.Sprintf("bam join %s %s", s.cfg.Server.BaseURL, code)})
}

// mayRelay refuses giving the relay job where no certificate could ever
// be issued for it: without the key that seals the mesh root.
func (s *Server) mayRelay(w http.ResponseWriter) bool {
	if !s.sealer.HasKey() {
		writeJSONError(w, http.StatusConflict, sentence(errNoSecretKey.Error()))
		return false
	}
	return true
}

// handleCreateMachine adds a machine, with the jobs it is given, and a
// code to pair with that works once, for an hour: POST /api/v1/machines
// {name, jobs: {relay}}
func (s *Server) handleCreateMachine(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string             `json:"name"`
		Jobs models.MachineJobs `json:"jobs"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if !relay.ValidRelayName(in.Name) {
		writeJSONError(w, http.StatusBadRequest, "A machine's name is lowercase letters, digits and hyphens, at most 63, starting with a letter or digit, and not main")
		return
	}
	if in.Jobs.Relay && !s.mayRelay(w) {
		return
	}
	code := relay.NewCode()
	m, err := s.store.CreateMachine(in.Name, store.RelayCodeKey(relay.NormalizeCode(code)), time.Now().Add(relayCodeFor), in.Jobs.Relay)
	var taken *store.RelayNameTakenError
	if errors.As(err, &taken) {
		writeJSONError(w, http.StatusConflict, sentence(machineNameTaken(taken)))
		return
	}
	if err != nil {
		writeServerError(w, err, "add the machine")
		return
	}
	s.machineCode(w, http.StatusCreated, m, code)
}

// machineNameTaken says a name is taken, of a machine and not a relay.
func machineNameTaken(e *store.RelayNameTakenError) string {
	if e.Until != nil {
		return fmt.Sprintf("a revoked machine holds the name %s until its certificate expires, %s", e.Name, e.Until.UTC().Format("2 January 2006 15:04 UTC"))
	}
	return "a machine named " + e.Name + " already exists"
}

// handleMachineCode gives a machine a new code, to pair it again: POST
// /api/v1/machines/{id}/code
func (s *Server) handleMachineCode(w http.ResponseWriter, r *http.Request) {
	code := relay.NewCode()
	m, err := s.store.SetMachineCode(r.PathValue("id"), store.RelayCodeKey(relay.NormalizeCode(code)), time.Now().Add(relayCodeFor))
	switch {
	case errors.Is(err, store.ErrMachineNotFound):
		writeJSONError(w, http.StatusNotFound, "Machine not found")
	case errors.Is(err, store.ErrMachineRevoked):
		writeJSONError(w, http.StatusConflict, sentence(err.Error()))
	case err != nil:
		writeServerError(w, err, "give the machine a code")
	default:
		s.machineCode(w, http.StatusOK, m, code)
	}
}

// handleSetMachineJobs gives a machine its jobs, each as given: PUT
// /api/v1/machines/{id}/jobs {relay}. A job left out is left as it is. A
// machine whose relay job is taken away is dropped from the bus at once.
func (s *Server) handleSetMachineJobs(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Relay *bool `json:"relay"`
		// Kiosk gives the kiosk job, with its roles, or, as null or
		// false, takes it away; left out, it is left as it is (#412).
		Kiosk json.RawMessage `json:"kiosk"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	id := r.PathValue("id")
	m, err := s.store.GetMachine(id)
	if errors.Is(err, store.ErrMachineNotFound) {
		writeJSONError(w, http.StatusNotFound, "Machine not found")
		return
	}
	if err != nil {
		writeServerError(w, err, "read the machine")
		return
	}
	if in.Relay != nil {
		if *in.Relay && !m.Jobs.Relay && !s.mayRelay(w) {
			return
		}
		var changed bool
		m, changed, err = s.store.SetMachineRelayJob(id, *in.Relay)
		if errors.Is(err, store.ErrMachineRevoked) {
			writeJSONError(w, http.StatusConflict, sentence(err.Error()))
			return
		}
		if err != nil {
			writeServerError(w, err, "change the machine's jobs")
			return
		}
		if changed && !*in.Relay && s.relays != nil {
			s.relays.Drop(m.Name, "the machine's relay job was taken away")
		}
		if changed {
			s.pokeRelays()
		}
	}
	if len(in.Kiosk) > 0 {
		var ok bool
		if m, ok = s.setKioskJob(w, r, id, in.Kiosk); !ok {
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"machine": s.machineView(*m)})
}

// setKioskJob gives a machine the kiosk job, with the roles given, changes
// the roles of one that holds it, or takes it away (kiosk: null or false).
//
// Giving it makes something that holds roles and acts by itself, as
// making an API token does. So it needs what that needs: users.manage, and
// a person signed in, never a token or an assistant, which could
// otherwise leave itself a way back in (#43). Taking it away needs only
// what managing machines does.
func (s *Server) setKioskJob(w http.ResponseWriter, r *http.Request, id string, raw json.RawMessage) (*models.Machine, bool) {
	var given *struct {
		Roles   []models.RoleAssignment `json:"roles"`
		RoleIDs []string                `json:"role_ids"`
	}
	if t := strings.TrimSpace(string(raw)); t != "null" && t != "false" {
		if err := json.Unmarshal(raw, &given); err != nil || given == nil {
			writeJSONError(w, http.StatusBadRequest, "kiosk is {roles: [{role_id, scope_ids}]}, or null to take the job away")
			return nil, false
		}
	}
	if given == nil {
		before, err := s.store.GetMachine(id)
		if errors.Is(err, store.ErrMachineNotFound) {
			writeJSONError(w, http.StatusNotFound, "Machine not found")
			return nil, false
		}
		if err != nil {
			writeServerError(w, err, "read the machine")
			return nil, false
		}
		m, took, err := s.store.TakeMachineKioskJob(id)
		if err != nil {
			writeServerError(w, err, "take the kiosk job away")
			return nil, false
		}
		if took && before.Jobs.Kiosk != nil {
			// What it had open ends now, here; other servers notice soon.
			s.live.closeToken(before.Jobs.Kiosk.TokenID, "the machine's kiosk job was taken away")
		}
		return m, true
	}
	u := CurrentUser(r.Context())
	if CurrentSession(r.Context()) == nil || u == nil {
		writeJSONError(w, http.StatusForbidden, "Giving a machine the kiosk job needs a person signed in: it holds roles and acts by itself, as an API token does, so it is not an assistant's or a script's to give")
		return nil, false
	}
	if !HasPermission(r.Context(), rbac.PermUsersManage) {
		writeJSONError(w, http.StatusForbidden, "Giving a machine the kiosk job needs users.manage, as making an API token does: the job holds roles")
		return nil, false
	}
	roles := given.Roles
	if roles == nil {
		roles = models.Unrestricted(given.RoleIDs)
	}
	m, err := s.store.SetMachineKioskJob(id, roles, u.ID)
	switch {
	case errors.Is(err, store.ErrMachineNotFound):
		writeJSONError(w, http.StatusNotFound, "Machine not found")
	case errors.Is(err, store.ErrMachineRevoked):
		writeJSONError(w, http.StatusConflict, sentence(err.Error()))
	case errors.Is(err, store.ErrKioskNeedsRoles), errors.Is(err, store.ErrRoleNotFound), errors.Is(err, store.ErrScopeNotFound), errors.Is(err, store.ErrInvalidAssignment):
		writeJSONError(w, http.StatusBadRequest, sentence(err.Error()))
	case err != nil:
		writeServerError(w, err, "give the kiosk job")
	default:
		return m, true
	}
	return nil, false
}

// handleRevokeMachine revokes a machine, ending every job it has: DELETE
// /api/v1/machines/{id}. Its credential stops working at once. As a
// relay, its connections close and its certificate is refused until it
// expires, as a revoked relay's is. One that never paired is removed.
func (s *Server) handleRevokeMachine(w http.ResponseWriter, r *http.Request) {
	// Its kiosk job, as it was before: revoking ends it.
	var kiosk *models.KioskJob
	if before, err := s.store.GetMachine(r.PathValue("id")); err == nil {
		kiosk = before.Jobs.Kiosk
	}
	m, err := s.store.RevokeMachine(r.PathValue("id"))
	if errors.Is(err, store.ErrMachineNotFound) {
		writeJSONError(w, http.StatusNotFound, "Machine not found")
		return
	}
	if err != nil {
		writeServerError(w, err, "revoke the machine")
		return
	}
	if s.relays != nil && m.Jobs.Relay {
		s.relays.Drop(m.Name, "the machine was revoked")
	}
	if kiosk != nil {
		s.live.closeToken(kiosk.TokenID, "the machine was revoked")
	}
	writeJSON(w, http.StatusOK, map[string]any{"machine": s.machineView(*m)})
}

// handleJoinMachine pairs a machine with its code: POST
// /api/v1/machines/join {code, identity_key, version, protocol}. It sends
// only the public half of the identity key it made, and is given its
// name and credential. It needs neither a relay transport nor the mesh.
//
// A machine holding the relay job is issued its certificate with them,
// where this server can issue one; where it cannot, the machine is
// paired all the same, and asks for its certificate as it renews.
func (s *Server) handleJoinMachine(w http.ResponseWriter, r *http.Request) {
	var in relay.JoinRequest
	if !decodeJSON(w, r, &in) {
		return
	}
	if !relay.ValidIdentityKey(in.IdentityKey) {
		writeJSONError(w, http.StatusBadRequest, "identity_key must be the public half of an ML-DSA-65 key, as base64")
		return
	}
	credential := relay.NewCredential()
	m, err := s.store.JoinMachine(store.MachineJoin{CodeHash: store.RelayCodeKey(relay.NormalizeCode(in.Code)), IdentityKey: in.IdentityKey,
		CredentialHash: store.RelayCodeKey(credential), Version: in.Version, Address: ClientAddress(r)})
	if errors.Is(err, store.ErrRelayCodeInvalid) || errors.Is(err, store.ErrRelayCodeExpired) {
		writeJSONError(w, http.StatusForbidden, sentence(strings.Replace(err.Error(), "Admin › Relays", "Admin › Machines", 1)))
		return
	}
	if err != nil {
		writeServerError(w, err, "pair the machine")
		return
	}
	out := relay.Issued{Name: m.Name}
	if m.Jobs.Relay {
		// Paired again, as on a new disk, it is no longer the one linked.
		if s.relays != nil {
			s.relays.Drop(m.Name, "the machine was paired again")
		}
		if issued, ok := s.issueRelay(m.ID, m.Name, in.IdentityKey, in.Protocol, in.Version, r); ok {
			out = issued
		}
	}
	out.Credential = credential
	out.Jobs = &relay.Jobs{Relay: m.Jobs.Relay}
	writeJSON(w, http.StatusOK, out)
}

// issueRelay issues a machine holding the relay job its certificate as
// it pairs, where this server can: with a transport on, the mesh root
// sealed, and a protocol it takes. Where it cannot the machine is left
// paired without one, to ask as it renews, and the reason is logged.
func (s *Server) issueRelay(id, name string, identity []byte, protocol int, version string, r *http.Request) (relay.Issued, bool) {
	if s.relays == nil || protocol < relay.MinVersion {
		return relay.Issued{}, false
	}
	mesh, err := s.relayMesh()
	if err != nil {
		log.Printf("Machine %s paired with no certificate for its relay job: %v", name, err)
		return relay.Issued{}, false
	}
	until := time.Now().Add(relayCertFor)
	out, err := s.issued(mesh, name, identity, until)
	if err == nil {
		err = s.store.RenewRelay(id, until, version, ClientAddress(r))
	}
	if err != nil {
		log.Printf("Machine %s paired with no certificate for its relay job: %v", name, err)
		return relay.Issued{}, false
	}
	return out, true
}
