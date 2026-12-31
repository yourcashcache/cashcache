package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"cashcache/internal/domain"
	"cashcache/internal/store"
)

func (s *Store) CreateDeviceToken(ctx context.Context, dt *domain.DeviceToken) error {
	if dt.ID == "" {
		dt.ID = domain.NewID()
	}
	if dt.CreatedAt == "" {
		dt.CreatedAt = domain.NowUTC()
	}
	_, err := s.execWrite(ctx,
		`INSERT INTO device_tokens (id, user_id, device_name, platform, token_hash, last_used_at, expires_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		dt.ID, dt.UserID, dt.DeviceName, dt.Platform, dt.TokenHash, dt.LastUsedAt, dt.ExpiresAt, dt.CreatedAt,
	)
	if isUniqueConstraintErr(err) {
		return store.ErrConflict
	}
	if err != nil {
		return fmt.Errorf("create device token: %w", err)
	}
	return nil
}

func (s *Store) GetDeviceTokenByHash(ctx context.Context, tokenHash string) (*domain.DeviceToken, *domain.User, error) {
	var dt domain.DeviceToken
	var u domain.User
	var dtExp, dtCreated, uCreated scanTime
	var dtLastUsed scanNullTime
	err := s.queryRowRead(ctx, `
		SELECT d.id, d.user_id, d.device_name, d.platform, d.token_hash, d.last_used_at, d.expires_at, d.created_at,
		       u.id, u.username, u.password_hash, u.totp_secret_encrypted, u.last_totp_step, u.encrypted_dek, u.dek_version, u.role, u.created_at
		FROM device_tokens d
		JOIN users u ON u.id = d.user_id
		WHERE d.token_hash = ?`,
		tokenHash,
	).Scan(
		&dt.ID, &dt.UserID, &dt.DeviceName, &dt.Platform, &dt.TokenHash, &dtLastUsed, &dtExp, &dtCreated,
		&u.ID, &u.Username, &u.PasswordHash, &u.TOTPSecretEncrypted, &u.LastTOTPStep, &u.EncryptedDEK, &u.DEKVersion, &u.Role, &uCreated,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, store.ErrNotFound
	}
	if err != nil {
		return nil, nil, fmt.Errorf("get device token: %w", err)
	}
	dt.LastUsedAt = dtLastUsed.Val
	dt.ExpiresAt = dtExp.Val
	dt.CreatedAt = dtCreated.Val
	u.CreatedAt = uCreated.Val
	u.TOTPEnabled = u.TOTPSecretEncrypted != nil && *u.TOTPSecretEncrypted != ""
	return &dt, &u, nil
}

func (s *Store) ListDeviceTokensByUserID(ctx context.Context, userID string) ([]domain.DeviceToken, error) {
	rows, err := s.queryRead(ctx, `
		SELECT id, user_id, device_name, platform, token_hash, last_used_at, expires_at, created_at
		FROM device_tokens
		WHERE user_id = ?
		ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("list device tokens: %w", err)
	}
	defer rows.Close()

	out := make([]domain.DeviceToken, 0)
	for rows.Next() {
		var dt domain.DeviceToken
		var dtExp, dtCreated scanTime
		var dtLastUsed scanNullTime
		if err := rows.Scan(&dt.ID, &dt.UserID, &dt.DeviceName, &dt.Platform, &dt.TokenHash, &dtLastUsed, &dtExp, &dtCreated); err != nil {
			return nil, fmt.Errorf("scan device token: %w", err)
		}
		dt.LastUsedAt = dtLastUsed.Val
		dt.ExpiresAt = dtExp.Val
		dt.CreatedAt = dtCreated.Val
		out = append(out, dt)
	}
	return out, rows.Err()
}

func (s *Store) TouchDeviceTokenLastUsed(ctx context.Context, tokenHash, lastUsedAt string) error {
	if _, err := s.execWrite(ctx, `UPDATE device_tokens SET last_used_at = ? WHERE token_hash = ?`, lastUsedAt, tokenHash); err != nil {
		return fmt.Errorf("touch device token last_used_at: %w", err)
	}
	return nil
}

func (s *Store) DeleteDeviceTokenByHash(ctx context.Context, tokenHash string) error {
	_, err := s.execWrite(ctx, `DELETE FROM device_tokens WHERE token_hash = ?`, tokenHash)
	if err != nil {
		return fmt.Errorf("delete device token by hash: %w", err)
	}
	return nil
}

func (s *Store) DeleteDeviceTokenByIDForUser(ctx context.Context, userID, id string) error {
	res, err := s.execWrite(ctx, `DELETE FROM device_tokens WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return fmt.Errorf("delete device token: %w", err)
	}
	aff, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if aff == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) DeleteDeviceTokensByUserID(ctx context.Context, userID string) error {
	_, err := s.execWrite(ctx, `DELETE FROM device_tokens WHERE user_id = ?`, userID)
	if err != nil {
		return fmt.Errorf("delete user device tokens: %w", err)
	}
	return nil
}

func (s *Store) DeleteExpiredDeviceTokens(ctx context.Context, nowRFC3339 string) error {
	_, err := s.execWrite(ctx, `DELETE FROM device_tokens WHERE expires_at <= ?`, nowRFC3339)
	if err != nil {
		return fmt.Errorf("delete expired device tokens: %w", err)
	}
	return nil
}
