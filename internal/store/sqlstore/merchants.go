package sqlstore

import (
	"context"
	"fmt"
	"strings"

	"cashcache/internal/domain"
	"cashcache/internal/store"
)

func (s *Store) ListMerchantAliases(ctx context.Context) ([]domain.MerchantAlias, error) {
	rows, err := s.queryRead(ctx, `
		SELECT id, pattern, canonical_name, category_id, created_at
		FROM merchant_aliases
		ORDER BY LENGTH(pattern) DESC, pattern ASC`)
	if err != nil {
		return nil, fmt.Errorf("list merchant aliases: %w", err)
	}
	defer rows.Close()

	out := make([]domain.MerchantAlias, 0)
	for rows.Next() {
		var a domain.MerchantAlias
		var created scanTime
		if err := rows.Scan(&a.ID, &a.Pattern, &a.CanonicalName, &a.CategoryID, &created); err != nil {
			return nil, fmt.Errorf("scan merchant alias: %w", err)
		}
		a.CreatedAt = created.Val
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) UpsertMerchantAlias(ctx context.Context, alias *domain.MerchantAlias) error {
	if alias.ID == "" {
		alias.ID = domain.NewID()
	}
	alias.Pattern = strings.ToLower(strings.TrimSpace(alias.Pattern))
	alias.CanonicalName = strings.TrimSpace(alias.CanonicalName)
	alias.CreatedAt = domain.NowUTC()
	_, err := s.execWrite(ctx, `
		INSERT INTO merchant_aliases (id, pattern, canonical_name, category_id, created_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(pattern) DO UPDATE SET
			canonical_name = excluded.canonical_name,
			category_id = excluded.category_id`,
		alias.ID, alias.Pattern, alias.CanonicalName, alias.CategoryID, alias.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("upsert merchant alias: %w", err)
	}
	return nil
}

func (s *Store) DeleteMerchantAlias(ctx context.Context, id string) error {
	res, err := s.execWrite(ctx, `DELETE FROM merchant_aliases WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete merchant alias: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return store.ErrNotFound
	}
	return nil
}
