export interface FormatMoneyOptions {
  masked?: boolean;
}

export function formatMoney(
  cents: number,
  currency = 'USD',
  opts?: FormatMoneyOptions
): string {
  if (opts?.masked) return '••••';
  const value = cents / 100;
  return new Intl.NumberFormat('en-US', {
    style: 'currency',
    currency: currency || 'USD',
    minimumFractionDigits: 2,
    maximumFractionDigits: 2
  }).format(value);
}

export function formatMoneyParts(
  cents: number,
  currency = 'USD',
  opts?: FormatMoneyOptions
): { whole: string; frac: string; masked: boolean } {
  if (opts?.masked) return { whole: '••••', frac: '', masked: true };
  const value = cents / 100;
  const parts = new Intl.NumberFormat('en-US', {
    style: 'currency',
    currency: currency || 'USD',
    minimumFractionDigits: 2,
    maximumFractionDigits: 2
  }).formatToParts(value);
  let whole = '';
  let frac = '';
  let seenDecimal = false;
  for (const p of parts) {
    if (p.type === 'decimal') {
      seenDecimal = true;
      frac += p.value;
    } else if (seenDecimal && p.type === 'fraction') {
      frac += p.value;
    } else {
      whole += p.value;
    }
  }
  return { whole, frac, masked: false };
}

export function formatCompactDollars(
  dollars: number,
  opts?: FormatMoneyOptions
): string {
  if (opts?.masked) return '•••';
  const neg = dollars < 0;
  const abs = Math.abs(dollars);
  let out: string;
  if (abs >= 1_000_000) {
    out = `$${(abs / 1_000_000).toFixed(abs >= 10_000_000 ? 0 : 1)}M`;
  } else if (abs >= 10_000) {
    out = `$${Math.round(abs / 1_000)}k`;
  } else if (abs >= 1_000) {
    out = `$${(abs / 1_000).toFixed(1)}k`;
  } else {
    out = `$${Math.round(abs)}`;
  }
  return neg ? `-${out}` : out;
}

export function formatDateHeading(isoDate: string): string {
  const today = todayISO();
  if (isoDate === today) return 'Today';
  const now = new Date(`${today}T12:00:00Z`);
  const yesterday = new Date(now.getTime() - 86_400_000).toISOString().slice(0, 10);
  if (isoDate === yesterday) return 'Yesterday';
  const d = new Date(`${isoDate}T12:00:00Z`);
  if (Number.isNaN(d.getTime())) return isoDate;
  const sameYear = isoDate.slice(0, 4) === today.slice(0, 4);
  return new Intl.DateTimeFormat('en-US', {
    weekday: 'short',
    month: 'short',
    day: 'numeric',
    ...(sameYear ? {} : { year: 'numeric' }),
    timeZone: 'UTC'
  }).format(d);
}

export function trimInput(v: string | number | null | undefined): string {
  return v == null ? '' : String(v).trim();
}

export interface MoneyInputOptions {
  allowCents?: boolean;
  allowNegative?: boolean;
  fixedCents?: boolean;
  locale?: string;
}

export function getLocaleNumberSeparators(locale?: string): { group: string; decimal: string } {
  try {
    const parts = new Intl.NumberFormat(locale).formatToParts(12345.67);
    const group = parts.find((p) => p.type === 'group')?.value ?? ',';
    const decimal = parts.find((p) => p.type === 'decimal')?.value ?? '.';
    return { group, decimal };
  } catch {
    return { group: ',', decimal: '.' };
  }
}

function normalizeNumericString(raw: string, locale?: string): string {
  const cleaned = raw.replace(/[$€£¥\s\u00a0\u202f']/g, '').trim();
  if (!cleaned) return '';
  const neg = cleaned.startsWith('-');
  const abs = cleaned.replace(/-/g, '');
  if (!abs) return neg ? '-' : '';

  const hasComma = abs.includes(',');
  const hasDot = abs.includes('.');
  const sep = getLocaleNumberSeparators(locale);

  let normalized = abs;
  if (hasComma && hasDot) {
    if (abs.lastIndexOf(',') > abs.lastIndexOf('.')) {
      // European style: 1.250,50
      normalized = abs.replace(/\./g, '').replace(/,/g, '.');
    } else {
      // US/UK/IN style: 1,250.50
      normalized = abs.replace(/,/g, '');
    }
  } else if (hasComma) {
    const commaCount = (abs.match(/,/g) ?? []).length;
    const afterComma = abs.slice(abs.lastIndexOf(',') + 1);
    if (commaCount > 1 || afterComma.length === 3) {
      normalized = abs.replace(/,/g, '');
    } else if (sep.decimal === ',' && afterComma.length <= 2) {
      normalized = abs.replace(/,/g, '.');
    } else {
      normalized = abs.replace(/,/g, '');
    }
  } else if (hasDot) {
    const dotCount = (abs.match(/\./g) ?? []).length;
    const afterDot = abs.slice(abs.lastIndexOf('.') + 1);
    if (dotCount > 1 || (sep.decimal === ',' && afterDot.length === 3)) {
      normalized = abs.replace(/\./g, '');
    }
  }
  return neg ? `-${normalized}` : normalized;
}

function groupIntegerDigits(intDigits: string, sepGroup: string, locale?: string): string {
  if (!intDigits) return '';
  const stripped = intDigits.replace(/^0+(?=\d)/, '');
  if (stripped.length <= 15) {
    try {
      return new Intl.NumberFormat(locale, {
        useGrouping: true,
        maximumFractionDigits: 0
      }).format(BigInt(stripped));
    } catch {
      // Fall through to regex grouping
    }
  }
  return stripped.replace(/\B(?=(\d{3})+(?!\d))/g, sepGroup);
}

export function formatMoneyInput(
  raw: string | number | null | undefined,
  opts?: MoneyInputOptions
): string {
  if (raw == null) return '';
  const allowCents = opts?.allowCents !== false;
  const allowNegative = Boolean(opts?.allowNegative);
  const fixedCents = Boolean(opts?.fixedCents);
  const locale = opts?.locale;
  const sep = getLocaleNumberSeparators(locale);

  let str: string;
  if (typeof raw === 'number') {
    if (!Number.isFinite(raw)) return '';
    str = allowCents ? (fixedCents ? raw.toFixed(2) : String(raw)) : String(Math.round(raw));
  } else {
    str = String(raw);
  }

  const cleaned = str.replace(/[$€£¥\s\u00a0\u202f']/g, '');
  if (!cleaned) return '';

  const neg = allowNegative && cleaned.startsWith('-');
  const abs = cleaned.replace(/-/g, '');
  if (!abs) return neg ? '-' : '';

  let decIdx = -1;
  if (typeof raw === 'number') {
    decIdx = abs.lastIndexOf('.');
  } else if (sep.decimal !== '.') {
    if (abs.includes(sep.decimal)) {
      decIdx = abs.lastIndexOf(sep.decimal);
    } else if (abs.includes('.')) {
      const dotCount = (abs.match(/\./g) ?? []).length;
      const fracLen = abs.length - abs.indexOf('.') - 1;
      if (dotCount === 1 && fracLen <= 2) {
        decIdx = abs.indexOf('.');
      }
    }
  } else if (abs.includes('.')) {
    decIdx = abs.lastIndexOf('.');
  }

  const intRaw = decIdx === -1 ? abs : abs.slice(0, decIdx);
  const fracRaw = decIdx === -1 ? '' : abs.slice(decIdx + 1);
  const intDigits = intRaw.replace(/\D/g, '');
  const fracDigits = fracRaw.replace(/\D/g, '').slice(0, 2);

  if (!intDigits && !fracDigits && decIdx === -1) {
    return neg ? '-' : '';
  }

  const sign = neg ? '-' : '';
  const formattedInt = intDigits ? groupIntegerDigits(intDigits, sep.group, locale) : '';

  if (!allowCents) {
    return formattedInt ? `${sign}${formattedInt}` : sign;
  }
  if (fixedCents) {
    if (!intDigits && !fracDigits) return '';
    return `${sign}${formattedInt || '0'}${sep.decimal}${fracDigits.padEnd(2, '0')}`;
  }
  if (decIdx !== -1) {
    return `${sign}${formattedInt || '0'}${sep.decimal}${fracDigits}`;
  }
  return `${sign}${formattedInt}`;
}

export function centsToMoneyInput(
  cents: number,
  opts?: { allowCents?: boolean; locale?: string }
): string {
  if (!Number.isFinite(cents)) return '';
  if (opts?.allowCents === false) {
    return formatMoneyInput(Math.round(cents / 100), {
      allowCents: false,
      allowNegative: true,
      locale: opts?.locale
    });
  }
  return formatMoneyInput((cents / 100).toFixed(2), {
    allowCents: true,
    allowNegative: true,
    fixedCents: true,
    locale: opts?.locale
  });
}

export function dollarsToCents(
  input: string | number | null | undefined,
  locale?: string
): number {
  if (input == null) return 0;
  if (typeof input === 'number') {
    return Number.isFinite(input) ? Math.round(input * 100) : 0;
  }
  const cleaned = normalizeNumericString(String(input), locale);
  if (!cleaned || cleaned === '-') return 0;
  const neg = cleaned.startsWith('-');
  const absStr = neg ? cleaned.slice(1) : cleaned;
  const [dollarsPart, fracPart = ''] = absStr.split('.');
  const dollars = parseInt(dollarsPart || '0', 10);
  if (Number.isNaN(dollars)) return 0;
  const centsStr = fracPart.padEnd(2, '0').slice(0, 2);
  const cents = parseInt(centsStr || '0', 10);
  if (Number.isNaN(cents)) return 0;
  const total = dollars * 100 + cents;
  return neg ? -total : total;
}

export function parseOptionalNonNegativeCents(
  raw: string,
  locale?: string
): { ok: true; cents: number | null } | { ok: false; error: string } {
  const cleaned = normalizeNumericString(trimInput(raw), locale);
  if (!cleaned) return { ok: true, cents: null };
  if (!/^(?:\d+(?:\.\d{0,2})?|\.\d{1,2})$/.test(cleaned)) {
    return {
      ok: false,
      error: 'Enter a non-negative dollar amount (for example 0 or 125,000.00).'
    };
  }
  return { ok: true, cents: dollarsToCents(cleaned, locale) };
}

export function todayISO(): string {
  return new Date().toISOString().slice(0, 10);
}

export function formatAccountType(type: string): string {
  switch (type) {
    case 'depository':
      return 'Cash & Banking';
    case 'credit':
      return 'Credit Cards';
    case 'investment':
      return 'Investments & Brokerage';
    case 'loan':
      return 'Loans & Mortgages';
    case 'asset':
      return 'Other Assets';
    case 'liability':
      return 'Other Liabilities';
    default:
      return type;
  }
}

export function safeHexColor(c: string | null | undefined, fallback = '#64748b'): string {
  if (!c) return fallback;
  const trimmed = c.trim();
  return /^#[0-9a-fA-F]{6}$/.test(trimmed) ? trimmed : fallback;
}

export function sanitizeCSVCell(v: string): string {
  if (!v) return '';
  const trimmed = v.replace(/^[ \t\r\n]+/, '');
  if (/^[=+\-@\t\r]/.test(v) || /^[=+\-@]/.test(trimmed)) {
    return `'${v}`;
  }
  return v;
}
