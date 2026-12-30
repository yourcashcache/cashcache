<script lang="ts">
  import { onDestroy, onMount, tick } from 'svelte';
  import type { EChartsCoreOption } from 'echarts/core';
  import {
    AlertTriangle,
    Baby,
    CheckCircle2,
    ChevronDown,
    HeartPulse,
    Home,
    Info,
    Landmark,
    Plus,
    RotateCcw,
    Save,
    ShieldCheck,
    Sparkles,
    Trash2,
    TrendingUp,
    Users
  } from 'lucide-svelte';
  import EChart from './EChart.svelte';
  import TaxProfileModal from './TaxProfileModal.svelte';
  import { api, getCachedApi } from '../lib/api';
  import {
    chartTheme,
    chartTooltip,
    formatZoomedAxisDollars,
    scrollableLegend
  } from '../lib/charts';
  import { dollarsToCents, formatCompactDollars, formatMoney, trimInput } from '../lib/format';
  import type {
    RetirementChildProfile,
    RetirementContributionStep,
    RetirementMilestoneEvent,
    RetirementPlanResponse,
    RetirementPlanResult,
    RetirementProfile,
    RetirementSnapshot,
    TaxProfileResponse
  } from '../lib/types';
  import { ui } from '../lib/ui.svelte';

  let {
    onOpenMortgageEvaluator,
    initialFocus = '',
    focusSeq = 0
  }: {
    onOpenMortgageEvaluator?: (loanAccountID?: string) => void;
    initialFocus?: string;
    focusSeq?: number;
  } = $props();

  let handledFocusSeq = $state(-1);

  let loading = $state(true);
  let loadError = $state('');
  let evalError = $state('');
  let evalBusy = $state(false);
  let saveBusy = $state(false);
  let savedFlag = $state(false);

  let snapshot = $state<RetirementSnapshot | null>(null);
  let plan = $state<RetirementPlanResult | null>(null);
  let baseProfile = $state<RetirementProfile | null>(null);
  let taxProfileData = $state<TaxProfileResponse | null>(null);
  let taxModalOpen = $state(false);

  // Display controls
  let displayMode = $state<'real' | 'nominal'>('real');
  let chartMode = $state<'montecarlo' | 'buckets' | 'cashflow'>('montecarlo');
  let yScale = $state<'linear' | 'log'>('linear');
  let showHousehold = $state(false);
  let showAdvanced = $state(false);

  // Form inputs (dollars as strings for smooth editing)
  let fBirthDate = $state('');
  let fCurrentAge = $state('35');
  let fRetireAge = $state('60');
  let fLifeAge = $state('92');
  let fFilingStatus = $state<'single' | 'mfj' | 'hoh' | 'mfs'>('single');
  let fGrossIncome = $state('100000');
  let fRetireSpend = $state('60000');
  let fSWR = $state('4');
  let fSSMonthly = $state('2200');
  let fSSAge = $state('67');
  let fSSHaircut = $state('0');

  // Partner / Spouse inputs
  let fHasPartner = $state(false);
  let fPartnerBirthDate = $state('');
  let fPartnerAge = $state('35');
  let fPartnerRetireAge = $state('60');
  let fPartnerWorking = $state(true);
  let fPartnerSSMonthly = $state('0');
  let fPartnerSSAge = $state('67');

  // Healthcare, Children & Milestones
  let fPreMedHealthcare = $state('0');
  let fAdjustChildSavings = $state(true);
  let fChildren = $state<
    Array<{
      id: string;
      name: string;
      birth_date: string;
      expense_override: string;
      include_college: boolean;
      college_cost: string;
    }>
  >([]);
  let fMilestones = $state<
    Array<{
      id: string;
      label: string;
      age: string;
      amount: string;
    }>
  >([]);

  let fPreTax = $state('0');
  let fMatch = $state('0');
  let fRoth = $state('0');
  let fHSA = $state('0');
  let fTaxable = $state('0');

  let fStateTax = $state('5');
  let fRetStateTax = $state('');
  let fRetEffTax = $state('');
  let fInflation = $state('2.5');
  let fContribGrowth = $state('2.5');
  let fOtherIncMonthly = $state('0');
  let fHSAEligible = $state(false);
  let fHSACoverage = $state<'self' | 'family'>('self');
  let fMegaBackdoor = $state(false);
  let fDropMortgage = $state(true);
  let fRedirectMortgage = $state(true);
  let fIncludeCash = $state(false);

  let fUseBlended = $state(true);
  let fCustomReturn = $state('8');
  let fCustomVol = $state('13.5');
  let fUSRet = $state('9.5');
  let fIntlRet = $state('8.5');
  let fFIRet = $state('4.5');
  let fCashRet = $state('3');
  let fAltRet = $state('7.5');

  // Retirement Glide Path
  let fEnableGlide = $state(false);
  let fGlideStartYrs = $state('10');
  let fRetTargetReturn = $state('6.5');
  let fRetTargetVol = $state('9.5');

  let initialized = $state(false);
  let evalTimer: ReturnType<typeof setTimeout> | null = null;

  let missingState = $derived(taxProfileData !== null && !taxProfileData.resolved.state_configured);
  let missingDOB = $derived(initialized && !trimInput(fBirthDate));
  let missingMortgageCount = $derived(
    (snapshot?.mortgages ?? []).filter((m) => !m.has_saved_terms).length
  );

  function applyProfileToForm(p: RetirementProfile) {
    baseProfile = p;
    displayMode = p.display_dollars === 'nominal' ? 'nominal' : 'real';
    fBirthDate = p.birth_date ?? '';
    fCurrentAge = String(p.current_age);
    fRetireAge = String(p.retirement_age);
    fLifeAge = String(p.life_expectancy_age);
    fFilingStatus = p.filing_status || 'single';
    fGrossIncome = String(Math.round((p.annual_gross_income_cents ?? 0) / 100));
    fRetireSpend = String(Math.round((p.annual_retirement_spend_cents ?? 0) / 100));
    fSWR = String(p.safe_withdrawal_rate_pct ?? 4);
    fSSMonthly = String(Math.round((p.social_security_monthly_cents ?? 0) / 100));
    fSSAge = String(p.social_security_start_age ?? 67);
    fSSHaircut = String(p.social_security_haircut_pct ?? 0);

    fHasPartner = Boolean(p.has_partner);
    fPartnerBirthDate = p.partner_birth_date ?? '';
    fPartnerAge = String(p.partner_current_age || p.current_age || 35);
    fPartnerRetireAge = String(p.partner_retirement_age || p.retirement_age || 60);
    fPartnerWorking = p.partner_working !== false;
    fPartnerSSMonthly = String(Math.round((p.partner_social_security_monthly_cents ?? 0) / 100));
    fPartnerSSAge = String(p.partner_social_security_start_age || 67);

    fPreMedHealthcare = String(Math.round((p.pre_medicare_healthcare_monthly_cents ?? 0) / 100));
    fAdjustChildSavings = p.adjust_savings_for_child_changes !== false;
    fChildren = (p.children ?? []).map((c) => ({
      id: c.id,
      name: c.name,
      birth_date: c.birth_date,
      expense_override: c.annual_expense_override_cents > 0 ? String(Math.round(c.annual_expense_override_cents / 100)) : '',
      include_college: Boolean(c.include_college),
      college_cost: c.annual_college_cents > 0 ? String(Math.round(c.annual_college_cents / 100)) : ''
    }));
    fMilestones = (p.milestones ?? []).map((m) => ({
      id: m.id,
      label: m.label,
      age: String(m.age),
      amount: String(Math.round(m.amount_cents / 100))
    }));

    fPreTax = String(Math.round((p.annual_pretax_contrib_cents ?? 0) / 100));
    fMatch = String(Math.round((p.annual_employer_match_cents ?? 0) / 100));
    fRoth = String(Math.round((p.annual_roth_contrib_cents ?? 0) / 100));
    fHSA = String(Math.round((p.annual_hsa_contrib_cents ?? 0) / 100));
    fTaxable = String(Math.round((p.annual_taxable_contrib_cents ?? 0) / 100));

    fStateTax = String(p.state_tax_rate_pct ?? 5);
    fRetStateTax =
      p.retirement_state_tax_rate_pct !== null && p.retirement_state_tax_rate_pct !== undefined
        ? String(p.retirement_state_tax_rate_pct)
        : '';
    fRetEffTax = p.retirement_effective_tax_pct > 0 ? String(p.retirement_effective_tax_pct) : '';
    fInflation = String(p.inflation_pct ?? 2.5);
    fContribGrowth = String(p.contrib_growth_pct ?? 2.5);
    fOtherIncMonthly = String(Math.round((p.other_retirement_income_monthly_cents ?? 0) / 100));
    fHSAEligible = Boolean(p.hsa_eligible);
    fHSACoverage = p.hsa_coverage === 'family' ? 'family' : 'self';
    fMegaBackdoor = Boolean(p.has_mega_backdoor);
    fDropMortgage = Boolean(p.drop_mortgage_at_payoff);
    fRedirectMortgage = p.redirect_paid_off_mortgage_to_savings !== false;
    fIncludeCash = Boolean(p.include_cash_in_portfolio);

    fUseBlended = p.use_holdings_blended_return !== false;
    fCustomReturn = String(p.custom_return_pct ?? 8);
    fCustomVol = String(p.custom_volatility_pct ?? 13.5);
    fUSRet = String(p.us_equity_return_pct ?? 9.5);
    fIntlRet = String(p.intl_equity_return_pct ?? 8.5);
    fFIRet = String(p.fixed_income_return_pct ?? 4.5);
    fCashRet = String(p.cash_return_pct ?? 3);
    fAltRet = String(p.alternatives_return_pct ?? 7.5);

    fEnableGlide = Boolean(p.enable_glide_path);
    fGlideStartYrs = String(p.glide_start_years_before || 10);
    fRetTargetReturn = String(p.retirement_target_return_pct ?? 6.5);
    fRetTargetVol = String(p.retirement_target_vol_pct ?? 9.5);

    if (
      p.has_partner ||
      (p.children?.length ?? 0) > 0 ||
      (p.milestones?.length ?? 0) > 0 ||
      (p.pre_medicare_healthcare_monthly_cents ?? 0) > 0
    ) {
      showHousehold = true;
    }
  }

  function num(s: string | number | null | undefined, fallback: number, min = -Infinity, max = Infinity): number {
    if (trimInput(s) === '') return fallback;
    const v = Number(s);
    if (!Number.isFinite(v)) return fallback;
    return Math.min(max, Math.max(min, v));
  }

  function cents(s: string | number | null | undefined): number {
    return Math.max(0, dollarsToCents(s));
  }

  function signedCents(s: string | number | null | undefined): number {
    return dollarsToCents(s);
  }

  function addChild() {
    const defaultDOB = `${new Date().getUTCFullYear() - 3}-06-15`;
    fChildren = [
      ...fChildren,
      {
        id: `c-${Date.now()}-${fChildren.length}`,
        name: `Child ${fChildren.length + 1}`,
        birth_date: defaultDOB,
        expense_override: '',
        include_college: true,
        college_cost: ''
      }
    ];
    showHousehold = true;
    scheduleEvaluate();
  }

  function removeChild(id: string) {
    fChildren = fChildren.filter((c) => c.id !== id);
    scheduleEvaluate();
  }

  function addMilestone() {
    const defaultAge = Math.min(95, Math.max(18, Math.round(num(fRetireAge, 60, 18, 95)) + 5));
    fMilestones = [
      ...fMilestones,
      {
        id: `m-${Date.now()}-${fMilestones.length}`,
        label: 'Major Event',
        age: String(defaultAge),
        amount: '50000'
      }
    ];
    showHousehold = true;
    scheduleEvaluate();
  }

  function removeMilestone(id: string) {
    fMilestones = fMilestones.filter((m) => m.id !== id);
    scheduleEvaluate();
  }

  function buildProfile(): RetirementProfile {
    const curAge = Math.round(num(fCurrentAge, 35, 18, 90));
    const retAge = Math.round(num(fRetireAge, Math.max(curAge, 60), curAge, 95));
    const lifeAge = Math.round(num(fLifeAge, Math.max(retAge + 1, 92), retAge + 1, 110));
    const children: RetirementChildProfile[] = fChildren
      .filter((c) => /^\d{4}-\d{2}-\d{2}$/.test(trimInput(c.birth_date)))
      .map((c) => ({
        id: c.id,
        name: trimInput(c.name) || 'Child',
        birth_date: trimInput(c.birth_date),
        annual_expense_override_cents: trimInput(c.expense_override) ? cents(c.expense_override) : 0,
        include_college: c.include_college,
        annual_college_cents: trimInput(c.college_cost) ? cents(c.college_cost) : 0
      }));
    const milestones: RetirementMilestoneEvent[] = fMilestones
      .filter((m) => trimInput(m.age) !== '')
      .map((m) => ({
        id: m.id,
        label: trimInput(m.label) || 'Milestone',
        age: Math.round(num(m.age, retAge, 18, 110)),
        amount_cents: signedCents(m.amount)
      }));

    return {
      birth_date: trimInput(fBirthDate),
      current_age: curAge,
      retirement_age: retAge,
      life_expectancy_age: lifeAge,
      has_partner: fHasPartner,
      partner_birth_date: trimInput(fPartnerBirthDate),
      partner_current_age: Math.round(num(fPartnerAge, curAge, 18, 95)),
      partner_retirement_age: Math.round(num(fPartnerRetireAge, retAge, 18, 95)),
      partner_working: fPartnerWorking,
      partner_social_security_monthly_cents: cents(fPartnerSSMonthly),
      partner_social_security_start_age: Math.round(num(fPartnerSSAge, 67, 62, 70)),
      tax_year: baseProfile?.tax_year ?? 2026,
      filing_status: fFilingStatus,
      annual_gross_income_cents: cents(fGrossIncome),
      state_tax_rate_pct: num(fStateTax, 5, 0, 60),
      retirement_state_tax_rate_pct: trimInput(fRetStateTax) ? num(fRetStateTax, 0, 0, 60) : null,
      retirement_effective_tax_pct: trimInput(fRetEffTax) ? num(fRetEffTax, 0, 0, 60) : 0,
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
      pre_medicare_healthcare_monthly_cents: cents(fPreMedHealthcare),
      drop_mortgage_at_payoff: fDropMortgage,
      redirect_paid_off_mortgage_to_savings: fRedirectMortgage,
      safe_withdrawal_rate_pct: num(fSWR, 4, 1, 15),
      social_security_monthly_cents: cents(fSSMonthly),
      social_security_start_age: Math.round(num(fSSAge, 67, 62, 70)),
      social_security_haircut_pct: num(fSSHaircut, 0, 0, 100),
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
      enable_glide_path: fEnableGlide,
      glide_start_years_before: Math.round(num(fGlideStartYrs, 10, 0, 30)),
      retirement_target_return_pct: num(fRetTargetReturn, 6.5, -5, 25),
      retirement_target_vol_pct: num(fRetTargetVol, 9.5, 0, 60),
      milestones,
      children,
      adjust_savings_for_child_changes: fAdjustChildSavings,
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
      const [res, tpRes] = await Promise.all([
        api.getRetirementPlan(),
        api.getTaxProfile().catch(() => null)
      ]);
      snapshot = res.snapshot;
      plan = res.plan;
      savedFlag = res.saved;
      taxProfileData = tpRes;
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

  $effect(() => {
    const seq = focusSeq;
    const target = initialFocus;
    if (!initialized || target !== 'dob' || handledFocusSeq === seq) return;
    handledFocusSeq = seq;
    void tick().then(() => {
      const el = document.getElementById('ret-dob');
      el?.scrollIntoView({ behavior: 'smooth', block: 'center' });
      el?.focus();
    });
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

  {#if initialized && (missingState || missingDOB || missingMortgageCount > 0)}
    <div class="flex flex-wrap items-center justify-between gap-2.5 rounded-2xl border border-amber-500/35 bg-amber-500/[0.06] px-4 py-2.5 text-xs">
      <div class="flex items-center gap-2 text-amber-200">
        <Info class="h-4 w-4 shrink-0 text-amber-400" />
        <span class="font-semibold">Improve estimate accuracy:</span>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        {#if missingState}
          <button
            type="button"
            onclick={() => (taxModalOpen = true)}
            class="rounded-lg bg-amber-500 px-2.5 py-1 text-[11px] font-semibold text-slate-950 hover:bg-amber-400"
          >
            Set US State
          </button>
        {/if}
        {#if missingDOB}
          <button
            type="button"
            onclick={() => {
              const el = document.getElementById('ret-dob');
              el?.scrollIntoView({ behavior: 'smooth', block: 'center' });
              el?.focus();
            }}
            class="rounded-lg border border-amber-500/40 bg-slate-950/70 px-2.5 py-1 text-[11px] font-medium text-amber-100 hover:bg-slate-800"
          >
            Add Birthday
          </button>
        {/if}
        {#if missingMortgageCount > 0}
          <button
            type="button"
            onclick={() => document.getElementById('ret-mortgages-section')?.scrollIntoView({ behavior: 'smooth', block: 'center' })}
            class="rounded-lg border border-amber-500/40 bg-slate-950/70 px-2.5 py-1 text-[11px] font-medium text-amber-100 hover:bg-slate-800"
          >
            Add Mortgage APR ({missingMortgageCount})
          </button>
        {/if}
      </div>
    </div>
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
        <div class="min-w-0">
          <label for="ret-dob" class="mb-1 flex items-center justify-between gap-1 text-xs text-slate-400">
            <span>Birthday</span>
            {#if plan.effective_current_age > 0}
              <span class="text-[10px] font-medium text-emerald-400">Age {plan.effective_current_age} · FRA {plan.full_retirement_age_label}</span>
            {/if}
          </label>
          <input id="ret-dob" type="date" bind:value={fBirthDate} oninput={scheduleEvaluate} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
        </div>
        {#if !trimInput(fBirthDate)}
          <div>
            <label for="ret-cur-age" class="mb-1 block text-xs text-slate-400">Current Age</label>
            <input id="ret-cur-age" type="number" min="18" max="90" bind:value={fCurrentAge} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
          </div>
        {/if}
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
          <select id="ret-filing" bind:value={fFilingStatus} onchange={() => { if (fFilingStatus === 'mfj' && !fHasPartner) fHasPartner = true; scheduleEvaluate(); }} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white">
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
          <label for="ret-ss-mo" class="mb-1 flex items-center justify-between gap-1 text-xs text-slate-400">
            <span>Social Security ($/mo)</span>
            {#if plan.estimated_ss_monthly_cents > 0}
              <button
                type="button"
                onclick={() => {
                  fSSMonthly = String(Math.round(plan!.estimated_ss_monthly_cents / 100));
                  scheduleEvaluate();
                }}
                class="rounded bg-sky-500/15 px-1.5 py-0.5 text-[10px] font-medium text-sky-300 hover:bg-sky-500/25 tabular-nums"
                title="Apply rough 2026 SSA bend-point estimate"
              >
                Est {formatCompactDollars(plan.estimated_ss_monthly_cents / 100)}
              </button>
            {/if}
          </label>
          <input id="ret-ss-mo" type="number" min="0" step="100" bind:value={fSSMonthly} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
        </div>
        <div>
          <label for="ret-ss-age" class="mb-1 block text-xs text-slate-400">SS Claim Age</label>
          <input id="ret-ss-age" type="number" min="62" max="70" bind:value={fSSAge} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
        </div>
      </div>

      <!-- Early-Retirement (<59.5) Bridge Callout -->
      {#if plan.early_retirement_bridge?.applicable}
        <div class="rounded-xl border p-3.5 text-xs {plan.early_retirement_bridge.covered_by_taxable ? 'border-emerald-500/35 bg-emerald-500/[0.06] text-emerald-100' : 'border-amber-500/45 bg-amber-500/10 text-amber-100'}">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center gap-2 font-semibold">
              <ShieldCheck class="h-4 w-4 shrink-0" />
              Early-Retirement Bridge (Age {fRetireAge} → 59½ · {plan.early_retirement_bridge.bridge_years} yrs)
            </div>
            <span class="rounded-full px-2 py-0.5 text-[10px] font-semibold uppercase {plan.early_retirement_bridge.covered_by_taxable ? 'bg-emerald-500/20 text-emerald-300' : 'bg-amber-500/20 text-amber-200'}">
              {plan.early_retirement_bridge.covered_by_taxable ? 'Covered by Taxable' : `Gap: ${formatCompactDollars(plan.early_retirement_bridge.gap_real_cents / 100)}`}
            </span>
          </div>
          <p class="mt-1 text-[11px] opacity-90 tabular-nums">
            Estimated net withdrawal need before 59½: {formatMoney(plan.early_retirement_bridge.bridge_need_real_cents)} vs. projected Taxable Brokerage {formatMoney(plan.early_retirement_bridge.projected_taxable_at_retire_real_cents)}.
          </p>
          <ul class="mt-1.5 space-y-0.5 text-[11px] opacity-85">
            {#each plan.early_retirement_bridge.guidance.slice(0, 2) as tip}
              <li>• {tip}</li>
            {/each}
          </ul>
        </div>
      {/if}

      <!-- Tracked Mortgages Strip -->
      {#if (snapshot.mortgages?.length ?? 0) > 0}
        <div id="ret-mortgages-section" class="scroll-mt-4 rounded-xl border border-slate-800 bg-slate-950/60 p-3.5">
          <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center gap-1.5 text-xs font-semibold text-white">
              <Home class="h-3.5 w-3.5 text-indigo-400" />
              Tracked Mortgages &amp; Loans
            </div>
            <span class="text-[11px] text-slate-500">Terms synced from Accounts &amp; Mortgage Evaluator</span>
          </div>
          <div class="grid gap-2 sm:grid-cols-2">
            {#each snapshot.mortgages ?? [] as m}
              <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-800/80 bg-slate-900/70 px-3 py-2 text-xs">
                <div class="min-w-0">
                  <div class="truncate font-medium text-slate-100">{m.name}</div>
                  <div class="text-[11px] text-slate-400 tabular-nums">
                    {formatMoney(m.balance_cents)}
                    {#if m.has_saved_terms}
                      · <span class="text-emerald-300">{m.interest_rate_pct.toFixed(2)}% APR</span>
                      {#if m.monthly_pi_cents > 0}
                        · {formatMoney(m.monthly_pi_cents)}/mo P&amp;I
                      {/if}
                      {#if m.payoff_year > 0}
                        · Payoff {m.payoff_year}
                      {/if}
                    {:else}
                      · <span class="text-amber-300">No APR saved</span>
                    {/if}
                  </div>
                </div>
                {#if onOpenMortgageEvaluator}
                  <button
                    type="button"
                    onclick={() => onOpenMortgageEvaluator?.(m.account_id)}
                    class="rounded-md border border-slate-700 px-2 py-1 text-[10px] font-medium text-slate-200 hover:bg-slate-800"
                  >
                    {m.has_saved_terms ? 'Edit Terms' : 'Add APR'}
                  </button>
                {/if}
              </div>
            {/each}
          </div>
        </div>
      {/if}

      <!-- Toggle Buttons for Expandable Sections -->
      <div class="flex flex-wrap items-center gap-2">
        <button
          type="button"
          onclick={() => (showHousehold = !showHousehold)}
          class="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-950 px-3 py-1.5 text-xs font-medium text-slate-200 hover:bg-slate-800"
        >
          <Users class="h-3.5 w-3.5 text-sky-400" />
          Household, Children &amp; Healthcare
          <ChevronDown class="h-3.5 w-3.5 transition-transform {showHousehold ? 'rotate-180' : ''}" />
        </button>
        <button
          type="button"
          onclick={() => (showAdvanced = !showAdvanced)}
          class="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-950 px-3 py-1.5 text-xs font-medium text-slate-200 hover:bg-slate-800"
        >
          <ChevronDown class="h-3.5 w-3.5 transition-transform {showAdvanced ? 'rotate-180' : ''}" />
          {showAdvanced ? 'Hide Tax & Market' : 'Tax, Glide Path & Market'}
        </button>
      </div>

      <!-- Expandable Household, Partner, Children, Healthcare & Milestones Panel -->
      {#if showHousehold}
        <div class="space-y-4 rounded-xl border border-slate-800 bg-slate-950/60 p-4">
          <!-- Partner / Spouse -->
          <div class="space-y-2.5">
            <label class="inline-flex items-center gap-2 text-xs font-semibold text-white">
              <input type="checkbox" bind:checked={fHasPartner} onchange={scheduleEvaluate} class="rounded border-slate-600 bg-slate-900 accent-emerald-500" />
              Include Partner / Spouse (doubles MFJ 401k &amp; IRA caps)
            </label>
            {#if fHasPartner}
              <div class="grid grid-cols-2 items-end gap-3 sm:grid-cols-3 lg:grid-cols-5">
                <div class="min-w-0">
                  <label for="ret-partner-dob" class="mb-1 block text-[11px] text-slate-400">Partner Birthday</label>
                  <input id="ret-partner-dob" type="date" bind:value={fPartnerBirthDate} oninput={scheduleEvaluate} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white" />
                </div>
                <div>
                  <label for="ret-partner-ret" class="mb-1 block text-[11px] text-slate-400">Partner Retire Age</label>
                  <input id="ret-partner-ret" type="number" min="18" max="95" bind:value={fPartnerRetireAge} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
                </div>
                <div>
                  <label for="ret-partner-ss" class="mb-1 flex items-center justify-between gap-1 text-[11px] text-slate-400">
                    <span>Partner SS ($/mo)</span>
                    {#if plan.partner_estimated_ss_monthly_cents > 0}
                      <button
                        type="button"
                        onclick={() => {
                          fPartnerSSMonthly = String(Math.round(plan!.partner_estimated_ss_monthly_cents / 100));
                          scheduleEvaluate();
                        }}
                        class="rounded bg-sky-500/15 px-1 py-0.5 text-[9px] text-sky-300"
                      >
                        Est
                      </button>
                    {/if}
                  </label>
                  <input id="ret-partner-ss" type="number" min="0" step="100" bind:value={fPartnerSSMonthly} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
                </div>
                <div>
                  <label for="ret-partner-ss-age" class="mb-1 block text-[11px] text-slate-400">Partner SS Age</label>
                  <input id="ret-partner-ss-age" type="number" min="62" max="70" bind:value={fPartnerSSAge} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
                </div>
                <label class="inline-flex items-center gap-2 pb-2 text-xs text-slate-300">
                  <input type="checkbox" bind:checked={fPartnerWorking} onchange={scheduleEvaluate} class="rounded border-slate-600 bg-slate-900 accent-emerald-500" />
                  Partner working
                </label>
              </div>
            {/if}
          </div>

          <!-- Pre-Medicare Healthcare Bridge -->
          <div class="grid gap-3 border-t border-slate-800 pt-3 sm:grid-cols-2 lg:grid-cols-3">
            <div>
              <label for="ret-hc-mo" class="mb-1 flex items-center gap-1.5 text-[11px] font-medium text-slate-300">
                <HeartPulse class="h-3.5 w-3.5 text-rose-400" />
                Pre-Medicare Healthcare ($/mo)
              </label>
              <input id="ret-hc-mo" type="number" min="0" step="50" placeholder="e.g. 1200" bind:value={fPreMedHealthcare} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
              <p class="mt-1 text-[10px] text-slate-500">Added while retired &amp; under age 65 (ACA/COBRA estimate).</p>
            </div>
          </div>

          <!-- Children & College Estimator -->
          <div class="space-y-2.5 border-t border-slate-800 pt-3">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="flex items-center gap-1.5 text-xs font-semibold text-white">
                <Baby class="h-3.5 w-3.5 text-amber-300" />
                Children &amp; College Expenses (Birthday-Driven)
              </div>
              <button
                type="button"
                onclick={addChild}
                class="inline-flex items-center gap-1 rounded-lg border border-slate-700 px-2.5 py-1 text-[11px] font-medium text-slate-200 hover:bg-slate-800"
              >
                <Plus class="h-3 w-3" /> Add Child
              </button>
            </div>
            {#if plan.children_summary && plan.children_summary.child_count > 0}
              <div class="flex flex-wrap items-center gap-2 text-[11px] tabular-nums">
                <span class="rounded-full bg-slate-900 px-2 py-0.5 text-slate-300">Current: {formatCompactDollars(plan.children_summary.current_annual_cost_real_cents / 100)}/yr</span>
                <span class="rounded-full bg-slate-900 px-2 py-0.5 text-slate-300">Peak: {formatCompactDollars(plan.children_summary.peak_annual_cost_real_cents / 100)}/yr</span>
                {#if plan.children_summary.total_remaining_college_real_cents > 0}
                  <span class="rounded-full bg-indigo-500/15 px-2 py-0.5 text-indigo-300">College total: {formatCompactDollars(plan.children_summary.total_remaining_college_real_cents / 100)}</span>
                {/if}
                {#if plan.children_summary.empty_nest_age > 0}
                  <span class="rounded-full bg-emerald-500/15 px-2 py-0.5 text-emerald-300">Empty nest at age {plan.children_summary.empty_nest_age}</span>
                {/if}
                {#if plan.tax_guidance.child_tax_credit_cents > 0}
                  <span class="rounded-full bg-sky-500/15 px-2 py-0.5 text-sky-300">2026 CTC: {formatMoney(plan.tax_guidance.child_tax_credit_cents)}</span>
                {/if}
                {#if plan.children_summary.current_annual_cost_real_cents > 0}
                  <button
                    type="button"
                    onclick={() => {
                      const next = Math.max(0, cents(fRetireSpend) - plan!.children_summary!.current_annual_cost_real_cents);
                      fRetireSpend = String(Math.round(next / 100));
                      ui.toast.info('Subtracted current child cost from base retirement spend');
                      scheduleEvaluate();
                    }}
                    class="rounded-full border border-emerald-500/40 bg-emerald-500/10 px-2 py-0.5 text-[10px] font-medium text-emerald-300 hover:bg-emerald-500/20"
                  >
                    Exclude current child cost from base retire spend
                  </button>
                {/if}
              </div>
            {/if}
            {#if fChildren.length > 0}
              <div class="space-y-2">
                {#each fChildren as child (child.id)}
                  <div class="grid grid-cols-2 items-end gap-2 rounded-lg border border-slate-800 bg-slate-900/70 p-2.5 sm:grid-cols-6">
                    <label class="block text-[10px] text-slate-400">
                      <span class="mb-1 block">Name</span>
                      <input type="text" bind:value={child.name} oninput={scheduleEvaluate} class="w-full rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-white" />
                    </label>
                    <label class="block min-w-0 text-[10px] text-slate-400">
                      <span class="mb-1 block">Birthday</span>
                      <input type="date" bind:value={child.birth_date} oninput={scheduleEvaluate} class="w-full min-w-0 max-w-full rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-white" />
                    </label>
                    <label class="block text-[10px] text-slate-400">
                      <span class="mb-1 block">Living $/yr (Auto)</span>
                      <input type="number" min="0" placeholder="Age-tiered" bind:value={child.expense_override} oninput={scheduleEvaluate} class="w-full rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-white tabular-nums" />
                    </label>
                    <label class="inline-flex items-center gap-1.5 pb-1.5 text-[11px] text-slate-300">
                      <input type="checkbox" bind:checked={child.include_college} onchange={scheduleEvaluate} class="rounded border-slate-600 bg-slate-950 accent-emerald-500" />
                      College (18–21)
                    </label>
                    <label class="block text-[10px] text-slate-400">
                      <span class="mb-1 block">College $/yr</span>
                      <input type="number" min="0" placeholder="$28k" disabled={!child.include_college} bind:value={child.college_cost} oninput={scheduleEvaluate} class="w-full rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-white tabular-nums disabled:opacity-40" />
                    </label>
                    <div class="flex justify-end pb-1">
                      <button type="button" onclick={() => removeChild(child.id)} class="rounded p-1.5 text-slate-500 hover:bg-rose-500/10 hover:text-rose-400" title="Remove child">
                        <Trash2 class="h-3.5 w-3.5" />
                      </button>
                    </div>
                  </div>
                {/each}
              </div>
              <label class="inline-flex items-center gap-2 text-[11px] text-slate-400">
                <input type="checkbox" bind:checked={fAdjustChildSavings} onchange={scheduleEvaluate} class="rounded border-slate-600 bg-slate-900 accent-emerald-500" />
                Adjust working-year savings as child &amp; college expenses rise or drop off (no double-counting today)
              </label>
            {/if}
          </div>

          <!-- One-Time Milestones -->
          <div class="space-y-2 border-t border-slate-800 pt-3">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="text-xs font-semibold text-white">One-Time Milestones (Windfalls &amp; Major Expenses)</div>
              <button
                type="button"
                onclick={addMilestone}
                class="inline-flex items-center gap-1 rounded-lg border border-slate-700 px-2.5 py-1 text-[11px] font-medium text-slate-200 hover:bg-slate-800"
              >
                <Plus class="h-3 w-3" /> Add Milestone
              </button>
            </div>
            {#if fMilestones.length > 0}
              <div class="space-y-2">
                {#each fMilestones as ms (ms.id)}
                  <div class="grid grid-cols-2 items-end gap-2 rounded-lg border border-slate-800 bg-slate-900/70 p-2.5 sm:grid-cols-4">
                    <label class="block text-[10px] text-slate-400">
                      <span class="mb-1 block">Label</span>
                      <input type="text" placeholder="Downsize, Tuition..." bind:value={ms.label} oninput={scheduleEvaluate} class="w-full rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-white" />
                    </label>
                    <label class="block text-[10px] text-slate-400">
                      <span class="mb-1 block">At Age</span>
                      <input type="number" min="18" max="110" bind:value={ms.age} oninput={scheduleEvaluate} class="w-full rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-white tabular-nums" />
                    </label>
                    <label class="block text-[10px] text-slate-400">
                      <span class="mb-1 block">Amount (+/− $)</span>
                      <input type="number" step="1000" bind:value={ms.amount} oninput={scheduleEvaluate} class="w-full rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-white tabular-nums" />
                    </label>
                    <div class="flex justify-end pb-1">
                      <button type="button" onclick={() => removeMilestone(ms.id)} class="rounded p-1.5 text-slate-500 hover:bg-rose-500/10 hover:text-rose-400" title="Remove milestone">
                        <Trash2 class="h-3.5 w-3.5" />
                      </button>
                    </div>
                  </div>
                {/each}
              </div>
            {/if}
          </div>
        </div>
      {/if}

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
              <label for="ret-state-tax" class="mb-1 block text-[11px] text-slate-400">Working State Tax (%)</label>
              <input id="ret-state-tax" type="number" min="0" max="20" step="0.25" bind:value={fStateTax} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
            </div>
            <div>
              <label for="ret-ret-state-tax" class="mb-1 block text-[11px] text-slate-400">Retire State Tax (%)</label>
              <input id="ret-ret-state-tax" type="number" min="0" max="20" step="0.25" placeholder="Same" bind:value={fRetStateTax} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
            </div>
            <div>
              <label for="ret-ss-haircut" class="mb-1 block text-[11px] text-slate-400">SS Haircut (%)</label>
              <input id="ret-ss-haircut" type="number" min="0" max="100" step="5" bind:value={fSSHaircut} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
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
              <input type="checkbox" bind:checked={fEnableGlide} onchange={scheduleEvaluate} class="rounded border-slate-600 bg-slate-900 accent-emerald-500" />
              Retirement glide path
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
            {#if fDropMortgage}
              <label class="inline-flex items-center gap-2">
                <input type="checkbox" bind:checked={fRedirectMortgage} onchange={scheduleEvaluate} class="rounded border-slate-600 bg-slate-900 accent-emerald-500" />
                Redirect paid-off mortgage P&amp;I to savings
              </label>
            {/if}
          </div>

          {#if fEnableGlide}
            <div class="grid grid-cols-3 gap-3 rounded-lg border border-slate-800 bg-slate-900/60 p-3 sm:max-w-lg">
              <div>
                <label for="ret-glide-yrs" class="mb-1 block text-[11px] text-slate-400">Start Yrs Before</label>
                <input id="ret-glide-yrs" type="number" min="0" max="30" bind:value={fGlideStartYrs} oninput={scheduleEvaluate} class="w-full rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-white tabular-nums" />
              </div>
              <div>
                <label for="ret-glide-ret" class="mb-1 block text-[11px] text-slate-400">Retire Return (%)</label>
                <input id="ret-glide-ret" type="number" min="-5" max="25" step="0.25" bind:value={fRetTargetReturn} oninput={scheduleEvaluate} class="w-full rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-white tabular-nums" />
              </div>
              <div>
                <label for="ret-glide-vol" class="mb-1 block text-[11px] text-slate-400">Retire Vol (%)</label>
                <input id="ret-glide-vol" type="number" min="0" max="60" step="0.5" bind:value={fRetTargetVol} oninput={scheduleEvaluate} class="w-full rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-white tabular-nums" />
              </div>
            </div>
          {/if}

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
      <div class="space-y-4 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
        <div>
          <h3 class="text-sm font-semibold text-white">What-If Sensitivity Analysis</h3>
          <p class="mt-0.5 text-xs text-slate-400">
            Impact of single-lever changes on Monte Carlo success rate and median retirement balance.
          </p>
        </div>
        <div class="grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:grid-cols-3">
          {#each plan.sensitivities as sc}
            <div class="flex min-w-0 flex-col justify-between rounded-xl border border-slate-800 bg-slate-950/60 p-4">
              <div>
                <div class="flex items-start justify-between gap-3">
                  <div class="text-sm font-semibold text-white">{sc.label}</div>
                  <span class="shrink-0 rounded-full px-2.5 py-0.5 text-[11px] font-semibold tabular-nums {sc.success_delta_pct > 0 ? 'bg-emerald-500/15 text-emerald-300' : sc.success_delta_pct < 0 ? 'bg-rose-500/15 text-rose-300' : 'bg-slate-800 text-slate-400'}">
                    {sc.success_delta_pct > 0 ? '+' : ''}{sc.success_delta_pct.toFixed(1)}%
                  </span>
                </div>
                <p class="mt-1 text-xs leading-relaxed text-slate-400">{sc.description}</p>
              </div>
              <div class="mt-3.5 space-y-1.5 border-t border-slate-800/80 pt-3 text-xs">
                <div class="flex items-baseline justify-between gap-3">
                  <span class="text-slate-400">Success Rate</span>
                  <span class="font-semibold text-white tabular-nums">{sc.success_rate_pct.toFixed(1)}%</span>
                </div>
                <div class="flex items-baseline justify-between gap-3">
                  <span class="text-slate-400">Median at Retire Δ</span>
                  <span class="font-medium tabular-nums {sc.retire_balance_delta_real_cents >= 0 ? 'text-emerald-400' : 'text-rose-400'}">
                    {sc.retire_balance_delta_real_cents >= 0 ? '+' : ''}{formatCompactDollars(sc.retire_balance_delta_real_cents / 100)}
                  </span>
                </div>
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

{#if taxModalOpen && taxProfileData}
  <TaxProfileModal
    profile={taxProfileData.profile}
    states={taxProfileData.states}
    resolved={taxProfileData.resolved}
    onClose={() => (taxModalOpen = false)}
    onSaved={(profile, resolved) => {
      taxProfileData = taxProfileData ? { ...taxProfileData, profile, resolved, saved: true } : null;
      fStateTax = String(resolved.effective_state_rate_pct);
      if (profile.filing_status === 'single' || profile.filing_status === 'mfj' || profile.filing_status === 'hoh' || profile.filing_status === 'mfs') {
        fFilingStatus = profile.filing_status;
      }
      scheduleEvaluate();
    }}
  />
{/if}
