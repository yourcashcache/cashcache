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
 * Escapes HTML special characters for defense-in-depth inside any HTML formatter.
 */
export function escapeHTML(s: string): string {
  return String(s).replace(/[&<>"']/g, (ch) => {
    switch (ch) {
      case '&':
        return '&amp;';
      case '<':
        return '&lt;';
      case '>':
        return '&gt;';
      case '"':
        return '&quot;';
      case "'":
        return '&#39;';
      default:
        return ch;
    }
  });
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
