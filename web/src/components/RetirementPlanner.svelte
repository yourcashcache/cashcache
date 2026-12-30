<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import type { EChartsCoreOption } from 'echarts/core';
  import {
    AlertTriangle,
    CheckCircle2,
    ChevronDown,
    Info,
    Landmark,
    RotateCcw,
    Save,
    ShieldCheck,
    Sparkles,
    TrendingUp
  } from 'lucide-svelte';
  import EChart from './EChart.svelte';
  import { api, getCachedApi } from '../lib/api';
  import {
    chartTheme,
    chartTooltip,
    formatZoomedAxisDollars,
    scrollableLegend
  } from '../lib/charts';
  import { dollarsToCents, formatCompactDollars, formatMoney } from '../lib/format';
  import type {
    RetirementContributionStep,
    RetirementPlanResponse,
    RetirementPlanResult,
    RetirementProfile,
    RetirementSnapshot
  } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  let loading = $state(true);
  let loadError = $state('');
  let evalError = $state('');
  let evalBusy = $state(false);
  let saveBusy = $state(false);
  let savedFlag = $state(false);

  let snapshot = $state<RetirementSnapshot | null>(null);
  let plan = $state<RetirementPlanResult | null>(null);
  let baseProfile = $state<RetirementProfile | null>(null);

  // Display controls
  let displayMode = $state<'real' | 'nominal'>('real');
  let chartMode = $state<'montecarlo' | 'buckets' | 'cashflow'>('montecarlo');
  let yScale = $state<'linear' | 'log'>('linear');
  let showAdvanced = $state(false);

  // Form inputs (dollars as strings for smooth editing)
  let fCurrentAge = $state('35');
  let fRetireAge = $state('60');
  let fLifeAge = $state('92');
  let fFilingStatus = $state<'single' | 'mfj' | 'hoh' | 'mfs'>('single');
  let fGrossIncome = $state('100000');
  let fRetireSpend = $state('60000');
  let fSWR = $state('4');
  let fSSMonthly = $state('2200');
  let fSSAge = $state('67');

  let fPreTax = $state('0');
  let fMatch = $state('0');
  let fRoth = $state('0');
  let fHSA = $state('0');
  let fTaxable = $state('0');

  let fStateTax = $state('5');
  let fRetEffTax = $state('');
  let fInflation = $state('2.5');
  let fContribGrowth = $state('2.5');
  let fOtherIncMonthly = $state('0');
  let fHSAEligible = $state(false);
  let fHSACoverage = $state<'self' | 'family'>('self');
  let fMegaBackdoor = $state(false);
  let fDropMortgage = $state(true);
  let fIncludeCash = $state(false);

  let fUseBlended = $state(true);
  let fCustomReturn = $state('8');
  let fCustomVol = $state('13.5');
  let fUSRet = $state('9.5');
  let fIntlRet = $state('8.5');
  let fFIRet = $state('4.5');
  let fCashRet = $state('3');
  let fAltRet = $state('7.5');

  let initialized = $state(false);
  let evalTimer: ReturnType<typeof setTimeout> | null = null;

  function applyProfileToForm(p: RetirementProfile) {
    baseProfile = p;
    displayMode = p.display_dollars === 'nominal' ? 'nominal' : 'real';
    fCurrentAge = String(p.current_age);
    fRetireAge = String(p.retirement_age);
    fLifeAge = String(p.life_expectancy_age);
    fFilingStatus = p.filing_status || 'single';
    fGrossIncome = String(Math.round((p.annual_gross_income_cents ?? 0) / 100));
    fRetireSpend = String(Math.round((p.annual_retirement_spend_cents ?? 0) / 100));
    fSWR = String(p.safe_withdrawal_rate_pct ?? 4);
    fSSMonthly = String(Math.round((p.social_security_monthly_cents ?? 0) / 100));
    fSSAge = String(p.social_security_start_age ?? 67);

    fPreTax = String(Math.round((p.annual_pretax_contrib_cents ?? 0) / 100));
    fMatch = String(Math.round((p.annual_employer_match_cents ?? 0) / 100));
    fRoth = String(Math.round((p.annual_roth_contrib_cents ?? 0) / 100));
    fHSA = String(Math.round((p.annual_hsa_contrib_cents ?? 0) / 100));
    fTaxable = String(Math.round((p.annual_taxable_contrib_cents ?? 0) / 100));

    fStateTax = String(p.state_tax_rate_pct ?? 5);
    fRetEffTax = p.retirement_effective_tax_pct > 0 ? String(p.retirement_effective_tax_pct) : '';
    fInflation = String(p.inflation_pct ?? 2.5);
    fContribGrowth = String(p.contrib_growth_pct ?? 2.5);
    fOtherIncMonthly = String(Math.round((p.other_retirement_income_monthly_cents ?? 0) / 100));
    fHSAEligible = Boolean(p.hsa_eligible);
    fHSACoverage = p.hsa_coverage === 'family' ? 'family' : 'self';
    fMegaBackdoor = Boolean(p.has_mega_backdoor);
    fDropMortgage = Boolean(p.drop_mortgage_at_payoff);
    fIncludeCash = Boolean(p.include_cash_in_portfolio);

    fUseBlended = p.use_holdings_blended_return !== false;
    fCustomReturn = String(p.custom_return_pct ?? 8);
    fCustomVol = String(p.custom_volatility_pct ?? 13.5);
    fUSRet = String(p.us_equity_return_pct ?? 9.5);
    fIntlRet = String(p.intl_equity_return_pct ?? 8.5);
    fFIRet = String(p.fixed_income_return_pct ?? 4.5);
    fCashRet = String(p.cash_return_pct ?? 3);
    fAltRet = String(p.alternatives_return_pct ?? 7.5);
  }

  function num(s: string, fallback: number, min = -Infinity, max = Infinity): number {
    const v = Number(s);
    if (!Number.isFinite(v)) return fallback;
    return Math.min(max, Math.max(min, v));
  }

  function cents(s: string): number {
    return Math.max(0, dollarsToCents(s));
  }

  function buildProfile(): RetirementProfile {
    const curAge = Math.round(num(fCurrentAge, 35, 18, 90));
    const retAge = Math.round(num(fRetireAge, Math.max(curAge, 60), curAge, 95));
    const lifeAge = Math.round(num(fLifeAge, Math.max(retAge + 1, 92), retAge + 1, 110));
    return {
      current_age: curAge,
      retirement_age: retAge,
      life_expectancy_age: lifeAge,
      tax_year: baseProfile?.tax_year ?? 2026,
      filing_status: fFilingStatus,
      annual_gross_income_cents: cents(fGrossIncome),
      state_tax_rate_pct: num(fStateTax, 5, 0, 60),
      retirement_effective_tax_pct: fRetEffTax.trim() ? num(fRetEffTax, 0, 0, 60) : 0,
      hsa_eligible: fHSAEligible,
      hsa_coverage: fHSACoverage,
      has_mega_backdoor: fMegaBackdoor,
      annual_pretax_contrib_cents: cents(fPreTax),
      annual_employer_match_cents: cents(fMatch),
      annual_roth_contrib_cents: cents(fRoth),
      annual_hsa_contrib_cents: cents(fHSA),
      annual_taxable_contrib_cents: cents(fTaxable),
      contrib_growth_pct: num(fContribGrowth, 2.5, -5, 20),
      annual_retirement_spend_cents: cents(fRetireSpend),
      drop_mortgage_at_payoff: fDropMortgage,
      safe_withdrawal_rate_pct: num(fSWR, 4, 1, 15),
      social_security_monthly_cents: cents(fSSMonthly),
      social_security_start_age: Math.round(num(fSSAge, 67, 62, 70)),
      other_retirement_income_monthly_cents: cents(fOtherIncMonthly),
      include_cash_in_portfolio: fIncludeCash,
      use_holdings_blended_return: fUseBlended,
      custom_return_pct: num(fCustomReturn, 8, -5, 25),
      custom_volatility_pct: num(fCustomVol, 13.5, 0, 60),
      inflation_pct: num(fInflation, 2.5, 0, 15),
      us_equity_return_pct: num(fUSRet, 9.5, -5, 25),
      intl_equity_return_pct: num(fIntlRet, 8.5, -5, 25),
      fixed_income_return_pct: num(fFIRet, 4.5, -5, 25),
      cash_return_pct: num(fCashRet, 3, -5, 25),
      alternatives_return_pct: num(fAltRet, 7.5, -5, 25),
      display_dollars: displayMode
    };
  }

  async function loadPlan() {
    const cached = getCachedApi<RetirementPlanResponse>('/retirement/plan');
    if (cached) {
      snapshot = cached.snapshot;
      plan = cached.plan;
      savedFlag = cached.saved;
      if (!initialized) {
        applyProfileToForm(cached.profile);
        initialized = true;
      }
      loading = false;
    } else {
      loading = true;
    }
    loadError = '';
    try {
      const res = await api.getRetirementPlan();
      snapshot = res.snapshot;
      plan = res.plan;
      savedFlag = res.saved;
      applyProfileToForm(res.profile);
      initialized = true;
    } catch (err) {
      loadError = err instanceof Error ? err.message : 'Failed to load retirement plan';
    } finally {
      loading = false;
    }
  }

  async function runEvaluate() {
    evalBusy = true;
    evalError = '';
    try {
      const res = await api.evaluateRetirement(buildProfile());
      snapshot = res.snapshot;
      plan = res.plan;
    } catch (err) {
      evalError = err instanceof Error ? err.message : 'Failed to evaluate retirement projection';
    } finally {
      evalBusy = false;
    }
  }

  function scheduleEvaluate() {
    if (!initialized) return;
    if (evalTimer) clearTimeout(evalTimer);
    evalTimer = setTimeout(() => {
      void runEvaluate();
    }, 260);
  }

  async function handleSave() {
    saveBusy = true;
    evalError = '';
    try {
      const prof = buildProfile();
      const res = await api.saveRetirementProfile(prof);
      savedFlag = res.saved;
      baseProfile = res.profile;
      ui.toast.success('Retirement plan saved');
      void runEvaluate();
    } catch (err) {
      evalError = err instanceof Error ? err.message : 'Failed to save retirement plan';
    } finally {
      saveBusy = false;
    }
  }

  function handleResetToLive() {
    if (!snapshot) return;
    const inc = snapshot.annualized_income_cents > 0 ? snapshot.annualized_income_cents : 100_000_00;
    const exp = snapshot.annualized_expense_cents > 0 ? snapshot.annualized_expense_cents : 60_000_00;
    let preTax = 0;
    let hsa = 0;
    let roth = 0;
    let taxable = 0;
    if (snapshot.annualized_savings_cents > 0) {
      let rem = snapshot.annualized_savings_cents;
      if (snapshot.has_401k_account && rem > 0) {
        preTax = Math.min(15_000_00, Math.round(rem * 0.6));
        rem -= preTax;
      }
      if (snapshot.has_hsa_account && rem > 0) {
        hsa = Math.min(4_400_00, rem);
        rem -= hsa;
      }
      if (snapshot.has_roth_ira_account && rem > 0) {
        roth = Math.min(7_500_00, rem);
        rem -= roth;
      }
      if (rem > 0) taxable = rem;
    }
    fGrossIncome = String(Math.round(inc / 100));
    fRetireSpend = String(Math.round(exp / 100));
    fPreTax = String(Math.round(preTax / 100));
    fHSA = String(Math.round(hsa / 100));
    fRoth = String(Math.round(roth / 100));
    fTaxable = String(Math.round(taxable / 100));
    fHSAEligible = snapshot.has_hsa_account;
    fDropMortgage = snapshot.mortgage_monthly_pi_cents > 0 && snapshot.mortgage_payoff_years > 0;
    ui.toast.info('Reset cash flow & savings inputs from live data');
    void runEvaluate();
  }

  function scaleDisplay(nominalCents: number, deflator: number): number {
    if (displayMode === 'real' && deflator > 0) {
      return nominalCents / deflator / 100;
    }
    return nominalCents / 100;
  }

  function retireDeflator(): number {
    const years = plan?.years ?? [];
    const retAge = Math.round(num(fRetireAge, 60, 18, 95));
    const hit = years.find((y) => y.age === retAge) ?? years[years.length - 1];
    return hit?.deflator && hit.deflator > 0 ? hit.deflator : 1;
  }

  let totalPlannedAnnualContribCents = $derived(
    cents(fPreTax) + cents(fMatch) + cents(fRoth) + cents(fHSA) + cents(fTaxable)
  );

  let projectedRetireDisplayCents = $derived.by(() => {
    if (!plan) return 0;
    if (displayMode === 'nominal') {
      return Math.round(plan.monte_carlo.median_at_retirement_real_cents * retireDeflator());
    }
    return plan.monte_carlo.median_at_retirement_real_cents;
  });

  let requiredNestEggDisplayCents = $derived.by(() => {
    if (!plan) return 0;
    return displayMode === 'nominal'
      ? plan.required_nest_egg_nominal_cents
      : plan.required_nest_egg_real_cents;
  });

  let retireP10DisplayCents = $derived.by(() => {
    if (!plan) return 0;
    return displayMode === 'nominal'
      ? Math.round(plan.monte_carlo.p10_at_retirement_real_cents * retireDeflator())
      : plan.monte_carlo.p10_at_retirement_real_cents;
  });

  let retireP90DisplayCents = $derived.by(() => {
    if (!plan) return 0;
    return displayMode === 'nominal'
      ? Math.round(plan.monte_carlo.p90_at_retirement_real_cents * retireDeflator())
      : plan.monte_carlo.p90_at_retirement_real_cents;
  });

  let successColorClass = $derived.by(() => {
    const r = plan?.monte_carlo.success_rate_pct ?? 0;
    if (r >= 85) return 'text-emerald-400';
    if (r >= 70) return 'text-amber-300';
    return 'text-rose-400';
  });

  let chartOption = $derived.by((): EChartsCoreOption => {
    const years = plan?.years ?? [];
    const ct = chartTheme();
    if (years.length === 0) return {};

    const retAge = Math.round(num(fRetireAge, 60, 18, 95));
    const retIdx = years.findIndex((y) => y.age === retAge);
    const fmtDollar = (dollars: number) => formatMoney(Math.round(dollars * 100));

    if (chartMode === 'montecarlo') {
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

      const retireMarkLine =
        retIdx >= 0
          ? {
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
            }
          : undefined;

      const tooltipCfg = chartTooltip(ct, 'axis', {
        formatter: (params: unknown) => {
          const list = Array.isArray(params) ? params : [];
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

    if (chartMode === 'buckets') {
      const ages = years.map((y) => `${y.age}`);
      const taxVals = years.map((y) => scaleDisplay(y.taxable_cents, y.deflator));
      const defVals = years.map((y) => scaleDisplay(y.tax_deferred_cents, y.deflator));
      const rothVals = years.map((y) => scaleDisplay(y.roth_cents + y.hsa_cents, y.deflator));
      const totals = years.map((_, i) => taxVals[i] + defVals[i] + rothVals[i]);
      const span = totals.length > 0 ? Math.max(...totals) - Math.min(...totals) : 0;

      return {
        backgroundColor: 'transparent',
        tooltip: chartTooltip(ct, 'axis', {
          formatter: (params: unknown) => {
            const list = Array.isArray(params) ? params : [];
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

    // Cash Flow in Retirement mode
    const retYears = years.filter((y) => y.retired);
    const ages = retYears.map((y) => `${y.age}`);
    const ssVals = retYears.map((y) => scaleDisplay(y.social_security_cents, y.deflator));
    const otherVals = retYears.map((y) => scaleDisplay(y.other_income_cents, y.deflator));
    const wdVals = retYears.map((y) => scaleDisplay(y.portfolio_withdrawal_cents, y.deflator));
    const spendVals = retYears.map((y) => scaleDisplay(y.target_spend_cents, y.deflator));
    const rmdVals = retYears.map((y) => scaleDisplay(y.rmd_cents, y.deflator));
    const allCF = [...spendVals, ...rmdVals, ...retYears.map((_, i) => ssVals[i] + otherVals[i] + wdVals[i])];
    const span = allCF.length > 0 ? Math.max(...allCF) - Math.min(...allCF) : 0;

    return {
      backgroundColor: 'transparent',
      tooltip: chartTooltip(ct, 'axis', {
        formatter: (params: unknown) => {
          const list = Array.isArray(params) ? params : [];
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
  });

  function stepBadgeClasses(status: RetirementContributionStep['status']): string {
    switch (status) {
      case 'complete':
        return 'bg-emerald-500/15 text-emerald-300';
      case 'partial':
        return 'bg-sky-500/15 text-sky-300';
      case 'caution':
        return 'bg-amber-500/20 text-amber-200';
      case 'opportunity':
        return 'bg-indigo-500/15 text-indigo-300';
      default:
        return 'bg-slate-800 text-slate-400';
    }
  }

  function stepProgressPct(s: RetirementContributionStep): number {
    if (s.annual_limit_cents <= 0) return s.planned_cents > 0 ? 100 : 0;
    return Math.min(100, Math.round((s.planned_cents / s.annual_limit_cents) * 100));
  }

  function insightBorderClass(sev: string): string {
    switch (sev) {
      case 'high':
        return 'border-rose-500/35 bg-rose-500/[0.06]';
      case 'medium':
        return 'border-amber-500/35 bg-amber-500/[0.06]';
      case 'positive':
        return 'border-emerald-500/30 bg-emerald-500/[0.05]';
      default:
        return 'border-slate-800 bg-slate-950/60';
    }
  }

  function rmdBadgeClass(level: string): string {
    if (level === 'high') return 'bg-rose-500/15 text-rose-300';
    if (level === 'moderate') return 'bg-amber-500/15 text-amber-300';
    return 'bg-emerald-500/15 text-emerald-300';
  }

  function setAssetReturn(key: string, val: string) {
    switch (key) {
      case 'us_equity':
        fUSRet = val;
        break;
      case 'intl_equity':
        fIntlRet = val;
        break;
      case 'fixed_income':
        fFIRet = val;
        break;
      case 'cash':
        fCashRet = val;
        break;
      case 'alternatives':
        fAltRet = val;
        break;
    }
    scheduleEvaluate();
  }

  function getAssetReturn(key: string): string {
    switch (key) {
      case 'us_equity':
        return fUSRet;
      case 'intl_equity':
        return fIntlRet;
      case 'fixed_income':
        return fFIRet;
      case 'cash':
        return fCashRet;
      case 'alternatives':
        return fAltRet;
      default:
        return '7';
    }
  }

  onDestroy(() => {
    if (evalTimer) clearTimeout(evalTimer);
  });

  onMount(loadPlan);
</script>

<div class="space-y-6">
  <!-- Top Action & Live Data Summary Strip -->
  <div class="flex flex-wrap items-start justify-between gap-3 rounded-2xl border border-slate-800 bg-slate-900/80 p-4">
    <div class="min-w-0 space-y-1">
      <div class="flex flex-wrap items-center gap-2 text-xs text-slate-300">
        <span class="inline-flex items-center gap-1 rounded-full bg-emerald-500/15 px-2.5 py-0.5 text-[11px] font-medium text-emerald-300">
          <TrendingUp class="h-3 w-3" />
          Live Data Seeded
        </span>
        {#if snapshot}
          <span class="tabular-nums text-slate-400">
            Investable {formatCompactDollars(snapshot.investable_total_cents / 100)}
            (Taxable {formatCompactDollars(snapshot.taxable_investment_cents / 100)} · Pre-Tax {formatCompactDollars(snapshot.tax_deferred_cents / 100)} · Roth/HSA {formatCompactDollars((snapshot.roth_cents + snapshot.hsa_cents) / 100)})
          </span>
        {/if}
      </div>
      <p class="text-[11px] text-slate-500">
        Educational planning estimates using 2026 IRS thresholds — not licensed financial, legal, or tax advice.
      </p>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      <div class="inline-flex rounded-lg border border-slate-700 bg-slate-950 p-0.5 text-xs">
        <button
          type="button"
          onclick={() => (displayMode = 'real')}
          class="rounded-md px-2.5 py-1 font-medium transition {displayMode === 'real' ? 'bg-emerald-500 text-slate-950' : 'text-slate-400 hover:text-white'}"
        >
          Today's $
        </button>
        <button
          type="button"
          onclick={() => (displayMode = 'nominal')}
          class="rounded-md px-2.5 py-1 font-medium transition {displayMode === 'nominal' ? 'bg-emerald-500 text-slate-950' : 'text-slate-400 hover:text-white'}"
        >
          Future $
        </button>
      </div>

      <button
        type="button"
        onclick={handleResetToLive}
        disabled={!snapshot || evalBusy}
        class="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs font-medium text-slate-200 hover:bg-slate-800 disabled:opacity-50"
      >
        <RotateCcw class="h-3.5 w-3.5" />
        Reset to Live
      </button>

      <button
        type="button"
        onclick={handleSave}
        disabled={saveBusy || !initialized}
        class="inline-flex items-center gap-1.5 rounded-lg bg-emerald-500 px-3 py-1.5 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-60"
      >
        <Save class="h-3.5 w-3.5" />
        {saveBusy ? 'Saving...' : savedFlag ? 'Update Plan' : 'Save Plan'}
      </button>
    </div>
  </div>

  {#if loadError}
    <div class="rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-sm text-rose-300">{loadError}</div>
  {/if}
  {#if evalError}
    <div class="rounded-xl border border-amber-500/40 bg-amber-500/10 p-3 text-xs text-amber-200">{evalError}</div>
  {/if}

  {#if loading && !plan}
    <div class="grid grid-cols-2 gap-3 lg:grid-cols-5">
      {#each [1, 2, 3, 4, 5] as _}
        <div class="h-24 animate-pulse rounded-2xl border border-slate-800 bg-slate-900/60"></div>
      {/each}
    </div>
    <div class="h-80 animate-pulse rounded-2xl border border-slate-800 bg-slate-900/60"></div>
  {:else if plan && snapshot}
    <!-- Executive KPI Strip -->
    <div class="grid grid-cols-2 gap-3 lg:grid-cols-5 {evalBusy ? 'opacity-85 transition-opacity' : ''}">
      <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-4">
        <div class="truncate text-[11px] font-medium text-slate-400">Success Probability</div>
        <div class="mt-1 truncate text-2xl font-semibold tracking-tight tabular-nums {successColorClass}">
          {plan.monte_carlo.success_rate_pct.toFixed(1)}%
        </div>
        <div class="mt-0.5 truncate text-[11px] text-slate-500">
          {#if plan.monte_carlo.depletion_risk_age > 0}
            P10 depletes at age {plan.monte_carlo.depletion_risk_age}
          {:else}
            P10 lasts to age {fLifeAge}
          {/if}
        </div>
      </div>

      <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-4">
        <div class="truncate text-[11px] font-medium text-slate-400">Median at Age {fRetireAge}</div>
        <div class="mt-1 truncate text-xl font-semibold tracking-tight text-white tabular-nums sm:text-2xl">
          {formatCompactDollars(projectedRetireDisplayCents / 100)}
        </div>
        <div class="mt-0.5 truncate text-[11px] text-slate-500 tabular-nums">
          P10 {formatCompactDollars(retireP10DisplayCents / 100)} – P90 {formatCompactDollars(retireP90DisplayCents / 100)}
        </div>
      </div>

      <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-4">
        <div class="truncate text-[11px] font-medium text-slate-400">Required Nest Egg</div>
        <div class="mt-1 truncate text-xl font-semibold tracking-tight text-sky-300 tabular-nums sm:text-2xl">
          {formatCompactDollars(requiredNestEggDisplayCents / 100)}
        </div>
        <div class="mt-0.5 truncate text-[11px] tabular-nums {plan.funded_pct >= 100 ? 'text-emerald-400' : 'text-amber-300'}">
          {plan.funded_pct.toFixed(0)}% det. funded · {fSWR}% SWR
        </div>
      </div>

      <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-4">
        <div class="truncate text-[11px] font-medium text-slate-400">Blended Return</div>
        <div class="mt-1 truncate text-xl font-semibold tracking-tight text-white tabular-nums sm:text-2xl">
          {plan.blended_real_return_pct.toFixed(2)}%
          <span class="text-xs font-normal text-slate-400">real</span>
        </div>
        <div class="mt-0.5 truncate text-[11px] text-slate-500 tabular-nums">
          {plan.blended_nominal_return_pct.toFixed(2)}% nom · {plan.blended_volatility_pct.toFixed(1)}% vol
        </div>
      </div>

      <div class="col-span-2 min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-4 lg:col-span-1">
        <div class="truncate text-[11px] font-medium text-slate-400">Coast FI &amp; FI Age</div>
        <div class="mt-1 truncate text-xl font-semibold tracking-tight tabular-nums sm:text-2xl {plan.coast_fi_reached ? 'text-emerald-400' : 'text-slate-100'}">
          {#if plan.coast_fi_reached}
            Coast FI Met
          {:else}
            {formatCompactDollars(plan.coast_fi_number_real_cents / 100)}
          {/if}
        </div>
        <div class="mt-0.5 truncate text-[11px] text-slate-500 tabular-nums">
          {#if plan.estimated_fi_age !== null}
            Est. FI age: {plan.estimated_fi_age}
          {:else}
            FI beyond age {fLifeAge}
          {/if}
        </div>
      </div>
    </div>

    <!-- Main Projection Chart -->
    <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
      <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div>
          <h3 class="text-sm font-semibold text-white">
            {#if chartMode === 'montecarlo'}
              Monte Carlo Wealth Projection ({plan.monte_carlo.simulations.toLocaleString()} Runs)
            {:else if chartMode === 'buckets'}
              Projected Portfolio by Tax Bucket
            {:else}
              Annual Retirement Cash Flow &amp; RMDs
            {/if}
          </h3>
          <p class="text-xs text-slate-500">
            Showing {displayMode === 'real' ? "today's inflation-adjusted dollars" : 'future nominal dollars'} ·
            Starting portfolio {formatMoney(plan.starting_portfolio_cents)}
            {#if plan.tax_drag_pct > 0}
              · Est. taxable drag {plan.tax_drag_pct.toFixed(2)}%/yr
            {/if}
            {#if chartMode === 'montecarlo' && yScale === 'log'}
              · Log scale
            {/if}
          </p>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          {#if chartMode === 'montecarlo'}
            <div class="inline-flex rounded-lg border border-slate-700 bg-slate-950 p-0.5 text-[11px]" role="group" aria-label="Y-axis scale">
              <button
                type="button"
                onclick={() => (yScale = 'linear')}
                class="rounded-md px-2 py-1 font-medium transition {yScale === 'linear' ? 'bg-slate-800 text-white' : 'text-slate-400 hover:text-white'}"
              >
                Linear
              </button>
              <button
                type="button"
                onclick={() => (yScale = 'log')}
                class="rounded-md px-2 py-1 font-medium transition {yScale === 'log' ? 'bg-slate-800 text-white' : 'text-slate-400 hover:text-white'}"
              >
                Log
              </button>
            </div>
          {/if}

          <div class="inline-flex rounded-lg border border-slate-700 bg-slate-950 p-0.5 text-[11px]">
            <button
              type="button"
              onclick={() => (chartMode = 'montecarlo')}
              class="rounded-md px-2.5 py-1 font-medium transition {chartMode === 'montecarlo' ? 'bg-slate-800 text-white' : 'text-slate-400 hover:text-white'}"
            >
              Monte Carlo
            </button>
            <button
              type="button"
              onclick={() => (chartMode = 'buckets')}
              class="rounded-md px-2.5 py-1 font-medium transition {chartMode === 'buckets' ? 'bg-slate-800 text-white' : 'text-slate-400 hover:text-white'}"
            >
              Tax Buckets
            </button>
            <button
              type="button"
              onclick={() => (chartMode = 'cashflow')}
              class="rounded-md px-2.5 py-1 font-medium transition {chartMode === 'cashflow' ? 'bg-slate-800 text-white' : 'text-slate-400 hover:text-white'}"
            >
              Cash Flow
            </button>
          </div>
        </div>
      </div>

      <EChart option={chartOption} height="330px" />
    </div>

    <!-- Interactive Assumptions Panel -->
    <div class="space-y-4 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h3 class="text-sm font-semibold text-white">Plan Inputs &amp; Contributions</h3>
          <p class="text-xs text-slate-500">
            Total planned savings: <span class="font-medium text-emerald-400 tabular-nums">{formatMoney(totalPlannedAnnualContribCents)}/yr</span>
            {#if snapshot.active_history_months > 0}
              · Detected cash flow ({snapshot.active_history_months} mo avg): {formatCompactDollars(snapshot.annualized_income_cents / 100)}/yr in, {formatCompactDollars(snapshot.annualized_expense_cents / 100)}/yr out ({snapshot.savings_rate_pct}% saved)
            {/if}
          </p>
        </div>
        {#if savedFlag}
          <span class="text-[11px] font-medium text-emerald-400">Saved</span>
        {/if}
      </div>

      <!-- Core Retirement Inputs -->
      <div class="grid grid-cols-2 items-end gap-3 sm:grid-cols-3 lg:grid-cols-5">
        <div>
          <label for="ret-cur-age" class="mb-1 block text-xs text-slate-400">Current Age</label>
          <input id="ret-cur-age" type="number" min="18" max="90" bind:value={fCurrentAge} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
        </div>
        <div>
          <label for="ret-age" class="mb-1 block text-xs text-slate-400">Retirement Age</label>
          <input id="ret-age" type="number" min="18" max="95" bind:value={fRetireAge} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
        </div>
        <div>
          <label for="ret-life-age" class="mb-1 block text-xs text-slate-400">Life Expectancy</label>
          <input id="ret-life-age" type="number" min="40" max="110" bind:value={fLifeAge} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
        </div>
        <div>
          <label for="ret-filing" class="mb-1 block text-xs text-slate-400">Filing Status</label>
          <select id="ret-filing" bind:value={fFilingStatus} onchange={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white">
            <option value="single">Single</option>
            <option value="mfj">Married Joint</option>
            <option value="hoh">Head of Household</option>
            <option value="mfs">Married Separate</option>
          </select>
        </div>
        <div>
          <label for="ret-income" class="mb-1 block text-xs text-slate-400">Annual Income ($)</label>
          <input id="ret-income" type="number" min="0" step="1000" bind:value={fGrossIncome} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
        </div>
        <div>
          <label for="ret-spend" class="mb-1 block text-xs text-slate-400">Retire Spend ($/yr)</label>
          <input id="ret-spend" type="number" min="0" step="1000" bind:value={fRetireSpend} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
        </div>
        <div>
          <label for="ret-swr" class="mb-1 block text-xs text-slate-400">Safe Withdrawal (%)</label>
          <input id="ret-swr" type="number" min="1" max="15" step="0.25" bind:value={fSWR} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
        </div>
        <div>
          <label for="ret-ss-mo" class="mb-1 block text-xs text-slate-400">Social Security ($/mo)</label>
          <input id="ret-ss-mo" type="number" min="0" step="100" bind:value={fSSMonthly} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
        </div>
        <div>
          <label for="ret-ss-age" class="mb-1 block text-xs text-slate-400">SS Claim Age</label>
          <input id="ret-ss-age" type="number" min="62" max="70" bind:value={fSSAge} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
        </div>
        <div class="flex items-end">
          <button
            type="button"
            onclick={() => (showAdvanced = !showAdvanced)}
            class="inline-flex w-full items-center justify-center gap-1 rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs font-medium text-slate-200 hover:bg-slate-800"
          >
            <ChevronDown class="h-3.5 w-3.5 transition-transform {showAdvanced ? 'rotate-180' : ''}" />
            {showAdvanced ? 'Hide Advanced' : 'Tax & Market'}
          </button>
        </div>
      </div>

      <!-- Annual Contributions Row -->
      <div class="border-t border-slate-800 pt-3">
        <div class="mb-2 text-[11px] font-semibold uppercase tracking-wide text-slate-400">Annual Savings Contributions ($/yr, today's dollars)</div>
        <div class="grid grid-cols-2 items-end gap-3 sm:grid-cols-3 lg:grid-cols-5">
          <div>
            <label for="ret-pretax" class="mb-1 block text-xs text-slate-400">Pre-Tax 401k / IRA</label>
            <input id="ret-pretax" type="number" min="0" step="500" bind:value={fPreTax} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
          </div>
          <div>
            <label for="ret-match" class="mb-1 block text-xs text-slate-400">Employer Match</label>
            <input id="ret-match" type="number" min="0" step="250" bind:value={fMatch} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
          </div>
          <div>
            <label for="ret-roth" class="mb-1 block text-xs text-slate-400">Roth IRA / 401k</label>
            <input id="ret-roth" type="number" min="0" step="500" bind:value={fRoth} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
          </div>
          <div>
            <label for="ret-hsa" class="mb-1 block text-xs text-slate-400">HSA Contribution</label>
            <input id="ret-hsa" type="number" min="0" step="250" bind:value={fHSA} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
          </div>
          <div>
            <label for="ret-taxable" class="mb-1 block text-xs text-slate-400">Taxable Brokerage</label>
            <input id="ret-taxable" type="number" min="0" step="500" bind:value={fTaxable} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
          </div>
        </div>
      </div>

      <!-- Collapsible Advanced Assumptions -->
      {#if showAdvanced}
        <div class="space-y-4 rounded-xl border border-slate-800 bg-slate-950/60 p-4">
          <div class="grid grid-cols-2 items-end gap-3 sm:grid-cols-3 lg:grid-cols-6">
            <div>
              <label for="ret-state-tax" class="mb-1 block text-[11px] text-slate-400">State Tax (%)</label>
              <input id="ret-state-tax" type="number" min="0" max="20" step="0.25" bind:value={fStateTax} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
            </div>
            <div>
              <label for="ret-eff-tax" class="mb-1 block text-[11px] text-slate-400">Retire Eff. Tax (%)</label>
              <input id="ret-eff-tax" type="number" min="0" max="50" step="0.5" placeholder="Auto" bind:value={fRetEffTax} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
            </div>
            <div>
              <label for="ret-infl" class="mb-1 block text-[11px] text-slate-400">Inflation (%)</label>
              <input id="ret-infl" type="number" min="0" max="15" step="0.1" bind:value={fInflation} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
            </div>
            <div>
              <label for="ret-cg" class="mb-1 block text-[11px] text-slate-400">Contrib Growth (%)</label>
              <input id="ret-cg" type="number" min="-5" max="20" step="0.25" bind:value={fContribGrowth} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
            </div>
            <div>
              <label for="ret-other-inc" class="mb-1 block text-[11px] text-slate-400">Other Income ($/mo)</label>
              <input id="ret-other-inc" type="number" min="0" step="100" bind:value={fOtherIncMonthly} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
            </div>
            <div>
              <label for="ret-hsa-cov" class="mb-1 block text-[11px] text-slate-400">HSA Plan Type</label>
              <select id="ret-hsa-cov" bind:value={fHSACoverage} onchange={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white">
                <option value="self">Self ($4,400)</option>
                <option value="family">Family ($8,750)</option>
              </select>
            </div>
          </div>

          <div class="flex flex-wrap gap-x-5 gap-y-2 text-xs text-slate-300">
            <label class="inline-flex items-center gap-2">
              <input type="checkbox" bind:checked={fUseBlended} onchange={scheduleEvaluate} class="rounded border-slate-600 bg-slate-900 accent-emerald-500" />
              Use holdings-weighted return
            </label>
            <label class="inline-flex items-center gap-2">
              <input type="checkbox" bind:checked={fHSAEligible} onchange={scheduleEvaluate} class="rounded border-slate-600 bg-slate-900 accent-emerald-500" />
              HSA eligible (HDHP)
            </label>
            <label class="inline-flex items-center gap-2">
              <input type="checkbox" bind:checked={fMegaBackdoor} onchange={scheduleEvaluate} class="rounded border-slate-600 bg-slate-900 accent-emerald-500" />
              Mega Backdoor Roth plan
            </label>
            <label class="inline-flex items-center gap-2">
              <input type="checkbox" bind:checked={fIncludeCash} onchange={scheduleEvaluate} class="rounded border-slate-600 bg-slate-900 accent-emerald-500" />
              Include cash accounts in portfolio
            </label>
            <label class="inline-flex items-center gap-2">
              <input type="checkbox" bind:checked={fDropMortgage} onchange={scheduleEvaluate} class="rounded border-slate-600 bg-slate-900 accent-emerald-500" />
              Drop mortgage P&amp;I at payoff
              {#if snapshot.mortgage_monthly_pi_cents > 0}
                <span class="text-[11px] text-slate-500">
                  ({formatMoney(snapshot.mortgage_monthly_pi_cents)}/mo · {snapshot.mortgage_payoff_years} yr left)
                </span>
              {/if}
            </label>
          </div>

          {#if !fUseBlended}
            <div class="grid grid-cols-2 gap-3 sm:max-w-sm">
              <div>
                <label for="ret-cust-r" class="mb-1 block text-[11px] text-slate-400">Custom Nominal Return (%)</label>
                <input id="ret-cust-r" type="number" min="-5" max="25" step="0.25" bind:value={fCustomReturn} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
              </div>
              <div>
                <label for="ret-cust-v" class="mb-1 block text-[11px] text-slate-400">Custom Volatility (%)</label>
                <input id="ret-cust-v" type="number" min="0" max="60" step="0.5" bind:value={fCustomVol} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
              </div>
            </div>
          {:else}
            <div class="overflow-x-auto">
              <div class="mb-1.5 flex items-center justify-between gap-2 text-[11px] text-slate-400">
                <span class="font-semibold uppercase tracking-wide">Holdings Asset-Class Return Assumptions (Nominal %)</span>
                {#if snapshot.using_default_allocation}
                  <span class="text-amber-300">Using balanced 70/15/15 default (no classified holdings yet)</span>
                {/if}
              </div>
              <table class="w-full min-w-[460px] text-left text-xs">
                <thead class="border-b border-slate-800 text-slate-500">
                  <tr>
                    <th class="py-1.5 pr-3 font-medium">Asset Class</th>
                    <th class="px-3 py-1.5 text-right font-medium">Live Value</th>
                    <th class="px-3 py-1.5 text-right font-medium">Weight</th>
                    <th class="px-3 py-1.5 text-right font-medium">Vol %</th>
                    <th class="py-1.5 pl-3 text-right font-medium">Exp. Return %</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-slate-800/60">
                  {#each snapshot.asset_classes as ac}
                    <tr>
                      <td class="py-1.5 pr-3 text-slate-200">{ac.label}</td>
                      <td class="px-3 py-1.5 text-right text-slate-400 tabular-nums">{formatCompactDollars(ac.value_cents / 100)}</td>
                      <td class="px-3 py-1.5 text-right text-slate-300 tabular-nums">{ac.weight_pct.toFixed(1)}%</td>
                      <td class="px-3 py-1.5 text-right text-slate-500 tabular-nums">{ac.volatility_pct.toFixed(1)}%</td>
                      <td class="py-1.5 pl-3 text-right">
                        <input
                          type="number"
                          step="0.25"
                          min="-5"
                          max="25"
                          aria-label="{ac.label} expected nominal return percent"
                          value={getAssetReturn(ac.key)}
                          oninput={(e) => setAssetReturn(ac.key, (e.currentTarget as HTMLInputElement).value)}
                          class="w-20 rounded border border-slate-700 bg-slate-900 px-2 py-1 text-right text-xs text-white tabular-nums"
                        />
                      </td>
                    </tr>
                  {/each}
                </tbody>
              </table>
            </div>
          {/if}
        </div>
      {/if}
    </div>

    <!-- What-If Sensitivity Scenarios -->
    {#if plan.sensitivities.length > 0}
      <div class="space-y-3">
        <h3 class="text-sm font-semibold text-white">What-If Sensitivity Analysis</h3>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-5">
          {#each plan.sensitivities as sc}
            <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-4">
              <div class="flex items-start justify-between gap-2">
                <div class="min-w-0">
                  <div class="truncate text-xs font-semibold text-white">{sc.label}</div>
                  <div class="truncate text-[11px] text-slate-500">{sc.description}</div>
                </div>
                <span class="shrink-0 rounded-full px-2 py-0.5 text-[10px] font-semibold tabular-nums {sc.success_delta_pct > 0 ? 'bg-emerald-500/15 text-emerald-300' : sc.success_delta_pct < 0 ? 'bg-rose-500/15 text-rose-300' : 'bg-slate-800 text-slate-400'}">
                  {sc.success_delta_pct > 0 ? '+' : ''}{sc.success_delta_pct.toFixed(1)}%
                </span>
              </div>
              <div class="mt-3 flex items-baseline justify-between gap-2 text-xs">
                <span class="text-slate-400">Success</span>
                <span class="font-semibold text-white tabular-nums">{sc.success_rate_pct.toFixed(1)}%</span>
              </div>
              <div class="mt-1 flex items-baseline justify-between gap-2 text-[11px]">
                <span class="text-slate-500">Retire Med. Δ</span>
                <span class="font-medium tabular-nums {sc.retire_balance_delta_real_cents >= 0 ? 'text-emerald-400' : 'text-rose-400'}">
                  {sc.retire_balance_delta_real_cents >= 0 ? '+' : ''}{formatCompactDollars(sc.retire_balance_delta_real_cents / 100)}
                </span>
              </div>
            </div>
          {/each}
        </div>
      </div>
    {/if}

    <!-- Tax-Advantage Optimization Section -->
    <div class="space-y-5 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h3 class="flex items-center gap-2 text-base font-semibold tracking-tight text-white">
            <Landmark class="h-4 w-4 text-emerald-400" />
            Tax-Advantage Guidance ({plan.tax_guidance.tax_year})
          </h3>
          <p class="mt-0.5 text-xs text-slate-400">
            Estimated federal + state brackets, 2026 IRS contribution priority waterfall, asset location tax drag, and withdrawal sequencing.
          </p>
        </div>
        <span class="rounded-full px-2.5 py-1 text-[11px] font-semibold uppercase {plan.tax_guidance.pretax_vs_roth_verdict === 'pretax' ? 'bg-indigo-500/15 text-indigo-300' : plan.tax_guidance.pretax_vs_roth_verdict === 'roth' ? 'bg-emerald-500/15 text-emerald-300' : 'bg-sky-500/15 text-sky-300'}">
          Lean: {plan.tax_guidance.pretax_vs_roth_verdict === 'pretax' ? 'Pre-Tax' : plan.tax_guidance.pretax_vs_roth_verdict === 'roth' ? 'Roth' : 'Split'}
        </span>
      </div>

      <!-- Bracket Strip + Verdict -->
      <div class="rounded-xl border border-slate-800 bg-slate-950/60 p-4 space-y-3">
        <div class="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6 text-xs">
          <div>
            <div class="text-slate-500">Fed Marginal</div>
            <div class="mt-0.5 text-base font-semibold text-white tabular-nums">{plan.tax_guidance.estimated_federal_marginal_pct.toFixed(1)}%</div>
          </div>
          <div>
            <div class="text-slate-500">State Marginal</div>
            <div class="mt-0.5 text-base font-semibold text-white tabular-nums">{plan.tax_guidance.estimated_state_pct.toFixed(1)}%</div>
          </div>
          <div>
            <div class="text-slate-500">Combined Marg.</div>
            <div class="mt-0.5 text-base font-semibold text-amber-300 tabular-nums">{plan.tax_guidance.combined_marginal_pct.toFixed(1)}%</div>
          </div>
          <div>
            <div class="text-slate-500">Est. Eff. Fed</div>
            <div class="mt-0.5 text-base font-semibold text-slate-200 tabular-nums">{plan.tax_guidance.estimated_effective_fed_pct.toFixed(1)}%</div>
          </div>
          <div>
            <div class="text-slate-500">LTCG Rate</div>
            <div class="mt-0.5 flex items-center gap-1 text-base font-semibold text-sky-300 tabular-nums">
              {plan.tax_guidance.estimated_ltcg_rate_pct.toFixed(1)}%
              {#if plan.tax_guidance.niit_applies}
                <span class="rounded bg-amber-500/20 px-1 py-0.5 text-[9px] font-semibold text-amber-200">NIIT</span>
              {/if}
            </div>
          </div>
          <div>
            <div class="text-slate-500">Retire Eff. Rate</div>
            <div class="mt-0.5 text-base font-semibold text-emerald-400 tabular-nums">{plan.tax_guidance.projected_retirement_effective_pct.toFixed(1)}%</div>
          </div>
        </div>
        <p class="text-xs leading-relaxed text-slate-300">{plan.tax_guidance.pretax_vs_roth_summary}</p>
      </div>

      {#if plan.tax_guidance.pro_rata_warning}
        <div class="flex items-start gap-2.5 rounded-xl border border-amber-500/45 bg-amber-500/10 p-3.5 text-xs text-amber-200">
          <AlertTriangle class="mt-0.5 h-4 w-4 shrink-0 text-amber-300" />
          <p class="leading-relaxed">{plan.tax_guidance.pro_rata_warning}</p>
        </div>
      {/if}

      <!-- 2026 Contribution Priority Waterfall -->
      <div class="space-y-2.5">
        <div class="text-xs font-semibold uppercase tracking-wide text-slate-400">2026 Contribution Priority Waterfall</div>
        <div class="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
          {#each plan.tax_guidance.contribution_waterfall as step}
            <div class="flex min-w-0 flex-col justify-between rounded-xl border border-slate-800 bg-slate-950/60 p-4">
              <div>
                <div class="flex items-start justify-between gap-2">
                  <div class="min-w-0 flex items-center gap-2">
                    <span class="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-slate-800 text-[11px] font-semibold text-slate-200">{step.order}</span>
                    <div class="truncate text-xs font-semibold text-white">{step.title}</div>
                  </div>
                  <span class="shrink-0 rounded-full px-2 py-0.5 text-[10px] font-semibold {stepBadgeClasses(step.status)}">
                    {step.badge}
                  </span>
                </div>
                <p class="mt-2 text-[11px] leading-relaxed text-slate-400">{step.detail}</p>
                {#if step.warning}
                  <p class="mt-1.5 text-[11px] font-medium text-amber-300">{step.warning}</p>
                {/if}
              </div>

              <div class="mt-3 space-y-1.5">
                {#if step.annual_limit_cents > 0}
                  <div class="flex justify-between text-[11px] tabular-nums">
                    <span class="text-slate-400">{formatMoney(step.planned_cents)} planned</span>
                    <span class="text-slate-500">of {formatMoney(step.annual_limit_cents)}</span>
                  </div>
                  <div class="h-1.5 w-full overflow-hidden rounded-full bg-slate-800">
                    <div
                      class="h-full rounded-full transition-all {step.status === 'complete' ? 'bg-emerald-500' : step.status === 'caution' ? 'bg-amber-400' : 'bg-sky-400'}"
                      style="width: {stepProgressPct(step)}%"
                    ></div>
                  </div>
                {/if}
                <div class="flex flex-wrap justify-between gap-2 text-[11px] tabular-nums">
                  {#if step.remaining_room_cents > 0}
                    <span class="text-sky-300">{formatMoney(step.remaining_room_cents)} room left</span>
                  {:else if step.status === 'complete'}
                    <span class="inline-flex items-center gap-1 text-emerald-400">
                      <CheckCircle2 class="h-3 w-3" /> Covered
                    </span>
                  {:else}
                    <span></span>
                  {/if}
                  {#if step.est_annual_tax_savings_cents > 0}
                    <span class="text-emerald-300">Saves ~{formatMoney(step.est_annual_tax_savings_cents)}/yr tax</span>
                  {/if}
                </div>
              </div>
            </div>
          {/each}
        </div>
      </div>

      <!-- Asset Location & Withdrawal Strategy 2-Col Grid -->
      <div class="grid grid-cols-1 gap-5 xl:grid-cols-2">
        <!-- Asset Location & Tax-Drag -->
        <div class="space-y-3 rounded-xl border border-slate-800 bg-slate-950/50 p-4">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h4 class="flex items-center gap-2 text-sm font-semibold text-white">
              <Sparkles class="h-4 w-4 text-sky-400" />
              Asset Location &amp; Tax Drag
            </h4>
            <div class="flex items-center gap-2 text-[11px] tabular-nums">
              <span class="rounded-full bg-slate-800 px-2 py-0.5 text-slate-300">
                Drag: {formatMoney(plan.tax_guidance.asset_location.estimated_annual_tax_drag_cents)}/yr
              </span>
              {#if plan.tax_guidance.asset_location.estimated_optimizable_savings_cents > 0}
                <span class="rounded-full bg-emerald-500/15 px-2 py-0.5 text-emerald-300">
                  Est. +{formatMoney(plan.tax_guidance.asset_location.estimated_optimizable_savings_cents)}/yr
                </span>
              {/if}
            </div>
          </div>

          <div class="space-y-2.5">
            {#each plan.tax_guidance.asset_location.items as item}
              <div class="rounded-lg border p-3 text-xs {insightBorderClass(item.severity)}">
                <div class="flex items-start justify-between gap-2">
                  <div class="flex items-center gap-1.5 font-semibold text-white">
                    {#if item.severity === 'positive'}
                      <CheckCircle2 class="h-3.5 w-3.5 shrink-0 text-emerald-400" />
                    {:else if item.severity === 'high' || item.severity === 'medium'}
                      <AlertTriangle class="h-3.5 w-3.5 shrink-0 {item.severity === 'high' ? 'text-rose-400' : 'text-amber-300'}" />
                    {:else}
                      <Info class="h-3.5 w-3.5 shrink-0 text-sky-400" />
                    {/if}
                    {item.title}
                  </div>
                  {#if item.impact_cents > 0}
                    <span class="shrink-0 text-[11px] font-semibold tabular-nums {item.severity === 'positive' ? 'text-emerald-300' : 'text-amber-200'}">
                      ~{formatMoney(item.impact_cents)}/yr
                    </span>
                  {/if}
                </div>
                <p class="mt-1 text-[11px] leading-relaxed text-slate-400">{item.detail}</p>
              </div>
            {/each}
          </div>
        </div>

        <!-- Withdrawal Sequencing, RMD Risk & Roth Conversion Window -->
        <div class="space-y-4 rounded-xl border border-slate-800 bg-slate-950/50 p-4">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h4 class="flex items-center gap-2 text-sm font-semibold text-white">
              <ShieldCheck class="h-4 w-4 text-emerald-400" />
              Withdrawal Sequencing &amp; RMD Risk
            </h4>
            <span class="rounded-full px-2.5 py-0.5 text-[10px] font-semibold uppercase {rmdBadgeClass(plan.tax_guidance.withdrawal.rmd_risk_level)}">
              RMD Risk: {plan.tax_guidance.withdrawal.rmd_risk_level}
            </span>
          </div>

          <!-- Tax-bucket mix at retirement -->
          <div class="space-y-1.5">
            <div class="flex justify-between text-[11px] text-slate-400">
              <span>Projected Tax-Bucket Mix at Age {fRetireAge}</span>
              <span class="tabular-nums">
                Taxable {plan.tax_guidance.withdrawal.taxable_share_at_retire_pct}% · Pre-Tax {plan.tax_guidance.withdrawal.tax_deferred_share_at_retire_pct}% · Roth/HSA {plan.tax_guidance.withdrawal.roth_hsa_share_at_retire_pct}%
              </span>
            </div>
            <div class="flex h-2.5 w-full overflow-hidden rounded-full bg-slate-800">
              <div class="bg-sky-400" style="width: {plan.tax_guidance.withdrawal.taxable_share_at_retire_pct}%"></div>
              <div class="bg-indigo-400" style="width: {plan.tax_guidance.withdrawal.tax_deferred_share_at_retire_pct}%"></div>
              <div class="bg-emerald-400" style="width: {plan.tax_guidance.withdrawal.roth_hsa_share_at_retire_pct}%"></div>
            </div>
            {#if plan.tax_guidance.withdrawal.pretax_heavy_warning}
              <p class="text-[11px] text-amber-300">
                Over 75% of your projected retirement portfolio is Pre-Tax — consider shifting some new savings or gap-year conversions to Roth.
              </p>
            {/if}
          </div>

          <!-- RMD & Conversion Window Stats -->
          <div class="grid grid-cols-2 gap-3 text-xs sm:grid-cols-3">
            <div class="rounded-lg bg-slate-900/80 p-3">
              <div class="text-[11px] text-slate-400">First RMD (Age {plan.tax_guidance.withdrawal.rmd_start_age})</div>
              <div class="mt-0.5 text-sm font-semibold text-white tabular-nums">
                {formatCompactDollars(
                  (displayMode === 'real'
                    ? plan.tax_guidance.withdrawal.projected_first_rmd_real_cents
                    : plan.tax_guidance.withdrawal.projected_first_rmd_nominal_cents) / 100
                )}/yr
              </div>
            </div>
            <div class="rounded-lg bg-slate-900/80 p-3">
              <div class="text-[11px] text-slate-400">Peak RMD (Real)</div>
              <div class="mt-0.5 text-sm font-semibold text-slate-200 tabular-nums">
                {formatCompactDollars(plan.tax_guidance.withdrawal.projected_peak_rmd_real_cents / 100)}/yr
              </div>
            </div>
            <div class="col-span-2 rounded-lg bg-slate-900/80 p-3 sm:col-span-1">
              <div class="text-[11px] text-slate-400">Roth Conv. Window</div>
              <div class="mt-0.5 text-sm font-semibold text-emerald-400 tabular-nums">
                {plan.tax_guidance.withdrawal.roth_conversion_window_years} yr
                {#if plan.tax_guidance.withdrawal.suggested_annual_conversion_real_cents > 0}
                  <span class="block text-[10px] font-normal text-slate-400">
                    ~{formatCompactDollars(plan.tax_guidance.withdrawal.suggested_annual_conversion_real_cents / 100)}/yr headroom
                  </span>
                {/if}
              </div>
            </div>
          </div>

          <div class="space-y-1.5 border-t border-slate-800 pt-3">
            <div class="text-[11px] font-semibold uppercase tracking-wide text-slate-400">Recommended Drawdown Order</div>
            {#each plan.tax_guidance.withdrawal.sequencing_steps as s}
              <p class="text-[11px] leading-relaxed text-slate-300">{s}</p>
            {/each}
          </div>
        </div>
      </div>
    </div>
  {/if}
</div>
