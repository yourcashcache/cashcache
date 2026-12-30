package main

import (
	"bytes"
	"path/filepath"
	"testing"

	"cashcache/internal/crypto"
	"cashcache/internal/domain"
	"cashcache/internal/push"
	"cashcache/internal/store/sqlite"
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

	// Seed VAPID keys and push subscription encrypted under oldMaster.
	origVAPID, err := push.LoadOrCreateVAPIDKeys(ctx, st, oldMaster, "mailto:test@example.com")
	if err != nil {
		t.Fatalf("LoadOrCreateVAPIDKeys: %v", err)
	}
	ep := "https://web.push.apple.com/test-sub"
	recID := push.PushRecordID(userID, ep)
	encP256, _ := oldMaster.EncryptSystem("push-p256dh", recID, "p256dh-val")
	encAuth, _ := oldMaster.EncryptSystem("push-auth", recID, "auth-val")
	if err := st.UpsertPushSubscription(ctx, &domain.PushSubscription{
		ID:              domain.NewID(),
		UserID:          userID,
		Endpoint:        ep,
		P256DHEncrypted: encP256,
		AuthEncrypted:   encAuth,
		DeviceLabel:     "iPhone",
		CreatedAt:       domain.NowUTC(),
	}); err != nil {
		t.Fatalf("UpsertPushSubscription: %v", err)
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

	// Verify VAPID keys and push subscriptions survived KEK rotation under newMaster.
	reloadedVAPID, err := push.LoadOrCreateVAPIDKeys(ctx, st, newMaster, "mailto:test@example.com")
	if err != nil || reloadedVAPID.PublicKeyB64 != origVAPID.PublicKeyB64 {
		t.Fatalf("VAPID reload after rotation failed: err=%v", err)
	}
	if _, err := push.LoadOrCreateVAPIDKeys(ctx, st, oldMaster, "mailto:test@example.com"); err == nil {
		t.Fatal("expected oldMaster to fail decrypting rotated VAPID keys")
	}
	subs, err := st.ListPushSubscriptionsByUser(ctx, userID)
	if err != nil || len(subs) != 1 {
		t.Fatalf("ListPushSubscriptionsByUser: len=%d err=%v", len(subs), err)
	}
	if gotP256, err := newMaster.DecryptSystem("push-p256dh", recID, subs[0].P256DHEncrypted); err != nil || gotP256 != "p256dh-val" {
		t.Fatalf("decrypt rotated push p256dh failed: %q %v", gotP256, err)
	}
	if gotAuth, err := newMaster.DecryptSystem("push-auth", recID, subs[0].AuthEncrypted); err != nil || gotAuth != "auth-val" {
		t.Fatalf("decrypt rotated push auth failed: %q %v", gotAuth, err)
	}
}
