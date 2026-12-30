package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"money/internal/auth"
	"money/internal/domain"
	"money/internal/store"
)

const legacyWebAuthnPasskeysKey = "webauthn_passkeys_v1"

func appLockPrefsKey(userID string) string {
	return "app_lock_prefs_v1:" + userID
}

func appLockSessionPrefsKey(sessionID string) string {
	return "app_lock_session_v1:" + sessionID
}

// migrateLegacyPasskeys copies any passkeys stored in the legacy app_settings JSON blob
// into the normalized passkey_credentials table and clears the legacy blob.
func (s *Server) migrateLegacyPasskeys(ctx context.Context) {
	raw, err := s.store.GetAppSetting(ctx, legacyWebAuthnPasskeysKey)
	if err != nil || strings.TrimSpace(raw) == "" {
		return
	}
	var list []domain.PasskeyCredential
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		if s.logger != nil {
			s.logger.Warn("failed parsing legacy webauthn_passkeys_v1 for migration", "error", err)
		}
		return
	}
	if len(list) == 0 {
		return
	}
	migrated := 0
	for i := range list {
		cred := list[i]
		if cred.CredentialID == "" || cred.UserID == "" || cred.PublicKey == "" {
			continue
		}
		if err := s.store.CreatePasskey(ctx, &cred); err == nil {
			migrated++
		} else if !errors.Is(err, store.ErrConflict) && s.logger != nil {
			s.logger.Warn("failed migrating legacy passkey", "passkey_id", cred.ID, "error", err)
		}
	}
	// Clear legacy blob only after migration attempt completes cleanly.
	_ = s.store.SetAppSetting(ctx, legacyWebAuthnPasskeysKey, "[]")
	if migrated > 0 && s.logger != nil {
		s.logger.Info("migrated legacy passkeys to passkey_credentials table", "count", migrated)
	}
}

func (s *Server) hasAnyPasskeys(ctx context.Context) bool {
	count, err := s.store.CountPasskeys(ctx)
	return err == nil && count > 0
}

func (s *Server) userHasPasskeys(ctx context.Context, userID string) bool {
	list, err := s.store.ListPasskeysByUser(ctx, userID)
	return err == nil && len(list) > 0
}

func (s *Server) loadAppLockPrefsWithScope(ctx context.Context, sess *domain.Session, userID string) (effective, accountDefault auth.AppLockPrefs, scope string) {
	accountDefault = auth.DefaultAppLockPrefs()
	if raw, err := s.store.GetAppSetting(ctx, appLockPrefsKey(userID)); err == nil && strings.TrimSpace(raw) != "" {
		var parsed auth.AppLockPrefs
		if err := json.Unmarshal([]byte(raw), &parsed); err == nil {
			accountDefault = auth.NormalizeAppLockPrefs(parsed)
		}
	}
	if sess != nil && sess.ID != "" {
		if raw, err := s.store.GetAppSetting(ctx, appLockSessionPrefsKey(sess.ID)); err == nil && strings.TrimSpace(raw) != "" {
			var parsed auth.AppLockPrefs
			if err := json.Unmarshal([]byte(raw), &parsed); err == nil {
				return auth.NormalizeAppLockPrefs(parsed), accountDefault, "device"
			}
		}
	}
	return accountDefault, accountDefault, "default"
}

func (s *Server) loadAppLockPrefs(ctx context.Context, sess *domain.Session, userID string) auth.AppLockPrefs {
	effective, _, _ := s.loadAppLockPrefsWithScope(ctx, sess, userID)
	return effective
}

func (s *Server) saveAppLockPrefs(ctx context.Context, userID string, prefs auth.AppLockPrefs) error {
	prefs = auth.NormalizeAppLockPrefs(prefs)
	b, err := json.Marshal(prefs)
	if err != nil {
		return err
	}
	return s.store.SetAppSetting(ctx, appLockPrefsKey(userID), string(b))
}

func (s *Server) saveSessionAppLockPrefs(ctx context.Context, sessionID string, prefs auth.AppLockPrefs) error {
	prefs = auth.NormalizeAppLockPrefs(prefs)
	b, err := json.Marshal(prefs)
	if err != nil {
		return err
	}
	return s.store.SetAppSetting(ctx, appLockSessionPrefsKey(sessionID), string(b))
}

type allowCredentialDescriptor struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

func buildAllowCredentials(list []domain.PasskeyCredential) []allowCredentialDescriptor {
	out := make([]allowCredentialDescriptor, 0, len(list))
	for _, p := range list {
		out = append(out, allowCredentialDescriptor{
			Type: "public-key",
			ID:   p.CredentialID,
		})
	}
	return out
}

func (s *Server) handlePasskeyStatus(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	mine, err := s.store.ListPasskeysByUser(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load passkeys")
		return
	}
	summaries := make([]domain.PasskeySummary, 0, len(mine))
	for _, p := range mine {
		summaries = append(summaries, p.Summary())
	}
	sess, _ := auth.SessionFromContext(r.Context())
	prefs, defPrefs, scope := s.loadAppLockPrefsWithScope(r.Context(), sess, user.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"passkeys":           summaries,
		"lock_prefs":         prefs,
		"default_lock_prefs": defPrefs,
		"lock_prefs_scope":   scope,
		"has_passkeys":       len(summaries) > 0,
	})
}

func (s *Server) handleUpdateLockPrefs(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	sess, _ := auth.SessionFromContext(r.Context())

	var req struct {
		auth.AppLockPrefs
		Scope          string `json:"scope"`
		ResetToDefault bool   `json:"reset_to_default"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.ResetToDefault && sess != nil && sess.ID != "" {
		if err := s.store.SetAppSetting(r.Context(), appLockSessionPrefsKey(sess.ID), ""); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to reset device app lock settings")
			return
		}
		_, defPrefs, _ := s.loadAppLockPrefsWithScope(r.Context(), nil, user.ID)
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled":                    defPrefs.Enabled,
			"timeout_minutes":            defPrefs.TimeoutMinutes,
			"require_on_launch":          defPrefs.RequireOnLaunch,
			"privacy_blur_on_background": defPrefs.PrivacyBlurOnBackground,
			"scope":                      "default",
			"default_lock_prefs":         defPrefs,
		})
		return
	}

	prefs := auth.NormalizeAppLockPrefs(req.AppLockPrefs)
	scope := strings.ToLower(strings.TrimSpace(req.Scope))
	if scope != "default" && scope != "device" {
		if sess != nil && sess.ID != "" {
			scope = "device"
		} else {
			scope = "default"
		}
	}

	var err error
	if scope == "device" && sess != nil && sess.ID != "" {
		err = s.saveSessionAppLockPrefs(r.Context(), sess.ID, prefs)
	} else {
		scope = "default"
		err = s.saveAppLockPrefs(r.Context(), user.ID, prefs)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save app lock settings")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":                    prefs.Enabled,
		"timeout_minutes":            prefs.TimeoutMinutes,
		"require_on_launch":          prefs.RequireOnLaunch,
		"privacy_blur_on_background": prefs.PrivacyBlurOnBackground,
		"scope":                      scope,
	})
}

func (s *Server) handlePasskeyRegisterBegin(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !s.requireStepUp(w, r, user, "") {
		return
	}
	rpID, origin, err := s.auth.ResolveWebAuthnOrigin(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	challenge, err := s.auth.IssueWebAuthnChallenge("register", user.ID, rpID, origin)
	if err != nil {
		if errors.Is(err, auth.ErrTooManyChallenges) {
			writeError(w, http.StatusTooManyRequests, "too many pending passkey requests")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create WebAuthn challenge")
		return
	}
	existing, err := s.store.ListPasskeysByUser(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load passkeys")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"challenge": challenge,
		"rp": map[string]string{
			"id":   rpID,
			"name": "Money",
		},
		"user": map[string]string{
			"id":          base64.RawURLEncoding.EncodeToString([]byte(user.ID)),
			"name":        user.Username,
			"displayName": user.Username,
		},
		"pubKeyCredParams": []map[string]any{
			{"type": "public-key", "alg": auth.WebAuthnCOSEAlgES256},
			{"type": "public-key", "alg": auth.WebAuthnCOSEAlgEdDSA},
			{"type": "public-key", "alg": auth.WebAuthnCOSEAlgRS256},
		},
		"timeout":     60000,
		"attestation": "none",
		"authenticatorSelection": map[string]any{
			"authenticatorAttachment": "platform",
			"residentKey":             "required",
			"requireResidentKey":      true,
			"userVerification":        "required",
		},
		"excludeCredentials": buildAllowCredentials(existing),
	})
}

func (s *Server) handlePasskeyRegisterFinish(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !s.requireStepUp(w, r, user, "") {
		return
	}
	var req struct {
		Label    string `json:"label"`
		ID       string `json:"id"`
		RawID    string `json:"rawId"`
		Response struct {
			ClientDataJSON    string `json:"clientDataJSON"`
			AttestationObject string `json:"attestationObject"`
		} `json:"response"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	challengeStr, err := auth.ExtractWebAuthnChallenge(req.Response.ClientDataJSON)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ch, err := s.auth.ConsumeWebAuthnChallenge(challengeStr, "register", user.ID)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	rawID := req.RawID
	if rawID == "" {
		rawID = req.ID
	}
	credID, pubKey, alg, signCount, err := auth.VerifyWebAuthnRegistration(
		req.Response.ClientDataJSON,
		req.Response.AttestationObject,
		rawID,
		ch.Challenge,
		ch.RPID,
		ch.Origin,
	)
	if err != nil {
		writeError(w, http.StatusBadRequest, "passkey verification failed")
		return
	}

	label := strings.TrimSpace(req.Label)
	if label == "" {
		label = "Device Passkey"
	}
	if len(label) > 64 {
		label = label[:64]
	}

	cred := domain.PasskeyCredential{
		ID:           domain.NewID(),
		UserID:       user.ID,
		CredentialID: credID,
		PublicKey:    pubKey,
		Alg:          alg,
		Label:        label,
		SignCount:    signCount,
		CreatedAt:    domain.NowUTC(),
	}

	if err := s.store.CreatePasskey(r.Context(), &cred); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "this passkey is already registered")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to save passkey")
		return
	}
	s.auditLog(r, "passkey.registered", "user_id", user.ID, "passkey_id", cred.ID)
	writeJSON(w, http.StatusCreated, cred.Summary())
}

func (s *Server) handleDeletePasskey(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !s.requireStepUp(w, r, user, "") {
		return
	}
	id := chi.URLParam(r, "id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing passkey id")
		return
	}

	if err := s.store.DeletePasskey(r.Context(), user.ID, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "passkey not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete passkey")
		return
	}
	s.auditLog(r, "passkey.deleted", "user_id", user.ID, "passkey_id", id)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handlePasskeyUnlockBegin(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !s.authActionLimiter.Allow("pk_unlock:" + user.ID) {
		writeError(w, http.StatusTooManyRequests, "too many attempts, please wait")
		return
	}
	rpID, origin, err := s.auth.ResolveWebAuthnOrigin(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	mine, err := s.store.ListPasskeysByUser(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load passkeys")
		return
	}
	if len(mine) == 0 {
		writeError(w, http.StatusNotFound, "no passkeys registered for this account")
		return
	}
	challenge, err := s.auth.IssueWebAuthnChallenge("unlock", user.ID, rpID, origin)
	if err != nil {
		if errors.Is(err, auth.ErrTooManyChallenges) {
			writeError(w, http.StatusTooManyRequests, "too many pending passkey requests")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create WebAuthn challenge")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"challenge":        challenge,
		"rpId":             rpID,
		"timeout":          60000,
		"userVerification": "required",
		"allowCredentials": buildAllowCredentials(mine),
	})
}

func (s *Server) handlePasskeyUnlockFinish(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !s.authActionLimiter.Allow("pk_unlock_fin:" + user.ID) {
		writeError(w, http.StatusTooManyRequests, "too many attempts, please wait")
		return
	}
	var req struct {
		ID       string `json:"id"`
		RawID    string `json:"rawId"`
		Response struct {
			ClientDataJSON    string `json:"clientDataJSON"`
			AuthenticatorData string `json:"authenticatorData"`
			Signature         string `json:"signature"`
		} `json:"response"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	challengeStr, err := auth.ExtractWebAuthnChallenge(req.Response.ClientDataJSON)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ch, err := s.auth.ConsumeWebAuthnChallenge(challengeStr, "unlock", user.ID)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	credID := req.RawID
	if credID == "" {
		credID = req.ID
	}

	cred, err := s.store.GetPasskeyByCredentialID(r.Context(), credID)
	if err != nil || cred.UserID != user.ID {
		writeError(w, http.StatusUnauthorized, "passkey not recognized for this account")
		return
	}
	newSC, err := auth.VerifyWebAuthnAssertion(
		req.Response.ClientDataJSON,
		req.Response.AuthenticatorData,
		req.Response.Signature,
		ch.Challenge,
		ch.RPID,
		ch.Origin,
		*cred,
	)
	if err != nil {
		s.auditLog(r, "auth.unlock_failed", "user_id", user.ID, "method", "passkey")
		writeError(w, http.StatusUnauthorized, "biometric verification failed")
		return
	}
	if err := s.store.UpdatePasskeyUsage(r.Context(), cred.ID, newSC, domain.NowUTC()); err != nil && s.logger != nil {
		s.logger.Warn("failed updating passkey usage", "passkey_id", cred.ID, "error", err)
	}
	if err := s.auth.UnlockCurrentSession(r.Context(), r); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to unlock session")
		return
	}
	s.auditLog(r, "auth.unlock_success", "user_id", user.ID, "method", "passkey")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleUnlockWithPassword(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !s.authActionLimiter.Allow("unlock_pw:" + user.ID) {
		writeError(w, http.StatusTooManyRequests, "too many unlock attempts, please wait")
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(req.Password) > 1024 || !auth.VerifyPassword(req.Password, user.PasswordHash) {
		s.auditLog(r, "auth.unlock_failed", "user_id", user.ID, "method", "password")
		writeError(w, http.StatusUnauthorized, "incorrect password")
		return
	}
	if err := s.auth.UnlockCurrentSession(r.Context(), r); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to unlock session")
		return
	}
	s.auditLog(r, "auth.unlock_success", "user_id", user.ID, "method", "password")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handlePasskeyLoginBegin(w http.ResponseWriter, r *http.Request) {
	ip := clientIPFromRequest(r)
	if !s.passkeyBeginLimiter.Allow(ip) {
		writeError(w, http.StatusTooManyRequests, "too many requests, please wait")
		return
	}
	rpID, origin, err := s.auth.ResolveWebAuthnOrigin(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req struct {
		Username string `json:"username"`
	}
	_ = decodeJSON(r, &req)
	username := strings.TrimSpace(req.Username)

	// Avoid disclosing registered credential IDs or enumerating usernames on unauthenticated endpoints.
	// Discoverable credentials work with an empty allowCredentials slice; usernameless login never dumps all IDs.
	_ = username

	challenge, err := s.auth.IssueWebAuthnChallenge("login", "", rpID, origin)
	if err != nil {
		if errors.Is(err, auth.ErrTooManyChallenges) {
			writeError(w, http.StatusTooManyRequests, "too many pending authentication requests")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create WebAuthn challenge")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"challenge":        challenge,
		"rpId":             rpID,
		"timeout":          60000,
		"userVerification": "required",
		"allowCredentials": []allowCredentialDescriptor{},
	})
}

func (s *Server) handlePasskeyLoginFinish(w http.ResponseWriter, r *http.Request) {
	ip := clientIPFromRequest(r)
	if !s.loginIPLimiter.Allow(ip) {
		writeError(w, http.StatusTooManyRequests, "too many login attempts, please wait")
		return
	}
	var req struct {
		ID       string `json:"id"`
		RawID    string `json:"rawId"`
		Response struct {
			ClientDataJSON    string `json:"clientDataJSON"`
			AuthenticatorData string `json:"authenticatorData"`
			Signature         string `json:"signature"`
			UserHandle        string `json:"userHandle"`
		} `json:"response"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	challengeStr, err := auth.ExtractWebAuthnChallenge(req.Response.ClientDataJSON)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ch, err := s.auth.ConsumeWebAuthnChallenge(challengeStr, "login", "")
	if err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	credID := req.RawID
	if credID == "" {
		credID = req.ID
	}

	cred, err := s.store.GetPasskeyByCredentialID(r.Context(), credID)
	if err != nil {
		s.auditLog(r, "auth.login_failed", "method", "passkey", "reason", "unknown_credential")
		writeError(w, http.StatusUnauthorized, "passkey not recognized")
		return
	}
	newSC, err := auth.VerifyWebAuthnAssertion(
		req.Response.ClientDataJSON,
		req.Response.AuthenticatorData,
		req.Response.Signature,
		ch.Challenge,
		ch.RPID,
		ch.Origin,
		*cred,
	)
	if err != nil {
		s.auditLog(r, "auth.login_failed", "user_id", cred.UserID, "method", "passkey", "reason", "bad_signature")
		writeError(w, http.StatusUnauthorized, "passkey verification failed")
		return
	}
	if err := s.store.UpdatePasskeyUsage(r.Context(), cred.ID, newSC, domain.NowUTC()); err != nil && s.logger != nil {
		s.logger.Warn("failed updating passkey usage", "passkey_id", cred.ID, "error", err)
	}

	user, err := s.store.GetUserByID(r.Context(), cred.UserID)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "account not found")
		return
	}
	if err := s.auth.RotateSession(r.Context(), w, r, user.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create session")
		return
	}
	s.auditLog(r, "auth.login_success", "user_id", user.ID, "method", "passkey")
	writeJSON(w, http.StatusOK, user)
}
