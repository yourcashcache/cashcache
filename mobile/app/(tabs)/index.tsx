import React, { useCallback, useEffect, useState } from 'react';
import {
  ActivityIndicator,
  Alert,
  Modal,
  Pressable,
  RefreshControl,
  ScrollView,
  StyleSheet,
  Switch,
  Text,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { useRouter, type Href } from 'expo-router';
import {
  AlertCircle,
  AlertTriangle,
  ArrowDown,
  ArrowUp,
  CalendarClock,
  ChevronRight,
  LayoutGrid,
  Link2Off,
  RotateCcw,
  Tag as TagIcon,
  TrendingDown,
  TrendingUp,
  Wallet,
  X,
} from 'lucide-react-native';
import {
  DASHBOARD_WIDGET_LABELS,
  DEFAULT_DASHBOARD_WIDGETS,
  formatDateHeading,
  formatMoney,
  normalizeDashboardLayout,
  safeHexColor,
} from '@cashcache/core';
import type {
  CategoryGroup,
  CFOBriefing,
  DashboardSummary,
  DashboardWidgetID,
  DashboardWidgetPref,
  MonthlyBudgetSummary,
  OnboardingStatus,
  Tag,
  Transaction,
} from '@cashcache/core';
import { useAuth } from '@/context/AuthContext';
import { TransactionEditSheet } from '@/components/TransactionEditSheet';
import { radius, spacing, tabularNums, typography } from '@/theme';

function currentMonthKey(): string {
  return new Date().toISOString().slice(0, 7);
}

function missingInfoHref(actionKind: string): string {
  switch (actionKind) {
    case 'tax_profile':
      return '/(tabs)/settings';
    case 'investments_holdings':
    case 'investments_targets':
    case 'investments_fees':
      return '/(tabs)/investments';
    case 'goals_retirement':
      return '/(tabs)/goals';
    case 'accounts':
      return '/(tabs)/accounts';
    case 'settings':
    default:
      return '/(tabs)/settings';
  }
}

export default function HomeScreen() {
  const { api, colors, privacyMask, user } = useAuth();
  const router = useRouter();
  const insets = useSafeAreaInsets();

  const [dashboard, setDashboard] = useState<DashboardSummary | null>(null);
  const [budget, setBudget] = useState<MonthlyBudgetSummary | null>(null);
  const [categoryGroups, setCategoryGroups] = useState<CategoryGroup[]>([]);
  const [tags, setTags] = useState<Tag[]>([]);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [selectedTxn, setSelectedTxn] = useState<Transaction | null>(null);
  const [cfoBriefing, setCfoBriefing] = useState<CFOBriefing | null>(null);
  const [onboarding, setOnboarding] = useState<OnboardingStatus | null>(null);
  const [layoutWidgets, setLayoutWidgets] = useState<DashboardWidgetPref[]>(
    DEFAULT_DASHBOARD_WIDGETS.map((w) => ({ ...w }))
  );
  const [customizeOpen, setCustomizeOpen] = useState(false);
  const [updatingAlertRuleId, setUpdatingAlertRuleId] = useState<string | null>(null);

  useEffect(() => {
    void Promise.all([
      api.getCFOBriefing().then(setCfoBriefing).catch(() => {}),
      api.getOnboardingStatus().then(setOnboarding).catch(() => {}),
    ]);
  }, [api]);

  const persistLayout = useCallback(
    (next: DashboardWidgetPref[]) => {
      setLayoutWidgets(next);
      void api.saveDashboardLayout({ widgets: next }).catch(() => {});
    },
    [api]
  );

  const moveWidget = useCallback(
    (idx: number, delta: -1 | 1) => {
      const target = idx + delta;
      if (target < 0 || target >= layoutWidgets.length) return;
      const next = [...layoutWidgets];
      const [item] = next.splice(idx, 1);
      next.splice(target, 0, item);
      persistLayout(next);
    },
    [layoutWidgets, persistLayout]
  );

  const toggleWidget = useCallback(
    (idx: number) => {
      const current = layoutWidgets[idx];
      if (!current) return;
      const visibleCount = layoutWidgets.filter((w) => w.visible).length;
      if (current.visible && visibleCount <= 1) return;
      const next = layoutWidgets.map((w, i) =>
        i === idx ? { ...w, visible: !w.visible } : w
      );
      persistLayout(next);
    },
    [layoutWidgets, persistLayout]
  );

  const resetLayout = useCallback(() => {
    persistLayout(DEFAULT_DASHBOARD_WIDGETS.map((w) => ({ ...w })));
  }, [persistLayout]);

  const loadData = useCallback(
    async (isRefresh = false) => {
      if (isRefresh) {
        api.invalidateApiCache();
        setRefreshing(true);
      } else {
        setLoading(true);
      }
      setError(null);
      try {
        const [dashRes, budgetRes, catRes, tagRes, layoutRes] = await Promise.all([
          api.dashboard(),
          api.getBudgets(currentMonthKey()).catch(() => null),
          api.listCategories().catch(() => ({ groups: [] })),
          api.listTags().catch(() => ({ tags: [] })),
          api.getDashboardLayout().catch(() => null),
        ]);
        setDashboard(dashRes);
        setBudget(budgetRes);
        setCategoryGroups(catRes.groups);
        setTags(tagRes.tags);
        if (layoutRes) {
          setLayoutWidgets(normalizeDashboardLayout(layoutRes.layout));
        }
      } catch (e) {
        setError(e instanceof Error ? e.message : 'Unable to load dashboard.');
      } finally {
        setLoading(false);
        setRefreshing(false);
      }
    },
    [api]
  );

  useEffect(() => {
    void loadData(false);
  }, [loadData]);

  const budgetProgress =
    budget && budget.total_budgeted_cents > 0
      ? Math.min(100, Math.round((budget.total_spent_cents / budget.total_budgeted_cents) * 100))
      : 0;

  return (
    <View style={[styles.safe, { backgroundColor: colors.bg }]}>
      <ScrollView
        contentContainerStyle={[
          styles.scrollContent,
          { paddingBottom: Math.max(insets.bottom, spacing.lg) + spacing.lg },
        ]}
        keyboardDismissMode="on-drag"
        refreshControl={
          <RefreshControl
            refreshing={refreshing}
            onRefresh={() => void loadData(true)}
            tintColor={colors.primaryBright}
          />
        }
      >
        {/* Subtle greeting + Customize */}
        <View style={styles.greetingRow}>
          <Text style={[styles.greeting, { color: colors.textMuted }]} numberOfLines={1}>
            {user ? `Welcome back, ${user.username}` : 'Overview'}
          </Text>
          <Pressable
            onPress={() => setCustomizeOpen(true)}
            accessibilityLabel="Customize dashboard layout"
            style={[
              styles.customizeBtn,
              { backgroundColor: colors.surface, borderColor: colors.border },
            ]}
          >
            <LayoutGrid size={13} color={colors.textMuted} />
            <Text style={[styles.customizeBtnText, { color: colors.textMuted }]}>
              Customize
            </Text>
          </Pressable>
        </View>

        {loading && !dashboard ? (
          <View style={styles.center}>
            <ActivityIndicator size="large" color={colors.primaryBright} />
          </View>
        ) : error && !dashboard ? (
          <View style={[styles.card, { backgroundColor: colors.dangerMuted, borderColor: colors.danger }]}>
            <Text style={[styles.errorText, { color: colors.danger }]}>{error}</Text>
            <Pressable
              onPress={() => void loadData(true)}
              style={[styles.retryBtn, { backgroundColor: colors.surface }]}
            >
              <Text style={[styles.retryText, { color: colors.text }]}>Retry</Text>
            </Pressable>
          </View>
        ) : dashboard ? (
          <>
            {/* Unhealthy connections banner */}
            {dashboard.unhealthy_connections > 0 ? (
              <Pressable
                onPress={() => router.replace('/(tabs)/connections' as Href)}
                style={[
                  styles.connBanner,
                  { backgroundColor: colors.dangerMuted, borderColor: colors.danger },
                ]}
              >
                <Link2Off size={16} color={colors.danger} />
                <Text style={[styles.connBannerText, { color: colors.text }]} numberOfLines={2}>
                  {dashboard.unhealthy_connections} bank connection
                  {dashboard.unhealthy_connections === 1 ? ' needs' : 's need'} attention.
                  Tap to reconnect.
                </Text>
                <ChevronRight size={16} color={colors.danger} />
              </Pressable>
            ) : null}

            {/* Demo Mode Banner */}
            {onboarding?.has_demo_data ? (
              <View
                style={[
                  styles.card,
                  { backgroundColor: colors.accentMuted, borderColor: colors.accent },
                ]}
              >
                <View style={{ flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center' }}>
                  <Text style={[styles.attentionTitle, { color: colors.text }]}>
                    Demo Household Active
                  </Text>
                  <Pressable
                    onPress={() => {
                      void api
                        .clearDemoData()
                        .then(() => {
                          setOnboarding({ account_count: 0, completed: false, has_demo_data: false });
                          void loadData(true);
                        })
                        .catch(() => {});
                    }}
                  >
                    <Text style={[styles.attentionTitle, { color: colors.accent }]}>Clear</Text>
                  </Pressable>
                </View>
              </View>
            ) : null}

            {/* User-ordered customizable widgets */}
            {layoutWidgets
              .filter((w) => w.visible)
              .map((pref) => {
                const renderWidget = (id: DashboardWidgetID) => {
                  switch (id) {
                    case 'kpis':
                      return (
                        <Pressable
                          key={id}
                          onPress={() => router.push('/(tabs)/networth')}
                          style={[
                            styles.heroCard,
                            { backgroundColor: colors.surface, borderColor: colors.border },
                          ]}
                        >
                          <View style={styles.heroTop}>
                            <Text style={[styles.heroLabel, { color: colors.textMuted }]} numberOfLines={1}>
                              Net Worth
                            </Text>
                            <ChevronRight size={18} color={colors.textSubtle} />
                          </View>
                          <Text
                            style={[styles.heroValue, { color: colors.text }]}
                            numberOfLines={1}
                            adjustsFontSizeToFit
                            minimumFontScale={0.68}
                          >
                            {formatMoney(dashboard.net_worth_cents, 'USD', { masked: privacyMask })}
                          </Text>
                          <View style={styles.heroStats}>
                            <View style={styles.heroStatItem}>
                              <Text style={[styles.statLabel, { color: colors.textSubtle }]}>Assets</Text>
                              <Text
                                style={[styles.statValue, { color: colors.primaryBright }]}
                                numberOfLines={1}
                                adjustsFontSizeToFit
                                minimumFontScale={0.68}
                              >
                                {formatMoney(dashboard.total_assets_cents, 'USD', { masked: privacyMask })}
                              </Text>
                            </View>
                            <View style={styles.heroStatItem}>
                              <Text style={[styles.statLabel, { color: colors.textSubtle }]}>Liabilities</Text>
                              <Text
                                style={[styles.statValue, { color: colors.danger }]}
                                numberOfLines={1}
                                adjustsFontSizeToFit
                                minimumFontScale={0.68}
                              >
                                {formatMoney(dashboard.total_liabilities_cents, 'USD', { masked: privacyMask })}
                              </Text>
                            </View>
                            <View style={styles.heroStatItem}>
                              <Text style={[styles.statLabel, { color: colors.textSubtle }]}>30d Cash</Text>
                              <Text
                                style={[styles.statValue, { color: colors.info }]}
                                numberOfLines={1}
                                adjustsFontSizeToFit
                                minimumFontScale={0.68}
                              >
                                {formatMoney(dashboard.projected_30d_cash_cents, 'USD', {
                                  masked: privacyMask,
                                })}
                              </Text>
                            </View>
                          </View>
                        </Pressable>
                      );

                    case 'cashflow':
                      return (
                        <View key={id} style={styles.widgetGroup}>
                          <View style={styles.rowCards}>
                            <View
                              style={[
                                styles.halfCard,
                                { backgroundColor: colors.surface, borderColor: colors.border },
                              ]}
                            >
                              <View style={styles.halfHeader}>
                                <TrendingUp size={15} color={colors.primaryBright} />
                                <Text style={[styles.halfLabel, { color: colors.textMuted }]}>Income</Text>
                              </View>
                              <Text
                                style={[styles.halfValue, { color: colors.primaryBright }]}
                                numberOfLines={1}
                                adjustsFontSizeToFit
                                minimumFontScale={0.68}
                              >
                                {formatMoney(dashboard.monthly_income_cents, 'USD', { masked: privacyMask })}
                              </Text>
                            </View>
                            <View
                              style={[
                                styles.halfCard,
                                { backgroundColor: colors.surface, borderColor: colors.border },
                              ]}
                            >
                              <View style={styles.halfHeader}>
                                <TrendingDown size={15} color={colors.danger} />
                                <Text style={[styles.halfLabel, { color: colors.textMuted }]}>Spending</Text>
                              </View>
                              <Text
                                style={[styles.halfValue, { color: colors.text }]}
                                numberOfLines={1}
                                adjustsFontSizeToFit
                                minimumFontScale={0.68}
                              >
                                {formatMoney(dashboard.monthly_expense_cents, 'USD', { masked: privacyMask })}
                              </Text>
                            </View>
                          </View>
                          {budget ? (
                            <Pressable
                              onPress={() => router.push('/(tabs)/budgets')}
                              style={[
                                styles.card,
                                { backgroundColor: colors.surface, borderColor: colors.border },
                              ]}
                            >
                              <View style={styles.cardHeader}>
                                <Text style={[styles.cardTitle, { color: colors.text }]} numberOfLines={1}>
                                  Budget · {budget.month}
                                </Text>
                                <Text style={[styles.cardAction, { color: colors.primaryBright }]}>
                                  {budgetProgress}% used
                                </Text>
                              </View>
                              <View style={[styles.progressTrack, { backgroundColor: colors.surfaceAlt }]}>
                                <View
                                  style={[
                                    styles.progressFill,
                                    {
                                      width: `${budgetProgress}%`,
                                      backgroundColor:
                                        budgetProgress > 100
                                          ? colors.danger
                                          : budgetProgress >= 85
                                            ? colors.warning
                                            : colors.primary,
                                    },
                                  ]}
                                />
                              </View>
                              <View style={styles.budgetMetaRow}>
                                <Text style={[styles.caption, { color: colors.textMuted }]}>
                                  Spent{' '}
                                  {formatMoney(budget.total_spent_cents, 'USD', { masked: privacyMask })}
                                </Text>
                                <Text style={[styles.caption, { color: colors.textMuted }]}>
                                  of{' '}
                                  {formatMoney(budget.total_budgeted_cents, 'USD', { masked: privacyMask })}
                                </Text>
                              </View>
                            </Pressable>
                          ) : null}
                        </View>
                      );

                    case 'upcoming_recurring':
                      if ((dashboard.upcoming_recurring?.length ?? 0) === 0) return null;
                      return (
                        <Pressable
                          key={id}
                          onPress={() => router.push('/(tabs)/recurring')}
                          style={[
                            styles.card,
                            { backgroundColor: colors.surface, borderColor: colors.border },
                          ]}
                        >
                          <View style={styles.cardHeader}>
                            <View style={styles.titleWithIcon}>
                              <CalendarClock size={16} color={colors.info} />
                              <Text style={[styles.cardTitle, { color: colors.text }]} numberOfLines={1}>
                                Upcoming Bills
                              </Text>
                            </View>
                            <Text style={[styles.cardAction, { color: colors.primaryBright }]}>
                              Forecast
                            </Text>
                          </View>
                          {dashboard.upcoming_recurring.slice(0, 4).map((ev, idx) => (
                            <View
                              key={`${ev.rule_id}-${ev.due_date}`}
                              style={[
                                styles.txnRow,
                                idx > 0 && { borderTopWidth: 1, borderTopColor: colors.borderSubtle },
                              ]}
                            >
                              <View style={styles.flex1}>
                                <Text style={[styles.txnTitle, { color: colors.text }]} numberOfLines={1}>
                                  {ev.rule_name}
                                </Text>
                                <Text style={[styles.caption, { color: colors.textSubtle }]} numberOfLines={1}>
                                  {ev.due_date} · {ev.account_name}
                                </Text>
                              </View>
                              <Text
                                style={[
                                  styles.txnAmount,
                                  { color: ev.type === 'income' ? colors.primaryBright : colors.text },
                                ]}
                                numberOfLines={1}
                              >
                                {formatMoney(ev.amount_cents, 'USD', { masked: privacyMask })}
                              </Text>
                            </View>
                          ))}
                        </Pressable>
                      );

                    case 'accounts': {
                      const visibleAccounts = (dashboard.accounts ?? []).filter((a) => !a.is_hidden);
                      if (visibleAccounts.length === 0) return null;
                      return (
                        <Pressable
                          key={id}
                          onPress={() => router.replace('/(tabs)/accounts' as Href)}
                          style={[
                            styles.card,
                            { backgroundColor: colors.surface, borderColor: colors.border },
                          ]}
                        >
                          <View style={styles.cardHeader}>
                            <View style={styles.titleWithIcon}>
                              <Wallet size={16} color={colors.primaryBright} />
                              <Text style={[styles.cardTitle, { color: colors.text }]} numberOfLines={1}>
                                Accounts
                              </Text>
                            </View>
                            <Text style={[styles.cardAction, { color: colors.primaryBright }]}>
                              See all
                            </Text>
                          </View>
                          {visibleAccounts.slice(0, 6).map((acct, idx) => (
                            <View
                              key={acct.id}
                              style={[
                                styles.txnRow,
                                idx > 0 && { borderTopWidth: 1, borderTopColor: colors.borderSubtle },
                              ]}
                            >
                              <View style={styles.flex1}>
                                <Text style={[styles.txnTitle, { color: colors.text }]} numberOfLines={1}>
                                  {acct.custom_name || acct.name}
                                </Text>
                                <Text style={[styles.caption, { color: colors.textSubtle }]} numberOfLines={1}>
                                  {acct.institution_name || acct.subtype || acct.type}
                                </Text>
                              </View>
                              <Text
                                style={[
                                  styles.txnAmount,
                                  {
                                    color:
                                      acct.effective_balance_cents != null
                                        ? acct.effective_balance_cents < 0
                                          ? colors.danger
                                          : colors.text
                                        : acct.current_balance_cents < 0
                                          ? colors.danger
                                          : colors.text,
                                  },
                                ]}
                                numberOfLines={1}
                              >
                                {formatMoney(
                                  acct.effective_balance_cents ?? acct.current_balance_cents,
                                  acct.currency,
                                  { masked: privacyMask }
                                )}
                              </Text>
                            </View>
                          ))}
                        </Pressable>
                      );
                    }

                    case 'recent_transactions':
                      return (
                        <View
                          key={id}
                          style={[
                            styles.card,
                            { backgroundColor: colors.surface, borderColor: colors.border },
                          ]}
                        >
                          <View style={styles.cardHeader}>
                            <Text style={[styles.cardTitle, { color: colors.text }]} numberOfLines={1}>
                              Recent Transactions
                            </Text>
                            <Pressable onPress={() => router.push('/(tabs)/transactions')}>
                              <Text style={[styles.cardAction, { color: colors.primaryBright }]}>
                                See all
                              </Text>
                            </Pressable>
                          </View>
                          {dashboard.uncategorized_count > 0 ? (
                            <Pressable
                              onPress={() => router.push('/(tabs)/transactions')}
                              style={[
                                styles.reviewBanner,
                                {
                                  backgroundColor: colors.warningMuted,
                                  borderColor: colors.warning,
                                },
                              ]}
                            >
                              <AlertCircle size={14} color={colors.warning} />
                              <Text style={[styles.reviewBannerText, { color: colors.text }]}>
                                {dashboard.uncategorized_count} waiting for review / categorization
                              </Text>
                              <ChevronRight size={14} color={colors.warning} />
                            </Pressable>
                          ) : null}
                          {dashboard.recent_transactions.length === 0 ? (
                            <Text style={[styles.caption, { color: colors.textSubtle }]}>
                              No recent transactions yet.
                            </Text>
                          ) : (
                            dashboard.recent_transactions.slice(0, 8).map((txn, idx) => {
                              const isPositive = txn.amount_cents > 0;
                              const catColor = safeHexColor(txn.category_color, colors.textSubtle);
                              return (
                                <Pressable
                                  key={txn.id}
                                  onPress={() => setSelectedTxn(txn)}
                                  style={[
                                    styles.txnRow,
                                    idx > 0 && {
                                      borderTopWidth: 1,
                                      borderTopColor: colors.borderSubtle,
                                    },
                                  ]}
                                >
                                  <View style={styles.txnLeft}>
                                    <Text
                                      style={[styles.txnTitle, { color: colors.text }]}
                                      numberOfLines={1}
                                    >
                                      {txn.display_name || txn.original_description}
                                    </Text>
                                    <View style={styles.txnMeta}>
                                      <Text style={[styles.caption, { color: colors.textSubtle }]}>
                                        {formatDateHeading(txn.date)}
                                      </Text>
                                      <View style={[styles.catBadge, { backgroundColor: colors.surfaceAlt }]}>
                                        {txn.category_name ? (
                                          <View style={[styles.catDot, { backgroundColor: catColor }]} />
                                        ) : (
                                          <TagIcon size={10} color={colors.warning} />
                                        )}
                                        <Text
                                          style={[
                                            styles.catBadgeText,
                                            {
                                              color: txn.category_name
                                                ? colors.textMuted
                                                : colors.warning,
                                            },
                                          ]}
                                          numberOfLines={1}
                                        >
                                          {txn.category_name || 'Categorize'}
                                        </Text>
                                      </View>
                                    </View>
                                  </View>
                                  <Text
                                    style={[
                                      styles.txnAmount,
                                      { color: isPositive ? colors.primaryBright : colors.text },
                                    ]}
                                    numberOfLines={1}
                                  >
                                    {formatMoney(txn.amount_cents, txn.currency, {
                                      masked: privacyMask,
                                    })}
                                  </Text>
                                </Pressable>
                              );
                            })
                          )}
                        </View>
                      );

                    case 'cfo_briefing':
                      if (!cfoBriefing || cfoBriefing.highlights.length === 0) return null;
                      return (
                        <View
                          key={id}
                          style={[
                            styles.card,
                            { backgroundColor: colors.surface, borderColor: colors.border },
                          ]}
                        >
                          <Text style={[styles.cardTitle, { color: colors.text }]}>
                            CFO Briefing ({cfoBriefing.month})
                          </Text>
                          <Text style={[styles.attentionTitle, { color: colors.primary, marginTop: 2 }]}>
                            Savings {cfoBriefing.savings_rate_pct.toFixed(1)}% · Retire{' '}
                            {cfoBriefing.retirement_success_pct.toFixed(0)}%
                          </Text>
                          {cfoBriefing.highlights.slice(0, 3).map((h, i) => (
                            <Text
                              key={i}
                              style={{ color: colors.textMuted, fontSize: 12, marginTop: 3 }}
                            >
                              • {h}
                            </Text>
                          ))}
                        </View>
                      );

                    case 'attention': {
                      const hasAlerts = (dashboard.alerts?.length ?? 0) > 0;
                      const hasMissing = (dashboard.missing_info?.length ?? 0) > 0;
                      if (!hasAlerts && !hasMissing) return null;
                      return (
                        <View key={id} style={styles.widgetGroup}>
                          {hasAlerts ? (
                            <View
                              style={[
                                styles.card,
                                { backgroundColor: colors.surface, borderColor: colors.border },
                              ]}
                            >
                              <View style={styles.cardHeader}>
                                <View style={styles.titleWithIcon}>
                                  <AlertTriangle size={16} color={colors.warning} />
                                  <Text style={[styles.cardTitle, { color: colors.text }]} numberOfLines={1}>
                                    Alerts
                                  </Text>
                                </View>
                              </View>
                              {(dashboard.alerts ?? []).map((alert, idx) => {
                                const isWarn = alert.severity === 'warning';
                                const canUpdateRule =
                                  alert.kind === 'price_hike' &&
                                  Boolean(alert.rule_id) &&
                                  alert.suggested_amount_cents != null;
                                return (
                                  <View
                                    key={`${alert.kind}-${idx}`}
                                    style={[
                                      idx > 0 && { borderTopWidth: 1, borderTopColor: colors.borderSubtle },
                                      { paddingVertical: spacing.xs },
                                    ]}
                                  >
                                    <Pressable
                                      onPress={() => {
                                        if (alert.kind === 'low_balance' || alert.kind === 'price_hike') {
                                          router.replace('/(tabs)/recurring' as Href);
                                        } else {
                                          router.replace('/(tabs)/transactions' as Href);
                                        }
                                      }}
                                      style={[styles.attentionRow, { paddingVertical: spacing.xs }]}
                                    >
                                      <View
                                        style={[
                                          styles.alertBadge,
                                          {
                                            backgroundColor: isWarn
                                              ? colors.warningMuted
                                              : colors.infoMuted,
                                          },
                                        ]}
                                      >
                                        <Text
                                          style={[
                                            styles.alertBadgeText,
                                            { color: isWarn ? colors.warning : colors.info },
                                          ]}
                                        >
                                          {alert.kind === 'low_balance'
                                            ? 'LOW'
                                            : alert.kind === 'price_hike'
                                              ? 'HIKE'
                                              : 'DUP'}
                                        </Text>
                                      </View>
                                      <View style={styles.flex1}>
                                        <Text style={[styles.attentionTitle, { color: colors.text }]} numberOfLines={1}>
                                          {alert.title}
                                        </Text>
                                        <Text style={[styles.caption, { color: colors.textMuted }]} numberOfLines={2}>
                                          {alert.detail}
                                        </Text>
                                      </View>
                                      <ChevronRight size={16} color={colors.textSubtle} />
                                    </Pressable>
                                    {canUpdateRule && alert.rule_id && alert.suggested_amount_cents != null ? (
                                      <Pressable
                                        disabled={updatingAlertRuleId === alert.rule_id}
                                        onPress={async () => {
                                          const ruleId = alert.rule_id!;
                                          const nextAmt = alert.suggested_amount_cents!;
                                          setUpdatingAlertRuleId(ruleId);
                                          try {
                                            await api.updateRecurring(ruleId, {
                                              amount_cents: nextAmt,
                                              match_amount_tolerance_cents: Math.max(
                                                500,
                                                Math.round(Math.abs(nextAmt) * 0.15)
                                              ),
                                            });
                                            await loadData(true);
                                          } catch (e) {
                                            Alert.alert(
                                              'Update Failed',
                                              e instanceof Error
                                                ? e.message
                                                : 'Unable to update recurring rule.'
                                            );
                                          } finally {
                                            setUpdatingAlertRuleId(null);
                                          }
                                        }}
                                        style={{
                                          alignSelf: 'flex-start',
                                          marginLeft: 50,
                                          marginTop: 4,
                                          marginBottom: 4,
                                          paddingHorizontal: 10,
                                          paddingVertical: 5,
                                          borderRadius: radius.sm,
                                          backgroundColor: colors.warning,
                                          opacity: updatingAlertRuleId === alert.rule_id ? 0.6 : 1,
                                        }}
                                      >
                                        <Text style={{ fontSize: 11, fontWeight: '700', color: '#0F172A' }}>
                                          {updatingAlertRuleId === alert.rule_id
                                            ? 'Updating…'
                                            : `Update rule to ${formatMoney(alert.suggested_amount_cents, 'USD', { masked: privacyMask })}`}
                                        </Text>
                                      </Pressable>
                                    ) : null}
                                  </View>
                                );
                              })}
                            </View>
                          ) : null}
                          {hasMissing ? (
                            <View
                              style={[
                                styles.card,
                                { backgroundColor: colors.surface, borderColor: colors.border },
                              ]}
                            >
                              <View style={styles.cardHeader}>
                                <View style={styles.titleWithIcon}>
                                  <AlertCircle size={16} color={colors.warning} />
                                  <Text style={[styles.cardTitle, { color: colors.text }]} numberOfLines={1}>
                                    Needs Attention
                                  </Text>
                                </View>
                              </View>
                              {(dashboard.missing_info ?? []).slice(0, 5).map((item, idx) => (
                                <Pressable
                                  key={item.id}
                                  onPress={() => router.replace(missingInfoHref(item.action_kind) as Href)}
                                  style={[
                                    styles.attentionRow,
                                    idx > 0 && { borderTopWidth: 1, borderTopColor: colors.borderSubtle },
                                  ]}
                                >
                                  <View style={styles.flex1}>
                                    <Text style={[styles.attentionTitle, { color: colors.text }]} numberOfLines={1}>
                                      {item.title}
                                    </Text>
                                    <Text style={[styles.caption, { color: colors.textMuted }]} numberOfLines={2}>
                                      {item.detail}
                                    </Text>
                                  </View>
                                  <ChevronRight size={16} color={colors.textSubtle} />
                                </Pressable>
                              ))}
                            </View>
                          ) : null}
                        </View>
                      );
                    }
                  }
                };
                return renderWidget(pref.id);
              })}
          </>
        ) : null}
      </ScrollView>

      <Modal
        visible={customizeOpen}
        animationType="slide"
        transparent
        onRequestClose={() => setCustomizeOpen(false)}
      >
        <View style={[styles.modalBackdrop, { backgroundColor: colors.overlay }]}>
          <View
            style={[
              styles.modalSheet,
              {
                backgroundColor: colors.bgElevated,
                borderColor: colors.border,
                paddingBottom: Math.max(insets.bottom, spacing.lg),
              },
            ]}
          >
            <View style={styles.modalHeader}>
              <Text style={[styles.modalTitle, { color: colors.text }]}>
                Customize Dashboard
              </Text>
              <Pressable
                onPress={() => setCustomizeOpen(false)}
                accessibilityLabel="Close customize dashboard modal"
                hitSlop={8}
              >
                <X size={20} color={colors.textMuted} />
              </Pressable>
            </View>
            <Text style={[styles.caption, { color: colors.textMuted, marginBottom: spacing.md }]}>
              Reorder sections or hide the ones you don’t use. Syncs with your web dashboard.
            </Text>
            <ScrollView style={styles.modalList}>
              {layoutWidgets.map((pref, idx) => {
                const isLastVisible =
                  pref.visible && layoutWidgets.filter((w) => w.visible).length <= 1;
                return (
                  <View
                    key={pref.id}
                    style={[
                      styles.layoutRow,
                      {
                        backgroundColor: colors.surface,
                        borderColor: colors.border,
                      },
                    ]}
                  >
                    <View style={styles.layoutMoveBtns}>
                      <Pressable
                        onPress={() => moveWidget(idx, -1)}
                        disabled={idx === 0}
                        accessibilityLabel={`Move ${DASHBOARD_WIDGET_LABELS[pref.id]} up`}
                        style={[styles.iconBtn, idx === 0 && { opacity: 0.3 }]}
                      >
                        <ArrowUp size={15} color={colors.textMuted} />
                      </Pressable>
                      <Pressable
                        onPress={() => moveWidget(idx, 1)}
                        disabled={idx === layoutWidgets.length - 1}
                        accessibilityLabel={`Move ${DASHBOARD_WIDGET_LABELS[pref.id]} down`}
                        style={[
                          styles.iconBtn,
                          idx === layoutWidgets.length - 1 && { opacity: 0.3 },
                        ]}
                      >
                        <ArrowDown size={15} color={colors.textMuted} />
                      </Pressable>
                    </View>
                    <Text
                      style={[
                        styles.layoutLabel,
                        { color: pref.visible ? colors.text : colors.textSubtle },
                      ]}
                      numberOfLines={1}
                    >
                      {DASHBOARD_WIDGET_LABELS[pref.id]}
                    </Text>
                    <Switch
                      value={pref.visible}
                      disabled={isLastVisible}
                      onValueChange={() => toggleWidget(idx)}
                      trackColor={{ false: colors.surfaceAlt, true: colors.primary }}
                      thumbColor="#fff"
                    />
                  </View>
                );
              })}
            </ScrollView>
            <View style={styles.modalFooter}>
              <Pressable
                onPress={resetLayout}
                style={[
                  styles.resetBtn,
                  { backgroundColor: colors.surface, borderColor: colors.border },
                ]}
              >
                <RotateCcw size={14} color={colors.textMuted} />
                <Text style={[styles.customizeBtnText, { color: colors.textMuted }]}>
                  Reset Default
                </Text>
              </Pressable>
              <Pressable
                onPress={() => setCustomizeOpen(false)}
                style={[styles.doneBtn, { backgroundColor: colors.primary }]}
              >
                <Text style={[styles.doneBtnText, { color: '#052e16' }]}>Done</Text>
              </Pressable>
            </View>
          </View>
        </View>
      </Modal>

      <TransactionEditSheet
        visible={selectedTxn !== null}
        transaction={selectedTxn}
        categoryGroups={categoryGroups}
        tags={tags}
        onClose={() => setSelectedTxn(null)}
        onSaved={() => void loadData(true)}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  safe: {
    flex: 1,
  },
  scrollContent: {
    padding: spacing.lg,
    gap: spacing.md,
  },
  greetingRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
    marginBottom: -spacing.xs,
  },
  greeting: {
    ...typography.captionBold,
    flex: 1,
    minWidth: 0,
  },
  customizeBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
    paddingHorizontal: spacing.sm,
    paddingVertical: 5,
    borderRadius: radius.full,
    borderWidth: 1,
  },
  customizeBtnText: {
    ...typography.micro,
    fontSize: 11,
  },
  widgetGroup: {
    gap: spacing.md,
  },
  reviewBanner: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm,
    borderRadius: radius.md,
    borderWidth: 1,
    marginBottom: spacing.sm,
  },
  reviewBannerText: {
    ...typography.captionBold,
    flex: 1,
    minWidth: 0,
  },
  modalBackdrop: {
    flex: 1,
    justifyContent: 'flex-end',
  },
  modalSheet: {
    borderTopLeftRadius: radius.xl,
    borderTopRightRadius: radius.xl,
    borderTopWidth: 1,
    paddingHorizontal: spacing.lg,
    paddingTop: spacing.lg,
    maxHeight: '82%',
  },
  modalHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    marginBottom: spacing.xs,
  },
  modalTitle: {
    ...typography.heading,
  },
  modalList: {
    marginBottom: spacing.md,
  },
  layoutRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    paddingHorizontal: spacing.sm,
    paddingVertical: spacing.sm,
    borderRadius: radius.md,
    borderWidth: 1,
    marginBottom: spacing.sm,
  },
  layoutMoveBtns: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 2,
  },
  iconBtn: {
    padding: 6,
  },
  layoutLabel: {
    ...typography.bodyMedium,
    flex: 1,
    minWidth: 0,
  },
  modalFooter: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.md,
  },
  resetBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm,
    borderRadius: radius.md,
    borderWidth: 1,
  },
  doneBtn: {
    paddingHorizontal: spacing.xl,
    paddingVertical: spacing.sm,
    borderRadius: radius.md,
  },
  doneBtnText: {
    ...typography.captionBold,
  },
  center: {
    paddingVertical: 80,
    alignItems: 'center',
  },
  connBanner: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    padding: spacing.md,
    borderRadius: radius.md,
    borderWidth: 1,
  },
  connBannerText: {
    ...typography.captionBold,
    flex: 1,
    minWidth: 0,
  },
  heroCard: {
    borderRadius: radius.xl,
    borderWidth: 1,
    padding: spacing.xl,
  },
  heroTop: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
  },
  heroLabel: {
    ...typography.captionBold,
    textTransform: 'uppercase',
    letterSpacing: 0.6,
    flex: 1,
    minWidth: 0,
  },
  heroValue: {
    ...typography.hero,
    ...tabularNums,
    marginTop: spacing.xs,
    marginBottom: spacing.lg,
  },
  heroStats: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    gap: spacing.sm,
  },
  heroStatItem: {
    flex: 1,
    minWidth: 0,
  },
  statLabel: {
    ...typography.micro,
    marginBottom: 2,
  },
  statValue: {
    ...typography.captionBold,
    ...tabularNums,
  },
  rowCards: {
    flexDirection: 'row',
    gap: spacing.md,
  },
  halfCard: {
    flex: 1,
    minWidth: 0,
    borderRadius: radius.lg,
    borderWidth: 1,
    padding: spacing.lg,
  },
  halfHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.xs,
    marginBottom: spacing.xs,
  },
  halfLabel: {
    ...typography.captionBold,
  },
  halfValue: {
    ...typography.heading,
    ...tabularNums,
  },
  card: {
    borderRadius: radius.lg,
    borderWidth: 1,
    padding: spacing.lg,
  },
  cardHeader: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    gap: spacing.sm,
    marginBottom: spacing.md,
  },
  titleWithIcon: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    flex: 1,
    minWidth: 0,
  },
  cardTitle: {
    ...typography.heading,
    flexShrink: 1,
  },
  cardAction: {
    ...typography.captionBold,
    flexShrink: 0,
  },
  progressTrack: {
    height: 8,
    borderRadius: 4,
    overflow: 'hidden',
  },
  progressFill: {
    height: '100%',
    borderRadius: 4,
  },
  budgetMetaRow: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    marginTop: spacing.sm,
  },
  caption: {
    ...typography.caption,
  },
  attentionRow: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingVertical: spacing.sm,
    gap: spacing.sm,
  },
  alertBadge: {
    paddingHorizontal: 7,
    paddingVertical: 3,
    borderRadius: radius.sm,
    flexShrink: 0,
  },
  alertBadgeText: {
    ...typography.micro,
    fontSize: 10,
  },
  attentionTitle: {
    ...typography.bodyMedium,
    marginBottom: 2,
  },
  flex1: {
    flex: 1,
    minWidth: 0,
  },
  txnRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingVertical: spacing.md,
    gap: spacing.md,
  },
  txnLeft: {
    flex: 1,
    minWidth: 0,
  },
  txnTitle: {
    ...typography.bodyMedium,
  },
  txnMeta: {
    flexDirection: 'row',
    flexWrap: 'nowrap',
    alignItems: 'center',
    gap: spacing.sm,
    marginTop: 4,
  },
  catBadge: {
    flexDirection: 'row',
    alignItems: 'center',
    flexShrink: 1,
    gap: 5,
    paddingHorizontal: 8,
    paddingVertical: 2,
    borderRadius: radius.full,
    maxWidth: 150,
  },
  catDot: {
    width: 6,
    height: 6,
    borderRadius: 3,
  },
  catBadgeText: {
    ...typography.micro,
    flexShrink: 1,
  },
  txnAmount: {
    ...typography.bodyBold,
    ...tabularNums,
    flexShrink: 0,
  },
  errorText: {
    ...typography.body,
    marginBottom: spacing.md,
  },
  retryBtn: {
    alignSelf: 'flex-start',
    paddingHorizontal: spacing.lg,
    paddingVertical: spacing.sm,
    borderRadius: radius.md,
  },
  retryText: {
    ...typography.captionBold,
  },
});
