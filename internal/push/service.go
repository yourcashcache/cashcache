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

	"cashcache/internal/crypto"
	"cashcache/internal/domain"
	"cashcache/internal/netguard"
	"cashcache/internal/store"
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
	p, ok, err := store.LoadSettingJSON(ctx, s.store, prefsKeyPrefix+userID, def)
	if err != nil {
		return def, nil
	}
	if !ok {
		return def, nil
	}
	return NormalizePrefs(p), nil
}

// SavePrefs validates, persists, and returns a user's notification preferences.
func (s *Service) SavePrefs(ctx context.Context, userID string, p domain.NotificationPrefs) (domain.NotificationPrefs, error) {
	norm := NormalizePrefs(p)
	if err := store.SetSettingJSON(ctx, s.store, prefsKeyPrefix+userID, norm); err != nil {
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
		Title: "CashCache",
		Body:  "Test notification — push alerts are active on this device.",
		URL:   "/settings",
		Tag:   "cashcache-test",
		Kind:  "test",
	}
	redacted := Payload{
		Title: "CashCache",
		Body:  "Test notification (Privacy Mode active — amounts & merchants hidden).",
		URL:   "/settings",
		Tag:   "cashcache-test",
		Kind:  "test",
	}
	return s.sendToUserInternal(ctx, userID, full, redacted, true)
}
