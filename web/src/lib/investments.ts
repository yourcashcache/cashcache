import {
  ACCOUNT_SUBTYPE_OPTIONS,
  ASSET_CLASS_OPTIONS,
  cbSourceBadgeClass,
  cbSourceLabel,
  defaultHoldingFieldsForAccount,
  formatAccountSubtype,
  formatPrice as coreFormatPrice,
  formatShares,
  GRAMS_PER_TROY_OZ,
  isAssetPageAccount,
  isCryptoAccount,
  isHoldingsAccount,
  isPhysicalAssetAccount,
  isPreciousMetalsAccount,
  METAL_PRESETS,
  SECURITY_TYPE_OPTIONS
} from '@cashcache/core';
import { api } from './api';
import { trimInput } from './format';
import { ui } from './ui.svelte';

export {
  ACCOUNT_SUBTYPE_OPTIONS,
  ASSET_CLASS_OPTIONS,
  cbSourceBadgeClass,
  cbSourceLabel,
  defaultHoldingFieldsForAccount,
  formatAccountSubtype,
  formatShares,
  GRAMS_PER_TROY_OZ,
  isAssetPageAccount,
  isCryptoAccount,
  isHoldingsAccount,
  isPhysicalAssetAccount,
  isPreciousMetalsAccount,
  METAL_PRESETS,
  SECURITY_TYPE_OPTIONS
};

export function formatPrice(micros: number): string {
  return coreFormatPrice(micros, { masked: ui.privacyMask });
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
