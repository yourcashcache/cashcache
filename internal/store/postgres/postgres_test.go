package postgres

import (
	"context"
	"os"
	"testing"

	"cashcache/internal/domain"
	"cashcache/internal/providers"
)

func TestPostgresFullStoreSuite(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_URL not set; skipping PostgreSQL integration test")
	}

	st, err := Open(dsn)
	if err != nil {
		t.Fatalf("postgres.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	ctx := context.Background()
	if st.Engine() != "postgres" {
		t.Fatalf("expected engine=postgres, got %s", st.Engine())
	}

	if err := st.SeedDefaultCategories(ctx); err != nil {
		t.Fatalf("SeedDefaultCategories 1: %v", err)
	}
	if err := st.SeedDefaultCategories(ctx); err != nil {
		t.Fatalf("SeedDefaultCategories 2: %v", err)
	}

	// Users, TOTP & Sessions
	u := &domain.User{
		Username:     "pguser-" + domain.NewID()[:8],
		PasswordHash: "hash",
		Role:         "owner",
	}
	if err := st.CreateUser(ctx, u); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	enc := "encrypted-totp"
	if err := st.UpdateUserTOTP(ctx, u.ID, &enc); err != nil {
		t.Fatalf("UpdateUserTOTP: %v", err)
	}
	dek := "wrapped-pg-dek"
	if err := st.UpdateUserDEK(ctx, u.ID, dek, 2); err != nil {
		t.Fatalf("UpdateUserDEK: %v", err)
	}
	gotU, err := st.GetUserByUsername(ctx, u.Username)
	if err != nil || !gotU.TOTPEnabled {
		t.Fatalf("expected TOTPEnabled=true, got %+v err=%v", gotU, err)
	}
	if gotU.EncryptedDEK == nil || *gotU.EncryptedDEK != dek || gotU.DEKVersion != 2 {
		t.Fatalf("expected EncryptedDEK=%q DEKVersion=2, got %+v", dek, gotU)
	}
	ownerID := u.ID
	ownerConn := &domain.ProviderConnection{
		OwnerUserID:          &ownerID,
		Provider:             "simplefin",
		InstitutionName:      "PG Bank",
		EncryptedCredentials: "env1:dummy",
		Status:               "healthy",
	}
	if err := st.CreateConnection(ctx, ownerConn); err != nil {
		t.Fatalf("CreateConnection: %v", err)
	}
	gotConn, err := st.GetConnection(ctx, ownerConn.ID)
	if err != nil || gotConn.OwnerUserID == nil || *gotConn.OwnerUserID != ownerID {
		t.Fatalf("expected connection OwnerUserID=%q, got %+v err=%v", ownerID, gotConn, err)
	}
	users, err := st.ListUsers(ctx)
	if err != nil || len(users) == 0 {
		t.Fatalf("ListUsers failed: %v", err)
	}

	// Accounts & Balance Snapshots
	acc := &domain.Account{
		Name:                "PG Checking",
		Type:                "depository",
		Subtype:             "checking",
		Currency:            "USD",
		CurrentBalanceCents: 250000,
		IncludeInNetWorth:   true,
		IncludeInBudget:     true,
	}
	if err := st.CreateAccount(ctx, acc); err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}

	// Categories, Budgets, Splits, Tags & Rules
	groups, err := st.ListGroupsWithCategories(ctx)
	if err != nil || len(groups) < 2 {
		t.Fatalf("ListGroupsWithCategories failed: %v", err)
	}
	catA := groups[1].Categories[0].ID
	catB := groups[1].Categories[2].ID
	month := domain.TodayISO()[:7]

	if err := st.UpsertBudgetPeriod(ctx, &domain.BudgetPeriod{
		CategoryID:    catA,
		Month:         month,
		BudgetedCents: 100000,
	}); err != nil {
		t.Fatalf("UpsertBudgetPeriod: %v", err)
	}

	txn := &domain.Transaction{
		AccountID:           acc.ID,
		Date:                domain.TodayISO(),
		AmountCents:         -10000,
		OriginalDescription: "PG Store",
		DisplayName:         "PG Store",
		Status:              "posted",
		Type:                "expense",
		IsManual:            true,
	}
	if err := st.CreateTransaction(ctx, txn); err != nil {
		t.Fatalf("CreateTransaction: %v", err)
	}

	if err := st.ReplaceTransactionSplits(ctx, txn.ID, []domain.TransactionSplit{
		{CategoryID: &catA, AmountCents: -6000},
		{CategoryID: &catB, AmountCents: -4000},
	}); err != nil {
		t.Fatalf("ReplaceTransactionSplits: %v", err)
	}

	tag := &domain.Tag{Name: "pg-tag-" + domain.NewID()[:6], Color: "#10b981"}
	if err := st.CreateTag(ctx, tag); err != nil {
		t.Fatalf("CreateTag: %v", err)
	}
	if err := st.ReplaceTransactionTags(ctx, txn.ID, []string{tag.ID}); err != nil {
		t.Fatalf("ReplaceTransactionTags: %v", err)
	}
	txns, total, err := st.ListTransactions(ctx, domain.TransactionFilter{TagID: tag.ID})
	if err != nil || total != 1 || len(txns[0].Splits) != 2 || len(txns[0].Tags) != 1 {
		t.Fatalf("ListTransactions tag filter unexpected: total=%d err=%v", total, err)
	}

	// Bulk insert idempotent (ON CONFLICT DO NOTHING)
	ext := "csv:pg-" + domain.NewID()[:6]
	imp, skip, err := st.BulkInsertIdempotent(ctx, []domain.Transaction{{
		AccountID:           acc.ID,
		ExternalID:          &ext,
		Date:                domain.TodayISO(),
		AmountCents:         -1200,
		OriginalDescription: "PG Coffee",
		DisplayName:         "PG Coffee",
		Type:                "expense",
		IsManual:            true,
	}})
	if err != nil || imp != 1 || skip != 0 {
		t.Fatalf("BulkInsertIdempotent 1 failed: imp=%d skip=%d err=%v", imp, skip, err)
	}
	imp, skip, err = st.BulkInsertIdempotent(ctx, []domain.Transaction{{
		AccountID:           acc.ID,
		ExternalID:          &ext,
		Date:                domain.TodayISO(),
		AmountCents:         -1200,
		OriginalDescription: "PG Coffee",
		DisplayName:         "PG Coffee",
		Type:                "expense",
		IsManual:            true,
	}})
	if err != nil || imp != 0 || skip != 1 {
		t.Fatalf("BulkInsertIdempotent 2 failed: imp=%d skip=%d err=%v", imp, skip, err)
	}

	// Connection + synced account + pending->posted fuzzy date diff
	conn := &domain.ProviderConnection{
		Provider:             "simplefin",
		InstitutionName:      "PG Bank",
		EncryptedCredentials: "enc",
	}
	if err := st.CreateConnection(ctx, conn); err != nil {
		t.Fatalf("CreateConnection: %v", err)
	}
	sAccID, _, err := st.UpsertSyncedAccount(ctx, conn.ID, providers.ProviderAccount{
		ExternalID:          "pg-ext-1",
		Name:                "Synced Checking",
		Type:                "depository",
		Subtype:             "checking",
		Currency:            "USD",
		CurrentBalanceCents: 50000,
	})
	if err != nil {
		t.Fatalf("UpsertSyncedAccount: %v", err)
	}
	if _, _, err := st.UpsertSyncedTransaction(ctx, sAccID, providers.ProviderTransaction{
		AccountExternalID:   "pg-ext-1",
		ExternalID:          "pg-pend-1",
		Date:                domain.TodayISO(),
		AmountCents:         -2500,
		OriginalDescription: "Cafe",
		Pending:             true,
	}); err != nil {
		t.Fatalf("UpsertSyncedTransaction pending: %v", err)
	}
	if action, _, err := st.UpsertSyncedTransaction(ctx, sAccID, providers.ProviderTransaction{
		AccountExternalID:   "pg-ext-1",
		ExternalID:          "pg-post-1",
		Date:                domain.TodayISO(),
		AmountCents:         -2500,
		OriginalDescription: "Cafe Posted",
		Pending:             false,
	}); err != nil || action != "updated" {
		t.Fatalf("expected pending->posted update, got action=%s err=%v", action, err)
	}

	// Holdings & dividends
	ticker := "VTI"
	if _, err := st.CreateManualHolding(ctx, domain.HoldingView{
		AccountID:        acc.ID,
		Ticker:           &ticker,
		SecurityName:     "Vanguard Total Stock",
		SecurityType:     "etf",
		AssetClass:       "us_equity",
		QuantityMicros:   10000000,
		MarketValueCents: 280000,
	}); err != nil {
		t.Fatalf("CreateManualHolding: %v", err)
	}
	holdings, err := st.ListLatestHoldings(ctx)
	if err != nil || len(holdings) == 0 {
		t.Fatalf("ListLatestHoldings failed: %v", err)
	}

	// Backfill snapshots
	if _, err := st.BackfillBalanceSnapshots(ctx, 5); err != nil {
		t.Fatalf("BackfillBalanceSnapshots: %v", err)
	}

	// Recurring rule + auto-post
	rule := &domain.RecurringRule{
		AccountID:     acc.ID,
		Name:          "PG Rent",
		AmountCents:   -100000,
		Type:          "expense",
		Frequency:     "monthly",
		IntervalCount: 1,
		StartDate:     domain.TodayISO(),
		NextDueDate:   domain.TodayISO(),
		AutoPost:      false,
		IsActive:      true,
	}
	if err := st.CreateRecurringRule(ctx, rule); err != nil {
		t.Fatalf("CreateRecurringRule: %v", err)
	}
	if _, err := st.PostRecurringOccurrence(ctx, rule, domain.TodayISO(), "2027-01-28"); err != nil {
		t.Fatalf("PostRecurringOccurrence: %v", err)
	}
}
