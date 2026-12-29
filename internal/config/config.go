package config

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"money/internal/crypto"
)

// Config holds runtime application configuration parsed from environment variables.
type Config struct {
	Port              string
	AppEnv            string
	DataDir           string
	DatabaseURL       string
	EncryptionKey     []byte
	AuthTrustedHeader string
	CookieSecure      bool
	PlaidClientID     string
	PlaidSecret       crypto.RedactedString
	PlaidEnv          string
	PlaidRedirectURI    string
	PlaidWebhookURL     string
	PlaidWebhookSecret  crypto.RedactedString
	RentCastAPIKey      crypto.RedactedString
	VAPIDSubject        string
	SyncIntervalHours   int
	BackupRetentionDays int
}

// IsProduction reports whether the server is running in production mode.
func (c Config) IsProduction() bool {
	return strings.EqualFold(c.AppEnv, "production")
}

// Load reads environment variables and validates required settings.
func Load(logger *slog.Logger) (Config, error) {
	port := envOr("PORT", "8080")
	appEnv := envOr("APP_ENV", "development")
	dataDir := envOr("DATA_DIR", "./data")
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		databaseURL = "sqlite://" + filepath.Join(dataDir, "money.db")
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

	plaidSecret, err := loadSecretEnvOrFile("PLAID_SECRET", "PLAID_SECRET_FILE")
	if err != nil {
		return Config{}, err
	}
	plaidWebhookSecret, err := loadSecretEnvOrFile("PLAID_WEBHOOK_SECRET", "PLAID_WEBHOOK_SECRET_FILE")
	if err != nil {
		return Config{}, err
	}
	rentcastAPIKey, err := loadSecretEnvOrFile("RENTCAST_API_KEY", "RENTCAST_API_KEY_FILE")
	if err != nil {
		return Config{}, err
	}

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
		Port:                port,
		AppEnv:              appEnv,
		DataDir:             dataDir,
		DatabaseURL:         databaseURL,
		EncryptionKey:       key,
		AuthTrustedHeader:   strings.TrimSpace(os.Getenv("AUTH_TRUSTED_HEADER")),
		CookieSecure:        cookieSecure,
		PlaidClientID:       strings.TrimSpace(os.Getenv("PLAID_CLIENT_ID")),
		PlaidSecret:         plaidSecret,
		PlaidEnv:            strings.ToLower(envOr("PLAID_ENV", "sandbox")),
		PlaidRedirectURI:    plaidRedirectURI,
		PlaidWebhookURL:     strings.TrimSpace(os.Getenv("PLAID_WEBHOOK_URL")),
		PlaidWebhookSecret:  plaidWebhookSecret,
		RentCastAPIKey:      rentcastAPIKey,
		VAPIDSubject:        vapidSubject,
		SyncIntervalHours:   syncInterval,
		BackupRetentionDays: backupRetention,
	}, nil
}

func loadSecretEnvOrFile(envVar, fileVar string) (crypto.RedactedString, error) {
	if raw := strings.TrimSpace(os.Getenv(envVar)); raw != "" {
		return crypto.RedactedString(raw), nil
	}
	if path := strings.TrimSpace(os.Getenv(fileVar)); path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read %s %q: %w", fileVar, path, err)
		}
		return crypto.RedactedString(strings.TrimSpace(string(b))), nil
	}
	return "", nil
}

func loadEncryptionKey(dataDir string, isProd bool, logger *slog.Logger) ([]byte, error) {
	if raw := strings.TrimSpace(os.Getenv("APP_ENCRYPTION_KEY")); raw != "" {
		return ParseKey(raw)
	}
	if keyFile := strings.TrimSpace(os.Getenv("APP_ENCRYPTION_KEY_FILE")); keyFile != "" {
		b, err := os.ReadFile(keyFile)
		if err != nil {
			return nil, fmt.Errorf("read APP_ENCRYPTION_KEY_FILE %q: %w", keyFile, err)
		}
		return ParseKey(strings.TrimSpace(string(b)))
	}

	if isProd {
		return nil, errors.New("APP_ENCRYPTION_KEY or APP_ENCRYPTION_KEY_FILE is required when APP_ENV=production")
	}

	devKeyPath := filepath.Join(dataDir, ".dev-encryption-key")
	if b, err := os.ReadFile(devKeyPath); err == nil {
		if key, err := ParseKey(strings.TrimSpace(string(b))); err == nil {
			return key, nil
		}
	}

	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("generate dev encryption key: %w", err)
	}
	if err := os.WriteFile(devKeyPath, []byte(hex.EncodeToString(key)+"\n"), 0o600); err != nil {
		return nil, fmt.Errorf("persist dev encryption key: %w", err)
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
