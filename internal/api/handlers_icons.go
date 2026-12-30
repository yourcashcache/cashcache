package api

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"cashcache/internal/icons"
	"cashcache/internal/store"
)

func (s *Server) handleGetIcon(w http.ResponseWriter, r *http.Request) {
	key := chi.URLParam(r, "key")
	if !icons.IsValidCacheKey(key) {
		writeError(w, http.StatusBadRequest, "invalid icon key")
		return
	}
	ic, err := s.store.GetInstitutionIcon(r.Context(), key)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed loading icon")
		return
	}
	raw, err := base64.StdEncoding.DecodeString(ic.DataBase64)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "corrupt cached icon")
		return
	}

	sum := sha256.Sum256(raw)
	etag := `"` + hex.EncodeToString(sum[:8]) + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	w.Header().Set("Content-Type", ic.ContentType)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (s *Server) handleRefreshIcons(w http.ResponseWriter, r *http.Request) {
	s.iconRefreshMu.Lock()
	if !s.lastIconRefAt.IsZero() && time.Since(s.lastIconRefAt) < 60*time.Second {
		s.iconRefreshMu.Unlock()
		writeError(w, http.StatusTooManyRequests, "please wait before refreshing icons again")
		return
	}
	s.lastIconRefAt = time.Now().UTC()
	s.iconRefreshMu.Unlock()

	refreshed := 0
	ctx := r.Context()
	if s.sync != nil {
		refreshed += s.sync.RefreshPlaidConnectionIcons(ctx, true)
	}
	if s.icons != nil {
		refreshed += s.icons.BackfillAndRefresh(ctx, true)
	}
	writeJSON(w, http.StatusOK, map[string]int{"refreshed": refreshed})
}
