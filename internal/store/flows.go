package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	fieldspkg "github.com/Cambridge-Hackspace/boring-asset-manager/internal/fields"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/flows"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/rbac"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/textcheck"
	"github.com/google/uuid"
)

var (
	ErrFlowNotFound    = errors.New("flow not found")
	ErrFlowRunNotFound = errors.New("flow run not found")
	// ErrInvalidFlow wraps the reason a flow cannot be saved as given; its
	// steps are checked by the caller, with the flows package.
	ErrInvalidFlow = errors.New("invalid flow")
)

// FlowRunLifetime is how long a run is kept unanswered before it is
// dropped, so a page left open overnight starts again.
const FlowRunLifetime = 12 * time.Hour

// FlowInput is a flow as made or changed.
type FlowInput struct {
	Slug       string
	Name       string
	Enabled    bool
	Definition flows.Definition
}

func (in *FlowInput) normalize() error {
	in.Slug = strings.TrimSpace(in.Slug)
	in.Name = strings.TrimSpace(in.Name)
	if !rbac.ValidScopeName(in.Slug) {
		return fmt.Errorf("%w: its address is 1 to 64 lowercase letters, digits, - and _, starting with a letter or digit", ErrInvalidFlow)
	}
	if in.Name == "" {
		return fmt.Errorf("%w: a name is required", ErrInvalidFlow)
	}
	if err := textcheck.Check("flow name", in.Name, textcheck.MaxName); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidFlow, err)
	}
	if err := textcheck.Check("description", in.Definition.Description, textcheck.MaxName); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidFlow, err)
	}
	return nil
}

const flowColumns = "id, slug, name, definition, enabled, created_by, created_at, updated_at"

func scanFlow(row interface{ Scan(...any) error }) (models.Flow, error) {
	var (
		f   models.Flow
		def string
		by  sql.NullString
	)
	if err := row.Scan(&f.ID, &f.Slug, &f.Name, &def, &f.Enabled, &by, &f.CreatedAt, &f.UpdatedAt); err != nil {
		return f, err
	}
	f.CreatedBy = by.String
	if err := json.Unmarshal([]byte(def), &f.Definition); err != nil {
		return f, fmt.Errorf("reading flow %s: %w", f.Slug, err)
	}
	return f, nil
}

// ListFlows lists every flow, by name.
func (s *Store) ListFlows() ([]models.Flow, error) {
	rows, err := s.Query("SELECT " + flowColumns + " FROM flows ORDER BY name, slug")
	if err != nil {
		return nil, fmt.Errorf("listing flows: %w", err)
	}
	defer rows.Close()
	out := []models.Flow{}
	for rows.Next() {
		f, err := scanFlow(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning flow: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// GetFlow returns the flow at an address, or ErrFlowNotFound.
func (s *Store) GetFlow(slug string) (*models.Flow, error) {
	return s.getFlow("slug", slug)
}

// GetFlowByID returns a flow, or ErrFlowNotFound.
func (s *Store) GetFlowByID(id string) (*models.Flow, error) {
	return s.getFlow("id", id)
}

func (s *Store) getFlow(column, value string) (*models.Flow, error) {
	f, err := scanFlow(s.QueryRow("SELECT "+flowColumns+" FROM flows WHERE "+column+" = ?", value))
	if err == sql.ErrNoRows {
		return nil, ErrFlowNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("reading flow: %w", err)
	}
	return &f, nil
}

// CreateFlow saves a new flow, made by createdBy. An address in use fails as
// a unique violation.
func (s *Store) CreateFlow(in FlowInput, createdBy string) (*models.Flow, error) {
	if err := in.normalize(); err != nil {
		return nil, err
	}
	def, err := json.Marshal(in.Definition)
	if err != nil {
		return nil, err
	}
	id, now := uuid.NewString(), time.Now().UTC()
	var by any
	if createdBy != "" {
		by = createdBy
	}
	if _, err := s.Exec("INSERT INTO flows (id, slug, name, definition, enabled, created_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		id, in.Slug, in.Name, string(def), in.Enabled, by, now, now); err != nil {
		return nil, fmt.Errorf("inserting flow: %w", err)
	}
	return s.GetFlowByID(id)
}

// UpdateFlow changes a flow, its address included. Runs under way go on
// with the flow as it now is.
func (s *Store) UpdateFlow(id string, in FlowInput) (*models.Flow, error) {
	if err := in.normalize(); err != nil {
		return nil, err
	}
	def, err := json.Marshal(in.Definition)
	if err != nil {
		return nil, err
	}
	res, err := s.Exec("UPDATE flows SET slug = ?, name = ?, definition = ?, enabled = ?, updated_at = ? WHERE id = ?",
		in.Slug, in.Name, string(def), in.Enabled, time.Now().UTC(), id)
	if err != nil {
		return nil, fmt.Errorf("updating flow: %w", err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return nil, ErrFlowNotFound
	}
	return s.GetFlowByID(id)
}

// DeleteFlow deletes a flow, its runs and its record of what it filed; the
// assets stay.
func (s *Store) DeleteFlow(id string) error {
	res, err := s.Exec("DELETE FROM flows WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("deleting flow: %w", err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return ErrFlowNotFound
	}
	return nil
}

// FlowCatalog is what a flow over these categories may name (flows.Catalog):
// fields are those an asset in any of them records, own or inherited.
func (s *Store) FlowCatalog(categoryIDs []string) (flows.Catalog, error) {
	byKey := map[string]models.Field{}
	c := flows.Catalog{
		Flows: map[string]bool{}, Categories: map[string]bool{}, DateFields: map[string]bool{}, Fields: map[string]bool{}, Templates: map[string]bool{},
		Destinations: map[string]bool{}, Hooks: map[string]bool{}, RelationTypes: map[string]flows.RelationType{},
		Names: map[string]string{}, Labels: map[string]string{}, Required: map[string][]string{},
		Asset: func(id string) bool {
			a, err := s.GetAssetByID(id)
			return err == nil && a.Asset.ArchivedAt == nil
		},
		Suits: func(key, value string) error {
			f, ok := byKey[key]
			if !ok {
				return nil
			}
			return fieldspkg.ValidateFieldValue(&f, value)
		},
		// What a Link step finds among, and files into (#264), may be any
		// category, not only the flow's.
		FieldsIn: func(ids []string) map[string]bool {
			out := map[string]bool{}
			if len(ids) == 0 {
				all, err := s.ListFields()
				if err != nil {
					return out
				}
				for _, f := range all {
					out[f.Key] = true
				}
				return out
			}
			for _, id := range ids {
				effective, err := s.EffectiveFieldsForAsset([]string{id})
				if err != nil {
					continue
				}
				for _, f := range effective {
					out[f.Field.Key] = true
				}
			}
			return out
		},
		RequiredIn: func(id string) []string {
			effective, err := s.EffectiveFieldsForAsset([]string{id})
			if err != nil {
				return nil
			}
			var out []string
			for _, f := range effective {
				if f.IsRequired {
					out = append(out, f.Field.Label)
				}
			}
			return out
		},
	}
	all, err := s.ListFlows()
	if err != nil {
		return c, err
	}
	for _, f := range all {
		c.Flows[f.ID] = true
	}
	cats, err := s.ListAllCategories()
	if err != nil {
		return c, err
	}
	for _, cat := range cats {
		c.Categories[cat.ID] = true
		c.Names[cat.ID] = cat.Name
	}
	for _, id := range categoryIDs {
		if !c.Categories[id] {
			continue
		}
		fields, err := s.EffectiveFieldsForAsset([]string{id})
		if err != nil {
			return c, err
		}
		for _, f := range fields {
			c.Fields[f.Field.Key] = true
			c.Labels[f.Field.Key] = f.Field.Label
			byKey[f.Field.Key] = f.Field
			if f.Field.ValidationType == "date" {
				c.DateFields[f.Field.Key] = true
			}
			if f.IsRequired {
				c.Required[id] = append(c.Required[id], f.Field.Key)
			}
		}
	}
	templates, err := s.ListTemplates()
	if err != nil {
		return c, err
	}
	for _, t := range templates {
		c.Templates[t.ID] = true
	}
	printers, err := s.ListPrinters()
	if err != nil {
		return c, err
	}
	for _, p := range printers {
		c.Destinations[models.DestinationPrinterPrefix+p.ID] = true
	}
	pools, err := s.ListPools()
	if err != nil {
		return c, err
	}
	for _, p := range pools {
		c.Destinations[models.DestinationPoolPrefix+p.ID] = true
	}
	hooks, err := s.ListHooks()
	if err != nil {
		return c, err
	}
	for _, a := range hooks {
		c.Hooks[a.Key] = true
	}
	types, err := s.ListRelationTypes()
	if err != nil {
		return c, err
	}
	for _, t := range types {
		c.RelationTypes[t.ID] = flows.RelationType{Single: t.IsSingle, Symmetric: t.IsSymmetric}
	}
	return c, nil
}

// FlowFields lists the fields a category's assets record, own and
// inherited, as converting a version 1 flow reads them (flows.UpgradeV1),
// and the starters are made from.
func (s *Store) FlowFields(categoryID string) ([]flows.FieldDef, error) {
	if _, err := s.GetCategoryByID(categoryID); err != nil {
		// No such category records nothing; saving a flow naming it says so.
		return nil, nil
	}
	effective, err := s.EffectiveFieldsForAsset([]string{categoryID})
	if err != nil {
		return nil, err
	}
	corpus := flows.NewFieldCorpus()
	out := make([]flows.FieldDef, 0, len(effective))
	for _, ef := range effective {
		corpus.AddField(ef.Field.ID, ef.Field.Key, ef.Field.Label, ef.Field.ValidationType, string(ef.Field.Options))
		f := corpus.Fields[ef.Field.ID]
		f.Required = ef.IsRequired
		out = append(out, f)
	}
	return out, nil
}

// FlowRunState is where a run is: the step it is on, its values, what each
// step it has done did, and whether it is finished.
type FlowRunState struct {
	Step   int               `json:"step"`
	Values flows.Values      `json:"values"`
	Done   []models.FlowDone `json:"done"`
	// Finished is set once the run has reached its last step.
	Finished bool `json:"finished"`
	// Busy is set while a step does its work (ClaimFlowRun).
	Busy bool `json:"busy,omitempty"`
	// Fields are the values Set fields steps gave the asset the next
	// Create files, by key.
	Fields map[string]string `json:"fields,omitempty"`
	// Photos are the photos Set fields steps put on assets, for the page
	// that took each to add it.
	Photos []models.FlowPhoto `json:"photos,omitempty"`
	// Progress counts, by step, how much of its work a step has done, so a
	// step tried again after failing part way does not do it twice.
	Progress map[string]int `json:"progress,omitempty"`
	// Answered counts the steps the person has answered that ask something,
	// for "step 2 of 3" (#166).
	Answered int `json:"answered,omitempty"`
	// Linked lists, by Link step, what it has linked the asset to, so a
	// step tried again links only what is left (#264); Made holds, by Link
	// step, what it filed to link to and has yet to link, so trying again
	// does not file it twice.
	Linked map[string][]models.FlowLinked `json:"linked,omitempty"`
	Made   map[string]models.FlowLinked   `json:"made,omitempty"`
}

// CreateFlowRun starts a run of a flow by a user.
func (s *Store) CreateFlowRun(flowID, userID string, state FlowRunState) (*models.FlowRun, error) {
	return s.createFlowRun(flowID, userID, "", state)
}

// CreateKioskFlowRun starts a run of a flow by a kiosk, by the token its
// kiosk job is (#412): the run is its alone, as a person's is theirs.
func (s *Store) CreateKioskFlowRun(flowID, tokenID string, state FlowRunState) (*models.FlowRun, error) {
	return s.createFlowRun(flowID, "", tokenID, state)
}

func (s *Store) createFlowRun(flowID, userID, tokenID string, state FlowRunState) (*models.FlowRun, error) {
	if (userID == "") == (tokenID == "") {
		return nil, errors.New("a run is one person's, or one kiosk's")
	}
	body, err := json.Marshal(state)
	if err != nil {
		return nil, err
	}
	id, now := uuid.NewString(), time.Now().UTC()
	// Runs left long enough go, so the table holds only those under way.
	if _, err := s.Exec("DELETE FROM flow_runs WHERE updated_at < ?", now.Add(-FlowRunLifetime)); err != nil {
		return nil, fmt.Errorf("dropping old runs: %w", err)
	}
	var user, token any
	if userID != "" {
		user = userID
	} else {
		token = tokenID
	}
	if _, err := s.Exec("INSERT INTO flow_runs (id, flow_id, user_id, token_id, state, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
		id, flowID, user, token, string(body), now, now); err != nil {
		return nil, fmt.Errorf("inserting run: %w", err)
	}
	return s.GetFlowRun(id)
}

// GetFlowRun returns a run that has not been left too long, or
// ErrFlowRunNotFound.
func (s *Store) GetFlowRun(id string) (*models.FlowRun, error) {
	var (
		r           models.FlowRun
		state       string
		user, token sql.NullString
	)
	err := s.QueryRow("SELECT id, flow_id, user_id, token_id, state, created_at, updated_at FROM flow_runs WHERE id = ? AND updated_at >= ?",
		id, time.Now().UTC().Add(-FlowRunLifetime)).Scan(&r.ID, &r.FlowID, &user, &token, &state, &r.CreatedAt, &r.UpdatedAt)
	r.UserID, r.TokenID = user.String, token.String
	if err == sql.ErrNoRows {
		return nil, ErrFlowRunNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("reading run: %w", err)
	}
	var st FlowRunState
	if err := json.Unmarshal([]byte(state), &st); err != nil {
		return nil, fmt.Errorf("reading run %s: %w", id, err)
	}
	r.Step, r.Values, r.Done, r.Finished, r.Fields, r.Progress, r.Answered, r.Photos = st.Step, st.Values, st.Done, st.Finished, st.Fields, st.Progress, st.Answered, st.Photos
	r.Linked, r.Made = st.Linked, st.Made
	if r.Done == nil {
		r.Done = []models.FlowDone{}
	}
	return &r, nil
}

// ClaimFlowRun marks a run as busy with the step it is on, if it is still
// on step from and not busy or finished, before that step does anything: of
// two answers to a step at once, one does its work and the other is refused
// (ErrFlowRunMoved). SaveFlowRun then records where the run is, and frees
// it. A run left busy, its server stopped part way, ends when it is left
// too long.
func (s *Store) ClaimFlowRun(id string, from int) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()
	// Writing the row first holds it until the transaction ends.
	res, err := s.TxExec(tx, "UPDATE flow_runs SET updated_at = ? WHERE id = ?", time.Now().UTC(), id)
	if err != nil {
		return fmt.Errorf("claiming run: %w", err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return ErrFlowRunNotFound
	}
	var current string
	if err := s.TxQueryRow(tx, "SELECT state FROM flow_runs WHERE id = ?", id).Scan(&current); err != nil {
		return fmt.Errorf("reading run: %w", err)
	}
	var st FlowRunState
	if err := json.Unmarshal([]byte(current), &st); err != nil {
		return fmt.Errorf("reading run %s: %w", id, err)
	}
	if st.Step != from || st.Busy || st.Finished {
		return ErrFlowRunMoved
	}
	st.Busy = true
	body, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if _, err := s.TxExec(tx, "UPDATE flow_runs SET state = ? WHERE id = ?", string(body), id); err != nil {
		return fmt.Errorf("claiming run: %w", err)
	}
	return tx.Commit()
}

// SaveFlowRun records where a run is, freeing it.
func (s *Store) SaveFlowRun(id string, state FlowRunState) error {
	state.Busy = false
	body, err := json.Marshal(state)
	if err != nil {
		return err
	}
	if _, err := s.Exec("UPDATE flow_runs SET state = ?, updated_at = ? WHERE id = ?", string(body), time.Now().UTC(), id); err != nil {
		return fmt.Errorf("saving run: %w", err)
	}
	return nil
}

// ErrFlowRunMoved is returned for an answer to a step the run is no longer
// on: answered already, or skipped.
var ErrFlowRunMoved = errors.New("this run has moved on from that step")

// DeleteFlowRun ends a run, finished or given up.
func (s *Store) DeleteFlowRun(id string) error {
	_, err := s.Exec("DELETE FROM flow_runs WHERE id = ?", id)
	return err
}

// RecordFiling notes that a flow filed an asset, run by userID.
func (s *Store) RecordFiling(flowID, assetID, userID string) error {
	return s.RecordFilingBy(flowID, assetID, userID, "")
}

// RecordFilingBy records what a flow filed, and who ran it: a person, or
// a kiosk by the token its kiosk job is (#412), or neither.
func (s *Store) RecordFilingBy(flowID, assetID, userID, tokenID string) error {
	var by, kiosk any
	if userID != "" {
		by = userID
	} else if tokenID != "" {
		kiosk = tokenID
	}
	_, err := s.Exec("INSERT INTO flow_filings (flow_id, asset_id, user_id, token_id, filed_at) VALUES (?, ?, ?, ?, ?)", flowID, assetID, by, kiosk, time.Now().UTC())
	if err != nil && !IsUniqueViolation(err) {
		return fmt.Errorf("recording what the flow filed: %w", err)
	}
	return nil
}

// FiledBy lists the IDs of the assets a flow filed.
func (s *Store) FiledBy(flowID string) (map[string]bool, error) {
	rows, err := s.Query("SELECT asset_id FROM flow_filings WHERE flow_id = ?", flowID)
	if err != nil {
		return nil, fmt.Errorf("reading what the flow filed: %w", err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// FlowOverdue is something a flow filed that is past its date to collect
// by.
type FlowOverdue struct {
	AssetID string `json:"asset_id"`
	Name    string `json:"name"`
	Until   string `json:"until"`
}

// filingDue is a filing of a flow with a date to collect by: the asset,
// still active, its date, and whether it has been announced.
type filingDue struct {
	flow             models.Flow
	asset, name, due string
	notified         bool
}

// filingsDue reads the active assets each flow with a date to collect by
// filed, with their dates, where they have one.
func (s *Store) filingsDue() ([]filingDue, error) {
	all, err := s.ListFlows()
	if err != nil {
		return nil, err
	}
	var out []filingDue
	for _, f := range all {
		if f.Definition.LeaveUntil == "" {
			continue
		}
		rows, err := s.Query(`SELECT a.id, a.name, v.value, ff.overdue_notified_at IS NOT NULL
			FROM flow_filings ff
			JOIN assets a ON a.id = ff.asset_id AND a.archived_at IS NULL
			JOIN fields fd ON fd.field_key = ?
			JOIN asset_field_values v ON v.asset_id = a.id AND v.field_id = fd.id
			WHERE ff.flow_id = ?`, f.Definition.LeaveUntil, f.ID)
		if err != nil {
			return nil, fmt.Errorf("reading what %s filed: %w", f.Slug, err)
		}
		for rows.Next() {
			d := filingDue{flow: f}
			if err := rows.Scan(&d.asset, &d.name, &d.due, &d.notified); err != nil {
				rows.Close()
				return nil, fmt.Errorf("scanning a filing: %w", err)
			}
			out = append(out, d)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// pastDue reports whether a date to collect by, as a date field holds it
// (2026-11-06), has passed by now: the day after it has begun, where now
// is, which its callers make the instance's time zone (#424).
func pastDue(due string, now time.Time) bool {
	d, err := time.Parse("2006-01-02", strings.TrimSpace(due))
	y, m, day := now.Date()
	return err == nil && time.Date(y, m, day, 0, 0, 0, 0, time.UTC).After(d)
}

// OverdueFilings lists, for each flow with a date to collect by, by its
// ID, what it filed that is past that date, oldest date first.
func (s *Store) OverdueFilings(now time.Time) (map[string][]FlowOverdue, error) {
	now = now.In(s.Location())
	due, err := s.filingsDue()
	if err != nil {
		return nil, err
	}
	out := map[string][]FlowOverdue{}
	for _, d := range due {
		if pastDue(d.due, now) {
			out[d.flow.ID] = append(out[d.flow.ID], FlowOverdue{AssetID: d.asset, Name: d.name, Until: d.due})
		}
	}
	for _, list := range out {
		sort.Slice(list, func(i, j int) bool { return list[i].Until < list[j].Until })
	}
	return out, nil
}

// RecordOverdueFilings records asset.flow_overdue once for each thing a
// flow filed that has gone past its date to collect by, and forgets that it
// did for any whose date has been moved on, so it is announced again if
// that passes too. It returns how many it recorded.
func (s *Store) RecordOverdueFilings(now time.Time) (int, error) {
	now = now.In(s.Location())
	due, err := s.filingsDue()
	if err != nil {
		return 0, err
	}
	recorded := 0
	for _, d := range due {
		switch past := pastDue(d.due, now); {
		case past && !d.notified:
			ok, err := s.recordFilingOverdue(d, now)
			if err != nil {
				return recorded, err
			}
			if ok {
				recorded++
			}
		case !past && d.notified:
			if _, err := s.Exec("UPDATE flow_filings SET overdue_notified_at = NULL WHERE flow_id = ? AND asset_id = ?", d.flow.ID, d.asset); err != nil {
				return recorded, fmt.Errorf("clearing a filing's overdue mark: %w", err)
			}
		}
	}
	return recorded, nil
}

func (s *Store) recordFilingOverdue(d filingDue, now time.Time) (bool, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return false, fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()
	res, err := s.TxExec(tx, "UPDATE flow_filings SET overdue_notified_at = ? WHERE flow_id = ? AND asset_id = ? AND overdue_notified_at IS NULL", now, d.flow.ID, d.asset)
	if err != nil {
		return false, fmt.Errorf("marking a filing overdue: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		// Another server announced it meanwhile.
		return false, err
	}
	at, _ := time.Parse("2006-01-02", strings.TrimSpace(d.due))
	payload := models.EventPayload{Trigger: models.TriggerSchedule, DueAt: &at, Flow: &models.EventFlow{Slug: d.flow.Slug, Name: d.flow.Name}}
	if err := s.recordAssetEvent(tx, models.EventFlowOverdue, d.asset, payload); err != nil {
		return false, err
	}
	return true, tx.Commit()
}
