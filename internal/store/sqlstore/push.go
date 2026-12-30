package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"cashcache/internal/domain"
	"cashcache/internal/store"
)

const maxPushSubsPerUser = 10

func (s *Store) UpsertPushSubscription(ctx context.Context, sub *domain.PushSubscription) error {
	if sub.ID == "" {
		sub.ID = domain.NewID()
	}
	if sub.CreatedAt == "" {
		sub.CreatedAt = domain.NowUTC()
	}
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin push upsert tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var existingID, existingUserID string
	var existingPrivacy scanNullBool
	var existingCreated scanTime
	var existingLastUsed scanNullTime
	err = s.txQueryRow(ctx, tx,
		`SELECT id, user_id, privacy_mode, created_at, last_used_at FROM push_subscriptions WHERE endpoint = ?`,
		sub.Endpoint,
	).Scan(&existingID, &existingUserID, &existingPrivacy, &existingCreated, &existingLastUsed)
	switch {
	case err == nil:
		if existingUserID != sub.UserID {
			return store.ErrConflict
		}
		if _, err := s.txExec(ctx, tx, `
			UPDATE push_subscriptions
			SET p256dh_encrypted = ?, auth_encrypted = ?, device_label = ?
			WHERE id = ? AND user_id = ?`,
			sub.P256DHEncrypted, sub.AuthEncrypted, sub.DeviceLabel, existingID, sub.UserID,
		); err != nil {
			return fmt.Errorf("update push subscription: %w", err)
		}
		sub.ID = existingID
		sub.PrivacyMode = existingPrivacy.Val
		sub.CreatedAt = existingCreated.Val
		sub.LastUsedAt = existingLastUsed.Val
	case errors.Is(err, sql.ErrNoRows):
		var count int
		if err := s.txQueryRow(ctx, tx, `SELECT COUNT(*) FROM push_subscriptions WHERE user_id = ?`, sub.UserID).Scan(&count); err != nil {
			return fmt.Errorf("count push subscriptions: %w", err)
		}
		if count >= maxPushSubsPerUser {
			return store.ErrLimitExceeded
		}
		if _, err := s.txExec(ctx, tx, `
			INSERT INTO push_subscriptions (
				id, user_id, endpoint, p256dh_encrypted, auth_encrypted, device_label, privacy_mode, created_at, last_used_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			sub.ID, sub.UserID, sub.Endpoint, sub.P256DHEncrypted, sub.AuthEncrypted, sub.DeviceLabel, s.nullableBoolArg(sub.PrivacyMode), sub.CreatedAt, sub.LastUsedAt,
		); err != nil {
			if isUniqueConstraintErr(err) {
				return store.ErrConflict
			}
			return fmt.Errorf("insert push subscription: %w", err)
		}
	default:
		return fmt.Errorf("lookup push subscription: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit push subscription: %w", err)
	}
	return nil
}

func (s *Store) ListPushSubscriptionsByUser(ctx context.Context, userID string) ([]domain.PushSubscription, error) {
	rows, err := s.queryRead(ctx, `
		SELECT id, user_id, endpoint, p256dh_encrypted, auth_encrypted, device_label, privacy_mode, created_at, last_used_at
		FROM push_subscriptions
		WHERE user_id = ?
		ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("list push subscriptions by user: %w", err)
	}
	defer rows.Close()
	return scanPushSubscriptions(rows)
}

func (s *Store) ListAllPushSubscriptions(ctx context.Context) ([]domain.PushSubscription, error) {
	rows, err := s.queryRead(ctx, `
		SELECT id, user_id, endpoint, p256dh_encrypted, auth_encrypted, device_label, privacy_mode, created_at, last_used_at
		FROM push_subscriptions
		ORDER BY created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("list all push subscriptions: %w", err)
	}
	defer rows.Close()
	return scanPushSubscriptions(rows)
}

func (s *Store) UpdatePushSubscriptionPrivacy(ctx context.Context, userID, id string, privacyMode *bool) (*domain.PushSubscription, error) {
	res, err := s.execWrite(ctx, `
		UPDATE push_subscriptions
		SET privacy_mode = ?
		WHERE id = ? AND user_id = ?`,
		s.nullableBoolArg(privacyMode), id, userID,
	)
	if err != nil {
		return nil, fmt.Errorf("update push subscription privacy: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, store.ErrNotFound
	}
	var sub domain.PushSubscription
	var privacy scanNullBool
	var createdAt scanTime
	var lastUsedAt scanNullTime
	err = s.queryRowRead(ctx, `
		SELECT id, user_id, endpoint, p256dh_encrypted, auth_encrypted, device_label, privacy_mode, created_at, last_used_at
		FROM push_subscriptions
		WHERE id = ? AND user_id = ?`, id, userID,
	).Scan(
		&sub.ID, &sub.UserID, &sub.Endpoint, &sub.P256DHEncrypted, &sub.AuthEncrypted,
		&sub.DeviceLabel, &privacy, &createdAt, &lastUsedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.ErrNotFound
		}
		return nil, fmt.Errorf("reload push subscription: %w", err)
	}
	sub.PrivacyMode = privacy.Val
	sub.CreatedAt = createdAt.Val
	sub.LastUsedAt = lastUsedAt.Val
	return &sub, nil
}

func scanPushSubscriptions(rows *sql.Rows) ([]domain.PushSubscription, error) {
	out := make([]domain.PushSubscription, 0)
	for rows.Next() {
		var sub domain.PushSubscription
		var privacy scanNullBool
		var createdAt scanTime
		var lastUsedAt scanNullTime
		if err := rows.Scan(
			&sub.ID, &sub.UserID, &sub.Endpoint, &sub.P256DHEncrypted, &sub.AuthEncrypted,
			&sub.DeviceLabel, &privacy, &createdAt, &lastUsedAt,
		); err != nil {
			return nil, fmt.Errorf("scan push subscription: %w", err)
		}
		sub.PrivacyMode = privacy.Val
		sub.CreatedAt = createdAt.Val
		sub.LastUsedAt = lastUsedAt.Val
		out = append(out, sub)
	}
	return out, rows.Err()
}

func (s *Store) DeletePushSubscriptionByEndpoint(ctx context.Context, userID, endpoint string) error {
	res, err := s.execWrite(ctx, `DELETE FROM push_subscriptions WHERE user_id = ? AND endpoint = ?`, userID, endpoint)
	if err != nil {
		return fmt.Errorf("delete push subscription by endpoint: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) DeletePushSubscriptionByID(ctx context.Context, userID, id string) error {
	res, err := s.execWrite(ctx, `DELETE FROM push_subscriptions WHERE user_id = ? AND id = ?`, userID, id)
	if err != nil {
		return fmt.Errorf("delete push subscription by id: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) DeletePushSubscriptionGlobalByEndpoint(ctx context.Context, endpoint string) error {
	if _, err := s.execWrite(ctx, `DELETE FROM push_subscriptions WHERE endpoint = ?`, endpoint); err != nil {
		return fmt.Errorf("delete stale push subscription: %w", err)
	}
	return nil
}

func (s *Store) TouchPushSubscriptionUsed(ctx context.Context, id string, usedAt string) error {
	if _, err := s.execWrite(ctx, `UPDATE push_subscriptions SET last_used_at = ? WHERE id = ?`, usedAt, id); err != nil {
		return fmt.Errorf("touch push subscription used: %w", err)
	}
	return nil
}

func (s *Store) HasSentNotification(ctx context.Context, dedupKey string) (bool, error) {
	var found int
	err := s.queryRowRead(ctx, `SELECT 1 FROM sent_notifications WHERE dedup_key = ?`, dedupKey).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check sent notification: %w", err)
	}
	return true, nil
}

func (s *Store) RecordSentNotification(ctx context.Context, dedupKey, kind string) error {
	_, err := s.execWrite(ctx, `
		INSERT INTO sent_notifications (dedup_key, kind, sent_at)
		VALUES (?, ?, ?)
		ON CONFLICT(dedup_key) DO NOTHING`,
		dedupKey, kind, domain.NowUTC(),
	)
	if err != nil {
		return fmt.Errorf("record sent notification: %w", err)
	}
	return nil
}

func (s *Store) PruneSentNotifications(ctx context.Context, olderThanRFC3339 string) error {
	if _, err := s.execWrite(ctx, `DELETE FROM sent_notifications WHERE sent_at < ?`, olderThanRFC3339); err != nil {
		return fmt.Errorf("prune sent notifications: %w", err)
	}
	return nil
}
