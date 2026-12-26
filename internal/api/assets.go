package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/assetcsv"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/generators"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/rbac"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/store"
)

// CreateAssetRequest defines the payload for registering a new asset.
type CreateAssetRequest struct {
	Name          string                     `json:"name"`
	CategoryIDs   []string                   `json:"category_ids,omitempty"`
	GeneratorKeys []models.AssetGeneratorKey `json:"generator_keys,omitempty"`
	// NextCodes gives it the next code of each series named, by an example
	// of the series: {"generator_type": "code128", "like": "WM-0001"}. Each
	// is taken as the asset is created, so two created at once are never
	// given the same one. A type is named once, here or in generator_keys.
	NextCodes   []models.NextCode `json:"next_codes,omitempty"`
	FieldValues map[string]string `json:"field_values,omitempty"`
	// Stock counts the asset's stock by quantity; absent or null does not.
	Stock *StockRequest `json:"stock,omitempty"`
	// IconName is its own icon (docs/icons.md), one the build draws; absent or
	// empty, it is drawn with its categories'.
	IconName string `json:"icon_name,omitempty"`
	// Purchase is where it came from (docs/data-model.md#purchases); its
	// invoice cannot be named until it has attachments.
	Purchase *PurchaseRequest `json:"purchase,omitempty"`
	// Confirm files it as confirmed rather than as a draft, where its
	// categories use review states (docs/review.md); it needs
	// assets.confirm in their scopes.
	Confirm bool `json:"confirm,omitempty"`
}

// UpdateAssetRequest defines the payload for modifying an asset. Omitted parts
// are left as they are: an absent name, category_ids or generator_keys keeps
// the current value, while an empty list clears it. field_values only changes
// the keys it names; an empty value removes one. An absent stock keeps the
// asset's, null stops counting it by quantity, and an object replaces it.
// An absent icon_name keeps the asset's own icon; null or "" draws it with
// its categories', and a name gives it that one. It is the icon for
// icon_rendition, the screen's when absent.
// An absent purchase keeps the asset's purchase details, and an object
// replaces them.
type UpdateAssetRequest struct {
	Name          string                     `json:"name,omitempty"`
	CategoryIDs   []string                   `json:"category_ids,omitempty"`
	GeneratorKeys []models.AssetGeneratorKey `json:"generator_keys,omitempty"`
	FieldValues   map[string]string          `json:"field_values,omitempty"`
	Stock         json.RawMessage            `json:"stock,omitempty"`
	IconName      json.RawMessage            `json:"icon_name,omitempty"`
	IconRendition string                     `json:"icon_rendition,omitempty"`
	Purchase      *PurchaseRequest           `json:"purchase,omitempty"`
}

// StockRequest is an asset's stock (docs/stock-and-lending.md). An absent quantity keeps
// the asset's current one, so an edit cannot undo a use made meanwhile; an
// asset whose stock was not counted starts at 0.
type StockRequest struct {
	Quantity          *int   `json:"quantity"`
	Unit              string `json:"unit"`
	LowStockThreshold *int   `json:"low_stock_threshold"`
}

func (r *StockRequest) input() *store.StockInput {
	if r == nil {
		return nil
	}
	return &store.StockInput{Quantity: r.Quantity, Unit: r.Unit, LowStockThreshold: r.LowStockThreshold}
}

// stockUpdate reads an update's stock: nil when absent.
func (r UpdateAssetRequest) stockUpdate() (*store.StockUpdate, error) {
	if len(r.Stock) == 0 {
		return nil, nil
	}
	var req *StockRequest
	if err := json.Unmarshal(r.Stock, &req); err != nil {
		return nil, err
	}
	return &store.StockUpdate{Stock: req.input()}, nil
}

// iconUpdate reads an update's icon: nil when absent.
func (r UpdateAssetRequest) iconUpdate() (*store.IconUpdate, error) {
	if len(r.IconName) == 0 {
		return nil, nil
	}
	var name *string
	if err := json.Unmarshal(r.IconName, &name); err != nil {
		return nil, err
	}
	if name == nil {
		return &store.IconUpdate{Rendition: r.IconRendition}, nil
	}
	return &store.IconUpdate{Name: *name, Rendition: r.IconRendition}, nil
}

// QuantityRequest changes an asset's quantity: by adjust (negative to use
// some, positive to restock) or to set. Exactly one is given.
type QuantityRequest struct {
	Adjust *int `json:"adjust"`
	Set    *int `json:"set"`
	// UnlessRestockedSince, with a positive adjust, refuses the restock
	// when the asset was restocked at or after that time, as a restock
	// recorded offline is sent (docs/stock-and-lending.md#restocking-from-a-copy).
	UnlessRestockedSince *time.Time `json:"unless_restocked_since"`
}

// RestockConflict is a restock refused because the asset was restocked
// since: those restocks, with who made them only for those who track the
// asset, and the asset as it is now.
type RestockConflict struct {
	Error     string                   `json:"error"`
	Restocked []models.Event           `json:"restocked"`
	Asset     *models.AssetWithDetails `json:"asset"`
}

// historyPage is how many events one page of
// GET /api/v1/assets/{id}/history holds.
const historyPage = 50

func (s *Server) handleListAssets(w http.ResponseWriter, r *http.Request) {
	var notes searchNotes
	assets, ok := s.filterAssetsNoted(w, r, r.URL.Query(), &notes)
	if !ok {
		return
	}
	out := map[string]any{"assets": assets}
	// Why each asset matched other than as typed, and related terms to
	// try (docs/data-model.md#related-terms), when there are any.
	if len(notes.Matched) > 0 {
		out["matched"] = notes.Matched
	}
	if len(notes.Suggestions) > 0 {
		out["suggestions"] = notes.Suggestions
	}
	writeJSON(w, http.StatusOK, out)
}

// filterAssets lists the assets a query selects, as GET /api/v1/assets
// takes it, keeping those the request may read. On a bad query or a
// failure it answers the request itself.
func (s *Server) filterAssets(w http.ResponseWriter, r *http.Request, q url.Values) ([]models.AssetWithDetails, bool) {
	return s.filterAssetsNoted(w, r, q, nil)
}

// filterAssetsNoted lists assets as filterAssets does, telling notes, when
// not nil, why each matched the search other than as typed.
func (s *Server) filterAssetsNoted(w http.ResponseWriter, r *http.Request, q url.Values, notes *searchNotes) ([]models.AssetWithDetails, bool) {
	// The search is matched once the assets are as the request may see
	// them, so where they are counts only as far as it may read.
	search := q.Get("search")
	plan, err := s.compileSearch(r, search)
	if err != nil {
		searchFailed(w, err)
		return nil, false
	}
	f := store.AssetFilter{CategoryID: q.Get("category_id"), Condition: q.Get("condition"), Loan: q.Get("loan"), Icon: q.Get("icon"), VendorID: q.Get("vendor_id"),
		Person: q.Get("person"), PersonField: q.Get("person_field"), Review: q.Get("review")}
	// ?person=me finds the assets whose person fields name the requester
	// (docs/data-model.md#person-fields).
	if f.Person == "me" {
		u := CurrentUser(r.Context())
		if u == nil {
			writeJSONError(w, http.StatusBadRequest, "person=me needs a person: a signed-in session, or their personal token")
			return nil, false
		}
		f.Person = u.ID
	}
	// Only a vendor the request may see can be asked about.
	if f.VendorID != "" {
		seen, _, err := s.visibleVendors(r.Context())
		if err != nil {
			writeServerError(w, err, "read the vendors")
			return nil, false
		}
		if _, ok := seen[f.VendorID]; !ok {
			writeJSONError(w, http.StatusNotFound, "Vendor not found")
			return nil, false
		}
	}
	switch q.Get("conflict") {
	case "", "scan_template", "label_template":
	default:
		writeJSONError(w, http.StatusBadRequest, "conflict must be scan_template or label_template")
		return nil, false
	}
	switch q.Get("archived") {
	case "", "false":
	case "true":
		f.Archived = true
	default:
		writeJSONError(w, http.StatusBadRequest, "archived must be true or false")
		return nil, false
	}
	assets, err := s.store.FilterAssets(f)
	// A query asking whether assets are archived looks among both, unless
	// the request chose one.
	if err == nil && plan != nil && plan.Archived && q.Get("archived") == "" {
		var archived []models.AssetWithDetails
		f.Archived = true
		if archived, err = s.store.FilterAssets(f); err == nil {
			assets = append(assets, archived...)
		}
	}
	if errors.Is(err, store.ErrInvalidCondition) {
		writeJSONError(w, http.StatusBadRequest, "condition must be ok, needs_maintenance, out_of_service or problem")
		return nil, false
	}
	if errors.Is(err, store.ErrInvalidLoanFilter) {
		writeJSONError(w, http.StatusBadRequest, "loan must be open or overdue")
		return nil, false
	}
	if errors.Is(err, store.ErrInvalidReviewFilter) {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return nil, false
	}
	if err != nil {
		writeServerError(w, err, "list assets")
		return nil, false
	}
	if assets, err = s.readable(r, assets); err != nil {
		writeServerError(w, err, "read the assets' links")
		return nil, false
	}
	// Only whom the request sees in a person field finds an asset by them.
	if f.Person != "" {
		assets = personFilter(assets, f.Person, f.PersonField)
	}
	// A search also finds assets by their comments' text, and their
	// loans' and filings' (docs/comments.md); the assets are already
	// those the request may read, and so their comments.
	if assets, err = s.searchNoted(r, assets, search, plan, true, notes); err != nil {
		searchFailed(w, err)
		return nil, false
	}
	// ?favorite=true keeps those the person has starred (docs/favorites.md).
	switch q.Get("favorite") {
	case "", "false":
	case "true":
		u := CurrentUser(r.Context())
		if u == nil {
			writeJSONError(w, http.StatusBadRequest, "favorite=true needs a person: a signed-in session, or their personal token")
			return nil, false
		}
		starred, err := s.store.FavoriteIDs(u.ID, store.FavoriteAsset)
		if err != nil {
			writeServerError(w, err, "list favorites")
			return nil, false
		}
		kept := assets[:0]
		for _, a := range assets {
			if starred[a.Asset.ID] {
				kept = append(kept, a)
			}
		}
		assets = kept
	default:
		writeJSONError(w, http.StatusBadRequest, "favorite must be true or false")
		return nil, false
	}
	// Those whose scan template (docs/scanning.md) or label template (docs/printing.md) was
	// chosen by a tie.
	if conflict := q.Get("conflict"); conflict != "" {
		kept := assets[:0]
		for _, a := range assets {
			if conflict == "scan_template" && a.ScanTemplate.Conflict || conflict == "label_template" && a.LabelTemplate.Conflict {
				kept = append(kept, a)
			}
		}
		assets = kept
	}
	return assets, true
}

// searched keeps the assets a search matches by name, code, or where they
// are, as the request may see them (readable has hidden the places it
// cannot read). An empty search keeps them all.
func searched(assets []models.AssetWithDetails, search string) []models.AssetWithDetails {
	return searchedOrCommented(assets, search, nil)
}

// searchedOrCommented keeps the assets searched keeps, and those commented
// names.
func searchedOrCommented(assets []models.AssetWithDetails, search string, commented map[string]bool) []models.AssetWithDetails {
	if search == "" {
		return assets
	}
	kept := assets[:0]
	for i := range assets {
		if store.MatchesSearch(&assets[i], search) || commented[assets[i].Asset.ID] {
			kept = append(kept, assets[i])
		}
	}
	return kept
}

func (s *Server) handleGetAsset(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, "Asset ID is required")
		return
	}

	asset, ok := s.assetFor(w, r, id)
	if !ok {
		return
	}

	shown := s.shown(r, asset)
	if asset.Asset.Stock != nil {
		pools, err := s.poolsFor(r, id)
		if err != nil {
			writeServerError(w, err, "find where else its stock is")
			return
		}
		shown.Pools = pools
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"asset": shown,
	})
}

func (s *Server) handleCreateAsset(w http.ResponseWriter, r *http.Request) {
	var req CreateAssetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if !s.mayPlace(w, r, rbac.PermAssetsWrite, req.CategoryIDs) {
		return
	}
	acting := s.actingStore(r)
	if req.Confirm {
		if !s.mayPlace(w, r, rbac.PermAssetsConfirm, req.CategoryIDs) {
			return
		}
		acting = acting.Confirming()
	}
	var purchase *store.PurchaseInput
	if req.Purchase != nil {
		scopes, err := s.store.ScopesForCategories(req.CategoryIDs)
		if err != nil {
			writeServerError(w, err, "read the categories' scopes")
			return
		}
		var ok bool
		if purchase, ok = s.purchaseInput(w, r, req.Purchase, nil, scopes); !ok {
			return
		}
	}
	if len(req.FieldValues) > 0 {
		scopes, err := s.store.ScopesForCategories(req.CategoryIDs)
		if err == nil {
			req.FieldValues, err = s.checkFieldPeople(r.Context(), req.FieldValues, scopes, nil)
		}
		if !writeFieldPeopleError(w, err) {
			return
		}
	}
	asset, err := acting.CreateAssetWithNextCodes(req.Name, req.CategoryIDs, req.GeneratorKeys, req.NextCodes, req.FieldValues, req.Stock.input(), req.IconName, purchase)
	if errors.Is(err, store.ErrGeneratorCodeExists) {
		writeJSONError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		writeStoreError(w, err, "create the asset")
		return
	}
	asset = s.withIconParams(r, asset)

	writeJSON(w, http.StatusCreated, map[string]any{
		"asset": s.shown(r, asset),
	})
}

func (s *Server) handleUpdateAsset(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, "Asset ID is required")
		return
	}

	var req UpdateAssetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	stock, err := req.stockUpdate()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid stock")
		return
	}
	icon, err := req.iconUpdate()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "icon_name is an icon's name, or null")
		return
	}

	had, ok := s.assetFor(w, r, id, rbac.PermAssetsWrite)
	if !ok {
		return
	}
	// Moving it to other categories needs the permission in their scopes too.
	if req.CategoryIDs != nil && !s.mayPlace(w, r, rbac.PermAssetsWrite, req.CategoryIDs) {
		return
	}
	purchase, ok := s.purchaseInput(w, r, req.Purchase, &had.Purchase, had.Scopes)
	if !ok {
		return
	}
	if len(req.FieldValues) > 0 {
		scopes := had.Scopes
		var err error
		if req.CategoryIDs != nil {
			scopes, err = s.store.ScopesForCategories(req.CategoryIDs)
		}
		if err == nil {
			req.FieldValues, err = s.checkFieldPeople(r.Context(), req.FieldValues, scopes, had)
		}
		if !writeFieldPeopleError(w, err) {
			return
		}
	}
	asset, err := s.actingStore(r).UpdateAssetWithPurchase(id, req.Name, req.CategoryIDs, req.GeneratorKeys, req.FieldValues, stock, icon, purchase)
	if errors.Is(err, store.ErrAssetNotFound) {
		writeJSONError(w, http.StatusNotFound, "Asset not found")
		return
	}
	if errors.Is(err, store.ErrGeneratorCodeExists) {
		writeJSONError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		writeStoreError(w, err, "update the asset")
		return
	}
	asset = s.withIconParams(r, asset)

	writeJSON(w, http.StatusOK, map[string]any{
		"asset": s.shown(r, asset),
	})
}

func (s *Server) handleDeleteAsset(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, "Asset ID is required")
		return
	}

	if _, ok := s.assetFor(w, r, id, rbac.PermAssetsDelete); !ok {
		return
	}
	err := s.actingStore(r).DeleteAsset(id)
	if errors.Is(err, store.ErrAssetNotFound) {
		writeJSONError(w, http.StatusNotFound, "Asset not found")
		return
	}
	if errors.Is(err, store.ErrAssetOnLoan) || errors.Is(err, store.ErrContainerNotEmpty) {
		writeJSONError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		writeStoreError(w, err, "archive the asset")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"message": "Asset deleted successfully",
	})
}

// handleExportAssets writes the assets the list would show as CSV
// (docs/csv.md): GET /api/v1/assets/export.csv?category_id=&search=
func (s *Server) handleExportAssets(w http.ResponseWriter, r *http.Request) {
	assets, cats, refs, ok := s.exportedAssets(w, r)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="assets-%s.csv"`, time.Now().UTC().Format("20060102")))
	if err := assetcsv.Export(w, assets, cats, generators.CodeTypes(), refs); err != nil {
		// Headers are gone; all that is left is to stop.
		return
	}
}

// exportedAssets are what an export of the asset list holds: the assets
// its category_id and search filters match that the request may read, the
// categories, and the refs that links name other assets by.
func (s *Server) exportedAssets(w http.ResponseWriter, r *http.Request) ([]models.AssetWithDetails, *assetcsv.Categories, *assetcsv.AssetRefs, bool) {
	assets, err := s.store.ListAssets(r.URL.Query().Get("category_id"), "")
	if err != nil {
		writeServerError(w, err, "list assets")
		return nil, nil, nil, false
	}
	if assets, err = s.readable(r, assets); err != nil {
		writeServerError(w, err, "read the assets' links")
		return nil, nil, nil, false
	}
	search := r.URL.Query().Get("search")
	plan, err := s.compileSearch(r, search)
	if err == nil {
		assets, err = s.search(r, assets, search, plan, false)
	}
	if err != nil {
		searchFailed(w, err)
		return nil, nil, nil, false
	}
	cats, err := s.store.ListAllCategories()
	if err != nil {
		writeServerError(w, err, "list categories")
		return nil, nil, nil, false
	}
	// Links name other assets as an import would find them: among all
	// active assets the requester can read, not only those exported.
	active, err := s.store.ListAssets("", "")
	if err == nil {
		active, err = s.readable(r, active)
	}
	if err != nil {
		writeServerError(w, err, "list assets")
		return nil, nil, nil, false
	}
	return assets, assetcsv.NewCategories(cats), assetcsv.NewAssetRefs(active), true
}

// handleAdjustQuantity uses up or restocks an asset counted by quantity:
// POST /api/v1/assets/{id}/quantity
func (s *Server) handleAdjustQuantity(w http.ResponseWriter, r *http.Request) {
	var req QuantityRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || (req.Adjust == nil) == (req.Set == nil) {
		writeJSONError(w, http.StatusBadRequest, "Give either adjust or set, as a whole number")
		return
	}
	delta := 0
	if req.Adjust != nil {
		delta = *req.Adjust
	}
	if req.UnlessRestockedSince != nil && delta < 1 {
		writeJSONError(w, http.StatusBadRequest, "unless_restocked_since goes with a restock: a positive adjust")
		return
	}
	before, ok := s.assetFor(w, r, r.PathValue("id"), rbac.PermStockRecord)
	if !ok {
		return
	}
	var (
		asset     *models.AssetWithDetails
		restocked []models.Event
		err       error
	)
	if req.UnlessRestockedSince != nil {
		asset, restocked, err = s.actingStore(r).RestockUnlessRestocked(r.PathValue("id"), delta, *req.UnlessRestockedSince)
	} else {
		asset, err = s.actingStore(r).AdjustQuantity(r.PathValue("id"), delta, req.Set)
	}
	switch {
	case errors.Is(err, store.ErrRestockedSince):
		track := Allows(r.Context(), rbac.PermAssetsTrack, before.Scopes)
		for i := range restocked {
			restocked[i] = redactEvent(restocked[i], track, s.readableAssets(r))
		}
		now, err := s.store.GetAssetByID(r.PathValue("id"))
		if err != nil {
			writeServerError(w, err, "read the asset")
			return
		}
		writeJSON(w, http.StatusConflict, RestockConflict{Error: "Restocked since then; record this restock too only if it is another", Restocked: restocked, Asset: s.shown(r, now)})
	case errors.Is(err, store.ErrAssetNotFound):
		writeJSONError(w, http.StatusNotFound, "Asset not found")
	case errors.Is(err, store.ErrNotEnoughStock):
		writeJSONError(w, http.StatusConflict, err.Error())
	case err != nil:
		writeStoreError(w, err, "change the quantity")
	default:
		writeJSON(w, http.StatusOK, map[string]any{"asset": s.shown(r, asset)})
	}
}

// handleSetAssetRunningLow flags or clears an asset counted by quantity by
// hand: PUT /api/v1/assets/{id}/running-low
func (s *Server) handleSetAssetRunningLow(w http.ResponseWriter, r *http.Request) {
	var req RunningLowRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.RunningLow == nil {
		writeJSONError(w, http.StatusBadRequest, "running_low (true or false) is required")
		return
	}
	if _, ok := s.assetFor(w, r, r.PathValue("id"), rbac.PermStockRecord); !ok {
		return
	}
	asset, changed, err := s.actingStore(r).SetAssetRunningLow(r.PathValue("id"), *req.RunningLow)
	switch {
	case errors.Is(err, store.ErrAssetNotFound):
		writeJSONError(w, http.StatusNotFound, "Asset not found")
	case err != nil:
		writeStoreError(w, err, "update the asset")
	default:
		writeJSON(w, http.StatusOK, map[string]any{"asset": s.shown(r, asset), "changed": changed})
	}
}

// handleAssetHistory lists an asset's events a page at a time, newest first:
// GET /api/v1/assets/{id}/history[?before=<event id>]. People show by name,
// and only with assets.track; changes to its price, order number and
// invoice only with purchases.read.
func (s *Server) handleAssetHistory(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	a, ok := s.assetFor(w, r, id)
	if !ok {
		return
	}
	events, more, err := s.store.ListAssetEvents(id, r.URL.Query().Get("before"), historyPage)
	if errors.Is(err, store.ErrEventNotFound) {
		writeJSONError(w, http.StatusBadRequest, "before must name one of this asset's events")
		return
	}
	if err != nil {
		writeServerError(w, err, "list the asset's history")
		return
	}
	track := Allows(r.Context(), rbac.PermAssetsTrack, a.Scopes)
	prices := Allows(r.Context(), rbac.PermPurchasesRead, a.Scopes)
	shown := events[:0]
	for _, e := range events {
		changed := len(e.Payload.Changes) > 0
		e = redactPriceChanges(redactEvent(e, track, s.readableAssets(r)), prices)
		// An edit of nothing but what the request may not see is left out.
		if changed && len(e.Payload.Changes) == 0 {
			continue
		}
		shown = append(shown, e)
	}
	events = shown
	writeJSON(w, http.StatusOK, map[string]any{"events": events, "more": more})
}

// handleRestoreAsset brings an archived asset back, with the codes archiving
// released that no other asset has taken since:
// POST /api/v1/assets/{id}/restore
func (s *Server) handleRestoreAsset(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.assetFor(w, r, r.PathValue("id"), rbac.PermAssetsDelete); !ok {
		return
	}
	asset, skipped, err := s.actingStore(r).RestoreAsset(r.PathValue("id"))
	switch {
	case errors.Is(err, store.ErrAssetNotFound):
		writeJSONError(w, http.StatusNotFound, "Asset not found")
	case errors.Is(err, store.ErrAssetNotArchived):
		writeJSONError(w, http.StatusConflict, "The asset is not archived")
	case errors.Is(err, store.ErrGeneratorCodeExists):
		writeJSONError(w, http.StatusConflict, "Another asset took one of its codes at the same moment; try again")
	case err != nil:
		writeStoreError(w, err, "restore the asset")
	default:
		writeJSON(w, http.StatusOK, map[string]any{"asset": s.shown(r, asset), "skipped_codes": skipped})
	}
}

// ConditionRequest sets an asset's condition, with a note saying what is
// wrong.
type ConditionRequest struct {
	Condition string `json:"condition"`
	Note      string `json:"note"`
}

// handleSetAssetCondition reports a problem with an asset, or marks it
// working again: PUT /api/v1/assets/{id}/condition. Reporting needs
// assets.report or assets.write; marking an asset ok needs assets.write.
func (s *Server) handleSetAssetCondition(w http.ResponseWriter, r *http.Request) {
	var req ConditionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !models.ValidCondition(req.Condition) {
		writeJSONError(w, http.StatusBadRequest, "condition must be ok, needs_maintenance or out_of_service")
		return
	}
	a, ok := s.assetFor(w, r, r.PathValue("id"), rbac.PermAssetsReport, rbac.PermAssetsWrite)
	if !ok {
		return
	}
	if req.Condition == models.ConditionOK && !Allows(r.Context(), rbac.PermAssetsWrite, a.Scopes) {
		writeJSONError(w, http.StatusForbidden, "Marking an asset working again needs assets.write")
		return
	}
	asset, changed, err := s.actingStore(r).SetAssetCondition(r.PathValue("id"), req.Condition, req.Note)
	switch {
	case errors.Is(err, store.ErrAssetNotFound):
		writeJSONError(w, http.StatusNotFound, "Asset not found")
	case err != nil:
		writeStoreError(w, err, "set the condition")
	default:
		writeJSON(w, http.StatusOK, map[string]any{"asset": s.shown(r, asset), "changed": changed})
	}
}
