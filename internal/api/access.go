package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/store"
)

// handleAccess says what a holder can do, where, and which assignment gives
// each (docs/access.md#effective-access): GET /api/v1/access/{kind}/{id},
// where kind is user, token or hook.
func (s *Server) handleAccess(w http.ResponseWriter, r *http.Request) {
	a, err := s.store.Access(r.PathValue("kind"), r.PathValue("id"))
	switch {
	case errors.Is(err, store.ErrHolderKind):
		writeJSONError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, store.ErrUserNotFound), errors.Is(err, store.ErrTokenNotFound), errors.Is(err, store.ErrIncomingNotFound):
		writeJSONError(w, http.StatusNotFound, "no such holder")
	case err != nil:
		writeServerError(w, err, "read the holder's access")
	default:
		writeJSON(w, http.StatusOK, map[string]any{"access": a})
	}
}

// handleAccessPreview says what roles would grant, each in every scope or
// narrowed to some, before they are given (docs/access.md#effective-access):
// POST /api/v1/access/preview with {"roles": [{"role_id", "scope_ids"}]}.
func (s *Server) handleAccessPreview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Roles []models.RoleAssignment `json:"roles"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "roles is required: a list of {role_id, scope_ids}")
		return
	}
	a, err := s.store.AccessPreview(req.Roles)
	switch {
	case errors.Is(err, store.ErrRoleNotFound), errors.Is(err, store.ErrScopeNotFound), errors.Is(err, store.ErrInvalidAssignment):
		writeJSONError(w, http.StatusBadRequest, err.Error())
	case err != nil:
		writeServerError(w, err, "work out what the roles grant")
	default:
		writeJSON(w, http.StatusOK, map[string]any{"access": a})
	}
}

// handleAccessWarnings lists what makes access other than it looks
// (docs/access.md#warnings): GET /api/v1/access/warnings.
func (s *Server) handleAccessWarnings(w http.ResponseWriter, r *http.Request) {
	ws, err := s.store.AccessWarnings()
	if err != nil {
		writeServerError(w, err, "read the access warnings")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"warnings": ws})
}
