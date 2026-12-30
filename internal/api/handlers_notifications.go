package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"cashcache/internal/auth"
	"cashcache/internal/domain"
	"cashcache/internal/store"
)

func (s *Server) handleNotificationStatus(w http.ResponseWriter, r *http.Request) {
	if s.push == nil {
		writeError(w, http.StatusServiceUnavailable, "push notifications are not configured")
		return
	}
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	pubKey, err := s.push.PublicKey(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed initializing push keys")
		return
	}
	prefs, err := s.push.GetPrefs(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed loading notification preferences")
		return
	}
	subs, err := s.push.ListSubscriptions(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed loading push subscriptions")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"vapid_public_key": pubKey,
		"prefs":            prefs,
		"subscriptions":    subs,
	})
}

func (s *Server) handleUpdateNotificationPrefs(w http.ResponseWriter, r *http.Request) {
	if s.push == nil {
		writeError(w, http.StatusServiceUnavailable, "push notifications are not configured")
		return
	}
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req domain.NotificationPrefs
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	saved, err := s.push.SavePrefs(r.Context(), user.ID, req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed saving notification preferences")
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleSubscribePush(w http.ResponseWriter, r *http.Request) {
	if s.push == nil {
		writeError(w, http.StatusServiceUnavailable, "push notifications are not configured")
		return
	}
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256DH string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
		DeviceLabel string `json:"device_label"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	sub, err := s.push.Subscribe(r.Context(), user.ID, req.Endpoint, req.Keys.P256DH, req.Keys.Auth, req.DeviceLabel)
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "push endpoint is already registered to another user")
			return
		}
		if errors.Is(err, store.ErrLimitExceeded) {
			writeError(w, http.StatusTooManyRequests, "maximum number of push devices reached")
			return
		}
		if s.logger != nil {
			s.logger.Warn("push subscribe failed", "user_id", user.ID, "error", err)
		}
		writeError(w, http.StatusBadRequest, "invalid push subscription")
		return
	}
	writeJSON(w, http.StatusCreated, sub)
}

func (s *Server) handleUpdatePushSubscription(w http.ResponseWriter, r *http.Request) {
	if s.push == nil {
		writeError(w, http.StatusServiceUnavailable, "push notifications are not configured")
		return
	}
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "subscription id is required")
		return
	}
	var req struct {
		PrivacyMode *bool `json:"privacy_mode"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	updated, err := s.push.UpdateSubscriptionPrivacy(r.Context(), user.ID, id, req.PrivacyMode)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "subscription not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed updating push subscription")
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleUnsubscribePush(w http.ResponseWriter, r *http.Request) {
	if s.push == nil {
		writeError(w, http.StatusServiceUnavailable, "push notifications are not configured")
		return
	}
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req struct {
		ID       string `json:"id"`
		Endpoint string `json:"endpoint"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	var err error
	switch {
	case strings.TrimSpace(req.ID) != "":
		err = s.push.DeleteSubscriptionByID(r.Context(), user.ID, req.ID)
	case strings.TrimSpace(req.Endpoint) != "":
		err = s.push.Unsubscribe(r.Context(), user.ID, req.Endpoint)
	default:
		writeError(w, http.StatusBadRequest, "id or endpoint is required")
		return
	}
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "subscription not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed removing push subscription")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleTestNotification(w http.ResponseWriter, r *http.Request) {
	if s.push == nil {
		writeError(w, http.StatusServiceUnavailable, "push notifications are not configured")
		return
	}
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	subs, err := s.push.ListSubscriptions(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed loading push subscriptions")
		return
	}
	if len(subs) == 0 {
		writeError(w, http.StatusBadRequest, "no devices are subscribed yet — enable notifications on this device first")
		return
	}
	sent, failed, detail, err := s.push.SendTestWithDetail(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed sending test notification")
		return
	}
	res := map[string]any{
		"sent":   sent,
		"failed": failed,
	}
	if detail != "" {
		res["detail"] = detail
	}
	writeJSON(w, http.StatusOK, res)
}
