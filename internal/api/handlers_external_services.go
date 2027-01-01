package api

import (
	"context"
	"net/http"

	"cashcache/internal/domain"
	"cashcache/internal/store"
)

func (s *Server) loadExternalServicesPrefs(ctx context.Context) domain.ExternalServicesPrefs {
	prefs, ok, err := store.GetSettingJSON[domain.ExternalServicesPrefs](ctx, s.store, domain.ExternalServicesPrefsKey)
	if err != nil || !ok {
		return domain.DefaultExternalServicesPrefs()
	}
	return prefs
}

func (s *Server) buildExternalServicesStatus(ctx context.Context, prefs domain.ExternalServicesPrefs) domain.ExternalServicesStatus {
	return domain.ExternalServicesStatus{
		ExternalServicesPrefs: prefs,
		MarketDataEnvEnabled:  s.marketData != nil && s.marketData.Enabled(),
	}
}

func (s *Server) handleGetExternalServices(w http.ResponseWriter, r *http.Request) {
	prefs := s.loadExternalServicesPrefs(r.Context())
	writeJSON(w, http.StatusOK, s.buildExternalServicesStatus(r.Context(), prefs))
}

func (s *Server) handleSaveExternalServices(w http.ResponseWriter, r *http.Request) {
	var req domain.ExternalServicesPrefs
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := store.SetSettingJSON(r.Context(), s.store, domain.ExternalServicesPrefsKey, req); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save external services preferences")
		return
	}
	writeJSON(w, http.StatusOK, s.buildExternalServicesStatus(r.Context(), req))
}

func (s *Server) handleClearExpenseRatioCache(w http.ResponseWriter, r *http.Request) {
	if s.marketData != nil {
		if err := s.marketData.ClearExpenseRatioCache(r.Context()); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to clear expense ratio cache")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
