import { formatMoney, type FormatMoneyOptions } from './format';
import type { Account } from './types';

export const ASSET_CLASS_OPTIONS: { value: string; label: string }[] = [
  { value: 'us_equity', label: 'US Equity' },
  { value: 'intl_equity', label: 'Intl Equity' },
  { value: 'fixed_income', label: 'Fixed Income' },
  { value: 'cash', label: 'Cash' },
  { value: 'crypto', label: 'Crypto' },
  { value: 'alternatives', label: 'Alternatives' },
  { value: 'unclassified', label: 'Unclassified' }
];

export const SECURITY_TYPE_OPTIONS: { value: string; label: string }[] = [
  { value: 'etf', label: 'ETF' },
  { value: 'mutual_fund', label: 'Mutual Fund' },
  { value: 'equity', label: 'Stock / Equity' },
  { value: 'bond', label: 'Bond' },
  { value: 'cash', label: 'Cash' },
  { value: 'crypto', label: 'Crypto' },
  { value: 'commodity', label: 'Precious Metal / Commodity' },
  { value: 'other', label: 'Other' }
];

export const ACCOUNT_SUBTYPE_OPTIONS: Record<Account['type'], string[]> = {
  depository: ['checking', 'savings', 'money_market', 'cd', 'other'],
  investment: ['brokerage', '401k', 'ira', 'roth_ira', 'hsa', '529', 'other'],
  asset: ['real_estate', 'crypto', 'precious_metals', 'vehicle', 'private_equity', 'collectible', 'other'],
  credit: ['credit_card', 'line_of_credit', 'other'],
  loan: ['mortgage', 'auto', 'student', 'personal', 'other'],
  liability: ['other', 'private_loan']
};

export const HOLDINGS_ASSET_SUBTYPES = new Set([
  'crypto',
  'crypto_wallet',
  'crypto_exchange',
  'precious_metals',
  'metals',
  'private_equity'
]);

export const CRYPTO_ACCOUNT_SUBTYPES = new Set([
  'crypto',
  'crypto_wallet',
  'crypto_exchange'
]);

export const PRECIOUS_METALS_ACCOUNT_SUBTYPES = new Set([
  'precious_metals',
  'metals'
]);

export const GRAMS_PER_TROY_OZ = 31.1034768;

export const METAL_PRESETS = [
  { id: 'gold', label: 'Gold', symbol: 'GC=F', defaultName: 'Gold Bullion' },
  { id: 'silver', label: 'Silver', symbol: 'SI=F', defaultName: 'Silver Bullion' },
  { id: 'platinum', label: 'Platinum', symbol: 'PL=F', defaultName: 'Platinum Bullion' },
  { id: 'palladium', label: 'Palladium', symbol: 'PA=F', defaultName: 'Palladium Bullion' }
] as const;

export function isCryptoAccount(acc?: Pick<Account, 'type' | 'subtype'> | null): boolean {
  if (!acc) return false;
  return CRYPTO_ACCOUNT_SUBTYPES.has((acc.subtype || '').toLowerCase().trim());
}

export function isPreciousMetalsAccount(acc?: Pick<Account, 'type' | 'subtype'> | null): boolean {
  if (!acc) return false;
  return PRECIOUS_METALS_ACCOUNT_SUBTYPES.has((acc.subtype || '').toLowerCase().trim());
}

export function isPhysicalAssetAccount(acc?: Pick<Account, 'type' | 'subtype'> | null): boolean {
  return Boolean(acc && acc.type === 'asset' && !isCryptoAccount(acc));
}

export function isAssetPageAccount(acc?: Pick<Account, 'type' | 'subtype'> | null): boolean {
  return Boolean(acc && (acc.type === 'asset' || isCryptoAccount(acc)));
}

export function defaultHoldingFieldsForAccount(
  acc?: Pick<Account, 'type' | 'subtype'> | null
): { securityType: string; assetClass: string } {
  if (isCryptoAccount(acc)) {
    return { securityType: 'crypto', assetClass: 'crypto' };
  }
  if (PRECIOUS_METALS_ACCOUNT_SUBTYPES.has((acc?.subtype || '').toLowerCase().trim())) {
    return { securityType: 'commodity', assetClass: 'alternatives' };
  }
  return { securityType: 'etf', assetClass: 'us_equity' };
}

export function isHoldingsAccount(acc: Pick<Account, 'type' | 'subtype'>): boolean {
  if (acc.type === 'investment') return true;
  if (acc.type === 'asset') {
    return HOLDINGS_ASSET_SUBTYPES.has((acc.subtype || '').toLowerCase().trim());
  }
  return false;
}

export function formatAccountSubtype(subtype?: string): string {
  const s = (subtype || 'other').toLowerCase().trim();
  switch (s) {
    case 'real_estate':
      return 'Real Estate';
    case 'crypto':
      return 'Crypto Wallet';
    case 'crypto_wallet':
      return 'Crypto Wallet';
    case 'crypto_exchange':
      return 'Crypto Exchange';
    case 'precious_metals':
    case 'metals':
      return 'Precious Metals';
    case 'private_equity':
      return 'Private Equity / RSUs';
    case 'collectible':
      return 'Collectible';
    case 'vehicle':
      return 'Vehicle';
    case 'money_market':
      return 'Money Market';
    case 'credit_card':
    case 'credit card':
      return 'Credit Card';
    case 'line_of_credit':
      return 'Line of Credit';
    case 'roth_ira':
      return 'Roth IRA';
    case '401k':
      return '401(k)';
    case 'ira':
      return 'IRA';
    case 'hsa':
      return 'HSA';
    case 'cd':
      return 'CD';
    case 'private_loan':
      return 'Private Loan';
    default:
      return s
        .replace(/[_-]+/g, ' ')
        .replace(/\b\w/g, (ch) => ch.toUpperCase());
  }
}

export function formatShares(micros: number, securityType?: string): string {
  const maxFrac = securityType === 'crypto' || (micros !== 0 && Math.abs(micros) < 1_000_000) ? 6 : 4;
  return (micros / 1_000_000).toLocaleString('en-US', { maximumFractionDigits: maxFrac });
}

export function formatPrice(micros: number, opts?: FormatMoneyOptions): string {
  return formatMoney(Math.round(micros / 10_000), 'USD', opts);
}

export function cbSourceLabel(src?: string): string {
  switch (src) {
    case 'plaid':
      return 'Plaid';
    case 'manual_override':
      return 'Override';
    case 'manual':
      return 'Manual';
    case 'cash_par':
      return 'Par';
    default:
      return 'Missing';
  }
}

export function cbSourceBadgeClass(src?: string): string {
  switch (src) {
    case 'plaid':
      return 'bg-sky-500/15 text-sky-300';
    case 'manual_override':
    case 'manual':
      return 'bg-indigo-500/15 text-indigo-300';
    case 'cash_par':
      return 'bg-slate-800 text-slate-400';
    default:
      return 'bg-amber-500/15 text-amber-300';
  }
}
