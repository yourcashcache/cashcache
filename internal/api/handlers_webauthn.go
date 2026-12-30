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

const webauthnPasskeysKey = "webauthn_passkeys_v1"

func appLockPrefsKey(userID string) string {
	return "app_lock_prefs_v1:" + userID
}

func (s *Server) loadAllPasskeysLocked(ctx context.Context) ([]auth.PasskeyCredential, error) {
	raw, err := s.store.GetAppSetting(ctx, webauthnPasskeysKey)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return []auth.PasskeyCredential{}, nil
		}
		return nil, err
	}
	if strings.TrimSpace(raw) == "" {
		return []auth.PasskeyCredential{}, nil
	}
	var list []auth.PasskeyCredential
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return []auth.PasskeyCredential{}, nil
	}
	if list == nil {
		list = []auth.PasskeyCredential{}
	}
	return list, nil
}

func (s *Server) saveAllPasskeysLocked(ctx context.Context, list []auth.PasskeyCredential) error {
	if list == nil {
		list = []auth.PasskeyCredential{}
	}
	b, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return s.store.SetAppSetting(ctx, webauthnPasskeysKey, string(b))
}

func (s *Server) hasAnyPasskeys(ctx context.Context) bool {
	s.passkeyMu.Lock()
	defer s.passkeyMu.Unlock()
	list, err := s.loadAllPasskeysLocked(ctx)
	return err == nil && len(list) > 0
}

func (s *Server) userHasPasskeys(ctx context.Context, userID string) bool {
	s.passkeyMu.Lock()
	defer s.passkeyMu.Unlock()
	list, err := s.loadAllPasskeysLocked(ctx)
	if err != nil {
		return false
	}
	for _, p := range list {
		if p.UserID == userID {
			return true
		}
	}
	return false
}

func (s *Server) deleteUserPasskeys(ctx context.Context, userID string) {
	s.passkeyMu.Lock()
	defer s.passkeyMu.Unlock()
	list, err := s.loadAllPasskeysLocked(ctx)
	if err != nil || len(list) == 0 {
		return
	}
	kept := make([]auth.PasskeyCredential, 0, len(list))
	changed := false
	for _, p := range list {
		if p.UserID == userID {
			changed = true
			continue
		}
		kept = append(kept, p)
	}
	if changed {
		_ = s.saveAllPasskeysLocked(ctx, kept)
	}
}

func (s *Server) loadAppLockPrefs(ctx context.Context, userID string) auth.AppLockPrefs {
	raw, err := s.store.GetAppSetting(ctx, appLockPrefsKey(userID))
	if err != nil || strings.TrimSpace(raw) == "" {
		return auth.DefaultAppLockPrefs()
	}
	var prefs auth.AppLockPrefs
	if err := json.Unmarshal([]byte(raw), &prefs); err != nil {
		return auth.DefaultAppLockPrefs()
	}
	return auth.NormalizeAppLockPrefs(prefs)
}

func (s *Server) saveAppLockPrefs(ctx context.Context, userID string, prefs auth.AppLockPrefs) error {
	prefs = auth.NormalizeAppLockPrefs(prefs)
	b, err := json.Marshal(prefs)
	if err != nil {
		return err
	}
	return s.store.SetAppSetting(ctx, appLockPrefsKey(userID), string(b))
}

type allowCredentialDescriptor struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

func buildAllowCredentials(list []auth.PasskeyCredential) []allowCredentialDescriptor {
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
	s.passkeyMu.Lock()
	all, err := s.loadAllPasskeysLocked(r.Context())
	s.passkeyMu.Unlock()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load passkeys")
		return
	}
	summaries := make([]auth.PasskeySummary, 0)
	for _, p := range all {
		if p.UserID == user.ID {
			summaries = append(summaries, p.Summary())
		}
	}
	prefs := s.loadAppLockPrefs(r.Context(), user.ID)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"passkeys":     summaries,
		"lock_prefs":   prefs,
		"has_passkeys": len(summaries) > 0,
	})
}

func (s *Server) handleUpdateLockPrefs(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req auth.AppLockPrefs
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req = auth.NormalizeAppLockPrefs(req)
	if err := s.saveAppLockPrefs(r.Context(), user.ID, req); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save app lock settings")
		return
	}
	writeJSON(w, http.StatusOK, req)
}

func (s *Server) handlePasskeyRegisterBegin(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	rpID, origin, err := auth.ResolveWebAuthnOrigin(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	challenge, err := s.auth.IssueWebAuthnChallenge("register", user.ID, rpID, origin)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create WebAuthn challenge")
		return
	}
	s.passkeyMu.Lock()
	all, err := s.loadAllPasskeysLocked(r.Context())
	s.passkeyMu.Unlock()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load passkeys")
		return
	}
	var existing []auth.PasskeyCredential
	for _, p := range all {
		if p.UserID == user.ID {
			existing = append(existing, p)
		}
	}
	w.Header().Set("Cache-Control", "no-store")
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
			{"type": "public-key", "alg": auth.WebAuthnCOSEAlgRS256},
		},
		"timeout":     60000,
		"attestation": "none",
		"authenticatorSelection": map[string]any{
			"authenticatorAttachment": "platform",
			"residentKey":             "preferred",
			"requireResidentKey":      false,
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
		writeError(w, http.StatusBadRequest, "passkey verification failed: "+err.Error())
		return
	}

	label := strings.TrimSpace(req.Label)
	if label == "" {
		label = "Device Passkey"
	}
	if len(label) > 64 {
		label = label[:64]
	}

	cred := auth.PasskeyCredential{
		ID:           domain.NewID(),
		UserID:       user.ID,
		CredentialID: credID,
		PublicKey:    pubKey,
		Alg:          alg,
		Label:        label,
		SignCount:    signCount,
		CreatedAt:    domain.NowUTC(),
	}

	s.passkeyMu.Lock()
	defer s.passkeyMu.Unlock()
	all, err := s.loadAllPasskeysLocked(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load passkeys")
		return
	}
	for _, existing := range all {
		if existing.CredentialID == credID {
			writeError(w, http.StatusConflict, "this passkey is already registered")
			return
		}
	}
	all = append(all, cred)
	if err := s.saveAllPasskeysLocked(r.Context(), all); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save passkey")
		return
	}
	writeJSON(w, http.StatusCreated, cred.Summary())
}

func (s *Server) handleDeletePasskey(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := chi.URLParam(r, "id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing passkey id")
		return
	}

	s.passkeyMu.Lock()
	defer s.passkeyMu.Unlock()
	all, err := s.loadAllPasskeysLocked(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load passkeys")
		return
	}
	kept := make([]auth.PasskeyCredential, 0, len(all))
	found := false
	for _, p := range all {
		if p.ID == id && p.UserID == user.ID {
			found = true
			continue
		}
		kept = append(kept, p)
	}
	if !found {
		writeError(w, http.StatusNotFound, "passkey not found")
		return
	}
	if err := s.saveAllPasskeysLocked(r.Context(), kept); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete passkey")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handlePasskeyUnlockBegin(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	rpID, origin, err := auth.ResolveWebAuthnOrigin(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.passkeyMu.Lock()
	all, err := s.loadAllPasskeysLocked(r.Context())
	s.passkeyMu.Unlock()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load passkeys")
		return
	}
	var mine []auth.PasskeyCredential
	for _, p := range all {
		if p.UserID == user.ID {
			mine = append(mine, p)
		}
	}
	if len(mine) == 0 {
		writeError(w, http.StatusNotFound, "no passkeys registered for this account")
		return
	}
	challenge, err := s.auth.IssueWebAuthnChallenge("unlock", user.ID, rpID, origin)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create WebAuthn challenge")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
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

	s.passkeyMu.Lock()
	defer s.passkeyMu.Unlock()
	all, err := s.loadAllPasskeysLocked(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load passkeys")
		return
	}
	idx := -1
	for i, p := range all {
		if p.UserID == user.ID && p.CredentialID == credID {
			idx = i
			break
		}
	}
	if idx < 0 {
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
		all[idx],
	)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "biometric verification failed: "+err.Error())
		return
	}
	all[idx].SignCount = newSC
	all[idx].LastUsedAt = domain.NowUTC()
	_ = s.saveAllPasskeysLocked(r.Context(), all)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleUnlockWithPassword(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !auth.VerifyPassword(req.Password, user.PasswordHash) {
		writeError(w, http.StatusUnauthorized, "incorrect password")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handlePasskeyLoginBegin(w http.ResponseWriter, r *http.Request) {
	rpID, origin, err := auth.ResolveWebAuthnOrigin(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req struct {
		Username string `json:"username"`
	}
	_ = decodeJSON(r, &req)
	username := strings.TrimSpace(req.Username)

	s.passkeyMu.Lock()
	all, err := s.loadAllPasskeysLocked(r.Context())
	s.passkeyMu.Unlock()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load passkeys")
		return
	}
	if len(all) == 0 {
		writeError(w, http.StatusNotFound, "no passkeys registered")
		return
	}

	var matched []auth.PasskeyCredential
	if username != "" {
		u, err := s.store.GetUserByUsername(r.Context(), username)
		if err != nil {
			writeError(w, http.StatusNotFound, "no passkeys found for that user")
			return
		}
		for _, p := range all {
			if p.UserID == u.ID {
				matched = append(matched, p)
			}
		}
		if len(matched) == 0 {
			writeError(w, http.StatusNotFound, "no passkeys found for that user")
			return
		}
	} else {
		matched = all
	}

	challenge, err := s.auth.IssueWebAuthnChallenge("login", "", rpID, origin)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create WebAuthn challenge")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"challenge":        challenge,
		"rpId":             rpID,
		"timeout":          60000,
		"userVerification": "required",
		"allowCredentials": buildAllowCredentials(matched),
	})
}

func (s *Server) handlePasskeyLoginFinish(w http.ResponseWriter, r *http.Request) {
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

	s.passkeyMu.Lock()
	all, err := s.loadAllPasskeysLocked(r.Context())
	if err != nil {
		s.passkeyMu.Unlock()
		writeError(w, http.StatusInternalServerError, "failed to load passkeys")
		return
	}
	idx := -1
	for i, p := range all {
		if p.CredentialID == credID {
			idx = i
			break
		}
	}
	if idx < 0 {
		s.passkeyMu.Unlock()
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
		all[idx],
	)
	if err != nil {
		s.passkeyMu.Unlock()
		writeError(w, http.StatusUnauthorized, "passkey verification failed: "+err.Error())
		return
	}
	userID := all[idx].UserID
	all[idx].SignCount = newSC
	all[idx].LastUsedAt = domain.NowUTC()
	_ = s.saveAllPasskeysLocked(r.Context(), all)
	s.passkeyMu.Unlock()

	user, err := s.store.GetUserByID(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "account not found")
		return
	}
	if err := s.auth.CreateSession(r.Context(), w, user.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create session")
		return
	}
	writeJSON(w, http.StatusOK, user)
}
