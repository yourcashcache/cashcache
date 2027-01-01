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
  CalendarClock,
  Check,
  Pencil,
  Plus,
  Search,
  SkipForward,
  Trash2,
  X,
} from 'lucide-react-native';
import {
  dollarsToCents,
  formatCompactDollars,
  formatMoney,
  todayISO,
} from '@cashcache/core';
import type {
  Account,
  ProjectedEvent,
  ProjectionSummary,
  RecurringRule,
  RecurringSuggestion,
} from '@cashcache/core';
import { useAuth } from '@/context/AuthContext';
import { BalanceChart } from '@/components/BalanceChart';
import { radius, spacing, tabularNums, typography } from '@/theme';

type SubTab = 'forecast' | 'rules' | 'detect';

const SUB_TABS: { id: SubTab; label: string }[] = [
  { id: 'forecast', label: 'Forecast' },
  { id: 'rules', label: 'Rules' },
  { id: 'detect', label: 'Detect' },
];

const RULE_TYPES: RecurringRule['type'][] = ['expense', 'income', 'transfer', 'investment'];
const HORIZONS: { days: number; label: string }[] = [
  { days: 30, label: '30D' },
  { days: 90, label: '90D' },
  { days: 180, label: '6M' },
];
const FREQUENCIES: RecurringRule['frequency'][] = [
  'weekly',
  'biweekly',
  'semimonthly',
  'monthly',
  'quarterly',
  'yearly',
];

export default function RecurringScreen() {
  const { api, colors, privacyMask } = useAuth();
  const insets = useSafeAreaInsets();

  const [subTab, setSubTab] = useState<SubTab>('forecast');
  const [projection, setProjection] = useState<ProjectionSummary | null>(null);
  const [rules, setRules] = useState<RecurringRule[]>([]);
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [suggestions, setSuggestions] = useState<RecurringSuggestion[]>([]);
  const [scannedCount, setScannedCount] = useState<number>(0);

  const [selectedSeriesId, setSelectedSeriesId] = useState<string>('liquid_cash');
  const [horizonDays, setHorizonDays] = useState<number>(90);
  const [loading, setLoading] = useState(true);
  const [detectLoading, setDetectLoading] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  // Add / Edit rule modal state
  const [showAdd, setShowAdd] = useState(false);
  const [editingRule, setEditingRule] = useState<RecurringRule | null>(null);
  const [ruleName, setRuleName] = useState('');
  const [ruleAccountId, setRuleAccountId] = useState('');
  const [ruleType, setRuleType] = useState<RecurringRule['type']>('expense');
  const [ruleAmount, setRuleAmount] = useState('');
  const [ruleFreq, setRuleFreq] = useState<RecurringRule['frequency']>('monthly');
  const [ruleDate, setRuleDate] = useState(todayISO());
  const [ruleAutoPost, setRuleAutoPost] = useState(false);
  const [ruleActive, setRuleActive] = useState(true);
  const [ruleSaving, setRuleSaving] = useState(false);
  const [ruleError, setRuleError] = useState<string | null>(null);

  const load = useCallback(
    async (isRefresh = false, days = horizonDays) => {
      if (isRefresh) {
        api.invalidateApiCache();
        setRefreshing(true);
      } else {
        setLoading(true);
      }
      setError(null);
      try {
        const [projRes, rulesRes, accRes] = await Promise.all([
          api.projections(days),
          api.listRecurring(),
          api.listAccounts().catch(() => ({ accounts: [] })),
        ]);
        setProjection(projRes);
        setRules(rulesRes.rules);
        setAccounts(accRes.accounts);
        if (!ruleAccountId && accRes.accounts.length > 0) {
          setRuleAccountId(accRes.accounts[0].id);
        }
      } catch (e) {
        setError(e instanceof Error ? e.message : 'Unable to load recurring data.');
      } finally {
        setLoading(false);
        setRefreshing(false);
      }
    },
    [api, ruleAccountId, horizonDays]
  );

  const loadSuggestions = useCallback(async () => {
    setDetectLoading(true);
    try {
      const res = await api.recurringSuggestions();
      setSuggestions(res.suggestions ?? []);
      setScannedCount(res.scanned_count ?? 0);
    } catch (e) {
      Alert.alert(
        'Scan Failed',
        e instanceof Error ? e.message : 'Unable to scan transaction history.'
      );
    } finally {
      setDetectLoading(false);
    }
  }, [api]);

  useEffect(() => {
    void load(false);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [api]);

  useEffect(() => {
    if (subTab === 'detect' && suggestions.length === 0 && !detectLoading) {
      void loadSuggestions();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [subTab]);

  const lowWaterAccount = useMemo(() => {
    const list = projection?.accounts ?? [];
    if (list.length === 0) return null;
    const cashAccounts = list.filter((a) => a.account_type === 'depository');
    const pool = cashAccounts.length > 0 ? cashAccounts : list;
    return pool.reduce((min, cur) =>
      cur.lowest_balance_cents < min.lowest_balance_cents ? cur : min
    );
  }, [projection]);

  const activeAccountIdsWithRules = useMemo(() => {
    const s = new Set<string>();
    for (const r of rules) {
      if (!r.is_active) continue;
      s.add(r.account_id);
      if (r.transfer_account_id) s.add(r.transfer_account_id);
    }
    return s;
  }, [rules]);

  const chartAccounts = useMemo(() => {
    return (projection?.accounts ?? []).filter((a) => {
      if (a.account_type === 'depository') return true;
      if (activeAccountIdsWithRules.has(a.account_id)) return true;
      const end = a.points[a.points.length - 1]?.balance_cents ?? a.current_balance_cents;
      return end !== a.current_balance_cents || a.lowest_balance_cents !== a.current_balance_cents;
    });
  }, [projection, activeAccountIdsWithRules]);

  const chartPoints = useMemo(() => {
    if (!projection) return [];
    if (selectedSeriesId === 'liquid_cash') {
      const depProjs = projection.accounts.filter((a) => a.account_type === 'depository');
      if (depProjs.length > 0) {
        const len = depProjs[0].points.length;
        const out: { date: string; valueCents: number }[] = [];
        for (let i = 0; i < len; i++) {
          let sum = 0;
          for (const a of depProjs) sum += a.points[i]?.balance_cents ?? 0;
          out.push({ date: depProjs[0].points[i].date, valueCents: sum });
        }
        return out;
      }
    }
    if (selectedSeriesId === 'net_worth' || selectedSeriesId === 'liquid_cash') {
      return (projection.net_worth_series ?? []).map((p) => ({
        date: p.date,
        valueCents: p.balance_cents,
      }));
    }
    const acc = projection.accounts.find((a) => a.account_id === selectedSeriesId);
    return (acc?.points ?? []).map((p) => ({
      date: p.date,
      valueCents: p.balance_cents,
    }));
  }, [projection, selectedSeriesId]);

  const handlePost = async (ev: ProjectedEvent) => {
    const k = `post-${ev.rule_id}-${ev.due_date}`;
    setBusyKey(k);
    try {
      await api.postRecurring(ev.rule_id, ev.due_date);
      await load(true);
    } catch (e) {
      Alert.alert('Post Failed', e instanceof Error ? e.message : 'Unable to post event.');
    } finally {
      setBusyKey(null);
    }
  };

  const handleSkip = async (ev: ProjectedEvent) => {
    const k = `skip-${ev.rule_id}-${ev.due_date}`;
    setBusyKey(k);
    try {
      await api.skipRecurring(ev.rule_id, ev.due_date);
      await load(true);
    } catch (e) {
      Alert.alert('Skip Failed', e instanceof Error ? e.message : 'Unable to skip event.');
    } finally {
      setBusyKey(null);
    }
  };

  const openAddModal = () => {
    setEditingRule(null);
    setRuleName('');
    setRuleAccountId(accounts[0]?.id ?? '');
    setRuleType('expense');
    setRuleAmount('');
    setRuleFreq('monthly');
    setRuleDate(todayISO());
    setRuleAutoPost(false);
    setRuleActive(true);
    setRuleError(null);
    setShowAdd(true);
  };

  const openEditModal = (r: RecurringRule) => {
    setEditingRule(r);
    setRuleName(r.name);
    setRuleAccountId(r.account_id);
    setRuleType(r.type);
    setRuleAmount((Math.abs(r.amount_cents) / 100).toFixed(2));
    setRuleFreq(r.frequency);
    setRuleDate(r.next_due_date);
    setRuleAutoPost(r.auto_post);
    setRuleActive(r.is_active);
    setRuleError(null);
    setShowAdd(true);
  };

  const handleCreateRule = async () => {
    if (!ruleName.trim()) {
      setRuleError('Rule name is required.');
      return;
    }
    if (!ruleAccountId) {
      setRuleError('Select an account.');
      return;
    }
    if (!/^\d{4}-\d{2}-\d{2}$/.test(ruleDate.trim())) {
      setRuleError('Date must be YYYY-MM-DD.');
      return;
    }
    let cents = dollarsToCents(ruleAmount);
    if (cents === 0) {
      setRuleError('Enter a non-zero amount.');
      return;
    }
    if (ruleType === 'expense' && cents > 0) cents = -cents;
    if (ruleType === 'income' && cents < 0) cents = -cents;

    setRuleSaving(true);
    setRuleError(null);
    try {
      if (editingRule) {
        await api.updateRecurring(editingRule.id, {
          name: ruleName.trim(),
          account_id: ruleAccountId,
          type: ruleType,
          amount_cents: cents,
          frequency: ruleFreq,
          next_due_date: ruleDate.trim(),
          auto_post: ruleAutoPost,
          is_active: ruleActive,
        });
      } else {
        await api.createRecurring({
          name: ruleName.trim(),
          account_id: ruleAccountId,
          type: ruleType,
          amount_cents: cents,
          frequency: ruleFreq,
          start_date: ruleDate.trim(),
          auto_post: ruleAutoPost,
        });
      }
      setShowAdd(false);
      setEditingRule(null);
      await load(true);
    } catch (e) {
      setRuleError(e instanceof Error ? e.message : 'Failed to save rule.');
    } finally {
      setRuleSaving(false);
    }
  };

  const handleAcceptLatestAmount = async (rule: RecurringRule) => {
    if (rule.latest_actual_amount_cents == null) return;
    const k = `amt-${rule.id}`;
    setBusyKey(k);
    try {
      const nextAmt = rule.latest_actual_amount_cents;
      await api.updateRecurring(rule.id, {
        amount_cents: nextAmt,
        match_amount_tolerance_cents: Math.max(500, Math.round(Math.abs(nextAmt) * 0.15)),
      });
      await load(true);
    } catch (e) {
      Alert.alert(
        'Update Failed',
        e instanceof Error ? e.message : 'Unable to update recurring rule amount.'
      );
    } finally {
      setBusyKey(null);
    }
  };

  const handleDeleteRule = (rule: RecurringRule) => {
    Alert.alert(
      'Delete Rule',
      `Delete recurring rule "${rule.name}"?`,
      [
        { text: 'Cancel', style: 'cancel' },
        {
          text: 'Delete',
          style: 'destructive',
          onPress: async () => {
            try {
              await api.deleteRecurring(rule.id);
              await load(true);
            } catch (e) {
              Alert.alert(
                'Delete Failed',
                e instanceof Error ? e.message : 'Unable to delete rule.'
              );
            }
          },
        },
      ]
    );
  };

  const handleAcceptSuggestion = async (s: RecurringSuggestion) => {
    const k = `sug-${s.account_id}-${s.suggested_name}`;
    setBusyKey(k);
    try {
      const matchPat = s.match_pattern || s.suggested_name;
      await api.createRecurring({
        name: s.suggested_name,
        account_id: s.account_id,
        category_id: s.category_id ?? null,
        amount_cents: s.average_amount_cents,
        type: s.type,
        frequency: s.frequency,
        start_date: s.next_expected_date,
        auto_post: false,
        match_merchant_pattern: matchPat,
        match_amount_tolerance_cents: Math.max(
          500,
          Math.round(Math.abs(s.average_amount_cents) * 0.15)
        ),
      });
      setSuggestions((prev) => prev.filter((item) => item !== s));
      await load(true);
      Alert.alert('Rule Created', `Added recurring rule for "${s.suggested_name}".`);
    } catch (e) {
      Alert.alert(
        'Create Failed',
        e instanceof Error ? e.message : 'Unable to create rule from suggestion.'
      );
    } finally {
      setBusyKey(null);
    }
  };

  return (
    <View style={[styles.container, { backgroundColor: colors.bg }]}>
      {/* Sub-tab bar */}
      <View
        style={[
          styles.tabBar,
          { backgroundColor: colors.surface, borderBottomColor: colors.border },
        ]}
      >
        <View style={[styles.segmented, { backgroundColor: colors.inputBg, borderColor: colors.border }]}>
          {SUB_TABS.map((t) => {
            const active = subTab === t.id;
            return (
              <Pressable
                key={t.id}
                onPress={() => setSubTab(t.id)}
                style={[styles.segBtn, active && { backgroundColor: colors.primary }]}
              >
                <Text
                  style={[
                    styles.segText,
                    { color: active ? '#FFFFFF' : colors.textMuted },
                  ]}
                  numberOfLines={1}
                >
                  {t.label}
                </Text>
              </Pressable>
            );
          })}
        </View>
      </View>

      <ScrollView
        contentContainerStyle={[
          styles.scrollContent,
          { paddingBottom: Math.max(insets.bottom, spacing.lg) + spacing.lg },
        ]}
        keyboardDismissMode="on-drag"
        refreshControl={
          <RefreshControl
            refreshing={refreshing}
            onRefresh={() => {
              void load(true);
              if (subTab === 'detect') void loadSuggestions();
            }}
            tintColor={colors.primaryBright}
          />
        }
      >
        {loading && !projection ? (
          <View style={styles.center}>
            <ActivityIndicator size="large" color={colors.primaryBright} />
          </View>
        ) : error && !projection ? (
          <View
            style={[
              styles.card,
              { backgroundColor: colors.dangerMuted, borderColor: colors.danger },
            ]}
          >
            <Text style={[styles.caption, { color: colors.danger }]}>{error}</Text>
          </View>
        ) : subTab === 'forecast' && projection ? (
          <>
            {/* 2-Column KPI Summary */}
            <View
              style={[
                styles.card,
                { backgroundColor: colors.surface, borderColor: colors.border },
              ]}
            >
              <View style={styles.sectionHeaderRow}>
                <View style={styles.sectionHeaderInline}>
                  <CalendarClock size={18} color={colors.info} />
                  <Text style={[styles.sectionTitle, { color: colors.text }]} numberOfLines={1}>
                    {horizonDays}d Forecast
                  </Text>
                </View>
                <View style={styles.horizonRow}>
                  {HORIZONS.map((h) => {
                    const active = horizonDays === h.days;
                    return (
                      <Pressable
                        key={h.days}
                        onPress={() => {
                          setHorizonDays(h.days);
                          void load(true, h.days);
                        }}
                        style={[
                          styles.horizonPill,
                          {
                            backgroundColor: active ? colors.primary : colors.inputBg,
                            borderColor: active ? colors.primary : colors.border,
                          },
                        ]}
                      >
                        <Text
                          style={[
                            styles.micro,
                            { color: active ? '#FFFFFF' : colors.textMuted, fontWeight: '700' },
                          ]}
                        >
                          {h.label}
                        </Text>
                      </Pressable>
                    );
                  })}
                </View>
              </View>
              <View style={styles.summaryRow}>
                <View style={styles.flex1}>
                  <Text style={[styles.micro, { color: colors.textSubtle }]}>
                    30d Cash Proj.
                  </Text>
                  <Text
                    style={[styles.summaryVal, { color: colors.info }]}
                    numberOfLines={1}
                    adjustsFontSizeToFit
                    minimumFontScale={0.68}
                  >
                    {formatMoney(projection.projected_30d_cash_cents, 'USD', {
                      masked: privacyMask,
                    })}
                  </Text>
                </View>
                <View style={styles.flex1}>
                  <Text style={[styles.micro, { color: colors.textSubtle }]}>
                    90d Low-Water Mark
                  </Text>
                  <Text
                    style={[
                      styles.summaryVal,
                      {
                        color:
                          (lowWaterAccount?.lowest_balance_cents ?? 0) < 0
                            ? colors.danger
                            : colors.text,
                      },
                    ]}
                    numberOfLines={1}
                    adjustsFontSizeToFit
                    minimumFontScale={0.68}
                  >
                    {lowWaterAccount
                      ? formatMoney(lowWaterAccount.lowest_balance_cents, 'USD', {
                          masked: privacyMask,
                        })
                      : '—'}
                  </Text>
                </View>
              </View>
              {lowWaterAccount ? (
                <Text style={[styles.caption, { color: colors.textMuted, marginTop: spacing.sm }]}>
                  Lowest projected balance in {lowWaterAccount.account_name} on{' '}
                  {lowWaterAccount.lowest_balance_date}.
                </Text>
              ) : null}
            </View>

            {/* 90-Day Projected Balance Curve */}
            <View
              style={[
                styles.card,
                { backgroundColor: colors.surface, borderColor: colors.border },
              ]}
            >
              <Text style={[styles.sectionTitle, { color: colors.text, marginBottom: spacing.sm }]} numberOfLines={1}>
                Projected Balance Curve
              </Text>
              <ScrollView
                horizontal
                style={styles.pillScroll}
                showsHorizontalScrollIndicator={false}
                contentContainerStyle={styles.pillRow}
              >
                <Pressable
                  onPress={() => setSelectedSeriesId('liquid_cash')}
                  style={[
                    styles.pill,
                    {
                      backgroundColor:
                        selectedSeriesId === 'liquid_cash' ? colors.primaryMuted : colors.inputBg,
                      borderColor:
                        selectedSeriesId === 'liquid_cash' ? colors.primary : colors.border,
                    },
                  ]}
                >
                  <Text
                    style={[
                      styles.pillText,
                      {
                        color:
                          selectedSeriesId === 'liquid_cash'
                            ? colors.primaryBright
                            : colors.textMuted,
                      },
                    ]}
                  >
                    Liquid Cash
                  </Text>
                </Pressable>
                <Pressable
                  onPress={() => setSelectedSeriesId('net_worth')}
                  style={[
                    styles.pill,
                    {
                      backgroundColor:
                        selectedSeriesId === 'net_worth' ? colors.primaryMuted : colors.inputBg,
                      borderColor:
                        selectedSeriesId === 'net_worth' ? colors.primary : colors.border,
                    },
                  ]}
                >
                  <Text
                    style={[
                      styles.pillText,
                      {
                        color:
                          selectedSeriesId === 'net_worth'
                            ? colors.primaryBright
                            : colors.textMuted,
                      },
                    ]}
                  >
                    Net Worth
                  </Text>
                </Pressable>
                {chartAccounts.map((acc) => {
                  const active = selectedSeriesId === acc.account_id;
                  return (
                    <Pressable
                      key={acc.account_id}
                      onPress={() => setSelectedSeriesId(acc.account_id)}
                      style={[
                        styles.pill,
                        {
                          backgroundColor: active ? colors.primaryMuted : colors.inputBg,
                          borderColor: active ? colors.primary : colors.border,
                        },
                      ]}
                    >
                      <Text
                        style={[
                          styles.pillText,
                          { color: active ? colors.primaryBright : colors.textMuted },
                        ]}
                        numberOfLines={1}
                      >
                        {acc.account_name}
                      </Text>
                    </Pressable>
                  );
                })}
              </ScrollView>
              <BalanceChart
                points={chartPoints}
                colors={colors}
                masked={privacyMask}
                strokeColor={colors.info}
                formatLabel={(c) => formatCompactDollars(c / 100, { masked: privacyMask })}
              />
            </View>

            {/* Upcoming Events with Post & Skip */}
            <View
              style={[
                styles.card,
                { backgroundColor: colors.surface, borderColor: colors.border },
              ]}
            >
              <Text style={[styles.sectionTitle, { color: colors.text, marginBottom: spacing.sm }]}>
                Upcoming Recurring ({projection.upcoming_events.length})
              </Text>
              {projection.upcoming_events.length === 0 ? (
                <Text style={[styles.caption, { color: colors.textSubtle }]}>
                  No upcoming recurring events in the next 90 days.
                </Text>
              ) : (
                projection.upcoming_events.slice(0, 30).map((ev, idx) => {
                  const postBusy = busyKey === `post-${ev.rule_id}-${ev.due_date}`;
                  const skipBusy = busyKey === `skip-${ev.rule_id}-${ev.due_date}`;
                  return (
                    <View
                      key={`${ev.rule_id}-${ev.due_date}`}
                      style={[
                        styles.eventRow,
                        idx > 0 && { borderTopWidth: 1, borderTopColor: colors.borderSubtle },
                      ]}
                    >
                      <View style={styles.eventTop}>
                        <View style={styles.flex1}>
                          <Text style={[styles.bodyMed, { color: colors.text }]} numberOfLines={1}>
                            {ev.rule_name}
                          </Text>
                          <Text style={[styles.caption, { color: colors.textSubtle }]} numberOfLines={1}>
                            {ev.due_date} · {ev.account_name}
                          </Text>
                        </View>
                        <Text
                          style={[
                            styles.amountText,
                            {
                              color:
                                ev.type === 'income' ? colors.primaryBright : colors.text,
                            },
                          ]}
                          numberOfLines={1}
                        >
                          {formatMoney(ev.amount_cents, 'USD', { masked: privacyMask })}
                        </Text>
                      </View>
                      <View style={styles.eventActions}>
                        <Pressable
                          disabled={postBusy || skipBusy}
                          onPress={() => void handlePost(ev)}
                          style={[
                            styles.eventBtn,
                            {
                              backgroundColor: colors.primaryMuted,
                              borderColor: colors.primary,
                              opacity: postBusy ? 0.6 : 1,
                            },
                          ]}
                        >
                          <Check size={12} color={colors.primaryBright} />
                          <Text style={[styles.eventBtnText, { color: colors.primaryBright }]}>
                            {postBusy ? 'Posting…' : 'Post'}
                          </Text>
                        </Pressable>
                        <Pressable
                          disabled={postBusy || skipBusy}
                          onPress={() => void handleSkip(ev)}
                          style={[
                            styles.eventBtn,
                            {
                              backgroundColor: colors.surfaceAlt,
                              borderColor: colors.border,
                              opacity: skipBusy ? 0.6 : 1,
                            },
                          ]}
                        >
                          <SkipForward size={12} color={colors.textMuted} />
                          <Text style={[styles.eventBtnText, { color: colors.textMuted }]}>
                            {skipBusy ? 'Skipping…' : 'Skip'}
                          </Text>
                        </Pressable>
                      </View>
                    </View>
                  );
                })
              )}
            </View>
          </>
        ) : subTab === 'rules' ? (
          <View
            style={[
              styles.card,
              { backgroundColor: colors.surface, borderColor: colors.border },
            ]}
          >
            <View style={styles.sectionHeaderRow}>
              <Text style={[styles.sectionTitle, { color: colors.text, flex: 1, minWidth: 0 }]} numberOfLines={1}>
                Recurring Rules ({rules.length})
              </Text>
              <Pressable
                onPress={openAddModal}
                style={({ pressed }) => [
                  styles.headerActionBtn,
                  { backgroundColor: colors.primary, opacity: pressed ? 0.8 : 1 },
                ]}
              >
                <Plus size={13} color="#FFFFFF" />
                <Text style={styles.headerActionText}>Add</Text>
              </Pressable>
            </View>

            {rules.length === 0 ? (
              <Text style={[styles.caption, { color: colors.textSubtle }]}>
                No recurring rules yet. Tap Add or check the Detect tab.
              </Text>
            ) : (
              rules.map((r, idx) => (
                <View
                  key={r.id}
                  style={[
                    { paddingVertical: spacing.md },
                    idx > 0 && { borderTopWidth: 1, borderTopColor: colors.borderSubtle },
                  ]}
                >
                  <View style={styles.ruleMainRow}>
                    <View style={styles.flex1}>
                      <Text style={[styles.bodyMed, { color: colors.text }]} numberOfLines={1}>
                        {r.name}
                      </Text>
                      <Text style={[styles.caption, { color: colors.textSubtle }]} numberOfLines={1}>
                        {r.frequency} · Next {r.next_due_date}
                        {r.account_name ? ` · ${r.account_name}` : ''}
                      </Text>
                      <View style={styles.badgeRow}>
                        <View style={[styles.miniBadge, { backgroundColor: colors.surfaceAlt }]}>
                          <Text style={[styles.micro, { color: colors.textMuted, textTransform: 'capitalize' }]}>
                            {r.type}
                          </Text>
                        </View>
                        {r.auto_post ? (
                          <View style={[styles.miniBadge, { backgroundColor: colors.infoMuted }]}>
                            <Text style={[styles.micro, { color: colors.info }]}>Auto-post</Text>
                          </View>
                        ) : null}
                      </View>
                    </View>
                    <View style={styles.ruleRight}>
                      <Text
                        style={[
                          styles.amountText,
                          { color: r.type === 'income' ? colors.primaryBright : colors.text },
                        ]}
                        numberOfLines={1}
                      >
                        {formatMoney(r.amount_cents, 'USD', { masked: privacyMask })}
                      </Text>
                      <View style={styles.ruleBtnRow}>
                        <Pressable
                          onPress={() => openEditModal(r)}
                          hitSlop={8}
                          style={[styles.trashBtn, { backgroundColor: colors.surfaceAlt }]}
                        >
                          <Pencil size={14} color={colors.textMuted} />
                        </Pressable>
                        <Pressable
                          onPress={() => handleDeleteRule(r)}
                          hitSlop={8}
                          style={[styles.trashBtn, { backgroundColor: colors.dangerMuted }]}
                        >
                          <Trash2 size={14} color={colors.danger} />
                        </Pressable>
                      </View>
                    </View>
                  </View>
                  {r.is_active &&
                  r.latest_actual_amount_cents != null &&
                  r.latest_actual_amount_cents !== r.amount_cents ? (
                    <View
                      style={[
                        styles.priceChangeBanner,
                        { backgroundColor: colors.warningMuted, borderColor: colors.warning },
                      ]}
                    >
                      <Text
                        style={[styles.micro, { color: colors.warning, flex: 1, minWidth: 0 }]}
                        numberOfLines={1}
                      >
                        Latest: {formatMoney(r.latest_actual_amount_cents, 'USD', { masked: privacyMask })}
                        {r.latest_actual_date ? ` (${r.latest_actual_date})` : ''}
                      </Text>
                      <Pressable
                        disabled={busyKey === `amt-${r.id}`}
                        onPress={() => void handleAcceptLatestAmount(r)}
                        style={[
                          styles.priceChangeBtn,
                          { backgroundColor: colors.warning, opacity: busyKey === `amt-${r.id}` ? 0.6 : 1 },
                        ]}
                      >
                        <Text style={[styles.micro, { color: '#0F172A', fontWeight: '700' }]}>
                          {busyKey === `amt-${r.id}` ? 'Updating…' : 'Update'}
                        </Text>
                      </Pressable>
                    </View>
                  ) : null}
                </View>
              ))
            )}
          </View>
        ) : (
          <View
            style={[
              styles.card,
              { backgroundColor: colors.surface, borderColor: colors.border },
            ]}
          >
            <View style={styles.sectionHeaderRow}>
              <Text style={[styles.sectionTitle, { color: colors.text, flex: 1, minWidth: 0 }]} numberOfLines={1}>
                Detected Bills ({suggestions.length})
              </Text>
              <Pressable
                onPress={() => void loadSuggestions()}
                disabled={detectLoading}
                style={({ pressed }) => [
                  styles.headerActionBtn,
                  {
                    backgroundColor: colors.surfaceAlt,
                    borderWidth: 1,
                    borderColor: colors.border,
                    opacity: detectLoading || pressed ? 0.65 : 1,
                  },
                ]}
              >
                <Search size={13} color={colors.primaryBright} />
                <Text style={[styles.headerActionText, { color: colors.text }]}>
                  {detectLoading ? 'Scanning…' : 'Scan'}
                </Text>
              </Pressable>
            </View>
            {scannedCount > 0 ? (
              <Text style={[styles.caption, { color: colors.textSubtle, marginBottom: spacing.sm }]}>
                Scanned {scannedCount} historical transactions.
              </Text>
            ) : null}

            {detectLoading && suggestions.length === 0 ? (
              <View style={styles.inlineLoader}>
                <ActivityIndicator size="small" color={colors.primaryBright} />
              </View>
            ) : suggestions.length === 0 ? (
              <Text style={[styles.caption, { color: colors.textSubtle }]}>
                No recurring candidates detected yet. Tap Scan to analyze your transaction history.
              </Text>
            ) : (
              suggestions.map((s, idx) => {
                const k = `sug-${s.account_id}-${s.suggested_name}`;
                const busy = busyKey === k;
                const high = s.confidence === 'high';
                return (
                  <View
                    key={`${s.account_id}-${s.suggested_name}-${idx}`}
                    style={[
                      styles.eventRow,
                      idx > 0 && { borderTopWidth: 1, borderTopColor: colors.borderSubtle },
                    ]}
                  >
                    <View style={styles.eventTop}>
                      <View style={styles.flex1}>
                        <View style={styles.sugTitleRow}>
                          <Text style={[styles.bodyMed, { color: colors.text, flexShrink: 1 }]} numberOfLines={1}>
                            {s.suggested_name}
                          </Text>
                          <View
                            style={[
                              styles.miniBadge,
                              {
                                backgroundColor: high
                                  ? colors.primaryMuted
                                  : colors.warningMuted,
                              },
                            ]}
                          >
                            <Text
                              style={[
                                styles.micro,
                                {
                                  color: high ? colors.primaryBright : colors.warning,
                                  textTransform: 'uppercase',
                                },
                              ]}
                            >
                              {s.confidence}
                            </Text>
                          </View>
                        </View>
                        <Text style={[styles.caption, { color: colors.textSubtle }]} numberOfLines={1}>
                          {s.frequency} · {s.occurrences}x seen · Next {s.next_expected_date}
                        </Text>
                        <Text style={[styles.caption, { color: colors.textMuted }]} numberOfLines={1}>
                          {s.account_name}
                        </Text>
                      </View>
                      <Text
                        style={[
                          styles.amountText,
                          { color: s.type === 'income' ? colors.primaryBright : colors.text },
                        ]}
                        numberOfLines={1}
                      >
                        {formatMoney(s.average_amount_cents, 'USD', { masked: privacyMask })}
                      </Text>
                    </View>
                    <View style={styles.eventActions}>
                      <Pressable
                        disabled={busy}
                        onPress={() => void handleAcceptSuggestion(s)}
                        style={[
                          styles.eventBtn,
                          {
                            backgroundColor: colors.primary,
                            borderColor: colors.primary,
                            opacity: busy ? 0.6 : 1,
                          },
                        ]}
                      >
                        <Plus size={12} color="#FFFFFF" />
                        <Text style={[styles.eventBtnText, { color: '#FFFFFF' }]}>
                          {busy ? 'Creating…' : 'Create Rule'}
                        </Text>
                      </Pressable>
                    </View>
                  </View>
                );
              })
            )}
          </View>
        )}
      </ScrollView>

      {/* Add Rule Modal */}
      <Modal
        visible={showAdd}
        transparent
        animationType="slide"
        onRequestClose={() => setShowAdd(false)}
      >
        <KeyboardAvoidingView
          behavior={Platform.OS === 'ios' ? 'padding' : undefined}
          style={[styles.sheetBackdrop, { backgroundColor: colors.overlay }]}
        >
          <Pressable style={StyleSheet.absoluteFill} onPress={() => setShowAdd(false)} />
          <View
            style={[
              styles.sheet,
              {
                backgroundColor: colors.surface,
                borderColor: colors.border,
                paddingBottom: Math.max(insets.bottom, spacing.lg),
              },
            ]}
          >
            <View style={styles.modalHeader}>
              <Text style={[styles.sectionTitle, { color: colors.text, flex: 1, minWidth: 0 }]} numberOfLines={1}>
                {editingRule ? 'Edit Recurring Rule' : 'Add Recurring Rule'}
              </Text>
              <Pressable onPress={() => setShowAdd(false)} hitSlop={8}>
                <X size={20} color={colors.textMuted} />
              </Pressable>
            </View>

            <ScrollView
              style={styles.sheetScroll}
              keyboardDismissMode="on-drag"
              keyboardShouldPersistTaps="handled"
              showsVerticalScrollIndicator={false}
            >
              <Text style={[styles.label, { color: colors.textMuted }]}>Name</Text>
              <TextInput
                style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                placeholder="e.g. Rent, Payroll, Netflix"
                placeholderTextColor={colors.textSubtle}
                keyboardAppearance={colors.mode}
                value={ruleName}
                onChangeText={setRuleName}
              />

              <Text style={[styles.label, { color: colors.textMuted }]}>Account</Text>
              <ScrollView
                horizontal
                style={styles.pillScroll}
                showsHorizontalScrollIndicator={false}
                contentContainerStyle={styles.pillRow}
              >
                {accounts.map((acc) => {
                  const active = ruleAccountId === acc.id;
                  return (
                    <Pressable
                      key={acc.id}
                      onPress={() => setRuleAccountId(acc.id)}
                      style={[
                        styles.pill,
                        {
                          backgroundColor: active ? colors.primaryMuted : colors.inputBg,
                          borderColor: active ? colors.primary : colors.border,
                        },
                      ]}
                    >
                      <Text
                        style={[
                          styles.pillText,
                          { color: active ? colors.primaryBright : colors.textMuted },
                        ]}
                      >
                        {acc.custom_name || acc.name}
                      </Text>
                    </Pressable>
                  );
                })}
              </ScrollView>

              <Text style={[styles.label, { color: colors.textMuted }]}>Type</Text>
              <ScrollView
                horizontal
                style={styles.pillScroll}
                showsHorizontalScrollIndicator={false}
                contentContainerStyle={styles.pillRow}
              >
                {RULE_TYPES.map((t) => {
                  const active = ruleType === t;
                  return (
                    <Pressable
                      key={t}
                      onPress={() => setRuleType(t)}
                      style={[
                        styles.pill,
                        {
                          backgroundColor: active ? colors.primaryMuted : colors.inputBg,
                          borderColor: active ? colors.primary : colors.border,
                        },
                      ]}
                    >
                      <Text
                        style={[
                          styles.pillText,
                          {
                            color: active ? colors.primaryBright : colors.textMuted,
                            textTransform: 'capitalize',
                          },
                        ]}
                      >
                        {t}
                      </Text>
                    </Pressable>
                  );
                })}
              </ScrollView>

              <Text style={[styles.label, { color: colors.textMuted }]}>Amount ($)</Text>
              <TextInput
                style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                placeholder="e.g. 1500.00"
                placeholderTextColor={colors.textSubtle}
                keyboardType="decimal-pad"
                keyboardAppearance={colors.mode}
                value={ruleAmount}
                onChangeText={setRuleAmount}
              />

              <Text style={[styles.label, { color: colors.textMuted }]}>Frequency</Text>
              <ScrollView
                horizontal
                style={styles.pillScroll}
                showsHorizontalScrollIndicator={false}
                contentContainerStyle={styles.pillRow}
              >
                {FREQUENCIES.map((f) => {
                  const active = ruleFreq === f;
                  return (
                    <Pressable
                      key={f}
                      onPress={() => setRuleFreq(f)}
                      style={[
                        styles.pill,
                        {
                          backgroundColor: active ? colors.primaryMuted : colors.inputBg,
                          borderColor: active ? colors.primary : colors.border,
                        },
                      ]}
                    >
                      <Text
                        style={[
                          styles.pillText,
                          {
                            color: active ? colors.primaryBright : colors.textMuted,
                            textTransform: 'capitalize',
                          },
                        ]}
                      >
                        {f}
                      </Text>
                    </Pressable>
                  );
                })}
              </ScrollView>

              <Text style={[styles.label, { color: colors.textMuted }]}>Next Due Date (YYYY-MM-DD)</Text>
              <TextInput
                style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                autoCapitalize="none"
                keyboardAppearance={colors.mode}
                value={ruleDate}
                onChangeText={setRuleDate}
              />

              <View style={styles.switchRow}>
                <View style={styles.flex1}>
                  <Text style={[styles.bodyMed, { color: colors.text }]}>Auto-Post</Text>
                  <Text style={[styles.caption, { color: colors.textSubtle }]}>
                    Automatically record transaction on due date.
                  </Text>
                </View>
                <Switch
                  value={ruleAutoPost}
                  onValueChange={setRuleAutoPost}
                  ios_backgroundColor={colors.border}
                  trackColor={{ false: colors.border, true: colors.primary }}
                />
              </View>

              {editingRule ? (
                <View style={styles.switchRow}>
                  <View style={styles.flex1}>
                    <Text style={[styles.bodyMed, { color: colors.text }]}>Active</Text>
                    <Text style={[styles.caption, { color: colors.textSubtle }]}>
                      Include this rule in projections and upcoming bills.
                    </Text>
                  </View>
                  <Switch
                    value={ruleActive}
                    onValueChange={setRuleActive}
                    ios_backgroundColor={colors.border}
                    trackColor={{ false: colors.border, true: colors.primary }}
                  />
                </View>
              ) : null}

              {ruleError ? (
                <Text style={[styles.caption, { color: colors.danger, marginTop: spacing.sm }]}>
                  {ruleError}
                </Text>
              ) : null}

              <View style={styles.modalActions}>
                <Pressable
                  onPress={() => setShowAdd(false)}
                  style={[styles.cancelBtn, { borderColor: colors.border }]}
                >
                  <Text style={[styles.captionBold, { color: colors.textMuted }]}>Cancel</Text>
                </Pressable>
                <Pressable
                  disabled={ruleSaving}
                  onPress={() => void handleCreateRule()}
                  style={[
                    styles.saveBtn,
                    { backgroundColor: colors.primary, opacity: ruleSaving ? 0.7 : 1 },
                  ]}
                >
                  {ruleSaving ? (
                    <ActivityIndicator size="small" color="#FFFFFF" />
                  ) : (
                    <Text style={styles.saveBtnText}>Save Rule</Text>
                  )}
                </Pressable>
              </View>
            </ScrollView>
          </View>
        </KeyboardAvoidingView>
      </Modal>
    </View>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1 },
  tabBar: {
    paddingHorizontal: spacing.lg,
    paddingVertical: spacing.sm + 2,
    borderBottomWidth: 1,
  },
  segmented: {
    flexDirection: 'row',
    borderRadius: radius.md,
    borderWidth: 1,
    padding: 3,
    gap: 4,
  },
  segBtn: {
    flex: 1,
    paddingVertical: 7,
    borderRadius: radius.sm,
    alignItems: 'center',
  },
  segText: {
    ...typography.captionBold,
  },
  scrollContent: {
    padding: spacing.lg,
    gap: spacing.md,
  },
  center: { paddingVertical: 80, alignItems: 'center' },
  inlineLoader: { paddingVertical: 32, alignItems: 'center' },
  card: {
    borderRadius: radius.lg,
    borderWidth: 1,
    padding: spacing.lg,
  },
  sectionHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    marginBottom: spacing.md,
  },
  sectionHeaderInline: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
  },
  horizonRow: {
    flexDirection: 'row',
    gap: 4,
  },
  horizonPill: {
    paddingHorizontal: 8,
    paddingVertical: 4,
    borderRadius: radius.sm,
    borderWidth: 1,
  },
  ruleBtnRow: {
    flexDirection: 'row',
    gap: 6,
  },
  ruleMainRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.md,
  },
  priceChangeBanner: {
    marginTop: spacing.sm,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
    paddingHorizontal: spacing.sm + 2,
    paddingVertical: 6,
    borderRadius: radius.md,
    borderWidth: 1,
  },
  priceChangeBtn: {
    paddingHorizontal: spacing.sm + 2,
    paddingVertical: 4,
    borderRadius: radius.sm,
    flexShrink: 0,
  },
  sectionHeaderRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
    marginBottom: spacing.md,
  },
  sectionTitle: { ...typography.heading },
  headerActionBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    flexShrink: 0,
    gap: 5,
    paddingHorizontal: spacing.md,
    paddingVertical: 6,
    borderRadius: radius.md,
  },
  headerActionText: {
    ...typography.captionBold,
    fontSize: 12,
    color: '#FFFFFF',
  },
  summaryRow: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    gap: spacing.md,
  },
  flex1: { flex: 1, minWidth: 0 },
  micro: { ...typography.micro },
  caption: { ...typography.caption },
  captionBold: { ...typography.captionBold },
  bodyMed: { ...typography.bodyMedium },
  summaryVal: { ...typography.heading, ...tabularNums, marginTop: 2 },
  amountText: { ...typography.bodyBold, ...tabularNums, flexShrink: 0 },
  pillScroll: { flexGrow: 0, marginBottom: spacing.sm },
  pillRow: { gap: spacing.sm },
  pill: {
    paddingHorizontal: spacing.md,
    paddingVertical: 6,
    borderRadius: radius.full,
    borderWidth: 1,
    maxWidth: 180,
  },
  pillText: { ...typography.captionBold, fontSize: 12 },
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingVertical: spacing.md,
    gap: spacing.md,
  },
  eventRow: {
    paddingVertical: spacing.md,
    gap: spacing.sm,
  },
  eventTop: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.md,
  },
  eventActions: {
    flexDirection: 'row',
    gap: spacing.sm,
  },
  eventBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
    paddingHorizontal: spacing.md,
    paddingVertical: 6,
    borderRadius: radius.md,
    borderWidth: 1,
  },
  eventBtnText: {
    ...typography.captionBold,
    fontSize: 12,
  },
  badgeRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.xs,
    marginTop: 4,
  },
  miniBadge: {
    paddingHorizontal: 7,
    paddingVertical: 2,
    borderRadius: radius.full,
    flexShrink: 0,
  },
  ruleRight: {
    alignItems: 'flex-end',
    flexShrink: 0,
    gap: 6,
  },
  trashBtn: {
    padding: 6,
    borderRadius: radius.sm,
  },
  sugTitleRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.xs + 2,
  },
  sheetBackdrop: {
    flex: 1,
    justifyContent: 'flex-end',
  },
  sheet: {
    borderTopLeftRadius: radius.xl,
    borderTopRightRadius: radius.xl,
    borderWidth: 1,
    borderBottomWidth: 0,
    paddingHorizontal: spacing.xl,
    paddingTop: spacing.lg,
    maxHeight: '88%',
  },
  sheetScroll: {
    flexGrow: 0,
  },
  modalHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
    marginBottom: spacing.md,
  },
  label: {
    ...typography.captionBold,
    marginBottom: spacing.xs,
    marginTop: spacing.sm,
  },
  input: {
    borderWidth: 1,
    borderRadius: radius.md,
    paddingHorizontal: spacing.md,
    paddingVertical: 0,
    height: 46,
    ...typography.body,
  },
  switchRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.md,
    marginTop: spacing.md,
  },
  modalActions: {
    flexDirection: 'row',
    justifyContent: 'flex-end',
    gap: spacing.sm,
    marginTop: spacing.lg,
    marginBottom: spacing.sm,
  },
  cancelBtn: {
    borderWidth: 1,
    borderRadius: radius.md,
    paddingHorizontal: spacing.lg,
    height: 44,
    alignItems: 'center',
    justifyContent: 'center',
  },
  saveBtn: {
    borderRadius: radius.md,
    paddingHorizontal: spacing.xl,
    height: 44,
    alignItems: 'center',
    justifyContent: 'center',
  },
  saveBtnText: { ...typography.captionBold, color: '#FFFFFF' },
});
