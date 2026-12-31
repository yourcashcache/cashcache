package api

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"cashcache/internal/domain"
	"cashcache/internal/merchant"
	"cashcache/internal/store"
)

func (s *Server) handleReviewQueue(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	now := time.Now().UTC()
	recentCutoff := now.AddDate(0, 0, -45).Format("2006-01-02")
	historyCutoff := now.AddDate(-1, 0, 0).Format("2006-01-02")
	today := now.Format("2006-01-02")

	includeAll := r.URL.Query().Get("include_all") == "true" || r.URL.Query().Get("include_all") == "1"
	aliases, _ := s.store.ListMerchantAliases(ctx)
	suggestions, _ := s.store.FindTransferSuggestions(ctx, 60)
	transferTxnIDs := make(map[string]bool, len(suggestions)*2)
	for _, sug := range suggestions {
		transferTxnIDs[sug.TransactionID1] = true
		transferTxnIDs[sug.TransactionID2] = true
	}

	histTxns, _ := s.loadPostedTxnsInRange(ctx, historyCutoff, today)
	seenMerchantBefore := make(map[string]bool)
	dupKeyCounts := make(map[string]int)
	for _, t := range histTxns {
		mName, _ := merchant.ApplyAliases(merchantSourceString(t), aliases)
		mKey := merchant.CanonicalKey(mName)
		if t.Date < recentCutoff && mKey != "" {
			seenMerchantBefore[mKey] = true
		}
		if t.Date >= recentCutoff {
			dk := fmt.Sprintf("%s|%d|%s", t.AccountID, t.AmountCents, mKey)
			dupKeyCounts[dk]++
		}
	}

	filter := domain.TransactionFilter{
		UnreviewedOnly: !includeAll,
		StartDate:      recentCutoff,
		Status:         "posted",
		Limit:          300,
	}
	if includeAll {
		filter.UnreviewedOnly = false
	}
	txns, _, err := s.store.ListTransactions(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load review queue")
		return
	}

	items := make([]domain.ReviewQueueItem, 0, len(txns))
	counts := domain.ReviewQueueCounts{
		TransferSuggestions: len(suggestions),
	}

	for _, t := range txns {
		if t.Status != "posted" {
			continue
		}
		if !includeAll && t.ReviewedAt != nil {
			continue
		}
		reasons := make([]string, 0, 3)
		priority := 1

		absAmt := t.AmountCents
		if absAmt < 0 {
			absAmt = -absAmt
		}
		mName, _ := merchant.ApplyAliases(merchantSourceString(t), aliases)
		mKey := merchant.CanonicalKey(mName)
		dk := fmt.Sprintf("%s|%d|%s", t.AccountID, t.AmountCents, mKey)

		if t.CategoryID == nil && t.Type != "transfer" {
			reasons = append(reasons, "Uncategorized")
			priority += 4
			counts.Uncategorized++
		}
		if transferTxnIDs[t.ID] {
			reasons = append(reasons, "Possible transfer")
			priority += 3
		}
		if dupKeyCounts[dk] >= 2 && t.Type != "transfer" {
			reasons = append(reasons, "Possible duplicate")
			priority += 3
			counts.PossibleDuplicates++
		}
		if absAmt >= 50_000 && t.Type == "expense" {
			reasons = append(reasons, fmt.Sprintf("Large charge ($%d)", absAmt/100))
			priority += 2
			counts.LargeCharges++
		}
		if mKey != "" && !seenMerchantBefore[mKey] && t.Type == "expense" {
			reasons = append(reasons, "New merchant")
			priority += 1
			counts.NewMerchants++
		}
		if len(reasons) == 0 {
			reasons = append(reasons, "New synced")
		}
		counts.Unreviewed++
		items = append(items, domain.ReviewQueueItem{
			Transaction: t,
			Reasons:     reasons,
			Priority:    priority,
		})
	}

	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Priority != items[j].Priority {
			return items[i].Priority > items[j].Priority
		}
		return items[i].Transaction.Date > items[j].Transaction.Date
	})
	counts.Total = len(items)

	writeJSON(w, http.StatusOK, domain.ReviewQueueResponse{
		Items:               items,
		Counts:              counts,
		TransferSuggestions: suggestions,
	})
}

func (s *Server) handleMarkReviewed(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs      []string `json:"ids"`
		Reviewed *bool    `json:"reviewed"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(req.IDs) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"updated": 0})
		return
	}
	if len(req.IDs) > 500 {
		writeError(w, http.StatusBadRequest, "maximum 500 transaction IDs per request")
		return
	}
	rev := true
	if req.Reviewed != nil {
		rev = *req.Reviewed
	}
	n, err := s.store.MarkTransactionsReviewed(r.Context(), req.IDs, rev)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update review status")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": n})
}

func (s *Server) handleTransferSuggestions(w http.ResponseWriter, r *http.Request) {
	days := 60
	if raw := r.URL.Query().Get("days"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v >= 7 && v <= 365 {
			days = v
		}
	}
	sugs, err := s.store.FindTransferSuggestions(r.Context(), days)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to find transfer suggestions")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"suggestions": sugs})
}

func (s *Server) handleLinkTransfer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TransactionID1 string `json:"transaction_id_1"`
		TransactionID2 string `json:"transaction_id_2"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := s.store.LinkTransferPair(r.Context(), strings.TrimSpace(req.TransactionID1), strings.TrimSpace(req.TransactionID2)); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"linked": true})
}

func (s *Server) handleUnlinkTransfer(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.store.UnlinkTransferPair(r.Context(), id); err != nil {
		writeError(w, http.StatusNotFound, "transaction not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"unlinked": true})
}

func merchantSourceString(t domain.Transaction) string {
	if t.MerchantName != nil && strings.TrimSpace(*t.MerchantName) != "" {
		return *t.MerchantName
	}
	if strings.TrimSpace(t.DisplayName) != "" {
		return t.DisplayName
	}
	return t.OriginalDescription
}

func (s *Server) handleListMerchants(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("search")))
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 && v <= 500 {
			limit = v
		}
	}

	aliases, err := s.store.ListMerchantAliases(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load merchant aliases")
		return
	}

	now := time.Now().UTC()
	txns, _ := s.loadPostedTxnsInRange(ctx, now.AddDate(-2, 0, 0).Format("2006-01-02"), now.Format("2006-01-02"))

	type agg struct {
		name     string
		visits   int
		total    int64
		lastDate string
		hasAlias bool
		catCount map[string]int
		catName  map[string]string
		months   map[string]bool
	}
	groups := make(map[string]*agg)
	for _, t := range txns {
		if t.Type == "transfer" || t.Type == "investment" {
			continue
		}
		name, matchedAlias := merchant.ApplyAliases(merchantSourceString(t), aliases)
		key := merchant.CanonicalKey(name)
		if key == "" {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(name), search) && !strings.Contains(strings.ToLower(t.OriginalDescription), search) {
			continue
		}
		g := groups[key]
		if g == nil {
			g = &agg{
				name:     name,
				catCount: make(map[string]int),
				catName:  make(map[string]string),
				months:   make(map[string]bool),
			}
			groups[key] = g
		}
		g.visits++
		if t.AmountCents < 0 {
			g.total += -t.AmountCents
		} else {
			g.total += t.AmountCents
		}
		if t.Date > g.lastDate {
			g.lastDate = t.Date
		}
		if matchedAlias != nil {
			g.hasAlias = true
		}
		if t.CategoryID != nil && *t.CategoryID != "" {
			g.catCount[*t.CategoryID]++
			if t.CategoryName != nil {
				g.catName[*t.CategoryID] = *t.CategoryName
			}
		}
		if len(t.Date) >= 7 {
			g.months[t.Date[:7]] = true
		}
	}

	summaries := make([]domain.MerchantSummary, 0, len(groups))
	for _, g := range groups {
		var domID, domName *string
		bestC := 0
		for cid, cnt := range g.catCount {
			if cnt > bestC {
				bestC = cnt
				cID := cid
				cName := g.catName[cid]
				domID = &cID
				domName = &cName
			}
		}
		avg := int64(0)
		if g.visits > 0 {
			avg = g.total / int64(g.visits)
		}
		summaries = append(summaries, domain.MerchantSummary{
			CanonicalName:        g.name,
			VisitCount:           g.visits,
			TotalSpentCents:      g.total,
			AvgTicketCents:       avg,
			LastDate:             g.lastDate,
			DominantCategoryID:   domID,
			DominantCategoryName: domName,
			IsRecurring:          len(g.months) >= 3 && g.visits >= 3,
			HasAlias:             g.hasAlias,
		})
	}
	sort.Slice(summaries, func(i, j int) bool {
		if summaries[i].TotalSpentCents != summaries[j].TotalSpentCents {
			return summaries[i].TotalSpentCents > summaries[j].TotalSpentCents
		}
		return summaries[i].CanonicalName < summaries[j].CanonicalName
	})
	if len(summaries) > limit {
		summaries = summaries[:limit]
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"merchants": summaries,
		"aliases":   aliases,
	})
}

func (s *Server) handleMerchantInsights(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rawName := strings.TrimSpace(r.URL.Query().Get("name"))
	if rawName == "" {
		writeError(w, http.StatusBadRequest, "name query parameter is required")
		return
	}

	aliases, _ := s.store.ListMerchantAliases(ctx)
	targetCanon, targetAlias := merchant.ApplyAliases(rawName, aliases)
	targetKey := merchant.CanonicalKey(targetCanon)
	if targetKey == "" {
		targetKey = merchant.CanonicalKey(rawName)
		targetCanon = rawName
	}

	now := time.Now().UTC()
	curYear := strconv.Itoa(now.Year())
	prevYear := strconv.Itoa(now.Year() - 1)
	txns, _ := s.loadPostedTxnsInRange(ctx, now.AddDate(-2, 0, 0).Format("2006-01-02"), now.Format("2006-01-02"))

	rawVariantsMap := make(map[string]bool)
	monthlyTotals := make(map[string]int64)
	catCounts := make(map[string]int)
	catNames := make(map[string]string)
	recent := make([]domain.Transaction, 0)
	monthsSeen := make(map[string]bool)

	var total, ytd, prevYr int64
	visits := 0

	for _, t := range txns {
		mName, _ := merchant.ApplyAliases(merchantSourceString(t), aliases)
		if merchant.CanonicalKey(mName) != targetKey {
			continue
		}
		visits++
		amt := t.AmountCents
		if amt < 0 {
			amt = -amt
		}
		total += amt
		if strings.HasPrefix(t.Date, curYear) {
			ytd += amt
		} else if strings.HasPrefix(t.Date, prevYear) {
			prevYr += amt
		}
		if t.OriginalDescription != "" {
			rawVariantsMap[t.OriginalDescription] = true
		}
		if len(t.Date) >= 7 {
			mk := t.Date[:7]
			monthlyTotals[mk] += amt
			monthsSeen[mk] = true
		}
		if t.CategoryID != nil && *t.CategoryID != "" {
			catCounts[*t.CategoryID]++
			if t.CategoryName != nil {
				catNames[*t.CategoryID] = *t.CategoryName
			}
		}
		if len(recent) < 25 {
			recent = append(recent, t)
		}
	}

	rawVariants := make([]string, 0, len(rawVariantsMap))
	for v := range rawVariantsMap {
		rawVariants = append(rawVariants, v)
	}
	sort.Strings(rawVariants)

	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	trend := make([]domain.MonthlyAmountPoint, 0, 12)
	for i := 11; i >= 0; i-- {
		m := monthStart.AddDate(0, -i, 0).Format("2006-01")
		trend = append(trend, domain.MonthlyAmountPoint{
			Month:       m,
			AmountCents: monthlyTotals[m],
		})
	}

	var domID, domName *string
	bestC := 0
	for cid, cnt := range catCounts {
		if cnt > bestC {
			bestC = cnt
			cID := cid
			cName := catNames[cid]
			domID = &cID
			domName = &cName
		}
	}
	var yoy *float64
	if prevYr > 0 {
		pct := math.Round((float64(ytd-prevYr)/float64(prevYr))*1000) / 10
		yoy = &pct
	}
	avg := int64(0)
	if visits > 0 {
		avg = total / int64(visits)
	}

	writeJSON(w, http.StatusOK, domain.MerchantInsights{
		CanonicalName:        targetCanon,
		RawVariants:          rawVariants,
		TotalSpentCents:      total,
		YTDSpentCents:        ytd,
		PriorYearSpentCents:  prevYr,
		YoYDeltaPct:          yoy,
		VisitCount:           visits,
		AvgTicketCents:       avg,
		IsRecurring:          len(monthsSeen) >= 3 && visits >= 3,
		DominantCategoryID:   domID,
		DominantCategoryName: domName,
		MonthlyTrend:         trend,
		RecentTransactions:   recent,
		Alias:                targetAlias,
	})
}

func (s *Server) handleUpsertMerchantAlias(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Pattern         string  `json:"pattern"`
		CanonicalName   string  `json:"canonical_name"`
		CategoryID      *string `json:"category_id"`
		ApplyToExisting bool    `json:"apply_to_existing"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	pat := merchant.CanonicalKey(req.Pattern)
	canon := strings.TrimSpace(req.CanonicalName)
	if pat == "" || canon == "" {
		writeError(w, http.StatusBadRequest, "pattern and canonical_name are required")
		return
	}

	alias := &domain.MerchantAlias{
		Pattern:       pat,
		CanonicalName: canon,
		CategoryID:    req.CategoryID,
	}
	if err := s.store.UpsertMerchantAlias(r.Context(), alias); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save merchant alias")
		return
	}

	updated := 0
	if req.ApplyToExisting {
		updated = s.applyMerchantAliasToHistory(r.Context(), *alias)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"alias":   alias,
		"updated": updated,
	})
}

func (s *Server) applyMerchantAliasToHistory(ctx context.Context, alias domain.MerchantAlias) int {
	txns, _, err := s.store.ListTransactions(ctx, domain.TransactionFilter{Limit: 500})
	if err != nil {
		return 0
	}
	pat := merchant.CanonicalKey(alias.Pattern)
	updated := 0
	for i := range txns {
		t := txns[i]
		src := merchantSourceString(t)
		rawKey := merchant.CanonicalKey(src)
		origKey := merchant.CanonicalKey(t.OriginalDescription)
		if !strings.Contains(rawKey, pat) && !strings.Contains(origKey, pat) {
			continue
		}
		canon := alias.CanonicalName
		t.DisplayName = canon
		t.MerchantName = &canon
		if alias.CategoryID != nil && *alias.CategoryID != "" && t.CategoryID == nil {
			t.CategoryID = alias.CategoryID
		}
		if err := s.store.UpdateTransaction(ctx, &t); err == nil {
			updated++
		}
	}
	return updated
}

func (s *Server) handleDeleteMerchantAlias(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.store.DeleteMerchantAlias(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "merchant alias not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete merchant alias")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}
