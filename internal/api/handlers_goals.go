package api

import (
	"errors"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"cashcache/internal/domain"
	"cashcache/internal/store"
)

func (s *Server) handleListGoals(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	goals, err := s.store.ListGoals(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list goals")
		return
	}
	accounts, _ := s.store.ListAccounts(ctx)
	accByID := make(map[string]domain.Account, len(accounts))
	for _, a := range accounts {
		accByID[a.ID] = a
	}

	now := time.Now().UTC()
	for i := range goals {
		g := &goals[i]
		if g.AccountID != nil && *g.AccountID != "" {
			if acc, ok := accByID[*g.AccountID]; ok {
				g.EffectiveCents = acc.ApplyOwnership(acc.CurrentBalanceCents)
				name := acc.Name
				g.AccountName = &name
			} else {
				g.EffectiveCents = g.CurrentCents
			}
		} else {
			g.EffectiveCents = g.CurrentCents
		}
		rem := g.TargetCents - g.EffectiveCents
		if rem < 0 {
			rem = 0
		}
		g.RemainingCents = rem
		if g.TargetCents > 0 {
			pct := (float64(g.EffectiveCents) / float64(g.TargetCents)) * 100.0
			if pct < 0 {
				pct = 0
			}
			if pct > 100 {
				pct = 100
			}
			g.ProgressPct = math.Round(pct*10) / 10
		}
		if g.TargetDate != nil && *g.TargetDate != "" && rem > 0 {
			if td, err := time.Parse("2006-01-02", *g.TargetDate); err == nil && td.After(now) {
				days := td.Sub(now).Hours() / 24.0
				months := math.Ceil(days / 30.4375)
				if months < 1 {
					months = 1
				}
				needed := int64(math.Ceil(float64(rem) / months))
				g.MonthlyNeededCents = &needed
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{"goals": goals})
}

func (s *Server) handleCreateGoal(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name         string  `json:"name"`
		TargetCents  int64   `json:"target_cents"`
		CurrentCents int64   `json:"current_cents"`
		TargetDate   *string `json:"target_date"`
		AccountID    *string `json:"account_id"`
		CategoryID   *string `json:"category_id"`
		Notes        *string `json:"notes"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || req.TargetCents <= 0 {
		writeError(w, http.StatusBadRequest, "name and positive target_cents are required")
		return
	}
	if req.TargetDate != nil && strings.TrimSpace(*req.TargetDate) != "" {
		td := strings.TrimSpace(*req.TargetDate)
		if err := domain.ValidateDateISO(td); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		req.TargetDate = &td
	} else {
		req.TargetDate = nil
	}
	g := &domain.Goal{
		Name:         req.Name,
		TargetCents:  req.TargetCents,
		CurrentCents: req.CurrentCents,
		TargetDate:   req.TargetDate,
		AccountID:    normalizeOptionalID(req.AccountID),
		CategoryID:   normalizeOptionalID(req.CategoryID),
		Notes:        normalizeOptionalID(req.Notes),
	}
	if err := s.store.CreateGoal(r.Context(), g); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create goal")
		return
	}
	writeJSON(w, http.StatusCreated, g)
}

func (s *Server) handleUpdateGoal(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	goals, err := s.store.ListGoals(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load goals")
		return
	}
	var existing *domain.Goal
	for i := range goals {
		if goals[i].ID == id {
			c := goals[i]
			existing = &c
			break
		}
	}
	if existing == nil {
		writeError(w, http.StatusNotFound, "goal not found")
		return
	}

	var req struct {
		Name         *string `json:"name"`
		TargetCents  *int64  `json:"target_cents"`
		CurrentCents *int64  `json:"current_cents"`
		TargetDate   *string `json:"target_date"`
		AccountID    *string `json:"account_id"`
		CategoryID   *string `json:"category_id"`
		Notes        *string `json:"notes"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		existing.Name = strings.TrimSpace(*req.Name)
	}
	if req.TargetCents != nil && *req.TargetCents > 0 {
		existing.TargetCents = *req.TargetCents
	}
	if req.CurrentCents != nil {
		existing.CurrentCents = *req.CurrentCents
	}
	if req.TargetDate != nil {
		td := strings.TrimSpace(*req.TargetDate)
		if td == "" {
			existing.TargetDate = nil
		} else if err := domain.ValidateDateISO(td); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		} else {
			existing.TargetDate = &td
		}
	}
	if req.AccountID != nil {
		existing.AccountID = normalizeOptionalID(req.AccountID)
	}
	if req.CategoryID != nil {
		existing.CategoryID = normalizeOptionalID(req.CategoryID)
	}
	if req.Notes != nil {
		existing.Notes = normalizeOptionalID(req.Notes)
	}
	if err := s.store.UpdateGoal(r.Context(), existing); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update goal")
		return
	}
	writeJSON(w, http.StatusOK, existing)
}

func (s *Server) handleDeleteGoal(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteGoal(r.Context(), chi.URLParam(r, "id")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "goal not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete goal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func normalizeOptionalID(p *string) *string {
	if p == nil {
		return nil
	}
	t := strings.TrimSpace(*p)
	if t == "" {
		return nil
	}
	return &t
}
