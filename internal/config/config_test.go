package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultSQLitePathWithLegacyFallback(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("APP_ENV", "development")

	freshDir := t.TempDir()
	t.Setenv("DATA_DIR", freshDir)
	cfg, err := Load(nil)
	if err != nil {
		t.Fatalf("Load fresh: %v", err)
	}
	wantFresh := "sqlite://" + filepath.Join(freshDir, "cashcache.db")
	if cfg.DatabaseURL != wantFresh {
		t.Fatalf("fresh DatabaseURL = %q, want %q", cfg.DatabaseURL, wantFresh)
	}

	legacyDir := t.TempDir()
	legacyPath := filepath.Join(legacyDir, "money.db")
	if err := os.WriteFile(legacyPath, []byte{}, 0o600); err != nil {
		t.Fatalf("create legacy db: %v", err)
	}
	t.Setenv("DATA_DIR", legacyDir)
	cfg, err = Load(nil)
	if err != nil {
		t.Fatalf("Load legacy: %v", err)
	}
	wantLegacy := "sqlite://" + legacyPath
	if cfg.DatabaseURL != wantLegacy {
		t.Fatalf("legacy DatabaseURL = %q, want %q", cfg.DatabaseURL, wantLegacy)
	}
}
