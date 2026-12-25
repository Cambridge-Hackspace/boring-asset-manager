package api

import (
	"errors"
	"net/http"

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
