package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"money/internal/auth"
	"money/internal/store"
	syncsvc "money/internal/sync"
)

func (s *Server) handleListConnections(w http.ResponseWriter, r *http.Request) {
	conns, err := s.store.ListConnections(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list connections")
		return
	}
	plaidConfigured := false
	plaidEnv := "sandbox"
	plaidRedirect := ""
	if s.sync != nil {
		plaidConfigured = s.sync.PlaidConfigured()
		plaidEnv = s.sync.PlaidEnv()
		plaidRedirect = s.sync.PlaidRedirectURI()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"connections":        conns,
		"plaid_configured":   plaidConfigured,
		"plaid_env":          plaidEnv,
		"plaid_redirect_uri": plaidRedirect,
	})
}

func (s *Server) handleConnectSimpleFIN(w http.ResponseWriter, r *http.Request) {
	if s.sync == nil {
		writeError(w, http.StatusServiceUnavailable, "sync service unavailable")
		return
	}
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req struct {
		SetupToken string `json:"setup_token"`
		Label      string `json:"label"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	conn, run, err := s.sync.ConnectSimpleFIN(r.Context(), user.ID, req.SetupToken, req.Label)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"connection": conn,
		"sync_run":   run,
	})
}

func (s *Server) handlePlaidLinkToken(w http.ResponseWriter, r *http.Request) {
	if s.sync == nil || !s.sync.PlaidConfigured() {
		writeError(w, http.StatusBadRequest, "Plaid is not configured (set PLAID_CLIENT_ID and PLAID_SECRET)")
		return
	}
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req struct {
		ConnectionID string `json:"connection_id"`
	}
	_ = decodeJSON(r, &req)

	tok, err := s.sync.CreatePlaidLinkToken(r.Context(), user.ID, req.ConnectionID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"link_token": tok})
}

func (s *Server) handlePlaidExchange(w http.ResponseWriter, r *http.Request) {
	if s.sync == nil || !s.sync.PlaidConfigured() {
		writeError(w, http.StatusBadRequest, "Plaid is not configured")
		return
	}
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req struct {
		PublicToken     string `json:"public_token"`
		InstitutionName string `json:"institution_name"`
	}
	if err := decodeJSON(r, &req); err != nil || req.PublicToken == "" {
		writeError(w, http.StatusBadRequest, "public_token is required")
		return
	}
	conn, run, err := s.sync.ConnectPlaid(r.Context(), user.ID, req.PublicToken, req.InstitutionName)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"connection": conn,
		"sync_run":   run,
	})
}

func (s *Server) handleSyncConnection(w http.ResponseWriter, r *http.Request) {
	if s.sync == nil {
		writeError(w, http.StatusServiceUnavailable, "sync service unavailable")
		return
	}
	id := chi.URLParam(r, "id")
	fullHistory := strings.EqualFold(r.URL.Query().Get("full_history"), "true")
	run, err := s.sync.SyncConnectionWithOptions(r.Context(), id, fullHistory)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "connection not found")
			return
		}
		if errors.Is(err, syncsvc.ErrSyncInProgress) || errors.Is(err, syncsvc.ErrSyncPaused) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"error":    err.Error(),
			"sync_run": run,
		})
		return
	}
	writeJSON(w, http.StatusOK, run)
}

func (s *Server) handleListSyncRuns(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			limit = v
		}
	}
	runs, err := s.store.ListSyncRuns(r.Context(), id, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list sync runs")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

func (s *Server) handleUpdateConnection(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		SyncEnabled *bool `json:"sync_enabled"`
		DeleteData  bool  `json:"delete_data"`
		SyncNow     bool  `json:"sync_now"`
	}
	if err := decodeJSON(r, &req); err != nil || req.SyncEnabled == nil {
		writeError(w, http.StatusBadRequest, "sync_enabled boolean is required")
		return
	}

	ctx := r.Context()
	var deletedAccounts int
	var err error
	if s.sync != nil {
		deletedAccounts, err = s.sync.SetSyncEnabled(ctx, id, *req.SyncEnabled, req.DeleteData)
	} else {
		if err = s.store.SetConnectionSyncEnabled(ctx, id, *req.SyncEnabled); err == nil && !*req.SyncEnabled && req.DeleteData {
			deletedAccounts, err = s.store.PurgeConnectionData(ctx, id, true)
		}
	}
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "connection not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update connection")
		return
	}

	resp := map[string]any{
		"deleted_accounts": deletedAccounts,
	}
	if *req.SyncEnabled && req.SyncNow && s.sync != nil {
		run, syncErr := s.sync.SyncConnection(ctx, id)
		resp["sync_run"] = run
		if syncErr != nil {
			resp["sync_error"] = syncErr.Error()
		}
	}

	conn, err := s.store.GetConnection(ctx, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to reload connection")
		return
	}
	resp["connection"] = conn
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handlePurgeConnectionData(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var deletedAccounts int
	var err error
	if s.sync != nil {
		deletedAccounts, err = s.sync.PurgeConnectionData(r.Context(), id)
	} else {
		deletedAccounts, err = s.store.PurgeConnectionData(r.Context(), id, true)
	}
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "connection not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to clear connection data")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"deleted_accounts": deletedAccounts,
	})
}

func (s *Server) handleDeleteConnection(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	rawDelete := strings.TrimSpace(r.URL.Query().Get("delete_data"))
	deleteData := strings.EqualFold(rawDelete, "true") || rawDelete == "1"
	rawRevoke := strings.TrimSpace(r.URL.Query().Get("revoke_provider"))
	revokeProvider := strings.EqualFold(rawRevoke, "true") || rawRevoke == "1"

	if s.sync != nil {
		deletedAccounts, providerRevoked, err := s.sync.DisconnectConnection(r.Context(), id, deleteData, revokeProvider)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusNotFound, "connection not found")
				return
			}
			if revokeProvider {
				writeError(w, http.StatusBadGateway, err.Error())
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to disconnect connection")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":               true,
			"deleted_data":     deleteData,
			"deleted_accounts": deletedAccounts,
			"provider_revoked": providerRevoked,
		})
		return
	}

	if deleteData {
		deletedAccounts, err := s.store.DeleteConnectionWithData(r.Context(), id)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusNotFound, "connection not found")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to delete connection and history")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":               true,
			"deleted_data":     true,
			"deleted_accounts": deletedAccounts,
			"provider_revoked": false,
		})
		return
	}

	if err := s.store.DeleteConnection(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "connection not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete connection")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"deleted_data":     false,
		"deleted_accounts": 0,
		"provider_revoked": false,
	})
}
