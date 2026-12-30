package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"cashcache/internal/domain"
	"cashcache/internal/store"
)

func (s *Store) GetAppSetting(ctx context.Context, key string) (string, error) {
	var val string
	err := s.queryRowRead(ctx, `SELECT value_json FROM app_settings WHERE key = ?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return "", store.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("get app setting %q: %w", key, err)
	}
	return val, nil
}

func (s *Store) SetAppSetting(ctx context.Context, key, valueJSON string) error {
	now := domain.NowUTC()
	_, err := s.execWrite(ctx, `
		INSERT INTO app_settings (key, value_json, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET
			value_json = excluded.value_json,
			updated_at = excluded.updated_at`,
		key, valueJSON, now,
	)
	if err != nil {
		return fmt.Errorf("set app setting %q: %w", key, err)
	}
	return nil
}

func (s *Store) SetAppSettingIfAbsent(ctx context.Context, key, valueJSON string) (bool, error) {
	now := domain.NowUTC()
	res, err := s.execWrite(ctx, `
		INSERT INTO app_settings (key, value_json, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(key) DO NOTHING`,
		key, valueJSON, now,
	)
	if err != nil {
		return false, fmt.Errorf("set app setting if absent %q: %w", key, err)
	}
	aff, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return aff == 1, nil
}

func (s *Store) ListGoals(ctx context.Context) ([]domain.Goal, error) {
	rows, err := s.queryRead(ctx, `
		SELECT g.id, g.name, g.target_cents, g.current_cents, g.target_date,
		       g.account_id, a.name, g.category_id, g.notes, g.created_at, g.updated_at
		FROM goals g
		LEFT JOIN accounts a ON a.id = g.account_id
		ORDER BY g.created_at ASC`)
	if err != nil {
		return nil, fmt.Errorf("list goals: %w", err)
	}
	defer rows.Close()

	out := make([]domain.Goal, 0)
	for rows.Next() {
		var g domain.Goal
		var createdAt, updatedAt scanTime
		if err := rows.Scan(
			&g.ID, &g.Name, &g.TargetCents, &g.CurrentCents, &g.TargetDate,
			&g.AccountID, &g.AccountName, &g.CategoryID, &g.Notes, &createdAt, &updatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan goal: %w", err)
		}
		g.CreatedAt = createdAt.Val
		g.UpdatedAt = updatedAt.Val
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Store) CreateGoal(ctx context.Context, g *domain.Goal) error {
	now := domain.NowUTC()
	if g.ID == "" {
		g.ID = domain.NewID()
	}
	g.CreatedAt = now
	g.UpdatedAt = now
	_, err := s.execWrite(ctx, `
		INSERT INTO goals (
			id, name, target_cents, current_cents, target_date, account_id, category_id, notes, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		g.ID, g.Name, g.TargetCents, g.CurrentCents, g.TargetDate,
		g.AccountID, g.CategoryID, g.Notes, g.CreatedAt, g.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("create goal: %w", err)
	}
	return nil
}

func (s *Store) UpdateGoal(ctx context.Context, g *domain.Goal) error {
	g.UpdatedAt = domain.NowUTC()
	res, err := s.execWrite(ctx, `
		UPDATE goals SET
			name = ?, target_cents = ?, current_cents = ?, target_date = ?,
			account_id = ?, category_id = ?, notes = ?, updated_at = ?
		WHERE id = ?`,
		g.Name, g.TargetCents, g.CurrentCents, g.TargetDate,
		g.AccountID, g.CategoryID, g.Notes, g.UpdatedAt, g.ID,
	)
	if err != nil {
		return fmt.Errorf("update goal: %w", err)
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

func (s *Store) DeleteGoal(ctx context.Context, id string) error {
	res, err := s.execWrite(ctx, `DELETE FROM goals WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete goal: %w", err)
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
