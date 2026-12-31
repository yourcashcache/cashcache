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
  Text,
  TextInput,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { History, Plus, X } from 'lucide-react-native';
import {
  dollarsToCents,
  formatAccountType,
  formatCompactDollars,
  formatMoney,
  todayISO,
} from '@cashcache/core';
import type { Account, NetWorthHistory } from '@cashcache/core';
import { useAuth } from '@/context/AuthContext';
import { BalanceChart } from '@/components/BalanceChart';
import { radius, spacing, tabularNums, typography } from '@/theme';

const RANGES = ['1M', '3M', '6M', 'YTD', '1Y', 'ALL'] as const;
type RangeKey = (typeof RANGES)[number];

export default function NetWorthScreen() {
  const { api, colors, privacyMask } = useAuth();
  const insets = useSafeAreaInsets();
  const [range, setRange] = useState<RangeKey>('6M');
  const [data, setData] = useState<NetWorthHistory | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [backfilling, setBackfilling] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [snapshotAccount, setSnapshotAccount] = useState<Account | null>(null);
  const [balanceInput, setBalanceInput] = useState('');
  const [snapshotDate, setSnapshotDate] = useState(todayISO());
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<string | null>(null);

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
        const res = await api.getNetWorth(range);
        setData(res);
      } catch (e) {
        setError(e instanceof Error ? e.message : 'Unable to load net worth.');
      } finally {
        setLoading(false);
        setRefreshing(false);
      }
    },
    [api, range]
  );

  useEffect(() => {
    void load(false);
  }, [load]);

  const handleBackfill = async () => {
    setBackfilling(true);
    try {
      const res = await api.backfillNetWorth();
      await load(true);
      Alert.alert(
        'Backfill Complete',
        res.inserted > 0
          ? `Inserted ${res.inserted} historical snapshot${res.inserted === 1 ? '' : 's'}.`
          : 'Historical net worth snapshots are already up to date.'
      );
    } catch (e) {
      Alert.alert(
        'Backfill Failed',
        e instanceof Error ? e.message : 'Unable to backfill net worth history.'
      );
    } finally {
      setBackfilling(false);
    }
  };

  const groupedAccounts = useMemo(() => {
    const groups = new Map<string, Account[]>();
    for (const acc of data?.accounts ?? []) {
      const list = groups.get(acc.type) ?? [];
      list.push(acc);
      groups.set(acc.type, list);
    }
    const order: Account['type'][] = [
      'depository',
      'investment',
      'asset',
      'credit',
      'loan',
      'liability',
    ];
    return order
      .filter((t) => groups.has(t))
      .map((t) => ({ type: t, label: formatAccountType(t), accounts: groups.get(t)! }));
  }, [data]);

  const chartPoints = useMemo(
    () =>
      (data?.series ?? []).map((p) => ({
        date: p.date,
        valueCents: p.net_worth_cents,
      })),
    [data]
  );

  const openSnapshot = (acc: Account) => {
    setSnapshotAccount(acc);
    setBalanceInput((acc.current_balance_cents / 100).toFixed(2));
    setSnapshotDate(todayISO());
    setSaveError(null);
  };

  const handleSaveSnapshot = async () => {
    if (!snapshotAccount) return;
    if (!/^\d{4}-\d{2}-\d{2}$/.test(snapshotDate.trim())) {
      setSaveError('Date must be YYYY-MM-DD.');
      return;
    }
    const cents = dollarsToCents(balanceInput);
    setSaving(true);
    setSaveError(null);
    try {
      await api.updateBalance(snapshotAccount.id, cents, snapshotDate.trim());
      setSnapshotAccount(null);
      await load(true);
    } catch (e) {
      setSaveError(e instanceof Error ? e.message : 'Failed to save balance snapshot.');
    } finally {
      setSaving(false);
    }
  };

  const changePositive = (data?.change_cents ?? 0) >= 0;

  return (
    <ScrollView
      style={[styles.container, { backgroundColor: colors.bg }]}
      contentContainerStyle={[
        styles.scrollContent,
        { paddingBottom: Math.max(insets.bottom, spacing.lg) + spacing.lg },
      ]}
      keyboardDismissMode="on-drag"
      refreshControl={
        <RefreshControl
          refreshing={refreshing}
          onRefresh={() => void load(true)}
          tintColor={colors.primaryBright}
        />
      }
    >
      {loading && !data ? (
        <View style={styles.center}>
          <ActivityIndicator size="large" color={colors.primaryBright} />
        </View>
      ) : error && !data ? (
        <View style={[styles.card, { backgroundColor: colors.dangerMuted, borderColor: colors.danger }]}>
          <Text style={[styles.errorText, { color: colors.danger }]}>{error}</Text>
        </View>
      ) : data ? (
        <>
          <View
            style={[
              styles.card,
              { backgroundColor: colors.surface, borderColor: colors.border },
            ]}
          >
            <View style={styles.heroHeader}>
              <Text style={[styles.label, { color: colors.textMuted }]} numberOfLines={1}>
                Current Net Worth
              </Text>
              <Pressable
                onPress={() => void handleBackfill()}
                disabled={backfilling}
                style={({ pressed }) => [
                  styles.backfillBtn,
                  {
                    backgroundColor: colors.surfaceAlt,
                    borderColor: colors.border,
                    opacity: backfilling || pressed ? 0.65 : 1,
                  },
                ]}
              >
                <History size={12} color={colors.primaryBright} />
                <Text style={[styles.backfillText, { color: colors.text }]}>
                  {backfilling ? 'Working…' : 'Backfill'}
                </Text>
              </Pressable>
            </View>
            <Text
              style={[styles.heroValue, { color: colors.text }]}
              numberOfLines={1}
              adjustsFontSizeToFit
              minimumFontScale={0.68}
            >
              {formatMoney(data.current_net_worth_cents, 'USD', { masked: privacyMask })}
            </Text>
            <Text
              style={[
                styles.deltaText,
                { color: changePositive ? colors.primaryBright : colors.danger },
              ]}
              numberOfLines={1}
              adjustsFontSizeToFit
              minimumFontScale={0.68}
            >
              {changePositive ? '+' : ''}
              {formatMoney(data.change_cents, 'USD', { masked: privacyMask })} (
              {data.change_pct.toFixed(1)}%) over {range}
            </Text>

            <View style={styles.rangeRow}>
              {RANGES.map((r) => {
                const active = range === r;
                return (
                  <Pressable
                    key={r}
                    onPress={() => setRange(r)}
                    style={[
                      styles.rangeBtn,
                      {
                        backgroundColor: active ? colors.primary : colors.inputBg,
                        borderColor: active ? colors.primary : colors.border,
                      },
                    ]}
                  >
                    <Text
                      style={[
                        styles.rangeText,
                        { color: active ? '#FFFFFF' : colors.textMuted },
                      ]}
                      numberOfLines={1}
                    >
                      {r}
                    </Text>
                  </Pressable>
                );
              })}
            </View>

            <BalanceChart
              points={chartPoints}
              colors={colors}
              masked={privacyMask}
              strokeColor={changePositive ? colors.primaryBright : colors.danger}
              formatLabel={(c) => formatCompactDollars(c / 100, { masked: privacyMask })}
            />

            <View style={styles.breakdownRow}>
              <View style={styles.breakdownItem}>
                <Text style={[styles.micro, { color: colors.textSubtle }]}>Cash</Text>
                <Text
                  style={[styles.breakdownVal, { color: colors.text }]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.68}
                >
                  {formatCompactDollars(data.cash_cents / 100, { masked: privacyMask })}
                </Text>
              </View>
              <View style={styles.breakdownItem}>
                <Text style={[styles.micro, { color: colors.textSubtle }]}>Investments</Text>
                <Text
                  style={[styles.breakdownVal, { color: colors.text }]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.68}
                >
                  {formatCompactDollars(data.investments_cents / 100, {
                    masked: privacyMask,
                  })}
                </Text>
              </View>
              <View style={styles.breakdownItem}>
                <Text style={[styles.micro, { color: colors.textSubtle }]}>Other</Text>
                <Text
                  style={[styles.breakdownVal, { color: colors.text }]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.68}
                >
                  {formatCompactDollars(data.other_assets_cents / 100, {
                    masked: privacyMask,
                  })}
                </Text>
              </View>
              <View style={styles.breakdownItem}>
                <Text style={[styles.micro, { color: colors.textSubtle }]}>Debt</Text>
                <Text
                  style={[styles.breakdownVal, { color: colors.danger }]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.68}
                >
                  {formatCompactDollars(data.liabilities_cents / 100, {
                    masked: privacyMask,
                  })}
                </Text>
              </View>
            </View>
          </View>

          {groupedAccounts.map((group) => (
            <View
              key={group.type}
              style={[
                styles.card,
                { backgroundColor: colors.surface, borderColor: colors.border },
              ]}
            >
              <Text style={[styles.groupTitle, { color: colors.text }]} numberOfLines={1}>
                {group.label}
              </Text>
              {group.accounts.map((acc, idx) => (
                <Pressable
                  key={acc.id}
                  onPress={() => openSnapshot(acc)}
                  style={[
                    styles.accRow,
                    idx > 0 && {
                      borderTopWidth: 1,
                      borderTopColor: colors.borderSubtle,
                    },
                  ]}
                >
                  <View style={styles.flex1}>
                    <Text style={[styles.accName, { color: colors.text }]} numberOfLines={1}>
                      {acc.custom_name || acc.name}
                    </Text>
                    <Text style={[styles.caption, { color: colors.textSubtle }]} numberOfLines={1}>
                      {acc.institution_name || acc.subtype}
                      {acc.mask ? ` · ••${acc.mask}` : ''}
                    </Text>
                  </View>
                  <View style={styles.accRight}>
                    <Text style={[styles.accBalance, { color: colors.text }]} numberOfLines={1}>
                      {formatMoney(acc.current_balance_cents, acc.currency, {
                        masked: privacyMask,
                      })}
                    </Text>
                    <View style={styles.snapHint}>
                      <Plus size={11} color={colors.primaryBright} />
                      <Text style={[styles.micro, { color: colors.primaryBright }]}>
                        Snapshot
                      </Text>
                    </View>
                  </View>
                </Pressable>
              ))}
            </View>
          ))}
        </>
      ) : null}

      <Modal
        visible={snapshotAccount !== null}
        transparent
        animationType="fade"
        onRequestClose={() => setSnapshotAccount(null)}
      >
        <KeyboardAvoidingView
          behavior={Platform.OS === 'ios' ? 'padding' : undefined}
          style={[styles.backdrop, { backgroundColor: colors.overlay }]}
        >
          <Pressable style={StyleSheet.absoluteFill} onPress={() => setSnapshotAccount(null)} />
          <View
            style={[
              styles.modalCard,
              { backgroundColor: colors.surface, borderColor: colors.border },
            ]}
          >
            <View style={styles.modalHeader}>
              <Text style={[styles.modalTitle, { color: colors.text }]} numberOfLines={1}>
                Update Balance Snapshot
              </Text>
              <Pressable onPress={() => setSnapshotAccount(null)} hitSlop={8}>
                <X size={20} color={colors.textMuted} />
              </Pressable>
            </View>
            {snapshotAccount ? (
              <>
                <Text
                  style={[
                    styles.caption,
                    { color: colors.textMuted, marginBottom: spacing.md },
                  ]}
                  numberOfLines={1}
                >
                  {snapshotAccount.custom_name || snapshotAccount.name}
                </Text>

                <Text style={[styles.captionBold, { color: colors.textMuted, marginBottom: spacing.xs }]}>
                  Balance ($)
                </Text>
                <TextInput
                  style={[
                    styles.input,
                    {
                      backgroundColor: colors.inputBg,
                      borderColor: colors.border,
                      color: colors.text,
                    },
                  ]}
                  keyboardType="numbers-and-punctuation"
                  keyboardAppearance={colors.mode}
                  value={balanceInput}
                  onChangeText={setBalanceInput}
                />

                <Text
                  style={[
                    styles.captionBold,
                    { color: colors.textMuted, marginBottom: spacing.xs, marginTop: spacing.md },
                  ]}
                >
                  Snapshot Date (YYYY-MM-DD)
                </Text>
                <TextInput
                  style={[
                    styles.input,
                    {
                      backgroundColor: colors.inputBg,
                      borderColor: colors.border,
                      color: colors.text,
                    },
                  ]}
                  autoCapitalize="none"
                  keyboardAppearance={colors.mode}
                  value={snapshotDate}
                  onChangeText={setSnapshotDate}
                />

                {saveError ? (
                  <Text style={[styles.errorText, { color: colors.danger, marginTop: spacing.sm }]}>
                    {saveError}
                  </Text>
                ) : null}

                <View style={styles.modalActions}>
                  <Pressable
                    onPress={() => setSnapshotAccount(null)}
                    style={[styles.cancelBtn, { borderColor: colors.border }]}
                  >
                    <Text style={[styles.captionBold, { color: colors.textMuted }]}>
                      Cancel
                    </Text>
                  </Pressable>
                  <Pressable
                    disabled={saving}
                    onPress={() => void handleSaveSnapshot()}
                    style={[
                      styles.saveBtn,
                      { backgroundColor: colors.primary, opacity: saving ? 0.7 : 1 },
                    ]}
                  >
                    {saving ? (
                      <ActivityIndicator size="small" color="#FFFFFF" />
                    ) : (
                      <Text style={styles.saveBtnText}>Save Snapshot</Text>
                    )}
                  </Pressable>
                </View>
              </>
            ) : null}
          </View>
        </KeyboardAvoidingView>
      </Modal>
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1 },
  scrollContent: {
    padding: spacing.lg,
    gap: spacing.md,
  },
  center: { paddingVertical: 80, alignItems: 'center' },
  card: {
    borderRadius: radius.lg,
    borderWidth: 1,
    padding: spacing.lg,
  },
  heroHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
  },
  label: {
    ...typography.captionBold,
    textTransform: 'uppercase',
    letterSpacing: 0.6,
    flex: 1,
    minWidth: 0,
  },
  backfillBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    flexShrink: 0,
    gap: 5,
    paddingHorizontal: spacing.md,
    paddingVertical: 5,
    borderRadius: radius.md,
    borderWidth: 1,
  },
  backfillText: {
    ...typography.captionBold,
    fontSize: 12,
  },
  heroValue: {
    ...typography.hero,
    ...tabularNums,
    marginTop: spacing.xs,
  },
  deltaText: {
    ...typography.captionBold,
    ...tabularNums,
    marginTop: 4,
    marginBottom: spacing.md,
  },
  rangeRow: {
    flexDirection: 'row',
    gap: spacing.xs,
    marginBottom: spacing.md,
  },
  rangeBtn: {
    flex: 1,
    paddingVertical: 6,
    borderRadius: radius.sm + 2,
    borderWidth: 1,
    alignItems: 'center',
  },
  rangeText: { ...typography.captionBold, fontSize: 12 },
  breakdownRow: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    marginTop: spacing.md,
    gap: spacing.sm,
  },
  breakdownItem: { flex: 1, minWidth: 0 },
  micro: { ...typography.micro },
  breakdownVal: { ...typography.captionBold, ...tabularNums, marginTop: 2 },
  groupTitle: { ...typography.heading, marginBottom: spacing.sm },
  accRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingVertical: spacing.md,
    gap: spacing.md,
  },
  flex1: { flex: 1, minWidth: 0 },
  accName: { ...typography.bodyMedium },
  accRight: { alignItems: 'flex-end', flexShrink: 0 },
  accBalance: { ...typography.bodyBold, ...tabularNums },
  snapHint: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 2,
    marginTop: 2,
  },
  caption: { ...typography.caption },
  captionBold: { ...typography.captionBold },
  errorText: { ...typography.caption },
  backdrop: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    padding: spacing.xl,
  },
  modalCard: {
    width: '100%',
    maxWidth: 380,
    borderRadius: radius.lg,
    borderWidth: 1,
    padding: spacing.xl,
  },
  modalHeader: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    gap: spacing.sm,
    marginBottom: spacing.xs,
  },
  modalTitle: { ...typography.heading, flex: 1, minWidth: 0 },
  input: {
    borderWidth: 1,
    borderRadius: radius.md,
    paddingHorizontal: spacing.md,
    paddingVertical: 0,
    height: 46,
    ...typography.body,
  },
  modalActions: {
    flexDirection: 'row',
    justifyContent: 'flex-end',
    gap: spacing.sm,
    marginTop: spacing.lg,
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
