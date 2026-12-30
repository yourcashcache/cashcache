import type { EChartsCoreOption } from 'echarts/core';
import {
  chartTheme,
  chartTooltip,
  formatZoomedAxisDollars,
  scrollableLegend
} from './charts';
import { formatCompactDollars, formatMoney } from './format';
import type { RetirementPlanResult } from './types';

export type RetirementChartMode = 'montecarlo' | 'buckets' | 'cashflow';

export interface RetirementChartParams {
  plan: RetirementPlanResult | null;
  retAge: number;
  displayMode: 'real' | 'nominal';
  yScale: 'linear' | 'log';
}

function makeScaleDisplay(displayMode: 'real' | 'nominal') {
  return (nominalCents: number, deflator: number): number => {
    if (displayMode === 'real' && deflator > 0) {
      return nominalCents / deflator / 100;
    }
    return nominalCents / 100;
  };
}

function fmtDollar(dollars: number): string {
  return formatMoney(Math.round(dollars * 100));
}

function makeRetireMarkLine(retIdx: number, retAge: number) {
  if (retIdx < 0) return undefined;
  return {
    symbol: 'none',
    silent: true,
    lineStyle: { color: '#f59e0b', type: 'dashed', width: 1.5 },
    label: {
      show: true,
      position: 'insideEndTop',
      formatter: `Retire (${retAge})`,
      color: '#f59e0b',
      fontSize: 10
    },
    data: [{ xAxis: `${retAge}` }]
  };
}

export function buildMonteCarloOption(params: RetirementChartParams): EChartsCoreOption {
  const { plan, retAge, displayMode, yScale } = params;
  const years = plan?.years ?? [];
  const ct = chartTheme();
  if (years.length === 0) return {};

  const scaleDisplay = makeScaleDisplay(displayMode);
  const retIdx = years.findIndex((y) => y.age === retAge);
  const ages = years.map((y) => `${y.age}`);
  const p10 = years.map((y) => scaleDisplay(y.mc_p10_cents, y.deflator));
  const p25 = years.map((y) => scaleDisplay(y.mc_p25_cents, y.deflator));
  const p50 = years.map((y) => scaleDisplay(y.mc_p50_cents, y.deflator));
  const p75 = years.map((y) => scaleDisplay(y.mc_p75_cents, y.deflator));
  const p90 = years.map((y) => scaleDisplay(y.mc_p90_cents, y.deflator));
  const det = years.map((y) =>
    displayMode === 'real' ? y.total_real_cents / 100 : y.total_nominal_cents / 100
  );
  const targetLine = years.map((y) =>
    displayMode === 'real'
      ? (plan?.required_nest_egg_real_cents ?? 0) / 100
      : ((plan?.required_nest_egg_real_cents ?? 0) * y.deflator) / 100
  );
  const allVals = [...p90, ...det, ...targetLine];
  const span = allVals.length > 0 ? Math.max(...allVals) - Math.min(...allVals) : 0;

  const retireMarkLine = makeRetireMarkLine(retIdx, retAge);

  const tooltipCfg = chartTooltip(ct, 'axis', {
    formatter: (tooltipParams: unknown) => {
      const list = Array.isArray(tooltipParams) ? tooltipParams : [];
      const idx = (list[0] as { dataIndex?: number } | undefined)?.dataIndex ?? 0;
      const yr = years[idx];
      if (!yr) return '';
      const lines = [
        `Age ${yr.age} (${yr.calendar_year}) — ${displayMode === 'real' ? "Today's $" : 'Future $'}`,
        `P90 (Optimistic): ${fmtDollar(p90[idx])}`,
        `P75: ${fmtDollar(p75[idx])}`,
        `P50 (Median): ${fmtDollar(p50[idx])}`,
        `P25: ${fmtDollar(p25[idx])}`,
        `P10 (Conservative): ${fmtDollar(p10[idx])}`,
        `Deterministic: ${fmtDollar(det[idx])}`,
        `Target Nest Egg: ${fmtDollar(targetLine[idx])}`
      ];
      return lines.join('\n');
    }
  });

  const xAxisCfg = {
    type: 'category' as const,
    name: 'Age',
    nameLocation: 'middle' as const,
    nameGap: 20,
    nameTextStyle: { color: ct.axisLabel, fontSize: 10 },
    data: ages,
    axisLine: { lineStyle: { color: ct.axisLine } },
    axisLabel: { color: ct.axisLabel, fontSize: 10, hideOverlap: true }
  };

  if (yScale === 'log') {
    const posVals = [...p10, ...p25, ...p50, ...p75, ...p90, ...det, ...targetLine].filter(
      (v) => v >= 1000
    );
    const logMin =
      posVals.length > 0 ? Math.max(1000, 10 ** Math.floor(Math.log10(Math.min(...posVals)))) : 1000;
    const toLogSeries = (arr: number[]) => arr.map((v) => (v > 0 ? Math.max(logMin, v) : null));

    return {
      backgroundColor: 'transparent',
      tooltip: tooltipCfg,
      legend: {
        ...scrollableLegend(ct),
        data: ['P90', 'P75', 'P50 Median', 'P25', 'P10', 'Deterministic', 'Target Nest Egg']
      },
      grid: { top: 24, right: 14, bottom: 56, left: 8, containLabel: true },
      xAxis: xAxisCfg,
      yAxis: {
        type: 'log',
        logBase: 10,
        min: logMin,
        splitLine: { lineStyle: { color: ct.splitLine } },
        axisLabel: {
          color: ct.axisLabel,
          fontSize: 10,
          formatter: (v: number) => formatCompactDollars(v)
        }
      },
      series: [
        {
          name: 'P90',
          type: 'line',
          smooth: true,
          showSymbol: false,
          lineStyle: { width: 1.4, color: 'rgba(16, 185, 129, 0.50)' },
          itemStyle: { color: 'rgba(16, 185, 129, 0.50)' },
          data: toLogSeries(p90)
        },
        {
          name: 'P75',
          type: 'line',
          smooth: true,
          showSymbol: false,
          lineStyle: { width: 1.5, color: 'rgba(16, 185, 129, 0.72)' },
          itemStyle: { color: 'rgba(16, 185, 129, 0.72)' },
          data: toLogSeries(p75)
        },
        {
          name: 'P50 Median',
          type: 'line',
          smooth: true,
          showSymbol: false,
          lineStyle: { width: 2.5, color: '#10b981' },
          itemStyle: { color: '#10b981' },
          data: toLogSeries(p50),
          markLine: retireMarkLine
        },
        {
          name: 'P25',
          type: 'line',
          smooth: true,
          showSymbol: false,
          lineStyle: { width: 1.5, color: 'rgba(52, 211, 153, 0.65)' },
          itemStyle: { color: 'rgba(52, 211, 153, 0.65)' },
          data: toLogSeries(p25)
        },
        {
          name: 'P10',
          type: 'line',
          smooth: true,
          showSymbol: false,
          lineStyle: { width: 1.4, color: 'rgba(245, 158, 11, 0.75)' },
          itemStyle: { color: 'rgba(245, 158, 11, 0.75)' },
          data: toLogSeries(p10)
        },
        {
          name: 'Deterministic',
          type: 'line',
          smooth: true,
          showSymbol: false,
          lineStyle: { width: 1.8, color: '#38bdf8', type: 'dashed' },
          itemStyle: { color: '#38bdf8' },
          data: toLogSeries(det)
        },
        {
          name: 'Target Nest Egg',
          type: 'line',
          showSymbol: false,
          lineStyle: { width: 1.4, color: '#fb7185', type: 'dotted' },
          itemStyle: { color: '#fb7185' },
          data: toLogSeries(targetLine)
        }
      ]
    };
  }

  const bandLowOuter = p10;
  const bandP10P25 = p25.map((v, i) => Math.max(0, v - p10[i]));
  const bandP25P75 = p75.map((v, i) => Math.max(0, v - p25[i]));
  const bandP75P90 = p90.map((v, i) => Math.max(0, v - p75[i]));

  return {
    backgroundColor: 'transparent',
    tooltip: tooltipCfg,
    legend: {
      ...scrollableLegend(ct),
      data: ['P50 Median', 'Deterministic', 'Target Nest Egg', 'P25–P75 Band', 'P10–P90 Band']
    },
    grid: { top: 24, right: 14, bottom: 56, left: 8, containLabel: true },
    xAxis: xAxisCfg,
    yAxis: {
      type: 'value',
      min: 0,
      splitLine: { lineStyle: { color: ct.splitLine } },
      axisLabel: {
        color: ct.axisLabel,
        fontSize: 10,
        formatter: (v: number) => formatZoomedAxisDollars(v, span)
      }
    },
    series: [
      {
        name: '_base',
        type: 'line',
        stack: 'mc',
        showSymbol: false,
        lineStyle: { opacity: 0 },
        itemStyle: { opacity: 0 },
        areaStyle: { opacity: 0 },
        silent: true,
        data: bandLowOuter
      },
      {
        name: 'P10–P90 Band',
        type: 'line',
        stack: 'mc',
        showSymbol: false,
        lineStyle: { opacity: 0 },
        itemStyle: { color: 'rgba(16, 185, 129, 0.22)' },
        areaStyle: { color: 'rgba(16, 185, 129, 0.10)' },
        data: bandP10P25
      },
      {
        name: 'P25–P75 Band',
        type: 'line',
        stack: 'mc',
        showSymbol: false,
        lineStyle: { opacity: 0 },
        itemStyle: { color: 'rgba(16, 185, 129, 0.40)' },
        areaStyle: { color: 'rgba(16, 185, 129, 0.22)' },
        data: bandP25P75
      },
      {
        name: '_topBand',
        type: 'line',
        stack: 'mc',
        showSymbol: false,
        lineStyle: { opacity: 0 },
        itemStyle: { opacity: 0 },
        areaStyle: { color: 'rgba(16, 185, 129, 0.10)' },
        silent: true,
        data: bandP75P90
      },
      {
        name: 'P50 Median',
        type: 'line',
        smooth: true,
        showSymbol: false,
        lineStyle: { width: 2.5, color: '#10b981' },
        itemStyle: { color: '#10b981' },
        data: p50,
        markLine: retireMarkLine
      },
      {
        name: 'Deterministic',
        type: 'line',
        smooth: true,
        showSymbol: false,
        lineStyle: { width: 1.8, color: '#38bdf8', type: 'dashed' },
        itemStyle: { color: '#38bdf8' },
        data: det
      },
      {
        name: 'Target Nest Egg',
        type: 'line',
        showSymbol: false,
        lineStyle: { width: 1.4, color: '#fb7185', type: 'dotted' },
        itemStyle: { color: '#fb7185' },
        data: targetLine
      }
    ]
  };
}

export function buildBucketsOption(params: RetirementChartParams): EChartsCoreOption {
  const { plan, retAge, displayMode } = params;
  const years = plan?.years ?? [];
  const ct = chartTheme();
  if (years.length === 0) return {};

  const scaleDisplay = makeScaleDisplay(displayMode);
  const retIdx = years.findIndex((y) => y.age === retAge);
  const ages = years.map((y) => `${y.age}`);
  const taxVals = years.map((y) => scaleDisplay(y.taxable_cents, y.deflator));
  const defVals = years.map((y) => scaleDisplay(y.tax_deferred_cents, y.deflator));
  const rothVals = years.map((y) => scaleDisplay(y.roth_cents + y.hsa_cents, y.deflator));
  const totals = years.map((_, i) => taxVals[i] + defVals[i] + rothVals[i]);
  const span = totals.length > 0 ? Math.max(...totals) - Math.min(...totals) : 0;

  return {
    backgroundColor: 'transparent',
    tooltip: chartTooltip(ct, 'axis', {
      formatter: (tooltipParams: unknown) => {
        const list = Array.isArray(tooltipParams) ? tooltipParams : [];
        const idx = (list[0] as { dataIndex?: number } | undefined)?.dataIndex ?? 0;
        const yr = years[idx];
        if (!yr) return '';
        return [
          `Age ${yr.age} (${yr.calendar_year})`,
          `Roth + HSA: ${fmtDollar(rothVals[idx])}`,
          `Pre-Tax (401k/IRA): ${fmtDollar(defVals[idx])}`,
          `Taxable Brokerage: ${fmtDollar(taxVals[idx])}`,
          `Total: ${fmtDollar(totals[idx])}`
        ].join('\n');
      }
    }),
    legend: scrollableLegend(ct),
    grid: { top: 24, right: 14, bottom: 56, left: 8, containLabel: true },
    xAxis: {
      type: 'category',
      data: ages,
      axisLine: { lineStyle: { color: ct.axisLine } },
      axisLabel: { color: ct.axisLabel, fontSize: 10, hideOverlap: true }
    },
    yAxis: {
      type: 'value',
      min: 0,
      splitLine: { lineStyle: { color: ct.splitLine } },
      axisLabel: {
        color: ct.axisLabel,
        fontSize: 10,
        formatter: (v: number) => formatZoomedAxisDollars(v, span)
      }
    },
    series: [
      {
        name: 'Taxable Brokerage',
        type: 'line',
        stack: 'b',
        smooth: true,
        showSymbol: false,
        areaStyle: { opacity: 0.35 },
        itemStyle: { color: '#38bdf8' },
        data: taxVals
      },
      {
        name: 'Pre-Tax (401k/IRA)',
        type: 'line',
        stack: 'b',
        smooth: true,
        showSymbol: false,
        areaStyle: { opacity: 0.35 },
        itemStyle: { color: '#818cf8' },
        data: defVals
      },
      {
        name: 'Roth + HSA',
        type: 'line',
        stack: 'b',
        smooth: true,
        showSymbol: false,
        areaStyle: { opacity: 0.4 },
        itemStyle: { color: '#10b981' },
        data: rothVals,
        markLine:
          retIdx >= 0
            ? {
                symbol: 'none',
                silent: true,
                lineStyle: { color: '#f59e0b', type: 'dashed', width: 1.5 },
                label: { show: true, formatter: `Retire (${retAge})`, color: '#f59e0b', fontSize: 10 },
                data: [{ xAxis: `${retAge}` }]
              }
            : undefined
      }
    ]
  };
}

export function buildCashflowOption(params: RetirementChartParams): EChartsCoreOption {
  const { plan, displayMode } = params;
  const years = plan?.years ?? [];
  const ct = chartTheme();
  if (years.length === 0) return {};

  const scaleDisplay = makeScaleDisplay(displayMode);
  const retYears = years.filter((y) => y.retired);
  const ages = retYears.map((y) => `${y.age}`);
  const ssVals = retYears.map((y) =>
    scaleDisplay(y.social_security_cents + (y.partner_social_security_cents ?? 0), y.deflator)
  );
  const otherVals = retYears.map((y) => scaleDisplay(y.other_income_cents, y.deflator));
  const wdVals = retYears.map((y) => scaleDisplay(y.portfolio_withdrawal_cents, y.deflator));
  const spendVals = retYears.map((y) => scaleDisplay(y.target_spend_cents, y.deflator));
  const rmdVals = retYears.map((y) => scaleDisplay(y.rmd_cents, y.deflator));
  const allCF = [...spendVals, ...rmdVals, ...retYears.map((_, i) => ssVals[i] + otherVals[i] + wdVals[i])];
  const span = allCF.length > 0 ? Math.max(...allCF) - Math.min(...allCF) : 0;

  return {
    backgroundColor: 'transparent',
    tooltip: chartTooltip(ct, 'axis', {
      formatter: (tooltipParams: unknown) => {
        const list = Array.isArray(tooltipParams) ? tooltipParams : [];
        const idx = (list[0] as { dataIndex?: number } | undefined)?.dataIndex ?? 0;
        const yr = retYears[idx];
        if (!yr) return '';
        const lines = [
          `Age ${yr.age} (${yr.calendar_year})`,
          `Target Spending: ${fmtDollar(spendVals[idx])}`,
          `Social Security: ${fmtDollar(ssVals[idx])}`,
          `Other Income: ${fmtDollar(otherVals[idx])}`,
          `Portfolio Withdrawal: ${fmtDollar(wdVals[idx])}`
        ];
        if ((yr.healthcare_cents ?? 0) > 0) {
          lines.push(`Pre-Medicare Healthcare: ${fmtDollar(scaleDisplay(yr.healthcare_cents, yr.deflator))}`);
        }
        if ((yr.child_expense_cents ?? 0) > 0) {
          lines.push(`Children / College: ${fmtDollar(scaleDisplay(yr.child_expense_cents, yr.deflator))}`);
        }
        if ((yr.mortgage_payment_cents ?? 0) > 0) {
          lines.push(`Mortgage P&I: ${fmtDollar(scaleDisplay(yr.mortgage_payment_cents, yr.deflator))}`);
        }
        if ((yr.milestone_net_cents ?? 0) !== 0) {
          lines.push(`Milestone Event: ${fmtDollar(scaleDisplay(yr.milestone_net_cents, yr.deflator))}`);
        }
        if (rmdVals[idx] > 0) lines.push(`Required RMD: ${fmtDollar(rmdVals[idx])}`);
        return lines.join('\n');
      }
    }),
    legend: scrollableLegend(ct),
    grid: { top: 24, right: 14, bottom: 56, left: 8, containLabel: true },
    xAxis: {
      type: 'category',
      data: ages,
      axisLine: { lineStyle: { color: ct.axisLine } },
      axisLabel: { color: ct.axisLabel, fontSize: 10, hideOverlap: true }
    },
    yAxis: {
      type: 'value',
      min: 0,
      splitLine: { lineStyle: { color: ct.splitLine } },
      axisLabel: {
        color: ct.axisLabel,
        fontSize: 10,
        formatter: (v: number) => formatZoomedAxisDollars(v, span)
      }
    },
    series: [
      {
        name: 'Social Security',
        type: 'bar',
        stack: 'cf',
        itemStyle: { color: '#10b981' },
        data: ssVals
      },
      {
        name: 'Other Income',
        type: 'bar',
        stack: 'cf',
        itemStyle: { color: '#38bdf8' },
        data: otherVals
      },
      {
        name: 'Portfolio Withdrawals',
        type: 'bar',
        stack: 'cf',
        itemStyle: { color: '#818cf8' },
        data: wdVals
      },
      {
        name: 'Target Spending',
        type: 'line',
        smooth: true,
        showSymbol: false,
        lineStyle: { width: 2.2, color: '#fb7185' },
        itemStyle: { color: '#fb7185' },
        data: spendVals
      },
      {
        name: 'RMD',
        type: 'line',
        smooth: true,
        showSymbol: false,
        lineStyle: { width: 1.8, color: '#f59e0b', type: 'dashed' },
        itemStyle: { color: '#f59e0b' },
        data: rmdVals
      }
    ]
  };
}

export function buildRetirementChartOption(
  mode: RetirementChartMode,
  params: RetirementChartParams
): EChartsCoreOption {
  if (mode === 'montecarlo') return buildMonteCarloOption(params);
  if (mode === 'buckets') return buildBucketsOption(params);
  return buildCashflowOption(params);
}
