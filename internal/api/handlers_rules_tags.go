package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"cashcache/internal/domain"
	"cashcache/internal/rules"
	"cashcache/internal/store"
)

// --- Tags ---

func (s *Server) handleListTags(w http.ResponseWriter, r *http.Request) {
	tags, err := s.store.ListTags(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list tags")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tags": tags})
}

func (s *Server) handleCreateTag(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name  string `json:"name"`
		Color string `json:"color"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	req.Color = strings.TrimSpace(req.Color)
	if req.Color == "" {
		req.Color = "#64748b"
	} else if !domain.ValidateHexColor(req.Color) {
		writeError(w, http.StatusBadRequest, "color must be a valid #RRGGBB hex code")
		return
	}
	tag := &domain.Tag{Name: req.Name, Color: req.Color}
	if err := s.store.CreateTag(r.Context(), tag); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "tag already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create tag")
		return
	}
	writeJSON(w, http.StatusCreated, tag)
}

func (s *Server) handleDeleteTag(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteTag(r.Context(), chi.URLParam(r, "id")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "tag not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete tag")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// --- Transaction Splits & Tags ---

func (s *Server) handleReplaceSplits(w http.ResponseWriter, r *http.Request) {
	txnID := chi.URLParam(r, "id")
	var req struct {
		Splits []domain.TransactionSplit `json:"splits"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := s.store.ReplaceTransactionSplits(r.Context(), txnID, req.Splits); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "transaction not found")
			return
		}
		if s.logger != nil {
			s.logger.Warn("failed replacing transaction splits", "transaction_id", txnID, "error", err)
		}
		if strings.Contains(err.Error(), "sum of splits") || strings.Contains(err.Error(), "at least 2") {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update transaction splits")
		return
	}
	updated, err := s.store.GetTransaction(r.Context(), txnID)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleReplaceTransactionTags(w http.ResponseWriter, r *http.Request) {
	txnID := chi.URLParam(r, "id")
	var req struct {
		TagIDs []string `json:"tag_ids"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := s.store.ReplaceTransactionTags(r.Context(), txnID, req.TagIDs); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update transaction tags")
		return
	}
	updated, err := s.store.GetTransaction(r.Context(), txnID)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

// --- Rules ---

func (s *Server) handleListRules(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListRules(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list rules")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": list})
}

func (s *Server) handleCreateRule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name       string                `json:"name"`
		Priority   int                   `json:"priority"`
		Conditions domain.RuleConditions `json:"conditions"`
		Actions    domain.RuleActions    `json:"actions"`
		IsEnabled  *bool                 `json:"is_enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len(req.Conditions.Criteria) == 0 {
		writeError(w, http.StatusBadRequest, "name and at least one condition are required")
		return
	}
	if err := rules.ValidateRuleConditions(req.Conditions); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Conditions.MatchMode == "" {
		req.Conditions.MatchMode = "all"
	}
	enabled := true
	if req.IsEnabled != nil {
		enabled = *req.IsEnabled
	}
	rule := &domain.Rule{
		Name:       req.Name,
		Priority:   req.Priority,
		Conditions: req.Conditions,
		Actions:    req.Actions,
		IsEnabled:  enabled,
	}
	if err := s.store.CreateRule(r.Context(), rule); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create rule")
		return
	}
	writeJSON(w, http.StatusCreated, rule)
}

func (s *Server) handleUpdateRule(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	existing, err := s.store.GetRule(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "rule not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load rule")
		return
	}

	var req struct {
		Name       *string                `json:"name"`
		Priority   *int                   `json:"priority"`
		Conditions *domain.RuleConditions `json:"conditions"`
		Actions    *domain.RuleActions    `json:"actions"`
		IsEnabled  *bool                  `json:"is_enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		existing.Name = strings.TrimSpace(*req.Name)
	}
	if req.Priority != nil {
		existing.Priority = *req.Priority
	}
	if req.Conditions != nil {
		if err := rules.ValidateRuleConditions(*req.Conditions); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		existing.Conditions = *req.Conditions
	}
	if req.Actions != nil {
		existing.Actions = *req.Actions
	}
	if req.IsEnabled != nil {
		existing.IsEnabled = *req.IsEnabled
	}
	if err := s.store.UpdateRule(r.Context(), existing); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update rule")
		return
	}
	writeJSON(w, http.StatusOK, existing)
}

func (s *Server) handleDeleteRule(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteRule(r.Context(), chi.URLParam(r, "id")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "rule not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete rule")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleApplyRules(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RuleID            string `json:"rule_id"`
		DryRun            bool   `json:"dry_run"`
		OverwriteExisting bool   `json:"overwrite_existing"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	ctx := r.Context()
	var activeRules []domain.Rule
	if req.RuleID != "" {
		rule, err := s.store.GetRule(ctx, req.RuleID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusNotFound, "rule not found")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to load rule")
			return
		}
		rCopy := *rule
		rCopy.IsEnabled = true // allow dry-running/running a specific rule directly
		activeRules = []domain.Rule{rCopy}
	} else {
		list, err := s.store.ListRules(ctx)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load rules")
			return
		}
		activeRules = list
	}

	txns, _, err := s.store.ListTransactions(ctx, domain.TransactionFilter{Limit: 500})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load transactions")
		return
	}

	res := domain.RuleApplyResult{
		DryRun:       req.DryRun,
		ScannedCount: len(txns),
		Matches:      make([]domain.RuleApplyMatch, 0),
	}

	for _, t := range txns {
		if !req.OverwriteExisting && t.UserModifiedAt != nil {
			continue
		}
		actions, ok := rules.Evaluate(activeRules, t)
		if !ok {
			continue
		}
		res.MatchedCount++
		if len(res.Matches) < 25 {
			res.Matches = append(res.Matches, domain.RuleApplyMatch{
				TransactionID: t.ID,
				Date:          t.Date,
				DisplayName:   t.DisplayName,
				AmountCents:   t.AmountCents,
				Actions:       *actions,
			})
		}
		if !req.DryRun {
			if applied, err := s.store.ApplyRuleActionsToTransaction(ctx, t.ID, *actions, req.OverwriteExisting); err == nil && applied {
				res.AppliedCount++
			}
		}
	}

	writeJSON(w, http.StatusOK, res)
}
