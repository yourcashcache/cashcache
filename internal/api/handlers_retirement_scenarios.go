package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"cashcache/internal/auth"
	"cashcache/internal/domain"
	"cashcache/internal/healthcare"
	"cashcache/internal/retirement"
	"cashcache/internal/store"
)

const retirementScenariosKeyPrefix = "retirement_scenarios:"

func (s *Server) loadSavedScenarios(r *http.Request, userID string) []retirement.SavedScenario {
	var list []retirement.SavedScenario
	loaded, ok, err := store.LoadSettingJSON(r.Context(), s.store, retirementScenariosKeyPrefix+userID, list)
	if err != nil || !ok {
		return []retirement.SavedScenario{}
	}
	return loaded
}

func (s *Server) handleListRetirementScenarios(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"scenarios": s.loadSavedScenarios(r, user.ID),
	})
}

func (s *Server) handleSaveRetirementScenario(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req struct {
		ID      string             `json:"id"`
		Name    string             `json:"name"`
		Profile retirement.Profile `json:"profile"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeError(w, http.StatusBadRequest, "scenario name is required")
		return
	}
	if msg := retirement.ValidateProfile(req.Profile); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	scenarios := s.loadSavedScenarios(r, user.ID)
	now := time.Now().UTC().Format(time.RFC3339)
	id := strings.TrimSpace(req.ID)
	if id == "" {
		id = domain.NewID()
	}
	saved := retirement.SavedScenario{
		ID:        id,
		Name:      name,
		Profile:   req.Profile,
		UpdatedAt: now,
	}
	replaced := false
	for i := range scenarios {
		if scenarios[i].ID == id {
			scenarios[i] = saved
			replaced = true
			break
		}
	}
	if !replaced {
		if len(scenarios) >= 6 {
			writeError(w, http.StatusBadRequest, "maximum 6 saved retirement scenarios")
			return
		}
		scenarios = append(scenarios, saved)
	}
	if err := store.SetSettingJSON(r.Context(), s.store, retirementScenariosKeyPrefix+user.ID, scenarios); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save scenario")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"scenario":  saved,
		"scenarios": scenarios,
	})
}

func (s *Server) handleDeleteRetirementScenario(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := chi.URLParam(r, "id")
	scenarios := s.loadSavedScenarios(r, user.ID)
	out := make([]retirement.SavedScenario, 0, len(scenarios))
	for _, sc := range scenarios {
		if sc.ID != id {
			out = append(out, sc)
		}
	}
	if err := store.SetSettingJSON(r.Context(), s.store, retirementScenariosKeyPrefix+user.ID, out); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete scenario")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"scenarios": out})
}

func (s *Server) handleCompareRetirementScenarios(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req struct {
		Scenarios []struct {
			ID      string             `json:"id"`
			Name    string             `json:"name"`
			Profile retirement.Profile `json:"profile"`
		} `json:"scenarios"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(req.Scenarios) == 0 || len(req.Scenarios) > 5 {
		writeError(w, http.StatusBadRequest, "provide between 1 and 5 scenarios to compare")
		return
	}
	baseSnap, err := s.buildRetirementSnapshot(r.Context(), user.ID, "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load snapshot")
		return
	}

	type comparedItem struct {
		ID   string                `json:"id"`
		Name string                `json:"name"`
		Plan retirement.PlanResult `json:"plan"`
	}
	results := make([]comparedItem, 0, len(req.Scenarios))
	for _, sc := range req.Scenarios {
		if msg := retirement.ValidateProfile(sc.Profile); msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
		snap := baseSnap
		if s.healthcare != nil && healthcare.ValidateZipCode(sc.Profile.PreMedicareZipCode) {
			if q, ok := s.healthcare.GetCachedQuote(r.Context(), sc.Profile.PreMedicareZipCode); ok {
				snap.HealthcareQuote = q
			}
		}
		results = append(results, comparedItem{
			ID:   sc.ID,
			Name: sc.Name,
			Plan: retirement.Evaluate(snap, sc.Profile),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}
