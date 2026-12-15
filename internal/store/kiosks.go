package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
	"github.com/google/uuid"
)

// The kiosk job (#412, docs/machines.md#the-kiosk-job): a paired machine
// that runs flows as itself, with the roles the job is given.
//
// To everything that asks who acted, a kiosk is an API token holding
// roles: the job is a row of api_tokens, of the machine's name, with
// machine_id set. So what a kiosk may do is decided exactly as a token's
// is, and what it does is attributed, joined and named wherever a token's
// is, with no second way to hold roles or to be an actor. The token has no
// secret: its hash is of nothing anyone holds, and it is reached only
// through the machine, which presents its own credential.

// Errors of the kiosk job.
var (
	// ErrMachineToken is a machine's kiosk job, asked for as a token to
	// revoke: it ends with the job, or the machine.
	ErrMachineToken = errors.New("this token is a machine's kiosk job: take the job away, or revoke the machine, under Admin › Machines")
	// ErrKioskNeedsRoles is a kiosk job given no role: it could do nothing.
	ErrKioskNeedsRoles = errors.New("a kiosk needs at least one role, which decides what it may do")
)

// kioskTokens reads the kiosk job of each machine that holds one, by the
// machine's ID: its token, with its roles.
func (s *Store) kioskTokens() (map[string]*models.KioskJob, error) {
	rows, err := s.Query("SELECT id, machine_id, last_used_at FROM api_tokens WHERE machine_id IS NOT NULL AND revoked_at IS NULL")
	if err != nil {
		return nil, fmt.Errorf("reading kiosk jobs: %w", err)
	}
	out := map[string]*models.KioskJob{}
	for rows.Next() {
		var k models.KioskJob
		var machine string
		var used sql.NullTime
		if err := rows.Scan(&k.TokenID, &machine, &used); err != nil {
			rows.Close()
			return nil, err
		}
		if used.Valid {
			at := used.Time.UTC()
			k.LastUsedAt = &at
		}
		out[machine] = &k
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	roles, err := s.readAssignments(tokenAssignments)
	if err != nil {
		return nil, err
	}
	for _, k := range out {
		k.Roles = roles[k.TokenID]
		if k.Roles == nil {
			k.Roles = []models.RoleAssignment{}
		}
	}
	return out, nil
}

// SetMachineKioskJob gives a machine the kiosk job, with these roles, each
// narrowed to its scopes as a token's are; or, for a machine that holds
// it, changes the roles it holds. givenBy is who gave it.
func (s *Store) SetMachineKioskJob(id string, roles []models.RoleAssignment, givenBy string) (*models.Machine, error) {
	m, err := s.GetMachine(id)
	if err != nil {
		return nil, err
	}
	if m.RevokedAt != nil {
		return nil, ErrMachineRevoked
	}
	if len(roles) == 0 {
		return nil, ErrKioskNeedsRoles
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()
	merged, err := s.mergeAssignments(tx, roles)
	if err != nil {
		return nil, err
	}
	var tokenID string
	err = s.TxQueryRow(tx, "SELECT id FROM api_tokens WHERE machine_id = ? AND revoked_at IS NULL", id).Scan(&tokenID)
	switch {
	case err == sql.ErrNoRows:
		tokenID = uuid.NewString()
		var by any
		if givenBy != "" {
			by = givenBy
		}
		// The hash is of nothing: no secret opens this token.
		_, err = s.TxExec(tx, "INSERT INTO api_tokens (id, name, token_hash, created_by, created_at, machine_id) VALUES (?, ?, ?, ?, ?, ?)",
			tokenID, m.Name, "machine:"+tokenID, by, time.Now().UTC(), id)
		if err != nil {
			return nil, fmt.Errorf("giving the kiosk job: %w", err)
		}
	case err != nil:
		return nil, fmt.Errorf("reading the kiosk job: %w", err)
	default:
		for _, q := range []string{"DELETE FROM api_token_role_scopes WHERE token_id = ?", "DELETE FROM api_token_roles WHERE token_id = ?"} {
			if _, err := s.TxExec(tx, q, tokenID); err != nil {
				return nil, fmt.Errorf("changing the kiosk job's roles: %w", err)
			}
		}
	}
	if err := s.insertAssignmentsTx(tx, tokenAssignments, tokenID, merged); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("committing: %w", err)
	}
	return s.GetMachine(id)
}

// TakeMachineKioskJob takes the kiosk job from a machine: at once it may
// run nothing, and the runs it had under way are gone. It reports whether
// it held the job. What it did stays attributed to it, by name.
func (s *Store) TakeMachineKioskJob(id string) (*models.Machine, bool, error) {
	m, err := s.GetMachine(id)
	if err != nil {
		return nil, false, err
	}
	took, err := s.endKioskJob(id)
	if err != nil {
		return nil, false, err
	}
	m, err = s.GetMachine(id)
	return m, took, err
}

// endKioskJob revokes the token a machine's kiosk job is, if it holds one,
// and drops its runs.
func (s *Store) endKioskJob(machineID string) (bool, error) {
	var tokenID string
	err := s.QueryRow("SELECT id FROM api_tokens WHERE machine_id = ? AND revoked_at IS NULL", machineID).Scan(&tokenID)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading the kiosk job: %w", err)
	}
	if _, err := s.Exec("DELETE FROM flow_runs WHERE token_id = ?", tokenID); err != nil {
		return false, fmt.Errorf("dropping the kiosk's runs: %w", err)
	}
	if _, err := s.Exec("UPDATE api_tokens SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL", time.Now().UTC(), tokenID); err != nil {
		return false, fmt.Errorf("ending the kiosk job: %w", err)
	}
	return true, nil
}

// KioskToken is the token a machine's kiosk job is, with what its roles
// grant, or ErrTokenNotFound for a machine without the job. Its use is
// recorded, at most once a minute, as a token's is.
func (s *Store) KioskToken(machineID string) (*models.APIToken, map[string]bool, error) {
	t, err := scanToken(s.QueryRow("SELECT "+tokenColumns+" FROM "+tokenTables+" WHERE t.machine_id = ? AND t.revoked_at IS NULL", machineID))
	if err == sql.ErrNoRows {
		return nil, nil, ErrTokenNotFound
	}
	if err != nil {
		return nil, nil, fmt.Errorf("reading the kiosk job: %w", err)
	}
	now := time.Now().UTC()
	if t.LastUsedAt == nil || now.Sub(*t.LastUsedAt) >= tokenUseInterval {
		if _, err := s.Exec("UPDATE api_tokens SET last_used_at = ? WHERE id = ?", now, t.ID); err != nil {
			return nil, nil, fmt.Errorf("recording the kiosk's use: %w", err)
		}
		t.LastUsedAt = &now
	}
	perms, err := s.tokenKeys(t.ID)
	if err != nil {
		return nil, nil, fmt.Errorf("reading the kiosk's permissions: %w", err)
	}
	roles, err := s.readAssignments(tokenAssignments)
	if err != nil {
		return nil, nil, err
	}
	t.SetRoles(roles[t.ID])
	return &t, perms, nil
}

// AnyKiosk reports whether any machine holds the kiosk job.
func (s *Store) AnyKiosk() (bool, error) {
	var n int
	if err := s.QueryRow("SELECT COUNT(*) FROM api_tokens WHERE machine_id IS NOT NULL AND revoked_at IS NULL").Scan(&n); err != nil {
		return false, fmt.Errorf("counting kiosks: %w", err)
	}
	return n > 0, nil
}
