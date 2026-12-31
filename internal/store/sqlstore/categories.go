package sqlstore

import (
	"context"
	"fmt"

	"cashcache/internal/domain"
	"cashcache/internal/store"
)

type seedGroup struct {
	name       string
	kind       string
	categories []seedCategory
}

type seedCategory struct {
	name     string
	icon     string
	color    string
	rollover bool
}

var defaultSeed = []seedGroup{
	{
		name: "Income",
		kind: "income",
		categories: []seedCategory{
			{name: "Salary", icon: "briefcase", color: "#10b981"},
			{name: "Dividends & Interest", icon: "trending-up", color: "#059669"},
			{name: "Cash Back & Rewards", icon: "gift", color: "#2dd4bf"},
			{name: "Other Income", icon: "plus-circle", color: "#34d399"},
		},
	},
	{
		name: "Essentials",
		kind: "expense",
		categories: []seedCategory{
			{name: "Housing", icon: "home", color: "#6366f1"},
			{name: "Utilities", icon: "zap", color: "#8b5cf6"},
			{name: "Groceries", icon: "shopping-cart", color: "#0ea5e9", rollover: true},
			{name: "Transportation", icon: "car", color: "#f59e0b"},
			{name: "Healthcare", icon: "heart-pulse", color: "#ef4444", rollover: true},
			{name: "Insurance", icon: "shield", color: "#64748b"},
		},
	},
	{
		name: "Lifestyle",
		kind: "expense",
		categories: []seedCategory{
			{name: "Dining Out", icon: "utensils", color: "#f97316", rollover: true},
			{name: "Shopping", icon: "shopping-bag", color: "#ec4899", rollover: true},
			{name: "Entertainment", icon: "film", color: "#a855f7"},
			{name: "Subscriptions", icon: "repeat", color: "#14b8a6"},
			{name: "Travel", icon: "plane", color: "#06b6d4", rollover: true},
		},
	},
	{
		name: "Transfers",
		kind: "transfer",
		categories: []seedCategory{
			{name: "Credit Card Payment", icon: "credit-card", color: "#64748b"},
			{name: "Account Transfer", icon: "arrow-left-right", color: "#64748b"},
		},
	},
}

// SeedDefaultCategories inserts starter category groups and categories if none exist yet.
func (s *Store) SeedDefaultCategories(ctx context.Context) error {
	var count int
	if err := s.queryRowRead(ctx, `SELECT COUNT(*) FROM category_groups`).Scan(&count); err != nil {
		return fmt.Errorf("count category groups: %w", err)
	}
	if count > 0 {
		return nil
	}

	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin seed categories tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	for gi, g := range defaultSeed {
		gid := domain.NewID()
		if _, err := s.txExec(ctx, tx,
			`INSERT INTO category_groups (id, name, kind, sort_order) VALUES (?, ?, ?, ?)`,
			gid, g.name, g.kind, gi*10,
		); err != nil {
			return fmt.Errorf("insert category group %q: %w", g.name, err)
		}
		for ci, c := range g.categories {
			if _, err := s.txExec(ctx, tx, `
				INSERT INTO categories (
					id, group_id, name, icon, color, rollover_enabled, rollover_allow_negative, sort_order
				) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				domain.NewID(), gid, c.name, c.icon, c.color, s.boolArg(c.rollover), s.boolArg(true), ci*10,
			); err != nil {
				return fmt.Errorf("insert category %q: %w", c.name, err)
			}
		}
	}

	return tx.Commit()
}

func (s *Store) ListGroupsWithCategories(ctx context.Context) ([]domain.CategoryGroup, error) {
	gRows, err := s.queryRead(ctx, `
		SELECT id, name, kind, sort_order FROM category_groups ORDER BY sort_order ASC, name ASC`)
	if err != nil {
		return nil, fmt.Errorf("list category groups: %w", err)
	}
	defer gRows.Close()

	groups := make([]domain.CategoryGroup, 0)
	indexByID := make(map[string]int)
	for gRows.Next() {
		var g domain.CategoryGroup
		if err := gRows.Scan(&g.ID, &g.Name, &g.Kind, &g.SortOrder); err != nil {
			return nil, fmt.Errorf("scan category group: %w", err)
		}
		g.Categories = make([]domain.Category, 0)
		indexByID[g.ID] = len(groups)
		groups = append(groups, g)
	}
	if err := gRows.Err(); err != nil {
		return nil, err
	}

	cRows, err := s.queryRead(ctx, `
		SELECT id, group_id, name, icon, color, rollover_enabled, rollover_allow_negative,
		       rollover_cap_cents, budget_cadence, sinking_target_cents, sinking_target_date,
		       is_archived, sort_order
		FROM categories
		ORDER BY sort_order ASC, name ASC`)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	defer cRows.Close()

	for cRows.Next() {
		var c domain.Category
		var roll, allowNeg, archived scanBool
		if err := cRows.Scan(
			&c.ID, &c.GroupID, &c.Name, &c.Icon, &c.Color,
			&roll, &allowNeg, &c.RolloverCapCents, &c.BudgetCadence, &c.SinkingTargetCents, &c.SinkingTargetDate,
			&archived, &c.SortOrder,
		); err != nil {
			return nil, fmt.Errorf("scan category: %w", err)
		}
		c.RolloverEnabled = roll.Val
		c.RolloverAllowNegative = allowNeg.Val
		c.IsArchived = archived.Val
		if c.BudgetCadence == "" {
			c.BudgetCadence = "monthly"
		}
		if idx, ok := indexByID[c.GroupID]; ok {
			groups[idx].Categories = append(groups[idx].Categories, c)
		}
	}
	return groups, cRows.Err()
}

func (s *Store) CreateGroup(ctx context.Context, group *domain.CategoryGroup) error {
	if group.ID == "" {
		group.ID = domain.NewID()
	}
	_, err := s.execWrite(ctx,
		`INSERT INTO category_groups (id, name, kind, sort_order) VALUES (?, ?, ?, ?)`,
		group.ID, group.Name, group.Kind, group.SortOrder,
	)
	if isUniqueConstraintErr(err) {
		return store.ErrConflict
	}
	if err != nil {
		return fmt.Errorf("create category group: %w", err)
	}
	return nil
}

func (s *Store) CreateCategory(ctx context.Context, cat *domain.Category) error {
	if cat.ID == "" {
		cat.ID = domain.NewID()
	}
	if cat.Icon == "" {
		cat.Icon = "tag"
	}
	if cat.Color == "" {
		cat.Color = "#64748b"
	}
	if cat.BudgetCadence == "" {
		cat.BudgetCadence = "monthly"
	}
	_, err := s.execWrite(ctx, `
		INSERT INTO categories (
			id, group_id, name, icon, color, rollover_enabled, rollover_allow_negative,
			rollover_cap_cents, budget_cadence, sinking_target_cents, sinking_target_date,
			is_archived, sort_order
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		cat.ID, cat.GroupID, cat.Name, cat.Icon, cat.Color,
		s.boolArg(cat.RolloverEnabled), s.boolArg(cat.RolloverAllowNegative),
		cat.RolloverCapCents, cat.BudgetCadence, cat.SinkingTargetCents, cat.SinkingTargetDate,
		s.boolArg(cat.IsArchived), cat.SortOrder,
	)
	if isUniqueConstraintErr(err) {
		return store.ErrConflict
	}
	if err != nil {
		return fmt.Errorf("create category: %w", err)
	}
	return nil
}

func (s *Store) UpdateCategory(ctx context.Context, cat *domain.Category) error {
	if cat.BudgetCadence == "" {
		cat.BudgetCadence = "monthly"
	}
	res, err := s.execWrite(ctx, `
		UPDATE categories SET
			group_id = ?, name = ?, icon = ?, color = ?, rollover_enabled = ?,
			rollover_allow_negative = ?, rollover_cap_cents = ?,
			budget_cadence = ?, sinking_target_cents = ?, sinking_target_date = ?,
			is_archived = ?, sort_order = ?
		WHERE id = ?`,
		cat.GroupID, cat.Name, cat.Icon, cat.Color, s.boolArg(cat.RolloverEnabled),
		s.boolArg(cat.RolloverAllowNegative), cat.RolloverCapCents,
		cat.BudgetCadence, cat.SinkingTargetCents, cat.SinkingTargetDate,
		s.boolArg(cat.IsArchived), cat.SortOrder, cat.ID,
	)
	if isUniqueConstraintErr(err) {
		return store.ErrConflict
	}
	if err != nil {
		return fmt.Errorf("update category: %w", err)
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
