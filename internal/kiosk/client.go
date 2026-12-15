// Package kiosk runs flows in a terminal (docs/kiosks.md, #413): for a
// machine left in the space with a keyboard and a barcode scanner that
// types, and no browser. It knows nothing of any workflow: it lists the
// flows it may run, asks what each step asks, and shows what was done.
// Everything it does, it does through the API, as the flow pages do.
package kiosk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/flows"
)

// Client is the kiosk's end of the API: who it is, the flows it may run,
// what a code finds, and a run's steps.
type Client struct {
	// Base is the main node's address, such as https://bam.example.org.
	Base string
	// Authorization is the header it presents: "Machine <credential>" for
	// a paired machine holding the kiosk job, or "Bearer <token>" for a
	// person's own token.
	Authorization string
	HTTP          *http.Client
}

// MachineScheme is the Authorization scheme a paired machine presents its
// credential under, to act as its kiosk job (docs/machines.md).
const MachineScheme = "Machine"

// APIError is an answer the server refused with: its status and what it
// said, and, for a run's refused answer, the run as it is.
type APIError struct {
	Status  int
	Message string
	Run     *RunView
}

func (e *APIError) Error() string { return e.Message }

// ErrUnreachable is a request the server never answered: it is down, or
// the network between is.
var ErrUnreachable = errors.New("BAM! could not be reached")

// Me is who the kiosk acts as: a machine, by name, or a person.
type Me struct {
	Kind    string `json:"kind"`
	Machine *struct {
		Name string `json:"name"`
	} `json:"machine"`
	User *struct {
		Name string `json:"name"`
	} `json:"user"`
}

// Name is the name it acts under.
func (m *Me) Name() string {
	switch {
	case m.Machine != nil && m.Machine.Name != "":
		return m.Machine.Name
	case m.User != nil && m.User.Name != "":
		return m.User.Name
	}
	return ""
}

// Flow is a flow as the kiosk lists it.
type Flow struct {
	Slug       string           `json:"slug"`
	Name       string           `json:"name"`
	Enabled    bool             `json:"enabled"`
	Definition flows.Definition `json:"definition"`
}

// FlowLink names a flow that starts from an asset.
type FlowLink struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// Asset is an asset as a run shows it, or offers it to find.
type Asset struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Code       string   `json:"code,omitempty"`
	Categories []string `json:"categories"`
	Overdue    string   `json:"overdue,omitempty"`
}

// Prompt is what the step a run is on asks for, and shows.
type Prompt struct {
	Step       string           `json:"step"`
	Kind       string           `json:"kind"`
	Title      string           `json:"title"`
	Text       string           `json:"text"`
	Categories []Choice         `json:"categories"`
	Questions  []flows.Question `json:"questions"`
	FindBy     []string         `json:"find_by"`
	Assets     []Asset          `json:"assets"`
	AskPlace   bool             `json:"ask_place"`
	Relation   string           `json:"relation"`
	Linked     []Asset          `json:"linked"`
	Repeat     bool             `json:"repeat"`
	Required   bool             `json:"required"`
	CreateIn   string           `json:"create_in"`
	Moves      string           `json:"moves"`
	Coming     []string         `json:"coming"`
	Done       []struct {
		Said string `json:"said"`
	} `json:"done"`
	Asset *Asset `json:"asset"`
}

// Choice is a category to choose.
type Choice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// RunView is a run as the API shows it: where it is, and what it asks.
type RunView struct {
	Run struct {
		ID       string            `json:"id"`
		Finished bool              `json:"finished"`
		Values   map[string]string `json:"values"`
	} `json:"run"`
	Flow     string `json:"flow"`
	Prompt   Prompt `json:"prompt"`
	Progress *struct {
		Step int `json:"step"`
		Of   int `json:"of"`
	} `json:"progress"`
	Error string `json:"error"`
}

// Answer is the answer to the step a run is on.
type Answer struct {
	Step       string            `json:"step"`
	CategoryID string            `json:"category_id,omitempty"`
	Answers    map[string]string `json:"answers,omitempty"`
	AssetID    string            `json:"asset_id,omitempty"`
	Code       string            `json:"code,omitempty"`
	PlaceCode  string            `json:"place_code,omitempty"`
	AssetIDs   []string          `json:"asset_ids,omitempty"`
	Codes      []string          `json:"codes,omitempty"`
	Create     *NewAsset         `json:"create,omitempty"`
	Done       bool              `json:"done,omitempty"`
}

// NewAsset is something new to file and link to, by name.
type NewAsset struct {
	Name string `json:"name"`
}

// Found is what a code finds: the asset, and the flows that start from it.
type Found struct {
	ID    string
	Name  string
	Flows []FlowLink
	// Lines describe it, for the screen: where it is, its condition, its
	// codes and its fields. Empty when the kiosk may not read it.
	Lines []string
}

// do makes one request and reads its answer into out.
func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var payload io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimSuffix(c.Base, "/")+path, payload)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", c.Authorization)
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w: %v", ErrUnreachable, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnreachable, err)
	}
	if resp.StatusCode/100 != 2 {
		e := &APIError{Status: resp.StatusCode}
		var said struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &said) == nil {
			e.Message = said.Error
		}
		if e.Message == "" {
			e.Message = fmt.Sprintf("BAM! answered %d", resp.StatusCode)
		}
		// A run's refused answer comes with the run as it is.
		var view RunView
		if json.Unmarshal(data, &view) == nil && view.Prompt.Kind != "" {
			e.Run = &view
		}
		return e
	}
	if out == nil || len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, out)
}

// Me asks who the kiosk acts as.
func (c *Client) Me(ctx context.Context) (*Me, error) {
	var me Me
	return &me, c.do(ctx, http.MethodGet, "/api/v1/auth/me", nil, &me)
}

// Flows lists the flows it may run.
func (c *Client) Flows(ctx context.Context) ([]Flow, error) {
	var out struct {
		Flows []Flow `json:"flows"`
	}
	return out.Flows, c.do(ctx, http.MethodGet, "/api/v1/flows", nil, &out)
}

// Find looks a code up, or an asset by its ID, and reads what the kiosk
// may of it. Nothing found is an *APIError of status 404.
func (c *Client) Find(ctx context.Context, code string) (*Found, error) {
	var scanned struct {
		Asset struct {
			ID    string     `json:"id"`
			Name  string     `json:"name"`
			Flows []FlowLink `json:"flows"`
		} `json:"asset"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/v1/scan/"+url.PathEscape(code), nil, &scanned); err != nil {
		return nil, err
	}
	f := &Found{ID: scanned.Asset.ID, Name: scanned.Asset.Name, Flows: scanned.Asset.Flows}
	var details struct {
		Asset struct {
			Asset struct {
				Condition     string `json:"condition"`
				ConditionNote string `json:"condition_note"`
			} `json:"asset"`
			Categories []struct {
				Name string `json:"name"`
			} `json:"categories"`
			GeneratorKeys []struct {
				AssignedCode string `json:"assigned_code"`
			} `json:"generator_keys"`
			FieldValues     map[string]string `json:"field_values"`
			EffectiveFields []struct {
				Field struct {
					Key   string `json:"key"`
					Label string `json:"label"`
				} `json:"field"`
			} `json:"effective_fields"`
			Location []struct {
				Name string `json:"name"`
			} `json:"location"`
		} `json:"asset"`
	}
	// What it may scan it may not always read: then its name is all.
	if err := c.do(ctx, http.MethodGet, "/api/v1/assets/"+url.PathEscape(f.ID), nil, &details); err != nil {
		var refused *APIError
		if errors.As(err, &refused) {
			return f, nil
		}
		return nil, err
	}
	a := details.Asset
	var names []string
	for _, cat := range a.Categories {
		names = append(names, cat.Name)
	}
	if len(names) > 0 {
		f.Lines = append(f.Lines, "In "+strings.Join(names, ", "))
	}
	var where []string
	for _, l := range a.Location {
		where = append(where, l.Name)
	}
	if len(where) > 0 {
		f.Lines = append(f.Lines, "Where: "+strings.Join(where, " > "))
	}
	switch a.Asset.Condition {
	case "", "ok":
	default:
		line := "Condition: " + strings.ReplaceAll(a.Asset.Condition, "_", " ")
		if a.Asset.ConditionNote != "" {
			line += " (" + a.Asset.ConditionNote + ")"
		}
		f.Lines = append(f.Lines, line)
	}
	var codes []string
	for _, k := range a.GeneratorKeys {
		codes = append(codes, k.AssignedCode)
	}
	if len(codes) > 0 {
		f.Lines = append(f.Lines, "Code: "+strings.Join(codes, ", "))
	}
	// Its fields, in the order its categories give them.
	for _, ef := range a.EffectiveFields {
		if v := a.FieldValues[ef.Field.Key]; v != "" {
			f.Lines = append(f.Lines, ef.Field.Label+": "+v)
		}
	}
	return f, nil
}

// Start starts a run of a flow, from an asset when one is given.
func (c *Client) Start(ctx context.Context, slug, assetID string) (*RunView, error) {
	var body any
	if assetID != "" {
		body = map[string]string{"asset_id": assetID}
	}
	var v RunView
	return &v, c.do(ctx, http.MethodPost, "/api/v1/flows/"+url.PathEscape(slug)+"/runs", body, &v)
}

// Run reads a run again, narrowing a Find's list by search.
func (c *Client) Run(ctx context.Context, slug, id, search string) (*RunView, error) {
	path := "/api/v1/flows/" + url.PathEscape(slug) + "/runs/" + url.PathEscape(id)
	if search != "" {
		path += "?search=" + url.QueryEscape(search)
	}
	var v RunView
	return &v, c.do(ctx, http.MethodGet, path, nil, &v)
}

// Answer answers the step a run is on.
func (c *Client) Answer(ctx context.Context, slug, id string, a Answer) (*RunView, error) {
	var v RunView
	return &v, c.do(ctx, http.MethodPost, "/api/v1/flows/"+url.PathEscape(slug)+"/runs/"+url.PathEscape(id), a, &v)
}

// GiveUp ends a run.
func (c *Client) GiveUp(ctx context.Context, slug, id string) error {
	return c.do(ctx, http.MethodDelete, "/api/v1/flows/"+url.PathEscape(slug)+"/runs/"+url.PathEscape(id), nil, nil)
}

// Person finds the one person a name, email or user ID names, among those
// the kiosk may choose in a category, and gives their ID.
func (c *Client) Person(ctx context.Context, categoryID, ref string) (id, name string, err error) {
	q := url.Values{"ref": {ref}}
	if categoryID != "" {
		q.Set("category_id", categoryID)
	}
	var out struct {
		People []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"people"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/v1/people/choices?"+q.Encode(), nil, &out); err != nil {
		return "", "", err
	}
	if len(out.People) != 1 {
		return "", "", &APIError{Status: http.StatusNotFound, Message: "No one you may choose here is " + ref}
	}
	return out.People[0].ID, out.People[0].Name, nil
}
