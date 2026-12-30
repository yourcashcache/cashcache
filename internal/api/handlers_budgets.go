package api

import (
	"errors"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"cashcache/internal/budget"
	"cashcache/internal/domain"
	"cashcache/internal/store"
)

func (s *Server) handleGetBudgets(w http.ResponseWriter, r *http.Request) {
	month := strings.TrimSpace(r.URL.Query().Get("month"))
	if month == "" {
		month = domain.TodayISO()[:7]
	} else if err := domain.ValidateMonthISO(month); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx := r.Context()
	groups, err := s.store.ListGroupsWithCategories(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load categories")
		return
	}
	periods, err := s.store.ListBudgetPeriodsUpTo(ctx, month)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load budget periods")
		return
	}

	t, _ := time.Parse("2006-01", month)
	minMonth := t.AddDate(0, -36, 0).Format("2006-01")
	spend, uncat, err := s.store.MonthlyCategorySpendUpTo(ctx, minMonth, month)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to compute monthly spending")
		return
	}

	summary := budget.ComputeMonthlyBudget(month, groups, periods, spend, uncat)
	writeJSON(w, http.StatusOK, summary)
}

func (s *Server) handleUpsertBudgetPeriod(w http.ResponseWriter, r *http.Request) {
	catID := chi.URLParam(r, "category_id")
	month := chi.URLParam(r, "month")
	if err := domain.ValidateMonthISO(month); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	var req struct {
		BudgetedCents         int64   `json:"budgeted_cents"`
		RolloverOverrideCents *int64  `json:"rollover_override_cents"`
		ClearRolloverOverride bool    `json:"clear_rollover_override"`
		Notes                 *string `json:"notes"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	override := req.RolloverOverrideCents
	if req.ClearRolloverOverride {
		override = nil
	}

	p := &domain.BudgetPeriod{
		CategoryID:            catID,
		Month:                 month,
		BudgetedCents:         req.BudgetedCents,
		RolloverOverrideCents: override,
		Notes:                 req.Notes,
	}
	if err := s.store.UpsertBudgetPeriod(r.Context(), p); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save budget target")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleCreateCategoryGroup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name      string `json:"name"`
		Kind      string `json:"kind"`
		SortOrder int    `json:"sort_order"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || (req.Kind != "income" && req.Kind != "expense" && req.Kind != "transfer") {
		writeError(w, http.StatusBadRequest, "name and valid kind (income|expense|transfer) are required")
		return
	}
	g := &domain.CategoryGroup{
		Name:      req.Name,
		Kind:      req.Kind,
		SortOrder: req.SortOrder,
	}
	if err := s.store.CreateGroup(r.Context(), g); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "category group already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create category group")
		return
	}
	g.Categories = []domain.Category{}
	writeJSON(w, http.StatusCreated, g)
}

func (s *Server) handleAutofillBudgets(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Month             string `json:"month"`
		LookbackMonths    int    `json:"lookback_months"`
		OverwriteExisting bool   `json:"overwrite_existing"`
	}
	_ = decodeJSON(r, &req)
	month := strings.TrimSpace(req.Month)
	if month == "" {
		month = domain.TodayISO()[:7]
	} else if err := domain.ValidateMonthISO(month); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	lookback := req.LookbackMonths
	if lookback <= 0 {
		lookback = 3
	}
	if lookback > 12 {
		lookback = 12
	}

	ctx := r.Context()
	groups, err := s.store.ListGroupsWithCategories(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load categories")
		return
	}
	periods, err := s.store.ListBudgetPeriodsUpTo(ctx, month)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load budget periods")
		return
	}
	existingForMonth := make(map[string]bool)
	for _, p := range periods {
		if p.Month == month {
			existingForMonth[p.CategoryID] = true
		}
	}

	targetTime, _ := time.Parse("2006-01", month)
	minMonth := targetTime.AddDate(0, -lookback, 0).Format("2006-01")
	maxMonth := targetTime.AddDate(0, -1, 0).Format("2006-01")
	spendByMonthCat, _, err := s.store.MonthlyCategorySpendUpTo(ctx, minMonth, maxMonth)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load historical spending")
		return
	}

	updated := 0
	for _, g := range groups {
		if g.Kind != "expense" {
			continue
		}
		for _, c := range g.Categories {
			if c.IsArchived {
				continue
			}
			if !req.OverwriteExisting && existingForMonth[c.ID] {
				continue
			}
			var total int64
			for m := 1; m <= lookback; m++ {
				mk := targetTime.AddDate(0, -m, 0).Format("2006-01")
				if byCat, ok := spendByMonthCat[mk]; ok {
					total += byCat[c.ID]
				}
			}
			if total <= 0 {
				continue
			}
			avg := total / int64(lookback)
			// Round to nearest $1 (100 cents)
			rounded := int64(math.Round(float64(avg)/100.0)) * 100
			if rounded <= 0 {
				continue
			}
			p := &domain.BudgetPeriod{
				CategoryID:    c.ID,
				Month:         month,
				BudgetedCents: rounded,
			}
			if err := s.store.UpsertBudgetPeriod(ctx, p); err == nil {
				updated++
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"month":   month,
		"updated": updated,
	})
}
