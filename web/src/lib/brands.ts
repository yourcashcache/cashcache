export interface BrandFallback {
  monogram: string;
  color: string;
  label: string;
}

const BRAND_RULES: Array<{ keywords: string[]; meta: BrandFallback }> = [
  { keywords: ['vanguard'], meta: { monogram: 'V', color: '#96151d', label: 'Vanguard' } },
  { keywords: ['american express', 'amex'], meta: { monogram: 'AX', color: '#006fcf', label: 'American Express' } },
  { keywords: ['jpmorgan', 'jp morgan', 'chase'], meta: { monogram: 'CH', color: '#117aca', label: 'Chase' } },
  { keywords: ['ally'], meta: { monogram: 'A', color: '#650360', label: 'Ally' } },
  { keywords: ['fidelity'], meta: { monogram: 'F', color: '#4c8c2b', label: 'Fidelity' } },
  { keywords: ['schwab'], meta: { monogram: 'CS', color: '#00a0df', label: 'Charles Schwab' } },
  { keywords: ['bank of america', 'bofa'], meta: { monogram: 'BA', color: '#012169', label: 'Bank of America' } },
  { keywords: ['wells fargo'], meta: { monogram: 'WF', color: '#d71e28', label: 'Wells Fargo' } },
  { keywords: ['capital one'], meta: { monogram: 'C1', color: '#004977', label: 'Capital One' } },
  { keywords: ['citibank', 'citicard', 'citi '], meta: { monogram: 'CI', color: '#003b70', label: 'Citi' } },
  { keywords: ['discover'], meta: { monogram: 'D', color: '#ff6000', label: 'Discover' } },
  { keywords: ['sofi'], meta: { monogram: 'SF', color: '#00a2c7', label: 'SoFi' } },
  { keywords: ['robinhood'], meta: { monogram: 'RH', color: '#00c805', label: 'Robinhood' } },
  { keywords: ['marcus'], meta: { monogram: 'M', color: '#0b2545', label: 'Marcus' } },
  { keywords: ['usaa'], meta: { monogram: 'US', color: '#12395b', label: 'USAA' } },
  { keywords: ['navy federal'], meta: { monogram: 'NF', color: '#003865', label: 'Navy Federal' } },
  { keywords: ['wealthfront'], meta: { monogram: 'W', color: '#4840bb', label: 'Wealthfront' } },
  { keywords: ['betterment'], meta: { monogram: 'B', color: '#1d6ae5', label: 'Betterment' } },
  { keywords: ['paypal'], meta: { monogram: 'PP', color: '#003087', label: 'PayPal' } },
  { keywords: ['venmo'], meta: { monogram: 'V', color: '#008cff', label: 'Venmo' } },
  { keywords: ['apple card', 'apple cash', 'apple savings'], meta: { monogram: 'AP', color: '#1d1d1f', label: 'Apple' } },
  { keywords: ['e*trade', 'etrade', 'e-trade'], meta: { monogram: 'ET', color: '#6633cc', label: 'E*TRADE' } },
  { keywords: ['morgan stanley'], meta: { monogram: 'MS', color: '#002b51', label: 'Morgan Stanley' } },
  { keywords: ['interactive brokers', 'ibkr'], meta: { monogram: 'IB', color: '#d81222', label: 'Interactive Brokers' } },
  { keywords: ['barclays'], meta: { monogram: 'BA', color: '#00aeef', label: 'Barclays' } },
  { keywords: ['pnc'], meta: { monogram: 'PN', color: '#f58025', label: 'PNC' } },
  { keywords: ['td bank'], meta: { monogram: 'TD', color: '#34b233', label: 'TD Bank' } },
  { keywords: ['u.s. bank', 'us bank', 'usbank'], meta: { monogram: 'US', color: '#0c2074', label: 'U.S. Bank' } },
  { keywords: ['bilt'], meta: { monogram: 'BL', color: '#111827', label: 'Bilt' } },
  { keywords: ['coinbase'], meta: { monogram: 'CB', color: '#0052ff', label: 'Coinbase' } },
  { keywords: ['simplefin'], meta: { monogram: 'SF', color: '#10b981', label: 'SimpleFIN' } }
];

export function matchBrand(...names: Array<string | undefined | null>): BrandFallback | null {
  for (const raw of names) {
    const low = (raw ?? '').toLowerCase().trim();
    if (!low) continue;
    for (const rule of BRAND_RULES) {
      if (rule.keywords.some((kw) => low.includes(kw))) {
        return rule.meta;
      }
    }
  }
  return null;
}
