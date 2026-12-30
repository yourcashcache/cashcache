import { api } from './api';
import { formatMoney, trimInput } from './format';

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

export function formatPrice(micros: number): string {
  return formatMoney(Math.round(micros / 10_000));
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

export async function saveExpenseRatioOverride(opts: {
  securityId: string;
  ticker?: string;
  rawValue: string | number;
  clear?: boolean;
}): Promise<{ ok: true; cleared: boolean } | { ok: false; error: string }> {
  const valStr = trimInput(opts.rawValue);
  const parsed = opts.clear || !valStr ? null : Number(valStr);
  if (parsed !== null && (!Number.isFinite(parsed) || parsed < 0 || parsed > 5)) {
    return { ok: false, error: 'Expense ratio must be between 0% and 5.0%.' };
  }
  await api.setExpenseRatioOverride({
    security_id: opts.securityId,
    ticker: opts.ticker || undefined,
    expense_ratio_pct: parsed
  });
  return { ok: true, cleared: parsed === null };
}
