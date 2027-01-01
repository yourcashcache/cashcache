package api

import (
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"cashcache/internal/auth"
	"cashcache/internal/categorizer"
	"cashcache/internal/csvimport"
	"cashcache/internal/domain"
	"cashcache/internal/ofximport"
	"cashcache/internal/recurring"
	"cashcache/internal/rewards"
	"cashcache/internal/rules"
	"cashcache/internal/store"
)

func (s *Server) handleListTransactions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))

	var minAmt, maxAmt *int64
	if raw := strings.TrimSpace(q.Get("min_amount_cents")); raw != "" {
		if v, err := strconv.ParseInt(raw, 10, 64); err == nil && v >= 0 {
			minAmt = &v
		}
	}
	if raw := strings.TrimSpace(q.Get("max_amount_cents")); raw != "" {
		if v, err := strconv.ParseInt(raw, 10, 64); err == nil && v >= 0 {
			maxAmt = &v
		}
	}

	filter := domain.TransactionFilter{
		AccountID:      q.Get("account_id"),
		CategoryID:     q.Get("category_id"),
		TagID:          q.Get("tag_id"),
		Search:         q.Get("search"),
		StartDate:      q.Get("start_date"),
		EndDate:        q.Get("end_date"),
		Type:           q.Get("type"),
		Status:         q.Get("status"),
		SortBy:         q.Get("sort"),
		UnreviewedOnly: q.Get("unreviewed") == "true" || q.Get("unreviewed") == "1",
		MinAmountCents: minAmt,
		MaxAmountCents: maxAmt,
		Limit:          limit,
		Offset:         offset,
	}

	txns, total, err := s.store.ListTransactions(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list transactions")
		return
	}
	if len(txns) > 0 {
		if user, ok := auth.UserFromContext(r.Context()); ok {
			settings, _, _ := store.GetSettingJSON[rewards.Settings](r.Context(), s.store, cardRewardsSettingsKeyPrefix+user.ID)
			if settings.Enabled {
				if accounts, err := s.store.ListAccounts(r.Context()); err == nil {
					profiles, _, _ := store.GetSettingJSON[map[string]rewards.CardProfile](r.Context(), s.store, cardRewardsProfilesKeyPrefix+user.ID)
					if profiles == nil {
						profiles = map[string]rewards.CardProfile{}
					}
					cat := s.activeRewardsCatalog(r.Context())
					rewards.AnnotateTransactions(txns, accounts, cat, profiles)
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"transactions": txns,
		"total":        total,
	})
}

func (s *Server) handleCreateTransaction(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AccountID            string  `json:"account_id"`
		Date                 string  `json:"date"`
		AmountCents          int64   `json:"amount_cents"`
		DisplayName          string  `json:"display_name"`
		OriginalDescription  string  `json:"original_description"`
		MerchantName         *string `json:"merchant_name"`
		CategoryID           *string `json:"category_id"`
		Type                 string  `json:"type"`
		Status               string  `json:"status"`
		Notes                *string `json:"notes"`
		IsExcludedFromBudget bool    `json:"is_excluded_from_budget"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.AccountID == "" {
		writeError(w, http.StatusBadRequest, "account_id is required")
		return
	}
	if req.Date == "" {
		req.Date = domain.TodayISO()
	} else if err := domain.ValidateDateISO(req.Date); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	desc := strings.TrimSpace(req.DisplayName)
	if desc == "" {
		desc = strings.TrimSpace(req.OriginalDescription)
	}
	if desc == "" {
		writeError(w, http.StatusBadRequest, "display_name is required")
		return
	}
	orig := strings.TrimSpace(req.OriginalDescription)
	if orig == "" {
		orig = desc
	}
	if req.Type != "" && !domain.IsValidTransactionType(req.Type) {
		writeError(w, http.StatusBadRequest, "invalid transaction type")
		return
	}

	acc, err := s.store.GetAccount(r.Context(), req.AccountID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusBadRequest, "account not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load account")
		return
	}

	if req.CategoryID != nil && *req.CategoryID == "" {
		req.CategoryID = nil
	}

	txn := &domain.Transaction{
		AccountID:            req.AccountID,
		Date:                 req.Date,
		AmountCents:          req.AmountCents,
		Currency:             acc.Currency,
		MerchantName:         req.MerchantName,
		OriginalDescription:  orig,
		DisplayName:          desc,
		CategoryID:           req.CategoryID,
		Status:               req.Status,
		Type:                 req.Type,
		Notes:                req.Notes,
		IsExcludedFromBudget: req.IsExcludedFromBudget,
		IsManual:             true,
	}
	if err := s.store.CreateTransaction(r.Context(), txn); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create transaction")
		return
	}
	writeJSON(w, http.StatusCreated, txn)
}

func (s *Server) handleUpdateTransaction(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	existing, err := s.store.GetTransaction(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "transaction not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load transaction")
		return
	}

	var req struct {
		Date                 *string `json:"date"`
		AmountCents          *int64  `json:"amount_cents"`
		DisplayName          *string `json:"display_name"`
		MerchantName         *string `json:"merchant_name"`
		CategoryID           *string `json:"category_id"`
		ClearCategory        bool    `json:"clear_category"`
		RecurringRuleID      *string `json:"recurring_rule_id"`
		ClearRecurringRule   bool    `json:"clear_recurring_rule"`
		ApplyToSimilar       bool    `json:"apply_to_similar"`
		CreateRule           bool    `json:"create_rule"`
		Type                 *string `json:"type"`
		Status               *string `json:"status"`
		Notes                *string `json:"notes"`
		IsExcludedFromBudget *bool   `json:"is_excluded_from_budget"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Date != nil {
		if err := domain.ValidateDateISO(*req.Date); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		existing.Date = *req.Date
	}
	if req.AmountCents != nil {
		existing.AmountCents = *req.AmountCents
	}
	if req.DisplayName != nil && strings.TrimSpace(*req.DisplayName) != "" {
		existing.DisplayName = strings.TrimSpace(*req.DisplayName)
	}
	if req.MerchantName != nil {
		existing.MerchantName = req.MerchantName
	}
	if req.ClearCategory {
		existing.CategoryID = nil
	} else if req.CategoryID != nil {
		if *req.CategoryID == "" {
			existing.CategoryID = nil
		} else {
			existing.CategoryID = req.CategoryID
		}
	}
	if req.ClearRecurringRule {
		existing.RecurringRuleID = nil
	} else if req.RecurringRuleID != nil {
		rid := strings.TrimSpace(*req.RecurringRuleID)
		if rid == "" {
			existing.RecurringRuleID = nil
		} else {
			if _, err := s.store.GetRecurringRule(r.Context(), rid); err != nil {
				if errors.Is(err, store.ErrNotFound) {
					writeError(w, http.StatusBadRequest, "recurring rule not found")
					return
				}
				writeError(w, http.StatusInternalServerError, "failed to load recurring rule")
				return
			}
			existing.RecurringRuleID = &rid
		}
	}
	if req.Type != nil {
		if !domain.IsValidTransactionType(*req.Type) {
			writeError(w, http.StatusBadRequest, "invalid transaction type")
			return
		}
		existing.Type = *req.Type
	}
	if req.Status != nil && (*req.Status == "pending" || *req.Status == "posted" || *req.Status == "removed") {
		existing.Status = *req.Status
	}
	if req.Notes != nil {
		existing.Notes = req.Notes
	}
	if req.IsExcludedFromBudget != nil {
		existing.IsExcludedFromBudget = *req.IsExcludedFromBudget
	}

	ctx := r.Context()
	if err := s.store.UpdateTransaction(ctx, existing); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update transaction")
		return
	}

	similarUpdated := 0
	ruleCreated := false
	if existing.CategoryID != nil && *existing.CategoryID != "" {
		merchant := ""
		if existing.MerchantName != nil {
			merchant = *existing.MerchantName
		}
		if req.ApplyToSimilar {
			normKey := categorizer.NormalizeMerchant(merchant, existing.OriginalDescription)
			if normKey == "" {
				normKey = categorizer.NormalizeMerchant(existing.DisplayName, "")
			}
			if normKey != "" {
				candidates := make([]domain.Transaction, 0)
				for offset := 0; offset < 5000; offset += 500 {
					page, _, err := s.store.ListTransactions(ctx, domain.TransactionFilter{
						CategoryID: "uncategorized",
						Limit:      500,
						Offset:     offset,
					})
					if err != nil || len(page) == 0 {
						break
					}
					for _, t := range page {
						if t.ID == id || t.UserModifiedAt != nil {
							continue
						}
						tm := ""
						if t.MerchantName != nil {
							tm = *t.MerchantName
						}
						tk := categorizer.NormalizeMerchant(tm, t.OriginalDescription)
						if tk == "" {
							tk = categorizer.NormalizeMerchant(t.DisplayName, "")
						}
						if tk == normKey {
							candidates = append(candidates, t)
						}
					}
					if len(page) < 500 {
						break
					}
				}
				for _, t := range candidates {
					actions := domain.RuleActions{SetCategoryID: existing.CategoryID}
					if applied, err := s.store.ApplyRuleActionsToTransaction(ctx, t.ID, actions, false); err == nil && applied {
						similarUpdated++
					}
				}
			}
		}

		if req.CreateRule {
			pattern := strings.TrimSpace(merchant)
			if pattern == "" {
				pattern = strings.TrimSpace(existing.DisplayName)
			}
			if pattern != "" {
				exists := false
				if existingRules, err := s.store.ListRules(ctx); err == nil {
					lowerPat := strings.ToLower(pattern)
					for _, rl := range existingRules {
						for _, cr := range rl.Conditions.Criteria {
							if strings.EqualFold(strings.TrimSpace(cr.Value), lowerPat) &&
								rl.Actions.SetCategoryID != nil && *rl.Actions.SetCategoryID == *existing.CategoryID {
								exists = true
								break
							}
						}
						if exists {
							break
						}
					}
				}
				if !exists {
					rule := &domain.Rule{
						Name:      "Auto: " + pattern,
						Priority:  100,
						IsEnabled: true,
						Conditions: domain.RuleConditions{
							MatchMode: "all",
							Criteria:  []domain.RuleCondition{{Field: "description", Op: "contains", Value: pattern}},
						},
						Actions: domain.RuleActions{SetCategoryID: existing.CategoryID},
					}
					if err := s.store.CreateRule(ctx, rule); err == nil {
						ruleCreated = true
					}
				}
			}
		}
	}

	updated, err := s.store.GetTransaction(ctx, id)
	if err != nil {
		updated = existing
	}
	if req.ApplyToSimilar || req.CreateRule {
		writeJSON(w, http.StatusOK, struct {
			*domain.Transaction
			SimilarUpdated int  `json:"similar_updated,omitempty"`
			RuleCreated    bool `json:"rule_created,omitempty"`
		}{
			Transaction:    updated,
			SimilarUpdated: similarUpdated,
			RuleCreated:    ruleCreated,
		})
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteTransaction(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteTransaction(r.Context(), chi.URLParam(r, "id")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "transaction not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete transaction")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleBulkUpdateTransactions(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs                  []string `json:"ids"`
		CategoryID           *string  `json:"category_id"`
		ClearCategory        bool     `json:"clear_category"`
		AddTagID             string   `json:"add_tag_id"`
		Type                 *string  `json:"type"`
		IsExcludedFromBudget *bool    `json:"is_excluded_from_budget"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(req.IDs) == 0 {
		writeError(w, http.StatusBadRequest, "ids must not be empty")
		return
	}
	if len(req.IDs) > 500 {
		writeError(w, http.StatusBadRequest, "cannot bulk-update more than 500 transactions at once")
		return
	}
	if req.Type != nil && !domain.IsValidTransactionType(*req.Type) {
		writeError(w, http.StatusBadRequest, "invalid transaction type")
		return
	}

	updated := 0
	ctx := r.Context()
	for _, id := range req.IDs {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		existing, err := s.store.GetTransaction(ctx, id)
		if err != nil {
			continue
		}
		changed := false
		if req.ClearCategory {
			existing.CategoryID = nil
			changed = true
		} else if req.CategoryID != nil {
			if *req.CategoryID == "" {
				existing.CategoryID = nil
			} else {
				cid := *req.CategoryID
				existing.CategoryID = &cid
			}
			changed = true
		}
		if req.Type != nil {
			existing.Type = *req.Type
			changed = true
		}
		if req.IsExcludedFromBudget != nil {
			existing.IsExcludedFromBudget = *req.IsExcludedFromBudget
			changed = true
		}
		if changed {
			if err := s.store.UpdateTransaction(ctx, existing); err != nil {
				continue
			}
		}
		if tagID := strings.TrimSpace(req.AddTagID); tagID != "" {
			tagIDs := make([]string, 0, len(existing.Tags)+1)
			found := false
			for _, t := range existing.Tags {
				tagIDs = append(tagIDs, t.ID)
				if t.ID == tagID {
					found = true
				}
			}
			if !found {
				tagIDs = append(tagIDs, tagID)
				_ = s.store.ReplaceTransactionTags(ctx, existing.ID, tagIDs)
			}
		}
		updated++
	}
	writeJSON(w, http.StatusOK, map[string]int{"updated": updated})
}

func (s *Server) parseTransactionUpload(w http.ResponseWriter, r *http.Request, fileRequiredMsg string) (accountID string, acc *domain.Account, file multipart.File, cleanup func(), ok bool) {
	r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "failed to parse upload (max 12 MB)")
		return "", nil, nil, nil, false
	}
	removeForm := func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}
	accountID = strings.TrimSpace(r.FormValue("account_id"))
	if accountID == "" {
		removeForm()
		writeError(w, http.StatusBadRequest, "account_id is required")
		return "", nil, nil, nil, false
	}
	acc, err := s.store.GetAccount(r.Context(), accountID)
	if err != nil {
		removeForm()
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusBadRequest, "account not found")
			return "", nil, nil, nil, false
		}
		writeError(w, http.StatusInternalServerError, "failed to load account")
		return "", nil, nil, nil, false
	}
	file, _, err = r.FormFile("file")
	if err != nil {
		removeForm()
		writeError(w, http.StatusBadRequest, fileRequiredMsg)
		return "", nil, nil, nil, false
	}
	cleanup = func() {
		_ = file.Close()
		removeForm()
	}
	return accountID, acc, file, cleanup, true
}

func (s *Server) runPostImportHousekeeping(ctx context.Context, accountID string) {
	if allRules, err := s.store.ListRules(ctx); err == nil && len(allRules) > 0 {
		accTxns, _, err := s.store.ListTransactions(ctx, domain.TransactionFilter{AccountID: accountID, Limit: 500})
		if err == nil {
			for _, t := range accTxns {
				if t.UserModifiedAt != nil {
					continue
				}
				if actions, ok := rules.Evaluate(allRules, t); ok {
					_, _ = s.store.ApplyRuleActionsToTransaction(ctx, t.ID, *actions, false)
				}
			}
		}
	}
	_, _ = s.store.LinkTransfers(ctx)
	_, _ = s.store.ReconcileRecurringMatches(ctx, domain.TodayISO(), recurring.NextDate)
}

func (s *Server) handleImportCSV(w http.ResponseWriter, r *http.Request) {
	accountID, acc, file, cleanup, ok := s.parseTransactionUpload(w, r, "CSV file is required")
	if !ok {
		return
	}
	defer cleanup()

	parseCol := func(key string, def int) int {
		raw := strings.TrimSpace(r.FormValue(key))
		if raw == "" {
			return def
		}
		v, err := strconv.Atoi(raw)
		if err != nil {
			return def
		}
		return v
	}
	hasHeader := true
	if raw := r.FormValue("has_header"); raw != "" {
		hasHeader = raw == "true" || raw == "1"
	}
	invertSign := r.FormValue("invert_sign") == "true" || r.FormValue("invert_sign") == "1"

	mapping := csvimport.Mapping{
		DateCol:        parseCol("date_col", 0),
		DescriptionCol: parseCol("description_col", 1),
		AmountCol:      parseCol("amount_col", -1),
		DebitCol:       parseCol("debit_col", -1),
		CreditCol:      parseCol("credit_col", -1),
		MerchantCol:    parseCol("merchant_col", -1),
		InvertSign:     invertSign,
		HasHeader:      hasHeader,
		Currency:       acc.Currency,
	}

	txns, totalRows, errorRows, err := csvimport.Parse(file, accountID, mapping)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx := r.Context()
	s.enrichImportedTransactions(ctx, txns)
	imported, skipped, err := s.store.BulkInsertIdempotent(ctx, txns)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to import transactions")
		return
	}

	if imported > 0 {
		s.runPostImportHousekeeping(ctx, accountID)
	}

	writeJSON(w, http.StatusOK, domain.CSVImportResult{
		TotalRows:    totalRows,
		ImportedRows: imported,
		SkippedRows:  skipped,
		ErrorRows:    errorRows,
	})
}

func (s *Server) handleImportOFX(w http.ResponseWriter, r *http.Request) {
	accountID, acc, file, cleanup, ok := s.parseTransactionUpload(w, r, "OFX/QFX file is required")
	if !ok {
		return
	}
	defer cleanup()

	updateBalance := true
	if raw := strings.TrimSpace(r.FormValue("update_balance")); raw != "" {
		updateBalance = raw != "false" && raw != "0"
	}

	stmt, err := ofximport.Parse(file, accountID, acc.Currency)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx := r.Context()
	s.enrichImportedTransactions(ctx, stmt.Transactions)
	imported, skipped, err := s.store.BulkInsertIdempotent(ctx, stmt.Transactions)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to import OFX transactions")
		return
	}

	result := domain.OFXImportResult{
		TotalRows:         stmt.TotalRows,
		ImportedRows:      imported,
		SkippedRows:       skipped,
		ErrorRows:         stmt.ErrorRows,
		LedgerBalanceDate: stmt.LedgerBalanceDate,
	}

	if updateBalance && stmt.LedgerBalanceCents != nil {
		balCents := *stmt.LedgerBalanceCents
		if domain.IsLiabilityAccountType(acc.Type) && balCents < 0 {
			balCents = -balCents
		}
		if _, err := s.store.RecordBalanceSnapshot(ctx, accountID, stmt.LedgerBalanceDate, balCents, "manual"); err == nil {
			result.BalanceUpdated = true
			result.LedgerBalanceCents = &balCents
		}
	}

	if imported > 0 {
		s.runPostImportHousekeeping(ctx, accountID)
	}

	writeJSON(w, http.StatusOK, result)
}

func (s *Server) enrichImportedTransactions(ctx context.Context, txns []domain.Transaction) {
	if len(txns) == 0 {
		return
	}
	catCtx, err := categorizer.LoadContext(ctx, s.store)
	if err != nil {
		return
	}

	for i := range txns {
		if txns[i].CategoryID != nil {
			continue
		}
		merchant := ""
		if txns[i].MerchantName != nil {
			merchant = *txns[i].MerchantName
		}
		cid, _, hint := categorizer.ResolveCategory(
			merchant,
			txns[i].OriginalDescription,
			txns[i].AmountCents,
			"",
			catCtx.CategoryIDByName,
			catCtx.LearnedByMerchant,
		)
		if cid == nil {
			continue
		}
		txns[i].CategoryID = cid
		if hint == "Credit Card Payment" || hint == "Account Transfer" {
			txns[i].Type = "transfer"
		}
	}
}

func (s *Server) autoCategorizeTransactions(ctx context.Context, accountID string) (scanned, categorized, byRules, byHistory, byHeuristic int, err error) {
	allRules, _ := s.store.ListRules(ctx)

	catCtx, err := categorizer.LoadContext(ctx, s.store)
	if err != nil {
		return 0, 0, 0, 0, 0, err
	}

	// Collect all uncategorized transactions before mutating so OFFSET pagination does not skip rows.
	uncategorized := make([]domain.Transaction, 0, 200)
	for offset := 0; offset < 5000; offset += 500 {
		page, _, err := s.store.ListTransactions(ctx, domain.TransactionFilter{
			AccountID:  accountID,
			CategoryID: "uncategorized",
			Limit:      500,
			Offset:     offset,
		})
		if err != nil {
			return 0, 0, 0, 0, 0, err
		}
		if len(page) == 0 {
			break
		}
		uncategorized = append(uncategorized, page...)
		if len(page) < 500 {
			break
		}
	}

	for _, t := range uncategorized {
		if t.UserModifiedAt != nil {
			continue
		}
		scanned++

		if len(allRules) > 0 {
			if actions, ok := rules.Evaluate(allRules, t); ok && actions.SetCategoryID != nil && *actions.SetCategoryID != "" {
				if applied, err := s.store.ApplyRuleActionsToTransaction(ctx, t.ID, *actions, false); err == nil && applied {
					categorized++
					byRules++
					continue
				}
			}
		}

		merchant := ""
		if t.MerchantName != nil {
			merchant = *t.MerchantName
		}
		cid, source, hint := categorizer.ResolveCategory(merchant, t.OriginalDescription, t.AmountCents, "", catCtx.CategoryIDByName, catCtx.LearnedByMerchant)
		if cid == nil {
			continue
		}
		actions := domain.RuleActions{SetCategoryID: cid}
		if hint == "Credit Card Payment" || hint == "Account Transfer" {
			transfer := "transfer"
			actions.SetType = &transfer
		}
		if applied, err := s.store.ApplyRuleActionsToTransaction(ctx, t.ID, actions, false); err == nil && applied {
			categorized++
			switch source {
			case "history":
				byHistory++
			case "heuristic":
				byHeuristic++
			}
		}
	}

	return scanned, categorized, byRules, byHistory, byHeuristic, nil
}

func (s *Server) handleAutoCategorizeTransactions(w http.ResponseWriter, r *http.Request) {
	scanned, categorized, byRules, byHistory, byHeuristic, err := s.autoCategorizeTransactions(r.Context(), "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to auto-categorize transactions")
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{
		"scanned":      scanned,
		"categorized":  categorized,
		"by_rules":     byRules,
		"by_history":   byHistory,
		"by_heuristic": byHeuristic,
	})
}
