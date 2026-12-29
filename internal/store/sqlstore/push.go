package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"money/internal/domain"
	"money/internal/store"
)

func (s *Store) UpsertPushSubscription(ctx context.Context, sub *domain.PushSubscription) error {
	if sub.ID == "" {
		sub.ID = domain.NewID()
	}
	if sub.CreatedAt == "" {
		sub.CreatedAt = domain.NowUTC()
	}
	_, err := s.execWrite(ctx, `
		INSERT INTO push_subscriptions (
			id, user_id, endpoint, p256dh_encrypted, auth_encrypted, device_label, created_at, last_used_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(endpoint) DO UPDATE SET
			user_id = excluded.user_id,
			p256dh_encrypted = excluded.p256dh_encrypted,
			auth_encrypted = excluded.auth_encrypted,
			device_label = excluded.device_label`,
		sub.ID, sub.UserID, sub.Endpoint, sub.P256DHEncrypted, sub.AuthEncrypted, sub.DeviceLabel, sub.CreatedAt, sub.LastUsedAt,
	)
	if err != nil {
		return fmt.Errorf("upsert push subscription: %w", err)
	}
	// Reload ID if an existing endpoint row was updated.
	var storedID string
	var createdAt scanTime
	var lastUsedAt scanNullTime
	if err := s.queryRowRead(ctx, `
		SELECT id, created_at, last_used_at FROM push_subscriptions WHERE endpoint = ?`, sub.Endpoint,
	).Scan(&storedID, &createdAt, &lastUsedAt); err == nil {
		sub.ID = storedID
		sub.CreatedAt = createdAt.Val
		sub.LastUsedAt = lastUsedAt.Val
	}
	return nil
}

func (s *Store) ListPushSubscriptionsByUser(ctx context.Context, userID string) ([]domain.PushSubscription, error) {
	rows, err := s.queryRead(ctx, `
		SELECT id, user_id, endpoint, p256dh_encrypted, auth_encrypted, device_label, created_at, last_used_at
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
		SELECT id, user_id, endpoint, p256dh_encrypted, auth_encrypted, device_label, created_at, last_used_at
		FROM push_subscriptions
		ORDER BY created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("list all push subscriptions: %w", err)
	}
	defer rows.Close()
	return scanPushSubscriptions(rows)
}

func scanPushSubscriptions(rows *sql.Rows) ([]domain.PushSubscription, error) {
	out := make([]domain.PushSubscription, 0)
	for rows.Next() {
		var sub domain.PushSubscription
		var createdAt scanTime
		var lastUsedAt scanNullTime
		if err := rows.Scan(
			&sub.ID, &sub.UserID, &sub.Endpoint, &sub.P256DHEncrypted, &sub.AuthEncrypted,
			&sub.DeviceLabel, &createdAt, &lastUsedAt,
		); err != nil {
			return nil, fmt.Errorf("scan push subscription: %w", err)
		}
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
