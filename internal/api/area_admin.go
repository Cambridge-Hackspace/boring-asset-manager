package api

import (
	"errors"
	"net/http"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/flows"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/rbac"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/reports"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/store"
)

// An area's admin (#442, docs/access.md#an-area-s-admin): a permission that
// acts on categories, held in some scopes only, reaches the categories in
// those scopes, their own or from a category above them, and nothing that
// every area shares.

// mayOnCategory reports whether the request holds perm for the category:
// everywhere, or in one of the scopes the category is in.
func (s *Server) mayOnCategory(r *http.Request, perm, id string) (bool, error) {
	if HoldsEverywhere(r.Context(), perm) {
		return true, nil
	}
	scopes, err := s.store.ScopesForCategories([]string{id})
	if err != nil {
		return false, err
	}
	return Allows(r.Context(), perm, scopes), nil
}

// manageCategory lets a request through to a route acting on the category
// its path names only when it may manage that category: categories.manage
// everywhere, or in the category's scopes. A category it may not read is
// not found, as an asset is.
func (s *Server) manageCategory(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !HasPermission(r.Context(), rbac.PermCategoriesManage) {
			refuse(w, r)
			return
		}
		// Held everywhere, nothing here applies: the route answers as before.
		if HoldsEverywhere(r.Context(), rbac.PermCategoriesManage) {
			next.ServeHTTP(w, r)
			return
		}
		id := r.PathValue("id")
		if _, err := s.store.GetCategoryByID(id); errors.Is(err, store.ErrCategoryNotFound) {
			writeJSONError(w, http.StatusNotFound, "Category not found")
			return
		} else if err != nil {
			writeServerError(w, err, "read the category")
			return
		}
		ok, err := s.mayOnCategory(r, rbac.PermCategoriesManage, id)
		if err != nil {
			writeServerError(w, err, "check the category's scopes")
			return
		}
		if !ok {
			if seen, _ := s.mayOnCategory(r, rbac.PermAssetsRead, id); !seen {
				writeJSONError(w, http.StatusNotFound, "Category not found")
				return
			}
			writeJSONError(w, http.StatusForbidden, "You may not change this category: it is outside the scopes you manage categories in")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// mayPlaceCategory reports whether the request may put a category under
// parent: categories.manage on the parent, or everywhere for the top level,
// which is in no area's scopes.
func (s *Server) mayPlaceCategory(r *http.Request, parent *string) (bool, error) {
	if parent == nil || *parent == "" {
		return HoldsEverywhere(r.Context(), rbac.PermCategoriesManage), nil
	}
	return s.mayOnCategory(r, rbac.PermCategoriesManage, *parent)
}

// mayPrint answers whether the request may print these labels (#442):
// labels.print for each asset, in one of its scopes; a label printed from
// values alone is no asset's, in no area, so takes labels.print everywhere.
// It answers w itself when not.
func (s *Server) mayPrint(w http.ResponseWriter, r *http.Request, req PrintRequest) bool {
	ctx := r.Context()
	if HoldsEverywhere(ctx, rbac.PermLabelsPrint) {
		return true
	}
	if req.Values != nil {
		writeJSONError(w, http.StatusForbidden, "Printing a label from values alone takes printing labels everywhere")
		return false
	}
	scopes, err := s.store.AssetScopes(req.AssetIDs)
	if err != nil {
		writeServerError(w, err, "check the assets' scopes")
		return false
	}
	for _, id := range req.AssetIDs {
		sc, ok := scopes[id]
		if !ok || !Allows(ctx, rbac.PermAssetsRead, sc) && !Allows(ctx, rbac.PermLabelsPrint, sc) {
			writeJSONError(w, http.StatusNotFound, "Asset not found")
			return false
		}
		if !Allows(ctx, rbac.PermLabelsPrint, sc) {
			writeJSONError(w, http.StatusForbidden, "You may not print labels for an asset outside the scopes you print labels in")
			return false
		}
	}
	return true
}

// manageTemplate lets a request through to a route changing the template
// its path names only when it may: templates.manage everywhere, or in the
// scopes of every category that uses the template, which nothing every
// area shares (a display, a flow) uses (#442).
func (s *Server) manageTemplate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if !HasPermission(ctx, rbac.PermTemplatesManage) {
			refuse(w, r)
			return
		}
		if HoldsEverywhere(ctx, rbac.PermTemplatesManage) {
			next.ServeHTTP(w, r)
			return
		}
		cats, shared, err := s.store.TemplateReach(r.PathValue("id"))
		if err != nil {
			writeServerError(w, err, "check what uses the template")
			return
		}
		if shared {
			writeJSONError(w, http.StatusForbidden, "A display or a flow uses this template, so only someone who manages templates everywhere may change it")
			return
		}
		for _, c := range cats {
			ok, err := s.mayOnCategory(r, rbac.PermTemplatesManage, c)
			if err != nil {
				writeServerError(w, err, "check the template's categories")
				return
			}
			if !ok {
				writeJSONError(w, http.StatusForbidden, "A category outside the scopes you manage templates in uses this template")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// mayManageFlow reports whether the request may manage a flow over these
// categories: flows.manage everywhere, or in the scopes of every one. A
// flow over no category is in no area, so takes it everywhere (#442).
func (s *Server) mayManageFlow(r *http.Request, d *flows.Definition) (bool, error) {
	if HoldsEverywhere(r.Context(), rbac.PermFlowsManage) {
		return true, nil
	}
	if len(d.CategoryIDs) == 0 {
		return false, nil
	}
	for _, c := range d.CategoryIDs {
		ok, err := s.mayOnCategory(r, rbac.PermFlowsManage, c)
		if err != nil || !ok {
			return false, err
		}
	}
	return true, nil
}

// definitionOf is a flow's definition, or nil for no flow.
func definitionOf(f *models.Flow) *flows.Definition {
	if f == nil {
		return nil
	}
	return &f.Definition
}

// mayManageReport reports whether the request may save or delete a report
// (#442): reports.manage everywhere; or, for a report, in the scopes of
// every category its filter keeps, as it was and as it would be (a report
// keeping every category is no area's); or, for a scan template, in the
// scopes of every category it is set on.
func (s *Server) mayManageReport(r *http.Request, kind string, spec *reports.Spec, id string) (bool, error) {
	if HoldsEverywhere(r.Context(), rbac.PermReportsManage) {
		return true, nil
	}
	allIn := func(cats []string) (bool, error) {
		for _, c := range cats {
			ok, err := s.mayOnCategory(r, rbac.PermReportsManage, c)
			if err != nil || !ok {
				return false, err
			}
		}
		return true, nil
	}
	if kind == reports.KindScan {
		if id == "" {
			return true, nil
		}
		cats, err := s.store.CategoriesUsingScanTemplate(id)
		if err != nil {
			return false, err
		}
		return allIn(cats)
	}
	specs := []*reports.Spec{}
	if spec != nil {
		specs = append(specs, spec)
	}
	if id != "" {
		existing, err := s.store.GetReport(id)
		if err != nil {
			return false, err
		}
		was, _, err := s.parseSpec(existing.Spec)
		if err != nil {
			// One that no longer parses keeps what it filtered unknown.
			return false, nil
		}
		specs = append(specs, was)
	}
	for _, sp := range specs {
		if len(sp.Filter.CategoryIDs) == 0 {
			return false, nil
		}
		if ok, err := allIn(sp.Filter.CategoryIDs); err != nil || !ok {
			return false, err
		}
	}
	return true, nil
}
