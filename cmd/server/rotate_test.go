package main

import (
	"bytes"
	"path/filepath"
	"testing"

	"money/internal/crypto"
	"money/internal/domain"
	"money/internal/store/sqlite"
)

func TestRotateMasterKEK(t *testing.T) {
	ctx := t.Context()
	st, err := sqlite.Open("sqlite://" + filepath.Join(t.TempDir(), "rotate.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	oldMaster, err := crypto.NewCipher(bytes.Repeat([]byte{0x11}, 32))
	if err != nil {
		t.Fatalf("oldMaster: %v", err)
	}
	newMaster, err := crypto.NewCipher(bytes.Repeat([]byte{0x22}, 32))
	if err != nil {
		t.Fatalf("newMaster: %v", err)
	}

	dek, err := crypto.GenerateDEK()
	if err != nil {
		t.Fatalf("GenerateDEK: %v", err)
	}
	userID := domain.NewID()
	wrappedDEK, err := crypto.WrapUserDEK(oldMaster, userID, dek)
	clear(dek)
	if err != nil {
		t.Fatalf("WrapUserDEK: %v", err)
	}

	totpEnc, err := crypto.EncryptForUser(oldMaster, userID, wrappedDEK, crypto.PurposeTOTP, userID, "JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatalf("EncryptForUser: %v", err)
	}

	u := &domain.User{
		ID:                  userID,
		Username:            "alice",
		PasswordHash:        "hash",
		TOTPSecretEncrypted: &totpEnc,
		EncryptedDEK:        &wrappedDEK,
		DEKVersion:          1,
		Role:                "owner",
		CreatedAt:           domain.NowUTC(),
	}
	if err := st.CreateUser(ctx, u); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	rotated, err := rotateMasterKEK(ctx, st, oldMaster, newMaster)
	if err != nil || rotated != 1 {
		t.Fatalf("rotateMasterKEK rotated=%d err=%v", rotated, err)
	}

	got, err := st.GetUserByID(ctx, userID)
	if err != nil {
		t.Fatalf("GetUserByID: %v", err)
	}
	if got.DEKVersion != 2 || got.EncryptedDEK == nil {
		t.Fatalf("expected DEKVersion=2, got %+v", got)
	}
	secret, err := crypto.DecryptForUser(newMaster, userID, *got.EncryptedDEK, crypto.PurposeTOTP, userID, *got.TOTPSecretEncrypted)
	if err != nil || secret != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("decrypt under newMaster failed: secret=%q err=%v", secret, err)
	}
	if _, err := crypto.DecryptForUser(oldMaster, userID, *got.EncryptedDEK, crypto.PurposeTOTP, userID, *got.TOTPSecretEncrypted); err == nil {
		t.Fatal("expected oldMaster to fail after KEK rotation")
	}
}
