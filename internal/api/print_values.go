package api

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/fieldkey"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/labels"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/printers"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/render"
)

// Printing a label from values, not for an asset (docs/labels.md#values):
// another app's label, such as a visitor's name badge. The values fill the
// template's {{value.<key>}} placeholders, are printed, and are kept
// nowhere.

const (
	// MaxValues caps how many values one label is printed from.
	MaxValues = 32
	// MaxValueLength caps each value, in bytes.
	MaxValueLength = 1000
)

// checkValues checks the values' keys and lengths, answering w itself when
// they will not do.
func checkValues(w http.ResponseWriter, values map[string]string) bool {
	if len(values) > MaxValues {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("values may hold at most %d keys", MaxValues))
		return false
	}
	for _, key := range sortedKeys(values) {
		if !fieldkey.Valid(key) || strings.TrimSpace(key) != key {
			writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("value key %q must be 1-64 of a-z, 0-9 and _", key))
			return false
		}
		v := values[key]
		if !utf8.ValidString(v) || len(v) > MaxValueLength {
			writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("value %q must be valid UTF-8 of at most %d bytes", key, MaxValueLength))
			return false
		}
	}
	return true
}

// renderValuesJob renders the label t prints from req.Values, its copies,
// for plan's printer, answering w itself when it cannot: t must bind
// nothing only an asset fills, and its values exactly those given.
func (s *Server) renderValuesJob(w http.ResponseWriter, r *http.Request, plan printers.Plan, t *labels.Template, req PrintRequest, tags *tagWriter) ([]byte, int, bool) {
	if part := t.AssetPart(); part != "" {
		writeJSONError(w, http.StatusUnprocessableEntity, fmt.Sprintf("This template's labels are for assets (it draws %s), so it cannot be printed from values", part))
		return nil, 0, false
	}
	// A tag is written with an asset's code; a label from values has none.
	if tags != nil {
		writeJSONError(w, http.StatusUnprocessableEntity, "This printer writes an RFID tag into each label from an asset's code, so it cannot print a label from values")
		return nil, 0, false
	}
	wanted := t.ValueKeys()
	var missing, unknown []string
	for _, key := range wanted {
		if _, ok := req.Values[key]; !ok {
			missing = append(missing, key)
		}
	}
	for _, key := range sortedKeys(req.Values) {
		if !contains(wanted, key) {
			unknown = append(unknown, key)
		}
	}
	if len(missing) > 0 {
		writeJSONError(w, http.StatusUnprocessableEntity, fmt.Sprintf("The template needs values it was not given: %s", strings.Join(missing, ", ")))
		return nil, 0, false
	}
	if len(unknown) > 0 {
		writeJSONError(w, http.StatusUnprocessableEntity, fmt.Sprintf("The template has no place for these values: %s", strings.Join(unknown, ", ")))
		return nil, 0, false
	}

	data := labels.Data{BaseURL: s.cfg.Server.BaseURL, Codes: map[string]string{}, Fields: map[string]string{}, Values: req.Values}
	scene, err := render.Layout(t, data, s.newLabelImages(r.Context()))
	var le *render.LayoutError
	if errors.As(err, &le) {
		writeJSON(w, http.StatusUnprocessableEntity, ErrorResponse{Error: "Label cannot be rendered",
			Details: []LabelProblem{{Path: le.Path, Message: le.Message}}})
		return nil, 0, false
	}
	if err != nil {
		writeServerError(w, err, "render the label")
		return nil, 0, false
	}
	if scene.Parts() > maxBatchParts {
		writeJSONError(w, http.StatusUnprocessableEntity, fmt.Sprintf(
			"This label is too detailed to produce (over %d shapes)", maxBatchParts))
		return nil, 0, false
	}
	job := newLabelJob(plan)
	job.add(scene, req.Copies, "")
	encoded, err := job.encode()
	if err != nil {
		writeServerError(w, err, "encode print job")
		return nil, 0, false
	}
	return encoded, job.len(), true
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
