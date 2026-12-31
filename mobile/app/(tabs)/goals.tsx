import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  ActivityIndicator,
  Alert,
  KeyboardAvoidingView,
  Modal,
  Platform,
  Pressable,
  RefreshControl,
  ScrollView,
  StyleSheet,
  Switch,
  Text,
  TextInput,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import {
  CheckCircle2,
  Compass,
  Plus,
  ShieldCheck,
  SlidersHorizontal,
  Sparkles,
  Target,
  Trash2,
  Users,
  X,
} from 'lucide-react-native';
import {
  dollarsToCents,
  formatCompactDollars,
  formatMoney,
} from '@cashcache/core';
import type {
  Account,
  Goal,
  RetirementPlanResponse,
  RetirementProfile,
} from '@cashcache/core';
import { DualLineChart } from '@/components/DualLineChart';
import { MoneyTextInput } from '@/components/MoneyTextInput';
import { useAuth } from '@/context/AuthContext';
import { radius, spacing, tabularNums, typography } from '@/theme';

type SubTab = 'goals' | 'retirement';
type ScaleMode = 'linear' | 'log';
type DollarMode = 'real' | 'nominal';

const FILING_STATUSES: RetirementProfile['filing_status'][] = ['single', 'mfj', 'hoh', 'mfs'];

function formatFilingLabel(s: RetirementProfile['filing_status']): string {
  switch (s) {
    case 'single':
      return 'Single';
    case 'mfj':
      return 'MFJ';
    case 'hoh':
      return 'HoH';
    case 'mfs':
      return 'MFS';
  }
}

function centsToInput(c: number): string {
  return (c / 100).toFixed(0);
}

export default function GoalsScreen() {
  const { api, colors, privacyMask } = useAuth();
  const insets = useSafeAreaInsets();

  const [subTab, setSubTab] = useState<SubTab>('goals');

  // Goals state
  const [goals, setGoals] = useState<Goal[]>([]);
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [goalsLoading, setGoalsLoading] = useState(true);
  const [goalsRefreshing, setGoalsRefreshing] = useState(false);
  const [goalsError, setGoalsError] = useState<string | null>(null);

  // Goal modal state
  const [showGoalModal, setShowGoalModal] = useState(false);
  const [editGoal, setEditGoal] = useState<Goal | null>(null);
  const [gName, setGName] = useState('');
  const [gTarget, setGTarget] = useState('5000.00');
  const [gCurrent, setGCurrent] = useState('0.00');
  const [gDate, setGDate] = useState('');
  const [gAccountId, setGAccountId] = useState('');
  const [gNotes, setGNotes] = useState('');
  const [gSaving, setGSaving] = useState(false);
  const [gError, setGError] = useState<string | null>(null);

  // Retirement state
  const [retData, setRetData] = useState<RetirementPlanResponse | null>(null);
  const [retLoading, setRetLoading] = useState(false);
  const [retRefreshing, setRetRefreshing] = useState(false);
  const [retError, setRetError] = useState<string | null>(null);
  const [scaleMode, setScaleMode] = useState<ScaleMode>('linear');
  const [dollarMode, setDollarMode] = useState<DollarMode>('real');

  // Retirement profile modal state
  const [showProfileModal, setShowProfileModal] = useState(false);
  const [pBirthday, setPBirthday] = useState('');
  const [pRetAge, setPRetAge] = useState('65');
  const [pLifeExp, setPLifeExp] = useState('90');
  const [pFiling, setPFiling] = useState<RetirementProfile['filing_status']>('single');
  const [pGrossIncome, setPGrossIncome] = useState('0');
  const [pPretax, setPPretax] = useState('0');
  const [pRoth, setPRoth] = useState('0');
  const [pHsa, setPHsa] = useState('0');
  const [pTaxable, setPTaxable] = useState('0');
  const [pRetSpend, setPRetSpend] = useState('0');
  const [pHealthcare, setPHealthcare] = useState('0');
  const [pHCMode, setPHCMode] = useState<'manual' | 'auto'>('manual');
  const [pHCMetal, setPHCMetal] = useState<'bronze' | 'silver' | 'gold'>('silver');
  const [pHCZip, setPHCZip] = useState('');
  const [hcQuoteBusy, setHcQuoteBusy] = useState(false);
  const [hcQuoteMsg, setHcQuoteMsg] = useState<string | null>(null);
  const [pSSMonthly, setPSSMonthly] = useState('0');
  const [pSSStartAge, setPSSStartAge] = useState('67');
  const [pHasPartner, setPHasPartner] = useState(false);
  const [pPartnerAge, setPPartnerAge] = useState('35');
  const [pPartnerRetAge, setPPartnerRetAge] = useState('65');
  const [pGlidePath, setPGlidePath] = useState(true);
  const [pSaving, setPSaving] = useState(false);
  const [pError, setPError] = useState<string | null>(null);

  const loadGoals = useCallback(
    async (isRefresh = false) => {
      if (isRefresh) {
        api.invalidateApiCache();
        setGoalsRefreshing(true);
      } else {
        setGoalsLoading(true);
      }
      setGoalsError(null);
      try {
        const [gRes, aRes] = await Promise.all([api.listGoals(), api.listAccounts()]);
        setGoals(gRes.goals);
        setAccounts(aRes.accounts);
      } catch (e) {
        setGoalsError(e instanceof Error ? e.message : 'Unable to load goals.');
      } finally {
        setGoalsLoading(false);
        setGoalsRefreshing(false);
      }
    },
    [api]
  );

  const loadRetirement = useCallback(
    async (isRefresh = false) => {
      if (isRefresh) {
        api.invalidateApiCache();
        setRetRefreshing(true);
      } else {
        setRetLoading(true);
      }
      setRetError(null);
      try {
        const res = await api.getRetirementPlan();
        setRetData(res);
        setDollarMode(res.profile.display_dollars === 'nominal' ? 'nominal' : 'real');
      } catch (e) {
        setRetError(e instanceof Error ? e.message : 'Unable to load retirement plan.');
      } finally {
        setRetLoading(false);
        setRetRefreshing(false);
      }
    },
    [api]
  );

  useEffect(() => {
    void loadGoals(false);
  }, [loadGoals]);

  useEffect(() => {
    if (subTab === 'retirement' && !retData && !retLoading) {
      void loadRetirement(false);
    }
  }, [subTab, retData, retLoading, loadRetirement]);

  // Goal actions
  const openNewGoal = () => {
    setEditGoal(null);
    setGName('');
    setGTarget('5000.00');
    setGCurrent('0.00');
    setGDate('');
    setGAccountId('');
    setGNotes('');
    setGError(null);
    setShowGoalModal(true);
  };

  const openEditGoal = (g: Goal) => {
    setEditGoal(g);
    setGName(g.name);
    setGTarget((g.target_cents / 100).toFixed(2));
    setGCurrent((g.current_cents / 100).toFixed(2));
    setGDate(g.target_date ?? '');
    setGAccountId(g.account_id ?? '');
    setGNotes(g.notes ?? '');
    setGError(null);
    setShowGoalModal(true);
  };

  const handleSaveGoal = async () => {
    if (!gName.trim()) {
      setGError('Goal name is required.');
      return;
    }
    if (gDate.trim() && !/^\d{4}-\d{2}-\d{2}$/.test(gDate.trim())) {
      setGError('Target date must be YYYY-MM-DD.');
      return;
    }
    setGSaving(true);
    setGError(null);
    const body = {
      name: gName.trim(),
      target_cents: Math.max(0, dollarsToCents(gTarget)),
      current_cents: Math.max(0, dollarsToCents(gCurrent)),
      target_date: gDate.trim(),
      account_id: gAccountId,
      notes: gNotes.trim(),
    };
    try {
      if (editGoal) {
        await api.updateGoal(editGoal.id, body);
      } else {
        await api.createGoal(body);
      }
      setShowGoalModal(false);
      await loadGoals(true);
    } catch (e) {
      setGError(e instanceof Error ? e.message : 'Failed to save goal.');
    } finally {
      setGSaving(false);
    }
  };

  const confirmDeleteGoal = (g: Goal) => {
    Alert.alert('Delete Goal', `Delete "${g.name}"?`, [
      { text: 'Cancel', style: 'cancel' },
      {
        text: 'Delete',
        style: 'destructive',
        onPress: () => {
          void (async () => {
            try {
              await api.deleteGoal(g.id);
              setShowGoalModal(false);
              await loadGoals(true);
            } catch (e) {
              Alert.alert(
                'Delete Failed',
                e instanceof Error ? e.message : 'Unable to delete goal.'
              );
            }
          })();
        },
      },
    ]);
  };

  // Retirement Profile modal
  const openEditProfile = () => {
    if (!retData) return;
    const p = retData.profile;
    setPBirthday(p.birth_date ?? '');
    setPRetAge(String(p.retirement_age));
    setPLifeExp(String(p.life_expectancy_age));
    setPFiling(p.filing_status);
    setPGrossIncome(centsToInput(p.annual_gross_income_cents));
    setPPretax(centsToInput(p.annual_pretax_contrib_cents));
    setPRoth(centsToInput(p.annual_roth_contrib_cents));
    setPHsa(centsToInput(p.annual_hsa_contrib_cents));
    setPTaxable(centsToInput(p.annual_taxable_contrib_cents));
    setPRetSpend(centsToInput(p.annual_retirement_spend_cents));
    setPHealthcare(centsToInput(p.pre_medicare_healthcare_monthly_cents));
    setPHCMode(p.pre_medicare_healthcare_mode === 'auto' ? 'auto' : 'manual');
    setPHCMetal(
      p.pre_medicare_metal_tier === 'bronze' || p.pre_medicare_metal_tier === 'gold'
        ? p.pre_medicare_metal_tier
        : 'silver'
    );
    setPHCZip(p.pre_medicare_zip_code ?? '');
    setHcQuoteMsg(null);
    setPSSMonthly(centsToInput(p.social_security_monthly_cents));
    setPSSStartAge(String(p.social_security_start_age));
    setPHasPartner(p.has_partner);
    setPPartnerAge(String(p.partner_current_age || 35));
    setPPartnerRetAge(String(p.partner_retirement_age || 65));
    setPGlidePath(p.enable_glide_path);
    setPError(null);
    setShowProfileModal(true);
  };

  const handleFetchMobileHCQuote = async () => {
    const zip = pHCZip.trim();
    if (!/^\d{5}$/.test(zip)) {
      setHcQuoteMsg('Enter a 5-digit US ZIP code.');
      return;
    }
    setHcQuoteBusy(true);
    setHcQuoteMsg(null);
    try {
      const res = await api.lookupHealthcareQuote(zip, true);
      if (res.quote.source === 'cms_live') {
        setHcQuoteMsg(
          `${res.quote.county_name}, ${res.quote.state_code} (${res.quote.plan_year}): Age-40 Silver ${formatCompactDollars(res.quote.age40_silver_monthly_cents / 100)}/mo`
        );
      } else {
        setHcQuoteMsg(res.quote.note || `Using 2026 benchmark for ${res.quote.state_name || 'US'}.`);
      }
    } catch (e) {
      setHcQuoteMsg(e instanceof Error ? e.message : 'Unable to fetch quote.');
    } finally {
      setHcQuoteBusy(false);
    }
  };

  const handleSaveProfile = async () => {
    if (!retData) return;
    if (pBirthday.trim() && !/^\d{4}-\d{2}-\d{2}$/.test(pBirthday.trim())) {
      setPError('Birthday must be YYYY-MM-DD.');
      return;
    }
    if (pHCZip.trim() && !/^\d{5}$/.test(pHCZip.trim())) {
      setPError('ZIP code must be 5 digits.');
      return;
    }
    setPSaving(true);
    setPError(null);
    const updated: RetirementProfile = {
      ...retData.profile,
      birth_date: pBirthday.trim() || undefined,
      retirement_age: Math.max(30, parseInt(pRetAge, 10) || 65),
      life_expectancy_age: Math.max(60, parseInt(pLifeExp, 10) || 90),
      filing_status: pFiling,
      annual_gross_income_cents: Math.max(0, dollarsToCents(pGrossIncome)),
      annual_pretax_contrib_cents: Math.max(0, dollarsToCents(pPretax)),
      annual_roth_contrib_cents: Math.max(0, dollarsToCents(pRoth)),
      annual_hsa_contrib_cents: Math.max(0, dollarsToCents(pHsa)),
      annual_taxable_contrib_cents: Math.max(0, dollarsToCents(pTaxable)),
      annual_retirement_spend_cents: Math.max(0, dollarsToCents(pRetSpend)),
      pre_medicare_healthcare_monthly_cents: Math.max(0, dollarsToCents(pHealthcare)),
      pre_medicare_healthcare_mode: pHCMode,
      pre_medicare_metal_tier: pHCMetal,
      pre_medicare_zip_code: pHCZip.trim() || undefined,
      social_security_monthly_cents: Math.max(0, dollarsToCents(pSSMonthly)),
      social_security_start_age: Math.min(70, Math.max(62, parseInt(pSSStartAge, 10) || 67)),
      has_partner: pHasPartner,
      partner_current_age: Math.max(18, parseInt(pPartnerAge, 10) || 35),
      partner_retirement_age: Math.max(30, parseInt(pPartnerRetAge, 10) || 65),
      enable_glide_path: pGlidePath,
      display_dollars: dollarMode,
    };
    try {
      await api.saveRetirementProfile(updated);
      setShowProfileModal(false);
      await loadRetirement(true);
    } catch (e) {
      setPError(e instanceof Error ? e.message : 'Failed to save retirement profile.');
    } finally {
      setPSaving(false);
    }
  };

  // Retirement chart series
  const chartData = useMemo(() => {
    const years = retData?.plan.years ?? [];
    const scale = (nominalCents: number, deflator: number) =>
      dollarMode === 'real' && deflator > 0 ? nominalCents / deflator / 100 : nominalCents / 100;

    const labels = years.map((y) => `Age ${y.age}`);
    const p90 = years.map((y) => scale(y.mc_p90_cents, y.deflator));
    const p50 = years.map((y) => scale(y.mc_p50_cents, y.deflator));
    const p10 = years.map((y) => scale(y.mc_p10_cents, y.deflator));

    return {
      labels,
      series: [
        { label: 'P90 Optimistic', color: colors.info, dashed: true, values: p90 },
        { label: 'P50 Median', color: colors.primary, strokeWidth: 2.5, values: p50 },
        { label: 'P10 Conservative', color: colors.warning, dashed: true, values: p10 },
      ],
    };
  }, [retData, dollarMode, colors]);

  const formatChartDollar = useCallback(
    (v: number) => formatCompactDollars(v, { masked: privacyMask }),
    [privacyMask]
  );

  const plan = retData?.plan;
  const snapshot = retData?.snapshot;
  const tg = plan?.tax_guidance;

  const projectedAtRetireCents = plan
    ? dollarMode === 'real'
      ? plan.projected_at_retire_real_cents
      : plan.projected_at_retire_nominal_cents
    : 0;
  const requiredNestEggCents = plan
    ? dollarMode === 'real'
      ? plan.required_nest_egg_real_cents
      : plan.required_nest_egg_nominal_cents
    : 0;

  const scrollPaddingBottom = Math.max(insets.bottom, spacing.lg) + spacing.lg;
  const sheetPaddingBottom = Math.max(insets.bottom, spacing.lg);

  return (
    <View style={[styles.screen, { backgroundColor: colors.bg }]}>
      <ScrollView
        contentContainerStyle={[styles.scrollContent, { paddingBottom: scrollPaddingBottom }]}
        keyboardDismissMode="on-drag"
        refreshControl={
          <RefreshControl
            refreshing={subTab === 'goals' ? goalsRefreshing : retRefreshing}
            onRefresh={() =>
              subTab === 'goals' ? void loadGoals(true) : void loadRetirement(true)
            }
            tintColor={colors.primary}
          />
        }
      >
        {/* Header & Action */}
        <View style={styles.headerRow}>
          <Text style={[styles.title, { color: colors.text }]} numberOfLines={1}>
            {subTab === 'goals' ? 'Goals' : 'Retirement'}
          </Text>
          {subTab === 'goals' ? (
            <Pressable
              onPress={openNewGoal}
              style={[styles.headerActionBtn, { backgroundColor: colors.primary }]}
            >
              <Plus size={15} color="#FFFFFF" />
              <Text style={styles.headerActionText}>New Goal</Text>
            </Pressable>
          ) : retData ? (
            <Pressable
              onPress={openEditProfile}
              style={[styles.headerActionBtn, { backgroundColor: colors.accent }]}
            >
              <SlidersHorizontal size={14} color="#FFFFFF" />
              <Text style={styles.headerActionText}>Edit Profile</Text>
            </Pressable>
          ) : null}
        </View>

        {/* Sub-tabs */}
        <View
          style={[
            styles.subTabBar,
            { backgroundColor: colors.surface, borderColor: colors.borderSubtle },
          ]}
        >
          <Pressable
            onPress={() => setSubTab('goals')}
            style={[
              styles.subTabBtn,
              subTab === 'goals' ? { backgroundColor: colors.primary } : null,
            ]}
          >
            <Target size={14} color={subTab === 'goals' ? '#FFFFFF' : colors.textMuted} />
            <Text
              style={[
                styles.subTabText,
                { color: subTab === 'goals' ? '#FFFFFF' : colors.textMuted },
              ]}
            >
              Goals
            </Text>
          </Pressable>
          <Pressable
            onPress={() => setSubTab('retirement')}
            style={[
              styles.subTabBtn,
              subTab === 'retirement' ? { backgroundColor: colors.primary } : null,
            ]}
          >
            <Compass size={14} color={subTab === 'retirement' ? '#FFFFFF' : colors.textMuted} />
            <Text
              style={[
                styles.subTabText,
                { color: subTab === 'retirement' ? '#FFFFFF' : colors.textMuted },
              ]}
            >
              Retirement
            </Text>
          </Pressable>
        </View>

        {/* ================= GOALS TAB ================= */}
        {subTab === 'goals' ? (
          <>
            {goalsError ? (
              <View style={[styles.errorCard, { backgroundColor: colors.dangerMuted, borderColor: colors.danger }]}>
                <Text style={[styles.errorText, { color: colors.danger }]}>{goalsError}</Text>
              </View>
            ) : null}

            {goalsLoading && goals.length === 0 ? (
              <View style={styles.loaderWrap}>
                <ActivityIndicator size="large" color={colors.primary} />
              </View>
            ) : null}

            {!goalsLoading && goals.length === 0 ? (
              <View style={[styles.card, styles.centerEmpty, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
                <Target size={28} color={colors.textSubtle} />
                <Text style={[styles.cardTitle, { color: colors.text }]}>No savings goals yet</Text>
                <Text style={[styles.captionText, { color: colors.textMuted, textAlign: 'center' }]}>
                  Create a goal for an emergency fund, down payment, vacation, or purchase.
                </Text>
              </View>
            ) : null}

            {goals.map((g) => {
              const pct = Math.max(0, Math.min(100, g.progress_pct));
              const done = pct >= 100;
              return (
                <Pressable
                  key={g.id}
                  onPress={() => openEditGoal(g)}
                  style={[styles.card, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}
                >
                  <View style={styles.goalHeader}>
                    <View style={styles.flexMin}>
                      <Text style={[styles.cardTitle, { color: colors.text }]} numberOfLines={1}>
                        {g.name}
                      </Text>
                      {g.account_name ? (
                        <Text style={[styles.microText, { color: colors.info }]} numberOfLines={1}>
                          Linked: {g.account_name}
                        </Text>
                      ) : null}
                    </View>
                    <View
                      style={[
                        styles.pctPill,
                        { backgroundColor: done ? colors.primaryMuted : colors.surfaceAlt },
                      ]}
                    >
                      <Text
                        style={[
                          styles.pctPillText,
                          { color: done ? colors.primary : colors.text },
                        ]}
                      >
                        {pct.toFixed(0)}%
                      </Text>
                    </View>
                  </View>

                  <View style={[styles.progressTrack, { backgroundColor: colors.surfaceAlt }]}>
                    <View
                      style={[
                        styles.progressFill,
                        { backgroundColor: done ? colors.primaryBright : colors.primary, width: `${pct}%` },
                      ]}
                    />
                  </View>

                  <View style={styles.goalAmountsRow}>
                    <View style={styles.flexMin}>
                      <Text style={[styles.microText, { color: colors.textSubtle }]}>Saved / Target</Text>
                      <Text
                        style={[styles.rowAmount, { color: colors.text }]}
                        numberOfLines={1}
                        adjustsFontSizeToFit
                        minimumFontScale={0.68}
                      >
                        {formatMoney(g.effective_cents, 'USD', { masked: privacyMask })} /{' '}
                        {formatMoney(g.target_cents, 'USD', { masked: privacyMask })}
                      </Text>
                    </View>
                    <View style={[styles.flexMin, { alignItems: 'flex-end' }]}>
                      <Text style={[styles.microText, { color: colors.textSubtle }]}>Remaining</Text>
                      <Text
                        style={[styles.rowAmount, { color: done ? colors.primary : colors.textMuted }]}
                        numberOfLines={1}
                      >
                        {formatMoney(g.remaining_cents, 'USD', { masked: privacyMask })}
                      </Text>
                    </View>
                  </View>

                  {(g.target_date || (g.monthly_needed_cents ?? 0) > 0) ? (
                    <View style={[styles.goalMetaBar, { borderTopColor: colors.borderSubtle }]}>
                      <Text style={[styles.microText, { color: colors.textSubtle }]}>
                        {g.target_date ? `Target: ${g.target_date}` : 'No target date'}
                      </Text>
                      {(g.monthly_needed_cents ?? 0) > 0 ? (
                        <Text style={[styles.microText, { color: colors.accent }]}>
                          {formatMoney(g.monthly_needed_cents!, 'USD', { masked: privacyMask })} / mo needed
                        </Text>
                      ) : null}
                    </View>
                  ) : null}
                </Pressable>
              );
            })}
          </>
        ) : (
          /* ================= RETIREMENT TAB ================= */
          <>
            {retError ? (
              <View style={[styles.errorCard, { backgroundColor: colors.dangerMuted, borderColor: colors.danger }]}>
                <Text style={[styles.errorText, { color: colors.danger }]}>{retError}</Text>
              </View>
            ) : null}

            {retLoading && !plan ? (
              <View style={styles.loaderWrap}>
                <ActivityIndicator size="large" color={colors.primary} />
                <Text style={[styles.captionText, { color: colors.textMuted }]}>
                  Running Monte Carlo simulation...
                </Text>
              </View>
            ) : null}

            {plan && snapshot && retData ? (
              <>
                {/* Readiness KPI Grid */}
                <View style={styles.kpiGrid}>
                  <View style={[styles.kpiCard, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
                    <Text style={[styles.microText, { color: colors.textSubtle }]} numberOfLines={1}>
                      Monte Carlo Success
                    </Text>
                    <Text
                      style={[
                        styles.kpiValue,
                        {
                          color:
                            plan.monte_carlo.success_rate_pct >= 80
                              ? colors.primary
                              : plan.monte_carlo.success_rate_pct >= 60
                              ? colors.warning
                              : colors.danger,
                        },
                      ]}
                      numberOfLines={1}
                      adjustsFontSizeToFit
                      minimumFontScale={0.68}
                    >
                      {privacyMask ? '•••' : `${plan.monte_carlo.success_rate_pct.toFixed(1)}%`}
                    </Text>
                  </View>

                  <View style={[styles.kpiCard, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
                    <Text style={[styles.microText, { color: colors.textSubtle }]} numberOfLines={1}>
                      Funded %
                    </Text>
                    <Text
                      style={[
                        styles.kpiValue,
                        { color: plan.funded_pct >= 100 ? colors.primary : colors.warning },
                      ]}
                      numberOfLines={1}
                      adjustsFontSizeToFit
                      minimumFontScale={0.68}
                    >
                      {privacyMask ? '•••' : `${plan.funded_pct.toFixed(0)}%`}
                    </Text>
                  </View>

                  <View style={[styles.kpiCard, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
                    <Text style={[styles.microText, { color: colors.textSubtle }]} numberOfLines={1}>
                      Projected at Retire
                    </Text>
                    <Text
                      style={[styles.kpiValue, { color: colors.text }]}
                      numberOfLines={1}
                      adjustsFontSizeToFit
                      minimumFontScale={0.68}
                    >
                      {formatCompactDollars(projectedAtRetireCents / 100, { masked: privacyMask })}
                    </Text>
                  </View>

                  <View style={[styles.kpiCard, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
                    <Text style={[styles.microText, { color: colors.textSubtle }]} numberOfLines={1}>
                      Required Nest Egg
                    </Text>
                    <Text
                      style={[styles.kpiValue, { color: colors.info }]}
                      numberOfLines={1}
                      adjustsFontSizeToFit
                      minimumFontScale={0.68}
                    >
                      {formatCompactDollars(requiredNestEggCents / 100, { masked: privacyMask })}
                    </Text>
                  </View>

                  <View style={[styles.kpiCard, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
                    <Text style={[styles.microText, { color: colors.textSubtle }]} numberOfLines={1}>
                      Coast FI
                    </Text>
                    <Text
                      style={[
                        styles.kpiValue,
                        { color: plan.coast_fi_reached ? colors.primary : colors.text },
                      ]}
                      numberOfLines={1}
                      adjustsFontSizeToFit
                      minimumFontScale={0.68}
                    >
                      {formatCompactDollars(plan.coast_fi_number_real_cents / 100, {
                        masked: privacyMask,
                      })}
                    </Text>
                    {plan.coast_fi_reached ? (
                      <Text style={[styles.microText, { color: colors.primary }]}>Reached ✓</Text>
                    ) : null}
                  </View>

                  <View style={[styles.kpiCard, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
                    <Text style={[styles.microText, { color: colors.textSubtle }]} numberOfLines={1}>
                      Est. FI Age
                    </Text>
                    <Text
                      style={[styles.kpiValue, { color: colors.accent }]}
                      numberOfLines={1}
                      adjustsFontSizeToFit
                      minimumFontScale={0.68}
                    >
                      {privacyMask
                        ? '•••'
                        : plan.estimated_fi_age != null
                        ? `Age ${plan.estimated_fi_age}`
                        : '—'}
                    </Text>
                  </View>
                </View>

                {/* Chart Controls + Monte Carlo Trajectory */}
                <View style={[styles.card, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
                  <View style={styles.chartControlsHeader}>
                    <Text style={[styles.cardTitle, { color: colors.text }]} numberOfLines={1}>
                      Monte Carlo Trajectory
                    </Text>
                    <Text style={[styles.microText, { color: colors.textSubtle }]}>
                      {plan.monte_carlo.simulations} sims
                    </Text>
                  </View>
                  <View style={styles.toggleStrip}>
                    <View style={[styles.segGroup, { backgroundColor: colors.surfaceAlt }]}>
                      <Pressable
                        onPress={() => setScaleMode('linear')}
                        style={[
                          styles.segBtn,
                          scaleMode === 'linear' ? { backgroundColor: colors.primary } : null,
                        ]}
                      >
                        <Text
                          style={[
                            styles.segText,
                            { color: scaleMode === 'linear' ? '#FFFFFF' : colors.textMuted },
                          ]}
                        >
                          Linear
                        </Text>
                      </Pressable>
                      <Pressable
                        onPress={() => setScaleMode('log')}
                        style={[
                          styles.segBtn,
                          scaleMode === 'log' ? { backgroundColor: colors.primary } : null,
                        ]}
                      >
                        <Text
                          style={[
                            styles.segText,
                            { color: scaleMode === 'log' ? '#FFFFFF' : colors.textMuted },
                          ]}
                        >
                          Log
                        </Text>
                      </Pressable>
                    </View>

                    <View style={[styles.segGroup, { backgroundColor: colors.surfaceAlt }]}>
                      <Pressable
                        onPress={() => setDollarMode('real')}
                        style={[
                          styles.segBtn,
                          dollarMode === 'real' ? { backgroundColor: colors.accent } : null,
                        ]}
                      >
                        <Text
                          style={[
                            styles.segText,
                            { color: dollarMode === 'real' ? '#FFFFFF' : colors.textMuted },
                          ]}
                        >
                          Real $
                        </Text>
                      </Pressable>
                      <Pressable
                        onPress={() => setDollarMode('nominal')}
                        style={[
                          styles.segBtn,
                          dollarMode === 'nominal' ? { backgroundColor: colors.accent } : null,
                        ]}
                      >
                        <Text
                          style={[
                            styles.segText,
                            { color: dollarMode === 'nominal' ? '#FFFFFF' : colors.textMuted },
                          ]}
                        >
                          Nominal $
                        </Text>
                      </Pressable>
                    </View>
                  </View>

                  <DualLineChart
                    series={chartData.series}
                    labels={chartData.labels}
                    colors={colors}
                    height={210}
                    formatY={formatChartDollar}
                    logScale={scaleMode === 'log'}
                    emptyText="Insufficient projection years to plot."
                  />
                </View>

                {/* Current Portfolio Snapshot */}
                <View style={[styles.card, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
                  <Text style={[styles.cardTitle, { color: colors.text }]}>
                    Current Portfolio Snapshot
                  </Text>
                  <View style={styles.snapshotList}>
                    {[
                      { label: 'Taxable Brokerage', value: snapshot.taxable_investment_cents, color: colors.info },
                      { label: 'Tax-Deferred (401k/IRA)', value: snapshot.tax_deferred_cents, color: colors.accent },
                      { label: 'Roth Accounts', value: snapshot.roth_cents, color: colors.primary },
                      { label: 'HSA', value: snapshot.hsa_cents, color: colors.warning },
                      { label: 'Home Equity', value: snapshot.home_equity_cents, color: colors.textMuted },
                    ].map((row) => (
                      <View key={row.label} style={styles.listRow}>
                        <View style={styles.listRowLeft}>
                          <View style={[styles.dot, { backgroundColor: row.color }]} />
                          <Text style={[styles.bodyText, { color: colors.text }]} numberOfLines={1}>
                            {row.label}
                          </Text>
                        </View>
                        <Text style={[styles.rowAmount, { color: colors.text }]}>
                          {formatMoney(row.value, 'USD', { masked: privacyMask })}
                        </Text>
                      </View>
                    ))}
                  </View>
                </View>

                {/* What-If Sensitivity Analysis */}
                {plan.sensitivities.length > 0 ? (
                  <View style={[styles.card, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
                    <View style={styles.cardHeaderWithIcon}>
                      <Sparkles size={17} color={colors.accent} />
                      <Text style={[styles.cardTitle, { color: colors.text }]}>
                        What-If Sensitivity
                      </Text>
                    </View>
                    {plan.sensitivities.map((s) => {
                      const pos = s.success_delta_pct >= 0;
                      const balPos = s.retire_balance_delta_real_cents >= 0;
                      return (
                        <View
                          key={s.key}
                          style={[styles.sensRow, { borderTopColor: colors.borderSubtle }]}
                        >
                          <View style={styles.flexMin}>
                            <Text style={[styles.bodyBold, { color: colors.text }]} numberOfLines={1}>
                              {s.label}
                            </Text>
                            <Text style={[styles.microText, { color: colors.textSubtle }]}>
                              {s.description}
                            </Text>
                          </View>
                          <View style={styles.listRowRight}>
                            <Text
                              style={[
                                styles.rowAmount,
                                { color: pos ? colors.primary : colors.danger },
                              ]}
                            >
                              {privacyMask
                                ? '•••'
                                : `${pos ? '+' : ''}${s.success_delta_pct.toFixed(1)}%`}
                            </Text>
                            <Text
                              style={[
                                styles.microText,
                                { color: balPos ? colors.primary : colors.danger },
                              ]}
                            >
                              {balPos ? '+' : ''}
                              {formatCompactDollars(s.retire_balance_delta_real_cents / 100, {
                                masked: privacyMask,
                              })}
                            </Text>
                          </View>
                        </View>
                      );
                    })}
                  </View>
                ) : null}

                {/* Tax-Advantage Guidance */}
                {tg ? (
                  <View style={[styles.card, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
                    <View style={styles.cardHeaderWithIcon}>
                      <ShieldCheck size={17} color={colors.primary} />
                      <Text style={[styles.cardTitle, { color: colors.text }]}>
                        Tax-Advantage Guidance
                      </Text>
                    </View>

                    {/* Pre-tax vs Roth verdict */}
                    <View style={[styles.verdictBox, { backgroundColor: colors.surfaceAlt }]}>
                      <View style={styles.verdictHeader}>
                        <Text style={[styles.microText, { color: colors.textSubtle }]}>
                          Pre-Tax vs Roth Verdict
                        </Text>
                        <View
                          style={[
                            styles.verdictBadge,
                            {
                              backgroundColor:
                                tg.pretax_vs_roth_verdict === 'pretax'
                                  ? colors.accentMuted
                                  : tg.pretax_vs_roth_verdict === 'roth'
                                  ? colors.primaryMuted
                                  : colors.infoMuted,
                            },
                          ]}
                        >
                          <Text
                            style={[
                              styles.verdictBadgeText,
                              {
                                color:
                                  tg.pretax_vs_roth_verdict === 'pretax'
                                    ? colors.accent
                                    : tg.pretax_vs_roth_verdict === 'roth'
                                    ? colors.primary
                                    : colors.info,
                              },
                            ]}
                          >
                            {tg.pretax_vs_roth_verdict.toUpperCase()}
                          </Text>
                        </View>
                      </View>
                      <Text style={[styles.captionText, { color: colors.text }]}>
                        {tg.pretax_vs_roth_summary}
                      </Text>
                      <Text style={[styles.microText, { color: colors.textSubtle }]}>
                        Marginal {tg.combined_marginal_pct.toFixed(1)}% now vs{' '}
                        {tg.projected_retirement_marginal_pct.toFixed(1)}% in retirement
                      </Text>
                    </View>

                    {/* Contribution Waterfall */}
                    {tg.contribution_waterfall.length > 0 ? (
                      <View style={styles.sectionBlock}>
                        <Text style={[styles.subSectionLabel, { color: colors.textMuted }]}>
                          Contribution Waterfall
                        </Text>
                        {tg.contribution_waterfall.map((step) => {
                          const sColor =
                            step.status === 'complete'
                              ? colors.primary
                              : step.status === 'partial'
                              ? colors.warning
                              : step.status === 'caution'
                              ? colors.danger
                              : step.status === 'opportunity'
                              ? colors.info
                              : colors.textSubtle;
                          return (
                            <View key={step.key} style={styles.waterfallRow}>
                              <View style={[styles.stepNum, { backgroundColor: colors.surfaceAlt }]}>
                                <Text style={[styles.microText, { color: colors.text }]}>
                                  {step.order}
                                </Text>
                              </View>
                              <View style={styles.flexMin}>
                                <View style={styles.stepTitleRow}>
                                  <Text style={[styles.bodyBold, { color: colors.text }]} numberOfLines={1}>
                                    {step.title}
                                  </Text>
                                  <Text style={[styles.microText, { color: sColor }]}>
                                    {step.badge}
                                  </Text>
                                </View>
                                <Text style={[styles.microText, { color: colors.textSubtle }]}>
                                  {step.detail}
                                </Text>
                                {step.warning ? (
                                  <Text style={[styles.microText, { color: colors.warning }]}>
                                    ⚠ {step.warning}
                                  </Text>
                                ) : null}
                              </View>
                            </View>
                          );
                        })}
                      </View>
                    ) : null}

                    {/* Asset Location Insights */}
                    {tg.asset_location.items.length > 0 ? (
                      <View style={[styles.sectionDivider, { borderTopColor: colors.borderSubtle }]}>
                        <Text style={[styles.subSectionLabel, { color: colors.textMuted }]}>
                          Asset Location Insights
                        </Text>
                        {tg.asset_location.items.map((item, idx) => (
                          <View key={`${item.category}-${idx}`} style={styles.insightItem}>
                            <Text style={[styles.bodyBold, { color: colors.text }]}>
                              {item.title}
                            </Text>
                            <Text style={[styles.microText, { color: colors.textSubtle }]}>
                              {item.detail}
                            </Text>
                          </View>
                        ))}
                      </View>
                    ) : null}

                    {/* Withdrawal / RMD Strategy */}
                    <View style={[styles.sectionDivider, { borderTopColor: colors.borderSubtle }]}>
                      <Text style={[styles.subSectionLabel, { color: colors.textMuted }]}>
                        Withdrawal & RMD Strategy
                      </Text>
                      <Text style={[styles.microText, { color: colors.textSubtle }]}>
                        RMD starts age {tg.withdrawal.rmd_start_age} · First RMD{' '}
                        {formatCompactDollars(tg.withdrawal.projected_first_rmd_real_cents / 100, {
                          masked: privacyMask,
                        })}{' '}
                        · Risk: {tg.withdrawal.rmd_risk_level}
                      </Text>
                      {tg.withdrawal.sequencing_steps.map((s, i) => (
                        <View key={i} style={styles.bulletRow}>
                          <CheckCircle2 size={13} color={colors.primary} style={{ marginTop: 2 }} />
                          <Text style={[styles.captionText, { color: colors.text, flex: 1 }]}>
                            {s}
                          </Text>
                        </View>
                      ))}
                    </View>
                  </View>
                ) : null}

                {/* Historical Sequence-of-Returns Backtest */}
                {plan.historical_backtest ? (
                  <View
                    style={[
                      styles.card,
                      { backgroundColor: colors.surface, borderColor: colors.borderSubtle },
                    ]}
                  >
                    <Text style={[styles.cardTitle, { color: colors.text }]}>
                      Historical Backtest (1928–2025)
                    </Text>
                    <View style={styles.listRow}>
                      <Text style={[styles.captionText, { color: colors.textMuted }]}>
                        Cohort Survival ({plan.historical_backtest.cohorts_tested} tested)
                      </Text>
                      <Text
                        style={[
                          styles.rowAmount,
                          {
                            color:
                              plan.historical_backtest.success_rate_pct >= 85
                                ? colors.primary
                                : colors.warning,
                          },
                        ]}
                      >
                        {plan.historical_backtest.success_rate_pct.toFixed(1)}%
                      </Text>
                    </View>
                    <View style={{ flexDirection: 'row', flexWrap: 'wrap', gap: spacing.xs }}>
                      {plan.historical_backtest.named_cohorts.map((c) => (
                        <View
                          key={c.start_year}
                          style={{
                            paddingHorizontal: spacing.sm,
                            paddingVertical: 4,
                            borderRadius: radius.sm,
                            backgroundColor: c.survived
                              ? colors.primaryMuted
                              : colors.dangerMuted,
                          }}
                        >
                          <Text
                            style={[
                              styles.microText,
                              { color: c.survived ? colors.primary : colors.danger },
                            ]}
                          >
                            {c.start_year}: {c.survived ? 'Survived' : `Depl ${c.depletion_age}`}
                          </Text>
                        </View>
                      ))}
                    </View>
                  </View>
                ) : null}

                {/* Roth Conversion & Cliff Optimizer */}
                {plan.roth_optimizer?.applicable ? (
                  <View
                    style={[
                      styles.card,
                      { backgroundColor: colors.surface, borderColor: colors.borderSubtle },
                    ]}
                  >
                    <Text style={[styles.cardTitle, { color: colors.text }]}>
                      Roth Conversion Optimizer ({plan.roth_optimizer.window_years} yrs)
                    </Text>
                    <Text style={[styles.microText, { color: colors.primary }]}>
                      {plan.roth_optimizer.recommended_reason}
                    </Text>
                    {plan.roth_optimizer.strategies.map((st) => (
                      <View key={st.key} style={styles.listRow}>
                        <Text
                          style={[
                            styles.captionText,
                            { color: st.recommended ? colors.text : colors.textMuted },
                          ]}
                        >
                          {st.label}
                          {st.recommended ? ' ★' : ''}
                        </Text>
                        <Text
                          style={[
                            styles.rowAmount,
                            {
                              color:
                                st.est_tax_savings_vs_baseline_cents > 0
                                  ? colors.primary
                                  : colors.textMuted,
                            },
                          ]}
                        >
                          {st.est_tax_savings_vs_baseline_cents > 0
                            ? `Save ${formatCompactDollars(st.est_tax_savings_vs_baseline_cents / 100)}`
                            : st.key === 'baseline'
                              ? 'Base'
                              : `${formatCompactDollars(st.est_tax_savings_vs_baseline_cents / 100)}`}
                        </Text>
                      </View>
                    ))}
                  </View>
                ) : null}

                {/* Pre-Medicare ACA Healthcare */}
                {plan.pre_medicare_healthcare?.applicable ? (
                  <View
                    style={[
                      styles.card,
                      {
                        backgroundColor: colors.surface,
                        borderColor: plan.pre_medicare_healthcare.over_fpl_cliff
                          ? colors.warning
                          : colors.borderSubtle,
                      },
                    ]}
                  >
                    <Text style={[styles.cardTitle, { color: colors.text }]}>
                      Pre-Medicare ACA ({plan.pre_medicare_healthcare.bridge_years} yrs)
                    </Text>
                    <Text style={[styles.microText, { color: colors.textMuted, marginBottom: spacing.xs }]}>
                      {plan.pre_medicare_healthcare.location_label} ·{' '}
                      {plan.pre_medicare_healthcare.mode === 'auto' ? 'Auto' : 'Manual'} ·{' '}
                      {plan.pre_medicare_healthcare.metal_tier.toUpperCase()}
                    </Text>
                    <View style={styles.listRow}>
                      <Text style={[styles.captionText, { color: colors.textMuted }]}>
                        Start / Peak (mo)
                      </Text>
                      <Text style={[styles.rowAmount, { color: colors.text }]}>
                        {formatCompactDollars(
                          plan.pre_medicare_healthcare.first_year_total_monthly_real_cents / 100,
                          { masked: privacyMask }
                        )}{' '}
                        /{' '}
                        {formatCompactDollars(
                          plan.pre_medicare_healthcare.peak_monthly_real_cents / 100,
                          { masked: privacyMask }
                        )}
                      </Text>
                    </View>
                    <View style={styles.listRow}>
                      <Text style={[styles.captionText, { color: colors.textMuted }]}>
                        Total Pre-65 Bridge
                      </Text>
                      <Text style={[styles.rowAmount, { color: colors.text }]}>
                        {formatCompactDollars(
                          plan.pre_medicare_healthcare.total_bridge_cost_real_cents / 100,
                          { masked: privacyMask }
                        )}
                      </Text>
                    </View>
                    <View style={styles.listRow}>
                      <Text style={[styles.captionText, { color: colors.textMuted }]}>
                        2026 FPL Check
                      </Text>
                      <Text
                        style={[
                          styles.rowAmount,
                          {
                            color: plan.pre_medicare_healthcare.over_fpl_cliff
                              ? colors.warning
                              : colors.primary,
                          },
                        ]}
                      >
                        {plan.pre_medicare_healthcare.estimated_fpl_pct.toFixed(0)}% FPL
                        {plan.pre_medicare_healthcare.over_fpl_cliff ? ' (Cliff)' : ''}
                      </Text>
                    </View>
                    {(plan.pre_medicare_healthcare.guidance ?? []).map((g, i) => (
                      <Text key={i} style={[styles.microText, { color: colors.textSubtle }]}>
                        • {g}
                      </Text>
                    ))}
                  </View>
                ) : null}

                {/* Early Retirement Bridge */}
                {plan.early_retirement_bridge?.applicable ? (
                  <View style={[styles.card, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
                    <Text style={[styles.cardTitle, { color: colors.text }]}>
                      Early Retirement Bridge ({plan.early_retirement_bridge.bridge_years} yrs)
                    </Text>
                    <View style={styles.listRow}>
                      <Text style={[styles.captionText, { color: colors.textMuted }]}>Bridge Need</Text>
                      <Text style={[styles.rowAmount, { color: colors.text }]}>
                        {formatCompactDollars(
                          plan.early_retirement_bridge.bridge_need_real_cents / 100,
                          { masked: privacyMask }
                        )}
                      </Text>
                    </View>
                    <View style={styles.listRow}>
                      <Text style={[styles.captionText, { color: colors.textMuted }]}>
                        Projected Taxable
                      </Text>
                      <Text
                        style={[
                          styles.rowAmount,
                          {
                            color: plan.early_retirement_bridge.covered_by_taxable
                              ? colors.primary
                              : colors.warning,
                          },
                        ]}
                      >
                        {formatCompactDollars(
                          plan.early_retirement_bridge.projected_taxable_at_retire_real_cents / 100,
                          { masked: privacyMask }
                        )}
                      </Text>
                    </View>
                    {plan.early_retirement_bridge.guidance.map((g, i) => (
                      <Text key={i} style={[styles.microText, { color: colors.textSubtle }]}>
                        • {g}
                      </Text>
                    ))}
                  </View>
                ) : null}

                {/* Children Summary */}
                {plan.children_summary && plan.children_summary.child_count > 0 ? (
                  <View style={[styles.card, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
                    <View style={styles.cardHeaderWithIcon}>
                      <Users size={17} color={colors.info} />
                      <Text style={[styles.cardTitle, { color: colors.text }]}>
                        Children Summary ({plan.children_summary.child_count})
                      </Text>
                    </View>
                    <View style={styles.listRow}>
                      <Text style={[styles.captionText, { color: colors.textMuted }]}>
                        Current Annual Cost
                      </Text>
                      <Text style={[styles.rowAmount, { color: colors.text }]}>
                        {formatMoney(plan.children_summary.current_annual_cost_real_cents, 'USD', {
                          masked: privacyMask,
                        })}
                      </Text>
                    </View>
                    <View style={styles.listRow}>
                      <Text style={[styles.captionText, { color: colors.textMuted }]}>
                        Remaining Living
                      </Text>
                      <Text style={[styles.rowAmount, { color: colors.text }]}>
                        {formatCompactDollars(
                          plan.children_summary.total_remaining_living_real_cents / 100,
                          { masked: privacyMask }
                        )}
                      </Text>
                    </View>
                    <View style={styles.listRow}>
                      <Text style={[styles.captionText, { color: colors.textMuted }]}>
                        Remaining College
                      </Text>
                      <Text style={[styles.rowAmount, { color: colors.text }]}>
                        {formatCompactDollars(
                          plan.children_summary.total_remaining_college_real_cents / 100,
                          { masked: privacyMask }
                        )}
                      </Text>
                    </View>
                    <Text style={[styles.microText, { color: colors.textSubtle }]}>
                      Empty nest projected at age {plan.children_summary.empty_nest_age}
                    </Text>
                  </View>
                ) : null}
              </>
            ) : null}
          </>
        )}
      </ScrollView>

      {/* Add / Edit Goal Modal */}
      <Modal
        visible={showGoalModal}
        transparent
        animationType="slide"
        onRequestClose={() => setShowGoalModal(false)}
      >
        <KeyboardAvoidingView
          style={styles.flexOne}
          behavior={Platform.OS === 'ios' ? 'padding' : undefined}
        >
          <View style={styles.backdrop}>
            <Pressable style={StyleSheet.absoluteFill} onPress={() => setShowGoalModal(false)} />
            <View
              style={[
                styles.sheet,
                { backgroundColor: colors.surface, paddingBottom: sheetPaddingBottom },
              ]}
            >
              <View style={styles.sheetHeader}>
                <Text style={[styles.sheetTitle, { color: colors.text }]}>
                  {editGoal ? 'Edit Goal' : 'New Goal'}
                </Text>
                <Pressable onPress={() => setShowGoalModal(false)} hitSlop={8}>
                  <X size={20} color={colors.textMuted} />
                </Pressable>
              </View>

              <ScrollView
                keyboardDismissMode="on-drag"
                keyboardShouldPersistTaps="handled"
                contentContainerStyle={styles.sheetBody}
              >
                {gError ? (
                  <Text style={[styles.inlineError, { color: colors.danger }]}>{gError}</Text>
                ) : null}

                <View style={styles.field}>
                  <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>Goal Name</Text>
                  <TextInput
                    value={gName}
                    onChangeText={setGName}
                    placeholder="e.g. Emergency Fund"
                    placeholderTextColor={colors.textSubtle}
                    keyboardAppearance={colors.mode}
                    style={[
                      styles.input,
                      { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                    ]}
                  />
                </View>

                <View style={styles.twoCol}>
                  <View style={[styles.field, styles.flexOne]}>
                    <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>Target</Text>
                    <MoneyTextInput
                      value={gTarget}
                      onChangeText={setGTarget}
                      prefix="$"
                      prefixColor={colors.textSubtle}
                      allowCents={true}
                      placeholderTextColor={colors.textSubtle}
                      keyboardAppearance={colors.mode}
                      style={[
                        styles.input,
                        { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                      ]}
                    />
                  </View>
                  <View style={[styles.field, styles.flexOne]}>
                    <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>Current</Text>
                    <MoneyTextInput
                      value={gCurrent}
                      onChangeText={setGCurrent}
                      prefix="$"
                      prefixColor={colors.textSubtle}
                      allowCents={true}
                      placeholderTextColor={colors.textSubtle}
                      keyboardAppearance={colors.mode}
                      style={[
                        styles.input,
                        { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                      ]}
                    />
                  </View>
                </View>

                <View style={styles.field}>
                  <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>
                    Target Date (YYYY-MM-DD, optional)
                  </Text>
                  <TextInput
                    value={gDate}
                    onChangeText={setGDate}
                    placeholder="2028-12-31"
                    placeholderTextColor={colors.textSubtle}
                    keyboardAppearance={colors.mode}
                    style={[
                      styles.input,
                      tabularNums,
                      { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                    ]}
                  />
                </View>

                {accounts.length > 0 ? (
                  <View style={styles.field}>
                    <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>
                      Linked Account (optional)
                    </Text>
                    <ScrollView
                      horizontal
                      showsHorizontalScrollIndicator={false}
                      keyboardDismissMode="on-drag"
                      style={{ flexGrow: 0 }}
                      contentContainerStyle={styles.pillRow}
                    >
                      <Pressable
                        onPress={() => setGAccountId('')}
                        style={[
                          styles.chip,
                          {
                            backgroundColor: gAccountId === '' ? colors.accent : colors.surfaceAlt,
                            borderColor: gAccountId === '' ? colors.accent : colors.borderSubtle,
                          },
                        ]}
                      >
                        <Text
                          style={[
                            styles.chipText,
                            { color: gAccountId === '' ? '#FFFFFF' : colors.textMuted },
                          ]}
                        >
                          None
                        </Text>
                      </Pressable>
                      {accounts.map((a) => {
                        const active = gAccountId === a.id;
                        return (
                          <Pressable
                            key={a.id}
                            onPress={() => setGAccountId(a.id)}
                            style={[
                              styles.chip,
                              {
                                backgroundColor: active ? colors.accent : colors.surfaceAlt,
                                borderColor: active ? colors.accent : colors.borderSubtle,
                              },
                            ]}
                          >
                            <Text
                              style={[
                                styles.chipText,
                                { color: active ? '#FFFFFF' : colors.textMuted },
                              ]}
                              numberOfLines={1}
                            >
                              {a.custom_name || a.name}
                            </Text>
                          </Pressable>
                        );
                      })}
                    </ScrollView>
                  </View>
                ) : null}

                <View style={styles.field}>
                  <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>Notes</Text>
                  <TextInput
                    value={gNotes}
                    onChangeText={setGNotes}
                    placeholder="Optional notes"
                    placeholderTextColor={colors.textSubtle}
                    keyboardAppearance={colors.mode}
                    style={[
                      styles.input,
                      { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                    ]}
                  />
                </View>

                <Pressable
                  onPress={() => void handleSaveGoal()}
                  disabled={gSaving}
                  style={[
                    styles.primaryBtn,
                    { backgroundColor: colors.primary, opacity: gSaving ? 0.65 : 1 },
                  ]}
                >
                  {gSaving ? (
                    <ActivityIndicator size="small" color="#FFFFFF" />
                  ) : (
                    <Text style={styles.primaryBtnText}>
                      {editGoal ? 'Save Goal' : 'Create Goal'}
                    </Text>
                  )}
                </Pressable>

                {editGoal ? (
                  <Pressable
                    onPress={() => confirmDeleteGoal(editGoal)}
                    style={[
                      styles.secondaryBtn,
                      { borderColor: colors.danger, backgroundColor: colors.dangerMuted },
                    ]}
                  >
                    <Trash2 size={15} color={colors.danger} />
                    <Text style={[styles.secondaryBtnText, { color: colors.danger }]}>
                      Delete Goal
                    </Text>
                  </Pressable>
                ) : null}
              </ScrollView>
            </View>
          </View>
        </KeyboardAvoidingView>
      </Modal>

      {/* Edit Retirement Profile Modal */}
      <Modal
        visible={showProfileModal}
        transparent
        animationType="slide"
        onRequestClose={() => setShowProfileModal(false)}
      >
        <KeyboardAvoidingView
          style={styles.flexOne}
          behavior={Platform.OS === 'ios' ? 'padding' : undefined}
        >
          <View style={styles.backdrop}>
            <Pressable style={StyleSheet.absoluteFill} onPress={() => setShowProfileModal(false)} />
            <View
              style={[
                styles.sheet,
                { backgroundColor: colors.surface, paddingBottom: sheetPaddingBottom },
              ]}
            >
              <View style={styles.sheetHeader}>
                <Text style={[styles.sheetTitle, { color: colors.text }]}>
                  Edit Retirement Profile
                </Text>
                <Pressable onPress={() => setShowProfileModal(false)} hitSlop={8}>
                  <X size={20} color={colors.textMuted} />
                </Pressable>
              </View>

              <ScrollView
                keyboardDismissMode="on-drag"
                keyboardShouldPersistTaps="handled"
                contentContainerStyle={styles.sheetBody}
              >
                {pError ? (
                  <Text style={[styles.inlineError, { color: colors.danger }]}>{pError}</Text>
                ) : null}

                <Text style={[styles.subSectionLabel, { color: colors.textMuted }]}>
                  Timeline &amp; Filing
                </Text>
                <View style={styles.field}>
                  <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>
                    Birthday (YYYY-MM-DD)
                  </Text>
                  <TextInput
                    value={pBirthday}
                    onChangeText={setPBirthday}
                    placeholder="1990-05-15"
                    placeholderTextColor={colors.textSubtle}
                    keyboardAppearance={colors.mode}
                    style={[
                      styles.input,
                      tabularNums,
                      { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                    ]}
                  />
                </View>

                <View style={styles.twoCol}>
                  <View style={[styles.field, styles.flexOne]}>
                    <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>
                      Retirement Age
                    </Text>
                    <TextInput
                      value={pRetAge}
                      onChangeText={setPRetAge}
                      keyboardType="number-pad"
                      keyboardAppearance={colors.mode}
                      style={[
                        styles.input,
                        tabularNums,
                        { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                      ]}
                    />
                  </View>
                  <View style={[styles.field, styles.flexOne]}>
                    <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>
                      Life Expectancy
                    </Text>
                    <TextInput
                      value={pLifeExp}
                      onChangeText={setPLifeExp}
                      keyboardType="number-pad"
                      keyboardAppearance={colors.mode}
                      style={[
                        styles.input,
                        tabularNums,
                        { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                      ]}
                    />
                  </View>
                </View>

                <View style={styles.field}>
                  <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>
                    Filing Status
                  </Text>
                  <ScrollView
                    horizontal
                    showsHorizontalScrollIndicator={false}
                    keyboardDismissMode="on-drag"
                    style={{ flexGrow: 0 }}
                    contentContainerStyle={styles.pillRow}
                  >
                    {FILING_STATUSES.map((fs) => {
                      const active = pFiling === fs;
                      return (
                        <Pressable
                          key={fs}
                          onPress={() => setPFiling(fs)}
                          style={[
                            styles.chip,
                            {
                              backgroundColor: active ? colors.primary : colors.surfaceAlt,
                              borderColor: active ? colors.primary : colors.borderSubtle,
                            },
                          ]}
                        >
                          <Text
                            style={[
                              styles.chipText,
                              { color: active ? '#FFFFFF' : colors.textMuted },
                            ]}
                          >
                            {formatFilingLabel(fs)}
                          </Text>
                        </Pressable>
                      );
                    })}
                  </ScrollView>
                </View>

                <Text style={[styles.subSectionLabel, { color: colors.textMuted }]}>
                  Income &amp; Spending
                </Text>
                <View style={styles.field}>
                  <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>
                    Annual Gross Income
                  </Text>
                  <MoneyTextInput
                    value={pGrossIncome}
                    onChangeText={setPGrossIncome}
                    prefix="$"
                    prefixColor={colors.textSubtle}
                    allowCents={false}
                    keyboardAppearance={colors.mode}
                    style={[
                      styles.input,
                      { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                    ]}
                  />
                </View>
                <View style={styles.field}>
                  <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>
                    Annual Retire Spend
                  </Text>
                  <MoneyTextInput
                    value={pRetSpend}
                    onChangeText={setPRetSpend}
                    prefix="$"
                    prefixColor={colors.textSubtle}
                    allowCents={false}
                    keyboardAppearance={colors.mode}
                    style={[
                      styles.input,
                      { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                    ]}
                  />
                </View>

                <Text style={[styles.subSectionLabel, { color: colors.textMuted }]}>
                  Annual Savings
                </Text>
                <View style={styles.twoCol}>
                  <View style={[styles.field, styles.flexOne]}>
                    <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>Pre-Tax</Text>
                    <MoneyTextInput
                      value={pPretax}
                      onChangeText={setPPretax}
                      prefix="$"
                      prefixColor={colors.textSubtle}
                      allowCents={false}
                      keyboardAppearance={colors.mode}
                      style={[
                        styles.input,
                        { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                      ]}
                    />
                  </View>
                  <View style={[styles.field, styles.flexOne]}>
                    <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>Roth</Text>
                    <MoneyTextInput
                      value={pRoth}
                      onChangeText={setPRoth}
                      prefix="$"
                      prefixColor={colors.textSubtle}
                      allowCents={false}
                      keyboardAppearance={colors.mode}
                      style={[
                        styles.input,
                        { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                      ]}
                    />
                  </View>
                </View>
                <View style={styles.twoCol}>
                  <View style={[styles.field, styles.flexOne]}>
                    <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>HSA</Text>
                    <MoneyTextInput
                      value={pHsa}
                      onChangeText={setPHsa}
                      prefix="$"
                      prefixColor={colors.textSubtle}
                      allowCents={false}
                      keyboardAppearance={colors.mode}
                      style={[
                        styles.input,
                        { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                      ]}
                    />
                  </View>
                  <View style={[styles.field, styles.flexOne]}>
                    <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>Taxable</Text>
                    <MoneyTextInput
                      value={pTaxable}
                      onChangeText={setPTaxable}
                      prefix="$"
                      prefixColor={colors.textSubtle}
                      allowCents={false}
                      keyboardAppearance={colors.mode}
                      style={[
                        styles.input,
                        { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                      ]}
                    />
                  </View>
                </View>

                <Text style={[styles.subSectionLabel, { color: colors.textMuted }]}>
                  Social Security &amp; Healthcare
                </Text>
                <View style={styles.field}>
                  <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>
                    Pre-Medicare Healthcare Mode
                  </Text>
                  <View style={{ flexDirection: 'row', gap: spacing.xs, marginTop: 4 }}>
                    {(['auto', 'manual'] as const).map((m) => (
                      <Pressable
                        key={m}
                        onPress={() => setPHCMode(m)}
                        style={[
                          styles.chip,
                          {
                            borderColor: pHCMode === m ? colors.primary : colors.border,
                            backgroundColor:
                              pHCMode === m ? colors.primaryMuted : colors.bgElevated,
                          },
                        ]}
                      >
                        <Text
                          style={[
                            styles.chipText,
                            { color: pHCMode === m ? colors.primary : colors.textMuted },
                          ]}
                        >
                          {m === 'auto' ? 'Auto (Market)' : 'Manual'}
                        </Text>
                      </Pressable>
                    ))}
                  </View>
                </View>

                <View style={styles.field}>
                  <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>
                    ZIP Code (for CMS Live Quote)
                  </Text>
                  <View style={{ flexDirection: 'row', gap: spacing.xs, alignItems: 'center' }}>
                    <TextInput
                      value={pHCZip}
                      onChangeText={setPHCZip}
                      keyboardType="number-pad"
                      maxLength={5}
                      placeholder="e.g. 27360"
                      placeholderTextColor={colors.textSubtle}
                      keyboardAppearance={colors.mode}
                      style={[
                        styles.input,
                        styles.flexOne,
                        {
                          backgroundColor: colors.inputBg,
                          borderColor: colors.border,
                          color: colors.text,
                        },
                      ]}
                    />
                    <Pressable
                      disabled={hcQuoteBusy || !/^\d{5}$/.test(pHCZip.trim())}
                      onPress={() => void handleFetchMobileHCQuote()}
                      style={[
                        styles.chip,
                        {
                          borderColor: colors.primary,
                          backgroundColor: colors.primaryMuted,
                          paddingVertical: spacing.sm,
                          opacity: hcQuoteBusy || !/^\d{5}$/.test(pHCZip.trim()) ? 0.5 : 1,
                        },
                      ]}
                    >
                      <Text style={[styles.chipText, { color: colors.primary, fontWeight: '600' }]}>
                        {hcQuoteBusy ? '…' : 'Fetch'}
                      </Text>
                    </Pressable>
                  </View>
                  {hcQuoteMsg ? (
                    <Text style={[styles.microText, { color: colors.primary, marginTop: 4 }]}>
                      {hcQuoteMsg}
                    </Text>
                  ) : null}
                </View>

                {pHCMode === 'auto' ? (
                  <View style={styles.field}>
                    <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>Metal Tier</Text>
                    <View style={{ flexDirection: 'row', gap: spacing.xs, marginTop: 4 }}>
                      {(['bronze', 'silver', 'gold'] as const).map((t) => (
                        <Pressable
                          key={t}
                          onPress={() => setPHCMetal(t)}
                          style={[
                            styles.chip,
                            {
                              borderColor: pHCMetal === t ? colors.primary : colors.border,
                              backgroundColor:
                                pHCMetal === t ? colors.primaryMuted : colors.bgElevated,
                            },
                          ]}
                        >
                          <Text
                            style={[
                              styles.chipText,
                              { color: pHCMetal === t ? colors.primary : colors.textMuted },
                            ]}
                          >
                            {t.charAt(0).toUpperCase() + t.slice(1)}
                          </Text>
                        </Pressable>
                      ))}
                    </View>
                  </View>
                ) : (
                  <View style={styles.field}>
                    <View
                      style={{
                        flexDirection: 'row',
                        justifyContent: 'space-between',
                        alignItems: 'center',
                      }}
                    >
                      <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>
                        Pre-Medicare Health / mo
                      </Text>
                      {retData?.plan.pre_medicare_healthcare?.applicable &&
                      retData.plan.pre_medicare_healthcare.first_year_total_monthly_real_cents >
                        0 ? (
                        <Pressable
                          onPress={() =>
                            setPHealthcare(
                              centsToInput(
                                retData.plan.pre_medicare_healthcare!
                                  .first_year_total_monthly_real_cents
                              )
                            )
                          }
                          style={{
                            paddingHorizontal: 6,
                            paddingVertical: 2,
                            borderRadius: 6,
                            backgroundColor: colors.primaryMuted,
                          }}
                        >
                          <Text style={[styles.microText, { color: colors.primary }]}>
                            Est{' '}
                            {formatCompactDollars(
                              retData.plan.pre_medicare_healthcare
                                .first_year_total_monthly_real_cents / 100
                            )}
                            /mo
                          </Text>
                        </Pressable>
                      ) : null}
                    </View>
                    <MoneyTextInput
                      value={pHealthcare}
                      onChangeText={setPHealthcare}
                      prefix="$"
                      prefixColor={colors.textSubtle}
                      allowCents={false}
                      keyboardAppearance={colors.mode}
                      style={[
                        styles.input,
                        {
                          backgroundColor: colors.inputBg,
                          borderColor: colors.border,
                          color: colors.text,
                        },
                      ]}
                    />
                  </View>
                )}

                <View style={styles.twoCol}>
                  <View style={[styles.field, styles.flexOne]}>
                    <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>
                      Social Security / mo
                    </Text>
                    <MoneyTextInput
                      value={pSSMonthly}
                      onChangeText={setPSSMonthly}
                      prefix="$"
                      prefixColor={colors.textSubtle}
                      allowCents={false}
                      keyboardAppearance={colors.mode}
                      style={[
                        styles.input,
                        { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                      ]}
                    />
                  </View>
                  <View style={[styles.field, { width: 110 }]}>
                    <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>
                      SS Start Age
                    </Text>
                    <TextInput
                      value={pSSStartAge}
                      onChangeText={setPSSStartAge}
                      keyboardType="number-pad"
                      keyboardAppearance={colors.mode}
                      style={[
                        styles.input,
                        tabularNums,
                        { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                      ]}
                    />
                  </View>
                </View>

                <Text style={[styles.subSectionLabel, { color: colors.textMuted }]}>
                  Partner &amp; Glide Path
                </Text>

                <View style={styles.switchRow}>
                  <Text style={[styles.switchLabel, { color: colors.text }]}>Include Partner</Text>
                  <Switch
                    value={pHasPartner}
                    onValueChange={setPHasPartner}
                    trackColor={{ false: colors.border, true: colors.primary }}
                    ios_backgroundColor={colors.border}
                  />
                </View>

                {pHasPartner ? (
                  <View style={styles.twoCol}>
                    <View style={[styles.field, styles.flexOne]}>
                      <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>
                        Partner Age
                      </Text>
                      <TextInput
                        value={pPartnerAge}
                        onChangeText={setPPartnerAge}
                        keyboardType="number-pad"
                        keyboardAppearance={colors.mode}
                        style={[
                          styles.input,
                          tabularNums,
                          { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                        ]}
                      />
                    </View>
                    <View style={[styles.field, styles.flexOne]}>
                      <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>
                        Partner Retire Age
                      </Text>
                      <TextInput
                        value={pPartnerRetAge}
                        onChangeText={setPPartnerRetAge}
                        keyboardType="number-pad"
                        keyboardAppearance={colors.mode}
                        style={[
                          styles.input,
                          tabularNums,
                          { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                        ]}
                      />
                    </View>
                  </View>
                ) : null}

                <View style={styles.switchRow}>
                  <Text style={[styles.switchLabel, { color: colors.text }]}>
                    Enable Glide Path
                  </Text>
                  <Switch
                    value={pGlidePath}
                    onValueChange={setPGlidePath}
                    trackColor={{ false: colors.border, true: colors.primary }}
                    ios_backgroundColor={colors.border}
                  />
                </View>

                <Pressable
                  onPress={() => void handleSaveProfile()}
                  disabled={pSaving}
                  style={[
                    styles.primaryBtn,
                    { backgroundColor: colors.primary, opacity: pSaving ? 0.65 : 1 },
                  ]}
                >
                  {pSaving ? (
                    <ActivityIndicator size="small" color="#FFFFFF" />
                  ) : (
                    <Text style={styles.primaryBtnText}>Save & Recalculate</Text>
                  )}
                </Pressable>
              </ScrollView>
            </View>
          </View>
        </KeyboardAvoidingView>
      </Modal>
    </View>
  );
}

const styles = StyleSheet.create({
  flexOne: { flex: 1 },
  flexMin: { flex: 1, minWidth: 0 },
  screen: { flex: 1 },
  scrollContent: {
    paddingHorizontal: spacing.lg,
    paddingTop: spacing.md,
    gap: spacing.md,
  },
  headerRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.md,
  },
  title: { ...typography.title, flex: 1, minWidth: 0 },
  headerActionBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm,
    borderRadius: radius.full,
    flexShrink: 0,
  },
  headerActionText: { ...typography.captionBold, color: '#FFFFFF' },
  subTabBar: {
    flexDirection: 'row',
    borderWidth: 1,
    borderRadius: radius.full,
    padding: 3,
    gap: 3,
  },
  subTabBtn: {
    flex: 1,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 6,
    paddingVertical: spacing.sm,
    borderRadius: radius.full,
  },
  subTabText: { ...typography.captionBold },
  errorCard: {
    borderWidth: 1,
    borderRadius: radius.md,
    padding: spacing.md,
  },
  errorText: { ...typography.caption },
  loaderWrap: { paddingVertical: spacing.xxxl, alignItems: 'center', gap: spacing.sm },
  centerEmpty: { alignItems: 'center', paddingVertical: spacing.xxl },
  card: {
    borderWidth: 1,
    borderRadius: radius.lg,
    padding: spacing.lg,
    gap: spacing.md,
  },
  cardTitle: { ...typography.heading, flexShrink: 1 },
  cardHeaderWithIcon: { flexDirection: 'row', alignItems: 'center', gap: spacing.sm },
  goalHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
  },
  pctPill: {
    paddingHorizontal: spacing.sm,
    paddingVertical: 3,
    borderRadius: radius.full,
    flexShrink: 0,
  },
  pctPillText: { ...typography.micro, ...tabularNums },
  progressTrack: {
    height: 8,
    borderRadius: radius.full,
    overflow: 'hidden',
  },
  progressFill: {
    height: '100%',
    borderRadius: radius.full,
  },
  goalAmountsRow: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    gap: spacing.sm,
  },
  goalMetaBar: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    borderTopWidth: 1,
    paddingTop: spacing.sm,
    gap: spacing.sm,
  },
  kpiGrid: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: spacing.sm,
  },
  kpiCard: {
    width: '48%',
    flexGrow: 1,
    minWidth: 0,
    borderWidth: 1,
    borderRadius: radius.lg,
    padding: spacing.md,
    gap: 3,
  },
  kpiValue: { fontSize: 19, fontWeight: '700', ...tabularNums },
  chartControlsHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
  },
  toggleStrip: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    gap: spacing.sm,
  },
  segGroup: {
    flexDirection: 'row',
    borderRadius: radius.full,
    padding: 3,
  },
  segBtn: {
    paddingHorizontal: spacing.md,
    paddingVertical: 5,
    borderRadius: radius.full,
  },
  segText: { ...typography.micro },
  snapshotList: { gap: spacing.sm },
  listRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
  },
  listRowLeft: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    flex: 1,
    minWidth: 0,
  },
  listRowRight: { alignItems: 'flex-end', flexShrink: 0 },
  dot: { width: 8, height: 8, borderRadius: 4, flexShrink: 0 },
  bodyText: { ...typography.body, flexShrink: 1 },
  bodyBold: { ...typography.bodyBold, flexShrink: 1 },
  captionText: { ...typography.caption },
  microText: { ...typography.micro, ...tabularNums },
  rowAmount: { ...typography.captionBold, ...tabularNums },
  sensRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
    borderTopWidth: 1,
    paddingTop: spacing.sm,
  },
  verdictBox: {
    borderRadius: radius.md,
    padding: spacing.md,
    gap: spacing.xs,
  },
  verdictHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
  },
  verdictBadge: {
    paddingHorizontal: spacing.sm,
    paddingVertical: 2,
    borderRadius: radius.full,
  },
  verdictBadgeText: { ...typography.micro },
  sectionBlock: { gap: spacing.sm },
  sectionDivider: {
    borderTopWidth: 1,
    paddingTop: spacing.md,
    gap: spacing.sm,
  },
  subSectionLabel: { ...typography.captionBold },
  waterfallRow: {
    flexDirection: 'row',
    gap: spacing.sm,
    alignItems: 'flex-start',
  },
  stepNum: {
    width: 22,
    height: 22,
    borderRadius: 11,
    alignItems: 'center',
    justifyContent: 'center',
    marginTop: 2,
    flexShrink: 0,
  },
  stepTitleRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
  },
  insightItem: { gap: 2 },
  bulletRow: { flexDirection: 'row', gap: spacing.xs, alignItems: 'flex-start' },
  backdrop: {
    flex: 1,
    justifyContent: 'flex-end',
    backgroundColor: 'rgba(2, 6, 23, 0.72)',
  },
  sheet: {
    borderTopLeftRadius: radius.xl,
    borderTopRightRadius: radius.xl,
    maxHeight: '88%',
  },
  sheetHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: spacing.lg,
    paddingVertical: spacing.md,
  },
  sheetTitle: { ...typography.heading, flex: 1, minWidth: 0 },
  sheetBody: {
    paddingHorizontal: spacing.lg,
    paddingBottom: spacing.lg,
    gap: spacing.md,
  },
  field: { gap: 6 },
  fieldLabel: { ...typography.micro },
  input: {
    height: 42,
    borderWidth: 1,
    borderRadius: radius.sm,
    paddingHorizontal: spacing.md,
    paddingVertical: 0,
    fontSize: 15,
  },
  twoCol: { flexDirection: 'row', gap: spacing.sm },
  pillRow: { gap: spacing.xs, paddingVertical: 2 },
  chip: {
    borderWidth: 1,
    borderRadius: radius.full,
    paddingHorizontal: spacing.md,
    paddingVertical: 6,
  },
  chipText: { ...typography.micro },
  switchRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingVertical: 4,
  },
  switchLabel: { ...typography.bodyMedium },
  inlineError: { ...typography.caption },
  primaryBtn: {
    height: 44,
    borderRadius: radius.md,
    alignItems: 'center',
    justifyContent: 'center',
    marginTop: spacing.xs,
  },
  primaryBtnText: { ...typography.bodyBold, color: '#FFFFFF' },
  secondaryBtn: {
    height: 40,
    borderRadius: radius.md,
    borderWidth: 1,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: spacing.xs,
  },
  secondaryBtnText: { ...typography.captionBold },
});
