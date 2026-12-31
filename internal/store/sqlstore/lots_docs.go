package sqlstore

import (
	"context"
	"fmt"

	"cashcache/internal/domain"
	"cashcache/internal/investments"
	"cashcache/internal/store"
)

func (s *Store) ListTaxLots(ctx context.Context, accountID, securityID string) ([]investments.TaxLot, error) {
	q := `
		SELECT l.id, l.account_id, a.name, l.security_id, COALESCE(sec.ticker, ''), sec.name,
		       l.acquired_date, l.quantity_micros, l.remaining_micros, l.cost_basis_cents,
		       l.source, COALESCE(l.notes, ''), l.created_at, l.updated_at
		FROM investment_lots l
		JOIN accounts a ON a.id = l.account_id
		JOIN securities sec ON sec.id = l.security_id
		WHERE 1=1`
	args := make([]any, 0, 2)
	if accountID != "" {
		q += ` AND l.account_id = ?`
		args = append(args, accountID)
	}
	if securityID != "" {
		q += ` AND l.security_id = ?`
		args = append(args, securityID)
	}
	q += ` ORDER BY l.acquired_date ASC, l.created_at ASC`

	rows, err := s.queryRead(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list tax lots: %w", err)
	}
	defer rows.Close()

	out := make([]investments.TaxLot, 0)
	for rows.Next() {
		var l investments.TaxLot
		var created, updated scanTime
		if err := rows.Scan(
			&l.ID, &l.AccountID, &l.AccountName, &l.SecurityID, &l.Ticker, &l.SecurityName,
			&l.AcquiredDate, &l.QuantityMicros, &l.RemainingMicros, &l.CostBasisCents,
			&l.Source, &l.Notes, &created, &updated,
		); err != nil {
			return nil, fmt.Errorf("scan tax lot: %w", err)
		}
		l.CreatedAt = created.Val
		l.UpdatedAt = updated.Val
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Store) CreateTaxLot(ctx context.Context, lot *investments.TaxLot) error {
	now := domain.NowUTC()
	if lot.ID == "" {
		lot.ID = domain.NewID()
	}
	if lot.RemainingMicros <= 0 {
		lot.RemainingMicros = lot.QuantityMicros
	}
	if lot.Source == "" {
		lot.Source = "manual"
	}
	lot.CreatedAt = now
	lot.UpdatedAt = now
	_, err := s.execWrite(ctx, `
		INSERT INTO investment_lots (
			id, account_id, security_id, acquired_date, quantity_micros,
			remaining_micros, cost_basis_cents, source, notes, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		lot.ID, lot.AccountID, lot.SecurityID, lot.AcquiredDate, lot.QuantityMicros,
		lot.RemainingMicros, lot.CostBasisCents, lot.Source, lot.Notes, lot.CreatedAt, lot.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("create tax lot: %w", err)
	}
	return nil
}

func (s *Store) DeleteTaxLot(ctx context.Context, id string) error {
	res, err := s.execWrite(ctx, `DELETE FROM investment_lots WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete tax lot: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) ListDocuments(ctx context.Context, ownerUserID, entityType, entityID string) ([]domain.DocumentMeta, error) {
	q := `
		SELECT id, owner_user_id, entity_type, entity_id, filename, mime_type,
		       size_bytes, sha256_hex, storage_key, COALESCE(notes, ''), created_at
		FROM documents
		WHERE owner_user_id = ?`
	args := []any{ownerUserID}
	if entityType != "" {
		q += ` AND entity_type = ?`
		args = append(args, entityType)
	}
	if entityID != "" {
		q += ` AND entity_id = ?`
		args = append(args, entityID)
	}
	q += ` ORDER BY created_at DESC`

	rows, err := s.queryRead(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list documents: %w", err)
	}
	defer rows.Close()

	out := make([]domain.DocumentMeta, 0)
	for rows.Next() {
		var d domain.DocumentMeta
		var created scanTime
		if err := rows.Scan(
			&d.ID, &d.OwnerUserID, &d.EntityType, &d.EntityID, &d.Filename, &d.MimeType,
			&d.SizeBytes, &d.SHA256Hex, &d.StorageKey, &d.Notes, &created,
		); err != nil {
			return nil, fmt.Errorf("scan document: %w", err)
		}
		d.CreatedAt = created.Val
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) GetDocument(ctx context.Context, id string) (*domain.DocumentMeta, error) {
	var d domain.DocumentMeta
	var created scanTime
	err := s.queryRowRead(ctx, `
		SELECT id, owner_user_id, entity_type, entity_id, filename, mime_type,
		       size_bytes, sha256_hex, storage_key, COALESCE(notes, ''), created_at
		FROM documents WHERE id = ?`, id,
	).Scan(
		&d.ID, &d.OwnerUserID, &d.EntityType, &d.EntityID, &d.Filename, &d.MimeType,
		&d.SizeBytes, &d.SHA256Hex, &d.StorageKey, &d.Notes, &created,
	)
	if err != nil {
		return nil, store.ErrNotFound
	}
	d.CreatedAt = created.Val
	return &d, nil
}

func (s *Store) CreateDocument(ctx context.Context, doc *domain.DocumentMeta) error {
	if doc.ID == "" {
		doc.ID = domain.NewID()
	}
	doc.CreatedAt = domain.NowUTC()
	_, err := s.execWrite(ctx, `
		INSERT INTO documents (
			id, owner_user_id, entity_type, entity_id, filename, mime_type,
			size_bytes, sha256_hex, storage_key, notes, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		doc.ID, doc.OwnerUserID, doc.EntityType, doc.EntityID, doc.Filename, doc.MimeType,
		doc.SizeBytes, doc.SHA256Hex, doc.StorageKey, doc.Notes, doc.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("create document: %w", err)
	}
	return nil
}

func (s *Store) DeleteDocument(ctx context.Context, id string) error {
	res, err := s.execWrite(ctx, `DELETE FROM documents WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete document: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return store.ErrNotFound
	}
	return nil
}
