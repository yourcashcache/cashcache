import { formatCompactDollars, formatMoney } from './format';
import { ui } from './ui.svelte';

export interface ChartTheme {
  tooltipBg: string;
  tooltipBorder: string;
  tooltipText: string;
  axisLine: string;
  axisLabel: string;
  splitLine: string;
  netWorthLine: string;
  legendText: string;
}

export function chartTheme(): ChartTheme {
  const isLight = ui.resolvedTheme === 'light';
  return {
    tooltipBg: isLight ? '#ffffff' : '#0f172a',
    tooltipBorder: isLight ? '#cbd5e1' : '#334155',
    tooltipText: isLight ? '#0f172a' : '#f1f5f9',
    axisLine: isLight ? '#cbd5e1' : '#334155',
    axisLabel: isLight ? '#475569' : '#94a3b8',
    splitLine: isLight ? '#e2e8f0' : '#1e293b',
    netWorthLine: isLight ? '#0f172a' : '#f8fafc',
    legendText: isLight ? '#475569' : '#94a3b8'
  };
}

/**
 * Single-row scrollable legend so multi-series charts never wrap/overlap on narrow mobile screens.
 */
export function scrollableLegend(ct: ChartTheme) {
  return {
    type: 'scroll' as const,
    bottom: 0,
    left: 'center',
    itemWidth: 12,
    itemHeight: 9,
    itemGap: 14,
    pageButtonGap: 6,
    pageIconSize: 11,
    pageIconColor: ct.axisLabel,
    pageIconInactiveColor: ct.splitLine,
    pageTextStyle: { color: ct.axisLabel, fontSize: 10 },
    textStyle: { color: ct.legendText, fontSize: 11 }
  };
}

/**
 * Theme-aware tooltip that renders via canvas richText (eliminating innerHTML XSS sinks)
 * and stays confined inside the chart container on mobile.
 */
export function chartTooltip(
  ct: ChartTheme,
  trigger: 'axis' | 'item',
  extra: Record<string, unknown> = {}
) {
  return {
    trigger,
    renderMode: 'richText' as const,
    confine: true,
    backgroundColor: ct.tooltipBg,
    borderColor: ct.tooltipBorder,
    textStyle: { color: ct.tooltipText, fontSize: 12 },
    ...extra
  };
}

export function dollarValueFormatter(v: unknown): string {
  return formatMoney(Math.round(Number(v ?? 0) * 100));
}

export function dollarTooltip(
  ct: ChartTheme,
  trigger: 'axis' | 'item' = 'axis',
  extra: Record<string, unknown> = {}
) {
  return chartTooltip(ct, trigger, {
    valueFormatter: dollarValueFormatter,
    ...extra
  });
}

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

/**
 * Compact X-axis date labels ("Dec 29" for YYYY-MM-DD, "Dec '26" for YYYY-MM) to avoid mobile collisions.
 */
export function formatAxisDate(raw: string): string {
  if (/^\d{4}-\d{2}-\d{2}$/.test(raw)) {
    const m = parseInt(raw.slice(5, 7), 10) - 1;
    const d = parseInt(raw.slice(8, 10), 10);
    return `${MONTHS[m] ?? raw.slice(5, 7)} ${d}`;
  }
  if (/^\d{4}-\d{2}$/.test(raw)) {
    const m = parseInt(raw.slice(5, 7), 10) - 1;
    return `${MONTHS[m] ?? raw.slice(5, 7)} '${raw.slice(2, 4)}`;
  }
  return raw;
}

/**
 * Computes a padded nice Y-axis domain tightly framing the given series values.
 */
export function computeZoomedYAxisRange(values: number[]): {
  min?: number;
  max?: number;
  span: number;
} {
  const finite = values.filter((v) => Number.isFinite(v));
  if (finite.length === 0) return { span: 0 };

  const rawMin = Math.min(...finite);
  const rawMax = Math.max(...finite);
  const rawSpan = rawMax - rawMin;
  const pad = rawSpan === 0 ? Math.max(Math.abs(rawMax) * 0.02, 100) : rawSpan * 0.12;

  const roughStep = (rawSpan + 2 * pad) / 5;
  const mag = 10 ** Math.floor(Math.log10(Math.max(roughStep, 1)));
  const norm = roughStep / mag;
  const mult = norm <= 1 ? 1 : norm <= 2 ? 2 : norm <= 2.5 ? 2.5 : norm <= 5 ? 5 : 10;
  const step = Math.max(1, mult * mag);

  let min = Math.floor((rawMin - pad) / step) * step;
  const max = Math.ceil((rawMax + pad) / step) * step;
  if (rawMin >= 0 && min < 0 && rawMin <= step * 0.5) {
    min = 0;
  }
  return { min, max, span: max - min };
}

/**
 * Formats Y-axis dollar ticks with precision driven by the visible span so zoomed
 * axes never show duplicate rounded labels (e.g. "$202k, $202k").
 */
export function formatZoomedAxisDollars(value: number, span: number): string {
  if (ui.privacyMask) return '•••';
  const neg = value < 0;
  const abs = Math.abs(value);
  let out: string;
  if (abs >= 1_000_000) {
    if (span > 0 && span < 50_000) {
      out = `$${(abs / 1_000_000).toFixed(3)}M`;
    } else if (span > 0 && span < 500_000) {
      out = `$${(abs / 1_000_000).toFixed(2)}M`;
    } else {
      out = `$${(abs / 1_000_000).toFixed(abs >= 10_000_000 ? 0 : 1)}M`;
    }
  } else if (abs >= 10_000) {
    if (span > 0 && span < 1_000) {
      out = `$${Math.round(abs).toLocaleString('en-US')}`;
    } else if (span > 0 && span < 20_000) {
      out = `$${(abs / 1_000).toFixed(1).replace(/\.0$/, '')}k`;
    } else {
      out = `$${Math.round(abs / 1_000)}k`;
    }
  } else if (abs >= 1_000) {
    if (span > 0 && span < 500) {
      out = `$${Math.round(abs).toLocaleString('en-US')}`;
    } else {
      out = `$${(abs / 1_000).toFixed(1).replace(/\.0$/, '')}k`;
    }
  } else {
    out = `$${Math.round(abs).toLocaleString('en-US')}`;
  }
  return neg ? `-${out}` : out;
}

/**
 * Builds a zoomed ECharts value Y-axis tightly framed around the period's value range.
 */
export function zoomedValueYAxis(ct: ChartTheme, values: number[]) {
  const { min, max, span } = computeZoomedYAxisRange(values);
  return {
    type: 'value' as const,
    scale: true,
    ...(min !== undefined && max !== undefined ? { min, max } : {}),
    splitLine: { lineStyle: { color: ct.splitLine } },
    axisLabel: {
      color: ct.axisLabel,
      fontSize: 10,
      formatter: (v: number) => formatZoomedAxisDollars(v, span)
    }
  };
}

export function dateXAxis(ct: ChartTheme, data: string[]) {
  return {
    type: 'category' as const,
    data,
    axisLine: { lineStyle: { color: ct.axisLine } },
    axisLabel: { color: ct.axisLabel, fontSize: 10, hideOverlap: true, formatter: formatAxisDate }
  };
}

export function compactDollarYAxis(ct: ChartTheme) {
  return {
    type: 'value' as const,
    splitLine: { lineStyle: { color: ct.splitLine } },
    axisLabel: {
      color: ct.axisLabel,
      fontSize: 10,
      formatter: (v: number) => formatCompactDollars(v)
    }
  };
}
