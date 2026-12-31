import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  ActivityIndicator,
  Pressable,
  RefreshControl,
  ScrollView,
  StyleSheet,
  Text,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import {
  AlertTriangle,
  ArrowDownRight,
  ArrowUpRight,
  Calendar,
  HeartPulse,
  Repeat,
  Store,
  Tag as TagIcon,
  TrendingDown,
  TrendingUp,
} from 'lucide-react-native';
import {
  formatCompactDollars,
  formatMoney,
  safeHexColor,
} from '@cashcache/core';
import type {
  BudgetForecastRow,
  CashFlowReport,
  CategoryMover,
  ReportsAnalytics,
} from '@cashcache/core';
import { BarChart } from '@/components/BarChart';
import { CardRewardsSection } from '@/components/CardRewardsSection';
import { useAuth } from '@/context/AuthContext';
import { radius, spacing, tabularNums, typography } from '@/theme';

const RANGE_OPTIONS = [
  { key: '3M', label: '3M', months: 3 },
  { key: '6M', label: '6M', months: 6 },
  { key: '1Y', label: '1Y', months: 12 },
] as const;

type RangeKey = (typeof RANGE_OPTIONS)[number]['key'];

const MONTH_SHORT = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

function formatMonthLabel(ym: string): string {
  if (/^\d{4}-\d{2}$/.test(ym)) {
    const idx = parseInt(ym.slice(5, 7), 10) - 1;
    return MONTH_SHORT[idx] ?? ym.slice(5, 7);
  }
  return ym;
}

function formatPct(val: number, signed = false): string {
  const num = Number.isFinite(val) ? val : 0;
  const prefix = signed && num > 0 ? '+' : '';
  return `${prefix}${num.toFixed(1)}%`;
}

export default function ReportsScreen() {
  const { api, colors, privacyMask } = useAuth();
  const insets = useSafeAreaInsets();

  const [range, setRange] = useState<RangeKey>('6M');
  const [topTab, setTopTab] = useState<'overview' | 'rewards'>('overview');
  const [cardRewardsEnabled, setCardRewardsEnabled] = useState(false);
  const [cashFlow, setCashFlow] = useState<CashFlowReport | null>(null);
  const [analytics, setAnalytics] = useState<ReportsAnalytics | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const selectedMonths = useMemo(
    () => RANGE_OPTIONS.find((r) => r.key === range)?.months ?? 6,
    [range]
  );

  const load = useCallback(
    async (isRefresh = false) => {
      if (isRefresh) {
        api.invalidateApiCache();
        setRefreshing(true);
      } else {
        setLoading(true);
      }
      setError(null);
      try {
        const [cfRes, anRes, rwRes] = await Promise.all([
          api.cashFlowReport(selectedMonths),
          api.reportsAnalytics(selectedMonths),
          api.getCardRewardsSettings().catch(() => null),
        ]);
        setCashFlow(cfRes);
        setAnalytics(anRes);
        if (rwRes) {
          setCardRewardsEnabled(Boolean(rwRes.enabled));
          if (!rwRes.enabled) setTopTab('overview');
        }
      } catch (e) {
        setError(e instanceof Error ? e.message : 'Unable to load reports.');
      } finally {
        setLoading(false);
        setRefreshing(false);
      }
    },
    [api, selectedMonths]
  );

  useEffect(() => {
    void load(false);
  }, [load]);

  const barItems = useMemo(
    () =>
      (cashFlow?.monthly_series ?? []).map((pt) => ({
        label: formatMonthLabel(pt.month),
        primary: Math.max(0, pt.income_cents / 100),
        secondary: Math.max(0, pt.expense_cents / 100),
      })),
    [cashFlow]
  );

  const topMovers = useMemo<CategoryMover[]>(() => {
    const list = analytics?.period_comparison.category_movers ?? [];
    return [...list].sort((a, b) => Math.abs(b.delta_cents) - Math.abs(a.delta_cents)).slice(0, 6);
  }, [analytics]);

  const forecastRows = useMemo<BudgetForecastRow[]>(
    () => analytics?.budget_forecast.categories ?? [],
    [analytics]
  );

  const health = analytics?.financial_health;
  const comparison = analytics?.period_comparison;
  const mix = analytics?.spending_mix;
  const forecast = analytics?.budget_forecast;
  const outliers = analytics?.outliers ?? [];
  const tagRollup = analytics?.tag_rollup ?? [];
  const categories = cashFlow?.spending_by_category ?? [];
  const merchants = cashFlow?.top_merchants ?? [];

  const maxMerchantCents = useMemo(
    () => Math.max(1, ...merchants.map((m) => m.amount_cents)),
    [merchants]
  );

  const formatChartDollar = useCallback(
    (v: number) => formatCompactDollars(v, { masked: privacyMask }),
    [privacyMask]
  );

  const scrollPaddingBottom = Math.max(insets.bottom, spacing.lg) + spacing.lg;

  return (
    <View style={[styles.screen, { backgroundColor: colors.bg }]}>
      <ScrollView
        contentContainerStyle={[styles.scrollContent, { paddingBottom: scrollPaddingBottom }]}
        keyboardDismissMode="on-drag"
        refreshControl={
          <RefreshControl
            refreshing={refreshing}
            onRefresh={() => void load(true)}
            tintColor={colors.primary}
          />
        }
      >
        {/* Optional Overview / Card Rewards switcher */}
        {cardRewardsEnabled ? (
          <View
            style={[
              styles.rangeRow,
              {
                backgroundColor: colors.surface,
                borderColor: colors.borderSubtle,
                alignSelf: 'flex-start',
              },
            ]}
          >
            {(['overview', 'rewards'] as const).map((tabKey) => {
              const active = topTab === tabKey;
              return (
                <Pressable
                  key={tabKey}
                  onPress={() => setTopTab(tabKey)}
                  style={[
                    styles.rangePill,
                    active ? { backgroundColor: colors.primary } : null,
                  ]}
                >
                  <Text
                    style={[
                      styles.rangePillText,
                      { color: active ? '#FFFFFF' : colors.textMuted },
                    ]}
                  >
                    {tabKey === 'overview' ? 'Overview' : 'Card Rewards'}
                  </Text>
                </Pressable>
              );
            })}
          </View>
        ) : null}

        {topTab === 'rewards' && cardRewardsEnabled ? (
          <CardRewardsSection />
        ) : (
          <>
        {/* Header & Range Picker */}
        <View style={styles.headerRow}>
          <View style={styles.headerTitleWrap}>
            <Text style={[styles.title, { color: colors.text }]} numberOfLines={1}>
              Reports
            </Text>
            {cashFlow ? (
              <Text style={[styles.subtitle, { color: colors.textSubtle }]} numberOfLines={1}>
                {cashFlow.period_start} to {cashFlow.period_end}
              </Text>
            ) : null}
          </View>
          <View style={[styles.rangeRow, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
            {RANGE_OPTIONS.map((opt) => {
              const active = range === opt.key;
              return (
                <Pressable
                  key={opt.key}
                  onPress={() => setRange(opt.key)}
                  style={[
                    styles.rangePill,
                    active ? { backgroundColor: colors.primary } : null,
                  ]}
                >
                  <Text
                    style={[
                      styles.rangePillText,
                      { color: active ? '#FFFFFF' : colors.textMuted },
                    ]}
                  >
                    {opt.label}
                  </Text>
                </Pressable>
              );
            })}
          </View>
        </View>

        {error ? (
          <View style={[styles.errorCard, { backgroundColor: colors.dangerMuted, borderColor: colors.danger }]}>
            <Text style={[styles.errorText, { color: colors.danger }]}>{error}</Text>
            <Pressable onPress={() => void load(true)} style={[styles.retryBtn, { backgroundColor: colors.danger }]}>
              <Text style={styles.retryBtnText}>Retry</Text>
            </Pressable>
          </View>
        ) : null}

        {loading && !cashFlow ? (
          <View style={styles.loaderWrap}>
            <ActivityIndicator size="large" color={colors.primary} />
            <Text style={[styles.loadingText, { color: colors.textMuted }]}>Loading analytics...</Text>
          </View>
        ) : null}

        {cashFlow ? (
          <>
            {/* Cash Flow Summary KPI Strip */}
            <View style={styles.kpiGrid}>
              <View style={[styles.kpiCard, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
                <Text style={[styles.kpiLabel, { color: colors.textSubtle }]} numberOfLines={1}>
                  Income
                </Text>
                <Text
                  style={[styles.kpiValue, { color: colors.primary }]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.68}
                >
                  {formatMoney(cashFlow.total_income_cents, 'USD', { masked: privacyMask })}
                </Text>
              </View>
              <View style={[styles.kpiCard, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
                <Text style={[styles.kpiLabel, { color: colors.textSubtle }]} numberOfLines={1}>
                  Spending
                </Text>
                <Text
                  style={[styles.kpiValue, { color: colors.danger }]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.68}
                >
                  {formatMoney(cashFlow.total_expense_cents, 'USD', { masked: privacyMask })}
                </Text>
              </View>
              <View style={[styles.kpiCard, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
                <Text style={[styles.kpiLabel, { color: colors.textSubtle }]} numberOfLines={1}>
                  Net Cash Flow
                </Text>
                <Text
                  style={[
                    styles.kpiValue,
                    { color: cashFlow.total_net_cents >= 0 ? colors.primary : colors.danger },
                  ]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.68}
                >
                  {formatMoney(cashFlow.total_net_cents, 'USD', { masked: privacyMask })}
                </Text>
              </View>
              <View style={[styles.kpiCard, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
                <Text style={[styles.kpiLabel, { color: colors.textSubtle }]} numberOfLines={1}>
                  Avg Savings Rate
                </Text>
                <Text
                  style={[
                    styles.kpiValue,
                    {
                      color:
                        cashFlow.avg_savings_rate_pct >= 20
                          ? colors.primary
                          : cashFlow.avg_savings_rate_pct >= 0
                          ? colors.warning
                          : colors.danger,
                    },
                  ]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.68}
                >
                  {privacyMask ? '•••' : formatPct(cashFlow.avg_savings_rate_pct)}
                </Text>
              </View>
            </View>

            {/* Grouped Monthly Cash Flow BarChart */}
            <View style={[styles.card, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
              <View style={styles.cardHeader}>
                <Text style={[styles.cardTitle, { color: colors.text }]}>Monthly Cash Flow</Text>
                <Text style={[styles.cardMeta, { color: colors.textSubtle }]}>
                  {selectedMonths} months
                </Text>
              </View>
              <BarChart
                items={barItems}
                primaryLabel="Income"
                secondaryLabel="Spending"
                primaryColor={colors.primary}
                secondaryColor={colors.danger}
                colors={colors}
                height={185}
                formatValue={formatChartDollar}
                emptyText="No cash flow data for this period."
              />
            </View>
          </>
        ) : null}

        {/* Financial Health Card */}
        {health ? (
          <View style={[styles.card, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
            <View style={styles.cardHeaderWithIcon}>
              <HeartPulse size={17} color={colors.primary} />
              <Text style={[styles.cardTitle, { color: colors.text }]}>Financial Health</Text>
            </View>
            <View style={styles.healthGrid}>
              <View style={[styles.healthCell, { backgroundColor: colors.surfaceAlt }]}>
                <Text style={[styles.kpiLabel, { color: colors.textSubtle }]} numberOfLines={1}>
                  Emergency Runway
                </Text>
                <Text
                  style={[
                    styles.healthValue,
                    {
                      color:
                        health.emergency_runway_months >= 6
                          ? colors.primary
                          : health.emergency_runway_months >= 3
                          ? colors.warning
                          : colors.danger,
                    },
                  ]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.68}
                >
                  {privacyMask ? '•••' : `${health.emergency_runway_months.toFixed(1)} mo`}
                </Text>
              </View>
              <View style={[styles.healthCell, { backgroundColor: colors.surfaceAlt }]}>
                <Text style={[styles.kpiLabel, { color: colors.textSubtle }]} numberOfLines={1}>
                  Debt-to-Asset
                </Text>
                <Text
                  style={[
                    styles.healthValue,
                    {
                      color:
                        health.debt_to_asset_pct <= 30
                          ? colors.primary
                          : health.debt_to_asset_pct <= 60
                          ? colors.warning
                          : colors.danger,
                    },
                  ]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.68}
                >
                  {privacyMask ? '•••' : formatPct(health.debt_to_asset_pct)}
                </Text>
              </View>
              <View style={[styles.healthCell, { backgroundColor: colors.surfaceAlt }]}>
                <Text style={[styles.kpiLabel, { color: colors.textSubtle }]} numberOfLines={1}>
                  Housing Ratio
                </Text>
                <Text
                  style={[
                    styles.healthValue,
                    {
                      color:
                        health.housing_ratio_pct <= 28
                          ? colors.primary
                          : health.housing_ratio_pct <= 36
                          ? colors.warning
                          : colors.danger,
                    },
                  ]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.68}
                >
                  {privacyMask ? '•••' : formatPct(health.housing_ratio_pct)}
                </Text>
              </View>
              <View style={[styles.healthCell, { backgroundColor: colors.surfaceAlt }]}>
                <Text style={[styles.kpiLabel, { color: colors.textSubtle }]} numberOfLines={1}>
                  Est. Years to FIRE
                </Text>
                <Text
                  style={[styles.healthValue, { color: colors.accent }]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.68}
                >
                  {privacyMask
                    ? '•••'
                    : health.estimated_years_to_fire != null && Number.isFinite(health.estimated_years_to_fire)
                    ? `${health.estimated_years_to_fire.toFixed(1)} yrs`
                    : '—'}
                </Text>
              </View>
            </View>
            <View style={styles.fireProgressWrap}>
              <View style={styles.progressLabelRow}>
                <Text style={[styles.captionText, { color: colors.textMuted }]}>FIRE Progress</Text>
                <Text style={[styles.captionBold, { color: colors.text }]}>
                  {privacyMask
                    ? '•••'
                    : `${formatPct(health.fire_progress_pct)} · Target ${formatCompactDollars(
                        health.fire_target_cents / 100
                      )}`}
                </Text>
              </View>
              <View style={[styles.progressTrack, { backgroundColor: colors.surfaceAlt }]}>
                <View
                  style={[
                    styles.progressFill,
                    {
                      backgroundColor: colors.accent,
                      width: `${Math.max(0, Math.min(100, health.fire_progress_pct))}%`,
                    },
                  ]}
                />
              </View>
            </View>
          </View>
        ) : null}

        {/* Period Comparison Card */}
        {comparison ? (
          <View style={[styles.card, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
            <View style={styles.cardHeader}>
              <Text style={[styles.cardTitle, { color: colors.text }]}>Period Comparison</Text>
              <Text style={[styles.cardMeta, { color: colors.textSubtle }]} numberOfLines={1}>
                vs {comparison.previous_start}–{comparison.previous_end}
              </Text>
            </View>
            <View style={styles.deltaRow}>
              <View style={[styles.deltaCell, { backgroundColor: colors.surfaceAlt }]}>
                <Text style={[styles.kpiLabel, { color: colors.textSubtle }]} numberOfLines={1}>
                  Income Δ
                </Text>
                <View style={styles.deltaValueRow}>
                  {comparison.income_delta_cents >= 0 ? (
                    <ArrowUpRight size={13} color={colors.primary} />
                  ) : (
                    <ArrowDownRight size={13} color={colors.danger} />
                  )}
                  <Text
                    style={[
                      styles.deltaValue,
                      { color: comparison.income_delta_cents >= 0 ? colors.primary : colors.danger },
                    ]}
                    numberOfLines={1}
                    adjustsFontSizeToFit
                    minimumFontScale={0.68}
                  >
                    {formatCompactDollars(comparison.income_delta_cents / 100, { masked: privacyMask })}
                  </Text>
                </View>
                <Text style={[styles.microText, { color: colors.textSubtle }]} numberOfLines={1}>
                  {privacyMask ? '•••' : formatPct(comparison.income_delta_pct, true)}
                </Text>
              </View>

              <View style={[styles.deltaCell, { backgroundColor: colors.surfaceAlt }]}>
                <Text style={[styles.kpiLabel, { color: colors.textSubtle }]} numberOfLines={1}>
                  Expense Δ
                </Text>
                <View style={styles.deltaValueRow}>
                  {comparison.expense_delta_cents <= 0 ? (
                    <ArrowDownRight size={13} color={colors.primary} />
                  ) : (
                    <ArrowUpRight size={13} color={colors.danger} />
                  )}
                  <Text
                    style={[
                      styles.deltaValue,
                      { color: comparison.expense_delta_cents <= 0 ? colors.primary : colors.danger },
                    ]}
                    numberOfLines={1}
                    adjustsFontSizeToFit
                    minimumFontScale={0.68}
                  >
                    {formatCompactDollars(comparison.expense_delta_cents / 100, { masked: privacyMask })}
                  </Text>
                </View>
                <Text style={[styles.microText, { color: colors.textSubtle }]} numberOfLines={1}>
                  {privacyMask ? '•••' : formatPct(comparison.expense_delta_pct, true)}
                </Text>
              </View>

              <View style={[styles.deltaCell, { backgroundColor: colors.surfaceAlt }]}>
                <Text style={[styles.kpiLabel, { color: colors.textSubtle }]} numberOfLines={1}>
                  Net Δ
                </Text>
                <View style={styles.deltaValueRow}>
                  {comparison.net_delta_cents >= 0 ? (
                    <TrendingUp size={13} color={colors.primary} />
                  ) : (
                    <TrendingDown size={13} color={colors.danger} />
                  )}
                  <Text
                    style={[
                      styles.deltaValue,
                      { color: comparison.net_delta_cents >= 0 ? colors.primary : colors.danger },
                    ]}
                    numberOfLines={1}
                    adjustsFontSizeToFit
                    minimumFontScale={0.68}
                  >
                    {formatCompactDollars(comparison.net_delta_cents / 100, { masked: privacyMask })}
                  </Text>
                </View>
                <Text style={[styles.microText, { color: colors.textSubtle }]} numberOfLines={1}>
                  {comparison.net_delta_cents >= 0 ? 'Improved' : 'Tighter'}
                </Text>
              </View>
            </View>

            {topMovers.length > 0 ? (
              <View style={[styles.sectionDivider, { borderTopColor: colors.borderSubtle }]}>
                <Text style={[styles.subSectionLabel, { color: colors.textMuted }]}>
                  Top Category Movers
                </Text>
                {topMovers.map((mv) => {
                  const up = mv.delta_cents > 0;
                  const dotColor = safeHexColor(mv.category_color, colors.accent);
                  return (
                    <View key={mv.category_id} style={styles.listRow}>
                      <View style={styles.listRowLeft}>
                        <View style={[styles.dot, { backgroundColor: dotColor }]} />
                        <View style={styles.flexMin}>
                          <Text style={[styles.rowTitle, { color: colors.text }]} numberOfLines={1}>
                            {mv.category_name}
                          </Text>
                          <Text style={[styles.microText, { color: colors.textSubtle }]} numberOfLines={1}>
                            {formatMoney(mv.previous_cents, 'USD', { masked: privacyMask })} →{' '}
                            {formatMoney(mv.current_cents, 'USD', { masked: privacyMask })}
                          </Text>
                        </View>
                      </View>
                      <View style={styles.listRowRight}>
                        <Text
                          style={[
                            styles.rowAmount,
                            { color: up ? colors.danger : colors.primary },
                          ]}
                          numberOfLines={1}
                        >
                          {up ? '+' : ''}
                          {formatMoney(mv.delta_cents, 'USD', { masked: privacyMask })}
                        </Text>
                        <Text style={[styles.microText, { color: colors.textSubtle }]}>
                          {privacyMask ? '•••' : formatPct(mv.delta_pct, true)}
                        </Text>
                      </View>
                    </View>
                  );
                })}
              </View>
            ) : null}
          </View>
        ) : null}

        {/* Spending by Category */}
        {categories.length > 0 ? (
          <View style={[styles.card, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
            <View style={styles.cardHeader}>
              <Text style={[styles.cardTitle, { color: colors.text }]}>Spending by Category</Text>
              <Text style={[styles.cardMeta, { color: colors.textSubtle }]}>
                {categories.length} categories
              </Text>
            </View>
            <View style={styles.stackGap}>
              {categories.slice(0, 12).map((cat) => {
                const barColor = safeHexColor(cat.category_color, colors.primary);
                const pct = Math.max(0, Math.min(100, cat.pct));
                return (
                  <View key={cat.category_id} style={styles.barRowWrap}>
                    <View style={styles.progressLabelRow}>
                      <View style={styles.listRowLeft}>
                        <View style={[styles.dot, { backgroundColor: barColor }]} />
                        <Text style={[styles.rowTitle, { color: colors.text }]} numberOfLines={1}>
                          {cat.category_name}
                        </Text>
                      </View>
                      <View style={styles.inlineNumbers}>
                        <Text style={[styles.rowAmount, { color: colors.text }]} numberOfLines={1}>
                          {formatMoney(cat.amount_cents, 'USD', { masked: privacyMask })}
                        </Text>
                        <Text style={[styles.pctBadgeText, { color: colors.textSubtle }]}>
                          {privacyMask ? '••' : `${cat.pct.toFixed(1)}%`}
                        </Text>
                      </View>
                    </View>
                    <View style={[styles.progressTrack, { backgroundColor: colors.surfaceAlt }]}>
                      <View style={[styles.progressFill, { backgroundColor: barColor, width: `${pct}%` }]} />
                    </View>
                    <Text style={[styles.microText, { color: colors.textSubtle }]}>
                      Avg {formatMoney(cat.avg_monthly_cents, 'USD', { masked: privacyMask })} / mo
                    </Text>
                  </View>
                );
              })}
            </View>
          </View>
        ) : null}

        {/* Top Merchants */}
        {merchants.length > 0 ? (
          <View style={[styles.card, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
            <View style={styles.cardHeaderWithIcon}>
              <Store size={17} color={colors.info} />
              <Text style={[styles.cardTitle, { color: colors.text }]}>Top Merchants</Text>
            </View>
            <View style={styles.stackGap}>
              {merchants.slice(0, 10).map((m, idx) => {
                const widthPct = Math.max(4, Math.min(100, (m.amount_cents / maxMerchantCents) * 100));
                return (
                  <View key={`${m.merchant}-${idx}`} style={styles.barRowWrap}>
                    <View style={styles.progressLabelRow}>
                      <View style={styles.listRowLeft}>
                        <Text style={[styles.rankText, { color: colors.textSubtle }]}>{idx + 1}.</Text>
                        <Text style={[styles.rowTitle, { color: colors.text }]} numberOfLines={1}>
                          {m.merchant || 'Unknown'}
                        </Text>
                      </View>
                      <Text style={[styles.rowAmount, { color: colors.text }]} numberOfLines={1}>
                        {formatMoney(m.amount_cents, 'USD', { masked: privacyMask })}
                      </Text>
                    </View>
                    <View style={[styles.miniTrack, { backgroundColor: colors.surfaceAlt }]}>
                      <View
                        style={[
                          styles.miniFill,
                          { backgroundColor: colors.info, width: `${widthPct}%` },
                        ]}
                      />
                    </View>
                    <Text style={[styles.microText, { color: colors.textSubtle }]}>
                      {m.count} {m.count === 1 ? 'transaction' : 'transactions'}
                    </Text>
                  </View>
                );
              })}
            </View>
          </View>
        ) : null}

        {/* Fixed vs Discretionary Spending Mix + Subscriptions */}
        {mix ? (
          <View style={[styles.card, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
            <View style={styles.cardHeaderWithIcon}>
              <Repeat size={17} color={colors.warning} />
              <Text style={[styles.cardTitle, { color: colors.text }]}>Fixed vs Discretionary</Text>
            </View>
            <View style={[styles.stackedBar, { backgroundColor: colors.surfaceAlt }]}>
              <View
                style={{
                  flex: Math.max(0.01, mix.fixed_pct),
                  backgroundColor: colors.info,
                  height: '100%',
                }}
              />
              <View
                style={{
                  flex: Math.max(0.01, mix.discretionary_pct),
                  backgroundColor: colors.accent,
                  height: '100%',
                }}
              />
            </View>
            <View style={styles.mixLegendRow}>
              <View style={styles.mixLegendCol}>
                <View style={styles.listRowLeft}>
                  <View style={[styles.dot, { backgroundColor: colors.info }]} />
                  <Text style={[styles.captionText, { color: colors.textMuted }]}>
                    Fixed ({privacyMask ? '••' : formatPct(mix.fixed_pct)})
                  </Text>
                </View>
                <Text
                  style={[styles.mixAmount, { color: colors.text }]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.68}
                >
                  {formatMoney(mix.fixed_cents, 'USD', { masked: privacyMask })}
                </Text>
              </View>
              <View style={styles.mixLegendCol}>
                <View style={styles.listRowLeft}>
                  <View style={[styles.dot, { backgroundColor: colors.accent }]} />
                  <Text style={[styles.captionText, { color: colors.textMuted }]}>
                    Discretionary ({privacyMask ? '••' : formatPct(mix.discretionary_pct)})
                  </Text>
                </View>
                <Text
                  style={[styles.mixAmount, { color: colors.text }]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.68}
                >
                  {formatMoney(mix.discretionary_cents, 'USD', { masked: privacyMask })}
                </Text>
              </View>
            </View>

            <View style={[styles.recurringSummaryBar, { backgroundColor: colors.surfaceAlt }]}>
              <View style={styles.flexMin}>
                <Text style={[styles.microText, { color: colors.textSubtle }]}>Recurring / mo</Text>
                <Text
                  style={[styles.rowAmount, { color: colors.text }]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.68}
                >
                  {formatMoney(mix.monthly_recurring_cents, 'USD', { masked: privacyMask })}
                </Text>
              </View>
              <View style={[styles.flexMin, { alignItems: 'flex-end' }]}>
                <Text style={[styles.microText, { color: colors.textSubtle }]}>Annualized</Text>
                <Text
                  style={[styles.rowAmount, { color: colors.text }]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.68}
                >
                  {formatMoney(mix.annualized_recurring_cents, 'USD', { masked: privacyMask })}
                </Text>
              </View>
            </View>

            {mix.subscriptions.length > 0 ? (
              <View style={[styles.sectionDivider, { borderTopColor: colors.borderSubtle }]}>
                <Text style={[styles.subSectionLabel, { color: colors.textMuted }]}>
                  Active Subscriptions ({mix.subscriptions.length})
                </Text>
                {mix.subscriptions.slice(0, 10).map((sub) => (
                  <View key={sub.rule_id} style={styles.listRow}>
                    <View style={styles.flexMin}>
                      <Text style={[styles.rowTitle, { color: colors.text }]} numberOfLines={1}>
                        {sub.name}
                      </Text>
                      <Text style={[styles.microText, { color: colors.textSubtle }]} numberOfLines={1}>
                        {sub.frequency} · {sub.account_name} · Next {sub.next_due_date}
                      </Text>
                    </View>
                    <View style={styles.listRowRight}>
                      <Text style={[styles.rowAmount, { color: colors.text }]} numberOfLines={1}>
                        {formatMoney(sub.monthly_equiv_cents, 'USD', { masked: privacyMask })}/mo
                      </Text>
                      <Text style={[styles.microText, { color: colors.textSubtle }]}>
                        {formatMoney(sub.annualized_cents, 'USD', { masked: privacyMask })}/yr
                      </Text>
                    </View>
                  </View>
                ))}
              </View>
            ) : null}
          </View>
        ) : null}

        {/* Budget Forecast */}
        {forecast && forecastRows.length > 0 ? (
          <View style={[styles.card, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
            <View style={styles.cardHeaderWithIcon}>
              <Calendar size={17} color={colors.accent} />
              <Text style={[styles.cardTitle, { color: colors.text }]}>Budget Forecast</Text>
              <Text style={[styles.cardMeta, { color: colors.textSubtle, marginLeft: 'auto' }]}>
                {forecast.month} · Day {forecast.days_elapsed}/{forecast.days_in_month}
              </Text>
            </View>
            <View style={[styles.recurringSummaryBar, { backgroundColor: colors.surfaceAlt, marginBottom: spacing.sm }]}>
              <View style={styles.flexMin}>
                <Text style={[styles.microText, { color: colors.textSubtle }]}>Budgeted</Text>
                <Text
                  style={[styles.rowAmount, { color: colors.text }]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.68}
                >
                  {formatCompactDollars(forecast.total_budgeted_cents / 100, { masked: privacyMask })}
                </Text>
              </View>
              <View style={[styles.flexMin, { alignItems: 'center' }]}>
                <Text style={[styles.microText, { color: colors.textSubtle }]}>Projected</Text>
                <Text
                  style={[styles.rowAmount, { color: colors.text }]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.68}
                >
                  {formatCompactDollars(forecast.total_projected_cents / 100, { masked: privacyMask })}
                </Text>
              </View>
              <View style={[styles.flexMin, { alignItems: 'flex-end' }]}>
                <Text style={[styles.microText, { color: colors.textSubtle }]}>Variance</Text>
                <Text
                  style={[
                    styles.rowAmount,
                    { color: forecast.total_variance_cents >= 0 ? colors.primary : colors.danger },
                  ]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.68}
                >
                  {formatCompactDollars(forecast.total_variance_cents / 100, { masked: privacyMask })}
                </Text>
              </View>
            </View>
            <View style={styles.stackGap}>
              {forecastRows.slice(0, 10).map((row) => {
                const statusColor =
                  row.status === 'over'
                    ? colors.danger
                    : row.status === 'at_risk'
                    ? colors.warning
                    : colors.primary;
                const statusLabel =
                  row.status === 'over'
                    ? 'Over'
                    : row.status === 'at_risk'
                    ? 'At Risk'
                    : 'On Track';
                const statusBg =
                  row.status === 'over'
                    ? colors.dangerMuted
                    : row.status === 'at_risk'
                    ? colors.warningMuted
                    : colors.primaryMuted;
                const ratio =
                  row.budgeted_cents > 0
                    ? Math.min(100, Math.max(0, (row.projected_cents / row.budgeted_cents) * 100))
                    : 0;
                return (
                  <View key={row.category_id} style={styles.barRowWrap}>
                    <View style={styles.progressLabelRow}>
                      <View style={styles.listRowLeft}>
                        <View
                          style={[
                            styles.dot,
                            { backgroundColor: safeHexColor(row.category_color, colors.accent) },
                          ]}
                        />
                        <Text style={[styles.rowTitle, { color: colors.text }]} numberOfLines={1}>
                          {row.category_name}
                        </Text>
                      </View>
                      <View style={[styles.statusBadge, { backgroundColor: statusBg }]}>
                        <Text style={[styles.statusBadgeText, { color: statusColor }]}>{statusLabel}</Text>
                      </View>
                    </View>
                    <View style={[styles.miniTrack, { backgroundColor: colors.surfaceAlt }]}>
                      <View style={[styles.miniFill, { backgroundColor: statusColor, width: `${ratio}%` }]} />
                    </View>
                    <Text style={[styles.microText, { color: colors.textSubtle }]} numberOfLines={1}>
                      Spent {formatMoney(row.spent_cents, 'USD', { masked: privacyMask })} · Proj{' '}
                      {formatMoney(row.projected_cents, 'USD', { masked: privacyMask })} /{' '}
                      {formatMoney(row.budgeted_cents, 'USD', { masked: privacyMask })}
                    </Text>
                  </View>
                );
              })}
            </View>
          </View>
        ) : null}

        {/* Spending Outliers */}
        {outliers.length > 0 ? (
          <View style={[styles.card, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
            <View style={styles.cardHeaderWithIcon}>
              <AlertTriangle size={17} color={colors.warning} />
              <Text style={[styles.cardTitle, { color: colors.text }]}>Spending Outliers</Text>
            </View>
            {outliers.slice(0, 8).map((o) => (
              <View key={o.transaction_id} style={styles.listRow}>
                <View style={styles.flexMin}>
                  <Text style={[styles.rowTitle, { color: colors.text }]} numberOfLines={1}>
                    {o.display_name}
                  </Text>
                  <Text style={[styles.microText, { color: colors.textSubtle }]} numberOfLines={1}>
                    {o.date} · {o.category_name || 'Uncategorized'} · {o.account_name}
                  </Text>
                </View>
                <View style={styles.listRowRight}>
                  <Text style={[styles.rowAmount, { color: colors.warning }]} numberOfLines={1}>
                    {formatMoney(o.amount_cents, 'USD', { masked: privacyMask })}
                  </Text>
                  <Text style={[styles.microText, { color: colors.textSubtle }]}>
                    {o.ratio.toFixed(1)}× avg
                  </Text>
                </View>
              </View>
            ))}
          </View>
        ) : null}

        {/* Tag Rollup */}
        {tagRollup.length > 0 ? (
          <View style={[styles.card, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
            <View style={styles.cardHeaderWithIcon}>
              <TagIcon size={17} color={colors.primary} />
              <Text style={[styles.cardTitle, { color: colors.text }]}>Tag Rollup</Text>
            </View>
            {tagRollup.map((t) => {
              const tColor = safeHexColor(t.tag_color, colors.accent);
              return (
                <View key={t.tag_id} style={styles.listRow}>
                  <View style={styles.listRowLeft}>
                    <View style={[styles.dot, { backgroundColor: tColor }]} />
                    <View style={styles.flexMin}>
                      <Text style={[styles.rowTitle, { color: colors.text }]} numberOfLines={1}>
                        {t.tag_name}
                      </Text>
                      <Text style={[styles.microText, { color: colors.textSubtle }]}>
                        {t.tx_count} {t.tx_count === 1 ? 'tx' : 'txns'} · In{' '}
                        {formatCompactDollars(t.income_cents / 100, { masked: privacyMask })} · Out{' '}
                        {formatCompactDollars(t.expense_cents / 100, { masked: privacyMask })}
                      </Text>
                    </View>
                  </View>
                  <Text
                    style={[
                      styles.rowAmount,
                      { color: t.net_cents >= 0 ? colors.primary : colors.danger },
                    ]}
                    numberOfLines={1}
                  >
                    {formatMoney(t.net_cents, 'USD', { masked: privacyMask })}
                  </Text>
                </View>
              );
            })}
          </View>
        ) : null}
          </>
        )}
      </ScrollView>
    </View>
  );
}

const styles = StyleSheet.create({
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
  headerTitleWrap: { flex: 1, minWidth: 0 },
  title: { ...typography.title },
  subtitle: { ...typography.micro, marginTop: 2 },
  rangeRow: {
    flexDirection: 'row',
    borderRadius: radius.full,
    borderWidth: 1,
    padding: 3,
    flexShrink: 0,
  },
  rangePill: {
    paddingHorizontal: spacing.md,
    paddingVertical: 5,
    borderRadius: radius.full,
  },
  rangePillText: { ...typography.micro },
  errorCard: {
    borderWidth: 1,
    borderRadius: radius.md,
    padding: spacing.md,
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
  },
  errorText: { ...typography.caption, flex: 1, minWidth: 0 },
  retryBtn: {
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.xs,
    borderRadius: radius.sm,
    flexShrink: 0,
  },
  retryBtnText: { ...typography.captionBold, color: '#FFFFFF' },
  loaderWrap: { paddingVertical: spacing.xxxl, alignItems: 'center', gap: spacing.sm },
  loadingText: { ...typography.caption },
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
    gap: 4,
  },
  kpiLabel: { ...typography.micro },
  kpiValue: { fontSize: 19, fontWeight: '700', ...tabularNums },
  card: {
    borderWidth: 1,
    borderRadius: radius.lg,
    padding: spacing.lg,
    gap: spacing.md,
  },
  cardHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
  },
  cardHeaderWithIcon: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
  },
  cardTitle: { ...typography.heading, flexShrink: 1 },
  cardMeta: { ...typography.micro, flexShrink: 1 },
  healthGrid: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: spacing.sm,
  },
  healthCell: {
    width: '48%',
    flexGrow: 1,
    minWidth: 0,
    borderRadius: radius.md,
    padding: spacing.md,
    gap: 4,
  },
  healthValue: { fontSize: 18, fontWeight: '700', ...tabularNums },
  fireProgressWrap: { gap: spacing.xs },
  progressLabelRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
  },
  progressTrack: {
    height: 8,
    borderRadius: radius.full,
    overflow: 'hidden',
  },
  progressFill: {
    height: '100%',
    borderRadius: radius.full,
  },
  miniTrack: {
    height: 5,
    borderRadius: radius.full,
    overflow: 'hidden',
  },
  miniFill: {
    height: '100%',
    borderRadius: radius.full,
  },
  captionText: { ...typography.caption },
  captionBold: { ...typography.captionBold, ...tabularNums },
  microText: { ...typography.micro, ...tabularNums },
  deltaRow: {
    flexDirection: 'row',
    gap: spacing.sm,
  },
  deltaCell: {
    flex: 1,
    minWidth: 0,
    borderRadius: radius.md,
    padding: spacing.sm,
    gap: 2,
  },
  deltaValueRow: { flexDirection: 'row', alignItems: 'center', gap: 2 },
  deltaValue: { fontSize: 14, fontWeight: '700', flexShrink: 1, ...tabularNums },
  sectionDivider: {
    borderTopWidth: 1,
    paddingTop: spacing.md,
    gap: spacing.sm,
  },
  subSectionLabel: { ...typography.captionBold },
  listRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
    paddingVertical: 4,
  },
  listRowLeft: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    flex: 1,
    minWidth: 0,
  },
  listRowRight: { alignItems: 'flex-end', flexShrink: 0 },
  flexMin: { flex: 1, minWidth: 0 },
  dot: { width: 8, height: 8, borderRadius: 4, flexShrink: 0 },
  rowTitle: { ...typography.bodyMedium, flexShrink: 1 },
  rowAmount: { ...typography.captionBold, ...tabularNums },
  stackGap: { gap: spacing.md },
  barRowWrap: { gap: 4 },
  inlineNumbers: { flexDirection: 'row', alignItems: 'center', gap: spacing.xs, flexShrink: 0 },
  pctBadgeText: { ...typography.micro, minWidth: 38, textAlign: 'right', ...tabularNums },
  rankText: { ...typography.captionBold, width: 18, ...tabularNums },
  stackedBar: {
    height: 12,
    borderRadius: radius.full,
    overflow: 'hidden',
    flexDirection: 'row',
  },
  mixLegendRow: {
    flexDirection: 'row',
    gap: spacing.md,
  },
  mixLegendCol: { flex: 1, minWidth: 0, gap: 2 },
  mixAmount: { fontSize: 17, fontWeight: '700', ...tabularNums },
  recurringSummaryBar: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
    borderRadius: radius.md,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm,
  },
  statusBadge: {
    paddingHorizontal: spacing.sm,
    paddingVertical: 2,
    borderRadius: radius.full,
    flexShrink: 0,
  },
  statusBadgeText: { ...typography.micro },
});
