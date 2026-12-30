package push

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"

	"money/internal/categorizer"
	"money/internal/crypto"
	"money/internal/domain"
	"money/internal/netguard"
	"money/internal/recurring"
	"money/internal/store"
)

const prefsKeyPrefix = "notification_prefs:"

// Payload is the JSON body delivered to the Service Worker push handler.
type Payload struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
	Tag   string `json:"tag,omitempty"`
	Kind  string `json:"kind,omitempty"`
}

// Service manages VAPID keys, per-user notification preferences, push subscriptions, and alert dispatch.
type Service struct {
	store            store.Store
	cipher           *crypto.Cipher
	subject          string
	httpClient       *http.Client
	allowPrivateHTTP bool
	logger           *slog.Logger
	nowFn            func() time.Time

	mu   sync.Mutex
	keys *VAPIDKeys
}

// NewService constructs an SSRF-protected Web Push Service.
func NewService(st store.Store, cipher *crypto.Cipher, subject string, logger *slog.Logger) *Service {
	return &Service{
		store:      st,
		cipher:     cipher,
		subject:    subject,
		httpClient: netguard.NewSafeHTTPClient(15*time.Second, 0, true),
		logger:     logger,
		nowFn:      func() time.Time { return time.Now().UTC() },
	}
}

// EnableInsecureTestMode disables HTTPS/private-IP enforcement for local httptest servers only.
func (s *Service) EnableInsecureTestMode(client *http.Client) {
	s.allowPrivateHTTP = true
	if client != nil {
		s.httpClient = client
	} else {
		s.httpClient = &http.Client{Timeout: 15 * time.Second}
	}
}

// PushRecordID derives a stable, colon-free record identifier for system-key AAD binding.
func PushRecordID(userID, endpoint string) string {
	sum := sha256.Sum256([]byte(userID + "\x00" + endpoint))
	return hex.EncodeToString(sum[:16])
}

func (s *Service) now() time.Time {
	if s.nowFn != nil {
		return s.nowFn().UTC()
	}
	return time.Now().UTC()
}

// DefaultPrefs returns privacy-safe defaults for a new user.
func DefaultPrefs() domain.NotificationPrefs {
	return domain.NotificationPrefs{
		Enabled:                   true,
		PrivacyMode:               true,
		LargeTransactionEnabled:   true,
		LargeTransactionCents:     50000,
		LargeTransactionDirection: "outflows",
		LowBalanceEnabled:         true,
		LowBalanceCents:           50000,
		LowBalanceDays:            30,
		UpcomingBillsEnabled:      true,
		UpcomingBillsDays:         2,
		SyncErrorsEnabled:         true,
		DuplicatesEnabled:         true,
		PriceHikesEnabled:         true,
		UncategorizedEnabled:      false,
		UncategorizedMinCount:     3,
		QuietHoursEnabled:         false,
		QuietStartHour:            22,
		QuietEndHour:              7,
		Timezone:                  "UTC",
	}
}

// NormalizePrefs validates and clamps user notification preferences into safe bounds.
func NormalizePrefs(p domain.NotificationPrefs) domain.NotificationPrefs {
	if p.LargeTransactionCents < 100 {
		p.LargeTransactionCents = 100
	}
	if p.LargeTransactionCents > 100_000_000 {
		p.LargeTransactionCents = 100_000_000
	}
	if p.LargeTransactionDirection != "outflows" && p.LargeTransactionDirection != "both" {
		p.LargeTransactionDirection = "outflows"
	}
	if p.LowBalanceCents < 0 {
		p.LowBalanceCents = 0
	}
	if p.LowBalanceCents > 100_000_000 {
		p.LowBalanceCents = 100_000_000
	}
	if p.LowBalanceDays < 7 {
		p.LowBalanceDays = 7
	}
	if p.LowBalanceDays > 90 {
		p.LowBalanceDays = 90
	}
	if p.UpcomingBillsDays < 1 {
		p.UpcomingBillsDays = 1
	}
	if p.UpcomingBillsDays > 14 {
		p.UpcomingBillsDays = 14
	}
	if p.UncategorizedMinCount < 1 {
		p.UncategorizedMinCount = 1
	}
	if p.UncategorizedMinCount > 50 {
		p.UncategorizedMinCount = 50
	}
	if p.QuietStartHour < 0 || p.QuietStartHour > 23 {
		p.QuietStartHour = 22
	}
	if p.QuietEndHour < 0 || p.QuietEndHour > 23 {
		p.QuietEndHour = 7
	}
	tz := strings.TrimSpace(p.Timezone)
	if tz == "" {
		p.Timezone = "UTC"
	} else if _, err := time.LoadLocation(tz); err != nil {
		p.Timezone = "UTC"
	} else {
		p.Timezone = tz
	}
	return p
}

func isInQuietHours(prefs domain.NotificationPrefs, now time.Time) bool {
	if !prefs.QuietHoursEnabled || prefs.QuietStartHour == prefs.QuietEndHour {
		return false
	}
	loc, err := time.LoadLocation(prefs.Timezone)
	if err != nil {
		loc = time.UTC
	}
	hour := now.In(loc).Hour()
	if prefs.QuietStartHour < prefs.QuietEndHour {
		return hour >= prefs.QuietStartHour && hour < prefs.QuietEndHour
	}
	// Overnight window (e.g. 22:00 -> 07:00)
	return hour >= prefs.QuietStartHour || hour < prefs.QuietEndHour
}

func (s *Service) ensureKeys(ctx context.Context) (*VAPIDKeys, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.keys != nil {
		return s.keys, nil
	}
	keys, err := LoadOrCreateVAPIDKeys(ctx, s.store, s.cipher, s.subject)
	if err != nil {
		return nil, err
	}
	s.keys = keys
	return keys, nil
}

// PublicKey returns the server's base64url uncompressed P-256 VAPID public key.
func (s *Service) PublicKey(ctx context.Context) (string, error) {
	keys, err := s.ensureKeys(ctx)
	if err != nil {
		return "", err
	}
	return keys.PublicKeyB64, nil
}

// GetPrefs loads a user's notification preferences, falling back to safe defaults.
func (s *Service) GetPrefs(ctx context.Context, userID string) (domain.NotificationPrefs, error) {
	def := DefaultPrefs()
	raw, err := s.store.GetAppSetting(ctx, prefsKeyPrefix+userID)
	if errors.Is(err, store.ErrNotFound) {
		return def, nil
	}
	if err != nil {
		return def, err
	}
	p := def
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return def, nil
	}
	return NormalizePrefs(p), nil
}

// SavePrefs validates, persists, and returns a user's notification preferences.
func (s *Service) SavePrefs(ctx context.Context, userID string, p domain.NotificationPrefs) (domain.NotificationPrefs, error) {
	norm := NormalizePrefs(p)
	b, err := json.Marshal(norm)
	if err != nil {
		return norm, err
	}
	if err := s.store.SetAppSetting(ctx, prefsKeyPrefix+userID, string(b)); err != nil {
		return norm, err
	}
	return norm, nil
}

func (s *Service) validateEndpoint(endpoint string) error {
	trimmed := strings.TrimSpace(endpoint)
	if s.allowPrivateHTTP {
		if trimmed == "" || (!strings.HasPrefix(trimmed, "https://") && !strings.HasPrefix(trimmed, "http://")) {
			return errors.New("invalid push endpoint URL")
		}
		return nil
	}
	if _, err := netguard.ValidateHTTPSURL(trimmed, true); err != nil {
		return fmt.Errorf("invalid push endpoint: %w", err)
	}
	return nil
}

// Subscribe validates, encrypts keys, and upserts a browser push subscription for userID.
func (s *Service) Subscribe(ctx context.Context, userID, endpoint, p256dhB64, authB64, deviceLabel string) (*domain.PushSubscription, error) {
	endpoint = strings.TrimSpace(endpoint)
	if err := s.validateEndpoint(endpoint); err != nil {
		return nil, err
	}
	p256dh, err := DecodeBase64Flexible(p256dhB64)
	if err != nil || len(p256dh) != 65 || p256dh[0] != 0x04 {
		return nil, errors.New("invalid subscription p256dh key")
	}
	authBytes, err := DecodeBase64Flexible(authB64)
	if err != nil || len(authBytes) != 16 {
		return nil, errors.New("invalid subscription auth key")
	}
	if s.cipher == nil {
		return nil, errors.New("encryption cipher unavailable")
	}

	recID := PushRecordID(userID, endpoint)
	encP256DH, err := s.cipher.EncryptSystem("push-p256dh", recID, strings.TrimSpace(p256dhB64))
	if err != nil {
		return nil, errors.New("failed encrypting subscription key")
	}
	encAuth, err := s.cipher.EncryptSystem("push-auth", recID, strings.TrimSpace(authB64))
	if err != nil {
		return nil, errors.New("failed encrypting subscription auth secret")
	}

	label := strings.TrimSpace(deviceLabel)
	if len(label) > 80 {
		label = label[:80]
	}

	sub := &domain.PushSubscription{
		ID:              domain.NewID(),
		UserID:          userID,
		Endpoint:        endpoint,
		P256DHEncrypted: encP256DH,
		AuthEncrypted:   encAuth,
		DeviceLabel:     label,
		CreatedAt:       s.now().Format(time.RFC3339),
	}
	if err := s.store.UpsertPushSubscription(ctx, sub); err != nil {
		return nil, err
	}
	return sub, nil
}

// ListSubscriptions returns the user's registered push devices (encrypted keys are never JSON-serialized).
func (s *Service) ListSubscriptions(ctx context.Context, userID string) ([]domain.PushSubscription, error) {
	return s.store.ListPushSubscriptionsByUser(ctx, userID)
}

// Unsubscribe removes a subscription by endpoint for userID.
func (s *Service) Unsubscribe(ctx context.Context, userID, endpoint string) error {
	return s.store.DeletePushSubscriptionByEndpoint(ctx, userID, strings.TrimSpace(endpoint))
}

// DeleteSubscriptionByID removes a subscription by ID for userID.
func (s *Service) DeleteSubscriptionByID(ctx context.Context, userID, id string) error {
	return s.store.DeletePushSubscriptionByID(ctx, userID, strings.TrimSpace(id))
}

// UpdateSubscriptionPrivacy sets or clears the per-device lock-screen privacy override for userID.
func (s *Service) UpdateSubscriptionPrivacy(ctx context.Context, userID, id string, privacyMode *bool) (*domain.PushSubscription, error) {
	return s.store.UpdatePushSubscriptionPrivacy(ctx, userID, strings.TrimSpace(id), privacyMode)
}

// SendToUser delivers either the redacted or full payload to all of userID's active devices.
func (s *Service) SendToUser(ctx context.Context, userID string, full, redacted Payload, bypassQuietHours bool) (int, int, error) {
	sent, failed, _, err := s.sendToUserInternal(ctx, userID, full, redacted, bypassQuietHours)
	return sent, failed, err
}

func (s *Service) sendToUserInternal(ctx context.Context, userID string, full, redacted Payload, bypassQuietHours bool) (int, int, string, error) {
	prefs, err := s.GetPrefs(ctx, userID)
	if err != nil {
		return 0, 0, "", err
	}
	if !bypassQuietHours && (!prefs.Enabled || isInQuietHours(prefs, s.now())) {
		return 0, 0, "", nil
	}

	subs, err := s.store.ListPushSubscriptionsByUser(ctx, userID)
	if err != nil {
		return 0, 0, "", err
	}
	if len(subs) == 0 {
		return 0, 0, "", nil
	}

	keys, err := s.ensureKeys(ctx)
	if err != nil {
		return 0, 0, "", err
	}

	fullBytes, err := json.Marshal(full)
	if err != nil {
		return 0, 0, "", err
	}
	redactedBytes, err := json.Marshal(redacted)
	if err != nil {
		return 0, 0, "", err
	}

	sent, failed := 0, 0
	var lastDetail string
	now := s.now()
	usedAt := now.Format(time.RFC3339)

	for _, sub := range subs {
		if err := s.validateEndpoint(sub.Endpoint); err != nil {
			failed++
			lastDetail = "push endpoint rejected by security policy"
			if s.logger != nil {
				s.logger.Warn("blocked invalid stored push endpoint", "subscription_id", sub.ID, "error", err)
			}
			continue
		}
		recID := PushRecordID(sub.UserID, sub.Endpoint)
		p256dhB64, err := s.cipher.DecryptSystem("push-p256dh", recID, sub.P256DHEncrypted)
		if err != nil {
			failed++
			lastDetail = "failed decrypting stored subscription key"
			continue
		}
		authB64, err := s.cipher.DecryptSystem("push-auth", recID, sub.AuthEncrypted)
		if err != nil {
			failed++
			lastDetail = "failed decrypting stored subscription secret"
			continue
		}
		p256dh, err := DecodeBase64Flexible(p256dhB64)
		if err != nil {
			failed++
			lastDetail = "invalid stored subscription key"
			continue
		}
		authBytes, err := DecodeBase64Flexible(authB64)
		if err != nil {
			failed++
			lastDetail = "invalid stored subscription secret"
			continue
		}

		usePrivacy := prefs.PrivacyMode
		if sub.PrivacyMode != nil {
			usePrivacy = *sub.PrivacyMode
		}
		bodyBytes := fullBytes
		if usePrivacy {
			bodyBytes = redactedBytes
		}

		status, reason, err := sendRawWithOptions(ctx, s.httpClient, keys, sub.Endpoint, p256dh, authBytes, bodyBytes, 86400, "normal", now, s.allowPrivateHTTP)
		if err != nil {
			failed++
			lastDetail = "delivery failed (network error)"
			if s.logger != nil {
				s.logger.Warn("web push delivery failed", "subscription_id", sub.ID, "error", err)
			}
			continue
		}
		switch {
		case status >= 200 && status < 300:
			sent++
			_ = s.store.TouchPushSubscriptionUsed(ctx, sub.ID, usedAt)
		case status == http.StatusNotFound || status == http.StatusGone:
			failed++
			lastDetail = fmt.Sprintf("HTTP %d (subscription expired and was removed — re-enable notifications)", status)
			_ = s.store.DeletePushSubscriptionGlobalByEndpoint(ctx, sub.Endpoint)
			if s.logger != nil {
				s.logger.Info("pruned expired web push subscription", "subscription_id", sub.ID, "status", status)
			}
		default:
			failed++
			lastDetail = fmt.Sprintf("HTTP %d (rejected by push service)", status)
			if s.logger != nil {
				s.logger.Warn("web push service rejected notification", "subscription_id", sub.ID, "status", status, "reason", reason)
			}
		}
	}
	return sent, failed, lastDetail, nil
}

// SendTest dispatches an immediate test notification respecting the user's Privacy Mode setting.
func (s *Service) SendTest(ctx context.Context, userID string) (int, int, error) {
	sent, failed, _, err := s.SendTestWithDetail(ctx, userID)
	return sent, failed, err
}

// SendTestWithDetail dispatches an immediate test notification and returns any delivery failure detail.
func (s *Service) SendTestWithDetail(ctx context.Context, userID string) (int, int, string, error) {
	full := Payload{
		Title: "Money",
		Body:  "Test notification — push alerts are active on this device.",
		URL:   "/settings",
		Tag:   "money-test",
		Kind:  "test",
	}
	redacted := Payload{
		Title: "Money",
		Body:  "Test notification (Privacy Mode active — amounts & merchants hidden).",
		URL:   "/settings",
		Tag:   "money-test",
		Kind:  "test",
	}
	return s.sendToUserInternal(ctx, userID, full, redacted, true)
}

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
			body := fmt.Sprintf("%s sync failed. Open Money to check status.", conn.InstitutionName)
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
					Title: "Money",
					Body:  "A bank connection needs attention. Open Money to review.",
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
						Title: "Money — Large Transactions",
						Body:  "Multiple large transactions were recorded. Open Money to review.",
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
							Title: "Money — Large Transaction",
							Body:  "A large transaction was recorded. Open Money to review.",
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
						Title: "Money — Review Transactions",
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
								Title: "Money — Balance Alert",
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
							Title: "Money — Upcoming Bill",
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
								Title: "Money — Review Transactions",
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
								Title: "Money — Bill Change",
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
