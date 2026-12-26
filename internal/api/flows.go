package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/flows"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/generators"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/rbac"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/store"
)

// FlowRequest makes or changes a flow (docs/flows.md).
type FlowRequest struct {
	Slug       string           `json:"slug"`
	Name       string           `json:"name"`
	Enabled    *bool            `json:"enabled"`
	Definition flows.Definition `json:"definition"`
}

// FlowProblems is a flow refused, with what stops it, by step.
type FlowProblems struct {
	Error    string          `json:"error"`
	Problems []flows.Problem `json:"problems"`
}

// flowFor reads the flow at the request's address, for someone who manages
// flows or may run it; anyone else is told there is none (404).
func (s *Server) flowFor(w http.ResponseWriter, r *http.Request) (*models.Flow, bool) {
	f, err := s.store.GetFlow(r.PathValue("slug"))
	if errors.Is(err, store.ErrFlowNotFound) {
		writeJSONError(w, http.StatusNotFound, "Flow not found")
		return nil, false
	}
	if err != nil {
		writeServerError(w, err, "read the flow")
		return nil, false
	}
	if HoldsEverywhere(r.Context(), rbac.PermFlowsManage) {
		return f, true
	}
	may, err := s.mayRun(r, f)
	if err != nil {
		writeServerError(w, err, "read the flow")
		return nil, false
	}
	if !may || !f.Enabled {
		writeJSONError(w, http.StatusNotFound, "Flow not found")
		return nil, false
	}
	return f, true
}

// overdueFor lists, by flow ID, what each flow filed that is past its date
// to collect by, among the assets the request may read.
func (s *Server) overdueFor(r *http.Request) (map[string][]store.FlowOverdue, error) {
	all, err := s.store.OverdueFilings(time.Now())
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, list := range all {
		for _, o := range list {
			ids = append(ids, o.AssetID)
		}
	}
	scopes, err := s.store.AssetScopes(ids)
	if err != nil {
		return nil, err
	}
	out := map[string][]store.FlowOverdue{}
	for flow, list := range all {
		for _, o := range list {
			if Allows(r.Context(), rbac.PermAssetsRead, scopes[o.AssetID]) {
				out[flow] = append(out[flow], o)
			}
		}
	}
	return out, nil
}

// handleListFlows lists flows: every one for those who manage them, and
// otherwise those the requester may run, with what each filed that is past
// its date to collect by: GET /api/v1/flows
func (s *Server) handleListFlows(w http.ResponseWriter, r *http.Request) {
	all, err := s.store.ListFlows()
	if err != nil {
		writeServerError(w, err, "list flows")
		return
	}
	overdue, err := s.overdueFor(r)
	if err != nil {
		writeServerError(w, err, "list flows")
		return
	}
	if HoldsEverywhere(r.Context(), rbac.PermFlowsManage) {
		writeJSON(w, http.StatusOK, map[string]any{"flows": all, "overdue": overdue})
		return
	}
	runnable := []models.Flow{}
	for i := range all {
		may, err := s.mayRun(r, &all[i])
		if err != nil {
			writeServerError(w, err, "list flows")
			return
		}
		if may && all[i].Enabled {
			runnable = append(runnable, all[i])
		}
	}
	kept := map[string][]store.FlowOverdue{}
	for _, f := range runnable {
		if list := overdue[f.ID]; list != nil {
			kept[f.ID] = list
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"flows": runnable, "overdue": kept})
}

// handleGetFlow reads one flow, with what it filed that is past its date to
// collect by: GET /api/v1/flows/{slug}
func (s *Server) handleGetFlow(w http.ResponseWriter, r *http.Request) {
	f, ok := s.flowFor(w, r)
	if !ok {
		return
	}
	overdue, err := s.overdueFor(r)
	if err != nil {
		writeServerError(w, err, "read the flow")
		return
	}
	list := overdue[f.ID]
	if list == nil {
		list = []store.FlowOverdue{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"flow": f, "overdue": list})
}

// handleFlowStarters gives the ready-made flows to adjust, over the
// categories named: GET /api/v1/flow-starters?category_ids=a,b
func (s *Server) handleFlowStarters(w http.ResponseWriter, r *http.Request) {
	var ids []string
	for _, id := range strings.Split(r.URL.Query().Get("category_ids"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			ids = append(ids, id)
		}
	}
	// Add to a kit links by the type that puts things in places, which
	// holds them, if there is one.
	types, err := s.store.ListRelationTypes()
	if err != nil {
		writeServerError(w, err, "make the starters")
		return
	}
	holds := ""
	for _, t := range types {
		if t.IsLocation {
			holds = t.ID
			break
		}
	}
	starters, err := flows.Starters(ids, s.store.FlowFields, holds)
	if err != nil {
		writeServerError(w, err, "make the starters")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"starters": starters})
}

// handleSaveFlow makes a flow, or changes the one at the address:
// POST /api/v1/flows, PUT /api/v1/flows/{slug}. A flow is checked first,
// and refused with what stops it (400).
func (s *Server) handleSaveFlow(w http.ResponseWriter, r *http.Request) {
	var req FlowRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body: "+err.Error())
		return
	}
	var existing *models.Flow
	if slug := r.PathValue("slug"); slug != "" {
		f, err := s.store.GetFlow(slug)
		if errors.Is(err, store.ErrFlowNotFound) {
			writeJSONError(w, http.StatusNotFound, "Flow not found")
			return
		}
		if err != nil {
			writeServerError(w, err, "read the flow")
			return
		}
		existing = f
	}
	// An area's admin manages the flows over its categories alone, as they
	// are and as they would be (#442).
	for _, d := range []*flows.Definition{&req.Definition, definitionOf(existing)} {
		if d == nil {
			continue
		}
		if ok, err := s.mayManageFlow(r, d); err != nil {
			writeServerError(w, err, "check the flow's categories")
			return
		} else if !ok {
			writeJSONError(w, http.StatusForbidden, "You may manage only flows whose every category is in the scopes you manage flows in")
			return
		}
	}
	if req.Definition.Version == 1 {
		// Read as version 2, the rest would say only what this does.
		writeJSON(w, http.StatusBadRequest, FlowProblems{Error: "The flow cannot be saved: " + flows.V1Refused, Problems: []flows.Problem{{Message: flows.V1Refused}}})
		return
	}
	problems, err := s.checkFlow(r, &req.Definition)
	if err != nil {
		writeServerError(w, err, "check the flow")
		return
	}
	if len(problems) > 0 {
		said := make([]string, 0, len(problems))
		for _, p := range problems {
			said = append(said, p.String())
		}
		writeJSON(w, http.StatusBadRequest, FlowProblems{Error: "The flow cannot be saved: " + strings.Join(said, "; "), Problems: problems})
		return
	}
	in := store.FlowInput{Slug: req.Slug, Name: req.Name, Enabled: true, Definition: req.Definition}
	if req.Enabled != nil {
		in.Enabled = *req.Enabled
	} else if existing != nil {
		in.Enabled = existing.Enabled
	}
	var f *models.Flow
	status := http.StatusCreated
	if existing == nil {
		by := ""
		if u := CurrentUser(r.Context()); u != nil {
			by = u.ID
		}
		f, err = s.store.CreateFlow(in, by)
	} else {
		f, err = s.store.UpdateFlow(existing.ID, in)
		status = http.StatusOK
	}
	switch {
	case errors.Is(err, store.ErrInvalidFlow):
		writeJSONError(w, http.StatusBadRequest, err.Error())
	case store.IsUniqueViolation(err):
		writeJSONError(w, http.StatusConflict, "Another flow already has this address")
	case err != nil:
		writeStoreError(w, err, "save the flow")
	default:
		out := map[string]any{"flow": f}
		var warnings []string
		// Saved, but a public flow the public role can find nothing with
		// says so (#397): its page, opened signed out, would stay empty.
		if f.Definition.Public {
			none, err := s.publicReadsNone(&f.Definition)
			if err != nil {
				writeServerError(w, err, "read the public role")
				return
			}
			if none {
				warnings = append(warnings, "The public role may read assets in none of this flow's categories, so signed out, it finds nothing. Give the public role assets.read in their scopes, under Roles.")
			}
		}
		// Saved, but a flow that lends to whoever runs it says, where
		// there is a kiosk, that a kiosk cannot (#412): it would stop
		// there, with nobody to lend to.
		if lendsToItsRunner(&f.Definition) {
			kiosks, err := s.store.AnyKiosk()
			if err != nil {
				writeServerError(w, err, "read the machines")
				return
			}
			if kiosks {
				warnings = append(warnings, "This flow lends what it finds to whoever runs it, and a kiosk is not a person: run at a kiosk, it stops at that step. People signed in run it as before.")
			}
		}
		if len(warnings) > 0 {
			out["warnings"] = warnings
		}
		writeJSON(w, status, out)
	}
}

// handleDeleteFlow deletes a flow, its runs and its record of what it
// filed; the assets stay: DELETE /api/v1/flows/{slug}
func (s *Server) handleDeleteFlow(w http.ResponseWriter, r *http.Request) {
	f, err := s.store.GetFlow(r.PathValue("slug"))
	if err == nil {
		ok, perr := s.mayManageFlow(r, &f.Definition)
		if perr != nil {
			writeServerError(w, perr, "check the flow's categories")
			return
		}
		if !ok {
			writeJSONError(w, http.StatusForbidden, "You may manage only flows whose every category is in the scopes you manage flows in")
			return
		}
		err = s.store.DeleteFlow(f.ID)
	}
	switch {
	case errors.Is(err, store.ErrFlowNotFound):
		writeJSONError(w, http.StatusNotFound, "Flow not found")
	case err != nil:
		writeServerError(w, err, "delete the flow")
	default:
		writeJSON(w, http.StatusOK, map[string]string{"message": "Flow deleted"})
	}
}

// FlowRunView is a run as its pages show it: where it is, and what the
// step it is on asks.
type FlowRunView struct {
	Run    *models.FlowRun `json:"run"`
	Flow   string          `json:"flow"`
	Prompt FlowPrompt      `json:"prompt"`
	// Progress is how far along the run is, on a step that asks something;
	// left out on Done, and on a step that asks nothing and failed.
	Progress *FlowProgress `json:"progress,omitempty"`
	// Error, with a refused answer, is why; the run is shown as it is.
	Error string `json:"error,omitempty"`
}

// FlowProgress is "step 2 of 3" (#166): the steps that ask something
// answered so far, plus this one, of those and the ones still ahead whose
// condition holds on the answers given so far. Done is not counted.
type FlowProgress struct {
	Step int `json:"step"`
	Of   int `json:"of"`
}

// progressOf is a run's progress, or nil where it has none.
func progressOf(d *flows.Definition, run *models.FlowRun) *FlowProgress {
	if run.Finished || run.Step >= len(d.Steps) || !d.Steps[run.Step].Asks() {
		return nil
	}
	step := run.Answered + 1
	return &FlowProgress{Step: step, Of: step + d.Ahead(run.Step, run.Values)}
}

// FlowChoice is a category a Choose category step offers.
type FlowChoice struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ColorHex string `json:"color_hex"`
}

// FlowAsset is an asset as a run shows it: one found or made, or offered
// to find, marked when it is past a flow's date to collect by.
type FlowAsset struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Code       string   `json:"code,omitempty"`
	Categories []string `json:"categories"`
	Overdue    string   `json:"overdue,omitempty"`
}

// FlowPrompt is what the step a run is on asks for, and shows.
type FlowPrompt struct {
	Step  string `json:"step"`
	Kind  string `json:"kind"`
	Title string `json:"title,omitempty"`
	Text  string `json:"text,omitempty"`
	// Choose category.
	Categories []FlowChoice `json:"categories,omitempty"`
	// Form: its questions, their defaults rendered.
	Questions []flows.Question `json:"questions,omitempty"`
	// Find: the ways to find, and, by list or search, the assets.
	FindBy []string    `json:"find_by,omitempty"`
	Assets []FlowAsset `json:"assets,omitempty"`
	// Create, when it asks where the asset was put.
	AskPlace bool `json:"ask_place,omitempty"`
	// Link (#264), with FindBy and Assets as Find has them: how the link
	// reads from the asset ("contained in"); what it has linked so far;
	// whether it links any number, must link one, and may file something
	// new to link to, in CreateIn, a category's name; and, for a link of a
	// single type that moves the asset, out of what (Moves).
	Relation string      `json:"relation,omitempty"`
	Linked   []FlowAsset `json:"linked,omitempty"`
	Repeat   bool        `json:"repeat,omitempty"`
	Required bool        `json:"required,omitempty"`
	CreateIn string      `json:"create_in,omitempty"`
	Moves    string      `json:"moves,omitempty"`
	// Confirm: what the steps after it will do.
	Coming []string `json:"coming,omitempty"`
	// Done: what the run did.
	Done []models.FlowDone `json:"done,omitempty"`
	// Asset is the asset the run has found or made, if any; ShowLabel is
	// set when a Label step said to show its label, drawn with
	// LabelTemplateID (the step's, or else its category's), when it has
	// one.
	Asset           *FlowAsset `json:"asset,omitempty"`
	ShowLabel       bool       `json:"show_label,omitempty"`
	LabelTemplateID string     `json:"label_template_id,omitempty"`
}

// maxFlowAssets is the most assets a Find step lists at once; a search
// narrows the rest.
const maxFlowAssets = 200

func flowAsset(a *models.AssetWithDetails) FlowAsset {
	out := FlowAsset{ID: a.Asset.ID, Name: a.Asset.Name, Categories: []string{}}
	if len(a.GeneratorKeys) > 0 {
		out.Code = a.GeneratorKeys[0].AssignedCode
	}
	for _, c := range a.Categories {
		out.Categories = append(out.Categories, c.Name)
	}
	return out
}

// prompt is what the step a run is on asks for, with search narrowing a
// Find step's list.
func (f *flowRunner) prompt(run *models.FlowRun, search string) (FlowPrompt, error) {
	d := &f.flow.Definition
	if run.Step >= len(d.Steps) {
		return FlowPrompt{Kind: flows.KindDone, Done: run.Done}, nil
	}
	step := &d.Steps[run.Step]
	p := FlowPrompt{Step: step.ID, Kind: step.Kind, Title: flows.Render(step.Title, run.Values), Text: flows.Render(step.Text, run.Values)}
	var asset *models.AssetWithDetails
	if id := run.Values[flows.ValueAssetID]; id != "" {
		if a, err := f.s.store.GetAssetByID(id); err == nil {
			asset = a
			fa := flowAsset(a)
			p.Asset = &fa
		}
	}
	for _, s := range d.Steps[:run.Step] {
		if s.Kind == flows.KindLabel && s.Label != nil && s.Label.Mode == flows.LabelShow && s.When.Holds(run.Values) && asset != nil {
			p.ShowLabel, p.LabelTemplateID = true, s.Label.TemplateID
			if p.LabelTemplateID == "" {
				p.LabelTemplateID = asset.LabelTemplate.TemplateID
			}
		}
	}
	switch step.Kind {
	case flows.KindChooseCategory:
		ids, err := f.offered(step)
		if err != nil {
			return p, err
		}
		fc, err := f.s.flowCategories()
		if err != nil {
			return p, err
		}
		for _, id := range ids {
			c := fc.byID[id]
			p.Categories = append(p.Categories, FlowChoice{ID: id, Name: c.Name, ColorHex: c.ColorHex})
		}
	case flows.KindForm:
		for _, q := range step.Questions {
			q.Default = flows.Render(q.Default, run.Values)
			p.Questions = append(p.Questions, q)
		}
	case flows.KindFind:
		p.FindBy = step.FindBy
		listed := false
		for _, by := range step.FindBy {
			listed = listed || by == flows.FindList || (by == flows.FindSearch && search != "")
		}
		if listed {
			found, err := f.candidates(step, run.Values, search)
			if err != nil {
				return p, err
			}
			overdue, err := f.s.store.OverdueFilings(time.Now())
			if err != nil {
				return p, err
			}
			since := map[string]string{}
			for _, list := range overdue {
				for _, o := range list {
					since[o.AssetID] = o.Until
				}
			}
			for i := range found {
				if i == maxFlowAssets {
					break
				}
				fa := flowAsset(&found[i])
				fa.Overdue = since[fa.ID]
				p.Assets = append(p.Assets, fa)
			}
		}
	case flows.KindCreate:
		p.AskPlace = step.Location != nil && step.Location.Mode == flows.PlaceScan
	case flows.KindLink:
		if step.Find == nil {
			// Linking to what the flow names, left by a failure: answering
			// it tries again.
			p.Coming = f.coming(run)
			break
		}
		if err := f.linkPrompt(&p, step, run, asset, search); err != nil {
			return p, err
		}
	case flows.KindConfirm:
		p.Coming = f.coming(run)
	case flows.KindDone:
		p.Done = run.Done
	default:
		// A step that asks nothing, left by a failure: answering it tries
		// again.
		p.Coming = f.coming(run)
	}
	return p, nil
}

// coming says what the steps after the one a run is on will do, up to the
// next that asks something.
func (f *flowRunner) coming(run *models.FlowRun) []string {
	d := &f.flow.Definition
	v := run.Values
	out := []string{}
	start := run.Step
	if start < len(d.Steps) && d.Steps[start].Kind == flows.KindConfirm {
		start++
	}
	for i := d.Next(start, v); i < len(d.Steps); i = d.Next(i+1, v) {
		s := &d.Steps[i]
		if !s.Auto() {
			break
		}
		switch s.Kind {
		case flows.KindCreate:
			if s.Code != nil {
				out = append(out, fmt.Sprintf("File %s in %s, with the next code after %s.", flows.Render(s.Name, v), v[flows.ValueCategory], s.Code.Like))
			} else {
				out = append(out, fmt.Sprintf("File %s in %s.", flows.Render(s.Name, v), v[flows.ValueCategory]))
			}
		case flows.KindLabel:
			switch {
			case s.Label == nil || s.Label.Mode == flows.LabelShow:
				out = append(out, "Show its label.")
			case s.Label.Mode == flows.LabelQueue:
				out = append(out, "Add its label to the print queue.")
			default:
				out = append(out, "Print its label.")
			}
		case flows.KindSetFields:
			if line := f.describeSetFields(i, v); line != "" {
				out = append(out, line)
			}
		case flows.KindChange:
			for _, c := range s.Changes[run.Progress[s.ID]:] {
				out = append(out, describeChange(c, v))
			}
		case flows.KindLink:
			out = append(out, f.describeLink(s, run)...)
		}
	}
	return out
}

// linkPrompt fills in what a Link step the runner finds for asks (#264):
// how the link reads, what it has linked so far, the ways to find and, by
// list or search, what it may link to.
func (f *flowRunner) linkPrompt(p *FlowPrompt, step *flows.Step, run *models.FlowRun, asset *models.AssetWithDetails, search string) error {
	t, err := f.relationType(step)
	if err != nil {
		// Saying why is the answer's to do; the prompt shows what it can.
		t = &models.RelationType{}
	}
	p.Relation = t.InverseName
	if step.Outgoing || t.IsSymmetric {
		p.Relation = t.Name
	}
	p.FindBy, p.Repeat, p.Required = step.Find.FindBy, step.Repeat, step.Required
	if step.AllowCreate {
		fc, err := f.s.flowCategories()
		if err != nil {
			return err
		}
		p.CreateIn = fc.name(step.CreateCategory)
	}
	for _, l := range run.Linked[step.ID] {
		p.Linked = append(p.Linked, FlowAsset{ID: l.ID, Name: l.Name, Categories: []string{}})
	}
	// Linking the asset by a single type, at its far end, moves it out of
	// what holds it now.
	if asset != nil && t.IsSingle && !step.Outgoing && !t.IsSymmetric {
		for _, l := range asset.Links {
			if l.TypeID == t.ID && !l.Outgoing {
				p.Moves = l.Asset.Name
			}
		}
	}
	listed := false
	for _, by := range step.Find.FindBy {
		listed = listed || by == flows.FindList || (by == flows.FindSearch && search != "")
	}
	if !listed {
		return nil
	}
	found, err := f.linkCandidates(step, run.Values, search)
	if err != nil {
		return err
	}
	linked := map[string]bool{}
	for _, l := range run.Linked[step.ID] {
		linked[l.ID] = true
	}
	for i := range found {
		if len(p.Assets) == maxFlowAssets {
			break
		}
		if !linked[found[i].Asset.ID] {
			p.Assets = append(p.Assets, flowAsset(&found[i]))
		}
	}
	return nil
}

// describeLink says what a Link step to assets the flow names will link,
// each in a line, of those it has yet to: "Link Drill: contained in Kit
// 3.", and, for a link of a single type, what that moves out of where.
func (f *flowRunner) describeLink(s *flows.Step, run *models.FlowRun) []string {
	t, err := f.relationType(s)
	if err != nil {
		return nil
	}
	this, err := f.s.store.GetAssetByID(run.Values[flows.ValueAssetID])
	if err != nil {
		return nil
	}
	label := t.InverseName
	if s.Outgoing || t.IsSymmetric {
		label = t.Name
	}
	done := map[string]bool{}
	for _, l := range run.Linked[s.ID] {
		done[l.ID] = true
	}
	var out []string
	for _, id := range s.Assets {
		that, err := f.s.store.GetAssetByID(id)
		if err != nil || done[id] {
			continue
		}
		line := fmt.Sprintf("Link %s: %s %s.", this.Asset.Name, label, that.Asset.Name)
		if who, from := moving(t, s.Outgoing, this, that); who != "" {
			line += fmt.Sprintf(" This moves %s out of %s.", who, from)
		}
		out = append(out, line)
	}
	return out
}

// describeSetFields says what the Set fields step at i will set, by the
// fields' labels: on the asset to be filed, or the asset found or filed.
func (f *flowRunner) describeSetFields(i int, v flows.Values) string {
	d := &f.flow.Definition
	s := &d.Steps[i]
	labels := map[string]string{}
	if all, err := f.s.store.ListFields(); err == nil {
		for _, fd := range all {
			labels[fd.Key] = fd.Label
		}
	}
	var set []string
	for _, row := range s.Fields {
		val := strings.TrimSpace(flows.Render(row.Value, v))
		if val == "" {
			continue
		}
		label := labels[row.Field]
		if label == "" {
			label = row.Field
		}
		set = append(set, fmt.Sprintf("%s: %s", label, val))
	}
	if s.Photo != "" && flows.Render(s.Photo, v) != "" {
		set = append(set, "its photo")
	}
	if len(set) == 0 {
		return ""
	}
	if d.SetsOn(i) == flows.OnNew {
		return fmt.Sprintf("Give it %s.", strings.Join(set, "; "))
	}
	name := v[flows.ValueAsset]
	if name == "" {
		name = "it"
	}
	return fmt.Sprintf("Update %s: %s.", name, strings.Join(set, "; "))
}

func describeChange(c flows.Change, v flows.Values) string {
	name := v[flows.ValueAsset]
	switch c.Kind {
	case flows.ChangeArchive:
		return fmt.Sprintf("Archive %s: it is taken off the lists.", name)
	case flows.ChangeCondition:
		return fmt.Sprintf("Mark %s %s.", name, strings.ReplaceAll(c.Condition, "_", " "))
	case flows.ChangeBorrow:
		return fmt.Sprintf("Lend %s to %s.", name, v[flows.ValueUser])
	case flows.ChangeReturn:
		return fmt.Sprintf("Return %s.", name)
	case flows.ChangePlace:
		return fmt.Sprintf("Move %s to its new place.", name)
	case flows.ChangeCategory:
		return fmt.Sprintf("Move %s to another category.", name)
	case flows.ChangeHook:
		return fmt.Sprintf("Trigger %s on %s.", c.Hook, name)
	}
	return ""
}

// runView answers with a run and its prompt, and with why an answer was
// refused, if it was, at its status.
func (s *Server) runView(w http.ResponseWriter, f *flowRunner, run *models.FlowRun, search string, stepErr error, ok int) {
	p, err := f.prompt(run, search)
	if err != nil {
		writeServerError(w, err, "read the run")
		return
	}
	view := FlowRunView{Run: run, Flow: f.flow.Slug, Prompt: p, Progress: progressOf(&f.flow.Definition, run)}
	status := ok
	if stepErr != nil {
		var fe *flowError
		if !errors.As(stepErr, &fe) {
			writeServerError(w, stepErr, "run the step")
			return
		}
		status, view.Error = fe.Status, fe.Message
	}
	writeJSON(w, status, view)
}

// writeFlowError answers with a flow's refusal, or a server error.
func writeFlowError(w http.ResponseWriter, err error, action string) {
	var fe *flowError
	if errors.As(err, &fe) {
		writeJSONError(w, fe.Status, fe.Message)
		return
	}
	writeServerError(w, err, action)
}

// StartFlowRequest starts a run, optionally from an asset: a flow whose
// first step is a Find then starts with it found.
type StartFlowRequest struct {
	AssetID string `json:"asset_id,omitempty"`
}

// handleStartFlowRun starts a run of a flow: POST /api/v1/flows/{slug}/runs
func (s *Server) handleStartFlowRun(w http.ResponseWriter, r *http.Request) {
	f, ok := s.flowFor(w, r)
	if !ok {
		return
	}
	var req StartFlowRequest
	if r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "Invalid request body")
			return
		}
	}
	runner := &flowRunner{s: s, r: r, flow: f}
	if req.AssetID != "" && runner.firstFind() == nil {
		writeJSONError(w, http.StatusBadRequest, "This flow does not start by finding something")
		return
	}
	run, err := runner.startRun()
	if run == nil {
		writeFlowError(w, err, "start the run")
		return
	}
	if req.AssetID != "" && err == nil {
		// Found already: answer its Find with it.
		var found *models.FlowRun
		found, err = runner.answer(run, FlowAnswer{Step: f.Definition.Steps[run.Step].ID, AssetID: req.AssetID, given: true})
		if found != nil {
			run = found
		}
	}
	s.runView(w, runner, run, "", err, http.StatusCreated)
}

// ownsRun reports whether a run is the requester's own: the person's who
// started it, or the kiosk's (#412). Nobody else's is.
func ownsRun(ctx context.Context, run *models.FlowRun) bool {
	if u := CurrentUser(ctx); u != nil {
		return run.UserID != "" && run.UserID == u.ID
	}
	if k := CurrentKiosk(ctx); k != nil {
		return run.TokenID != "" && run.TokenID == k.ID
	}
	return false
}

// runFor reads a run of the flow at the request's address, if it is the
// requester's own; any other is not found.
func (s *Server) runFor(w http.ResponseWriter, r *http.Request) (*flowRunner, *models.FlowRun, bool) {
	f, ok := s.flowFor(w, r)
	if !ok {
		return nil, nil, false
	}
	run, err := s.store.GetFlowRun(r.PathValue("id"))
	if errors.Is(err, store.ErrFlowRunNotFound) || (err == nil && (run.FlowID != f.ID || !ownsRun(r.Context(), run))) {
		writeJSONError(w, http.StatusNotFound, "This run is over; start again")
		return nil, nil, false
	}
	if err != nil {
		writeServerError(w, err, "read the run")
		return nil, nil, false
	}
	return &flowRunner{s: s, r: r, flow: f}, run, true
}

// handleGetFlowRun reads a run, and what its step asks; search narrows a
// Find step's list: GET /api/v1/flows/{slug}/runs/{id}?search=
func (s *Server) handleGetFlowRun(w http.ResponseWriter, r *http.Request) {
	if runner, run, ok := s.runFor(w, r); ok {
		s.runView(w, runner, run, r.URL.Query().Get("search"), nil, http.StatusOK)
	}
}

// handleAnswerFlowRun answers the step a run is on:
// POST /api/v1/flows/{slug}/runs/{id}. A refused answer is answered with
// its status, why, and the run as it is.
func (s *Server) handleAnswerFlowRun(w http.ResponseWriter, r *http.Request) {
	runner, run, ok := s.runFor(w, r)
	if !ok {
		return
	}
	var a FlowAnswer
	if err := json.NewDecoder(r.Body).Decode(&a); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	after, err := runner.answer(run, a)
	if after == nil {
		writeFlowError(w, err, "answer the step")
		return
	}
	if after.Finished && err == nil {
		// Its work done, it is kept only to show; the next person starts
		// a new one.
		defer func() { _ = s.store.DeleteFlowRun(after.ID) }()
	}
	s.runView(w, runner, after, "", err, http.StatusOK)
}

// handleEndFlowRun gives a run up: DELETE /api/v1/flows/{slug}/runs/{id}
func (s *Server) handleEndFlowRun(w http.ResponseWriter, r *http.Request) {
	_, run, ok := s.runFor(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteFlowRun(run.ID); err != nil {
		writeServerError(w, err, "end the run")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Run ended"})
}

// flowURL is the address of a flow's pages, /f/<slug>, on this server: under
// its configured base URL, or the one the request came to.
func (s *Server) flowURL(r *http.Request, slug string) string {
	base := strings.TrimRight(s.cfg.Server.BaseURL, "/")
	if base == "" {
		scheme := "http"
		if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
			scheme = "https"
		}
		base = scheme + "://" + r.Host
	}
	return base + "/f/" + url.PathEscape(slug)
}

// handleFlowQR draws the QR code of a flow's address, for its poster:
// GET /api/v1/flows/{slug}/qr.svg
func (s *Server) handleFlowQR(w http.ResponseWriter, r *http.Request) {
	f, ok := s.flowFor(w, r)
	if !ok {
		return
	}
	g, err := generators.Lookup(generators.TypeQR)
	if err == nil {
		var sym generators.Symbol
		if sym, err = g.Encode(s.flowURL(r, f.Slug), ""); err == nil {
			w.Header().Set("Content-Type", "image/svg+xml")
			w.Header().Set("Cache-Control", "no-cache")
			_, _ = w.Write(symbolSVG(sym))
			return
		}
	}
	writeServerError(w, err, "draw the flow's code")
}

// symbolSVG draws a barcode's modules as an SVG, dark on light, with its
// quiet zone, one unit a module, to be scaled as the page needs.
func symbolSVG(sym generators.Symbol) []byte {
	q := sym.QuietZone
	w, h := sym.Cols+2*q, sym.Rows+2*q
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges"><rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="`, w, h, w, h)
	for y := 0; y < sym.Rows; y++ {
		for x := 0; x < sym.Cols; x++ {
			if sym.Dark[y*sym.Cols+x] {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x+q, y+q)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return []byte(b.String())
}

// FlowLink names a flow to start.
type FlowLink struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// flowsFrom lists the flows the request may start from an asset
// (docs/flows.md): those turned on whose first step is a Find that would find it, so
// that starting one skips the finding.
func (s *Server) flowsFrom(r *http.Request, a *models.AssetWithDetails) ([]FlowLink, error) {
	// A person, or a kiosk: whoever may start a run (#412).
	if (CurrentUser(r.Context()) == nil && CurrentKiosk(r.Context()) == nil) || !HasPermission(r.Context(), rbac.PermFlowsRun) {
		return nil, nil
	}
	all, err := s.store.ListFlows()
	if err != nil {
		return nil, err
	}
	out := []FlowLink{}
	for i := range all {
		f := &all[i]
		if !f.Enabled {
			continue
		}
		runner := &flowRunner{s: s, r: r, flow: f}
		step := runner.firstFind()
		if step == nil {
			continue
		}
		found, err := runner.candidates(step, runner.startValues(), "")
		if err != nil {
			return nil, err
		}
		for _, c := range found {
			if c.Asset.ID == a.Asset.ID {
				out = append(out, FlowLink{Slug: f.Slug, Name: f.Name})
				break
			}
		}
	}
	return out, nil
}

// handleAssetFlows lists the flows the requester may start from an asset:
// GET /api/v1/assets/{id}/flows
func (s *Server) handleAssetFlows(w http.ResponseWriter, r *http.Request) {
	a, ok := s.assetFor(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	offered, err := s.flowsFrom(r, a)
	if err != nil {
		writeServerError(w, err, "find the flows that start from it")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"flows": offered})
}

// lendsToItsRunner reports whether a flow has a step that lends the asset
// to whoever runs it.
func lendsToItsRunner(d *flows.Definition) bool {
	for _, s := range d.Steps {
		for _, c := range s.Changes {
			if c.Kind == flows.ChangeBorrow {
				return true
			}
		}
	}
	return false
}
