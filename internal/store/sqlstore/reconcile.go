package sqlstore

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cashcache/internal/domain"
)

func isPaymentOrTransferHint(accType, desc string) bool {
	if accType == "credit" || accType == "investment" {
		return true
	}
	low := strings.ToLower(desc)
	for _, kw := range []string{"payment", "autopay", "transfer", "ach", "epay", "thank you", "credit crd", "brokerage"} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

// LinkTransfers finds opposite-sign transactions of equal amount across distinct owned accounts
// within ±3 days (or ±5 days for credit card / investment / payment-hinted pairs) and links them
// as transfers so they don't distort spending/income metrics.
func (s *Store) LinkTransfers(ctx context.Context) (int, error) {
	cutoff := time.Now().UTC().AddDate(0, 0, -45).Format("2006-01-02")
	rows, err := s.queryRead(ctx, `
		SELECT t.id, t.account_id, a.type, t.date, t.amount_cents, t.display_name
		FROM transactions t
		JOIN accounts a ON a.id = t.account_id
		WHERE t.status != 'removed'
		  AND t.transfer_pair_id IS NULL
		  AND t.user_modified_at IS NULL
		  AND t.amount_cents != 0
		  AND t.date >= ?
		ORDER BY t.date ASC, t.id ASC`, cutoff)
	if err != nil {
		return 0, fmt.Errorf("query transfer candidates: %w", err)
	}
	defer rows.Close()

	type cand struct {
		id      string
		accID   string
		accType string
		desc    string
		date    time.Time
		amount  int64
		matched bool
	}
	cands := make([]cand, 0)
	for rows.Next() {
		var c cand
		var dateStr string
		if err := rows.Scan(&c.id, &c.accID, &c.accType, &dateStr, &c.amount, &c.desc); err != nil {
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
			maxDays := 3.0
			if isPaymentOrTransferHint(cands[i].accType, cands[i].desc) || isPaymentOrTransferHint(cands[j].accType, cands[j].desc) {
				maxDays = 5.0
			}
			if diffDays > maxDays {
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

// FindTransferSuggestions finds unlinked opposite-sign pairs across distinct accounts within ±5 days
// (including user-modified rows) for user confirmation in the Review Queue.
func (s *Store) FindTransferSuggestions(ctx context.Context, lookbackDays int) ([]domain.TransferSuggestion, error) {
	if lookbackDays <= 0 {
		lookbackDays = 60
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -lookbackDays).Format("2006-01-02")
	rows, err := s.queryRead(ctx, `
		SELECT t.id, t.account_id, a.name, a.type, t.date, t.amount_cents, t.display_name
		FROM transactions t
		JOIN accounts a ON a.id = t.account_id
		WHERE t.status != 'removed'
		  AND t.transfer_pair_id IS NULL
		  AND t.amount_cents != 0
		  AND t.date >= ?
		ORDER BY t.date DESC, t.id ASC`, cutoff)
	if err != nil {
		return nil, fmt.Errorf("query transfer suggestions: %w", err)
	}
	defer rows.Close()

	type cand struct {
		id      string
		accID   string
		accName string
		accType string
		dateStr string
		date    time.Time
		amount  int64
		desc    string
		used    bool
	}
	cands := make([]cand, 0)
	for rows.Next() {
		var c cand
		if err := rows.Scan(&c.id, &c.accID, &c.accName, &c.accType, &c.dateStr, &c.amount, &c.desc); err != nil {
			return nil, err
		}
		d, err := time.Parse("2006-01-02", c.dateStr)
		if err != nil {
			continue
		}
		c.date = d
		cands = append(cands, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]domain.TransferSuggestion, 0)
	for i := range cands {
		if cands[i].used {
			continue
		}
		for j := i + 1; j < len(cands); j++ {
			if cands[j].used || cands[i].accID == cands[j].accID || cands[i].amount != -cands[j].amount {
				continue
			}
			diff := cands[i].date.Sub(cands[j].date).Hours() / 24
			if diff < 0 {
				diff = -diff
			}
			if diff > 5 {
				continue
			}
			days := int(diff + 0.5)
			hint := isPaymentOrTransferHint(cands[i].accType, cands[i].desc) || isPaymentOrTransferHint(cands[j].accType, cands[j].desc)
			conf := "medium"
			reason := "Matching opposite amounts across accounts"
			if hint && days <= 3 {
				conf = "high"
				if cands[i].accType == "credit" || cands[j].accType == "credit" {
					reason = "Likely credit card payment"
				} else if cands[i].accType == "investment" || cands[j].accType == "investment" {
					reason = "Likely brokerage contribution/transfer"
				} else {
					reason = "Likely account transfer"
				}
			}
			amt := cands[i].amount
			if amt < 0 {
				amt = -amt
			}
			cands[i].used = true
			cands[j].used = true
			out = append(out, domain.TransferSuggestion{
				TransactionID1: cands[i].id,
				TransactionID2: cands[j].id,
				AccountName1:   cands[i].accName,
				AccountName2:   cands[j].accName,
				Description1:   cands[i].desc,
				Description2:   cands[j].desc,
				Date1:          cands[i].dateStr,
				Date2:          cands[j].dateStr,
				AmountCents:    amt,
				DaysApart:      days,
				Confidence:     conf,
				Reason:         reason,
			})
			break
		}
	}
	return out, nil
}

// LinkTransferPair explicitly pairs two transactions as opposite legs of a transfer.
func (s *Store) LinkTransferPair(ctx context.Context, txnID1, txnID2 string) error {
	if txnID1 == "" || txnID2 == "" || txnID1 == txnID2 {
		return fmt.Errorf("two distinct transaction IDs are required")
	}
	now := domain.NowUTC()
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	r1, err := s.txExec(ctx, tx,
		`UPDATE transactions SET transfer_pair_id = ?, type = 'transfer', user_modified_at = ?, reviewed_at = COALESCE(reviewed_at, ?), updated_at = ? WHERE id = ?`,
		txnID2, now, now, now, txnID1,
	)
	if err != nil {
		return err
	}
	r2, err := s.txExec(ctx, tx,
		`UPDATE transactions SET transfer_pair_id = ?, type = 'transfer', user_modified_at = ?, reviewed_at = COALESCE(reviewed_at, ?), updated_at = ? WHERE id = ?`,
		txnID1, now, now, now, txnID2,
	)
	if err != nil {
		return err
	}
	n1, _ := r1.RowsAffected()
	n2, _ := r2.RowsAffected()
	if n1 == 0 || n2 == 0 {
		return fmt.Errorf("transaction not found")
	}
	return tx.Commit()
}

// UnlinkTransferPair unlinks a transfer pair and restores expense/income type based on amount sign.
func (s *Store) UnlinkTransferPair(ctx context.Context, txnID string) error {
	var pairID *string
	if err := s.queryRowRead(ctx, `SELECT transfer_pair_id FROM transactions WHERE id = ?`, txnID).Scan(&pairID); err != nil {
		return err
	}
	now := domain.NowUTC()
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := s.txExec(ctx, tx,
		`UPDATE transactions SET transfer_pair_id = NULL, type = CASE WHEN amount_cents > 0 THEN 'income' ELSE 'expense' END, user_modified_at = ?, updated_at = ? WHERE id = ?`,
		now, now, txnID,
	); err != nil {
		return err
	}
	if pairID != nil && *pairID != "" {
		if _, err := s.txExec(ctx, tx,
			`UPDATE transactions SET transfer_pair_id = NULL, type = CASE WHEN amount_cents > 0 THEN 'income' ELSE 'expense' END, user_modified_at = ?, updated_at = ? WHERE id = ?`,
			now, now, *pairID,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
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
		func() {
			defer rows.Close()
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
		}()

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
