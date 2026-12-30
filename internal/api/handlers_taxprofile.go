package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"cashcache/internal/auth"
	"cashcache/internal/retirement"
	"cashcache/internal/store"
	"cashcache/internal/taxprofile"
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

	ctx := r.Context()
	if err := store.SetSettingJSON(ctx, s.store, taxProfileKeyPrefix+user.ID, profile); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save tax profile")
		return
	}

	resolved := taxprofile.Resolve(profile)

	syncRet := true
	if req.SyncRetirement != nil {
		syncRet = *req.SyncRetirement
	}
	if syncRet {
		if rp, ok, err := store.GetSettingJSON[retirement.Profile](ctx, s.store, retirementProfileKeyPrefix+user.ID); err == nil && ok {
			rp.StateTaxRatePct = resolved.EffectiveStateRatePct
			rp.FilingStatus = profile.FilingStatus
			rp.UpdatedAt = profile.UpdatedAt
			_ = store.SetSettingJSON(ctx, s.store, retirementProfileKeyPrefix+user.ID, rp)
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

	p, ok, err := store.LoadSettingJSON(ctx, s.store, taxProfileKeyPrefix+userID, def)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("failed loading tax profile", "error", err)
		}
	} else if ok && taxprofile.Validate(p) == "" {
		return taxprofile.Normalize(p), true
	}

	// Seed from existing retirement profile when no dedicated tax profile has been saved yet.
	if rp, ok, err := store.GetSettingJSON[retirement.Profile](ctx, s.store, retirementProfileKeyPrefix+userID); err == nil && ok {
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

	return def, false
}
