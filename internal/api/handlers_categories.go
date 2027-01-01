package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"cashcache/internal/domain"
	"cashcache/internal/store"
)

func (s *Server) handleListCategories(w http.ResponseWriter, r *http.Request) {
	groups, err := s.store.ListGroupsWithCategories(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list categories")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"groups": groups})
}

func (s *Server) handleCreateCategory(w http.ResponseWriter, r *http.Request) {
	var req struct {
		GroupID               string  `json:"group_id"`
		Name                  string  `json:"name"`
		Icon                  string  `json:"icon"`
		Color                 string  `json:"color"`
		RolloverEnabled       bool    `json:"rollover_enabled"`
		RolloverAllowNegative *bool   `json:"rollover_allow_negative"`
		RolloverCapCents      *int64  `json:"rollover_cap_cents"`
		BudgetCadence         string  `json:"budget_cadence"`
		SinkingTargetCents    *int64  `json:"sinking_target_cents"`
		SinkingTargetDate     *string `json:"sinking_target_date"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.GroupID == "" || req.Name == "" {
		writeError(w, http.StatusBadRequest, "group_id and name are required")
		return
	}
	req.Color = strings.TrimSpace(req.Color)
	if req.Color == "" {
		req.Color = "#64748b"
	} else if !domain.ValidateHexColor(req.Color) {
		writeError(w, http.StatusBadRequest, "color must be a valid #RRGGBB hex code")
		return
	}
	allowNeg := true
	if req.RolloverAllowNegative != nil {
		allowNeg = *req.RolloverAllowNegative
	}
	cadence := strings.ToLower(strings.TrimSpace(req.BudgetCadence))
	if cadence != "quarterly" && cadence != "annual" {
		cadence = "monthly"
	}
	cat := &domain.Category{
		GroupID:               req.GroupID,
		Name:                  req.Name,
		Icon:                  req.Icon,
		Color:                 req.Color,
		RolloverEnabled:       req.RolloverEnabled,
		RolloverAllowNegative: allowNeg,
		RolloverCapCents:      req.RolloverCapCents,
		BudgetCadence:         cadence,
		SinkingTargetCents:    req.SinkingTargetCents,
		SinkingTargetDate:     req.SinkingTargetDate,
	}
	if err := s.store.CreateCategory(r.Context(), cat); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "category already exists in group")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create category")
		return
	}
	writeJSON(w, http.StatusCreated, cat)
}

func (s *Server) handleUpdateCategory(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	groups, err := s.store.ListGroupsWithCategories(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load categories")
		return
	}
	var existing *domain.Category
	for _, g := range groups {
		for i := range g.Categories {
			if g.Categories[i].ID == id {
				c := g.Categories[i]
				existing = &c
				break
			}
		}
	}
	if existing == nil {
		writeError(w, http.StatusNotFound, "category not found")
		return
	}

	var req struct {
		GroupID               *string `json:"group_id"`
		Name                  *string `json:"name"`
		Icon                  *string `json:"icon"`
		Color                 *string `json:"color"`
		RolloverEnabled       *bool   `json:"rollover_enabled"`
		RolloverAllowNegative *bool   `json:"rollover_allow_negative"`
		RolloverCapCents      *int64  `json:"rollover_cap_cents"`
		BudgetCadence         *string `json:"budget_cadence"`
		SinkingTargetCents    *int64  `json:"sinking_target_cents"`
		SinkingTargetDate     *string `json:"sinking_target_date"`
		ClearSinkingTarget    bool    `json:"clear_sinking_target"`
		IsArchived            *bool   `json:"is_archived"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.GroupID != nil && *req.GroupID != "" {
		existing.GroupID = *req.GroupID
	}
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		existing.Name = strings.TrimSpace(*req.Name)
	}
	if req.Icon != nil && *req.Icon != "" {
		existing.Icon = *req.Icon
	}
	if req.Color != nil && *req.Color != "" {
		c := strings.TrimSpace(*req.Color)
		if !domain.ValidateHexColor(c) {
			writeError(w, http.StatusBadRequest, "color must be a valid #RRGGBB hex code")
			return
		}
		existing.Color = c
	}
	if req.RolloverEnabled != nil {
		existing.RolloverEnabled = *req.RolloverEnabled
	}
	if req.RolloverAllowNegative != nil {
		existing.RolloverAllowNegative = *req.RolloverAllowNegative
	}
	if req.RolloverCapCents != nil {
		existing.RolloverCapCents = req.RolloverCapCents
	}
	if req.BudgetCadence != nil {
		c := strings.ToLower(strings.TrimSpace(*req.BudgetCadence))
		if c == "monthly" || c == "quarterly" || c == "annual" {
			existing.BudgetCadence = c
		}
	}
	if req.ClearSinkingTarget {
		existing.SinkingTargetCents = nil
		existing.SinkingTargetDate = nil
	} else {
		if req.SinkingTargetCents != nil {
			if *req.SinkingTargetCents <= 0 {
				existing.SinkingTargetCents = nil
			} else {
				existing.SinkingTargetCents = req.SinkingTargetCents
			}
		}
		if req.SinkingTargetDate != nil {
			d := strings.TrimSpace(*req.SinkingTargetDate)
			if d == "" {
				existing.SinkingTargetDate = nil
			} else {
				existing.SinkingTargetDate = &d
			}
		}
	}
	if req.IsArchived != nil {
		existing.IsArchived = *req.IsArchived
	}

	if err := s.store.UpdateCategory(r.Context(), existing); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update category")
		return
	}
	writeJSON(w, http.StatusOK, existing)
}
