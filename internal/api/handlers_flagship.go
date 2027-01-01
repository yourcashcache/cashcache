package api

import (
	"fmt"
	"math"
	"net/http"
	"time"

	"cashcache/internal/auth"
	"cashcache/internal/domain"
	"cashcache/internal/retirement"
	"cashcache/internal/store"
)

const (
	onboardingCompletedKeyPrefix = "onboarding_completed:"
	demoSeedIDsKeyPrefix         = "demo_seed_ids:"
)

type demoSeedRecord struct {
	AccountIDs []string `json:"account_ids"`
}

func (s *Server) handleCFOBriefing(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ctx := r.Context()
	now := time.Now().UTC()
	curMonth := now.Format("2006-01")
	prevMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0).Format("2006-01")

	accounts, _ := s.store.ListAccounts(ctx)
	var netWorth int64
	for _, a := range accounts {
		if a.IncludeInNetWorth {
			netWorth += a.ApplyOwnership(a.CurrentBalanceCents)
		}
	}
	curInc, curExp, _ := s.store.MonthlyCashFlow(ctx, curMonth)
	prevInc, prevExp, _ := s.store.MonthlyCashFlow(ctx, prevMonth)
	savingsRate := 0.0
	if curInc > 0 {
		savingsRate = math.Round((float64(curInc-curExp)/float64(curInc))*1000) / 10
	}
	uncat, _ := s.store.CountUncategorizedTransactions(ctx)
	unhealthy, _ := s.store.CountUnhealthyConnections(ctx)

	var tlhCount int
	var tlhLossCents int64
	var cashSweepCents int64
	if holdings, err := s.store.ListLatestHoldings(ctx); err == nil {
		overrides := s.loadCostBasisOverrides(ctx)
		accMap := make(map[string]domain.Account, len(accounts))
		for _, a := range accounts {
			accMap[a.ID] = a
		}
		enrichHoldings(holdings, overrides, nil, nil, accMap)
		for _, h := range holdings {
			if h.AccountSubtype == "brokerage" || classifyTaxBucket(h.AccountSubtype) == "taxable" {
				if h.AssetClass == "cash" {
					cashSweepCents += h.MarketValueCents
				}
				if h.CostBasisCents != nil && h.MarketValueCents < *h.CostBasisCents-50_000 {
					tlhCount++
					tlhLossCents += (*h.CostBasisCents - h.MarketValueCents)
				}
			}
		}
	}

	var retSuccessPct float64
	if snap, err := s.buildRetirementSnapshot(ctx, user.ID, ""); err == nil {
		prof, _ := s.loadRetirementProfile(ctx, user.ID, snap)
		plan := retirement.Evaluate(snap, prof)
		retSuccessPct = plan.MonteCarlo.SuccessRatePct
	}

	highlights := make([]string, 0, 5)
	highlights = append(highlights, fmt.Sprintf("Savings rate this month: %.1f%% ($%d in vs $%d out)", savingsRate, curInc/100, curExp/100))
	if uncat > 0 {
		highlights = append(highlights, fmt.Sprintf("%d uncategorized transaction(s) ready in Ledger review", uncat))
	}
	if unhealthy > 0 {
		highlights = append(highlights, fmt.Sprintf("%d bank connection(s) need attention", unhealthy))
	}
	if tlhCount > 0 {
		highlights = append(highlights, fmt.Sprintf("%d tax-loss harvesting candidate(s) totaling $%d unrealized loss", tlhCount, tlhLossCents/100))
	}
	if cashSweepCents >= 500_000 {
		highlights = append(highlights, fmt.Sprintf("$%d sitting in taxable cash sweep — review yield & state-tax-exempt Treasuries", cashSweepCents/100))
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"month":                   curMonth,
		"prior_month":             prevMonth,
		"net_worth_cents":         netWorth,
		"income_cents":            curInc,
		"expense_cents":           curExp,
		"prior_income_cents":      prevInc,
		"prior_expense_cents":     prevExp,
		"savings_rate_pct":        savingsRate,
		"uncategorized_count":     uncat,
		"unhealthy_connections":   unhealthy,
		"tlh_candidate_count":     tlhCount,
		"tlh_loss_cents":          tlhLossCents,
		"taxable_cash_cents":      cashSweepCents,
		"retirement_success_pct":  retSuccessPct,
		"highlights":              highlights,
	})
}

func (s *Server) handleOnboardingStatus(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ctx := r.Context()
	accounts, _ := s.store.ListAccounts(ctx)
	var done struct {
		Completed bool `json:"completed"`
	}
	_, _, _ = store.LoadSettingJSON(ctx, s.store, onboardingCompletedKeyPrefix+user.ID, &done)
	var seed demoSeedRecord
	_, hasSeed, _ := store.LoadSettingJSON(ctx, s.store, demoSeedIDsKeyPrefix+user.ID, &seed)

	writeJSON(w, http.StatusOK, map[string]any{
		"account_count": len(accounts),
		"completed":     done.Completed || len(accounts) > 0,
		"has_demo_data": hasSeed && len(seed.AccountIDs) > 0,
	})
}

func (s *Server) handleOnboardingComplete(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	_ = store.SetSettingJSON(r.Context(), s.store, onboardingCompletedKeyPrefix+user.ID, map[string]bool{"completed": true})
	writeJSON(w, http.StatusOK, map[string]any{"completed": true})
}

func (s *Server) handleSeedDemo(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ctx := r.Context()
	var existing demoSeedRecord
	if _, ok, _ := store.LoadSettingJSON(ctx, s.store, demoSeedIDsKeyPrefix+user.ID, &existing); ok && len(existing.AccountIDs) > 0 {
		writeJSON(w, http.StatusOK, map[string]any{"seeded": true, "already_present": true, "accounts_created": len(existing.AccountIDs)})
		return
	}

	chk := &domain.Account{ID: domain.NewID(), Name: "Demo Checking", Type: "depository", Subtype: "checking", Currency: "USD", CurrentBalanceCents: 1850000, IncludeInNetWorth: true, IncludeInBudget: true}
	hysa := &domain.Account{ID: domain.NewID(), Name: "Demo High-Yield Savings", Type: "depository", Subtype: "savings", Currency: "USD", CurrentBalanceCents: 4200000, IncludeInNetWorth: true, IncludeInBudget: false}
	cc := &domain.Account{ID: domain.NewID(), Name: "Demo Rewards Card", Type: "credit", Subtype: "credit card", Currency: "USD", CurrentBalanceCents: -234000, IncludeInNetWorth: true, IncludeInBudget: true}
	brok := &domain.Account{ID: domain.NewID(), Name: "Demo Taxable Brokerage", Type: "investment", Subtype: "brokerage", Currency: "USD", CurrentBalanceCents: 18500000, IncludeInNetWorth: true, IncludeInBudget: false}
	k401 := &domain.Account{ID: domain.NewID(), Name: "Demo 401(k)", Type: "investment", Subtype: "401k", Currency: "USD", CurrentBalanceCents: 31000000, IncludeInNetWorth: true, IncludeInBudget: false}

	accs := []*domain.Account{chk, hysa, cc, brok, k401}
	ids := make([]string, 0, len(accs))
	for _, a := range accs {
		if err := s.store.CreateAccount(ctx, a); err == nil {
			ids = append(ids, a.ID)
			_, _ = s.store.RecordBalanceSnapshot(ctx, a.ID, domain.TodayISO(), a.CurrentBalanceCents, "manual")
		}
	}

	now := time.Now().UTC()
	demoTxns := []domain.Transaction{
		{AccountID: chk.ID, Date: now.AddDate(0, 0, -2).Format("2006-01-02"), AmountCents: 480000, OriginalDescription: "PAYROLL DIRECT DEPOSIT", DisplayName: "Employer Payroll", Status: "posted", Type: "income", IsManual: true},
		{AccountID: chk.ID, Date: now.AddDate(0, 0, -5).Format("2006-01-02"), AmountCents: -220000, OriginalDescription: "MORTGAGE SERVICING", DisplayName: "Home Mortgage", Status: "posted", Type: "expense", IsManual: true},
		{AccountID: cc.ID, Date: now.AddDate(0, 0, -1).Format("2006-01-02"), AmountCents: -16450, OriginalDescription: "WHOLEFDS #102", DisplayName: "Whole Foods Market", Status: "posted", Type: "expense", IsManual: true},
		{AccountID: cc.ID, Date: now.AddDate(0, 0, -3).Format("2006-01-02"), AmountCents: -6820, OriginalDescription: "AMZN MKTP US*DEMO", DisplayName: "Amazon", Status: "posted", Type: "expense", IsManual: true},
		{AccountID: cc.ID, Date: now.AddDate(0, 0, -4).Format("2006-01-02"), AmountCents: -5400, OriginalDescription: "TRADER JOE S #12", DisplayName: "Trader Joe's", Status: "posted", Type: "expense", IsManual: true},
	}
	for i := range demoTxns {
		_ = s.store.CreateTransaction(ctx, &demoTxns[i])
	}

	_ = store.SetSettingJSON(ctx, s.store, demoSeedIDsKeyPrefix+user.ID, demoSeedRecord{AccountIDs: ids})
	_ = store.SetSettingJSON(ctx, s.store, onboardingCompletedKeyPrefix+user.ID, map[string]bool{"completed": true})
	writeJSON(w, http.StatusOK, map[string]any{"seeded": true, "accounts_created": len(ids)})
}

func (s *Server) handleClearDemo(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ctx := r.Context()
	var seed demoSeedRecord
	_, _, _ = store.LoadSettingJSON(ctx, s.store, demoSeedIDsKeyPrefix+user.ID, &seed)
	removed := 0
	for _, id := range seed.AccountIDs {
		if err := s.store.DeleteAccount(ctx, id); err == nil {
			removed++
		}
	}
	_ = store.SetSettingJSON(ctx, s.store, demoSeedIDsKeyPrefix+user.ID, demoSeedRecord{})
	writeJSON(w, http.StatusOK, map[string]any{"cleared": true, "accounts_removed": removed})
}
