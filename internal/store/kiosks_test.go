package store

import (
	"errors"
	"testing"
	"time"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/config"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/store/migrations"
)

// Migration 089 keeps what flows filed and who filed it, and every token
// there was, none of them a machine's; and drops the runs under way,
// which lasted hours at most and are begun again.
func TestWhatFlowsFiledOutlivesTheRunsFromBeforeKiosks(t *testing.T) {
	st, err := Open(&config.DatabaseConfig{Type: "sqlite", DSN: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := migrations.MigrateTo(st.DB, st.Dialect, 88); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{"INSERT INTO users (id, email, name, password_hash, is_active, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)", []any{"u1", "sam@example.org", "Sam", "x", true, now, now}},
		{"INSERT INTO assets (id, name, created_at, updated_at) VALUES (?, ?, ?, ?)", []any{"a1", "Oak", now, now}},
		{"INSERT INTO flows (id, slug, name, definition, enabled, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)", []any{"f1", "leave", "Leave", `{"version":2}`, true, now, now}},
		{"INSERT INTO flow_runs (id, flow_id, user_id, state, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)", []any{"r1", "f1", "u1", "{}", now, now}},
		{"INSERT INTO flow_filings (flow_id, asset_id, user_id, filed_at) VALUES (?, ?, ?, ?)", []any{"f1", "a1", "u1", now}},
		{"INSERT INTO api_tokens (id, name, token_hash, created_at) VALUES (?, ?, ?, ?)", []any{"t1", "Dashboard", "hash", now}},
	} {
		if _, err := st.Exec(q.sql, q.args...); err != nil {
			t.Fatalf("%s: %v", q.sql, err)
		}
	}
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	var runs int
	if err := st.QueryRow("SELECT COUNT(*) FROM flow_runs").Scan(&runs); err != nil || runs != 0 {
		t.Errorf("%d run(s) from before (%v), want none", runs, err)
	}
	if _, err := st.GetFlowRun("r1"); !errors.Is(err, ErrFlowRunNotFound) {
		t.Errorf("the run from before: %v", err)
	}
	var user, token any
	if err := st.QueryRow("SELECT user_id, token_id FROM flow_filings WHERE flow_id = ? AND asset_id = ?", "f1", "a1").Scan(&user, &token); err != nil || user != "u1" || token != nil {
		t.Errorf("what was filed: by %v, kiosk %v (%v), want it kept as Sam's", user, token, err)
	}
	if tok, err := st.GetToken("t1"); err != nil || tok.Name != "Dashboard" || tok.MachineID != "" {
		t.Errorf("the token from before: %+v %v", tok, err)
	}
	if tokens, err := st.ListTokens(); err != nil || len(tokens) != 1 {
		t.Errorf("the tokens listed: %+v %v", tokens, err)
	}
	// A run is one person's, or one kiosk's, and never both or neither.
	if _, err := st.createFlowRun("f1", "", "", FlowRunState{}); err == nil {
		t.Error("a run of nobody's was made")
	}
	if _, err := st.createFlowRun("f1", "u1", "t1", FlowRunState{}); err == nil {
		t.Error("a run of a person's and a kiosk's at once was made")
	}
	if r, err := st.CreateFlowRun("f1", "u1", FlowRunState{}); err != nil || r.UserID != "u1" || r.TokenID != "" {
		t.Errorf("a person's run, after: %+v %v", r, err)
	}
	if r, err := st.CreateKioskFlowRun("f1", "t1", FlowRunState{}); err != nil || r.TokenID != "t1" || r.UserID != "" {
		t.Errorf("a kiosk's run, after: %+v %v", r, err)
	}
}
