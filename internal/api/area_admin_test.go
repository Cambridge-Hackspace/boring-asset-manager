package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/rbac"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/store"
)

// areaFixture is two areas, tools and fiber, each a category with one
// beneath it, and an admin of the tools area alone, who reads everything.
type areaFixture struct {
	srv                          *Server
	st                           *store.Store
	tools, fiber                 *models.Scope
	toolsCat, toolsSub, fiberCat *models.Category
	areaAdmin, everywhere        *http.Cookie
}

func newAreaFixture(t *testing.T, perms ...string) *areaFixture {
	t.Helper()
	srv, admin, _ := setupTestServer(t)
	st := srv.store
	f := &areaFixture{srv: srv, st: st, everywhere: sessionCookie(t, srv, admin.ID)}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var err error
	f.tools, err = st.CreateScope("tools")
	must(err)
	f.fiber, err = st.CreateScope("fiber")
	must(err)
	top := func(name string, sc *models.Scope) *models.Category {
		t.Helper()
		c, err := st.CreateCategoryFrom(store.CategoryInput{Name: name})
		must(err)
		_, err = st.SetCategoryScopes(c.ID, []string{sc.ID})
		must(err)
		return c
	}
	f.toolsCat, f.fiberCat = top("Tools", f.tools), top("Fiber", f.fiber)
	f.toolsSub, err = st.CreateCategoryFrom(store.CategoryInput{Name: "Drills", ParentID: &f.toolsCat.ID})
	must(err)
	area, err := st.CreateRole(store.RoleInput{Name: "Area admin", Permissions: perms})
	must(err)
	readers, err := st.CreateRole(store.RoleInput{Name: "Readers", Permissions: []string{rbac.PermAssetsRead}})
	must(err)
	u, err := st.CreateNamedUser("area@hackspace.org", "Area", "UserSecret123!", true)
	must(err)
	must(st.SetUserRoleAssignments(u.ID, []models.RoleAssignment{{RoleID: area.ID, ScopeIDs: []string{f.tools.ID}}, {RoleID: readers.ID}}))
	f.areaAdmin = sessionCookie(t, srv, u.ID)
	return f
}

func (f *areaFixture) expect(t *testing.T, what string, cookie *http.Cookie, method, path, body string, want int) {
	t.Helper()
	if rec := doJSON(t, f.srv, cookie, method, path, body); rec.Code != want {
		t.Errorf("%s: %d, want %d: %s", what, rec.Code, want, rec.Body)
	}
}

// TestAnAreaAdminManagesTheirCategories: categories.manage given in tools
// reaches the tools categories, its own and the one beneath it, and
// nothing outside them, nor what every area shares (#442).
func TestAnAreaAdminManagesTheirCategories(t *testing.T) {
	f := newAreaFixture(t, rbac.PermCategoriesManage)
	a := f.areaAdmin
	cat := func(id string) string { return "/api/v1/categories/" + id }

	// Their own, and the one beneath it.
	f.expect(t, "edit the tools category", a, http.MethodPut, cat(f.toolsCat.ID), `{"name":"Tools and more"}`, http.StatusOK)
	f.expect(t, "edit the drills beneath it", a, http.MethodPut, cat(f.toolsSub.ID), `{"name":"Drills","parent_id":"`+f.toolsCat.ID+`"}`, http.StatusOK)
	f.expect(t, "a category under tools", a, http.MethodPost, "/api/v1/categories", `{"name":"Saws","parent_id":"`+f.toolsCat.ID+`"}`, http.StatusCreated)
	f.expect(t, "copy the drills, beside them", a, http.MethodPost, cat(f.toolsSub.ID)+"/clone", `{}`, http.StatusCreated)
	f.expect(t, "review states on tools", a, http.MethodPut, cat(f.toolsCat.ID)+"/review", `{"enabled":true}`, http.StatusOK)

	// Outside them: refused, and nothing changes.
	f.expect(t, "edit the fiber category", a, http.MethodPut, cat(f.fiberCat.ID), `{"name":"Mine now"}`, http.StatusForbidden)
	f.expect(t, "archive the fiber category", a, http.MethodDelete, cat(f.fiberCat.ID), "", http.StatusForbidden)
	f.expect(t, "a category under fiber", a, http.MethodPost, "/api/v1/categories", `{"name":"Wool","parent_id":"`+f.fiberCat.ID+`"}`, http.StatusForbidden)
	f.expect(t, "a category at the top", a, http.MethodPost, "/api/v1/categories", `{"name":"Loose"}`, http.StatusForbidden)
	f.expect(t, "move the drills under fiber", a, http.MethodPut, cat(f.toolsSub.ID), `{"name":"Drills","parent_id":"`+f.fiberCat.ID+`"}`, http.StatusForbidden)
	f.expect(t, "move the drills to the top", a, http.MethodPut, cat(f.toolsSub.ID), `{"name":"Drills"}`, http.StatusForbidden)
	f.expect(t, "copy the tools category, at the top", a, http.MethodPost, cat(f.toolsCat.ID)+"/clone", `{}`, http.StatusForbidden)
	f.expect(t, "link tools to fiber", a, http.MethodPut, cat(f.toolsCat.ID)+"/links", `{"implies":["`+f.fiberCat.ID+`"]}`, http.StatusForbidden)
	if c, _ := f.st.GetCategoryByID(f.fiberCat.ID); c.Name != "Fiber" {
		t.Errorf("the fiber category was changed: %q", c.Name)
	}
	if c, _ := f.st.GetCategoryByID(f.toolsSub.ID); c.ParentID == nil || *c.ParentID != f.toolsCat.ID {
		t.Errorf("the drills were moved: %v", c.ParentID)
	}

	// What every area shares stays with those who manage categories everywhere.
	f.expect(t, "a field", a, http.MethodPost, "/api/v1/fields", `{"key":"grit","label":"Grit","validation_type":"text"}`, http.StatusForbidden)
	f.expect(t, "a link type", a, http.MethodPost, "/api/v1/relation-types", `{"name":"feeds","inverse_name":"fed by"}`, http.StatusForbidden)
	f.expect(t, "a hook", a, http.MethodPost, "/api/v1/hooks", `{"key":"ping","label":"Ping","url":"https://example.invalid"}`, http.StatusForbidden)

	// Whoever manages categories everywhere still may.
	f.expect(t, "everywhere: a category at the top", f.everywhere, http.MethodPost, "/api/v1/categories", `{"name":"Garden"}`, http.StatusCreated)
	f.expect(t, "everywhere: the fiber category", f.everywhere, http.MethodPut, cat(f.fiberCat.ID), `{"name":"Fibre"}`, http.StatusOK)
}

// TestAnAreaAdminIsNotToldOfCategoriesTheyCannotSee: a category outside
// what the request reads is not found, rather than refused, as an asset is.
func TestAnAreaAdminIsNotToldOfCategoriesTheyCannotSee(t *testing.T) {
	srv, _, _ := setupTestServer(t)
	st := srv.store
	tools, _ := st.CreateScope("tools")
	fiber, _ := st.CreateScope("fiber")
	toolsCat, _ := st.CreateCategoryFrom(store.CategoryInput{Name: "Tools"})
	fiberCat, _ := st.CreateCategoryFrom(store.CategoryInput{Name: "Fiber"})
	if _, err := st.SetCategoryScopes(toolsCat.ID, []string{tools.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetCategoryScopes(fiberCat.ID, []string{fiber.ID}); err != nil {
		t.Fatal(err)
	}
	role, _ := st.CreateRole(store.RoleInput{Name: "Area admin", Permissions: []string{rbac.PermAssetsRead, rbac.PermCategoriesManage}})
	u, _ := st.CreateNamedUser("a@hackspace.org", "A", "UserSecret123!", true)
	if err := st.SetUserRoleAssignments(u.ID, []models.RoleAssignment{{RoleID: role.ID, ScopeIDs: []string{tools.ID}}}); err != nil {
		t.Fatal(err)
	}
	c := sessionCookie(t, srv, u.ID)
	if rec := doJSON(t, srv, c, http.MethodPut, "/api/v1/categories/"+fiberCat.ID, `{"name":"x"}`); rec.Code != http.StatusNotFound {
		t.Errorf("a category they cannot see: %d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, srv, c, http.MethodPut, "/api/v1/categories/no-such", `{"name":"x"}`); rec.Code != http.StatusNotFound {
		t.Errorf("no such category: %d", rec.Code)
	}
}

// TestAnAreaAdminPrintsTheirLabels: labels.print given in tools prints the
// tools' labels and refuses the fiber's, and a label from values alone,
// which is no area's (#442).
func TestAnAreaAdminPrintsTheirLabels(t *testing.T) {
	f := newAreaFixture(t, rbac.PermLabelsPrint)
	tag := createTemplate(t, f.srv, f.everywhere, `{"name":"Name tag","units":"mm","width":62,"height":29,"dpi":300,"elements":[
  {"type":"text","x":2,"y":2,"width":58,"height":10,"font_size":12,"content_binding":"{{asset.name}}"}]}`)
	ql := newFakeQL(t)
	printer := createPrinter(t, f.srv, f.everywhere, ql.port(), "dk-22205")
	asset := func(name string, c *models.Category) string {
		t.Helper()
		a, err := f.st.CreateAsset(name, []string{c.ID}, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		return a.Asset.ID
	}
	drill, spool := asset("Drill", f.toolsSub), asset("Spool", f.fiberCat)
	print := func(body string) string { return `{"template_id":"` + tag + `",` + body + `}` }
	path := "/api/v1/printers/" + printer + "/print"

	f.expect(t, "the drill's label", f.areaAdmin, http.MethodPost, path, print(`"asset_ids":["`+drill+`"]`), http.StatusOK)
	f.expect(t, "the spool's label", f.areaAdmin, http.MethodPost, path, print(`"asset_ids":["`+spool+`"]`), http.StatusForbidden)
	f.expect(t, "both, the spool among them", f.areaAdmin, http.MethodPost, path, print(`"asset_ids":["`+drill+`","`+spool+`"]`), http.StatusForbidden)
	f.expect(t, "a label from values", f.areaAdmin, http.MethodPost, path, print(`"values":{"name":"Anything"}`), http.StatusForbidden)
	f.expect(t, "everywhere: the spool's label", f.everywhere, http.MethodPost, path, print(`"asset_ids":["`+spool+`"]`), http.StatusOK)
	// What every printer shares stays whole-site.
	f.expect(t, "a test print", f.areaAdmin, http.MethodPost, "/api/v1/printers/"+printer+"/test-print", `{}`, http.StatusForbidden)
}

// TestAnAreaAdminChangesOnlyTheirTemplates: templates.manage given in tools
// changes a template only the tools use, and none used outside them or by
// something every area shares (#442).
func TestAnAreaAdminChangesOnlyTheirTemplates(t *testing.T) {
	f := newAreaFixture(t, rbac.PermTemplatesManage)
	const tpl = `{"name":"%s","units":"mm","width":62,"height":29,"dpi":300,"elements":[{"type":"text","x":2,"y":2,"width":58,"height":10,"font_size":12,"content_binding":"{{asset.name}}"}]}`
	make := func(name string, cats ...string) string {
		t.Helper()
		id := createTemplate(t, f.srv, f.everywhere, strings.Replace(tpl, "%s", name, 1))
		for _, c := range cats {
			if _, err := f.st.Exec("INSERT INTO category_label_templates (category_id, template_id, sort_order) VALUES (?, ?, 0)", c, id); err != nil {
				t.Fatal(err)
			}
		}
		return id
	}
	toolsTag := make("Tools tag", f.toolsSub.ID)
	fiberTag := make("Fiber tag", f.fiberCat.ID)
	bothTag := make("Both tag", f.toolsCat.ID, f.fiberCat.ID)
	flowTag := make("Flow tag", f.toolsCat.ID)
	if _, err := f.st.Exec("INSERT INTO flows (id, slug, name, definition, enabled, created_at, updated_at) VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
		"f1", "label-it", "Label it", `{"version":1,"steps":[{"id":"p","kind":"print","template_id":"`+flowTag+`"}]}`, true); err != nil {
		t.Fatal(err)
	}
	unused := make("Unused tag")
	put := func(id, name string) string { return strings.Replace(tpl, "%s", name, 1) }
	a := f.areaAdmin
	f.expect(t, "a template only the tools use", a, http.MethodPut, "/api/v1/templates/"+toolsTag, put(toolsTag, "Tools tag v2"), http.StatusOK)
	f.expect(t, "a template no one uses", a, http.MethodPut, "/api/v1/templates/"+unused, put(unused, "Unused v2"), http.StatusOK)
	f.expect(t, "a new template", a, http.MethodPost, "/api/v1/templates", put("", "Mine"), http.StatusCreated)
	f.expect(t, "a template the fiber use", a, http.MethodPut, "/api/v1/templates/"+fiberTag, put(fiberTag, "x"), http.StatusForbidden)
	f.expect(t, "a template both use", a, http.MethodPut, "/api/v1/templates/"+bothTag, put(bothTag, "x"), http.StatusForbidden)
	f.expect(t, "deleting one both use", a, http.MethodDelete, "/api/v1/templates/"+bothTag, "", http.StatusForbidden)
	f.expect(t, "a template a flow prints with", a, http.MethodPut, "/api/v1/templates/"+flowTag, put(flowTag, "x"), http.StatusForbidden)
	f.expect(t, "everywhere: a template both use", f.everywhere, http.MethodPut, "/api/v1/templates/"+bothTag, put(bothTag, "Both v2"), http.StatusOK)
}

// TestAnAreaAdminManagesTheirFlows: flows.manage given in tools makes,
// changes and deletes flows over the tools categories alone (#442).
func TestAnAreaAdminManagesTheirFlows(t *testing.T) {
	f := newAreaFixture(t, rbac.PermFlowsManage)
	flow := func(slug string, cats ...string) string {
		return `{"slug":"` + slug + `","name":"` + slug + `","definition":{"version":2,"category_ids":["` + strings.Join(cats, `","`) +
			`"],"steps":[{"id":"find","kind":"find","find_by":["list"]},{"id":"done","kind":"done"}]}}`
	}
	a := f.areaAdmin
	f.expect(t, "a flow over the tools", a, http.MethodPost, "/api/v1/flows", flow("tools-find", f.toolsCat.ID, f.toolsSub.ID), http.StatusCreated)
	f.expect(t, "changing it", a, http.MethodPut, "/api/v1/flows/tools-find", flow("tools-find", f.toolsSub.ID), http.StatusOK)
	f.expect(t, "a flow over the fiber", a, http.MethodPost, "/api/v1/flows", flow("fiber-find", f.fiberCat.ID), http.StatusForbidden)
	f.expect(t, "a flow over both", a, http.MethodPost, "/api/v1/flows", flow("both-find", f.toolsCat.ID, f.fiberCat.ID), http.StatusForbidden)
	f.expect(t, "widening theirs to the fiber", a, http.MethodPut, "/api/v1/flows/tools-find", flow("tools-find", f.toolsSub.ID, f.fiberCat.ID), http.StatusForbidden)
	// One over the fiber, made by someone who manages flows everywhere.
	f.expect(t, "everywhere: a flow over the fiber", f.everywhere, http.MethodPost, "/api/v1/flows", flow("fiber-find", f.fiberCat.ID), http.StatusCreated)
	f.expect(t, "taking the fiber's for the tools", a, http.MethodPut, "/api/v1/flows/fiber-find", flow("fiber-find", f.toolsCat.ID), http.StatusForbidden)
	f.expect(t, "deleting the fiber's", a, http.MethodDelete, "/api/v1/flows/fiber-find", "", http.StatusForbidden)
	f.expect(t, "deleting theirs", a, http.MethodDelete, "/api/v1/flows/tools-find", "", http.StatusOK)
}

// TestAnAreaAdminManagesTheirReports: reports.manage given in tools saves
// and deletes reports kept to the tools categories alone; a report keeping
// every category is no area's (#442).
func TestAnAreaAdminManagesTheirReports(t *testing.T) {
	f := newAreaFixture(t, rbac.PermReportsManage)
	report := func(name string, cats ...string) string {
		filter := `{}`
		if len(cats) > 0 {
			filter = `{"category_ids":["` + strings.Join(cats, `","`) + `"]}`
		}
		return `{"name":"` + name + `","spec":{"filter":` + filter + `,"sections":[{"type":"table","columns":[{"heading":"Asset","binding":"{{asset.name}}"}]}]}}`
	}
	created := func(cookie *http.Cookie, body string) string {
		t.Helper()
		rec := doJSON(t, f.srv, cookie, http.MethodPost, "/api/v1/reports", body)
		if rec.Code != http.StatusCreated {
			t.Fatalf("making a report: %d %s", rec.Code, rec.Body)
		}
		var out struct {
			Report struct {
				ID string `json:"id"`
			} `json:"report"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out.Report.ID
	}
	a := f.areaAdmin
	mine := created(a, report("Tools stock", f.toolsCat.ID))
	f.expect(t, "changing it", a, http.MethodPut, "/api/v1/reports/"+mine, report("Drills stock", f.toolsSub.ID), http.StatusOK)
	f.expect(t, "a report over the fiber", a, http.MethodPost, "/api/v1/reports", report("Fiber", f.fiberCat.ID), http.StatusForbidden)
	f.expect(t, "a report over everything", a, http.MethodPost, "/api/v1/reports", report("All"), http.StatusForbidden)
	f.expect(t, "widening theirs to the fiber", a, http.MethodPut, "/api/v1/reports/"+mine, report("Both", f.toolsCat.ID, f.fiberCat.ID), http.StatusForbidden)
	theirs := created(f.everywhere, report("Fiber stock", f.fiberCat.ID))
	f.expect(t, "taking the fiber's for the tools", a, http.MethodPut, "/api/v1/reports/"+theirs, report("Mine", f.toolsCat.ID), http.StatusForbidden)
	f.expect(t, "deleting the fiber's", a, http.MethodDelete, "/api/v1/reports/"+theirs, "", http.StatusForbidden)
	f.expect(t, "deleting theirs", a, http.MethodDelete, "/api/v1/reports/"+mine, "", http.StatusOK)
}

// TestAnAreaAdminChangesTheirScanTemplates: a scan template is the area's
// whose every category is (#442).
func TestAnAreaAdminChangesTheirScanTemplates(t *testing.T) {
	f := newAreaFixture(t, rbac.PermReportsManage)
	const scan = `{"name":"%s","kind":"scan","spec":{"sections":[{"type":"details","columns":[{"heading":"Name","binding":"{{asset.name}}"}]},{"type":"actions","actions":["open"]}]}}`
	make := func(name string, cats ...string) string {
		t.Helper()
		rec := doJSON(t, f.srv, f.everywhere, http.MethodPost, "/api/v1/reports", strings.Replace(scan, "%s", name, 1))
		if rec.Code != http.StatusCreated {
			t.Fatalf("making a scan template: %d %s", rec.Code, rec.Body)
		}
		var out struct {
			Report struct {
				ID string `json:"id"`
			} `json:"report"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		for _, c := range cats {
			if _, err := f.st.Exec("UPDATE categories SET scan_template_id = ? WHERE id = ?", out.Report.ID, c); err != nil {
				t.Fatal(err)
			}
		}
		return out.Report.ID
	}
	tools, fiber := make("Tools scan", f.toolsSub.ID), make("Fiber scan", f.fiberCat.ID)
	body := func(name string) string {
		return strings.Replace(strings.Replace(scan, "%s", name, 1), `"kind":"scan",`, "", 1)
	}
	f.expect(t, "the tools' scan template", f.areaAdmin, http.MethodPut, "/api/v1/reports/"+tools, body("Tools scan v2"), http.StatusOK)
	f.expect(t, "the fiber's", f.areaAdmin, http.MethodPut, "/api/v1/reports/"+fiber, body("Mine"), http.StatusForbidden)
	f.expect(t, "a new one", f.areaAdmin, http.MethodPost, "/api/v1/reports", strings.Replace(scan, "%s", "New scan", 1), http.StatusCreated)
}
