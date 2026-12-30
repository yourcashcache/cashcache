package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"cashcache/internal/domain"
	"cashcache/internal/recurring"
	"cashcache/internal/store"
)

func (s *Server) handleListRecurring(w http.ResponseWriter, r *http.Request) {
	rules, err := s.store.ListRecurringRules(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list recurring rules")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": rules})
}

func (s *Server) handleCreateRecurring(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AccountID                 string  `json:"account_id"`
		TransferAccountID         *string `json:"transfer_account_id"`
		CategoryID                *string `json:"category_id"`
		Name                      string  `json:"name"`
		AmountCents               int64   `json:"amount_cents"`
		Type                      string  `json:"type"`
		Frequency                 string  `json:"frequency"`
		IntervalCount             int     `json:"interval_count"`
		DayOfMonth                *int    `json:"day_of_month"`
		SecondDayOfMonth          *int    `json:"second_day_of_month"`
		StartDate                 string  `json:"start_date"`
		EndDate                   *string `json:"end_date"`
		AutoPost                  bool    `json:"auto_post"`
		MatchMerchantPattern      *string `json:"match_merchant_pattern"`
		MatchAmountToleranceCents int64   `json:"match_amount_tolerance_cents"`
		IsActive                  *bool   `json:"is_active"`
		Notes                     *string `json:"notes"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.AccountID == "" || req.Name == "" {
		writeError(w, http.StatusBadRequest, "account_id and name are required")
		return
	}
	if !domain.IsValidRecurringFrequency(req.Frequency) {
		writeError(w, http.StatusBadRequest, "invalid recurring frequency")
		return
	}
	if req.StartDate == "" {
		req.StartDate = domain.TodayISO()
	} else if err := domain.ValidateDateISO(req.StartDate); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.EndDate != nil && *req.EndDate != "" {
		if err := domain.ValidateDateISO(*req.EndDate); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	} else {
		req.EndDate = nil
	}
	if req.Type != "" && !domain.IsValidTransactionType(req.Type) {
		writeError(w, http.StatusBadRequest, "invalid transaction type")
		return
	}
	if req.TransferAccountID != nil && *req.TransferAccountID == "" {
		req.TransferAccountID = nil
	}
	if req.CategoryID != nil && *req.CategoryID == "" {
		req.CategoryID = nil
	}
	if req.IntervalCount <= 0 {
		req.IntervalCount = 1
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	dayOfMonth := req.DayOfMonth
	if dayOfMonth == nil && (req.Frequency == "monthly" || req.Frequency == "quarterly" || req.Frequency == "yearly") {
		if parsed, err := time.Parse("2006-01-02", req.StartDate); err == nil {
			d := parsed.Day()
			dayOfMonth = &d
		}
	}

	rule := &domain.RecurringRule{
		AccountID:                 req.AccountID,
		TransferAccountID:         req.TransferAccountID,
		CategoryID:                req.CategoryID,
		Name:                      req.Name,
		AmountCents:               req.AmountCents,
		Type:                      req.Type,
		Frequency:                 req.Frequency,
		IntervalCount:             req.IntervalCount,
		DayOfMonth:                dayOfMonth,
		SecondDayOfMonth:          req.SecondDayOfMonth,
		StartDate:                 req.StartDate,
		EndDate:                   req.EndDate,
		NextDueDate:               req.StartDate,
		AutoPost:                  req.AutoPost,
		MatchMerchantPattern:      req.MatchMerchantPattern,
		MatchAmountToleranceCents: req.MatchAmountToleranceCents,
		IsActive:                  isActive,
		Notes:                     req.Notes,
	}
	if err := s.store.CreateRecurringRule(r.Context(), rule); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create recurring rule")
		return
	}
	writeJSON(w, http.StatusCreated, rule)
}

func (s *Server) handleUpdateRecurring(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	existing, err := s.store.GetRecurringRule(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "recurring rule not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load recurring rule")
		return
	}

	var req struct {
		AccountID         *string `json:"account_id"`
		TransferAccountID *string `json:"transfer_account_id"`
		CategoryID        *string `json:"category_id"`
		Name              *string `json:"name"`
		AmountCents       *int64  `json:"amount_cents"`
		Type              *string `json:"type"`
		Frequency         *string `json:"frequency"`
		IntervalCount     *int    `json:"interval_count"`
		DayOfMonth        *int    `json:"day_of_month"`
		SecondDayOfMonth  *int    `json:"second_day_of_month"`
		EndDate           *string `json:"end_date"`
		NextDueDate       *string `json:"next_due_date"`
		AutoPost          *bool   `json:"auto_post"`
		IsActive          *bool   `json:"is_active"`
		Notes             *string `json:"notes"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.AccountID != nil && *req.AccountID != "" {
		existing.AccountID = *req.AccountID
	}
	if req.TransferAccountID != nil {
		if *req.TransferAccountID == "" {
			existing.TransferAccountID = nil
		} else {
			existing.TransferAccountID = req.TransferAccountID
		}
	}
	if req.CategoryID != nil {
		if *req.CategoryID == "" {
			existing.CategoryID = nil
		} else {
			existing.CategoryID = req.CategoryID
		}
	}
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		existing.Name = strings.TrimSpace(*req.Name)
	}
	if req.AmountCents != nil {
		existing.AmountCents = *req.AmountCents
	}
	if req.Type != nil && domain.IsValidTransactionType(*req.Type) {
		existing.Type = *req.Type
	}
	if req.Frequency != nil {
		if !domain.IsValidRecurringFrequency(*req.Frequency) {
			writeError(w, http.StatusBadRequest, "invalid recurring frequency")
			return
		}
		existing.Frequency = *req.Frequency
	}
	if req.IntervalCount != nil && *req.IntervalCount > 0 {
		existing.IntervalCount = *req.IntervalCount
	}
	if req.DayOfMonth != nil {
		existing.DayOfMonth = req.DayOfMonth
	}
	if req.SecondDayOfMonth != nil {
		existing.SecondDayOfMonth = req.SecondDayOfMonth
	}
	if req.EndDate != nil {
		if *req.EndDate == "" {
			existing.EndDate = nil
		} else {
			if err := domain.ValidateDateISO(*req.EndDate); err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			existing.EndDate = req.EndDate
		}
	}
	if req.NextDueDate != nil && *req.NextDueDate != "" {
		if err := domain.ValidateDateISO(*req.NextDueDate); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		existing.NextDueDate = *req.NextDueDate
	}
	if req.AutoPost != nil {
		existing.AutoPost = *req.AutoPost
	}
	if req.IsActive != nil {
		existing.IsActive = *req.IsActive
	}
	if req.Notes != nil {
		existing.Notes = req.Notes
	}

	if err := s.store.UpdateRecurringRule(r.Context(), existing); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update recurring rule")
		return
	}
	writeJSON(w, http.StatusOK, existing)
}

func (s *Server) handleDeleteRecurring(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteRecurringRule(r.Context(), chi.URLParam(r, "id")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "recurring rule not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete recurring rule")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleSkipRecurring(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	rule, err := s.store.GetRecurringRule(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "recurring rule not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load recurring rule")
		return
	}
	var req struct {
		DueDate string `json:"due_date"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := domain.ValidateDateISO(req.DueDate); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	occ := &domain.RecurringOccurrence{
		RuleID:              rule.ID,
		DueDate:             req.DueDate,
		ExpectedAmountCents: rule.AmountCents,
		Status:              "skipped",
	}
	if err := s.store.UpsertRecurringOccurrence(r.Context(), occ); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to skip occurrence")
		return
	}
	if req.DueDate == rule.NextDueDate {
		if nextDue, err := recurring.NextDate(*rule, req.DueDate); err == nil && nextDue != "" {
			rule.NextDueDate = nextDue
			_ = s.store.UpdateRecurringRule(r.Context(), rule)
		}
	}
	writeJSON(w, http.StatusOK, occ)
}

func (s *Server) handlePostRecurring(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	rule, err := s.store.GetRecurringRule(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "recurring rule not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load recurring rule")
		return
	}
	var req struct {
		DueDate string `json:"due_date"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.DueDate == "" {
		req.DueDate = rule.NextDueDate
	}
	if err := domain.ValidateDateISO(req.DueDate); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	nextDue, err := recurring.NextDate(*rule, req.DueDate)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	txn, err := s.store.PostRecurringOccurrence(r.Context(), rule, req.DueDate, nextDue)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to post recurring occurrence")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"posted": txn != nil, "transaction": txn})
}

func (s *Server) handleProjections(w http.ResponseWriter, r *http.Request) {
	days := 90
	if raw := strings.TrimSpace(r.URL.Query().Get("days")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			days = v
		}
	}
	if days > 365 {
		days = 365
	}
	accountFilter := strings.TrimSpace(r.URL.Query().Get("account_id"))

	today := domain.TodayISO()
	startTime, _ := time.Parse("2006-01-02", today)
	endDate := startTime.AddDate(0, 0, days).Format("2006-01-02")

	accounts, err := s.store.ListAccounts(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load accounts")
		return
	}
	rules, err := s.store.ListRecurringRules(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load recurring rules")
		return
	}
	occs, err := s.store.ListRecurringOccurrences(r.Context(), today, endDate)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load recurring occurrences")
		return
	}

	summary := recurring.ProjectBalances(accounts, rules, occs, today, days)
	if accountFilter != "" {
		filteredAccs := make([]domain.AccountProjection, 0, 1)
		for _, a := range summary.AccountProjections {
			if a.AccountID == accountFilter {
				filteredAccs = append(filteredAccs, a)
			}
		}
		summary.AccountProjections = filteredAccs
		filteredEvents := make([]domain.ProjectedEvent, 0)
		for _, e := range summary.UpcomingEvents {
			if e.AccountID == accountFilter || (e.TransferAccountID != nil && *e.TransferAccountID == accountFilter) {
				filteredEvents = append(filteredEvents, e)
			}
		}
		summary.UpcomingEvents = filteredEvents
	}

	writeJSON(w, http.StatusOK, summary)
}

func (s *Server) handleRecurringSuggestions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	const lookbackDays = 400
	const pageSize = 500
	const maxPages = 5

	today := domain.TodayISO()
	todayTime, err := time.Parse("2006-01-02", today)
	if err != nil {
		todayTime = time.Now().UTC()
	}
	startDate := todayTime.AddDate(0, 0, -lookbackDays).Format("2006-01-02")

	txns := make([]domain.Transaction, 0)
	for page := 0; page < maxPages; page++ {
		batch, _, err := s.store.ListTransactions(ctx, domain.TransactionFilter{
			StartDate: startDate,
			Limit:     pageSize,
			Offset:    page * pageSize,
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load transactions")
			return
		}
		txns = append(txns, batch...)
		if len(batch) < pageSize {
			break
		}
	}

	existing, err := s.store.ListRecurringRules(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load recurring rules")
		return
	}
	suggestions := recurring.DetectPatterns(txns, existing, today)
	writeJSON(w, http.StatusOK, map[string]any{
		"suggestions":   suggestions,
		"scanned_count": len(txns),
		"lookback_days": lookbackDays,
	})
}
