package sqlstore

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cashcache/internal/domain"
)

// LinkTransfers finds opposite-sign transactions of equal amount across distinct owned accounts
// within ±3 days and links them as transfers so they don't distort spending/income metrics.
func (s *Store) LinkTransfers(ctx context.Context) (int, error) {
	cutoff := time.Now().UTC().AddDate(0, 0, -45).Format("2006-01-02")
	rows, err := s.queryRead(ctx, `
		SELECT id, account_id, date, amount_cents
		FROM transactions
		WHERE status != 'removed'
		  AND transfer_pair_id IS NULL
		  AND user_modified_at IS NULL
		  AND amount_cents != 0
		  AND date >= ?
		ORDER BY date ASC, id ASC`, cutoff)
	if err != nil {
		return 0, fmt.Errorf("query transfer candidates: %w", err)
	}
	defer rows.Close()

	type cand struct {
		id      string
		accID   string
		date    time.Time
		amount  int64
		matched bool
	}
	cands := make([]cand, 0)
	for rows.Next() {
		var c cand
		var dateStr string
		if err := rows.Scan(&c.id, &c.accID, &dateStr, &c.amount); err != nil {
			return 0, err
		}
		d, err := time.Parse("2006-01-02", dateStr)
		if err != nil {
			continue
		}
		c.date = d
		cands = append(cands, c)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	now := domain.NowUTC()
	pairs := 0
	for i := range cands {
		if cands[i].matched {
			continue
		}
		for j := i + 1; j < len(cands); j++ {
			if cands[j].matched {
				continue
			}
			if cands[i].accID == cands[j].accID {
				continue
			}
			if cands[i].amount != -cands[j].amount {
				continue
			}
			diffDays := cands[j].date.Sub(cands[i].date).Hours() / 24
			if diffDays < 0 {
				diffDays = -diffDays
			}
			if diffDays > 3 {
				continue
			}
			cands[i].matched = true
			cands[j].matched = true
			_, err1 := s.execWrite(ctx,
				`UPDATE transactions SET transfer_pair_id = ?, type = 'transfer', updated_at = ? WHERE id = ?`,
				cands[j].id, now, cands[i].id,
			)
			_, err2 := s.execWrite(ctx,
				`UPDATE transactions SET transfer_pair_id = ?, type = 'transfer', updated_at = ? WHERE id = ?`,
				cands[i].id, now, cands[j].id,
			)
			if err1 == nil && err2 == nil {
				pairs++
			}
			break
		}
	}
	return pairs, nil
}

// ReconcileRecurringMatches matches newly synced transactions against active non-auto-post recurring rules.
func (s *Store) ReconcileRecurringMatches(ctx context.Context, today string, nextDateFn func(domain.RecurringRule, string) (string, error)) (int, error) {
	todayTime, err := time.Parse("2006-01-02", today)
	if err != nil {
		todayTime = time.Now().UTC()
	}
	minDue := todayTime.AddDate(0, 0, -14).Format("2006-01-02")
	maxDue := todayTime.AddDate(0, 0, 7).Format("2006-01-02")

	rules, err := s.ListRecurringRules(ctx)
	if err != nil {
		return 0, err
	}

	matched := 0
	for _, rule := range rules {
		if !rule.IsActive || rule.AutoPost {
			continue
		}
		if rule.NextDueDate < minDue || rule.NextDueDate > maxDue {
			continue
		}
		dueTime, err := time.Parse("2006-01-02", rule.NextDueDate)
		if err != nil {
			continue
		}
		windowStart := dueTime.AddDate(0, 0, -5).Format("2006-01-02")
		windowEnd := dueTime.AddDate(0, 0, 5).Format("2006-01-02")
		tol := rule.MatchAmountToleranceCents
		if tol < 0 {
			tol = -tol
		}
		pattern := strings.ToLower(strings.TrimSpace(rule.Name))
		if rule.MatchMerchantPattern != nil && strings.TrimSpace(*rule.MatchMerchantPattern) != "" {
			pattern = strings.ToLower(strings.TrimSpace(*rule.MatchMerchantPattern))
		}

		rows, err := s.queryRead(ctx, `
			SELECT id, amount_cents, original_description, COALESCE(merchant_name, ''), display_name
			FROM transactions
			WHERE account_id = ?
			  AND status = 'posted'
			  AND recurring_rule_id IS NULL
			  AND date >= ? AND date <= ?
			ORDER BY `+s.dateDiffExpr("date")+` ASC`,
			rule.AccountID, windowStart, windowEnd, rule.NextDueDate,
		)
		if err != nil {
			continue
		}
		var matchTxnID string
		for rows.Next() {
			var tid, origDesc, merch, disp string
			var amt int64
			if err := rows.Scan(&tid, &amt, &origDesc, &merch, &disp); err != nil {
				continue
			}
			diff := amt - rule.AmountCents
			if diff < 0 {
				diff = -diff
			}
			if diff > tol {
				continue
			}
			hay := strings.ToLower(origDesc + " " + merch + " " + disp)
			if pattern == "" || strings.Contains(hay, pattern) {
				matchTxnID = tid
				break
			}
		}
		rows.Close()

		if matchTxnID == "" {
			continue
		}

		now := domain.NowUTC()
		if _, err := s.execWrite(ctx,
			`UPDATE transactions SET recurring_rule_id = ?, updated_at = ? WHERE id = ?`,
			rule.ID, now, matchTxnID,
		); err != nil {
			continue
		}
		occ := &domain.RecurringOccurrence{
			RuleID:              rule.ID,
			DueDate:             rule.NextDueDate,
			ExpectedAmountCents: rule.AmountCents,
			Status:              "matched",
			TransactionID:       &matchTxnID,
		}
		if err := s.UpsertRecurringOccurrence(ctx, occ); err != nil {
			continue
		}
		if nextDateFn != nil {
			if nextDue, err := nextDateFn(rule, rule.NextDueDate); err == nil && nextDue != "" {
				rule.NextDueDate = nextDue
				_ = s.UpdateRecurringRule(ctx, &rule)
			}
		}
		matched++
	}
	return matched, nil
}
