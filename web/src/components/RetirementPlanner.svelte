<script lang="ts">
  import { onDestroy, onMount, tick } from 'svelte';
  import type { EChartsCoreOption } from 'echarts/core';
  import {
    AlertTriangle,
    Baby,
    CheckCircle2,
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
  } from '@lucide/svelte';
  import EChart from './EChart.svelte';
  import MoneyInput from './MoneyInput.svelte';
  import RetirementAdvancedCards from './RetirementAdvancedCards.svelte';
  import SegmentedControl from './SegmentedControl.svelte';
  import TaxProfileModal from './TaxProfileModal.svelte';
  import { api, getCachedApi } from '../lib/api';
  import { buildRetirementChartOption } from '../lib/retirementCharts';
  import { centsToMoneyInput, dollarsToCents, formatCompactDollars, formatMoney, trimInput } from '../lib/format';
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
  let editorTab = $state<'core' | 'savings' | 'family' | 'advanced'>('core');
  let savedProfileSnapshot = $state('');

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
  let fHCMode = $state<'manual' | 'auto'>('manual');
  let fHCMetal = $state<'bronze' | 'silver' | 'gold'>('silver');
  let fHCIncludeOOP = $state(true);
  let fHCOOPAnnual = $state('');
  let fHCExcessInfl = $state('1.5');
  let fHCZip = $state('');
  let fHCEmployerPartner = $state(false);
  let hcQuoteBusy = $state(false);
  let hcQuoteMsg = $state('');
  let hcQuoteErr = $state('');
  let hcSummary = $derived(plan?.pre_medicare_healthcare ?? null);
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
    fGrossIncome = centsToMoneyInput(p.annual_gross_income_cents ?? 0, { allowCents: false });
    fRetireSpend = centsToMoneyInput(p.annual_retirement_spend_cents ?? 0, { allowCents: false });
    fSWR = String(p.safe_withdrawal_rate_pct ?? 4);
    fSSMonthly = centsToMoneyInput(p.social_security_monthly_cents ?? 0, { allowCents: false });
    fSSAge = String(p.social_security_start_age ?? 67);
    fSSHaircut = String(p.social_security_haircut_pct ?? 0);

    fHasPartner = Boolean(p.has_partner);
    fPartnerBirthDate = p.partner_birth_date ?? '';
    fPartnerAge = String(p.partner_current_age || p.current_age || 35);
    fPartnerRetireAge = String(p.partner_retirement_age || p.retirement_age || 60);
    fPartnerWorking = p.partner_working !== false;
    fPartnerSSMonthly = centsToMoneyInput(p.partner_social_security_monthly_cents ?? 0, { allowCents: false });
    fPartnerSSAge = String(p.partner_social_security_start_age || 67);

    fPreMedHealthcare = centsToMoneyInput(p.pre_medicare_healthcare_monthly_cents ?? 0, { allowCents: false });
    fHCMode = p.pre_medicare_healthcare_mode === 'auto' ? 'auto' : 'manual';
    fHCMetal = p.pre_medicare_metal_tier === 'bronze' || p.pre_medicare_metal_tier === 'gold' ? p.pre_medicare_metal_tier : 'silver';
    fHCIncludeOOP = p.pre_medicare_include_oop !== false;
    fHCOOPAnnual =
      p.pre_medicare_oop_annual_cents && p.pre_medicare_oop_annual_cents > 0
        ? centsToMoneyInput(p.pre_medicare_oop_annual_cents, { allowCents: false })
        : '';
    fHCExcessInfl = String(p.pre_medicare_excess_inflation_pct ?? 1.5);
    fHCZip = p.pre_medicare_zip_code ?? '';
    fHCEmployerPartner = Boolean(p.pre_medicare_employer_coverage_until_partner_retires);
    fAdjustChildSavings = p.adjust_savings_for_child_changes !== false;
    fChildren = (p.children ?? []).map((c) => ({
      id: c.id,
      name: c.name,
      birth_date: c.birth_date,
      expense_override: c.annual_expense_override_cents > 0 ? centsToMoneyInput(c.annual_expense_override_cents, { allowCents: false }) : '',
      include_college: Boolean(c.include_college),
      college_cost: c.annual_college_cents > 0 ? centsToMoneyInput(c.annual_college_cents, { allowCents: false }) : ''
    }));
    fMilestones = (p.milestones ?? []).map((m) => ({
      id: m.id,
      label: m.label,
      age: String(m.age),
      amount: centsToMoneyInput(m.amount_cents, { allowCents: false })
    }));

    fPreTax = centsToMoneyInput(p.annual_pretax_contrib_cents ?? 0, { allowCents: false });
    fMatch = centsToMoneyInput(p.annual_employer_match_cents ?? 0, { allowCents: false });
    fRoth = centsToMoneyInput(p.annual_roth_contrib_cents ?? 0, { allowCents: false });
    fHSA = centsToMoneyInput(p.annual_hsa_contrib_cents ?? 0, { allowCents: false });
    fTaxable = centsToMoneyInput(p.annual_taxable_contrib_cents ?? 0, { allowCents: false });

    fStateTax = String(p.state_tax_rate_pct ?? 5);
    fRetStateTax =
      p.retirement_state_tax_rate_pct !== null && p.retirement_state_tax_rate_pct !== undefined
        ? String(p.retirement_state_tax_rate_pct)
        : '';
    fRetEffTax = p.retirement_effective_tax_pct > 0 ? String(p.retirement_effective_tax_pct) : '';
    fInflation = String(p.inflation_pct ?? 2.5);
    fContribGrowth = String(p.contrib_growth_pct ?? 2.5);
    fOtherIncMonthly = centsToMoneyInput(p.other_retirement_income_monthly_cents ?? 0, { allowCents: false });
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

    savedProfileSnapshot = JSON.stringify(buildProfile());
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
    editorTab = 'family';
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
        amount: centsToMoneyInput(50_000_00, { allowCents: false })
      }
    ];
    editorTab = 'family';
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
      pre_medicare_healthcare_mode: fHCMode,
      pre_medicare_metal_tier: fHCMetal,
      pre_medicare_include_oop: fHCIncludeOOP,
      pre_medicare_oop_annual_cents: trimInput(fHCOOPAnnual) ? cents(fHCOOPAnnual) : 0,
      pre_medicare_excess_inflation_pct: num(fHCExcessInfl, 1.5, 0, 8),
      pre_medicare_zip_code: trimInput(fHCZip),
      pre_medicare_employer_coverage_until_partner_retires: fHCEmployerPartner,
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
      savedProfileSnapshot = JSON.stringify(buildProfile());
      ui.toast.success('Retirement plan saved');
      void runEvaluate();
    } catch (err) {
      evalError = err instanceof Error ? err.message : 'Failed to save retirement plan';
    } finally {
      saveBusy = false;
    }
  }

  async function handleFetchHealthcareQuote() {
    const zip = trimInput(fHCZip);
    if (!/^\d{5}$/.test(zip)) {
      hcQuoteErr = 'Enter a valid 5-digit US ZIP code.';
      hcQuoteMsg = '';
      return;
    }
    hcQuoteBusy = true;
    hcQuoteErr = '';
    hcQuoteMsg = '';
    try {
      const res = await api.lookupHealthcareQuote(zip, true);
      if (res.quote.source === 'cms_live') {
        hcQuoteMsg = `Fetched ${res.quote.plan_year} live rates for ${res.quote.county_name}, ${res.quote.state_code} (Age-40 Silver ${formatCompactDollars(res.quote.age40_silver_monthly_cents / 100)}/mo).`;
      } else {
        hcQuoteMsg = res.quote.note || `Using 2026 benchmark for ${res.quote.state_name || 'US'}.`;
      }
      await runEvaluate();
    } catch (err) {
      hcQuoteErr = err instanceof Error ? err.message : 'Failed to look up healthcare quote';
    } finally {
      hcQuoteBusy = false;
    }
  }

  function handleDiscard() {
    if (!baseProfile) return;
    applyProfileToForm(baseProfile);
    ui.toast.info('Reverted unsaved changes');
    void runEvaluate();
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
    fGrossIncome = centsToMoneyInput(inc, { allowCents: false });
    fRetireSpend = centsToMoneyInput(exp, { allowCents: false });
    fPreTax = centsToMoneyInput(preTax, { allowCents: false });
    fHSA = centsToMoneyInput(hsa, { allowCents: false });
    fRoth = centsToMoneyInput(roth, { allowCents: false });
    fTaxable = centsToMoneyInput(taxable, { allowCents: false });
    fHSAEligible = snapshot.has_hsa_account;
    fDropMortgage = snapshot.mortgage_monthly_pi_cents > 0 && snapshot.mortgage_payoff_years > 0;
    ui.toast.info('Reset cash flow & savings inputs from live data');
    void runEvaluate();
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

  let isDirty = $derived(
    initialized && savedProfileSnapshot !== '' && JSON.stringify(buildProfile()) !== savedProfileSnapshot
  );

  let effectiveAgeNum = $derived(
    plan?.effective_current_age && plan.effective_current_age > 0
      ? plan.effective_current_age
      : Math.round(num(fCurrentAge, 35, 18, 90))
  );

  let retireAgeNum = $derived(Math.round(num(fRetireAge, 60, 18, 95)));
  let yearsToRetire = $derived(Math.max(0, retireAgeNum - effectiveAgeNum));
  let savingsRatePct = $derived.by(() => {
    const gross = cents(fGrossIncome);
    if (gross <= 0) return 0;
    return Math.round((totalPlannedAnnualContribCents / gross) * 100);
  });
  let spendPctOfGross = $derived.by(() => {
    const gross = cents(fGrossIncome);
    if (gross <= 0) return 0;
    return Math.round((cents(fRetireSpend) / gross) * 100);
  });
  let familyItemCount = $derived(
    (fHasPartner ? 1 : 0) + fChildren.length + fMilestones.length + (snapshot?.mortgages?.length ?? 0)
  );

  function savingsCapFor(bucket: 'pretax' | 'roth' | 'hsa'): { limitCents: number; plannedCents: number; pct: number } {
    const steps = plan?.tax_guidance.contribution_waterfall ?? [];
    let step: RetirementContributionStep | undefined;
    if (bucket === 'pretax') {
      step = steps.find((s) => s.title.toLowerCase().includes('401') && s.annual_limit_cents > 0);
    } else if (bucket === 'roth') {
      step = steps.find((s) => s.title.toLowerCase().includes('roth ira') && s.annual_limit_cents > 0);
    } else {
      step = steps.find((s) => s.title.toLowerCase().includes('hsa') && s.annual_limit_cents > 0);
    }
    const mult = bucket === 'roth' && fHasPartner ? 2 : 1;
    const fallbackLimit =
      bucket === 'pretax'
        ? (fHasPartner ? 49_000_00 : 24_500_00)
        : bucket === 'roth'
          ? (fHasPartner ? 15_000_00 : 7_500_00)
          : fHSACoverage === 'family'
            ? 8_750_00
            : 4_400_00;
    const limitCents = step && step.annual_limit_cents > 0 ? step.annual_limit_cents : fallbackLimit * (step ? 1 : mult > 1 ? 1 : 1);
    const plannedCents = bucket === 'pretax' ? cents(fPreTax) : bucket === 'roth' ? cents(fRoth) : cents(fHSA);
    const pct = limitCents > 0 ? Math.min(100, Math.round((plannedCents / limitCents) * 100)) : 0;
    return { limitCents, plannedCents, pct };
  }

  let preTaxCap = $derived(savingsCapFor('pretax'));
  let rothCap = $derived(savingsCapFor('roth'));
  let hsaCap = $derived(savingsCapFor('hsa'));

  let pre65Years = $derived(Math.max(0, 65 - retireAgeNum));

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

  let chartOption = $derived.by((): EChartsCoreOption =>
    buildRetirementChartOption(chartMode, {
      plan,
      retAge: Math.round(num(fRetireAge, 60, 18, 95)),
      displayMode,
      yScale
    })
  );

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
      case 'crypto':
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
      case 'crypto':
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
    editorTab = 'core';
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
      <SegmentedControl
        size="sm"
        options={[
          { value: 'real', label: "Today's $" },
          { value: 'nominal', label: 'Future $' }
        ]}
        value={displayMode}
        onChange={(m) => (displayMode = m)}
      />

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
              editorTab = 'core';
              void tick().then(() => {
                const el = document.getElementById('ret-dob');
                el?.scrollIntoView({ behavior: 'smooth', block: 'center' });
                el?.focus();
              });
            }}
            class="rounded-lg border border-amber-500/40 bg-slate-950/70 px-2.5 py-1 text-[11px] font-medium text-amber-100 hover:bg-slate-800"
          >
            Add Birthday
          </button>
        {/if}
        {#if missingMortgageCount > 0}
          <button
            type="button"
            onclick={() => {
              editorTab = 'family';
              void tick().then(() => {
                document.getElementById('ret-mortgages-section')?.scrollIntoView({ behavior: 'smooth', block: 'center' });
              });
            }}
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
            <SegmentedControl
              variant="slate"
              ariaLabel="Y-axis scale"
              options={[
                { value: 'linear', label: 'Linear' },
                { value: 'log', label: 'Log' }
              ]}
              value={yScale}
              onChange={(s) => (yScale = s)}
            />
          {/if}

          <SegmentedControl
            variant="slate"
            options={[
              { value: 'montecarlo', label: 'Monte Carlo' },
              { value: 'buckets', label: 'Tax Buckets', shortLabel: 'Buckets' },
              { value: 'cashflow', label: 'Cash Flow' }
            ]}
            value={chartMode}
            onChange={(m) => (chartMode = m)}
          />
        </div>
      </div>

      <EChart option={chartOption} height="330px" />
    </div>

    <!-- Interactive Assumptions Editor (4-Tab Layout) -->
    <div class="space-y-5 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div class="flex flex-wrap items-center gap-2">
            <h3 class="text-sm font-semibold text-white">Plan Inputs &amp; Assumptions</h3>
            {#if isDirty}
              <span class="inline-flex items-center gap-1 rounded-full bg-amber-500/15 px-2 py-0.5 text-[10px] font-semibold text-amber-300">
                <span class="h-1.5 w-1.5 rounded-full bg-amber-400"></span>
                Unsaved changes
              </span>
            {:else if savedFlag}
              <span class="rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10px] font-medium text-emerald-300">
                Saved
              </span>
            {/if}
          </div>
          <div class="mt-1.5 flex flex-wrap items-center gap-2 text-[11px] text-slate-400 tabular-nums">
            <span class="rounded-full bg-slate-950/80 px-2.5 py-0.5 text-slate-200">
              {yearsToRetire} yrs to retire
            </span>
            <span class="rounded-full bg-slate-950/80 px-2.5 py-0.5 text-emerald-300">
              {formatCompactDollars(totalPlannedAnnualContribCents / 100)}/yr saved ({savingsRatePct}%)
            </span>
            {#if plan.effective_current_age > 0}
              <span class="rounded-full bg-slate-950/80 px-2.5 py-0.5 text-slate-300">
                Age {plan.effective_current_age} · FRA {plan.full_retirement_age_label}
              </span>
            {/if}
            {#if snapshot.active_history_months > 0}
              <span class="text-slate-500">
                Live ({snapshot.active_history_months}m): {formatCompactDollars(snapshot.annualized_income_cents / 100)} in · {formatCompactDollars(snapshot.annualized_expense_cents / 100)} out
              </span>
            {/if}
          </div>
        </div>

        <SegmentedControl
          size="sm"
          variant="slate"
          stretchMobile={true}
          ariaLabel="Retirement editor sections"
          options={[
            { value: 'core', label: 'Core Plan', shortLabel: 'Core' },
            { value: 'savings', label: `Savings (${formatCompactDollars(totalPlannedAnnualContribCents / 100)})`, shortLabel: 'Savings' },
            { value: 'family', label: familyItemCount > 0 ? `Family (${familyItemCount})` : 'Family & Loans', shortLabel: 'Family' },
            { value: 'advanced', label: 'Tax & Market', shortLabel: 'Tax' }
          ]}
          value={editorTab}
          onChange={(t) => (editorTab = t)}
        />
      </div>

      {#if editorTab === 'core'}
        <div class="space-y-4">
          <!-- Timeline & Household Basics -->
          <div class="rounded-xl border border-slate-800 bg-slate-950/50 p-4 space-y-3">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="text-[11px] font-semibold uppercase tracking-wide text-slate-400">Timeline &amp; Filing</div>
              {#if taxProfileData}
                <button
                  type="button"
                  onclick={() => (taxModalOpen = true)}
                  class="text-[11px] font-medium text-sky-400 hover:text-sky-300 hover:underline"
                >
                  {taxProfileData.resolved.state_configured
                    ? `State: ${taxProfileData.resolved.state_code} (${taxProfileData.resolved.effective_state_rate_pct.toFixed(1)}%) · Edit`
                    : 'Set US State'}
                </button>
              {/if}
            </div>
            <div class="grid grid-cols-2 items-end gap-3 sm:grid-cols-4">
              <div class="min-w-0">
                <label for="ret-dob" class="mb-1 block text-xs text-slate-400">Birthday</label>
                <input id="ret-dob" type="date" bind:value={fBirthDate} oninput={scheduleEvaluate} class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white" />
              </div>
              {#if !trimInput(fBirthDate)}
                <div>
                  <label for="ret-cur-age" class="mb-1 block text-xs text-slate-400">Current Age</label>
                  <input id="ret-cur-age" type="number" min="18" max="90" bind:value={fCurrentAge} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white tabular-nums" />
                </div>
              {/if}
              <div>
                <label for="ret-life-age" class="mb-1 block text-xs text-slate-400">Life Expectancy</label>
                <input id="ret-life-age" type="number" min="40" max="110" bind:value={fLifeAge} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white tabular-nums" />
              </div>
              <div>
                <label for="ret-filing" class="mb-1 block text-xs text-slate-400">Filing Status</label>
                <select id="ret-filing" bind:value={fFilingStatus} onchange={() => { if (fFilingStatus === 'mfj' && !fHasPartner) fHasPartner = true; scheduleEvaluate(); }} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white">
                  <option value="single">Single</option>
                  <option value="mfj">Married Joint</option>
                  <option value="hoh">Head of Household</option>
                  <option value="mfs">Married Separate</option>
                </select>
              </div>
            </div>

            <!-- Interactive Retirement Age Slider -->
            <div class="rounded-lg border border-slate-800/80 bg-slate-900/60 p-3">
              <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
                <label for="ret-age" class="text-xs font-medium text-slate-200">
                  Target Retirement Age
                </label>
                <div class="flex items-center gap-2">
                  <span class="text-[11px] text-slate-400 tabular-nums">
                    {yearsToRetire === 0 ? 'Now' : `in ${yearsToRetire} yr${yearsToRetire === 1 ? '' : 's'}`}
                  </span>
                  <input
                    id="ret-age"
                    type="number"
                    min="18"
                    max="95"
                    bind:value={fRetireAge}
                    oninput={scheduleEvaluate}
                    class="w-16 rounded-lg border border-slate-700 bg-slate-950 px-2 py-1 text-center text-sm font-semibold text-emerald-300 tabular-nums"
                  />
                </div>
              </div>
              <input
                id="ret-age-slider"
                type="range"
                aria-label="Target retirement age slider"
                min={effectiveAgeNum}
                max={Math.max(75, retireAgeNum)}
                step="1"
                value={retireAgeNum}
                oninput={(e) => {
                  fRetireAge = (e.currentTarget as HTMLInputElement).value;
                  scheduleEvaluate();
                }}
                class="h-2 w-full cursor-pointer appearance-none rounded-lg bg-slate-800 accent-emerald-500"
              />
              <div class="mt-1 flex justify-between text-[10px] text-slate-500 tabular-nums">
                <span>Age {effectiveAgeNum}</span>
                <span>59½</span>
                <span>65</span>
                <span>{Math.max(75, retireAgeNum)}</span>
              </div>
            </div>
          </div>

          <!-- Income, Spending & Social Security -->
          <div class="rounded-xl border border-slate-800 bg-slate-950/50 p-4 space-y-3">
            <div class="text-[11px] font-semibold uppercase tracking-wide text-slate-400">Income, Spending &amp; Social Security</div>
            <div class="grid grid-cols-2 items-end gap-3 sm:grid-cols-3 lg:grid-cols-5">
              <div>
                <label for="ret-income" class="mb-1 block text-xs text-slate-400">Annual Gross Income</label>
                <MoneyInput id="ret-income" prefix="$" allowCents={false} bind:value={fGrossIncome} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white" />
              </div>
              <div>
                <label for="ret-spend" class="mb-1 flex items-center justify-between gap-1 text-xs text-slate-400">
                  <span>Retire Spend / yr</span>
                  {#if spendPctOfGross > 0}
                    <span class="text-[10px] text-slate-500 tabular-nums">{spendPctOfGross}% gross</span>
                  {/if}
                </label>
                <MoneyInput id="ret-spend" prefix="$" allowCents={false} bind:value={fRetireSpend} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white" />
              </div>
              <div>
                <label for="ret-swr" class="mb-1 block text-xs text-slate-400">Safe Withdrawal (%)</label>
                <input id="ret-swr" type="number" min="1" max="15" step="0.25" bind:value={fSWR} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white tabular-nums" />
              </div>
              <div>
                <label for="ret-ss-mo" class="mb-1 flex items-center justify-between gap-1 text-xs text-slate-400">
                  <span>Social Security / mo</span>
                  {#if plan.estimated_ss_monthly_cents > 0}
                    <button
                      type="button"
                      onclick={() => {
                        fSSMonthly = centsToMoneyInput(plan!.estimated_ss_monthly_cents, { allowCents: false });
                        scheduleEvaluate();
                      }}
                      class="rounded bg-sky-500/15 px-1.5 py-0.5 text-[10px] font-medium text-sky-300 hover:bg-sky-500/25 tabular-nums"
                      title="Apply rough 2026 SSA bend-point estimate"
                    >
                      Est {formatCompactDollars(plan.estimated_ss_monthly_cents / 100)}
                    </button>
                  {/if}
                </label>
                <MoneyInput id="ret-ss-mo" prefix="$" allowCents={false} bind:value={fSSMonthly} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white" />
              </div>
              <div>
                <label for="ret-ss-age" class="mb-1 block text-xs text-slate-400">SS Claim Age</label>
                <input id="ret-ss-age" type="number" min="62" max="70" bind:value={fSSAge} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white tabular-nums" />
              </div>
            </div>
            {#if plan.children_summary && plan.children_summary.current_annual_cost_real_cents > 0}
              <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-800/80 bg-slate-900/50 px-3 py-2 text-[11px] text-slate-400">
                <span>Current child cost estimate: <strong class="text-slate-200 tabular-nums">{formatCompactDollars(plan.children_summary.current_annual_cost_real_cents / 100)}/yr</strong></span>
                <button
                  type="button"
                  onclick={() => {
                    const next = Math.max(0, cents(fRetireSpend) - plan!.children_summary!.current_annual_cost_real_cents);
                    fRetireSpend = centsToMoneyInput(next, { allowCents: false });
                    ui.toast.info('Subtracted current child cost from base retirement spend');
                    scheduleEvaluate();
                  }}
                  class="rounded-full border border-emerald-500/40 bg-emerald-500/10 px-2.5 py-0.5 text-[10px] font-medium text-emerald-300 hover:bg-emerald-500/20"
                >
                  Exclude child cost from base retire spend
                </button>
              </div>
            {/if}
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
        </div>
      {/if}

      {#if editorTab === 'savings'}
        <div class="space-y-4">
          <div class="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-emerald-500/25 bg-emerald-500/[0.05] px-4 py-3 text-xs">
            <div class="text-slate-300">
              Total Planned Annual Savings
              <span class="ml-2 font-semibold text-emerald-300 tabular-nums">{formatMoney(totalPlannedAnnualContribCents)}/yr</span>
              <span class="ml-1.5 text-slate-400 tabular-nums">({formatMoney(Math.round(totalPlannedAnnualContribCents / 12))}/mo)</span>
            </div>
            <span class="rounded-full bg-slate-900 px-2.5 py-0.5 text-[11px] font-medium text-emerald-300 tabular-nums">
              {savingsRatePct}% of gross income
            </span>
          </div>

          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
            <!-- Pre-Tax 401k / IRA -->
            <div class="rounded-xl border border-slate-800 bg-slate-950/60 p-3.5 space-y-2">
              <div class="flex items-center justify-between gap-2">
                <label for="ret-pretax" class="text-xs font-medium text-slate-200">Pre-Tax 401k / IRA</label>
                <button
                  type="button"
                  onclick={() => {
                    fPreTax = centsToMoneyInput(preTaxCap.limitCents, { allowCents: false });
                    scheduleEvaluate();
                  }}
                  class="rounded bg-emerald-500/15 px-1.5 py-0.5 text-[10px] font-semibold text-emerald-300 hover:bg-emerald-500/25 tabular-nums"
                >
                  Max {formatCompactDollars(preTaxCap.limitCents / 100)}
                </button>
              </div>
              <MoneyInput id="ret-pretax" prefix="$" allowCents={false} bind:value={fPreTax} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white" />
              <div class="h-1.5 w-full overflow-hidden rounded-full bg-slate-800">
                <div class="h-full rounded-full bg-indigo-400 transition-all" style="width: {preTaxCap.pct}%"></div>
              </div>
              <div class="flex justify-between text-[10px] text-slate-500 tabular-nums">
                <span>{preTaxCap.pct}% of 2026 limit</span>
                <span>{formatCompactDollars(preTaxCap.limitCents / 100)} cap</span>
              </div>
            </div>

            <!-- Roth IRA / 401k -->
            <div class="rounded-xl border border-slate-800 bg-slate-950/60 p-3.5 space-y-2">
              <div class="flex items-center justify-between gap-2">
                <label for="ret-roth" class="text-xs font-medium text-slate-200">Roth IRA / 401k</label>
                <button
                  type="button"
                  onclick={() => {
                    fRoth = centsToMoneyInput(rothCap.limitCents, { allowCents: false });
                    scheduleEvaluate();
                  }}
                  class="rounded bg-emerald-500/15 px-1.5 py-0.5 text-[10px] font-semibold text-emerald-300 hover:bg-emerald-500/25 tabular-nums"
                >
                  Max {formatCompactDollars(rothCap.limitCents / 100)}
                </button>
              </div>
              <MoneyInput id="ret-roth" prefix="$" allowCents={false} bind:value={fRoth} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white" />
              <div class="h-1.5 w-full overflow-hidden rounded-full bg-slate-800">
                <div class="h-full rounded-full bg-emerald-400 transition-all" style="width: {rothCap.pct}%"></div>
              </div>
              <div class="flex justify-between text-[10px] text-slate-500 tabular-nums">
                <span>{rothCap.pct}% of IRA limit</span>
                <span>{formatCompactDollars(rothCap.limitCents / 100)} cap</span>
              </div>
            </div>

            <!-- HSA Contribution -->
            <div class="rounded-xl border border-slate-800 bg-slate-950/60 p-3.5 space-y-2">
              <div class="flex items-center justify-between gap-2">
                <label for="ret-hsa" class="text-xs font-medium text-slate-200">HSA Contribution</label>
                <button
                  type="button"
                  onclick={() => {
                    fHSAEligible = true;
                    fHSA = centsToMoneyInput(hsaCap.limitCents, { allowCents: false });
                    scheduleEvaluate();
                  }}
                  class="rounded bg-emerald-500/15 px-1.5 py-0.5 text-[10px] font-semibold text-emerald-300 hover:bg-emerald-500/25 tabular-nums"
                >
                  Max {formatCompactDollars(hsaCap.limitCents / 100)}
                </button>
              </div>
              <MoneyInput id="ret-hsa" prefix="$" allowCents={false} bind:value={fHSA} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white" />
              <div class="h-1.5 w-full overflow-hidden rounded-full bg-slate-800">
                <div class="h-full rounded-full bg-sky-400 transition-all" style="width: {hsaCap.pct}%"></div>
              </div>
              <div class="flex justify-between text-[10px] text-slate-500 tabular-nums">
                <span>{hsaCap.pct}% of 2026 limit</span>
                <span>{formatCompactDollars(hsaCap.limitCents / 100)} cap</span>
              </div>
            </div>

            <!-- Employer Match -->
            <div class="rounded-xl border border-slate-800 bg-slate-950/60 p-3.5 space-y-2">
              <label for="ret-match" class="block text-xs font-medium text-slate-200">Employer Match</label>
              <MoneyInput id="ret-match" prefix="$" allowCents={false} bind:value={fMatch} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white" />
              <p class="text-[10px] text-slate-500">Annual free match deposited into pre-tax or Roth 401k.</p>
            </div>

            <!-- Taxable Brokerage -->
            <div class="rounded-xl border border-slate-800 bg-slate-950/60 p-3.5 space-y-2">
              <label for="ret-taxable" class="block text-xs font-medium text-slate-200">Taxable Brokerage</label>
              <MoneyInput id="ret-taxable" prefix="$" allowCents={false} bind:value={fTaxable} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white" />
              <p class="text-[10px] text-slate-500">Liquid bridge funds usable before age 59½ without penalty.</p>
            </div>

            <!-- Plan Eligibility Options -->
            <div class="rounded-xl border border-slate-800 bg-slate-950/60 p-3.5 space-y-2.5 text-xs text-slate-300">
              <div class="text-[11px] font-semibold uppercase tracking-wide text-slate-400">Account Eligibility</div>
              <label class="inline-flex items-center gap-2">
                <input type="checkbox" bind:checked={fHSAEligible} onchange={scheduleEvaluate} class="rounded border-slate-600 bg-slate-900 accent-emerald-500" />
                HSA eligible (HDHP)
              </label>
              <div>
                <label for="ret-hsa-cov" class="mb-1 block text-[10px] text-slate-400">HSA Plan Type</label>
                <select id="ret-hsa-cov" bind:value={fHSACoverage} onchange={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white">
                  <option value="self">Self ($4,400)</option>
                  <option value="family">Family ($8,750)</option>
                </select>
              </div>
              <label class="inline-flex items-center gap-2">
                <input type="checkbox" bind:checked={fMegaBackdoor} onchange={scheduleEvaluate} class="rounded border-slate-600 bg-slate-900 accent-emerald-500" />
                Mega Backdoor Roth plan
              </label>
            </div>
          </div>
        </div>
      {/if}

      {#if editorTab === 'family'}
        <div class="space-y-4">
          <!-- Partner / Spouse -->
          <div class="space-y-2.5 rounded-xl border border-slate-800 bg-slate-950/60 p-4">
            <label class="inline-flex items-center gap-2 text-xs font-semibold text-white">
              <input type="checkbox" bind:checked={fHasPartner} onchange={scheduleEvaluate} class="rounded border-slate-600 bg-slate-900 accent-emerald-500" />
              <Users class="h-3.5 w-3.5 text-sky-400" />
              Include Partner / Spouse (doubles MFJ 401k &amp; IRA caps)
            </label>
            {#if fHasPartner}
              <div class="grid grid-cols-2 items-end gap-3 pt-1 sm:grid-cols-3 lg:grid-cols-5">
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
                    <span>Partner SS / mo</span>
                    {#if plan.partner_estimated_ss_monthly_cents > 0}
                      <button
                        type="button"
                        onclick={() => {
                          fPartnerSSMonthly = centsToMoneyInput(plan!.partner_estimated_ss_monthly_cents, { allowCents: false });
                          scheduleEvaluate();
                        }}
                        class="rounded bg-sky-500/15 px-1 py-0.5 text-[9px] text-sky-300"
                      >
                        Est
                      </button>
                    {/if}
                  </label>
                  <MoneyInput id="ret-partner-ss" prefix="$" allowCents={false} bind:value={fPartnerSSMonthly} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white" />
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
          <div class="space-y-3 rounded-xl border border-slate-800 bg-slate-950/60 p-4">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="flex items-center gap-1.5 text-xs font-semibold text-white">
                <HeartPulse class="h-3.5 w-3.5 text-rose-400" />
                Pre-Medicare Healthcare Bridge
                {#if hcSummary?.location_label}
                  <span class="rounded-full bg-slate-800 px-2 py-0.5 text-[10px] font-normal text-slate-300">{hcSummary.location_label}</span>
                {/if}
              </div>
              <SegmentedControl
                size="xs"
                ariaLabel="Pre-Medicare healthcare mode"
                options={[
                  { value: 'auto', label: 'Auto (Market)' },
                  { value: 'manual', label: 'Manual' }
                ]}
                value={fHCMode}
                onChange={(v) => {
                  fHCMode = v === 'auto' ? 'auto' : 'manual';
                  scheduleEvaluate();
                }}
              />
            </div>

            <!-- ZIP Lookup Row -->
            <div class="flex flex-col gap-2 sm:flex-row sm:items-end">
              <div class="w-full sm:w-40">
                <label for="ret-hc-zip" class="mb-1 block text-[11px] text-slate-400">ZIP Code (optional)</label>
                <input
                  id="ret-hc-zip"
                  type="text"
                  inputmode="numeric"
                  maxlength="5"
                  placeholder="e.g. 27360"
                  bind:value={fHCZip}
                  oninput={scheduleEvaluate}
                  class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums"
                />
              </div>
              <button
                type="button"
                onclick={handleFetchHealthcareQuote}
                disabled={hcQuoteBusy || !/^\d{5}$/.test(trimInput(fHCZip))}
                class="rounded-lg border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs font-medium text-slate-200 hover:bg-slate-800 disabled:opacity-50"
              >
                {hcQuoteBusy ? 'Fetching…' : 'Fetch Live Quote'}
              </button>
              {#if !snapshot?.cms_marketplace_active}
                <p class="text-[10px] text-slate-500">
                  Add a free CMS API key in Settings (Owner) for live county rates; using 2026 state benchmarks.
                </p>
              {/if}
            </div>
            {#if hcQuoteMsg}
              <p class="text-[11px] text-emerald-300">{hcQuoteMsg}</p>
            {/if}
            {#if hcQuoteErr}
              <p class="text-[11px] text-rose-300">{hcQuoteErr}</p>
            {/if}

            {#if fHCMode === 'auto'}
              <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
                <div>
                  <label for="ret-hc-metal" class="mb-1 block text-[11px] text-slate-400">ACA Metal Tier</label>
                  <select id="ret-hc-metal" bind:value={fHCMetal} onchange={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white">
                    <option value="bronze">Bronze (~0.78× Silver)</option>
                    <option value="silver">Silver (Benchmark SLCSP)</option>
                    <option value="gold">Gold (~1.15× Silver)</option>
                  </select>
                </div>
                <div>
                  <label for="ret-hc-infl" class="mb-1 block text-[11px] text-slate-400">Excess Med Inflation (%)</label>
                  <input id="ret-hc-infl" type="number" step="0.1" min="0" max="8" bind:value={fHCExcessInfl} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
                </div>
                <div>
                  <label for="ret-hc-oop" class="mb-1 block text-[11px] text-slate-400">OOP Buffer / yr (Auto)</label>
                  <MoneyInput id="ret-hc-oop" prefix="$" allowCents={false} placeholder="Tier default" disabled={!fHCIncludeOOP} bind:value={fHCOOPAnnual} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white disabled:opacity-40" />
                </div>
                <div class="flex flex-col justify-end gap-1.5 pb-1">
                  <label class="inline-flex items-center gap-2 text-[11px] text-slate-300">
                    <input type="checkbox" bind:checked={fHCIncludeOOP} onchange={scheduleEvaluate} class="rounded border-slate-600 bg-slate-900 accent-emerald-500" />
                    Include OOP buffer
                  </label>
                  {#if fHasPartner && fPartnerWorking}
                    <label class="inline-flex items-center gap-2 text-[11px] text-slate-300">
                      <input type="checkbox" bind:checked={fHCEmployerPartner} onchange={scheduleEvaluate} class="rounded border-slate-600 bg-slate-900 accent-emerald-500" />
                      Partner employer plan until retired
                    </label>
                  {/if}
                </div>
              </div>
              {#if hcSummary?.applicable}
                <div class="grid grid-cols-2 gap-2 text-[11px] tabular-nums sm:grid-cols-4">
                  <div class="rounded-lg border border-slate-800 bg-slate-900/70 p-2">
                    <div class="text-[10px] text-slate-400">Start / mo (age {hcSummary.first_year_age})</div>
                    <div class="font-semibold text-white">{formatCompactDollars(hcSummary.first_year_total_monthly_real_cents / 100)}</div>
                    <div class="text-[10px] text-slate-500">
                      Prem {formatCompactDollars(hcSummary.first_year_monthly_premium_real_cents / 100)}{hcSummary.first_year_monthly_oop_real_cents > 0 ? ` + OOP ${formatCompactDollars(hcSummary.first_year_monthly_oop_real_cents / 100)}` : ''}
                    </div>
                  </div>
                  <div class="rounded-lg border border-slate-800 bg-slate-900/70 p-2">
                    <div class="text-[10px] text-slate-400">Peak / mo</div>
                    <div class="font-semibold text-white">{formatCompactDollars(hcSummary.peak_monthly_real_cents / 100)}</div>
                    <div class="text-[10px] text-slate-500">3:1 age curve + med infl</div>
                  </div>
                  <div class="rounded-lg border border-slate-800 bg-slate-900/70 p-2">
                    <div class="text-[10px] text-slate-400">Total Pre-65 Bridge</div>
                    <div class="font-semibold text-white">{formatCompactDollars(hcSummary.total_bridge_cost_real_cents / 100)}</div>
                    <div class="text-[10px] text-slate-500">{hcSummary.bridge_years} yr{hcSummary.bridge_years === 1 ? '' : 's'}</div>
                  </div>
                  <div class="rounded-lg border border-slate-800 bg-slate-900/70 p-2">
                    <div class="text-[10px] text-slate-400">Covered Household</div>
                    <div class="font-semibold text-white">{hcSummary.first_year_household_size} {hcSummary.first_year_household_size === 1 ? 'person' : 'people'}</div>
                    <div class="text-[10px] text-slate-500">{hcSummary.metal_tier.toUpperCase()} tier</div>
                  </div>
                </div>
              {:else}
                <p class="text-[11px] text-slate-500">No pre-Medicare ACA gap (Medicare eligible at 65+ or covered by partner's employer).</p>
              {/if}
            {:else}
              <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                <div>
                  <label for="ret-hc-mo" class="mb-1 flex items-center justify-between gap-2 text-xs font-semibold text-white">
                    <span>Manual Monthly Cost</span>
                    {#if hcSummary?.applicable && hcSummary.first_year_total_monthly_real_cents > 0}
                      <button
                        type="button"
                        onclick={() => {
                          fPreMedHealthcare = centsToMoneyInput(hcSummary!.first_year_total_monthly_real_cents, { allowCents: false });
                          scheduleEvaluate();
                        }}
                        class="rounded bg-emerald-500/15 px-1.5 py-0.5 text-[10px] font-medium text-emerald-300 hover:bg-emerald-500/25 tabular-nums"
                      >
                        Est {formatCompactDollars(hcSummary.first_year_total_monthly_real_cents / 100)}/mo
                      </button>
                    {/if}
                  </label>
                  <MoneyInput id="ret-hc-mo" prefix="$" allowCents={false} placeholder="e.g. 1,200" bind:value={fPreMedHealthcare} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white" />
                  <p class="mt-1 text-[10px] text-slate-500">
                    {#if pre65Years > 0}
                      Applies for {pre65Years} yr{pre65Years === 1 ? '' : 's'} (age {retireAgeNum} → 65) before Medicare.
                    {:else}
                      Retiring at 65+ (Medicare eligible).
                    {/if}
                  </p>
                </div>
              </div>
            {/if}

            {#if hcSummary?.applicable}
              <div class="rounded-lg border p-2.5 text-[11px] {hcSummary.over_fpl_cliff ? 'border-amber-500/40 bg-amber-500/10' : 'border-slate-800 bg-slate-900/60'}">
                <div class="flex flex-wrap items-center justify-between gap-2 tabular-nums">
                  <span class="font-semibold {hcSummary.over_fpl_cliff ? 'text-amber-200' : 'text-slate-200'}">
                    2026 ACA Subsidy &amp; 400% FPL Check ({hcSummary.estimated_fpl_pct.toFixed(0)}% FPL)
                  </span>
                  <span class="text-slate-300">
                    MAGI {formatCompactDollars(hcSummary.projected_pre65_magi_real_cents / 100)} vs 400% cliff {formatCompactDollars(hcSummary.fpl_400_threshold_real_cents / 100)}
                  </span>
                </div>
                <div class="mt-1 flex flex-wrap gap-x-4 gap-y-0.5 text-[11px] tabular-nums text-slate-300">
                  <span>Sticker: <strong>{formatCompactDollars(hcSummary.first_year_total_monthly_real_cents / 100)}/mo</strong></span>
                  <span>Est. APTC: <strong class="text-emerald-300">{formatCompactDollars(hcSummary.estimated_monthly_aptc_real_cents / 100)}/mo</strong></span>
                  <span>Est. Net: <strong>{formatCompactDollars(hcSummary.estimated_net_monthly_after_aptc_real_cents / 100)}/mo</strong></span>
                </div>
                {#if hcSummary.guidance && hcSummary.guidance.length > 0}
                  <ul class="mt-1.5 list-disc space-y-0.5 pl-4 text-[10px] leading-relaxed text-slate-300">
                    {#each hcSummary.guidance as tip}
                      <li>{tip}</li>
                    {/each}
                  </ul>
                {/if}
              </div>
            {/if}
          </div>

          <!-- Children & College Estimator -->
          <div class="space-y-2.5 rounded-xl border border-slate-800 bg-slate-950/60 p-4">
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
                      <MoneyInput allowCents={false} prefix="$" placeholder="Age-tiered" ariaLabel="Child {child.name} annual living expense override" bind:value={child.expense_override} oninput={scheduleEvaluate} class="w-full rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-white" />
                    </label>
                    <label class="inline-flex items-center gap-1.5 pb-1.5 text-[11px] text-slate-300">
                      <input type="checkbox" bind:checked={child.include_college} onchange={scheduleEvaluate} class="rounded border-slate-600 bg-slate-950 accent-emerald-500" />
                      College (18–21)
                    </label>
                    <label class="block text-[10px] text-slate-400">
                      <span class="mb-1 block">College $/yr</span>
                      <MoneyInput allowCents={false} prefix="$" placeholder="28,000" ariaLabel="Child {child.name} annual college cost" disabled={!child.include_college} bind:value={child.college_cost} oninput={scheduleEvaluate} class="w-full rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-white disabled:opacity-40" />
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
          <div class="space-y-2 rounded-xl border border-slate-800 bg-slate-950/60 p-4">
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
                      <span class="mb-1 block">Amount (+/−)</span>
                      <MoneyInput allowCents={false} allowNegative={true} prefix="$" ariaLabel="Milestone {ms.label} dollar amount" bind:value={ms.amount} oninput={scheduleEvaluate} class="w-full rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-white" />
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

          <!-- Tracked Mortgages & Loans -->
          <div id="ret-mortgages-section" class="scroll-mt-4 space-y-2.5 rounded-xl border border-slate-800 bg-slate-950/60 p-4">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="flex items-center gap-1.5 text-xs font-semibold text-white">
                <Home class="h-3.5 w-3.5 text-indigo-400" />
                Tracked Mortgages &amp; Loans
              </div>
              <span class="text-[11px] text-slate-500">Terms synced from Accounts &amp; Mortgage Evaluator</span>
            </div>
            {#if (snapshot.mortgages?.length ?? 0) > 0}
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
            {:else}
              <p class="text-[11px] text-slate-500">No mortgages or loan accounts tracked yet.</p>
            {/if}
            <div class="flex flex-wrap gap-x-5 gap-y-2 border-t border-slate-800 pt-2.5 text-xs text-slate-300">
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
          </div>
        </div>
      {/if}

      {#if editorTab === 'advanced'}
        <div class="space-y-4 rounded-xl border border-slate-800 bg-slate-950/60 p-4">
          <div class="grid grid-cols-2 items-end gap-3 sm:grid-cols-3 lg:grid-cols-4">
            <div>
              <label for="ret-state-tax" class="mb-1 flex items-center justify-between gap-1 text-[11px] text-slate-400">
                <span>Working State Tax (%)</span>
                {#if taxProfileData}
                  <button type="button" onclick={() => (taxModalOpen = true)} class="text-[10px] text-sky-400 hover:underline">Profile</button>
                {/if}
              </label>
              <input id="ret-state-tax" type="number" min="0" max="20" step="0.25" bind:value={fStateTax} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
            </div>
            <div>
              <label for="ret-ret-state-tax" class="mb-1 block text-[11px] text-slate-400">Retire State Tax (%)</label>
              <input id="ret-ret-state-tax" type="number" min="0" max="20" step="0.25" placeholder="Same" bind:value={fRetStateTax} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
            </div>
            <div>
              <label for="ret-eff-tax" class="mb-1 block text-[11px] text-slate-400">Retire Eff. Tax (%)</label>
              <input id="ret-eff-tax" type="number" min="0" max="50" step="0.5" placeholder="Auto" bind:value={fRetEffTax} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
            </div>
            <div>
              <label for="ret-ss-haircut" class="mb-1 block text-[11px] text-slate-400">SS Haircut (%)</label>
              <input id="ret-ss-haircut" type="number" min="0" max="100" step="5" bind:value={fSSHaircut} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white tabular-nums" />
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
              <label for="ret-other-inc" class="mb-1 block text-[11px] text-slate-400">Other Income / mo</label>
              <MoneyInput id="ret-other-inc" prefix="$" allowCents={false} bind:value={fOtherIncMonthly} oninput={scheduleEvaluate} class="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white" />
            </div>
          </div>

          <div class="flex flex-wrap gap-x-5 gap-y-2 border-t border-slate-800 pt-3 text-xs text-slate-300">
            <label class="inline-flex items-center gap-2">
              <input type="checkbox" bind:checked={fUseBlended} onchange={scheduleEvaluate} class="rounded border-slate-600 bg-slate-900 accent-emerald-500" />
              Use holdings-weighted return
            </label>
            <label class="inline-flex items-center gap-2">
              <input type="checkbox" bind:checked={fEnableGlide} onchange={scheduleEvaluate} class="rounded border-slate-600 bg-slate-900 accent-emerald-500" />
              Retirement glide path
            </label>
            <label class="inline-flex items-center gap-2">
              <input type="checkbox" bind:checked={fIncludeCash} onchange={scheduleEvaluate} class="rounded border-slate-600 bg-slate-900 accent-emerald-500" />
              Include cash accounts in portfolio
            </label>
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
    <RetirementAdvancedCards {plan} buildCurrentProfile={buildProfile} />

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

{#if isDirty && plan}
  <div class="fixed right-3 left-3 bottom-[calc(1rem+env(safe-area-inset-bottom,0px))] z-40 flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-emerald-500/40 bg-slate-900/95 px-4 py-3 shadow-2xl backdrop-blur-md md:right-6 md:left-64">
    <div class="flex min-w-0 flex-wrap items-center gap-x-4 gap-y-1 text-xs">
      <span class="inline-flex items-center gap-1.5 font-semibold text-amber-300">
        <span class="h-2 w-2 rounded-full bg-amber-400"></span>
        Unsaved changes
      </span>
      <span class="text-slate-300 tabular-nums">
        Success <strong class={successColorClass}>{plan.monte_carlo.success_rate_pct.toFixed(1)}%</strong>
      </span>
      <span class="text-slate-300 tabular-nums">
        Median @{fRetireAge} <strong class="text-white">{formatCompactDollars(projectedRetireDisplayCents / 100)}</strong>
      </span>
    </div>
    <div class="flex shrink-0 items-center gap-2">
      <button
        type="button"
        onclick={handleDiscard}
        disabled={saveBusy}
        class="rounded-lg border border-slate-700 px-3 py-1.5 text-xs font-medium text-slate-300 hover:bg-slate-800 disabled:opacity-60"
      >
        Discard
      </button>
      <button
        type="button"
        onclick={handleSave}
        disabled={saveBusy || !initialized}
        class="inline-flex items-center gap-1.5 rounded-lg bg-emerald-500 px-3.5 py-1.5 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-60"
      >
        <Save class="h-3.5 w-3.5" />
        {saveBusy ? 'Saving...' : 'Save Plan'}
      </button>
    </div>
  </div>
{/if}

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
