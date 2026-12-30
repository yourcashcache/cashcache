package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"money/internal/auth"
	"money/internal/crypto"
	"money/internal/domain"
	"money/internal/store"
)

func (s *Server) generateWrappedDEK(userID string) (*string, error) {
	if s.cipher == nil {
		return nil, nil
	}
	dek, err := crypto.GenerateDEK()
	if err != nil {
		return nil, err
	}
	defer clear(dek)
	wrapped, err := crypto.WrapUserDEK(s.cipher, userID, dek)
	if err != nil {
		return nil, err
	}
	return &wrapped, nil
}

func (s *Server) ensureUserDEK(ctx context.Context, user *domain.User) (string, error) {
	if user.EncryptedDEK != nil && *user.EncryptedDEK != "" {
		return *user.EncryptedDEK, nil
	}
	wrapped, err := s.generateWrappedDEK(user.ID)
	if err != nil {
		return "", err
	}
	if wrapped == nil {
		return "", errors.New("encryption cipher unavailable")
	}
	if err := s.store.UpdateUserDEK(ctx, user.ID, *wrapped, 1); err != nil {
		return "", err
	}
	user.EncryptedDEK = wrapped
	user.DEKVersion = 1
	return *wrapped, nil
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	count, err := s.store.CountUsers(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to check initialization status")
		return
	}
	user, err := s.auth.CurrentUser(r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to check session")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	resp := map[string]any{
		"initialized":             count > 0,
		"authenticated":           user != nil,
		"user":                    user,
		"trusted_header_mode":     s.auth.TrustedHeader() != "",
		"passkey_login_available": s.hasAnyPasskeys(r.Context()),
	}
	if user != nil {
		resp["lock_prefs"] = s.loadAppLockPrefs(r.Context(), user.ID)
		resp["has_passkeys"] = s.userHasPasskeys(r.Context(), user.ID)
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleAuthSetup(w http.ResponseWriter, r *http.Request) {
	count, err := s.store.CountUsers(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to check users")
		return
	}
	if count > 0 {
		writeError(w, http.StatusConflict, "instance already initialized")
		return
	}

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if len(req.Username) < 2 {
		writeError(w, http.StatusBadRequest, "username must be at least 2 characters")
		return
	}
	if len(req.Password) < 8 {
		writeError(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to hash password")
		return
	}
	userID := domain.NewID()
	wrappedDEK, err := s.generateWrappedDEK(userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to provision encryption key")
		return
	}
	user := &domain.User{
		ID:           userID,
		Username:     req.Username,
		PasswordHash: hash,
		EncryptedDEK: wrappedDEK,
		DEKVersion:   1,
		Role:         "owner",
		CreatedAt:    domain.NowUTC(),
	}
	if err := s.store.CreateUser(r.Context(), user); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "username already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create user")
		return
	}
	if err := s.auth.CreateSession(r.Context(), w, user.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create session")
		return
	}
	writeJSON(w, http.StatusCreated, user)
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		TOTPCode string `json:"totp_code"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	user, err := s.store.GetUserByUsername(r.Context(), strings.TrimSpace(req.Username))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusUnauthorized, "invalid username or password")
			return
		}
		writeError(w, http.StatusInternalServerError, "login error")
		return
	}
	if !auth.VerifyPassword(req.Password, user.PasswordHash) {
		writeError(w, http.StatusUnauthorized, "invalid username or password")
		return
	}

	// Enforce TOTP 2FA if enabled on the user account
	if user.TOTPEnabled && user.TOTPSecretEncrypted != nil && s.cipher != nil {
		if strings.TrimSpace(req.TOTPCode) == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"error":         "two-factor authentication code required",
				"totp_required": true,
			})
			return
		}
		wrappedDEK := ""
		if user.EncryptedDEK != nil {
			wrappedDEK = *user.EncryptedDEK
		}
		secret, err := crypto.DecryptForUser(s.cipher, user.ID, wrappedDEK, crypto.PurposeTOTP, user.ID, *user.TOTPSecretEncrypted)
		if err != nil || !auth.VerifyTOTP(secret, req.TOTPCode, time.Now().UTC()) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"error":         "invalid two-factor authentication code",
				"totp_required": true,
			})
			return
		}
	}

	if err := s.auth.CreateSession(r.Context(), w, user.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create session")
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	s.auth.ClearSession(r.Context(), w, r)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !auth.VerifyPassword(req.CurrentPassword, user.PasswordHash) {
		writeError(w, http.StatusUnauthorized, "current password is incorrect")
		return
	}
	if len(req.NewPassword) < 8 {
		writeError(w, http.StatusBadRequest, "new password must be at least 8 characters")
		return
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to hash password")
		return
	}
	if err := s.store.UpdateUserPassword(r.Context(), user.ID, hash); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update password")
		return
	}
	s.auth.InvalidateUserSessions(user.ID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleTOTPSetup(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if s.cipher == nil {
		writeError(w, http.StatusServiceUnavailable, "encryption cipher unavailable")
		return
	}
	secret, uri, err := auth.GenerateTOTPSecret(user.Username)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed generating TOTP secret")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"secret":      secret,
		"otpauth_uri": uri,
	})
}

func (s *Server) handleTOTPEnable(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if s.cipher == nil {
		writeError(w, http.StatusServiceUnavailable, "encryption cipher unavailable")
		return
	}
	var req struct {
		Secret string `json:"secret"`
		Code   string `json:"code"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !auth.VerifyTOTP(req.Secret, req.Code, time.Now().UTC()) {
		writeError(w, http.StatusBadRequest, "invalid verification code")
		return
	}
	wrappedDEK, err := s.ensureUserDEK(r.Context(), user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed ensuring user encryption key")
		return
	}
	enc, err := crypto.EncryptForUser(s.cipher, user.ID, wrappedDEK, crypto.PurposeTOTP, user.ID, strings.TrimSpace(req.Secret))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed encrypting TOTP secret")
		return
	}
	if err := s.store.UpdateUserTOTP(r.Context(), user.ID, &enc); err != nil {
		writeError(w, http.StatusInternalServerError, "failed saving TOTP secret")
		return
	}
	s.auth.InvalidateUserSessions(user.ID)
	writeJSON(w, http.StatusOK, map[string]bool{"totp_enabled": true})
}

func (s *Server) handleTOTPDisable(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !user.TOTPEnabled || user.TOTPSecretEncrypted == nil {
		writeJSON(w, http.StatusOK, map[string]bool{"totp_enabled": false})
		return
	}
	var req struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !auth.VerifyPassword(req.Password, user.PasswordHash) {
		writeError(w, http.StatusUnauthorized, "invalid password")
		return
	}
	if s.cipher == nil {
		writeError(w, http.StatusServiceUnavailable, "encryption cipher unavailable")
		return
	}
	wrappedDEK := ""
	if user.EncryptedDEK != nil {
		wrappedDEK = *user.EncryptedDEK
	}
	secret, err := crypto.DecryptForUser(s.cipher, user.ID, wrappedDEK, crypto.PurposeTOTP, user.ID, *user.TOTPSecretEncrypted)
	if err != nil || !auth.VerifyTOTP(secret, req.Code, time.Now().UTC()) {
		writeError(w, http.StatusBadRequest, "invalid two-factor code")
		return
	}
	if err := s.store.UpdateUserTOTP(r.Context(), user.ID, nil); err != nil {
		writeError(w, http.StatusInternalServerError, "failed disabling TOTP")
		return
	}
	s.auth.InvalidateUserSessions(user.ID)
	writeJSON(w, http.StatusOK, map[string]bool{"totp_enabled": false})
}

// --- Household User Management (owner only) ---

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	cur, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if cur.Role != "owner" {
		writeError(w, http.StatusForbidden, "owner role required")
		return
	}
	users, err := s.store.ListUsers(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list users")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	cur, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if cur.Role != "owner" {
		writeError(w, http.StatusForbidden, "owner role required")
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if len(req.Username) < 2 || len(req.Password) < 8 {
		writeError(w, http.StatusBadRequest, "username (>=2 chars) and password (>=8 chars) required")
		return
	}
	role := strings.ToLower(strings.TrimSpace(req.Role))
	if role != "owner" && role != "member" {
		role = "member"
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to hash password")
		return
	}
	userID := domain.NewID()
	wrappedDEK, err := s.generateWrappedDEK(userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to provision encryption key")
		return
	}
	user := &domain.User{
		ID:           userID,
		Username:     req.Username,
		PasswordHash: hash,
		EncryptedDEK: wrappedDEK,
		DEKVersion:   1,
		Role:         role,
		CreatedAt:    domain.NowUTC(),
	}
	if err := s.store.CreateUser(r.Context(), user); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "username already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create user")
		return
	}
	writeJSON(w, http.StatusCreated, user)
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	cur, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if cur.Role != "owner" {
		writeError(w, http.StatusForbidden, "owner role required")
		return
	}
	targetID := chi.URLParam(r, "id")
	if targetID == cur.ID {
		writeError(w, http.StatusBadRequest, "cannot delete your own account")
		return
	}
	if err := s.store.DeleteUser(r.Context(), targetID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "user not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete user")
		return
	}
	s.auth.InvalidateUserSessions(targetID)
	s.deleteUserPasskeys(r.Context(), targetID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
