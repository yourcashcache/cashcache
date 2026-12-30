package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"money/internal/auth"
	"money/internal/retirement"
	"money/internal/store"
	"money/internal/taxprofile"
)

const taxProfileKeyPrefix = "tax_profile_v1:"

func (s *Server) handleGetTaxProfile(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	profile, saved := s.loadTaxProfile(r.Context(), user.ID)
	resolved := taxprofile.Resolve(profile)
	writeJSON(w, http.StatusOK, map[string]any{
		"profile":  profile,
		"saved":    saved,
		"resolved": resolved,
		"states":   taxprofile.AllStates(),
	})
}

func (s *Server) handleSaveTaxProfile(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req struct {
		taxprofile.Profile
		SyncRetirement *bool `json:"sync_retirement,omitempty"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	profile := taxprofile.Normalize(req.Profile)
	if msg := taxprofile.Validate(profile); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	profile.UpdatedAt = time.Now().UTC().Format(time.RFC3339)

	raw, err := json.Marshal(profile)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to encode tax profile")
		return
	}
	ctx := r.Context()
	if err := s.store.SetAppSetting(ctx, taxProfileKeyPrefix+user.ID, string(raw)); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save tax profile")
		return
	}

	resolved := taxprofile.Resolve(profile)

	syncRet := true
	if req.SyncRetirement != nil {
		syncRet = *req.SyncRetirement
	}
	if syncRet {
		if rawRet, err := s.store.GetAppSetting(ctx, retirementProfileKeyPrefix+user.ID); err == nil && strings.TrimSpace(rawRet) != "" {
			var rp retirement.Profile
			if err := json.Unmarshal([]byte(rawRet), &rp); err == nil {
				rp.StateTaxRatePct = resolved.EffectiveStateRatePct
				rp.FilingStatus = profile.FilingStatus
				rp.UpdatedAt = profile.UpdatedAt
				if updatedRet, err := json.Marshal(rp); err == nil {
					_ = s.store.SetAppSetting(ctx, retirementProfileKeyPrefix+user.ID, string(updatedRet))
				}
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"profile":  profile,
		"saved":    true,
		"resolved": resolved,
	})
}

func (s *Server) loadTaxProfile(ctx context.Context, userID string) (taxprofile.Profile, bool) {
	def := taxprofile.DefaultProfile()
	if userID == "" {
		return def, false
	}

	raw, err := s.store.GetAppSetting(ctx, taxProfileKeyPrefix+userID)
	if err == nil && strings.TrimSpace(raw) != "" {
		p := def
		if err := json.Unmarshal([]byte(raw), &p); err == nil && taxprofile.Validate(p) == "" {
			return taxprofile.Normalize(p), true
		}
	} else if err != nil && !errors.Is(err, store.ErrNotFound) && s.logger != nil {
		s.logger.Warn("failed loading tax profile", "error", err)
	}

	// Seed from existing retirement profile when no dedicated tax profile has been saved yet.
	if rawRet, err := s.store.GetAppSetting(ctx, retirementProfileKeyPrefix+userID); err == nil && strings.TrimSpace(rawRet) != "" {
		var rp retirement.Profile
		if err := json.Unmarshal([]byte(rawRet), &rp); err == nil {
			seeded := def
			switch strings.ToLower(strings.TrimSpace(rp.FilingStatus)) {
			case "single", "mfj", "hoh", "mfs":
				seeded.FilingStatus = strings.ToLower(strings.TrimSpace(rp.FilingStatus))
			}
			if rp.StateTaxRatePct > 0 {
				v := rp.StateTaxRatePct
				seeded.StateTaxRateOverridePct = &v
			}
			return taxprofile.Normalize(seeded), false
		}
	}

	return def, false
}
