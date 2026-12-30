package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"cashcache/internal/domain"
	"cashcache/internal/store"
)

func (s *Store) GetInstitutionIcon(ctx context.Context, cacheKey string) (*domain.InstitutionIcon, error) {
	var ic domain.InstitutionIcon
	var fetchedAt, updatedAt scanTime
	err := s.queryRowRead(ctx, `
		SELECT cache_key, display_name, domain, content_type, data_base64, brand_color, source, fetched_at, updated_at
		FROM institution_icons
		WHERE cache_key = ?`, cacheKey,
	).Scan(
		&ic.CacheKey, &ic.DisplayName, &ic.Domain, &ic.ContentType, &ic.DataBase64,
		&ic.BrandColor, &ic.Source, &fetchedAt, &updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get institution icon: %w", err)
	}
	ic.FetchedAt = fetchedAt.Val
	ic.UpdatedAt = updatedAt.Val
	return &ic, nil
}

func (s *Store) UpsertInstitutionIcon(ctx context.Context, icon *domain.InstitutionIcon) error {
	now := domain.NowUTC()
	if icon.FetchedAt == "" {
		icon.FetchedAt = now
	}
	icon.UpdatedAt = now
	if icon.Source == "" {
		icon.Source = "domain"
	}
	_, err := s.execWrite(ctx, `
		INSERT INTO institution_icons (
			cache_key, display_name, domain, content_type, data_base64, brand_color, source, fetched_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(cache_key) DO UPDATE SET
			display_name = CASE WHEN excluded.display_name <> '' THEN excluded.display_name ELSE institution_icons.display_name END,
			domain = COALESCE(NULLIF(excluded.domain, ''), institution_icons.domain),
			content_type = excluded.content_type,
			data_base64 = excluded.data_base64,
			brand_color = COALESCE(NULLIF(excluded.brand_color, ''), institution_icons.brand_color),
			source = excluded.source,
			fetched_at = excluded.fetched_at,
			updated_at = excluded.updated_at`,
		icon.CacheKey, icon.DisplayName, icon.Domain, icon.ContentType, icon.DataBase64,
		icon.BrandColor, icon.Source, icon.FetchedAt, icon.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("upsert institution icon: %w", err)
	}
	return nil
}

func (s *Store) ListStaleInstitutionIcons(ctx context.Context, olderThanRFC3339 string) ([]domain.InstitutionIcon, error) {
	rows, err := s.queryRead(ctx, `
		SELECT cache_key, display_name, domain, content_type, data_base64, brand_color, source, fetched_at, updated_at
		FROM institution_icons
		WHERE source = 'domain' AND domain IS NOT NULL AND domain <> '' AND fetched_at < ?
		ORDER BY fetched_at ASC`, olderThanRFC3339)
	if err != nil {
		return nil, fmt.Errorf("list stale institution icons: %w", err)
	}
	defer rows.Close()

	out := make([]domain.InstitutionIcon, 0)
	for rows.Next() {
		var ic domain.InstitutionIcon
		var fetchedAt, updatedAt scanTime
		if err := rows.Scan(
			&ic.CacheKey, &ic.DisplayName, &ic.Domain, &ic.ContentType, &ic.DataBase64,
			&ic.BrandColor, &ic.Source, &fetchedAt, &updatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan stale institution icon: %w", err)
		}
		ic.FetchedAt = fetchedAt.Val
		ic.UpdatedAt = updatedAt.Val
		out = append(out, ic)
	}
	return out, rows.Err()
}

func (s *Store) UpdateConnectionInstitution(ctx context.Context, id string, institutionID, institutionDomain, iconKey, brandColor *string) error {
	res, err := s.execWrite(ctx, `
		UPDATE provider_connections
		SET institution_id = COALESCE(NULLIF(?, ''), institution_id),
		    institution_domain = COALESCE(NULLIF(?, ''), institution_domain),
		    icon_key = COALESCE(NULLIF(?, ''), icon_key),
		    brand_color = COALESCE(NULLIF(?, ''), brand_color)
		WHERE id = ?`,
		institutionID, institutionDomain, iconKey, brandColor, id,
	)
	if err != nil {
		return fmt.Errorf("update connection institution: %w", err)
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

func (s *Store) UpdateAccountInstitution(ctx context.Context, id string, institutionName, institutionDomain, iconKey, brandColor *string) error {
	res, err := s.execWrite(ctx, `
		UPDATE accounts
		SET institution_name = COALESCE(NULLIF(?, ''), institution_name),
		    institution_domain = COALESCE(NULLIF(?, ''), institution_domain),
		    icon_key = COALESCE(NULLIF(?, ''), icon_key),
		    brand_color = COALESCE(NULLIF(?, ''), brand_color),
		    updated_at = ?
		WHERE id = ?`,
		institutionName, institutionDomain, iconKey, brandColor, domain.NowUTC(), id,
	)
	if err != nil {
		return fmt.Errorf("update account institution: %w", err)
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
