package plaid

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"cashcache/internal/crypto"
	"cashcache/internal/providers"
)

// Client talks directly to Plaid's REST API using standard net/http.
type Client struct {
	ClientID    string
	Secret      crypto.RedactedString
	Env         string
	BaseURL     string
	RedirectURI string
	WebhookURL  string
	HTTPClient  *http.Client
}

// NewClient constructs a Plaid client for the given environment (sandbox|development|production).
func NewClient(clientID string, secret crypto.RedactedString, env, redirectURI string) *Client {
	env = strings.ToLower(strings.TrimSpace(env))
	if env == "" {
		env = "sandbox"
	}
	return &Client{
		ClientID:    strings.TrimSpace(clientID),
		Secret:      secret,
		Env:         env,
		BaseURL:     resolveBaseURL(env),
		RedirectURI: strings.TrimSpace(redirectURI),
		HTTPClient:  &http.Client{Timeout: 45 * time.Second},
	}
}

func resolveBaseURL(env string) string {
	switch env {
	case "production":
		return "https://production.plaid.com"
	case "development":
		return "https://development.plaid.com"
	default:
		return "https://sandbox.plaid.com"
	}
}

// IsConfigured reports whether Plaid API credentials are present.
func (c *Client) IsConfigured() bool {
	return c != nil && c.ClientID != "" && c.Secret.Reveal() != ""
}

func (c *Client) Type() string { return "plaid" }

func (c *Client) baseURL() string {
	if c.BaseURL != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return resolveBaseURL(c.Env)
}

func (c *Client) httpClient() *http.Client {
	if c != nil && c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: 45 * time.Second}
}

type apiError struct {
	ErrorType    string `json:"error_type"`
	ErrorCode    string `json:"error_code"`
	ErrorMessage string `json:"error_message"`
}

func (e *apiError) Error() string {
	if e.ErrorCode != "" {
		return fmt.Sprintf("plaid %s: %s", e.ErrorCode, e.ErrorMessage)
	}
	return e.ErrorMessage
}

func (c *Client) post(ctx context.Context, path string, body map[string]any, out any) error {
	if !c.IsConfigured() {
		return errors.New("Plaid is not configured (set PLAID_CLIENT_ID and PLAID_SECRET)")
	}
	payload := make(map[string]any, len(body)+2)
	for k, v := range body {
		payload[k] = v
	}
	payload["client_id"] = c.ClientID
	payload["secret"] = c.Secret.Reveal()

	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal plaid request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL()+path, bytes.NewReader(raw))
	if err != nil {
		return errors.New("failed building plaid request")
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return errors.New("plaid API request failed")
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var pErr apiError
		if decErr := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&pErr); decErr == nil && pErr.ErrorCode != "" {
			return &pErr
		}
		return fmt.Errorf("plaid %s returned HTTP %d", path, resp.StatusCode)
	}
	if out != nil {
		if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(out); err != nil {
			return fmt.Errorf("decode plaid %s response: %w", path, err)
		}
	}
	return nil
}

// CreateLinkToken creates a Plaid Link token for initial linking or Update Mode re-authentication.
func (c *Client) CreateLinkToken(ctx context.Context, userID, accessTokenForUpdate string) (string, error) {
	body := map[string]any{
		"user":          map[string]string{"client_user_id": userID},
		"client_name":   "CashCache",
		"country_codes": []string{"US"},
		"language":      "en",
	}
	if accessTokenForUpdate != "" {
		body["access_token"] = accessTokenForUpdate
	} else {
		body["products"] = []string{"transactions"}
		body["optional_products"] = []string{"investments"}
		body["transactions"] = map[string]any{"days_requested": 730}
	}
	if c.RedirectURI != "" {
		body["redirect_uri"] = c.RedirectURI
	}
	if c.WebhookURL != "" {
		body["webhook"] = c.WebhookURL
	}

	var res struct {
		LinkToken string `json:"link_token"`
	}
	if err := c.post(ctx, "/link/token/create", body, &res); err != nil {
		return "", err
	}
	return res.LinkToken, nil
}

// ExchangePublicToken exchanges a short-lived public_token from Plaid Link for a permanent access_token.
func (c *Client) ExchangePublicToken(ctx context.Context, publicToken string) (crypto.RedactedString, string, error) {
	var res struct {
		AccessToken string `json:"access_token"`
		ItemID      string `json:"item_id"`
	}
	if err := c.post(ctx, "/item/public_token/exchange", map[string]any{
		"public_token": strings.TrimSpace(publicToken),
	}, &res); err != nil {
		return "", "", err
	}
	return crypto.RedactedString(res.AccessToken), res.ItemID, nil
}

// RemoveItem revokes a Plaid Item via /item/remove. Treats ITEM_NOT_FOUND as success.
func (c *Client) RemoveItem(ctx context.Context, accessToken string) error {
	if err := c.post(ctx, "/item/remove", map[string]any{
		"access_token": accessToken,
	}, nil); err != nil {
		var pErr *apiError
		if errors.As(err, &pErr) && pErr.ErrorCode == "ITEM_NOT_FOUND" {
			return nil
		}
		return err
	}
	return nil
}

type accountsResponse struct {
	Accounts []struct {
		AccountID string  `json:"account_id"`
		Name      string  `json:"name"`
		Mask      *string `json:"mask"`
		Type      string  `json:"type"`
		Subtype   string  `json:"subtype"`
		Balances  struct {
			Current            *float64 `json:"current"`
			Available          *float64 `json:"available"`
			ISOCurrencyCode    *string  `json:"iso_currency_code"`
			UnofficialCurrency *string  `json:"unofficial_currency_code"`
		} `json:"balances"`
	} `json:"accounts"`
}

type txnSyncResponse struct {
	Added    []plaidTxn `json:"added"`
	Modified []plaidTxn `json:"modified"`
	Removed  []struct {
		TransactionID string `json:"transaction_id"`
	} `json:"removed"`
	NextCursor string `json:"next_cursor"`
	HasMore    bool   `json:"has_more"`
}

type plaidTxn struct {
	AccountID               string  `json:"account_id"`
	TransactionID           string  `json:"transaction_id"`
	PendingTransactionID    *string `json:"pending_transaction_id"`
	Amount                  float64 `json:"amount"` // Positive = outflow in Plaid!
	ISOCurrencyCode         *string `json:"iso_currency_code"`
	Date                    string  `json:"date"`
	AuthorizedDate          *string `json:"authorized_date"`
	Name                    string  `json:"name"`
	MerchantName            *string `json:"merchant_name"`
	Pending                 bool    `json:"pending"`
	PersonalFinanceCategory *struct {
		Primary  string `json:"primary"`
		Detailed string `json:"detailed"`
	} `json:"personal_finance_category"`
}

type holdingsResponse struct {
	Securities []struct {
		SecurityID      string   `json:"security_id"`
		TickerSymbol    *string  `json:"ticker_symbol"`
		Name            string   `json:"name"`
		CUSIP           *string  `json:"cusip"`
		ISIN            *string  `json:"isin"`
		Type            string   `json:"type"`
		ISOCurrencyCode *string  `json:"iso_currency_code"`
		ClosePrice      *float64 `json:"close_price"`
		ClosePriceAsOf  *string  `json:"close_price_as_of"`
	} `json:"securities"`
	Holdings []struct {
		AccountID        string   `json:"account_id"`
		SecurityID       string   `json:"security_id"`
		Quantity         float64  `json:"quantity"`
		InstitutionPrice float64  `json:"institution_price"`
		InstitutionValue float64  `json:"institution_value"`
		CostBasis        *float64 `json:"cost_basis"`
	} `json:"holdings"`
}

type investmentTxnsResponse struct {
	InvestmentTransactions []struct {
		InvestmentTransactionID string   `json:"investment_transaction_id"`
		AccountID               string   `json:"account_id"`
		SecurityID              *string  `json:"security_id"`
		Date                    string   `json:"date"`
		Name                    string   `json:"name"`
		Quantity                float64  `json:"quantity"`
		Amount                  float64  `json:"amount"`
		Price                   float64  `json:"price"`
		Fees                    *float64 `json:"fees"`
		Type                    string   `json:"type"`
		Subtype                 string   `json:"subtype"`
		ISOCurrencyCode         *string  `json:"iso_currency_code"`
	} `json:"investment_transactions"`
	TotalInvestmentTransactions int `json:"total_investment_transactions"`
}

// FetchInstitution retrieves institution branding metadata (name, official base64 PNG logo, primary color, URL)
// for a linked Plaid Item using /item/get and /institutions/get_by_id.
func (c *Client) FetchInstitution(ctx context.Context, accessToken string) (*providers.ProviderInstitution, error) {
	var itemRes struct {
		Item struct {
			InstitutionID *string `json:"institution_id"`
		} `json:"item"`
	}
	if err := c.post(ctx, "/item/get", map[string]any{"access_token": accessToken}, &itemRes); err != nil {
		return nil, err
	}
	if itemRes.Item.InstitutionID == nil || strings.TrimSpace(*itemRes.Item.InstitutionID) == "" {
		return nil, errors.New("plaid item has no institution_id")
	}
	instID := strings.TrimSpace(*itemRes.Item.InstitutionID)

	var instRes struct {
		Institution struct {
			InstitutionID string  `json:"institution_id"`
			Name          string  `json:"name"`
			URL           *string `json:"url"`
			PrimaryColor  *string `json:"primary_color"`
			Logo          *string `json:"logo"`
		} `json:"institution"`
	}
	if err := c.post(ctx, "/institutions/get_by_id", map[string]any{
		"institution_id": instID,
		"country_codes":  []string{"US"},
		"options":        map[string]any{"include_optional_metadata": true},
	}, &instRes); err != nil {
		return nil, err
	}
	inst := &providers.ProviderInstitution{
		ID:   instID,
		Name: strings.TrimSpace(instRes.Institution.Name),
	}
	if instRes.Institution.URL != nil {
		inst.Domain = strings.TrimSpace(*instRes.Institution.URL)
	}
	if instRes.Institution.PrimaryColor != nil {
		inst.PrimaryColor = strings.TrimSpace(*instRes.Institution.PrimaryColor)
	}
	if instRes.Institution.Logo != nil {
		inst.LogoPNG = strings.TrimSpace(*instRes.Institution.Logo)
	}
	return inst, nil
}

// Sync fetches accounts, paginated /transactions/sync updates, and best-effort investment holdings/activity.
func (c *Client) Sync(ctx context.Context, accessToken string, cursor string) (*providers.SyncBatch, error) {
	batch := &providers.SyncBatch{
		Securities: make(map[string]providers.ProviderSecurity),
		NextCursor: cursor,
	}

	// Best-effort institution branding fetch (never fails sync)
	if inst, err := c.FetchInstitution(ctx, accessToken); err == nil && inst != nil {
		batch.Institution = inst
	}

	// 1. Accounts & balances
	var accRes accountsResponse
	if err := c.post(ctx, "/accounts/get", map[string]any{"access_token": accessToken}, &accRes); err != nil {
		var pErr *apiError
		if errors.As(err, &pErr) && pErr.ErrorCode == "ITEM_LOGIN_REQUIRED" {
			batch.NeedsReauth = true
			batch.Warnings = append(batch.Warnings, pErr.ErrorMessage)
			return batch, nil
		}
		return nil, err
	}

	hasInvestment := false
	for _, a := range accRes.Accounts {
		accType := normalizePlaidAccountType(a.Type)
		if accType == "investment" {
			hasInvestment = true
		}
		curr := "USD"
		if a.Balances.ISOCurrencyCode != nil && *a.Balances.ISOCurrencyCode != "" {
			curr = strings.ToUpper(*a.Balances.ISOCurrencyCode)
		}
		var balCents int64
		if a.Balances.Current != nil {
			balCents, _ = providers.ParseDecimalToCents(fmt.Sprintf("%.2f", *a.Balances.Current))
		}
		var availPtr *int64
		if a.Balances.Available != nil {
			av, _ := providers.ParseDecimalToCents(fmt.Sprintf("%.2f", *a.Balances.Available))
			availPtr = &av
		}
		subtype := a.Subtype
		if subtype == "" {
			subtype = "other"
		}
		batch.Accounts = append(batch.Accounts, providers.ProviderAccount{
			ExternalID:            a.AccountID,
			Name:                  a.Name,
			Mask:                  a.Mask,
			Type:                  accType,
			Subtype:               subtype,
			Currency:              curr,
			CurrentBalanceCents:   balCents,
			AvailableBalanceCents: availPtr,
		})
	}

	// 2. Paginated /transactions/sync loop with retry on TRANSACTIONS_SYNC_MUTATION_DURING_PAGINATION
	for attempt := 0; attempt < 3; attempt++ {
		cur := cursor
		var pageTxns []providers.ProviderTransaction
		var pageRemoved []string
		mutated := false
		skipTxnSync := false

		for page := 0; page < 50; page++ {
			reqBody := map[string]any{
				"access_token": accessToken,
				"count":        500,
			}
			if cur != "" {
				reqBody["cursor"] = cur
			}
			var syncRes txnSyncResponse
			if err := c.post(ctx, "/transactions/sync", reqBody, &syncRes); err != nil {
				var pErr *apiError
				if errors.As(err, &pErr) {
					switch pErr.ErrorCode {
					case "ITEM_LOGIN_REQUIRED":
						batch.NeedsReauth = true
						batch.Warnings = append(batch.Warnings, pErr.ErrorMessage)
						return batch, nil
					case "TRANSACTIONS_SYNC_MUTATION_DURING_PAGINATION":
						if attempt < 2 {
							mutated = true
						} else {
							return nil, err
						}
					case "PRODUCT_NOT_READY":
						batch.Warnings = append(batch.Warnings, "transactions sync: Plaid is still preparing initial transaction history — try syncing again shortly")
						skipTxnSync = true
					case "PRODUCTS_NOT_SUPPORTED", "NO_ACCOUNTS":
						if hasInvestment {
							skipTxnSync = true
						} else {
							return nil, err
						}
					default:
						return nil, err
					}
					if mutated || skipTxnSync {
						break
					}
				}
				return nil, err
			}

			for _, t := range syncRes.Added {
				pageTxns = append(pageTxns, convertPlaidTxn(t))
			}
			for _, t := range syncRes.Modified {
				pageTxns = append(pageTxns, convertPlaidTxn(t))
			}
			for _, rem := range syncRes.Removed {
				if rem.TransactionID != "" {
					pageRemoved = append(pageRemoved, rem.TransactionID)
				}
			}

			cur = syncRes.NextCursor
			if !syncRes.HasMore {
				break
			}
		}

		if mutated {
			continue
		}
		if !skipTxnSync {
			batch.Transactions = append(batch.Transactions, pageTxns...)
			batch.RemovedExternalIDs = append(batch.RemovedExternalIDs, pageRemoved...)
			batch.NextCursor = cur
		}
		break
	}

	// 3. Best-effort investments sync when investment accounts exist
	if hasInvestment {
		c.syncInvestments(ctx, accessToken, cursor == "", batch)
	}

	return batch, nil
}

func convertPlaidTxn(t plaidTxn) providers.ProviderTransaction {
	// CRITICAL: Plaid reports positive values for outflows (expenses) and negative for inflows (income).
	// Negate to match our convention: negative = outflow, positive = inflow.
	amtCents, _ := providers.ParseDecimalToCents(fmt.Sprintf("%.2f", -t.Amount))
	curr := "USD"
	if t.ISOCurrencyCode != nil && *t.ISOCurrencyCode != "" {
		curr = strings.ToUpper(*t.ISOCurrencyCode)
	}
	pendingExt := ""
	if t.PendingTransactionID != nil {
		pendingExt = *t.PendingTransactionID
	}
	rawB, _ := json.Marshal(t)
	rawStr := string(rawB)
	var catHint string
	if t.PersonalFinanceCategory != nil {
		catHint = mapPlaidCategoryHint(t.PersonalFinanceCategory.Primary, t.PersonalFinanceCategory.Detailed)
	}
	return providers.ProviderTransaction{
		AccountExternalID:   t.AccountID,
		ExternalID:          t.TransactionID,
		PendingExternalID:   pendingExt,
		Date:                t.Date,
		AuthorizedDate:      t.AuthorizedDate,
		AmountCents:         amtCents,
		Currency:            curr,
		MerchantName:        t.MerchantName,
		OriginalDescription: t.Name,
		CategoryHint:        catHint,
		Pending:             t.Pending,
		RawJSON:             &rawStr,
	}
}

func (c *Client) syncInvestments(ctx context.Context, accessToken string, fullHistory bool, batch *providers.SyncBatch) {
	var holdRes holdingsResponse
	if err := c.post(ctx, "/investments/holdings/get", map[string]any{"access_token": accessToken}, &holdRes); err != nil {
		if !isIgnorableProductErr(err) {
			batch.Warnings = append(batch.Warnings, "holdings sync: "+err.Error())
		}
		return
	}

	for _, sec := range holdRes.Securities {
		curr := "USD"
		if sec.ISOCurrencyCode != nil && *sec.ISOCurrencyCode != "" {
			curr = strings.ToUpper(*sec.ISOCurrencyCode)
		}
		var pricePtr *int64
		if sec.ClosePrice != nil {
			p, _ := providers.ParseDecimalToMicros(fmt.Sprintf("%.6f", *sec.ClosePrice))
			pricePtr = &p
		}
		secType := normalizeSecurityType(sec.Type)
		batch.Securities[sec.SecurityID] = providers.ProviderSecurity{
			Ticker:            sec.TickerSymbol,
			Name:              sec.Name,
			CUSIP:             sec.CUSIP,
			ISIN:              sec.ISIN,
			SecurityType:      secType,
			AssetClassHint:    providers.ClassifyAssetClass(sec.TickerSymbol, sec.Name, secType),
			Currency:          curr,
			LatestPriceMicros: pricePtr,
			PriceAsOf:         sec.ClosePriceAsOf,
		}
	}
	for _, h := range holdRes.Holdings {
		qty, _ := providers.ParseDecimalToMicros(fmt.Sprintf("%.6f", h.Quantity))
		price, _ := providers.ParseDecimalToMicros(fmt.Sprintf("%.6f", h.InstitutionPrice))
		mv, _ := providers.ParseDecimalToCents(fmt.Sprintf("%.2f", h.InstitutionValue))
		var cbPtr *int64
		if h.CostBasis != nil {
			cb, _ := providers.ParseDecimalToCents(fmt.Sprintf("%.2f", *h.CostBasis))
			cbPtr = &cb
		}
		batch.Holdings = append(batch.Holdings, providers.ProviderHolding{
			AccountExternalID: h.AccountID,
			SecurityKey:       h.SecurityID,
			QuantityMicros:    qty,
			PriceMicros:       price,
			MarketValueCents:  mv,
			CostBasisCents:    cbPtr,
		})
	}

	lookbackDays := 90
	if fullHistory {
		lookbackDays = 730
	}
	endDate := time.Now().UTC().Format("2006-01-02")
	startDate := time.Now().UTC().AddDate(0, 0, -lookbackDays).Format("2006-01-02")

	const pageSize = 500
	offset := 0
	for page := 0; page < 20; page++ {
		var invRes investmentTxnsResponse
		if err := c.post(ctx, "/investments/transactions/get", map[string]any{
			"access_token": accessToken,
			"start_date":   startDate,
			"end_date":     endDate,
			"options": map[string]any{
				"count":  pageSize,
				"offset": offset,
			},
		}, &invRes); err != nil {
			if !isIgnorableProductErr(err) {
				batch.Warnings = append(batch.Warnings, "investment transactions sync: "+err.Error())
			}
			return
		}

		for _, it := range invRes.InvestmentTransactions {
			qty, _ := providers.ParseDecimalToMicros(fmt.Sprintf("%.6f", it.Quantity))
			price, _ := providers.ParseDecimalToMicros(fmt.Sprintf("%.6f", it.Price))
			amt, _ := providers.ParseDecimalToCents(fmt.Sprintf("%.2f", it.Amount))
			var fees int64
			if it.Fees != nil {
				fees, _ = providers.ParseDecimalToCents(fmt.Sprintf("%.2f", *it.Fees))
			}
			curr := "USD"
			if it.ISOCurrencyCode != nil && *it.ISOCurrencyCode != "" {
				curr = strings.ToUpper(*it.ISOCurrencyCode)
			}
			secKey := ""
			if it.SecurityID != nil {
				secKey = *it.SecurityID
			}
			rawB, _ := json.Marshal(it)
			rawStr := string(rawB)
			batch.InvestmentTxns = append(batch.InvestmentTxns, providers.ProviderInvestmentTxn{
				AccountExternalID: it.AccountID,
				SecurityKey:       secKey,
				ExternalID:        it.InvestmentTransactionID,
				Date:              it.Date,
				Subtype:           normalizeInvSubtype(it.Subtype, it.Type),
				QuantityMicros:    qty,
				PriceMicros:       price,
				FeesCents:         fees,
				AmountCents:       amt,
				Currency:          curr,
				Description:       it.Name,
				RawJSON:           &rawStr,
			})
		}

		offset += len(invRes.InvestmentTransactions)
		if len(invRes.InvestmentTransactions) == 0 {
			break
		}
		if invRes.TotalInvestmentTransactions > 0 {
			if offset >= invRes.TotalInvestmentTransactions {
				break
			}
		} else if len(invRes.InvestmentTransactions) < pageSize {
			break
		}
	}
}

func isIgnorableProductErr(err error) bool {
	var pErr *apiError
	if !errors.As(err, &pErr) {
		return false
	}
	return pErr.ErrorCode == "PRODUCTS_NOT_SUPPORTED" || pErr.ErrorCode == "NO_INVESTMENT_ACCOUNTS" || pErr.ErrorCode == "PRODUCT_NOT_READY"
}

func normalizePlaidAccountType(t string) string {
	switch strings.ToLower(t) {
	case "depository", "credit", "loan", "investment":
		return strings.ToLower(t)
	default:
		return "asset"
	}
}

func normalizeSecurityType(t string) string {
	switch strings.ToLower(t) {
	case "equity", "etf", "mutual fund", "mutual_fund":
		if strings.Contains(strings.ToLower(t), "mutual") {
			return "mutual_fund"
		}
		return strings.ToLower(t)
	case "fixed income", "bond":
		return "bond"
	case "cash":
		return "cash"
	case "cryptocurrency", "crypto":
		return "crypto"
	default:
		return "other"
	}
}

func mapPlaidCategoryHint(primary, detailed string) string {
	p := strings.ToUpper(strings.TrimSpace(primary))
	d := strings.ToUpper(strings.TrimSpace(detailed))

	switch d {
	case "INCOME_WAGES":
		return "Salary"
	case "INCOME_DIVIDENDS", "INCOME_INTEREST_EARNED":
		return "Dividends & Interest"
	case "FOOD_AND_DRINK_GROCERIES":
		return "Groceries"
	case "FOOD_AND_DRINK_RESTAURANT", "FOOD_AND_DRINK_COFFEE", "FOOD_AND_DRINK_FAST_FOOD", "FOOD_AND_DRINK_BEER_WINE_AND_LIQUOR":
		return "Dining Out"
	case "RENT_AND_UTILITIES_RENT":
		return "Housing"
	case "RENT_AND_UTILITIES_GAS_AND_ELECTRICITY", "RENT_AND_UTILITIES_INTERNET_AND_CABLE", "RENT_AND_UTILITIES_SEWAGE_AND_WASTE_MANAGEMENT", "RENT_AND_UTILITIES_TELEPHONE", "RENT_AND_UTILITIES_WATER":
		return "Utilities"
	case "LOAN_PAYMENTS_CREDIT_CARD_PAYMENT":
		return "Credit Card Payment"
	case "LOAN_PAYMENTS_MORTGAGE_PAYMENT":
		return "Housing"
	case "GENERAL_SERVICES_INSURANCE":
		return "Insurance"
	case "GENERAL_SERVICES_CHILDCARE":
		return "Childcare"
	case "GENERAL_SERVICES_EDUCATION":
		return "Education"
	case "GENERAL_MERCHANDISE_PET_SUPPLIES", "GENERAL_SERVICES_VETERINARY":
		return "Pets"
	case "PERSONAL_CARE_GYMS_AND_FITNESS_CENTERS":
		return "Fitness"
	case "PERSONAL_CARE_HAIR_AND_BEAUTY", "PERSONAL_CARE_LAUNDRY_AND_DRY_CLEANING", "PERSONAL_CARE_OTHER_PERSONAL_CARE":
		return "Personal Care"
	case "HOME_IMPROVEMENT_REPAIR_AND_MAINTENANCE", "HOME_IMPROVEMENT_HARDWARE", "HOME_IMPROVEMENT_OTHER_HOME_IMPROVEMENT":
		return "Home Maintenance"
	case "GOVERNMENT_AND_NON_PROFIT_DONATIONS":
		return "Gifts & Charity"
	case "GOVERNMENT_AND_NON_PROFIT_TAX_PAYMENT":
		return "Taxes"
	case "GENERAL_SERVICES_ACCOUNTING_AND_FINANCIAL_PLANNING", "GENERAL_SERVICES_CONSULTING_AND_LEGAL":
		return "Professional Services"
	case "ENTERTAINMENT_TV_AND_MOVIES", "ENTERTAINMENT_MUSIC_AND_AUDIO", "ENTERTAINMENT_VIDEO_GAMES":
		return "Subscriptions"
	}

	switch p {
	case "INCOME":
		return "Other Income"
	case "FOOD_AND_DRINK":
		return "Dining Out"
	case "RENT_AND_UTILITIES":
		return "Utilities"
	case "HOME_IMPROVEMENT":
		return "Home Maintenance"
	case "PERSONAL_CARE":
		return "Personal Care"
	case "TRANSPORTATION":
		return "Transportation"
	case "MEDICAL":
		return "Healthcare"
	case "GENERAL_MERCHANDISE":
		return "Shopping"
	case "ENTERTAINMENT":
		return "Entertainment"
	case "TRAVEL":
		return "Travel"
	case "TRANSFER_IN", "TRANSFER_OUT":
		return "Account Transfer"
	case "LOAN_PAYMENTS":
		return "Housing"
	default:
		return ""
	}
}

func normalizeInvSubtype(sub, typ string) string {
	s := strings.ToLower(sub)
	switch s {
	case "buy", "sell", "dividend", "interest", "fee", "tax", "transfer", "split":
		return s
	}
	t := strings.ToLower(typ)
	switch t {
	case "buy", "sell", "fee", "transfer":
		return t
	default:
		return "other"
	}
}

// WebhookJWK holds the public JWK returned by Plaid's /webhook_verification_key/get endpoint.
type WebhookJWK struct {
	Alg       string `json:"alg"`
	Crv       string `json:"crv"`
	Kid       string `json:"kid"`
	Kty       string `json:"kty"`
	X         string `json:"x"`
	Y         string `json:"y"`
	ExpiredAt *int64 `json:"expired_at"`
}

// GetWebhookVerificationKey retrieves the public JWK used to verify a Plaid-Verification webhook JWT.
func (c *Client) GetWebhookVerificationKey(ctx context.Context, keyID string) (*WebhookJWK, error) {
	if strings.TrimSpace(keyID) == "" {
		return nil, errors.New("key_id is required")
	}
	var resp struct {
		Key WebhookJWK `json:"key"`
	}
	if err := c.post(ctx, "/webhook_verification_key/get", map[string]any{"key_id": keyID}, &resp); err != nil {
		return nil, err
	}
	return &resp.Key, nil
}
