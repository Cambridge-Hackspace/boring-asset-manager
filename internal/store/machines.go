package store

import (
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
	"github.com/google/uuid"
)

// Machines (#411, docs/machines.md): a machine pairs once, with a one-time
// code, and is then given jobs. Relaying is one (relay_pairing.go, which
// reads the machines that hold it); pairing itself needs neither a relay
// transport nor the mesh.

// Errors pairing a machine ends with. A code's are the relay's own, since
// a code is one thing whichever way it is used.
var (
	ErrMachineNotFound = errors.New("machine not found")
	// ErrMachineRevoked is a machine that was revoked, for a new code or
	// a job.
	ErrMachineRevoked = errors.New("this machine was revoked: add it again once its name is free")
	// ErrMachineNotRelay is a code used to pair a relay that is a
	// machine's without the relay job.
	ErrMachineNotRelay = errors.New("this code pairs a machine that was not given the relay job: pair it with bam join, or give it the job under Admin › Machines first")
)

const machineColumns = "id, name, code_expires_at, identity_key IS NOT NULL, paired_at, revoked_at, version, address, seen_at, relay_job, cert_expires_at, created_at"

func scanMachine(row interface{ Scan(...any) error }) (*models.Machine, error) {
	var m models.Machine
	var codeExpires, paired, revoked, seen, certExpires sql.NullTime
	if err := row.Scan(&m.ID, &m.Name, &codeExpires, &m.Paired, &paired, &revoked, &m.Version, &m.Address, &seen, &m.Jobs.Relay, &certExpires, &m.CreatedAt); err != nil {
		return nil, err
	}
	at := func(t sql.NullTime) *time.Time {
		if !t.Valid {
			return nil
		}
		v := t.Time.UTC()
		return &v
	}
	m.CodeExpiresAt, m.PairedAt, m.RevokedAt, m.SeenAt, m.HeldUntil = at(codeExpires), at(paired), at(revoked), at(seen), nil
	// A revoked machine holds its name until the last certificate it was
	// issued as a relay has expired.
	if m.RevokedAt != nil {
		m.HeldUntil = at(certExpires)
	}
	return &m, nil
}

// ListMachines lists the machines, by name, revoked ones until their
// names are free.
func (s *Store) ListMachines() ([]models.Machine, error) {
	if err := s.sweepRevokedRelays(time.Now()); err != nil {
		return nil, err
	}
	rows, err := s.Query("SELECT " + machineColumns + " FROM machines ORDER BY name")
	if err != nil {
		return nil, fmt.Errorf("listing machines: %w", err)
	}
	defer rows.Close()
	out := []models.Machine{}
	for rows.Next() {
		m, err := scanMachine(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	kiosks, err := s.kioskTokens()
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Jobs.Kiosk = kiosks[out[i].ID]
	}
	return out, nil
}

// withKiosk reads a machine's kiosk job onto it.
func (s *Store) withKiosk(m *models.Machine, err error) (*models.Machine, error) {
	if err != nil {
		return nil, err
	}
	kiosks, err := s.kioskTokens()
	if err != nil {
		return nil, err
	}
	m.Jobs.Kiosk = kiosks[m.ID]
	return m, nil
}

// GetMachine reads a machine by its ID.
func (s *Store) GetMachine(id string) (*models.Machine, error) {
	m, err := scanMachine(s.QueryRow("SELECT "+machineColumns+" FROM machines WHERE id = ?", id))
	if err == sql.ErrNoRows {
		return nil, ErrMachineNotFound
	}
	return s.withKiosk(m, err)
}

// machineByName reads a machine by its name, revoked ones included.
func (s *Store) machineByName(name string) (*models.Machine, error) {
	m, err := scanMachine(s.QueryRow("SELECT "+machineColumns+" FROM machines WHERE name = ?", name))
	if err == sql.ErrNoRows {
		return nil, ErrMachineNotFound
	}
	return m, err
}

// CreateMachine adds a machine waiting to pair with a code, kept as
// codeHash until expires, with the relay job or without. A name is one
// machine's, whatever its jobs. The caller checks the name is one a
// machine may have.
func (s *Store) CreateMachine(name, codeHash string, expires time.Time, relayJob bool) (*models.Machine, error) {
	now := time.Now()
	if err := s.sweepRevokedRelays(now); err != nil {
		return nil, err
	}
	if m, err := s.machineByName(name); err == nil {
		taken := &RelayNameTakenError{Name: name}
		if m.RevokedAt != nil {
			taken.Until = m.HeldUntil
		}
		return nil, taken
	} else if !errors.Is(err, ErrMachineNotFound) {
		return nil, err
	}
	id := uuid.NewString()
	_, err := s.Exec("INSERT INTO machines (id, name, code_hash, code_expires_at, relay_job, created_at) VALUES (?, ?, ?, ?, ?, ?)",
		id, name, codeHash, dbTime(expires), relayJob, dbTime(now))
	if err != nil && isUniqueViolation(err) {
		return nil, &RelayNameTakenError{Name: name}
	}
	if err != nil {
		return nil, fmt.Errorf("adding a machine: %w", err)
	}
	return s.GetMachine(id)
}

// SetMachineCode gives a machine a new code to pair with, as to pair it
// again after its disk was replaced. What it holds works until the new
// code is used.
func (s *Store) SetMachineCode(id, codeHash string, expires time.Time) (*models.Machine, error) {
	m, err := s.GetMachine(id)
	if err != nil {
		return nil, err
	}
	if m.RevokedAt != nil {
		return nil, ErrMachineRevoked
	}
	if _, err := s.Exec("UPDATE machines SET code_hash = ?, code_expires_at = ? WHERE id = ?", codeHash, dbTime(expires), id); err != nil {
		return nil, fmt.Errorf("giving a machine a code: %w", err)
	}
	return s.GetMachine(id)
}

// MachineJoin is what pairing keeps of a machine that used its code.
type MachineJoin struct {
	CodeHash       string
	IdentityKey    []byte
	CredentialHash string
	Version        string
	Address        string
}

// JoinMachine pairs the machine waiting with a code: once, and before the
// code expires. The code is used up, and the machine's identity key and
// credential replace any it had. It is issued no certificate: one who
// holds the relay job asks for its own, by renewing.
func (s *Store) JoinMachine(j MachineJoin) (*models.Machine, error) {
	var id string
	var expires sql.NullTime
	err := s.QueryRow("SELECT id, code_expires_at FROM machines WHERE code_hash = ? AND revoked_at IS NULL", j.CodeHash).Scan(&id, &expires)
	if err == sql.ErrNoRows {
		return nil, ErrRelayCodeInvalid
	}
	if err != nil {
		return nil, fmt.Errorf("finding the machine for a code: %w", err)
	}
	now := time.Now()
	if !expires.Valid || !expires.Time.After(now) {
		return nil, ErrRelayCodeExpired
	}
	// Used once: the update takes the code only while it is there. A
	// certificate it held, from a pairing before this one, was for
	// another key: it is forgotten with it.
	res, err := s.Exec("UPDATE machines SET code_hash = NULL, code_expires_at = NULL, identity_key = ?, credential_hash = ?, cert_expires_at = NULL, paired_at = ?, version = ?, address = ?, seen_at = ? WHERE id = ? AND code_hash = ?",
		base64.StdEncoding.EncodeToString(j.IdentityKey), j.CredentialHash, dbTime(now), truncateText(j.Version, 64), truncateText(j.Address, 64), dbTime(now), id, j.CodeHash)
	if err != nil {
		return nil, fmt.Errorf("pairing a machine: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return nil, ErrRelayCodeInvalid
	}
	return s.GetMachine(id)
}

// MachineByCredential is the paired machine holding a credential, by its
// SHA-256, whatever its jobs, or ErrMachineNotFound: one never paired,
// revoked, or paired again since.
func (s *Store) MachineByCredential(credentialHash string) (*models.Machine, error) {
	m, err := scanMachine(s.QueryRow("SELECT "+machineColumns+" FROM machines WHERE credential_hash = ? AND revoked_at IS NULL AND identity_key IS NOT NULL", credentialHash))
	if err == sql.ErrNoRows {
		return nil, ErrMachineNotFound
	}
	return s.withKiosk(m, err)
}

// SetMachineRelayJob gives a machine the relay job, or takes it away.
// Taken away, the machine is a relay no longer: it is offline, its
// allowlist is forgotten, and it can renew no certificate; the one it
// holds is refused at once, as RelayIdentityKey no longer knows it.
// It reports whether anything changed.
func (s *Store) SetMachineRelayJob(id string, on bool) (*models.Machine, bool, error) {
	m, err := s.GetMachine(id)
	if err != nil {
		return nil, false, err
	}
	if m.RevokedAt != nil {
		return nil, false, ErrMachineRevoked
	}
	if m.Jobs.Relay == on {
		return m, false, nil
	}
	now := dbTime(time.Now())
	if on {
		_, err = s.Exec("UPDATE machines SET relay_job = ?, online = ?, status_at = ? WHERE id = ?", true, false, now, id)
	} else {
		_, err = s.Exec("UPDATE machines SET relay_job = ?, online = ?, status_at = ?, cert_expires_at = NULL, allowlist = NULL WHERE id = ?", false, false, now, id)
	}
	if err != nil {
		return nil, false, fmt.Errorf("changing a machine's jobs: %w", err)
	}
	m, err = s.GetMachine(id)
	return m, true, err
}

// RevokeMachine revokes a machine, ending every job it has. One that
// never paired is removed. A paired one loses its credential and code at
// once; where it was issued a certificate as a relay it stays, refusing
// its key and keeping its name, until that certificate expires, and
// otherwise it is forgotten.
func (s *Store) RevokeMachine(id string) (*models.Machine, error) {
	m, err := s.GetMachine(id)
	if err != nil {
		return nil, err
	}
	// Every job ends: the kiosk job's token is revoked, whatever becomes
	// of the machine's own row.
	if _, err := s.endKioskJob(id); err != nil {
		return nil, err
	}
	if !m.Paired {
		if _, err := s.Exec("DELETE FROM machines WHERE id = ?", id); err != nil {
			return nil, fmt.Errorf("removing a machine: %w", err)
		}
		return m, nil
	}
	now := time.Now()
	// Revoked and read back in one transaction: a sweep of revoked
	// machines (listing relays sweeps, as the server does whenever one
	// links) may otherwise forget it in between, and a revoke that worked
	// would answer that the machine was not found.
	err = s.withTx(func(tx *sql.Tx) error {
		if m.RevokedAt == nil {
			if _, err := s.TxExec(tx, "UPDATE machines SET revoked_at = ?, credential_hash = NULL, code_hash = NULL, code_expires_at = NULL, online = ?, status_at = ? WHERE id = ?", dbTime(now), false, dbTime(now), id); err != nil {
				return fmt.Errorf("revoking a machine: %w", err)
			}
		}
		got, err := scanMachine(s.TxQueryRow(tx, "SELECT "+machineColumns+" FROM machines WHERE id = ?", id))
		if err == sql.ErrNoRows {
			return ErrMachineNotFound
		}
		if err != nil {
			return err
		}
		m = got
		return nil
	})
	if err != nil {
		return nil, err
	}
	if m, err = s.withKiosk(m, nil); err != nil {
		return nil, err
	}
	// With no certificate outstanding nothing it holds works: it is
	// forgotten now, and its name is free.
	if err := s.sweepRevokedRelays(now); err != nil {
		return nil, err
	}
	return m, nil
}

// TouchMachine records that a machine presented its credential now.
func (s *Store) TouchMachine(id string) error {
	if _, err := s.Exec("UPDATE machines SET seen_at = ? WHERE id = ?", dbTime(time.Now()), id); err != nil {
		return fmt.Errorf("recording a machine was heard from: %w", err)
	}
	return nil
}
