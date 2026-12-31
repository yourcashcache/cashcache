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

export function dollarsToCents(input: string | number | null | undefined): number {
  if (input == null) return 0;
  if (typeof input === 'number') {
    return Number.isFinite(input) ? Math.round(input * 100) : 0;
  }
  const cleaned = String(input).replace(/[$,\s]/g, '').trim();
  if (!cleaned) return 0;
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
  raw: string
): { ok: true; cents: number | null } | { ok: false; error: string } {
  const cleaned = trimInput(raw).replace(/[$,\s]/g, '');
  if (!cleaned) return { ok: true, cents: null };
  if (!/^(?:\d+(?:\.\d{0,2})?|\.\d{1,2})$/.test(cleaned)) {
    return {
      ok: false,
      error: 'Enter a non-negative dollar amount (for example 0 or 125000.00).'
    };
  }
  return { ok: true, cents: dollarsToCents(cleaned) };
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
