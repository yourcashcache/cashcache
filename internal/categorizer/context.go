package categorizer

import (
	"context"
	"strings"

	"cashcache/internal/domain"
	"cashcache/internal/store"
)

// Context holds the preloaded category-name index and learned merchant history
// used to auto-categorize transactions without repeated store queries.
type Context struct {
	CategoryIDByName  map[string]string
	LearnedByMerchant map[string]string
}

// LoadContext loads category groups and up to 2,000 recent transactions to build
// a reusable categorization context.
func LoadContext(ctx context.Context, st store.Store) (*Context, error) {
	groups, err := st.ListGroupsWithCategories(ctx)
	if err != nil {
		return nil, err
	}
	catIDByName := make(map[string]string)
	for _, g := range groups {
		for _, c := range g.Categories {
			catIDByName[strings.ToLower(strings.TrimSpace(c.Name))] = c.ID
		}
	}

	existingTxns := make([]domain.Transaction, 0, 500)
	for offset := 0; offset < 2000; offset += 500 {
		page, _, err := st.ListTransactions(ctx, domain.TransactionFilter{Limit: 500, Offset: offset})
		if err != nil || len(page) == 0 {
			break
		}
		existingTxns = append(existingTxns, page...)
		if len(page) < 500 {
			break
		}
	}
	return &Context{
		CategoryIDByName:  catIDByName,
		LearnedByMerchant: BuildMerchantHistory(existingTxns),
	}, nil
}
