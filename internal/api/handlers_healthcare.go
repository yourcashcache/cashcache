package api

import (
	"errors"
	"net/http"
	"strings"

	"cashcache/internal/auth"
	"cashcache/internal/healthcare"
	"cashcache/internal/taxprofile"
)

func (s *Server) handleGetCMSIntegration(w http.ResponseWriter, r *http.Request) {
	status := s.healthcare.GetKeyStatus(r.Context())
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleSaveCMSIntegration(w http.ResponseWriter, r *http.Request) {
	var req struct {
		APIKey string `json:"api_key"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	status, err := s.healthcare.SaveAPIKey(r.Context(), req.APIKey)
	if err != nil {
		if errors.Is(err, healthcare.ErrInvalidKeyFormat) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to save CMS Marketplace API key")
		return
	}
	if user, ok := auth.UserFromContext(r.Context()); ok {
		s.auditLog(r, "integration.cms_marketplace_key_updated", "actor_id", user.ID)
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleDeleteCMSIntegration(w http.ResponseWriter, r *http.Request) {
	status, err := s.healthcare.DeleteAPIKey(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to remove CMS Marketplace API key")
		return
	}
	if user, ok := auth.UserFromContext(r.Context()); ok {
		s.auditLog(r, "integration.cms_marketplace_key_deleted", "actor_id", user.ID)
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleTestCMSIntegration(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !s.healthcareLookupLimiter.Allow(user.ID) {
		writeError(w, http.StatusTooManyRequests, "too many CMS API test requests; please wait a moment")
		return
	}
	var req struct {
		APIKey string `json:"api_key"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
	}
	sampleCounty, err := s.healthcare.TestAPIKey(r.Context(), req.APIKey)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"sample_county": sampleCounty,
	})
}

func (s *Server) handleLookupHealthcareQuote(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !s.healthcareLookupLimiter.Allow(user.ID) {
		writeError(w, http.StatusTooManyRequests, "too many healthcare quote lookups; please wait a moment")
		return
	}
	var req struct {
		ZipCode      string `json:"zip_code"`
		ForceRefresh bool   `json:"force_refresh"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	zip := strings.TrimSpace(req.ZipCode)
	if !healthcare.ValidateZipCode(zip) {
		writeError(w, http.StatusBadRequest, healthcare.ErrInvalidZipCode.Error())
		return
	}

	ctx := r.Context()
	keyStatus := s.healthcare.GetKeyStatus(ctx)
	if !keyStatus.Configured {
		tp, _ := s.loadTaxProfile(ctx, user.ID)
		resolved := taxprofile.Resolve(tp)
		fb := healthcare.FallbackQuote(resolved.StateCode, resolved.StateName)
		fb.Note = "No CMS Marketplace API key configured — using 2026 state benchmark. An owner can add a free key in Settings → System."
		writeJSON(w, http.StatusOK, map[string]any{
			"quote":              fb,
			"cms_api_configured": false,
		})
		return
	}

	q, err := s.healthcare.LookupByZIP(ctx, zip, req.ForceRefresh)
	if err != nil {
		switch {
		case errors.Is(err, healthcare.ErrNoAPIKey):
			tp, _ := s.loadTaxProfile(ctx, user.ID)
			resolved := taxprofile.Resolve(tp)
			fb := healthcare.FallbackQuote(resolved.StateCode, resolved.StateName)
			writeJSON(w, http.StatusOK, map[string]any{
				"quote":              fb,
				"cms_api_configured": false,
			})
			return
		case errors.Is(err, healthcare.ErrInvalidAPIKey):
			writeError(w, http.StatusBadGateway, err.Error())
			return
		case errors.Is(err, healthcare.ErrInvalidZipCode):
			writeError(w, http.StatusBadRequest, err.Error())
			return
		default:
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"quote":              q,
		"cms_api_configured": true,
	})
}
