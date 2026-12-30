package api

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"money/internal/domain"
	"money/internal/taxprofile"
)

func (s *Server) buildDashboardMissingInfo(ctx context.Context, userID string, accounts []domain.Account) []domain.MissingInfoItem {
	items := make([]domain.MissingInfoItem, 0)

	linkedLoanIDs := make(map[string]bool)
	for _, a := range accounts {
		if a.Type == "asset" && a.LinkedLiabilityAccountID != nil && *a.LinkedLiabilityAccountID != "" {
			linkedLoanIDs[*a.LinkedLiabilityAccountID] = true
		}
	}

	hasInv := false
	loanIDs := make([]string, 0)
	for _, a := range accounts {
		if a.Type == "investment" {
			hasInv = true
		}
		if (a.Type == "loan" || a.Type == "liability") && a.CurrentBalanceCents != 0 {
			subLower := strings.ToLower(a.Subtype)
			if linkedLoanIDs[a.ID] || strings.Contains(subLower, "mortgage") {
				loanIDs = append(loanIDs, a.ID)
			}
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
				Detail:      "Add your US state to calculate accurate state tax savings on cash sweeps, taxable bonds, tax-loss harvesting, YTD investment taxes, and retirement projections.",
				Impacts:     "Cash Sweep · Bonds · TLH · YTD Tax · Retirement",
				ActionLabel: "Set State",
				ActionKind:  "tax_profile",
			})
		}
	}

	// 2. Missing cost basis on non-cash investment holdings (high)
	if hasInv {
		if holdings, err := s.store.ListLatestHoldings(ctx); err == nil && len(holdings) > 0 {
			overrides := make(map[string]int64)
			if rawOv, err := s.store.GetAppSetting(ctx, costBasisOverridesKey); err == nil && rawOv != "" {
				_ = json.Unmarshal([]byte(rawOv), &overrides)
			}
			missingCB := 0
			for _, h := range holdings {
				if h.MarketValueCents <= 100 || h.SecurityType == "cash" || h.AssetClass == "cash" {
					continue
				}
				ovKey := h.AccountID + ":" + h.SecurityID
				if ovCents, ok := overrides[ovKey]; ok && ovCents > 0 {
					continue
				}
				if h.CostBasisCents != nil && *h.CostBasisCents > 0 {
					continue
				}
				missingCB++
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
		if raw, err := s.store.GetAppSetting(ctx, retirementProfileKeyPrefix+userID); err == nil && strings.TrimSpace(raw) != "" {
			var probe struct {
				BirthDate string `json:"birth_date"`
			}
			if json.Unmarshal([]byte(raw), &probe) == nil && strings.TrimSpace(probe.BirthDate) != "" {
				hasDOB = true
			}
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
