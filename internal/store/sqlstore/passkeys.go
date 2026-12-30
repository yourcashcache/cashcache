package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"cashcache/internal/domain"
	"cashcache/internal/store"
)

func (s *Store) CountPasskeys(ctx context.Context) (int, error) {
	var count int
	if err := s.queryRowRead(ctx, `SELECT COUNT(*) FROM passkey_credentials`).Scan(&count); err != nil {
		return 0, fmt.Errorf("count passkeys: %w", err)
	}
	return count, nil
}

func (s *Store) ListPasskeysByUser(ctx context.Context, userID string) ([]domain.PasskeyCredential, error) {
	rows, err := s.queryRead(ctx, `
		SELECT id, user_id, credential_id, public_key, alg, label, sign_count, created_at, last_used_at
		FROM passkey_credentials
		WHERE user_id = ?
		ORDER BY created_at ASC`, userID)
	if err != nil {
		return nil, fmt.Errorf("list passkeys: %w", err)
	}
	defer rows.Close()

	out := make([]domain.PasskeyCredential, 0)
	for rows.Next() {
		p, err := scanPasskey(rows)
		if err != nil {
			return nil, fmt.Errorf("scan passkey: %w", err)
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

func (s *Store) GetPasskeyByCredentialID(ctx context.Context, credID string) (*domain.PasskeyCredential, error) {
	row := s.queryRowRead(ctx, `
		SELECT id, user_id, credential_id, public_key, alg, label, sign_count, created_at, last_used_at
		FROM passkey_credentials
		WHERE credential_id = ?`, credID)
	p, err := scanPasskey(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get passkey by credential id: %w", err)
	}
	return p, nil
}

func (s *Store) CreatePasskey(ctx context.Context, cred *domain.PasskeyCredential) error {
	if cred.ID == "" {
		cred.ID = domain.NewID()
	}
	if cred.CreatedAt == "" {
		cred.CreatedAt = domain.NowUTC()
	}
	var lastUsed any
	if cred.LastUsedAt != "" {
		lastUsed = cred.LastUsedAt
	}
	_, err := s.execWrite(ctx, `
		INSERT INTO passkey_credentials (id, user_id, credential_id, public_key, alg, label, sign_count, created_at, last_used_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		cred.ID, cred.UserID, cred.CredentialID, cred.PublicKey, cred.Alg, cred.Label, int64(cred.SignCount), cred.CreatedAt, lastUsed,
	)
	if isUniqueConstraintErr(err) {
		return store.ErrConflict
	}
	if err != nil {
		return fmt.Errorf("create passkey: %w", err)
	}
	return nil
}

func (s *Store) UpdatePasskeyUsage(ctx context.Context, id string, signCount uint32, lastUsedAt string) error {
	res, err := s.execWrite(ctx,
		`UPDATE passkey_credentials SET sign_count = ?, last_used_at = ? WHERE id = ?`,
		int64(signCount), lastUsedAt, id,
	)
	if err != nil {
		return fmt.Errorf("update passkey usage: %w", err)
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

func (s *Store) DeletePasskey(ctx context.Context, userID, id string) error {
	res, err := s.execWrite(ctx, `DELETE FROM passkey_credentials WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return fmt.Errorf("delete passkey: %w", err)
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

func scanPasskey(row scanner) (*domain.PasskeyCredential, error) {
	var p domain.PasskeyCredential
	var signCount int64
	var createdAt scanTime
	var lastUsedAt scanNullTime
	if err := row.Scan(
		&p.ID, &p.UserID, &p.CredentialID, &p.PublicKey, &p.Alg,
		&p.Label, &signCount, &createdAt, &lastUsedAt,
	); err != nil {
		return nil, err
	}
	if signCount >= 0 {
		p.SignCount = uint32(signCount)
	}
	p.CreatedAt = createdAt.Val
	if lastUsedAt.Val != nil {
		p.LastUsedAt = *lastUsedAt.Val
	}
	return &p, nil
}
