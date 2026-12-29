package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadPlaidSecretsFromFileAndPrecedence(t *testing.T) {
	dir := t.TempDir()
	keyHex := strings.Repeat("ab", 32)
	plaidPath := filepath.Join(dir, "plaid_secret")
	webhookPath := filepath.Join(dir, "plaid_webhook_secret")
	rentcastPath := filepath.Join(dir, "rentcast_api_key")
	if err := os.WriteFile(plaidPath, []byte("  plaid-from-file\n"), 0o600); err != nil {
		t.Fatalf("write plaid secret file: %v", err)
	}
	if err := os.WriteFile(webhookPath, []byte("webhook-from-file\r\n"), 0o600); err != nil {
		t.Fatalf("write webhook secret file: %v", err)
	}
	if err := os.WriteFile(rentcastPath, []byte("rentcast-from-file\n"), 0o600); err != nil {
		t.Fatalf("write rentcast secret file: %v", err)
	}

	t.Setenv("DATA_DIR", dir)
	t.Setenv("APP_ENV", "production")
	t.Setenv("APP_ENCRYPTION_KEY", keyHex)
	t.Setenv("PLAID_SECRET", "")
	t.Setenv("PLAID_SECRET_FILE", plaidPath)
	t.Setenv("PLAID_WEBHOOK_SECRET", "")
	t.Setenv("PLAID_WEBHOOK_SECRET_FILE", webhookPath)
	t.Setenv("RENTCAST_API_KEY", "")
	t.Setenv("RENTCAST_API_KEY_FILE", rentcastPath)

	cfg, err := Load(nil)
	if err != nil {
		t.Fatalf("Load from files: %v", err)
	}
	if got := cfg.PlaidSecret.Reveal(); got != "plaid-from-file" {
		t.Fatalf("PlaidSecret got %q, want %q", got, "plaid-from-file")
	}
	if got := cfg.PlaidWebhookSecret.Reveal(); got != "webhook-from-file" {
		t.Fatalf("PlaidWebhookSecret got %q, want %q", got, "webhook-from-file")
	}
	if got := cfg.RentCastAPIKey.Reveal(); got != "rentcast-from-file" {
		t.Fatalf("RentCastAPIKey got %q, want %q", got, "rentcast-from-file")
	}

	// Direct env var takes precedence over *_FILE when both are set.
	t.Setenv("PLAID_SECRET", "plaid-from-env")
	cfg, err = Load(nil)
	if err != nil {
		t.Fatalf("Load env precedence: %v", err)
	}
	if got := cfg.PlaidSecret.Reveal(); got != "plaid-from-env" {
		t.Fatalf("PlaidSecret precedence got %q, want %q", got, "plaid-from-env")
	}

	// Missing file returns an error.
	t.Setenv("PLAID_SECRET", "")
	t.Setenv("PLAID_SECRET_FILE", filepath.Join(dir, "does-not-exist"))
	if _, err := Load(nil); err == nil {
		t.Fatal("expected error for missing PLAID_SECRET_FILE")
	}
}
