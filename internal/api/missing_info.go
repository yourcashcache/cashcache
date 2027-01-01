package api

import (
	"context"
	"fmt"
	"strings"

	"cashcache/internal/domain"
	"cashcache/internal/store"
	"cashcache/internal/taxprofile"
)

// collectMortgageAccounts identifies linked property-to-loan mappings and returns
// active mortgage accounts (non-zero loan/liability accounts that are linked to an
// asset account or whose subtype contains "mortgage").
func collectMortgageAccounts(accounts []domain.Account) (mortgages []domain.Account, linkedLoanIDs map[string]bool, linkedProps map[string]domain.Account) {
	linkedLoanIDs = make(map[string]bool)
	linkedProps = make(map[string]domain.Account)
	for _, a := range accounts {
		if a.Type == "asset" && a.LinkedLiabilityAccountID != nil && *a.LinkedLiabilityAccountID != "" {
			id := *a.LinkedLiabilityAccountID
			linkedLoanIDs[id] = true
			if _, exists := linkedProps[id]; !exists {
				linkedProps[id] = a
			}
		}
	}
	mortgages = make([]domain.Account, 0)
	for _, a := range accounts {
		if (a.Type == "loan" || a.Type == "liability") && a.CurrentBalanceCents != 0 {
			subLower := strings.ToLower(a.Subtype)
			if linkedLoanIDs[a.ID] || strings.Contains(subLower, "mortgage") {
				mortgages = append(mortgages, a)
			}
		}
	}
	return mortgages, linkedLoanIDs, linkedProps
}

func (s *Server) buildDashboardMissingInfo(ctx context.Context, userID string, accounts []domain.Account) []domain.MissingInfoItem {
	items := make([]domain.MissingInfoItem, 0)

	mortgages, _, _ := collectMortgageAccounts(accounts)
	loanIDs := make([]string, 0, len(mortgages))
	for _, m := range mortgages {
		loanIDs = append(loanIDs, m.ID)
	}

	hasInv := false
	for _, a := range accounts {
		if a.Type == "investment" {
			hasInv = true
			break
		}
	}

	// 1. Missing US state (high)
	if len(accounts) > 0 || hasInv {
		tp, _ := s.loadTaxProfile(ctx, userID)
		resolved := taxprofile.Resolve(tp)
		if !resolved.StateConfigured {
			items = append(items, domain.MissingInfoItem{
				ID:          "missing_state",
				Severity:    "high",
				Title:       "US state not set",
				Detail:      "Add your US state to calculate accurate state tax savings on cash sweeps, taxable bonds, tax-loss harvesting, YTD investment taxes, retirement projections, and pre-Medicare ACA premiums.",
				Impacts:     "Cash Sweep · Bonds · TLH · YTD Tax · Retirement · Pre-Medicare ACA",
				ActionLabel: "Set State",
				ActionKind:  "tax_profile",
			})
		}
	}

	// 2. Missing cost basis on non-cash investment holdings (high)
	if hasInv {
		if holdings, err := s.store.ListLatestHoldings(ctx); err == nil && len(holdings) > 0 {
			overrides := s.loadCostBasisOverrides(ctx)
			enrichHoldings(holdings, overrides, nil, nil, nil)
			missingCB := 0
			for _, h := range holdings {
				if h.MarketValueCents > 100 && h.CostBasisSource == "missing" {
					missingCB++
				}
			}
			if missingCB > 0 {
				items = append(items, domain.MissingInfoItem{
					ID:          "missing_cost_basis",
					Severity:    "high",
					Title:       fmt.Sprintf("%d holding%s missing cost basis", missingCB, pluralS(missingCB)),
					Detail:      "Add manual cost basis for positions where your brokerage omits tax lots (e.g., RSU awards or 401(k) trusts).",
					Impacts:     "Unrealized Gains · TLH · Charitable Lots · YoC",
					ActionLabel: "Fix in Holdings",
					ActionKind:  "investments_holdings",
					Count:       missingCB,
				})
			}
		}
	}

	// 3. Missing mortgage terms (medium)
	if len(loanIDs) > 0 && s.mortgage != nil {
		savedProfiles := s.mortgage.ListSavedProfiles(ctx, loanIDs)
		missingMort := 0
		for _, id := range loanIDs {
			if _, ok := savedProfiles[id]; !ok {
				missingMort++
			}
		}
		if missingMort > 0 {
			items = append(items, domain.MissingInfoItem{
				ID:          "missing_mortgage_terms",
				Severity:    "medium",
				Title:       fmt.Sprintf("%d mortgage%s missing loan terms", missingMort, pluralS(missingMort)),
				Detail:      "Save your interest rate, payment, and maturity date for accurate payoff timelines, refinance checks, and retirement cash flow.",
				Impacts:     "Payoff Timeline · Refinance · Retirement Cash Flow",
				ActionLabel: "Add Loan Terms",
				ActionKind:  "accounts",
				Count:       missingMort,
			})
		}
	}

	// 4. Missing birthday for retirement milestones (low)
	if hasInv && userID != "" {
		hasDOB := false
		if probe, ok, err := store.GetSettingJSON[struct {
			BirthDate string `json:"birth_date"`
		}](ctx, s.store, retirementProfileKeyPrefix+userID); err == nil && ok && strings.TrimSpace(probe.BirthDate) != "" {
			hasDOB = true
		}
		if !hasDOB {
			items = append(items, domain.MissingInfoItem{
				ID:          "missing_birth_date",
				Severity:    "low",
				Title:       "Add birthday for retirement milestones",
				Detail:      "Your birth date powers exact IRS catch-up years, SECURE 2.0 RMD age (72/73/75), and Social Security full retirement age.",
				Impacts:     "IRS Catch-Ups · RMD Age · Social Security FRA",
				ActionLabel: "Open Retirement",
				ActionKind:  "goals_retirement",
			})
		}
	}

	if len(items) == 0 {
		return nil
	}
	return items
}
