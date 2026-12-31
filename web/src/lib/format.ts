import {
  centsToMoneyInput,
  dollarsToCents,
  formatAccountType,
  formatCompactDollars as coreFormatCompactDollars,
  formatDateHeading,
  formatMoney as coreFormatMoney,
  formatMoneyInput,
  formatMoneyParts as coreFormatMoneyParts,
  getLocaleNumberSeparators,
  parseOptionalNonNegativeCents,
  safeHexColor,
  sanitizeCSVCell,
  todayISO,
  trimInput
} from '@cashcache/core';
import { ui } from './ui.svelte';

export function formatMoney(cents: number, currency = 'USD'): string {
  return coreFormatMoney(cents, currency, { masked: ui.privacyMask });
}

export function formatMoneyParts(
  cents: number,
  currency = 'USD'
): { whole: string; frac: string; masked: boolean } {
  return coreFormatMoneyParts(cents, currency, { masked: ui.privacyMask });
}

export function formatCompactDollars(dollars: number): string {
  return coreFormatCompactDollars(dollars, { masked: ui.privacyMask });
}

export {
  centsToMoneyInput,
  dollarsToCents,
  formatAccountType,
  formatDateHeading,
  formatMoneyInput,
  getLocaleNumberSeparators,
  parseOptionalNonNegativeCents,
  safeHexColor,
  sanitizeCSVCell,
  todayISO,
  trimInput
};
