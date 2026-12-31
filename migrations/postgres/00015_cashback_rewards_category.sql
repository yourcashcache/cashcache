-- +goose Up
INSERT INTO categories (
    id, group_id, name, icon, color, rollover_enabled, rollover_allow_negative, sort_order
)
SELECT
    'cat-cashback-rewards',
    g.id,
    'Cash Back & Rewards',
    'gift',
    '#2dd4bf',
    FALSE,
    TRUE,
    15
FROM category_groups g
WHERE g.kind = 'income'
  AND NOT EXISTS (
      SELECT 1 FROM categories c
      WHERE LOWER(c.name) IN ('cash back & rewards', 'cash back', 'cashback', 'rewards', 'cash back & rebates')
  )
ORDER BY CASE WHEN LOWER(g.name) = 'income' THEN 0 ELSE 1 END, g.sort_order ASC
LIMIT 1
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM categories WHERE id = 'cat-cashback-rewards';
