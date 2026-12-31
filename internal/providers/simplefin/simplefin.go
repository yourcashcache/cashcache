package simplefin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"cashcache/internal/crypto"
	"cashcache/internal/netguard"
	"cashcache/internal/providers"
)

const maxSimpleFINResponseBytes = 32 << 20 // 32 MiB

// Client talks to the SimpleFIN Bridge protocol.
type Client struct {
	HTTPClient        *http.Client
	allowInsecureHTTP bool
}

func newSafeSimpleFINHTTPClient() *http.Client {
	tr := netguard.NewSafeTransport(6 * time.Second)
	tr.ResponseHeaderTimeout = 45 * time.Second
	return &http.Client{
		Timeout:       60 * time.Second,
		Transport:     tr,
		CheckRedirect: simplefinCheckRedirect(false),
	}
}

func simplefinCheckRedirect(allowInsecureHTTP bool) func(req *http.Request, via []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		if allowInsecureHTTP {
			if (req.URL.Scheme != "https" && req.URL.Scheme != "http") || req.URL.Host == "" {
				return errors.New("blocked redirect: invalid HTTP(S) URL")
			}
		} else {
			if _, err := netguard.ValidateHTTPSURL(req.URL.String(), false); err != nil {
				return fmt.Errorf("blocked redirect: %w", err)
			}
		}
		if len(via) > 0 {
			if !strings.EqualFold(req.URL.Scheme, via[0].URL.Scheme) || !strings.EqualFold(req.URL.Host, via[0].URL.Host) {
				return errors.New("blocked cross-origin redirect")
			}
			if auth := via[0].Header.Get("Authorization"); auth != "" && req.Header.Get("Authorization") == "" {
				req.Header.Set("Authorization", auth)
			}
		}
		return nil
	}
}

// NewClient constructs an SSRF-protected SimpleFIN client with sensible HTTP timeouts.
func NewClient() *Client {
	return &Client{
		HTTPClient: newSafeSimpleFINHTTPClient(),
	}
}

// EnableInsecureTestMode disables HTTPS/private-IP checks for local httptest servers only.
func (c *Client) EnableInsecureTestMode() {
	c.allowInsecureHTTP = true
	c.HTTPClient = &http.Client{
		Timeout:       45 * time.Second,
		CheckRedirect: simplefinCheckRedirect(true),
	}
}

func (c *Client) Type() string { return "simplefin" }

func (c *Client) httpClient() *http.Client {
	if c != nil && c.HTTPClient != nil {
		return c.HTTPClient
	}
	return newSafeSimpleFINHTTPClient()
}

func (c *Client) validateURL(raw string) (*url.URL, error) {
	if c != nil && c.allowInsecureHTTP {
		parsed, err := url.Parse(strings.TrimSpace(raw))
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
			return nil, errors.New("invalid HTTP(S) URL")
		}
		return parsed, nil
	}
	return netguard.ValidateHTTPSURL(raw, false)
}

// ClaimSetupToken decodes a base64 SimpleFIN setup token and exchanges it once for a permanent Access URL.
// Returned credentials are wrapped in RedactedString and errors never contain the Access URL.
func (c *Client) ClaimSetupToken(ctx context.Context, setupToken string) (crypto.RedactedString, error) {
	token := strings.TrimSpace(setupToken)
	if token == "" {
		return "", errors.New("setup token is required")
	}

	var decoded []byte
	var err error
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		decoded, err = enc.DecodeString(token)
		if err == nil {
			break
		}
	}
	if err != nil {
		return "", errors.New("invalid base64 SimpleFIN setup token")
	}

	claimURL := strings.TrimSpace(string(decoded))
	if _, err := c.validateURL(claimURL); err != nil {
		return "", errors.New("setup token does not contain a valid HTTPS public claim URL")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, claimURL, nil)
	if err != nil {
		return "", errors.New("failed building SimpleFIN claim request")
	}

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return "", errors.New("SimpleFIN claim request failed")
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized {
		return "", errors.New("SimpleFIN setup token was already claimed or is invalid")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("SimpleFIN claim failed with HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return "", errors.New("failed reading SimpleFIN claim response")
	}
	accessURL := strings.TrimSpace(string(body))
	if _, err := c.validateURL(accessURL); err != nil {
		return "", errors.New("SimpleFIN returned an invalid or disallowed access URL")
	}
	return crypto.RedactedString(accessURL), nil
}

type accountSetResponse struct {
	Errors   []string         `json:"errors"`
	Accounts []accountPayload `json:"accounts"`
}

type accountPayload struct {
	Org struct {
		Domain  string `json:"domain"`
		Name    string `json:"name"`
		SFINURL string `json:"sfin-url"`
	} `json:"org"`
	ID               string               `json:"id"`
	Name             string               `json:"name"`
	Currency         string               `json:"currency"`
	Balance          string               `json:"balance"`
	AvailableBalance string               `json:"available-balance"`
	BalanceDate      int64                `json:"balance-date"`
	Transactions     []transactionPayload `json:"transactions"`
	Holdings         []holdingPayload     `json:"holdings"`
}

type transactionPayload struct {
	ID           string `json:"id"`
	Posted       int64  `json:"posted"`
	TransactedAt int64  `json:"transacted_at"`
	Amount       string `json:"amount"`
	Description  string `json:"description"`
	Payee        string `json:"payee"`
	Memo         string `json:"memo"`
	Pending      bool   `json:"pending"`
}

type holdingPayload struct {
	ID          string `json:"id"`
	Created     int64  `json:"created"`
	Currency    string `json:"currency"`
	CostBasis   string `json:"cost_basis"`
	Description string `json:"description"`
	MarketValue string `json:"market_value"`
	Symbol      string `json:"symbol"`
	Shares      string `json:"shares"`
}

// Sync fetches accounts, transactions (rolling 45d window, or 90d on initial sync), and optional holdings.
func (c *Client) Sync(ctx context.Context, accessURL string, cursor string) (*providers.SyncBatch, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(accessURL), "/")
	parsed, err := c.validateURL(trimmed)
	if err != nil {
		return nil, errors.New("invalid or disallowed SimpleFIN access URL")
	}

	windowDays := 45
	if cursor == "" {
		windowDays = 90
	}
	startUnix := time.Now().UTC().AddDate(0, 0, -windowDays).Unix()

	endpoint := trimmed + "/accounts?start-date=" + strconv.FormatInt(startUnix, 10) + "&pending=1"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, errors.New("failed building SimpleFIN accounts request")
	}

	// Explicitly extract Basic Auth from the Access URL and strip userinfo from the request URL
	// so net/http errors never accidentally embed credentials in URL strings.
	if parsed.User != nil {
		pw, _ := parsed.User.Password()
		req.SetBasicAuth(parsed.User.Username(), pw)
		req.URL.User = nil
	}

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, errors.New("SimpleFIN sync request failed")
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized {
		return &providers.SyncBatch{
			NeedsReauth: true,
			Warnings:    []string{"SimpleFIN access denied; re-check institution connection in SimpleFIN Bridge"},
		}, nil
	}
	if resp.StatusCode == http.StatusPaymentRequired {
		return nil, errors.New("SimpleFIN subscription payment required")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("SimpleFIN sync failed with HTTP %d", resp.StatusCode)
	}

	var payload accountSetResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxSimpleFINResponseBytes)).Decode(&payload); err != nil {
		return nil, errors.New("failed decoding SimpleFIN accounts response")
	}

	batch := &providers.SyncBatch{
		Securities: make(map[string]providers.ProviderSecurity),
		Warnings:   payload.Errors,
		NextCursor: time.Now().UTC().Format(time.RFC3339),
	}

	for _, acc := range payload.Accounts {
		currency := strings.ToUpper(strings.TrimSpace(acc.Currency))
		if currency == "" {
			currency = "USD"
		}
		balCents, err := providers.ParseDecimalToCents(acc.Balance)
		if err != nil {
			batch.Warnings = append(batch.Warnings, fmt.Sprintf("skipped balance for account %q: invalid amount", acc.Name))
			continue
		}
		var availPtr *int64
		if strings.TrimSpace(acc.AvailableBalance) != "" {
			if av, err := providers.ParseDecimalToCents(acc.AvailableBalance); err == nil {
				availPtr = &av
			}
		}
		balDate := ""
		if acc.BalanceDate > 0 {
			balDate = time.Unix(acc.BalanceDate, 0).UTC().Format("2006-01-02")
		}

		accType, accSubtype := inferAccountType(acc.Name, len(acc.Holdings) > 0)
		displayName := strings.TrimSpace(acc.Name)
		if acc.Org.Name != "" && !strings.Contains(strings.ToLower(displayName), strings.ToLower(acc.Org.Name)) {
			displayName = strings.TrimSpace(acc.Org.Name + " " + displayName)
		}

		batch.Accounts = append(batch.Accounts, providers.ProviderAccount{
			ExternalID:            acc.ID,
			Name:                  displayName,
			Type:                  accType,
			Subtype:               accSubtype,
			Currency:              currency,
			CurrentBalanceCents:   balCents,
			AvailableBalanceCents: availPtr,
			BalanceDate:           balDate,
			InstitutionName:       strings.TrimSpace(acc.Org.Name),
			InstitutionDomain:     strings.TrimSpace(acc.Org.Domain),
		})

		for _, tx := range acc.Transactions {
			amtCents, err := providers.ParseDecimalToCents(tx.Amount)
			if err != nil {
				continue
			}
			ts := tx.Posted
			if ts == 0 || tx.Pending {
				if tx.TransactedAt > 0 {
					ts = tx.TransactedAt
				}
			}
			if ts == 0 {
				ts = time.Now().UTC().Unix()
			}
			dateISO := time.Unix(ts, 0).UTC().Format("2006-01-02")
			desc := strings.TrimSpace(tx.Description)
			if desc == "" {
				desc = strings.TrimSpace(tx.Memo)
			}
			if desc == "" {
				desc = strings.TrimSpace(tx.Payee)
			}
			var merchantPtr *string
			if p := strings.TrimSpace(tx.Payee); p != "" {
				merchantPtr = &p
			}
			rawB, _ := json.Marshal(tx)
			rawStr := string(rawB)

			batch.Transactions = append(batch.Transactions, providers.ProviderTransaction{
				AccountExternalID:   acc.ID,
				ExternalID:          tx.ID,
				Date:                dateISO,
				AmountCents:         amtCents,
				Currency:            currency,
				MerchantName:        merchantPtr,
				OriginalDescription: desc,
				Pending:             tx.Pending,
				RawJSON:             &rawStr,
			})
		}

		for _, h := range acc.Holdings {
			qtyMicros, err := providers.ParseDecimalToMicros(h.Shares)
			if err != nil {
				continue
			}
			mvCents, err := providers.ParseDecimalToCents(h.MarketValue)
			if err != nil {
				continue
			}
			var priceMicros int64
			if qtyMicros > 0 {
				// market_value_cents / 100 * 1e6 / (qty_micros / 1e6) = mvCents * 1e10 / qtyMicros
				priceMicros = (mvCents * 10000000000) / qtyMicros
			}
			var costBasisPtr *int64
			if strings.TrimSpace(h.CostBasis) != "" {
				if cb, err := providers.ParseDecimalToCents(h.CostBasis); err == nil {
					costBasisPtr = &cb
				}
			}
			secKey := strings.ToUpper(strings.TrimSpace(h.Symbol))
			if secKey == "" {
				secKey = h.ID
			}
			var tickerPtr *string
			if sym := strings.TrimSpace(h.Symbol); sym != "" {
				u := strings.ToUpper(sym)
				tickerPtr = &u
			}
			secCurr := strings.ToUpper(strings.TrimSpace(h.Currency))
			if secCurr == "" {
				secCurr = currency
			}
			secName := strings.TrimSpace(h.Description)
			if secName == "" {
				secName = secKey
			}
			var pMicrosPtr *int64
			if priceMicros > 0 {
				p := priceMicros
				pMicrosPtr = &p
			}
			batch.Securities[secKey] = providers.ProviderSecurity{
				Ticker:            tickerPtr,
				Name:              secName,
				SecurityType:      "other",
				AssetClassHint:    providers.ClassifyAssetClass(tickerPtr, secName, "other"),
				Currency:          secCurr,
				LatestPriceMicros: pMicrosPtr,
			}
			batch.Holdings = append(batch.Holdings, providers.ProviderHolding{
				AccountExternalID: acc.ID,
				SecurityKey:       secKey,
				QuantityMicros:    qtyMicros,
				PriceMicros:       priceMicros,
				MarketValueCents:  mvCents,
				CostBasisCents:    costBasisPtr,
			})
		}
	}

	return batch, nil
}

func inferAccountType(name string, hasHoldings bool) (string, string) {
	if hasHoldings {
		return "investment", "brokerage"
	}
	lower := strings.ToLower(name)
	switch {
	case strings.Contains(lower, "401k") || strings.Contains(lower, "401(k)"):
		return "investment", "401k"
	case strings.Contains(lower, "roth"):
		return "investment", "roth_ira"
	case strings.Contains(lower, "ira"):
		return "investment", "ira"
	case strings.Contains(lower, "hsa"):
		return "investment", "hsa"
	case strings.Contains(lower, "brokerage") || strings.Contains(lower, "investment"):
		return "investment", "brokerage"
	case strings.Contains(lower, "mortgage"):
		return "loan", "mortgage"
	case strings.Contains(lower, "loan") || strings.Contains(lower, "auto"):
		return "loan", "loan"
	case strings.Contains(lower, "saving"):
		return "depository", "savings"
	case strings.Contains(lower, "checking"):
		return "depository", "checking"
	case strings.Contains(lower, "credit") || strings.Contains(lower, "card") ||
		strings.Contains(lower, "sapphire") || strings.Contains(lower, "amex") ||
		strings.Contains(lower, "american express") || strings.Contains(lower, "blue cash") ||
		strings.Contains(lower, "visa") || strings.Contains(lower, "mastercard") ||
		strings.Contains(lower, "discover") || strings.Contains(lower, "freedom") ||
		strings.Contains(lower, "venture") || strings.Contains(lower, "quicksilver") ||
		strings.Contains(lower, "savor") || strings.Contains(lower, "double cash") ||
		strings.Contains(lower, "custom cash") || strings.Contains(lower, "bilt") ||
		strings.Contains(lower, "barclay") || strings.Contains(lower, "platinum") ||
		strings.Contains(lower, "gold"):
		return "credit", "credit_card"
	default:
		return "depository", "checking"
	}
}
