package push

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cashcache/internal/categorizer"
	"cashcache/internal/domain"
	"cashcache/internal/recurring"
)

func (s *Service) subscribedUserIDs(ctx context.Context) []string {
	subs, err := s.store.ListAllPushSubscriptions(ctx)
	if err != nil || len(subs) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(subs))
	out := make([]string, 0, len(subs))
	for _, sub := range subs {
		if _, ok := seen[sub.UserID]; !ok {
			seen[sub.UserID] = struct{}{}
			out = append(out, sub.UserID)
		}
	}
	return out
}

func (s *Service) sendDeduped(ctx context.Context, userID, dedupKey, kind string, full, redacted Payload) {
	exists, err := s.store.HasSentNotification(ctx, dedupKey)
	if err != nil || exists {
		return
	}
	sent, _, err := s.SendToUser(ctx, userID, full, redacted, false)
	if err == nil && sent > 0 {
		_ = s.store.RecordSentNotification(ctx, dedupKey, kind)
	}
}

// NotifyAfterSync evaluates sync errors, large newly synced transactions, and new uncategorized counts.
func (s *Service) NotifyAfterSync(
	ctx context.Context,
	conn *domain.ProviderConnection,
	addedTxnIDs []string,
	isIncremental bool,
	syncErr string,
	needsReauth bool,
) {
	userIDs := s.subscribedUserIDs(ctx)
	if len(userIDs) == 0 {
		return
	}

	now := s.now()
	today := now.Format("2006-01-02")
	cutoff14 := now.AddDate(0, 0, -14).Format("2006-01-02")

	var addedTxns []*domain.Transaction
	accNames := make(map[string]string)
	if isIncremental && len(addedTxnIDs) > 0 && len(addedTxnIDs) <= 25 {
		if accs, err := s.store.ListAccounts(ctx); err == nil {
			for _, a := range accs {
				accNames[a.ID] = a.Name
			}
		}
		for _, id := range addedTxnIDs {
			t, err := s.store.GetTransaction(ctx, id)
			if err != nil || t == nil {
				continue
			}
			addedTxns = append(addedTxns, t)
		}
	}

	for _, userID := range userIDs {
		prefs, err := s.GetPrefs(ctx, userID)
		if err != nil || !prefs.Enabled || isInQuietHours(prefs, now) {
			continue
		}

		// 1. Sync error / re-auth required
		if (syncErr != "" || needsReauth) && prefs.SyncErrorsEnabled {
			body := fmt.Sprintf("%s sync failed. Open CashCache to check status.", conn.InstitutionName)
			if needsReauth {
				body = fmt.Sprintf("%s requires re-authentication.", conn.InstitutionName)
			}
			s.sendDeduped(
				ctx,
				userID,
				userID+":sync_err:"+conn.ID+":"+today,
				"sync_error",
				Payload{
					Title: "Bank Connection Needs Attention",
					Body:  body,
					URL:   "/connections",
					Tag:   "sync-err-" + conn.ID,
					Kind:  "sync_error",
				},
				Payload{
					Title: "CashCache",
					Body:  "A bank connection needs attention. Open CashCache to review.",
					URL:   "/connections",
					Tag:   "sync-err-" + conn.ID,
					Kind:  "sync_error",
				},
			)
		}

		if len(addedTxns) == 0 {
			continue
		}

		// 2. Large Transactions (cap individual buzzes at 3 per sync)
		if prefs.LargeTransactionEnabled && prefs.LargeTransactionCents > 0 {
			matches := make([]*domain.Transaction, 0)
			for _, t := range addedTxns {
				if t.Type == "transfer" || t.Status == "removed" || t.Date < cutoff14 {
					continue
				}
				if prefs.LargeTransactionDirection == "outflows" && t.AmountCents >= 0 {
					continue
				}
				absAmt := t.AmountCents
				if absAmt < 0 {
					absAmt = -absAmt
				}
				if absAmt < prefs.LargeTransactionCents {
					continue
				}
				dedupKey := userID + ":large_txn:" + t.ID
				if exists, err := s.store.HasSentNotification(ctx, dedupKey); err != nil || exists {
					continue
				}
				matches = append(matches, t)
			}

			if len(matches) > 3 {
				summaryKey := userID + ":large_txn_batch:" + conn.ID + ":" + today + ":" + matches[0].ID
				sent, _, err := s.SendToUser(
					ctx,
					userID,
					Payload{
						Title: "Large Transactions",
						Body:  fmt.Sprintf("%d large transactions were recorded.", len(matches)),
						URL:   "/transactions",
						Tag:   "large-txn-batch",
						Kind:  "large_transaction",
					},
					Payload{
						Title: "CashCache — Large Transactions",
						Body:  "Multiple large transactions were recorded. Open CashCache to review.",
						URL:   "/transactions",
						Tag:   "large-txn-batch",
						Kind:  "large_transaction",
					},
					false,
				)
				if err == nil && sent > 0 {
					_ = s.store.RecordSentNotification(ctx, summaryKey, "large_transaction")
					for _, t := range matches {
						_ = s.store.RecordSentNotification(ctx, userID+":large_txn:"+t.ID, "large_transaction")
					}
				}
			} else {
				for _, t := range matches {
					absAmt := t.AmountCents
					if absAmt < 0 {
						absAmt = -absAmt
					}
					verb := "Deposit"
					if t.AmountCents < 0 {
						verb = "Charge"
					}
					accName := accNames[t.AccountID]
					body := fmt.Sprintf("$%.2f %s at %s", float64(absAmt)/100.0, strings.ToLower(verb), t.DisplayName)
					if accName != "" {
						body = fmt.Sprintf("$%.2f at %s (%s)", float64(absAmt)/100.0, t.DisplayName, accName)
					}
					s.sendDeduped(
						ctx,
						userID,
						userID+":large_txn:"+t.ID,
						"large_transaction",
						Payload{
							Title: "Large Transaction",
							Body:  body,
							URL:   "/transactions",
							Tag:   "large-txn-" + t.ID,
							Kind:  "large_transaction",
						},
						Payload{
							Title: "CashCache — Large Transaction",
							Body:  "A large transaction was recorded. Open CashCache to review.",
							URL:   "/transactions",
							Tag:   "large-txn-" + t.ID,
							Kind:  "large_transaction",
						},
					)
				}
			}
		}

		// 3. New Uncategorized Transactions digest (at most once per day)
		if prefs.UncategorizedEnabled {
			uncatCount := 0
			for _, t := range addedTxns {
				if t.Type == "transfer" || t.Status == "removed" {
					continue
				}
				if t.CategoryID == nil || *t.CategoryID == "" {
					uncatCount++
				}
			}
			if uncatCount >= prefs.UncategorizedMinCount {
				msg := fmt.Sprintf("%d new transaction(s) ready to categorize.", uncatCount)
				s.sendDeduped(
					ctx,
					userID,
					userID+":uncat:"+today,
					"uncategorized",
					Payload{
						Title: "Uncategorized Transactions",
						Body:  msg,
						URL:   "/transactions?category=uncategorized",
						Tag:   "uncategorized-" + today,
						Kind:  "uncategorized",
					},
					Payload{
						Title: "CashCache — Review Transactions",
						Body:  msg,
						URL:   "/transactions?category=uncategorized",
						Tag:   "uncategorized-" + today,
						Kind:  "uncategorized",
					},
				)
			}
		}
	}
}

// RunScheduledChecks evaluates low projected balances, upcoming bills, duplicates, and recurring price hikes.
func (s *Service) RunScheduledChecks(ctx context.Context) {
	now := s.now()
	cutoff90 := now.AddDate(0, 0, -90).Format(time.RFC3339)
	_ = s.store.PruneSentNotifications(ctx, cutoff90)

	userIDs := s.subscribedUserIDs(ctx)
	if len(userIDs) == 0 {
		return
	}

	today := now.Format("2006-01-02")
	end90 := now.AddDate(0, 0, 90).Format("2006-01-02")
	since35 := now.AddDate(0, 0, -35).Format("2006-01-02")

	accounts, err := s.store.ListAccounts(ctx)
	if err != nil {
		return
	}
	rules, _ := s.store.ListRecurringRules(ctx)
	occs, _ := s.store.ListRecurringOccurrences(ctx, today, end90)
	recentTxns, _, _ := s.store.ListTransactions(ctx, domain.TransactionFilter{StartDate: since35, Limit: 300})

	cutoff14 := now.AddDate(0, 0, -14).Format("2006-01-02")

	for _, userID := range userIDs {
		prefs, err := s.GetPrefs(ctx, userID)
		if err != nil || !prefs.Enabled || isInQuietHours(prefs, now) {
			continue
		}

		// Compute projections only if low balance or upcoming bills are enabled.
		if prefs.LowBalanceEnabled || prefs.UpcomingBillsEnabled {
			horizon := prefs.LowBalanceDays
			if prefs.UpcomingBillsDays > horizon {
				horizon = prefs.UpcomingBillsDays
			}
			if horizon < 7 {
				horizon = 7
			}
			proj := recurring.ProjectBalances(accounts, rules, occs, today, horizon)

			if prefs.LowBalanceEnabled {
				projLow := recurring.ProjectBalances(accounts, rules, occs, today, prefs.LowBalanceDays)
				for _, ap := range projLow.AccountProjections {
					if ap.AccountType != "depository" {
						continue
					}
					if ap.LowestBalanceCents < prefs.LowBalanceCents && ap.LowestBalanceCents < ap.CurrentBalance {
						s.sendDeduped(
							ctx,
							userID,
							userID+":low_bal:"+ap.AccountID+":"+ap.LowestBalanceDate,
							"low_balance",
							Payload{
								Title: fmt.Sprintf("Low Balance Risk: %s", ap.AccountName),
								Body:  fmt.Sprintf("Projected to dip to $%.2f on %s", float64(ap.LowestBalanceCents)/100.0, ap.LowestBalanceDate),
								URL:   "/recurring",
								Tag:   "low-bal-" + ap.AccountID,
								Kind:  "low_balance",
							},
							Payload{
								Title: "CashCache — Balance Alert",
								Body:  "An account is projected to dip below your threshold.",
								URL:   "/recurring",
								Tag:   "low-bal-" + ap.AccountID,
								Kind:  "low_balance",
							},
						)
					}
				}
			}

			if prefs.UpcomingBillsEnabled {
				billCutoff := now.AddDate(0, 0, prefs.UpcomingBillsDays).Format("2006-01-02")
				for _, ev := range proj.UpcomingEvents {
					if ev.AmountCents >= 0 || ev.Type == "income" || ev.Status == "skipped" || ev.Status == "posted" {
						continue
					}
					if ev.DueDate < today || ev.DueDate > billCutoff {
						continue
					}
					s.sendDeduped(
						ctx,
						userID,
						userID+":bill:"+ev.RuleID+":"+ev.DueDate,
						"upcoming_bill",
						Payload{
							Title: fmt.Sprintf("Bill Due Soon: %s", ev.RuleName),
							Body:  fmt.Sprintf("$%.2f due on %s (%s)", float64(-ev.AmountCents)/100.0, ev.DueDate, ev.AccountName),
							URL:   "/recurring",
							Tag:   "bill-" + ev.RuleID + "-" + ev.DueDate,
							Kind:  "upcoming_bill",
						},
						Payload{
							Title: "CashCache — Upcoming Bill",
							Body:  "You have an upcoming bill due soon.",
							URL:   "/recurring",
							Tag:   "bill-" + ev.RuleID + "-" + ev.DueDate,
							Kind:  "upcoming_bill",
						},
					)
				}
			}
		}

		// Possible duplicate charges within 2 days in the last 14 days
		if prefs.DuplicatesEnabled {
			type seenDup struct {
				id     string
				date   time.Time
				amount int64
				accID  string
				norm   string
			}
			seen := make([]seenDup, 0)
			for _, t := range recentTxns {
				if t.AmountCents >= 0 || t.Type == "transfer" || t.Status == "removed" || t.Date < cutoff14 {
					continue
				}
				dt, err := time.Parse("2006-01-02", t.Date)
				if err != nil {
					continue
				}
				merch := ""
				if t.MerchantName != nil {
					merch = *t.MerchantName
				}
				norm := categorizer.NormalizeMerchant(merch, t.OriginalDescription)
				if norm == "" {
					continue
				}
				for _, prev := range seen {
					if prev.accID != t.AccountID || prev.amount != t.AmountCents || prev.norm != norm {
						continue
					}
					diff := prev.date.Sub(dt).Hours() / 24.0
					if diff < 0 {
						diff = -diff
					}
					if diff <= 2 {
						id1, id2 := prev.id, t.ID
						if id2 < id1 {
							id1, id2 = id2, id1
						}
						s.sendDeduped(
							ctx,
							userID,
							userID+":dup:"+id1+":"+id2,
							"duplicate",
							Payload{
								Title: "Possible Duplicate Charge",
								Body:  fmt.Sprintf("$%.2f at %s appeared twice", float64(-t.AmountCents)/100.0, t.DisplayName),
								URL:   "/transactions",
								Tag:   "dup-" + id1,
								Kind:  "duplicate",
							},
							Payload{
								Title: "CashCache — Review Transactions",
								Body:  "A possible duplicate charge was detected.",
								URL:   "/transactions",
								Tag:   "dup-" + id1,
								Kind:  "duplicate",
							},
						)
						break
					}
				}
				seen = append(seen, seenDup{id: t.ID, date: dt, amount: t.AmountCents, accID: t.AccountID, norm: norm})
			}
		}

		// Recurring bill price increases (>10% and >= $2 above expected)
		if prefs.PriceHikesEnabled {
			for _, rl := range rules {
				if !rl.IsActive || rl.AmountCents >= 0 {
					continue
				}
				pattern := strings.ToLower(strings.TrimSpace(rl.Name))
				if rl.MatchMerchantPattern != nil && strings.TrimSpace(*rl.MatchMerchantPattern) != "" {
					pattern = strings.ToLower(strings.TrimSpace(*rl.MatchMerchantPattern))
				}
				if len(pattern) < 3 {
					continue
				}
				expected := -rl.AmountCents
				for _, t := range recentTxns {
					if t.AccountID != rl.AccountID || t.AmountCents >= 0 || t.Status != "posted" {
						continue
					}
					hay := strings.ToLower(t.OriginalDescription + " " + t.DisplayName)
					if !strings.Contains(hay, pattern) {
						continue
					}
					actual := -t.AmountCents
					if actual-expected >= 200 && actual*100 > expected*110 {
						s.sendDeduped(
							ctx,
							userID,
							userID+":hike:"+rl.ID+":"+t.ID,
							"price_hike",
							Payload{
								Title: fmt.Sprintf("Price Increase: %s", rl.Name),
								Body:  fmt.Sprintf("Charged $%.2f (expected ~$%.2f)", float64(actual)/100.0, float64(expected)/100.0),
								URL:   "/recurring",
								Tag:   "hike-" + rl.ID,
								Kind:  "price_hike",
							},
							Payload{
								Title: "CashCache — Bill Change",
								Body:  "A recurring bill increased above its expected amount.",
								URL:   "/recurring",
								Tag:   "hike-" + rl.ID,
								Kind:  "price_hike",
							},
						)
						break
					}
				}
			}
		}
	}
}
