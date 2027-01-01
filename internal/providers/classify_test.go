package providers

import "testing"

func TestClassifyAssetClass(t *testing.T) {
	str := func(s string) *string { return &s }
	cases := []struct {
		ticker  *string
		name    string
		secType string
		want    string
	}{
		{str("VGT"), "Vanguard Information Technology ETF", "etf", "us_equity"},
		{str("VFTAX"), "Vanguard FTSE Social Index Fund Admiral", "mutual_fund", "us_equity"},
		{nil, "Instl 500 Index Trust", "mutual_fund", "us_equity"},
		{str("VMFXX"), "Vanguard Federal Money Market Fund", "cash", "cash"},
		{str("VTIAX"), "Vanguard Total International Stock Index", "mutual_fund", "intl_equity"},
		{str("VUSTX"), "Vanguard Long-Term Treasury Fund", "mutual_fund", "fixed_income"},
		{str("BTC-USD"), "Bitcoin USD", "crypto", "crypto"},
		{str("ETH-USD"), "Ethereum USD", "other", "crypto"},
		{str("IBIT"), "iShares Bitcoin Trust ETF", "etf", "crypto"},
		{str("GC=F"), "Gold Futures", "commodity", "alternatives"},
		{str("SI=F"), "Silver Futures", "commodity", "alternatives"},
		{str("GLD"), "SPDR Gold Shares", "etf", "alternatives"},
	}
	for _, tc := range cases {
		if got := ClassifyAssetClass(tc.ticker, tc.name, tc.secType); got != tc.want {
			t.Errorf("ClassifyAssetClass(%v, %q, %q) = %q, want %q", tc.ticker, tc.name, tc.secType, got, tc.want)
		}
	}
}
