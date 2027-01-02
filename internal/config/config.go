package config

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"cashcache/internal/crypto"
)

// Config holds runtime application configuration parsed from environment variables.
type Config struct {
	Host                    string
	Port                    string
	AppEnv                  string
	DataDir                 string
	DatabaseURL             string
	EncryptionKey           []byte
	AuthTrustedHeader       string
	TrustedProxyCIDRs       []netip.Prefix
	TrustedProxyExplicit    bool
	WebAuthnRPID            string
	WebAuthnAllowedOrigins  []string
	CookieSecure            bool
	PlaidClientID           string
	PlaidSecret             crypto.RedactedString
	PlaidEnv                string
	PlaidRedirectURI        string
	PlaidWebhookURL         string
	PlaidWebhookSecret      crypto.RedactedString
	RentCastAPIKey          crypto.RedactedString
	CMSMarketplaceAPIKey    crypto.RedactedString
	VAPIDSubject            string
	SyncIntervalHours       int
	BackupRetentionDays     int
	MarketDataEnabled       bool
	MarketDataIntervalHours int
}

// Load reads environment variables and validates required settings.
func Load(logger *slog.Logger) (Config, error) {
	host := strings.TrimSpace(os.Getenv("HOST"))
	port := envOr("PORT", "8080")
	appEnv := envOr("APP_ENV", "development")
	dataDir := envOr("DATA_DIR", "./data")
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		defaultDB := filepath.Join(dataDir, "cashcache.db")
		legacyDB := filepath.Join(dataDir, "money.db")
		if _, err := os.Stat(defaultDB); errors.Is(err, os.ErrNotExist) {
			if _, legErr := os.Stat(legacyDB); legErr == nil {
				defaultDB = legacyDB
				if logger != nil {
					logger.Info("using existing legacy SQLite database", "path", legacyDB)
				}
			}
		}
		databaseURL = "sqlite://" + defaultDB
	}

	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return Config{}, fmt.Errorf("create data dir %q: %w", dataDir, err)
	}

	isProd := strings.EqualFold(appEnv, "production")
	cookieSecure := isProd
	if raw := strings.TrimSpace(os.Getenv("COOKIE_SECURE")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			return Config{}, fmt.Errorf("invalid COOKIE_SECURE %q: %w", raw, err)
		}
		cookieSecure = parsed
	}

	key, err := loadEncryptionKey(dataDir, isProd, logger)
	if err != nil {
		return Config{}, err
	}

	syncInterval := 12
	if raw := strings.TrimSpace(os.Getenv("SYNC_INTERVAL_HOURS")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			return Config{}, fmt.Errorf("invalid SYNC_INTERVAL_HOURS %q: expected non-negative integer", raw)
		}
		syncInterval = parsed
	}

	backupRetention := 14
	if raw := strings.TrimSpace(os.Getenv("BACKUP_RETENTION_DAYS")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			return Config{}, fmt.Errorf("invalid BACKUP_RETENTION_DAYS %q: expected non-negative integer", raw)
		}
		backupRetention = parsed
	}

	marketDataEnabled := true
	if raw := strings.TrimSpace(os.Getenv("MARKET_DATA_ENABLED")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			return Config{}, fmt.Errorf("invalid MARKET_DATA_ENABLED %q: %w", raw, err)
		}
		marketDataEnabled = parsed
	}

	marketDataInterval := 6
	if raw := strings.TrimSpace(os.Getenv("MARKET_DATA_INTERVAL_HOURS")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			return Config{}, fmt.Errorf("invalid MARKET_DATA_INTERVAL_HOURS %q: expected non-negative integer", raw)
		}
		marketDataInterval = parsed
	}

	plaidSecret, err := loadSecretEnvOrFile("PLAID_SECRET", "PLAID_SECRET_FILE", logger)
	if err != nil {
		return Config{}, err
	}
	plaidWebhookSecret, err := loadSecretEnvOrFile("PLAID_WEBHOOK_SECRET", "PLAID_WEBHOOK_SECRET_FILE", logger)
	if err != nil {
		return Config{}, err
	}
	rentcastAPIKey, err := loadSecretEnvOrFile("RENTCAST_API_KEY", "RENTCAST_API_KEY_FILE", logger)
	if err != nil {
		return Config{}, err
	}
	cmsAPIKey, err := loadSecretEnvOrFile("CMS_MARKETPLACE_API_KEY", "CMS_MARKETPLACE_API_KEY_FILE", logger)
	if err != nil {
		return Config{}, err
	}

	authTrustedHeader := strings.TrimSpace(os.Getenv("AUTH_TRUSTED_HEADER"))
	trustedCIDRs, trustedExplicit, err := parseTrustedProxyCIDRs(os.Getenv("TRUSTED_PROXY_CIDRS"))
	if err != nil {
		return Config{}, err
	}
	if authTrustedHeader != "" && !trustedExplicit {
		return Config{}, errors.New("TRUSTED_PROXY_CIDRS must be explicitly set when AUTH_TRUSTED_HEADER is enabled")
	}

	webAuthnRPID := strings.ToLower(strings.TrimSpace(os.Getenv("WEBAUTHN_RP_ID")))
	webAuthnAllowedOrigins := parseCommaList(os.Getenv("WEBAUTHN_ALLOWED_ORIGINS"))

	plaidRedirectURI := strings.TrimSpace(os.Getenv("PLAID_REDIRECT_URI"))
	vapidSubject := strings.TrimSpace(os.Getenv("VAPID_SUBJECT"))
	if vapidSubject == "" && plaidRedirectURI != "" {
		if u, err := url.Parse(plaidRedirectURI); err == nil && u.Scheme == "https" && u.Host != "" {
			host := strings.ToLower(u.Hostname())
			if host != "localhost" && !strings.HasSuffix(host, ".local") && strings.Contains(host, ".") {
				vapidSubject = "https://" + u.Host
			}
		}
	}

	return Config{
		Host:                    host,
		Port:                    port,
		AppEnv:                  appEnv,
		DataDir:                 dataDir,
		DatabaseURL:             databaseURL,
		EncryptionKey:           key,
		AuthTrustedHeader:       authTrustedHeader,
		TrustedProxyCIDRs:       trustedCIDRs,
		TrustedProxyExplicit:    trustedExplicit,
		WebAuthnRPID:            webAuthnRPID,
		WebAuthnAllowedOrigins:  webAuthnAllowedOrigins,
		CookieSecure:            cookieSecure,
		PlaidClientID:           strings.TrimSpace(os.Getenv("PLAID_CLIENT_ID")),
		PlaidSecret:             plaidSecret,
		PlaidEnv:                strings.ToLower(envOr("PLAID_ENV", "sandbox")),
		PlaidRedirectURI:        plaidRedirectURI,
		PlaidWebhookURL:         strings.TrimSpace(os.Getenv("PLAID_WEBHOOK_URL")),
		PlaidWebhookSecret:      plaidWebhookSecret,
		RentCastAPIKey:          rentcastAPIKey,
		CMSMarketplaceAPIKey:    cmsAPIKey,
		VAPIDSubject:            vapidSubject,
		SyncIntervalHours:       syncInterval,
		BackupRetentionDays:     backupRetention,
		MarketDataEnabled:       marketDataEnabled,
		MarketDataIntervalHours: marketDataInterval,
	}, nil
}

var defaultTrustedProxyCIDRs = []netip.Prefix{
	netip.MustParsePrefix("127.0.0.1/32"),
	netip.MustParsePrefix("::1/128"),
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
}

func parseTrustedProxyCIDRs(raw string) ([]netip.Prefix, bool, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		out := make([]netip.Prefix, len(defaultTrustedProxyCIDRs))
		copy(out, defaultTrustedProxyCIDRs)
		return out, false, nil
	}
	parts := strings.Split(trimmed, ",")
	out := make([]netip.Prefix, 0, len(parts))
	for _, p := range parts {
		s := strings.TrimSpace(p)
		if s == "" {
			continue
		}
		if pref, err := netip.ParsePrefix(s); err == nil {
			out = append(out, pref)
			continue
		}
		if addr, err := netip.ParseAddr(s); err == nil {
			out = append(out, netip.PrefixFrom(addr.Unmap(), addr.Unmap().BitLen()))
			continue
		}
		return nil, false, fmt.Errorf("invalid TRUSTED_PROXY_CIDRS entry %q", s)
	}
	if len(out) == 0 {
		return nil, false, errors.New("TRUSTED_PROXY_CIDRS must contain at least one valid IP or CIDR")
	}
	return out, true, nil
}

func parseCommaList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(raw, ",") {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func warnInsecureSecretFile(path string, logger *slog.Logger) {
	if logger == nil {
		return
	}
	if info, err := os.Stat(path); err == nil && info.Mode().Perm()&0o077 != 0 {
		logger.Warn("secret file is group- or world-accessible; recommend chmod 600", "path", path, "mode", fmt.Sprintf("%04o", info.Mode().Perm()))
	}
}

func loadSecretEnvOrFile(envVar, fileVar string, logger *slog.Logger) (crypto.RedactedString, error) {
	if raw := strings.TrimSpace(os.Getenv(envVar)); raw != "" {
		return crypto.RedactedString(raw), nil
	}
	if path := strings.TrimSpace(os.Getenv(fileVar)); path != "" {
		warnInsecureSecretFile(path, logger)
		b, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read %s %q: %w", fileVar, path, err)
		}
		defer clear(b)
		return crypto.RedactedString(strings.TrimSpace(string(b))), nil
	}
	return "", nil
}

func loadEncryptionKey(dataDir string, isProd bool, logger *slog.Logger) ([]byte, error) {
	if raw := strings.TrimSpace(os.Getenv("APP_ENCRYPTION_KEY")); raw != "" {
		return ParseKey(raw)
	}
	if keyFile := strings.TrimSpace(os.Getenv("APP_ENCRYPTION_KEY_FILE")); keyFile != "" {
		warnInsecureSecretFile(keyFile, logger)
		b, err := os.ReadFile(keyFile)
		if err != nil {
			return nil, fmt.Errorf("read APP_ENCRYPTION_KEY_FILE %q: %w", keyFile, err)
		}
		defer clear(b)
		return ParseKey(strings.TrimSpace(string(b)))
	}

	if isProd {
		return nil, errors.New("APP_ENCRYPTION_KEY or APP_ENCRYPTION_KEY_FILE is required when APP_ENV=production")
	}

	devKeyPath := filepath.Join(dataDir, ".dev-encryption-key")
	if b, err := os.ReadFile(devKeyPath); err == nil {
		defer clear(b)
		warnInsecureSecretFile(devKeyPath, logger)
		key, parseErr := ParseKey(strings.TrimSpace(string(b)))
		if parseErr != nil {
			return nil, fmt.Errorf("existing dev encryption key %q is corrupt: %w", devKeyPath, parseErr)
		}
		return key, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read dev encryption key %q: %w", devKeyPath, err)
	}

	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("generate dev encryption key: %w", err)
	}
	f, err := os.OpenFile(devKeyPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		clear(key)
		return nil, fmt.Errorf("persist dev encryption key: %w", err)
	}
	if _, err := f.Write([]byte(hex.EncodeToString(key) + "\n")); err != nil {
		_ = f.Close()
		clear(key)
		return nil, fmt.Errorf("write dev encryption key: %w", err)
	}
	if err := f.Close(); err != nil {
		clear(key)
		return nil, fmt.Errorf("close dev encryption key: %w", err)
	}
	if logger != nil {
		logger.Warn("generated development encryption key; set APP_ENCRYPTION_KEY in production", "path", devKeyPath)
	}
	return key, nil
}

// ParseKey decodes a 32-byte key from hex (64 chars) or standard/URL base64.
func ParseKey(raw string) ([]byte, error) {
	if len(raw) == 64 {
		if b, err := hex.DecodeString(raw); err == nil && len(b) == 32 {
			return b, nil
		}
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(raw); err == nil && len(b) == 32 {
			return b, nil
		}
	}
	return nil, errors.New("encryption key must decode to exactly 32 bytes (64 hex chars or base64)")
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
