package store

import (
	"database/sql"
	"fmt"
	"slices"
	"sort"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/rbac"
)

// ScopeDetail says what a scope covers and who holds what in it (#438,
// docs/access.md#a-scope-s-page): the categories in it, its own and those
// under them, its vendors, how many assets are in it, and every holder whose
// roles reach it, with the permissions they hold there and which roles give
// them. The public role's grants, which are everyone's, are left out of the
// holders.
func (s *Store) ScopeDetail(id string) (*models.ScopeDetail, error) {
	sc, err := s.GetScope(id)
	if err != nil {
		return nil, err
	}
	d := &models.ScopeDetail{Scope: *sc, Categories: []models.ScopeCategory{}, Vendors: []models.ScopeVendor{}, Holders: []models.ScopeHolder{}}

	traits, err := s.categoryTraits(storeQuerier{s})
	if err != nil {
		return nil, err
	}
	cats, err := s.ListCategories()
	if err != nil {
		return nil, err
	}
	for _, c := range cats {
		if !slices.Contains(traits.scopesOf([]string{c.ID}), sc.Name) {
			continue
		}
		own := slices.Contains(traits.scopes[c.ID], sc.Name)
		d.Categories = append(d.Categories, models.ScopeCategory{ID: c.ID, Name: c.Name, Own: own, ParentID: traits.parents[c.ID]})
	}

	rows, err := s.Query(`SELECT v.id, v.name FROM vendor_scopes vs JOIN vendors v ON v.id = vs.vendor_id WHERE vs.scope_id = ? ORDER BY v.name`, id)
	if err != nil {
		return nil, fmt.Errorf("reading the scope's vendors: %w", err)
	}
	for rows.Next() {
		var v models.ScopeVendor
		if err := rows.Scan(&v.ID, &v.Name); err != nil {
			rows.Close()
			return nil, err
		}
		d.Vendors = append(d.Vendors, v)
	}
	if err := closeAll(rows); err != nil {
		return nil, err
	}

	if d.Assets, err = s.countAssetsIn(sc.Name, traits); err != nil {
		return nil, err
	}

	holders, err := s.holdersIn(sc.Name)
	if err != nil {
		return nil, err
	}
	d.Holders = holders
	return d, nil
}

// countAssetsIn counts the assets that are not archived and are in the
// scope named.
func (s *Store) countAssetsIn(scope string, traits categoryTraits) (int, error) {
	rows, err := s.Query(`SELECT a.id, ac.category_id FROM assets a LEFT JOIN asset_categories ac ON ac.asset_id = a.id WHERE a.archived_at IS NULL`)
	if err != nil {
		return 0, fmt.Errorf("counting the scope's assets: %w", err)
	}
	cats := map[string][]string{}
	for rows.Next() {
		var asset string
		var cat sql.NullString
		if err := rows.Scan(&asset, &cat); err != nil {
			rows.Close()
			return 0, err
		}
		// An asset in no category is still counted, in the default scope.
		if cat.Valid {
			cats[asset] = append(cats[asset], cat.String)
		} else if _, ok := cats[asset]; !ok {
			cats[asset] = nil
		}
	}
	if err := closeAll(rows); err != nil {
		return 0, err
	}
	n := 0
	for _, c := range cats {
		if slices.Contains(traits.scopesOf(c), scope) {
			n++
		}
	}
	return n, nil
}

// holdersIn lists the holders who hold anything in the scope named through
// roles given to them: their permissions there, and the roles that give them.
func (s *Store) holdersIn(scope string) ([]models.ScopeHolder, error) {
	type ref struct{ kind, id string }
	var refs []ref
	email := map[string]string{} // a user without a name is named by email, as everywhere else
	users, err := s.ListUsers()
	if err != nil {
		return nil, err
	}
	for _, u := range users {
		if u.IsActive && u.ArchivedAt == nil {
			refs = append(refs, ref{HolderUser, u.ID})
			email[u.ID] = u.Email
		}
	}
	tokens, err := s.ListTokens()
	if err != nil {
		return nil, err
	}
	for _, t := range tokens {
		if t.RevokedAt == nil && t.UserID == "" {
			refs = append(refs, ref{HolderToken, t.ID})
		}
	}
	hooks, err := s.ListIncomingHooks()
	if err != nil {
		return nil, err
	}
	for _, h := range hooks {
		if h.Enabled {
			refs = append(refs, ref{HolderHook, h.ID})
		}
	}
	out := []models.ScopeHolder{}
	for _, r := range refs {
		a, err := s.Access(r.kind, r.id)
		if err != nil {
			return nil, err
		}
		h := models.ScopeHolder{Kind: r.kind, ID: r.id, Name: a.Name}
		if h.Name == "" && r.kind == HolderUser {
			h.Name = email[r.id]
		}
		roles := map[string]string{}
		for _, g := range a.Grants {
			if !g.Everywhere && !slices.Contains(g.Scopes, scope) {
				continue
			}
			given := false
			for _, src := range g.From {
				if src.RoleName == rbac.PublicRole {
					continue
				}
				if len(src.Scopes) > 0 && !slices.Contains(src.Scopes, scope) {
					continue
				}
				given = true
				where := "everywhere"
				if len(src.Scopes) > 0 {
					where = "here"
				}
				roles[src.RoleName] = where
			}
			if given {
				h.Permissions = append(h.Permissions, g.Permission)
			}
		}
		if len(h.Permissions) == 0 {
			continue
		}
		for name, where := range roles {
			h.Roles = append(h.Roles, models.ScopeHolderRole{Name: name, Where: where})
		}
		sort.Slice(h.Roles, func(i, j int) bool { return h.Roles[i].Name < h.Roles[j].Name })
		out = append(out, h)
	}
	return out, nil
}

// SetScopeCategories puts a scope on exactly these categories, taking it
// off any other it was on. The default scope is on none (ErrScopeReserved).
func (s *Store) SetScopeCategories(scopeID string, categoryIDs []string) error {
	sc, err := s.GetScope(scopeID)
	if err != nil {
		return err
	}
	if sc.Name == rbac.DefaultScope {
		return ErrScopeReserved
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()
	if _, err := s.TxExec(tx, "DELETE FROM category_scopes WHERE scope_id = ?", scopeID); err != nil {
		return fmt.Errorf("clearing the scope's categories: %w", err)
	}
	seen := map[string]bool{}
	for _, c := range categoryIDs {
		if seen[c] {
			continue
		}
		seen[c] = true
		var n int
		if err := s.TxQueryRow(tx, "SELECT COUNT(*) FROM categories WHERE id = ?", c).Scan(&n); err != nil {
			return fmt.Errorf("checking category: %w", err)
		}
		if n == 0 {
			return fmt.Errorf("%w: %s", ErrCategoryNotFound, c)
		}
		if _, err := s.TxExec(tx, "INSERT INTO category_scopes (category_id, scope_id) VALUES (?, ?)", c, scopeID); err != nil {
			return fmt.Errorf("labeling category: %w", err)
		}
	}
	return tx.Commit()
}

func closeAll(rows *sql.Rows) error {
	if err := rows.Close(); err != nil {
		return err
	}
	return rows.Err()
}

// TemplateReach says what a label template is used by: the categories that
// name it, and whether anything every area shares does (a display shows it,
// or a flow prints with it), for deciding who may change it (#442).
func (s *Store) TemplateReach(id string) (categories []string, shared bool, err error) {
	rows, err := s.Query("SELECT category_id FROM category_label_templates WHERE template_id = ?", id)
	if err != nil {
		return nil, false, fmt.Errorf("reading the categories that use the template: %w", err)
	}
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			rows.Close()
			return nil, false, err
		}
		categories = append(categories, c)
	}
	if err := closeAll(rows); err != nil {
		return nil, false, err
	}
	var n int
	if err := s.QueryRow("SELECT COUNT(*) FROM displays WHERE template_id = ?", id).Scan(&n); err != nil {
		return nil, false, fmt.Errorf("reading the displays that show the template: %w", err)
	}
	if n > 0 {
		return categories, true, nil
	}
	if err := s.QueryRow("SELECT COUNT(*) FROM flows WHERE definition LIKE ?", "%\""+id+"\"%").Scan(&n); err != nil {
		return nil, false, fmt.Errorf("reading the flows that print with the template: %w", err)
	}
	return categories, n > 0, nil
}

// CategoriesUsingScanTemplate lists the categories a scan template is set
// on, for deciding who may change it (#442).
func (s *Store) CategoriesUsingScanTemplate(id string) ([]string, error) {
	rows, err := s.Query("SELECT id FROM categories WHERE scan_template_id = ?", id)
	if err != nil {
		return nil, fmt.Errorf("reading the categories using the scan template: %w", err)
	}
	var out []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, c)
	}
	return out, closeAll(rows)
}
