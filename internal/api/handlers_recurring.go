package api

import (
	"context"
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
	s.attachLatestRecurringAmounts(r.Context(), rules)
	writeJSON(w, http.StatusOK, map[string]any{"rules": rules})
}

func (s *Server) attachLatestRecurringAmounts(ctx context.Context, rules []domain.RecurringRule) {
	hasActive := false
	for i := range rules {
		if rules[i].IsActive && rules[i].AmountCents != 0 {
			hasActive = true
			break
		}
	}
	if !hasActive {
		return
	}

	today := domain.TodayISO()
	todayTime, err := time.Parse("2006-01-02", today)
	if err != nil {
		todayTime = time.Now().UTC()
	}
	cutoff := todayTime.AddDate(0, 0, -120).Format("2006-01-02")

	txns := make([]domain.Transaction, 0, 500)
	for page := 0; page < 2; page++ {
		batch, _, err := s.store.ListTransactions(ctx, domain.TransactionFilter{
			StartDate: cutoff,
			Status:    "posted",
			Limit:     500,
			Offset:    page * 500,
		})
		if err != nil || len(batch) == 0 {
			break
		}
		txns = append(txns, batch...)
		if len(batch) < 500 {
			break
		}
	}
	if len(txns) == 0 {
		return
	}

	for i := range rules {
		r := &rules[i]
		if !r.IsActive || r.AmountCents == 0 {
			continue
		}

		// 1. Prefer the newest posted transaction explicitly linked to this rule.
		var latest *domain.Transaction
		for j := range txns {
			t := &txns[j]
			if t.RecurringRuleID != nil && *t.RecurringRuleID == r.ID {
				latest = t
				break
			}
		}

		// 2. Fallback: newest posted transaction matching pattern on the same account with sanity bounds.
		if latest == nil {
			pattern := strings.ToLower(strings.TrimSpace(r.Name))
			if r.MatchMerchantPattern != nil && strings.TrimSpace(*r.MatchMerchantPattern) != "" {
				pattern = strings.ToLower(strings.TrimSpace(*r.MatchMerchantPattern))
			}
			if len(pattern) >= 3 {
				ruleNeg := r.AmountCents < 0
				absRule := r.AmountCents
				if absRule < 0 {
					absRule = -absRule
				}
				for j := range txns {
					t := &txns[j]
					if t.AccountID != r.AccountID || t.AmountCents == 0 || (t.AmountCents < 0) != ruleNeg {
						continue
					}
					merch := ""
					if t.MerchantName != nil {
						merch = *t.MerchantName
					}
					hay := strings.ToLower(t.OriginalDescription + " " + merch + " " + t.DisplayName)
					if !strings.Contains(hay, pattern) {
						continue
					}
					absTxn := t.AmountCents
					if absTxn < 0 {
						absTxn = -absTxn
					}
					absDiff := absTxn - absRule
					if absDiff < 0 {
						absDiff = -absDiff
					}
					inRatio := absTxn*2 >= absRule && absTxn <= absRule*2
					if !inRatio && absDiff > 2500 {
						continue
					}
					latest = t
					break
				}
			}
		}

		if latest != nil && latest.AmountCents != r.AmountCents {
			amt := latest.AmountCents
			dt := latest.Date
			tid := latest.ID
			r.LatestActualAmountCents = &amt
			r.LatestActualDate = &dt
			r.LatestActualTransactionID = &tid
		}
	}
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
		SourceTransactionID       *string `json:"source_transaction_id"`
		LinkSimilarTransactions   *bool   `json:"link_similar_transactions"`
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

	ctx := r.Context()
	if req.SourceTransactionID != nil && strings.TrimSpace(*req.SourceTransactionID) != "" {
		srcID := strings.TrimSpace(*req.SourceTransactionID)
		if srcTxn, err := s.store.GetTransaction(ctx, srcID); err == nil && srcTxn != nil {
			linkedIDs := []string{srcTxn.ID}
			occ := &domain.RecurringOccurrence{
				RuleID:              rule.ID,
				DueDate:             srcTxn.Date,
				ExpectedAmountCents: srcTxn.AmountCents,
				Status:              "matched",
				TransactionID:       &srcTxn.ID,
			}
			_ = s.store.UpsertRecurringOccurrence(ctx, occ)

			linkSimilar := true
			if req.LinkSimilarTransactions != nil {
				linkSimilar = *req.LinkSimilarTransactions
			}
			if linkSimilar {
				pat := ""
				if rule.MatchMerchantPattern != nil && strings.TrimSpace(*rule.MatchMerchantPattern) != "" {
					pat = recurring.NormalizeMatchKey(*rule.MatchMerchantPattern)
				}
				if pat == "" {
					srcName := srcTxn.DisplayName
					if srcTxn.MerchantName != nil && strings.TrimSpace(*srcTxn.MerchantName) != "" {
						srcName = *srcTxn.MerchantName
					}
					pat = recurring.NormalizeMatchKey(srcName)
				}
				if pat == "" {
					pat = recurring.NormalizeMatchKey(rule.Name)
				}
				tol := rule.MatchAmountToleranceCents
				if tol < 0 {
					tol = -tol
				}
				absAmt := rule.AmountCents
				if absAmt < 0 {
					absAmt = -absAmt
				}
				pctTol := absAmt * 25 / 100
				if pctTol > tol {
					tol = pctTol
				}
				if tol < 1500 {
					tol = 1500
				}

				today := domain.TodayISO()
				todayTime, tErr := time.Parse("2006-01-02", today)
				if tErr != nil {
					todayTime = time.Now().UTC()
				}
				cutoff := todayTime.AddDate(0, 0, -400).Format("2006-01-02")

				for page := 0; page < 2; page++ {
					batch, _, err := s.store.ListTransactions(ctx, domain.TransactionFilter{
						AccountID: rule.AccountID,
						StartDate: cutoff,
						Status:    "posted",
						Limit:     500,
						Offset:    page * 500,
					})
					if err != nil || len(batch) == 0 {
						break
					}
					for _, t := range batch {
						if t.ID == srcTxn.ID || (t.RecurringRuleID != nil && *t.RecurringRuleID != "") {
							continue
						}
						diff := t.AmountCents - rule.AmountCents
						if diff < 0 {
							diff = -diff
						}
						if diff > tol {
							continue
						}
						tName := t.DisplayName
						if t.MerchantName != nil && strings.TrimSpace(*t.MerchantName) != "" {
							tName = *t.MerchantName
						}
						tKey := recurring.NormalizeMatchKey(tName)
						if pat != "" && tKey != "" && (tKey == pat || strings.Contains(tKey, pat) || strings.Contains(pat, tKey)) {
							linkedIDs = append(linkedIDs, t.ID)
						}
					}
					if len(batch) < 500 {
						break
					}
				}
			}
			_, _ = s.store.SetTransactionsRecurringRule(ctx, &rule.ID, linkedIDs)
		}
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
		AccountID                 *string `json:"account_id"`
		TransferAccountID         *string `json:"transfer_account_id"`
		CategoryID                *string `json:"category_id"`
		Name                      *string `json:"name"`
		AmountCents               *int64  `json:"amount_cents"`
		Type                      *string `json:"type"`
		Frequency                 *string `json:"frequency"`
		IntervalCount             *int    `json:"interval_count"`
		DayOfMonth                *int    `json:"day_of_month"`
		SecondDayOfMonth          *int    `json:"second_day_of_month"`
		EndDate                   *string `json:"end_date"`
		NextDueDate               *string `json:"next_due_date"`
		AutoPost                  *bool   `json:"auto_post"`
		MatchMerchantPattern      *string `json:"match_merchant_pattern"`
		MatchAmountToleranceCents *int64  `json:"match_amount_tolerance_cents"`
		IsActive                  *bool   `json:"is_active"`
		Notes                     *string `json:"notes"`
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
	if req.MatchMerchantPattern != nil {
		if strings.TrimSpace(*req.MatchMerchantPattern) == "" {
			existing.MatchMerchantPattern = nil
		} else {
			p := strings.TrimSpace(*req.MatchMerchantPattern)
			existing.MatchMerchantPattern = &p
		}
	}
	if req.MatchAmountToleranceCents != nil && *req.MatchAmountToleranceCents >= 0 {
		existing.MatchAmountToleranceCents = *req.MatchAmountToleranceCents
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
	accounts, _ := s.store.ListAccounts(ctx)
	suggestions := recurring.DetectPatternsWithAccounts(txns, existing, accounts, today)
	writeJSON(w, http.StatusOK, map[string]any{
		"suggestions":   suggestions,
		"scanned_count": len(txns),
		"lookback_days": lookbackDays,
	})
}
