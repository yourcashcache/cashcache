package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"money/internal/domain"
	"money/internal/store"
)

func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var count int
	if err := s.queryRowRead(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return 0, fmt.Errorf("count users: %w", err)
	}
	return count, nil
}

func (s *Store) ListUsers(ctx context.Context) ([]domain.User, error) {
	rows, err := s.queryRead(ctx, `
		SELECT id, username, totp_secret_encrypted, encrypted_dek, dek_version, role, created_at
		FROM users
		ORDER BY created_at ASC`)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	out := make([]domain.User, 0)
	for rows.Next() {
		var u domain.User
		var createdAt scanTime
		if err := rows.Scan(&u.ID, &u.Username, &u.TOTPSecretEncrypted, &u.EncryptedDEK, &u.DEKVersion, &u.Role, &createdAt); err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		u.TOTPEnabled = u.TOTPSecretEncrypted != nil && *u.TOTPSecretEncrypted != ""
		u.CreatedAt = createdAt.Val
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) CreateUser(ctx context.Context, user *domain.User) error {
	if user.ID == "" {
		user.ID = domain.NewID()
	}
	if user.Role == "" {
		user.Role = "owner"
	}
	if user.CreatedAt == "" {
		user.CreatedAt = domain.NowUTC()
	}
	if user.DEKVersion <= 0 {
		user.DEKVersion = 1
	}
	_, err := s.execWrite(ctx,
		`INSERT INTO users (id, username, password_hash, totp_secret_encrypted, encrypted_dek, dek_version, role, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		user.ID, user.Username, user.PasswordHash, user.TOTPSecretEncrypted, user.EncryptedDEK, user.DEKVersion, user.Role, user.CreatedAt,
	)
	if isUniqueConstraintErr(err) {
		return store.ErrConflict
	}
	if err != nil {
		return fmt.Errorf("create user: %w", err)
	}
	user.TOTPEnabled = user.TOTPSecretEncrypted != nil && *user.TOTPSecretEncrypted != ""
	return nil
}

func (s *Store) GetUserByUsername(ctx context.Context, username string) (*domain.User, error) {
	var u domain.User
	var createdAt scanTime
	err := s.queryRowRead(ctx,
		`SELECT id, username, password_hash, totp_secret_encrypted, encrypted_dek, dek_version, role, created_at FROM users WHERE username = ?`,
		username,
	).Scan(&u.ID, &u.Username, &u.PasswordHash, &u.TOTPSecretEncrypted, &u.EncryptedDEK, &u.DEKVersion, &u.Role, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get user by username: %w", err)
	}
	u.TOTPEnabled = u.TOTPSecretEncrypted != nil && *u.TOTPSecretEncrypted != ""
	u.CreatedAt = createdAt.Val
	return &u, nil
}

func (s *Store) GetUserByID(ctx context.Context, id string) (*domain.User, error) {
	var u domain.User
	var createdAt scanTime
	err := s.queryRowRead(ctx,
		`SELECT id, username, password_hash, totp_secret_encrypted, encrypted_dek, dek_version, role, created_at FROM users WHERE id = ?`,
		id,
	).Scan(&u.ID, &u.Username, &u.PasswordHash, &u.TOTPSecretEncrypted, &u.EncryptedDEK, &u.DEKVersion, &u.Role, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get user by id: %w", err)
	}
	u.TOTPEnabled = u.TOTPSecretEncrypted != nil && *u.TOTPSecretEncrypted != ""
	u.CreatedAt = createdAt.Val
	return &u, nil
}

func (s *Store) UpdateUserPassword(ctx context.Context, userID, passwordHash string) error {
	res, err := s.execWrite(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, passwordHash, userID)
	if err != nil {
		return fmt.Errorf("update user password: %w", err)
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

func (s *Store) UpdateUserTOTP(ctx context.Context, userID string, encryptedSecret *string) error {
	res, err := s.execWrite(ctx, `UPDATE users SET totp_secret_encrypted = ? WHERE id = ?`, encryptedSecret, userID)
	if err != nil {
		return fmt.Errorf("update user totp: %w", err)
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

func (s *Store) UpdateUserDEK(ctx context.Context, userID, encryptedDEK string, version int) error {
	if version <= 0 {
		version = 1
	}
	res, err := s.execWrite(ctx, `UPDATE users SET encrypted_dek = ?, dek_version = ? WHERE id = ?`, encryptedDEK, version, userID)
	if err != nil {
		return fmt.Errorf("update user dek: %w", err)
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

func (s *Store) DeleteUser(ctx context.Context, userID string) error {
	res, err := s.execWrite(ctx, `DELETE FROM users WHERE id = ?`, userID)
	if err != nil {
		return fmt.Errorf("delete user: %w", err)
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

func (s *Store) CreateSession(ctx context.Context, session *domain.Session) error {
	if session.ID == "" {
		session.ID = domain.NewID()
	}
	if session.CreatedAt == "" {
		session.CreatedAt = domain.NowUTC()
	}
	_, err := s.execWrite(ctx,
		`INSERT INTO sessions (id, user_id, token_hash, expires_at, created_at) VALUES (?, ?, ?, ?, ?)`,
		session.ID, session.UserID, session.TokenHash, session.ExpiresAt, session.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}

func (s *Store) GetSessionByTokenHash(ctx context.Context, tokenHash string) (*domain.Session, *domain.User, error) {
	var sess domain.Session
	var u domain.User
	var sExp, sCreated, uCreated scanTime
	err := s.queryRowRead(ctx, `
		SELECT s.id, s.user_id, s.token_hash, s.expires_at, s.created_at,
		       u.id, u.username, u.password_hash, u.totp_secret_encrypted, u.encrypted_dek, u.dek_version, u.role, u.created_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ?`,
		tokenHash,
	).Scan(
		&sess.ID, &sess.UserID, &sess.TokenHash, &sExp, &sCreated,
		&u.ID, &u.Username, &u.PasswordHash, &u.TOTPSecretEncrypted, &u.EncryptedDEK, &u.DEKVersion, &u.Role, &uCreated,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, store.ErrNotFound
	}
	if err != nil {
		return nil, nil, fmt.Errorf("get session: %w", err)
	}
	sess.ExpiresAt = sExp.Val
	sess.CreatedAt = sCreated.Val
	u.CreatedAt = uCreated.Val
	u.TOTPEnabled = u.TOTPSecretEncrypted != nil && *u.TOTPSecretEncrypted != ""
	return &sess, &u, nil
}

func (s *Store) DeleteSessionByTokenHash(ctx context.Context, tokenHash string) error {
	_, err := s.execWrite(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	if err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

func (s *Store) DeleteExpiredSessions(ctx context.Context, nowRFC3339 string) error {
	_, err := s.execWrite(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, nowRFC3339)
	if err != nil {
		return fmt.Errorf("delete expired sessions: %w", err)
	}
	return nil
}
