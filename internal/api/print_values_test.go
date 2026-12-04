package api

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/archive"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/labels"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/printers/brotherql"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/render"
)

// A visitor's badge, as another app prints one (docs/labels.md#values): a
// name, and a pass as a QR code. The same size as landscapeTemplate, so it
// fits the same roll.
const badgeTemplate = `{"id":"badge","name":"Badge","units":"mm","width":90,"height":29,"dpi":300,"elements":[
  {"type":"generator","generator_type":"qr","x":3,"y":3,"width":23,"height":23,"content_binding":"{{value.pass}}"},
  {"type":"text","x":28,"y":4,"width":58,"height":10,"font_size":16,"font_weight":"bold","content_binding":"Hello, {{value.name}}"}]}`

// The visitor's name: written nowhere in this file but the request, so
// finding it anywhere in the instance means the print kept it.
const visitorName = "Ada Visitor-7QX"

func badgeScene(t *testing.T, srv *Server, values map[string]string) *render.Scene {
	t.Helper()
	tpl, err := labels.Parse([]byte(badgeTemplate))
	if err != nil {
		t.Fatal(err)
	}
	scene, err := render.Layout(tpl, labels.Data{BaseURL: srv.cfg.Server.BaseURL, Values: values}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return scene
}

func TestPrintALabelFromValues(t *testing.T) {
	srv, admin, _ := setupTestServer(t)
	cookie := sessionCookie(t, srv, admin.ID)
	ql := newFakeQL(t)
	printerID := createPrinter(t, srv, cookie, ql.port(), "dk-11201")
	badge := createTemplate(t, srv, cookie, badgeTemplate)

	body := `{"template_id":"` + badge + `","copies":2,"values":{"name":"` + visitorName + `","pass":"PASS-0001"}}`
	rec := doJSON(t, srv, cookie, http.MethodPost, "/api/v1/printers/"+printerID+"/print", body)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"labels":2`) {
		t.Fatalf("print: got %d %s", rec.Code, rec.Body.String())
	}
	jobs := ql.waitForJobs(t, 1, 3*time.Second)
	if len(jobs) != 1 {
		t.Fatalf("printer received %d jobs, want 1", len(jobs))
	}
	pages, err := brotherql.DecodeJob(jobs[0])
	if err != nil || len(pages) != 2 {
		t.Fatalf("job: %d pages, %v; want 2", len(pages), err)
	}

	// Each page is the label laid out with the values given...
	media, _ := brotherql.LookupMedia("dk-11201")
	want := media.Prepare(badgeScene(t, srv, map[string]string{"name": visitorName, "pass": "PASS-0001"}).Raster(true), brotherql.Placement{Rotate: true})
	for i, page := range pages {
		if got := brotherql.PageImage(media, page); !bytes.Equal(got.Pix, want.Pix) {
			t.Errorf("page %d is not the badge with its values", i)
		}
	}
	// ...and not the same label with others: the values reached it.
	other := media.Prepare(badgeScene(t, srv, map[string]string{"name": "Someone Else", "pass": "PASS-0002"}).Raster(true), brotherql.Placement{Rotate: true})
	if bytes.Equal(other.Pix, want.Pix) {
		t.Fatal("the badge looks the same whatever its values")
	}

	// Kept nowhere: a backup of the whole instance, secrets and all, holds
	// the template it printed from but not the values printed.
	backup := instanceText(t, srv)
	if !strings.Contains(backup, `"Badge"`) {
		t.Fatal("the backup does not hold the template either; the check proves nothing")
	}
	for _, kept := range []string{visitorName, "PASS-0001"} {
		if strings.Contains(backup, kept) {
			t.Errorf("the instance kept %q after printing it", kept)
		}
	}
}

// instanceText is every row and file of srv's instance, as a backup holds
// them, uncompressed.
func instanceText(t *testing.T, srv *Server) string {
	t.Helper()
	raw := writeArchive(t, srv, archive.Options{Secrets: true, Conversations: true})
	gz, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	var all strings.Builder
	for {
		_, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		all.Write(b)
	}
	return all.String()
}

func TestPrintFromValuesRefusesBeforeSendingAnything(t *testing.T) {
	srv, admin, _ := setupTestServer(t)
	cookie := sessionCookie(t, srv, admin.ID)
	ql := newFakeQL(t)
	printerID := createPrinter(t, srv, cookie, ql.port(), "dk-11201")
	badge := createTemplate(t, srv, cookie, badgeTemplate)
	forAssets := createTemplate(t, srv, cookie, landscapeTemplate)
	asset, _ := srv.store.CreateAsset("Drill", nil, nil, nil)

	cases := []struct {
		name, body string
		want       int
		contains   string
	}{
		{"assets and values", `{"template_id":"` + badge + `","asset_ids":["` + asset.Asset.ID + `"],"values":{"name":"A","pass":"P"}}`,
			http.StatusBadRequest, "not both"},
		{"a value missing", `{"template_id":"` + badge + `","values":{"name":"A"}}`,
			http.StatusUnprocessableEntity, "not given: pass"},
		{"a value it has no place for", `{"template_id":"` + badge + `","values":{"name":"A","pass":"P","extra":"x"}}`,
			http.StatusUnprocessableEntity, "no place for these values: extra"},
		{"a template for assets", `{"template_id":"` + forAssets + `","values":{"name":"A"}}`,
			http.StatusUnprocessableEntity, "are for assets (it draws {{asset."},
		{"a malformed key", `{"template_id":"` + badge + `","values":{"Name":"A","pass":"P"}}`,
			http.StatusBadRequest, "must be 1-64 of a-z, 0-9 and _"},
		{"a value too long", `{"template_id":"` + badge + `","values":{"name":"` + strings.Repeat("a", MaxValueLength+1) + `","pass":"P"}}`,
			http.StatusBadRequest, "at most 1000 bytes"},
		{"too many copies", `{"template_id":"` + badge + `","copies":21,"values":{"name":"A","pass":"P"}}`,
			http.StatusBadRequest, "copies must be"},
		{"an empty code", `{"template_id":"` + badge + `","values":{"name":"A","pass":""}}`,
			http.StatusUnprocessableEntity, "Label cannot be rendered"},
	}
	many := make([]string, MaxValues+1)
	for i := range many {
		many[i] = fmt.Sprintf(`"k%d":"v"`, i)
	}
	cases = append(cases, struct {
		name, body string
		want       int
		contains   string
	}{"too many values", `{"template_id":"` + badge + `","values":{` + strings.Join(many, ",") + `}}`, http.StatusBadRequest, "at most 32 keys"})
	for _, c := range cases {
		rec := doJSON(t, srv, cookie, http.MethodPost, "/api/v1/printers/"+printerID+"/print", c.body)
		if rec.Code != c.want || !strings.Contains(rec.Body.String(), c.contains) {
			t.Errorf("%s: got %d %s", c.name, rec.Code, rec.Body.String())
		}
	}

	// Too detailed to produce, as a batch of assets' labels can be.
	saved := maxBatchParts
	t.Cleanup(func() { maxBatchParts = saved })
	maxBatchParts = 1
	rec := doJSON(t, srv, cookie, http.MethodPost, "/api/v1/printers/"+printerID+"/print", `{"template_id":"`+badge+`","values":{"name":"A","pass":"P"}}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "too detailed") {
		t.Errorf("over the bound: got %d %s", rec.Code, rec.Body.String())
	}
	maxBatchParts = saved

	if jobs := ql.waitForJobs(t, 1, 200*time.Millisecond); len(jobs) != 0 {
		t.Errorf("printer received %d jobs from refused requests", len(jobs))
	}
}

// A printer that writes an RFID tag into each label writes it from an
// asset's code; a label from values has none, so it is refused there.
func TestPrintFromValuesRefusesAPrinterWritingTags(t *testing.T) {
	srv, admin, _ := setupTestServer(t)
	cookie := sessionCookie(t, srv, admin.ID)
	zt := newFakeQL(t)
	tagging := `{"name":"ZT411 RFID","driver":"zpl","model":"Zebra ZT411 203 DPI","connection":{"type":"tcp","address":"127.0.0.1:` + strconv.Itoa(zt.port()) + `"},"media":"2x1","options":{"rfid":%t}}`
	badge := createTemplate(t, srv, cookie, `{"id":"zt2x1","name":"ZT 2x1","units":"in","width":2,"height":1,"dpi":203,"elements":[
  {"type":"text","x":0.1,"y":0.2,"width":1.8,"height":0.4,"font_size":10,"content_binding":"{{value.name}}"}]}`)
	printTo := func(rfid bool) *httptest.ResponseRecorder {
		rec := doJSON(t, srv, cookie, http.MethodPost, "/api/v1/printers", strings.Replace(fmt.Sprintf(tagging, rfid), "ZT411 RFID", fmt.Sprintf("ZT411 %t", rfid), 1))
		if rec.Code != http.StatusCreated {
			t.Fatalf("creating printer: %d %s", rec.Code, rec.Body)
		}
		var created struct {
			Printer models.Printer `json:"printer"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &created)
		return doJSON(t, srv, cookie, http.MethodPost, "/api/v1/printers/"+created.Printer.ID+"/print", `{"template_id":"`+badge+`","values":{"name":"A"}}`)
	}
	if rec := printTo(true); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "writes an RFID tag") {
		t.Errorf("writing tags: got %d %s", rec.Code, rec.Body)
	}
	if jobs := zt.waitForJobs(t, 1, 200*time.Millisecond); len(jobs) != 0 {
		t.Fatalf("the printer writing tags received %d jobs", len(jobs))
	}
	// The same printer not writing tags prints it.
	if rec := printTo(false); rec.Code != http.StatusOK {
		t.Errorf("not writing tags: got %d %s", rec.Code, rec.Body)
	}
}

// A template printed from values has no label for an asset, on any route
// that makes assets' labels; the editor still previews it, with
// placeholders.
func TestATemplateFromValuesIsNoAssetsLabel(t *testing.T) {
	srv, admin, _ := setupTestServer(t)
	cookie := sessionCookie(t, srv, admin.ID)
	ql := newFakeQL(t)
	printerID := createPrinter(t, srv, cookie, ql.port(), "dk-11201")
	badge := createTemplate(t, srv, cookie, badgeTemplate)
	forAssets := createTemplate(t, srv, cookie, landscapeTemplate)
	asset, _ := srv.store.CreateAsset("Drill", nil, nil, nil)
	ids := `["` + asset.Asset.ID + `"]`

	rec := doJSON(t, srv, cookie, http.MethodPost, "/api/v1/printers/"+printerID+"/print", `{"template_id":"`+badge+`","asset_ids":`+ids+`}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "printed from values ({{value.") {
		t.Errorf("print for an asset: got %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, srv, cookie, http.MethodPost, "/api/v1/labels/export", `{"template_id":"`+badge+`","format":"pdf","asset_ids":`+ids+`}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "printed from values") {
		t.Errorf("export: got %d %s", rec.Code, rec.Body.String())
	}

	// Not offered for assets; the template for assets still is.
	rec = doJSON(t, srv, cookie, http.MethodPost, "/api/v1/labels/options", `{"asset_ids":`+ids+`}`)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"`+badge+`"`) || !strings.Contains(rec.Body.String(), `"`+forAssets+`"`) {
		t.Errorf("options: got %d %s", rec.Code, rec.Body.String())
	}

	cat, err := srv.store.CreateCategory("Tools", nil, "", false, false)
	if err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, srv, cookie, http.MethodPut, "/api/v1/categories/"+cat.ID+"/label-template", `{"label_template_ids":["`+badge+`"]}`)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "cannot be a category's label") {
		t.Errorf("category's label: got %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, srv, cookie, http.MethodPut, "/api/v1/categories/"+cat.ID+"/label-template", `{"label_template_ids":["`+forAssets+`"]}`)
	if rec.Code != http.StatusOK {
		t.Errorf("a template for assets as the category's label: got %d %s", rec.Code, rec.Body.String())
	}

	// The editor previews it with each value's key in brackets, with an
	// asset chosen or without.
	for _, assetID := range []string{"", asset.Asset.ID} {
		rec = doJSON(t, srv, cookie, http.MethodPost, "/api/v1/templates/preview", `{"format":"json","asset_id":"`+assetID+`","template":`+badgeTemplate+`}`)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"value":"Hello, [name]"`) {
			t.Errorf("preview with asset %q: got %d %s", assetID, rec.Code, rec.Body.String())
		}
	}

	if jobs := ql.waitForJobs(t, 1, 200*time.Millisecond); len(jobs) != 0 {
		t.Errorf("printer received %d jobs from refused requests", len(jobs))
	}
}
