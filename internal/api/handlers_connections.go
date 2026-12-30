package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"money/internal/auth"
	"money/internal/domain"
	"money/internal/store"
	syncsvc "money/internal/sync"
)

func canManageConnection(cur *domain.User, conn *domain.ProviderConnection) bool {
	if cur == nil || conn == nil {
		return false
	}
	if cur.Role == "owner" {
		return true
	}
	return conn.OwnerUserID != nil && *conn.OwnerUserID == cur.ID
}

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
	if user.Role != "owner" {
		writeError(w, http.StatusForbidden, "owner role required to link bank connections")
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
		if s.logger != nil {
			s.logger.Warn("SimpleFIN connection failed", "user_id", user.ID, "error", err)
		}
		writeError(w, http.StatusBadRequest, "failed to connect SimpleFIN Bridge — check your setup token")
		return
	}
	s.auditLog(r, "connection.simplefin_created", "user_id", user.ID, "connection_id", conn.ID)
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
	req.ConnectionID = strings.TrimSpace(req.ConnectionID)

	if req.ConnectionID != "" {
		conn, err := s.store.GetConnection(r.Context(), req.ConnectionID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusNotFound, "connection not found")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to load connection")
			return
		}
		// Strictly restrict Plaid Update Mode token generation to the connection's owner (or owner role for legacy unowned rows).
		isOwner := (conn.OwnerUserID != nil && *conn.OwnerUserID == user.ID) || (conn.OwnerUserID == nil && user.Role == "owner")
		if !isOwner {
			writeError(w, http.StatusForbidden, "only the connection owner can re-authenticate this Plaid link")
			return
		}
	} else if user.Role != "owner" {
		writeError(w, http.StatusForbidden, "owner role required to link bank connections")
		return
	}

	tok, err := s.sync.CreatePlaidLinkToken(r.Context(), user.ID, req.ConnectionID)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("Plaid link token creation failed", "user_id", user.ID, "error", err)
		}
		writeError(w, http.StatusBadRequest, "failed to create Plaid Link token")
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
	if user.Role != "owner" {
		writeError(w, http.StatusForbidden, "owner role required to link bank connections")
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
		if s.logger != nil {
			s.logger.Warn("Plaid token exchange failed", "user_id", user.ID, "error", err)
		}
		writeError(w, http.StatusBadRequest, "failed to exchange Plaid token")
		return
	}
	s.auditLog(r, "connection.plaid_created", "user_id", user.ID, "connection_id", conn.ID)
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
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := chi.URLParam(r, "id")
	conn, err := s.store.GetConnection(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "connection not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load connection")
		return
	}
	if !canManageConnection(user, conn) {
		writeError(w, http.StatusForbidden, "permission denied for this connection")
		return
	}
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
		if s.logger != nil {
			s.logger.Warn("connection sync failed", "connection_id", id, "error", err)
		}
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"error":    "connection sync failed",
			"sync_run": run,
		})
		return
	}
	writeJSON(w, http.StatusOK, run)
}

func (s *Server) handleListSyncRuns(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := chi.URLParam(r, "id")
	conn, err := s.store.GetConnection(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "connection not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load connection")
		return
	}
	if !canManageConnection(user, conn) {
		writeError(w, http.StatusForbidden, "permission denied for this connection")
		return
	}
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 && v <= 100 {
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
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := chi.URLParam(r, "id")
	existing, err := s.store.GetConnection(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "connection not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load connection")
		return
	}
	if !canManageConnection(user, existing) {
		writeError(w, http.StatusForbidden, "permission denied for this connection")
		return
	}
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
			if s.logger != nil {
				s.logger.Warn("resume sync failed", "connection_id", id, "error", syncErr)
			}
			resp["sync_error"] = "sync failed"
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
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := chi.URLParam(r, "id")
	existing, err := s.store.GetConnection(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "connection not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load connection")
		return
	}
	if !canManageConnection(user, existing) {
		writeError(w, http.StatusForbidden, "permission denied for this connection")
		return
	}
	var deletedAccounts int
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
	s.auditLog(r, "connection.purged", "user_id", user.ID, "connection_id", id, "deleted_accounts", deletedAccounts)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"deleted_accounts": deletedAccounts,
	})
}

func (s *Server) handleDeleteConnection(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := chi.URLParam(r, "id")
	existing, err := s.store.GetConnection(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "connection not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load connection")
		return
	}
	if !canManageConnection(user, existing) {
		writeError(w, http.StatusForbidden, "permission denied for this connection")
		return
	}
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
			if s.logger != nil {
				s.logger.Warn("connection disconnect failed", "connection_id", id, "revoke_provider", revokeProvider, "error", err)
			}
			if revokeProvider {
				writeError(w, http.StatusBadGateway, "failed to revoke connection with provider")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to disconnect connection")
			return
		}
		s.auditLog(r, "connection.deleted", "user_id", user.ID, "connection_id", id, "delete_data", deleteData, "revoke_provider", revokeProvider)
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
		s.auditLog(r, "connection.deleted", "user_id", user.ID, "connection_id", id, "delete_data", true)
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
	s.auditLog(r, "connection.deleted", "user_id", user.ID, "connection_id", id, "delete_data", false)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"deleted_data":     false,
		"deleted_accounts": 0,
		"provider_revoked": false,
	})
}
