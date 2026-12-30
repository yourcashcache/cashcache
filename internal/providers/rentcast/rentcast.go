package rentcast

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"cashcache/internal/crypto"
	"cashcache/internal/domain"
)

// Client calls RentCast's official Automated Valuation Model (AVM) REST API.
type Client struct {
	APIKey     crypto.RedactedString
	BaseURL    string
	HTTPClient *http.Client
}

// Valuation holds a normalized property value estimate in exact minor units (cents).
type Valuation struct {
	PriceCents     int64  `json:"price_cents"`
	PriceLowCents  *int64 `json:"price_low_cents,omitempty"`
	PriceHighCents *int64 `json:"price_high_cents,omitempty"`
	EvaluatedAt    string `json:"evaluated_at"`
}

// NewClient constructs a RentCast API client.
func NewClient(apiKey crypto.RedactedString) *Client {
	return &Client{
		APIKey:     apiKey,
		BaseURL:    "https://api.rentcast.io",
		HTTPClient: &http.Client{Timeout: 20 * time.Second},
	}
}

// IsConfigured reports whether a RentCast API key is present.
func (c *Client) IsConfigured() bool {
	return c != nil && c.APIKey.Reveal() != ""
}

func (c *Client) baseURL() string {
	if c != nil && strings.TrimSpace(c.BaseURL) != "" {
		return strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	}
	return "https://api.rentcast.io"
}

func (c *Client) httpClient() *http.Client {
	if c != nil && c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: 20 * time.Second}
}

type avmResponse struct {
	Price          *float64 `json:"price"`
	PriceRangeLow  *float64 `json:"priceRangeLow"`
	PriceRangeHigh *float64 `json:"priceRangeHigh"`
}

// GetValuation fetches a property value estimate for the given street address.
// Errors never embed the configured API key.
func (c *Client) GetValuation(ctx context.Context, address string) (*Valuation, error) {
	if !c.IsConfigured() {
		return nil, errors.New("RentCast is not configured (set RENTCAST_API_KEY or RENTCAST_API_KEY_FILE)")
	}
	trimmed := strings.TrimSpace(address)
	if trimmed == "" {
		return nil, errors.New("property address is required")
	}

	endpoint := c.baseURL() + "/v1/avm/value?address=" + url.QueryEscape(trimmed)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, errors.New("failed building RentCast request")
	}
	req.Header.Set("X-Api-Key", c.APIKey.Reveal())
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, errors.New("RentCast API request failed")
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, errors.New("RentCast API key is invalid or unauthorized")
	case http.StatusNotFound:
		return nil, errors.New("property address not found by RentCast")
	case http.StatusTooManyRequests:
		return nil, errors.New("RentCast monthly API quota reached")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("RentCast API returned HTTP %d", resp.StatusCode)
	}

	var payload avmResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&payload); err != nil {
		return nil, errors.New("failed decoding RentCast response")
	}
	if payload.Price == nil {
		return nil, errors.New("RentCast response did not include a valuation price")
	}

	val := &Valuation{
		PriceCents:  int64(math.Round(*payload.Price * 100.0)),
		EvaluatedAt: domain.NowUTC(),
	}
	if payload.PriceRangeLow != nil {
		v := int64(math.Round(*payload.PriceRangeLow * 100.0))
		val.PriceLowCents = &v
	}
	if payload.PriceRangeHigh != nil {
		v := int64(math.Round(*payload.PriceRangeHigh * 100.0))
		val.PriceHighCents = &v
	}
	return val, nil
}
