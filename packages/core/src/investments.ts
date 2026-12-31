import { formatMoney, type FormatMoneyOptions } from './format';

export const ASSET_CLASS_OPTIONS: { value: string; label: string }[] = [
  { value: 'us_equity', label: 'US Equity' },
  { value: 'intl_equity', label: 'Intl Equity' },
  { value: 'fixed_income', label: 'Fixed Income' },
  { value: 'cash', label: 'Cash' },
  { value: 'alternatives', label: 'Alternatives' },
  { value: 'unclassified', label: 'Unclassified' }
];

export function formatShares(micros: number): string {
  return (micros / 1_000_000).toLocaleString('en-US', { maximumFractionDigits: 4 });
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
