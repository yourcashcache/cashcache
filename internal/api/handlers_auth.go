package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"cashcache/internal/auth"
	"cashcache/internal/crypto"
	"cashcache/internal/domain"
	"cashcache/internal/store"
)

type pendingTOTPEntry struct {
	secret    string
	expiresAt time.Time
}

const (
	pendingTOTPTLL        = 10 * time.Minute
	maxPendingTOTPEntries = 256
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

// verifyAndConsumeTOTP decrypts the user's TOTP secret, validates code, and consumes the time step to prevent replay.
// Returns (reason, errMsg); empty reason indicates success.
func (s *Server) verifyAndConsumeTOTP(ctx context.Context, user *domain.User, code string) (reason, errMsg string) {
	wrappedDEK := ""
	if user.EncryptedDEK != nil {
		wrappedDEK = *user.EncryptedDEK
	}
	secret, decErr := crypto.DecryptForUser(s.cipher, user.ID, wrappedDEK, crypto.PurposeTOTP, user.ID, *user.TOTPSecretEncrypted)
	step, valid := int64(0), false
	if decErr == nil {
		step, valid = auth.VerifyTOTPStep(secret, code, time.Now().UTC())
	}
	if !valid {
		return "bad_totp", "invalid two-factor authentication code"
	}
	consumed, cErr := s.store.ConsumeTOTPStep(ctx, user.ID, step)
	if cErr != nil || !consumed {
		return "totp_replay", "two-factor code already used — wait for the next code"
	}
	return "", ""
}

func (s *Server) rotateAllUserSessions(ctx context.Context, w http.ResponseWriter, userID string) error {
	_ = s.auth.InvalidateUserSessions(ctx, userID)
	return s.auth.CreateSession(ctx, w, userID)
}

func (s *Server) storePendingTOTP(userID, secret string) {
	now := time.Now().UTC()
	s.pendingTOTPMu.Lock()
	defer s.pendingTOTPMu.Unlock()
	if s.pendingTOTP == nil {
		s.pendingTOTP = make(map[string]pendingTOTPEntry)
	}
	for k, v := range s.pendingTOTP {
		if now.After(v.expiresAt) {
			delete(s.pendingTOTP, k)
		}
	}
	if len(s.pendingTOTP) >= maxPendingTOTPEntries {
		for k := range s.pendingTOTP {
			delete(s.pendingTOTP, k)
			break
		}
	}
	s.pendingTOTP[userID] = pendingTOTPEntry{
		secret:    secret,
		expiresAt: now.Add(pendingTOTPTLL),
	}
}

func (s *Server) takePendingTOTP(userID string, consume bool) (string, bool) {
	now := time.Now().UTC()
	s.pendingTOTPMu.Lock()
	defer s.pendingTOTPMu.Unlock()
	entry, ok := s.pendingTOTP[userID]
	if !ok {
		return "", false
	}
	if now.After(entry.expiresAt) {
		delete(s.pendingTOTP, userID)
		return "", false
	}
	if consume {
		delete(s.pendingTOTP, userID)
	}
	return entry.secret, true
}

func (s *Server) hasRecentAuth(r *http.Request) bool {
	if _, hasDevice := auth.DeviceTokenFromContext(r.Context()); hasDevice {
		return false
	}
	sess, ok := auth.SessionFromContext(r.Context())
	if !ok || sess == nil {
		// Trusted-header SSO mode has no local session cookie.
		return s.auth.TrustedHeader() != ""
	}
	ref := sess.CreatedAt
	if sess.AuthAt != nil && *sess.AuthAt != "" {
		ref = *sess.AuthAt
	}
	t, err := time.Parse(time.RFC3339, ref)
	if err != nil {
		return false
	}
	return time.Since(t) <= auth.StepUpWindow
}

func (s *Server) requireStepUp(w http.ResponseWriter, r *http.Request, user *domain.User, currentPassword string) bool {
	if s.hasRecentAuth(r) {
		return true
	}
	if currentPassword != "" && auth.VerifyPassword(currentPassword, user.PasswordHash) {
		_ = s.auth.MarkSessionReauthenticated(r.Context(), r)
		return true
	}
	writeJSON(w, http.StatusForbidden, map[string]any{
		"error":            "recent authentication required — unlock or re-enter your password and try again",
		"step_up_required": true,
	})
	return false
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	count, err := s.store.CountUsers(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to check initialization status")
		return
	}
	sess, user, err := s.auth.CurrentSession(r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to check session")
		return
	}
	resp := map[string]any{
		"initialized":             count > 0,
		"authenticated":           user != nil,
		"user":                    user,
		"trusted_header_mode":     s.auth.TrustedHeader() != "",
		"passkey_login_available": s.hasAnyPasskeys(r.Context()),
	}
	if user != nil {
		resp["lock_prefs"] = s.loadAppLockPrefs(r.Context(), sess, user.ID)
		resp["has_passkeys"] = s.userHasPasskeys(r.Context(), user.ID)
		resp["locked"] = sess != nil && s.auth.IsSessionIdleLocked(r.Context(), sess, user.ID)
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleAuthSetup(w http.ResponseWriter, r *http.Request) {
	ip := clientIPFromRequest(r)
	if !s.setupLimiter.Allow(ip) {
		writeError(w, http.StatusTooManyRequests, "too many setup attempts")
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
	if len(req.Username) < 2 || len(req.Username) > 64 {
		writeError(w, http.StatusBadRequest, "username must be between 2 and 64 characters")
		return
	}
	if len(req.Password) < 8 || len(req.Password) > 1024 {
		writeError(w, http.StatusBadRequest, "password must be between 8 and 1024 characters")
		return
	}

	// Fast pre-check before slow Argon2id hashing.
	count, err := s.store.CountUsers(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to check users")
		return
	}
	if count > 0 {
		writeError(w, http.StatusConflict, "instance already initialized")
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
	// Atomic first-owner insert eliminates concurrent setup TOCTOU races.
	if err := s.store.CreateFirstOwnerUser(r.Context(), user); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "instance already initialized")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create user")
		return
	}
	if err := s.auth.RotateSession(r.Context(), w, r, user.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create session")
		return
	}
	s.auditLog(r, "auth.setup", "user_id", user.ID, "username", user.Username)
	writeJSON(w, http.StatusCreated, user)
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIPFromRequest(r)
	if !s.loginIPLimiter.Allow(ip) {
		writeError(w, http.StatusTooManyRequests, "too many login attempts, please wait and try again")
		return
	}

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		TOTPCode string `json:"totp_code"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	username := strings.TrimSpace(req.Username)
	if username == "" || len(username) > 64 || len(req.Password) > 1024 {
		auth.VerifyDummyPassword(req.Password)
		writeError(w, http.StatusUnauthorized, "invalid username or password")
		return
	}
	if !s.loginUserLimiter.Allow(strings.ToLower(username)) {
		writeError(w, http.StatusTooManyRequests, "too many login attempts for this account, please wait")
		return
	}

	user, err := s.store.GetUserByUsername(r.Context(), username)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			auth.VerifyDummyPassword(req.Password)
			s.auditLog(r, "auth.login_failed", "reason", "unknown_user")
			writeError(w, http.StatusUnauthorized, "invalid username or password")
			return
		}
		writeError(w, http.StatusInternalServerError, "login error")
		return
	}
	if !auth.VerifyPassword(req.Password, user.PasswordHash) {
		s.auditLog(r, "auth.login_failed", "user_id", user.ID, "reason", "bad_password")
		writeError(w, http.StatusUnauthorized, "invalid username or password")
		return
	}

	// Fail closed if TOTP is enabled on the account.
	if user.TOTPEnabled {
		if s.cipher == nil || user.TOTPSecretEncrypted == nil {
			writeError(w, http.StatusServiceUnavailable, "two-factor authentication unavailable")
			return
		}
		if strings.TrimSpace(req.TOTPCode) == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"error":         "two-factor authentication code required",
				"totp_required": true,
			})
			return
		}
		if !s.totpLimiter.Allow(user.ID) {
			writeError(w, http.StatusTooManyRequests, "too many two-factor attempts, please wait")
			return
		}
		if reason, errMsg := s.verifyAndConsumeTOTP(r.Context(), user, req.TOTPCode); reason != "" {
			s.auditLog(r, "auth.login_failed", "user_id", user.ID, "reason", reason)
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"error":         errMsg,
				"totp_required": true,
			})
			return
		}
	}

	if err := s.auth.RotateSession(r.Context(), w, r, user.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create session")
		return
	}
	s.auditLog(r, "auth.login_success", "user_id", user.ID)
	writeJSON(w, http.StatusOK, user)
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if sess, user, err := s.auth.CurrentSession(r); err == nil && user != nil {
		s.auditLog(r, "auth.logout", "user_id", user.ID)
		if sess != nil && sess.ID != "" {
			_ = s.store.SetAppSetting(r.Context(), appLockSessionPrefsKey(sess.ID), "")
		}
	}
	s.auth.ClearSession(r.Context(), w, r)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleDeviceLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIPFromRequest(r)
	if !s.loginIPLimiter.Allow(ip) {
		writeError(w, http.StatusTooManyRequests, "too many login attempts, please wait and try again")
		return
	}

	var req struct {
		Username   string `json:"username"`
		Password   string `json:"password"`
		TOTPCode   string `json:"totp_code"`
		DeviceName string `json:"device_name"`
		Platform   string `json:"platform"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	deviceName := strings.TrimSpace(req.DeviceName)
	if deviceName == "" || len(deviceName) > 128 {
		writeError(w, http.StatusBadRequest, "device_name must be between 1 and 128 characters")
		return
	}
	platform := strings.ToLower(strings.TrimSpace(req.Platform))
	switch platform {
	case "ios", "android", "other":
	default:
		writeError(w, http.StatusBadRequest, "platform must be ios, android, or other")
		return
	}

	username := strings.TrimSpace(req.Username)
	if username == "" || len(username) > 64 || len(req.Password) > 1024 {
		auth.VerifyDummyPassword(req.Password)
		writeError(w, http.StatusUnauthorized, "invalid username or password")
		return
	}
	if !s.loginUserLimiter.Allow(strings.ToLower(username)) {
		writeError(w, http.StatusTooManyRequests, "too many login attempts for this account, please wait")
		return
	}

	user, err := s.store.GetUserByUsername(r.Context(), username)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			auth.VerifyDummyPassword(req.Password)
			s.auditLog(r, "auth.device_login_failed", "reason", "unknown_user")
			writeError(w, http.StatusUnauthorized, "invalid username or password")
			return
		}
		writeError(w, http.StatusInternalServerError, "login error")
		return
	}
	if !auth.VerifyPassword(req.Password, user.PasswordHash) {
		s.auditLog(r, "auth.device_login_failed", "user_id", user.ID, "reason", "bad_password")
		writeError(w, http.StatusUnauthorized, "invalid username or password")
		return
	}

	// Fail closed if TOTP is enabled on the account.
	if user.TOTPEnabled {
		if s.cipher == nil || user.TOTPSecretEncrypted == nil {
			writeError(w, http.StatusServiceUnavailable, "two-factor authentication unavailable")
			return
		}
		if strings.TrimSpace(req.TOTPCode) == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"error":         "two-factor authentication code required",
				"totp_required": true,
			})
			return
		}
		if !s.totpLimiter.Allow(user.ID) {
			writeError(w, http.StatusTooManyRequests, "too many two-factor attempts, please wait")
			return
		}
		if reason, errMsg := s.verifyAndConsumeTOTP(r.Context(), user, req.TOTPCode); reason != "" {
			s.auditLog(r, "auth.device_login_failed", "user_id", user.ID, "reason", reason)
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"error":         errMsg,
				"totp_required": true,
			})
			return
		}
	}

	token, dt, err := s.auth.CreateDeviceToken(r.Context(), user.ID, deviceName, platform)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create device token")
		return
	}
	s.auditLog(r, "auth.device_login_success", "user_id", user.ID, "device_id", dt.ID, "platform", platform)
	writeJSON(w, http.StatusOK, map[string]any{
		"token":  token,
		"device": dt.Summary(),
		"user":   user,
	})
}

func (s *Server) handleDeviceLogout(w http.ResponseWriter, r *http.Request) {
	dt, ok := auth.DeviceTokenFromContext(r.Context())
	if !ok || dt == nil {
		writeError(w, http.StatusUnauthorized, "device bearer token required")
		return
	}
	if err := s.auth.RevokeDeviceTokenByHash(r.Context(), dt.TokenHash); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to revoke device token")
		return
	}
	s.auditLog(r, "auth.device_logout", "user_id", dt.UserID, "device_id", dt.ID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleListDevices(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	curDT, _ := auth.DeviceTokenFromContext(r.Context())
	curID := ""
	if curDT != nil {
		curID = curDT.ID
	}
	devices, err := s.store.ListDeviceTokensByUserID(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list devices")
		return
	}
	now := time.Now().UTC()
	out := make([]domain.DeviceTokenSummary, 0, len(devices))
	for _, dt := range devices {
		if exp, pErr := time.Parse(time.RFC3339, dt.ExpiresAt); pErr == nil && now.After(exp) {
			continue
		}
		summary := dt.Summary()
		current := curID != "" && dt.ID == curID
		summary.Current = &current
		out = append(out, summary)
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": out})
}

func (s *Server) handleDeleteDevice(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := chi.URLParam(r, "id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "device id required")
		return
	}
	if err := s.auth.RevokeDeviceTokenByID(r.Context(), user.ID, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "device not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to revoke device")
		return
	}
	s.auditLog(r, "auth.device_revoked", "user_id", user.ID, "device_id", id)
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

func (s *Server) handleLockSession(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if err := s.auth.LockCurrentSession(r.Context(), r); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to lock session")
		return
	}
	s.auditLog(r, "auth.session_locked", "user_id", user.ID)
	writeJSON(w, http.StatusOK, map[string]bool{"locked": true})
}

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	curSess, _ := auth.SessionFromContext(r.Context())
	curID := ""
	if curSess != nil {
		curID = curSess.ID
	}
	sessions, err := s.store.ListSessionsByUserID(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list sessions")
		return
	}
	type sessionView struct {
		ID         string  `json:"id"`
		Current    bool    `json:"current"`
		CreatedAt  string  `json:"created_at"`
		LastSeenAt *string `json:"last_seen_at,omitempty"`
		ExpiresAt  string  `json:"expires_at"`
	}
	out := make([]sessionView, 0, len(sessions))
	for _, sess := range sessions {
		out = append(out, sessionView{
			ID:         sess.ID,
			Current:    sess.ID == curID,
			CreatedAt:  sess.CreatedAt,
			LastSeenAt: sess.LastSeenAt,
			ExpiresAt:  sess.ExpiresAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": out})
}

func (s *Server) handleRevokeOtherSessions(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	curSess, hasSess := auth.SessionFromContext(r.Context())
	var err error
	if hasSess && curSess != nil {
		err = s.auth.InvalidateUserSessionsExcept(r.Context(), user.ID, curSess.TokenHash)
	} else {
		err = s.auth.InvalidateUserSessions(r.Context(), user.ID)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to revoke sessions")
		return
	}
	s.auditLog(r, "auth.sessions_revoked_others", "user_id", user.ID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !s.authActionLimiter.Allow("pw:" + user.ID) {
		writeError(w, http.StatusTooManyRequests, "too many attempts, please wait")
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
	if len(req.CurrentPassword) > 1024 || len(req.NewPassword) > 1024 {
		writeError(w, http.StatusBadRequest, "password too long")
		return
	}
	if !auth.VerifyPassword(req.CurrentPassword, user.PasswordHash) {
		s.auditLog(r, "auth.password_change_failed", "user_id", user.ID)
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
	// Revoke ALL sessions and device tokens in DB and issue a fresh rotated session for the active caller.
	_ = s.auth.InvalidateUserDeviceTokens(r.Context(), user.ID)
	if err := s.rotateAllUserSessions(r.Context(), w, user.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "password updated, but failed creating new session")
		return
	}
	s.auditLog(r, "auth.password_changed", "user_id", user.ID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleTOTPSetup(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if user.TOTPEnabled {
		writeError(w, http.StatusConflict, "two-factor authentication is already enabled")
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
	s.storePendingTOTP(user.ID, secret)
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
	if user.TOTPEnabled {
		writeError(w, http.StatusConflict, "two-factor authentication is already enabled — disable it first")
		return
	}
	if s.cipher == nil {
		writeError(w, http.StatusServiceUnavailable, "encryption cipher unavailable")
		return
	}
	if !s.totpLimiter.Allow("enable:" + user.ID) {
		writeError(w, http.StatusTooManyRequests, "too many attempts, please wait")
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
		s.auditLog(r, "auth.totp_enable_failed", "user_id", user.ID, "reason", "bad_password")
		writeError(w, http.StatusUnauthorized, "current password is incorrect")
		return
	}
	secret, ok := s.takePendingTOTP(user.ID, false)
	if !ok {
		writeError(w, http.StatusBadRequest, "no pending TOTP setup found — start setup again")
		return
	}
	step, valid := auth.VerifyTOTPStep(secret, req.Code, time.Now().UTC())
	if !valid {
		writeError(w, http.StatusBadRequest, "invalid verification code")
		return
	}
	wrappedDEK, err := s.ensureUserDEK(r.Context(), user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed ensuring user encryption key")
		return
	}
	enc, err := crypto.EncryptForUser(s.cipher, user.ID, wrappedDEK, crypto.PurposeTOTP, user.ID, secret)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed encrypting TOTP secret")
		return
	}
	if err := s.store.UpdateUserTOTP(r.Context(), user.ID, &enc); err != nil {
		writeError(w, http.StatusInternalServerError, "failed saving TOTP secret")
		return
	}
	_, _ = s.store.ConsumeTOTPStep(r.Context(), user.ID, step)
	_, _ = s.takePendingTOTP(user.ID, true)
	// Revoke all pre-2FA sessions in DB and issue a fresh session for the caller.
	if err := s.rotateAllUserSessions(r.Context(), w, user.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "two-factor enabled, but failed creating new session")
		return
	}
	s.auditLog(r, "auth.totp_enabled", "user_id", user.ID)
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
	if !s.totpLimiter.Allow("disable:" + user.ID) {
		writeError(w, http.StatusTooManyRequests, "too many attempts, please wait")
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
		s.auditLog(r, "auth.totp_disable_failed", "user_id", user.ID, "reason", "bad_password")
		writeError(w, http.StatusUnauthorized, "invalid password")
		return
	}
	if s.cipher == nil {
		writeError(w, http.StatusServiceUnavailable, "encryption cipher unavailable")
		return
	}
	if reason, errMsg := s.verifyAndConsumeTOTP(r.Context(), user, req.Code); reason != "" {
		writeError(w, http.StatusBadRequest, errMsg)
		return
	}
	if err := s.store.UpdateUserTOTP(r.Context(), user.ID, nil); err != nil {
		writeError(w, http.StatusInternalServerError, "failed disabling TOTP")
		return
	}
	if err := s.rotateAllUserSessions(r.Context(), w, user.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "two-factor disabled, but failed creating new session")
		return
	}
	s.auditLog(r, "auth.totp_disabled", "user_id", user.ID)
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
		Username        string `json:"username"`
		Password        string `json:"password"`
		Role            string `json:"role"`
		CurrentPassword string `json:"current_password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !s.requireStepUp(w, r, cur, req.CurrentPassword) {
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if len(req.Username) < 2 || len(req.Username) > 64 || len(req.Password) < 8 || len(req.Password) > 1024 {
		writeError(w, http.StatusBadRequest, "username (2-64 chars) and password (8-1024 chars) required")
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
	s.auditLog(r, "users.created", "actor_id", cur.ID, "target_user_id", user.ID, "role", role)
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
	if !s.requireStepUp(w, r, cur, "") {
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
	_ = s.auth.InvalidateUserSessions(r.Context(), targetID)
	_ = s.auth.InvalidateUserDeviceTokens(r.Context(), targetID)
	s.auditLog(r, "users.deleted", "actor_id", cur.ID, "target_user_id", targetID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
