import React, { useCallback, useEffect, useState } from 'react';
import {
  ActivityIndicator,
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
import {
  ChevronLeft,
  ChevronRight,
  RotateCcw,
  X,
} from 'lucide-react-native';
import { dollarsToCents, formatMoney, safeHexColor } from '@cashcache/core';
import type { BudgetCategoryView, MonthlyBudgetSummary } from '@cashcache/core';
import { useAuth } from '@/context/AuthContext';
import { radius, spacing, tabularNums, typography } from '@/theme';

function shiftMonth(monthKey: string, delta: number): string {
  const [y, m] = monthKey.split('-').map(Number);
  const d = new Date(Date.UTC(y, m - 1 + delta, 1));
  return d.toISOString().slice(0, 7);
}

function formatMonthTitle(monthKey: string): string {
  const [y, m] = monthKey.split('-').map(Number);
  const d = new Date(Date.UTC(y, m - 1, 15));
  return new Intl.DateTimeFormat('en-US', {
    month: 'long',
    year: 'numeric',
    timeZone: 'UTC',
  }).format(d);
}

export default function BudgetsScreen() {
  const { api, colors, privacyMask } = useAuth();
  const insets = useSafeAreaInsets();
  const [month, setMonth] = useState(() => new Date().toISOString().slice(0, 7));
  const [summary, setSummary] = useState<MonthlyBudgetSummary | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [editing, setEditing] = useState<BudgetCategoryView | null>(null);
  const [targetInput, setTargetInput] = useState('');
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
        const res = await api.getBudgets(month);
        setSummary(res);
      } catch (e) {
        setError(e instanceof Error ? e.message : 'Unable to load budgets.');
      } finally {
        setLoading(false);
        setRefreshing(false);
      }
    },
    [api, month]
  );

  useEffect(() => {
    void load(false);
  }, [load]);

  const openEdit = (item: BudgetCategoryView) => {
    setEditing(item);
    setTargetInput((item.budgeted_cents / 100).toFixed(2));
    setSaveError(null);
  };

  const handleSaveTarget = async () => {
    if (!editing) return;
    const cents = dollarsToCents(targetInput);
    if (cents < 0) {
      setSaveError('Target must be $0 or greater.');
      return;
    }
    setSaving(true);
    setSaveError(null);
    try {
      await api.upsertBudget(editing.category.id, month, {
        budgeted_cents: cents,
      });
      setEditing(null);
      await load(true);
    } catch (e) {
      setSaveError(e instanceof Error ? e.message : 'Failed to update target.');
    } finally {
      setSaving(false);
    }
  };

  return (
    <View style={[styles.container, { backgroundColor: colors.bg }]}>
      {/* Month Selector */}
      <View
        style={[
          styles.monthBar,
          { backgroundColor: colors.surface, borderBottomColor: colors.border },
        ]}
      >
        <Pressable
          onPress={() => setMonth((m) => shiftMonth(m, -1))}
          style={[styles.monthBtn, { backgroundColor: colors.surfaceAlt }]}
        >
          <ChevronLeft size={20} color={colors.text} />
        </Pressable>
        <Text style={[styles.monthTitle, { color: colors.text }]}>
          {formatMonthTitle(month)}
        </Text>
        <Pressable
          onPress={() => setMonth((m) => shiftMonth(m, 1))}
          style={[styles.monthBtn, { backgroundColor: colors.surfaceAlt }]}
        >
          <ChevronRight size={20} color={colors.text} />
        </Pressable>
      </View>

      <ScrollView
        contentContainerStyle={[
          styles.scrollContent,
          { paddingBottom: Math.max(insets.bottom, spacing.lg) + spacing.lg },
        ]}
        refreshControl={
          <RefreshControl
            refreshing={refreshing}
            onRefresh={() => void load(true)}
            tintColor={colors.primaryBright}
          />
        }
      >
        {loading && !summary ? (
          <View style={styles.center}>
            <ActivityIndicator size="large" color={colors.primaryBright} />
          </View>
        ) : error && !summary ? (
          <View style={[styles.card, { backgroundColor: colors.dangerMuted, borderColor: colors.danger }]}>
            <Text style={[styles.errorText, { color: colors.danger }]}>{error}</Text>
          </View>
        ) : summary ? (
          <>
            {/* Summary Card */}
            <View
              style={[
                styles.card,
                { backgroundColor: colors.surface, borderColor: colors.border },
              ]}
            >
              <View style={styles.summaryGrid}>
                <View style={styles.summaryItem}>
                  <Text style={[styles.micro, { color: colors.textSubtle }]}>Budgeted</Text>
                  <Text
                    style={[styles.summaryVal, { color: colors.text }]}
                    numberOfLines={1}
                    adjustsFontSizeToFit
                    minimumFontScale={0.68}
                  >
                    {formatMoney(summary.total_budgeted_cents, 'USD', {
                      masked: privacyMask,
                    })}
                  </Text>
                </View>
                <View style={styles.summaryItem}>
                  <Text style={[styles.micro, { color: colors.textSubtle }]}>Spent</Text>
                  <Text
                    style={[styles.summaryVal, { color: colors.text }]}
                    numberOfLines={1}
                    adjustsFontSizeToFit
                    minimumFontScale={0.68}
                  >
                    {formatMoney(summary.total_spent_cents, 'USD', {
                      masked: privacyMask,
                    })}
                  </Text>
                </View>
                <View style={styles.summaryItem}>
                  <Text style={[styles.micro, { color: colors.textSubtle }]}>Available</Text>
                  <Text
                    style={[
                      styles.summaryVal,
                      {
                        color:
                          summary.total_available_cents < 0
                            ? colors.danger
                            : colors.primaryBright,
                      },
                    ]}
                    numberOfLines={1}
                    adjustsFontSizeToFit
                    minimumFontScale={0.68}
                  >
                    {formatMoney(summary.total_available_cents, 'USD', {
                      masked: privacyMask,
                    })}
                  </Text>
                </View>
              </View>
              {summary.total_rollover_in_cents !== 0 ? (
                <View style={[styles.rolloverPill, { backgroundColor: colors.infoMuted }]}>
                  <RotateCcw size={13} color={colors.info} />
                  <Text style={[styles.rolloverPillText, { color: colors.info }]}>
                    Rollover in:{' '}
                    {formatMoney(summary.total_rollover_in_cents, 'USD', {
                      masked: privacyMask,
                    })}
                  </Text>
                </View>
              ) : null}
            </View>

            {/* Category Groups */}
            {summary.groups.map((group) => (
              <View
                key={group.id}
                style={[
                  styles.card,
                  { backgroundColor: colors.surface, borderColor: colors.border },
                ]}
              >
                <View style={styles.groupHeader}>
                  <Text style={[styles.groupTitle, { color: colors.text }]} numberOfLines={1}>
                    {group.name}
                  </Text>
                  <Text style={[styles.groupTotals, { color: colors.textMuted }]} numberOfLines={1}>
                    {formatMoney(group.spent_cents, 'USD', { masked: privacyMask })} /{' '}
                    {formatMoney(group.budgeted_cents, 'USD', { masked: privacyMask })}
                  </Text>
                </View>

                {group.categories.map((item, idx) => {
                  const pct = Math.max(0, Math.min(100, item.progress_pct));
                  const isOver = item.available_cents < 0;
                  const barColor = isOver
                    ? colors.danger
                    : pct >= 85
                      ? colors.warning
                      : safeHexColor(item.category.color, colors.primary);
                  return (
                    <Pressable
                      key={item.category.id}
                      onPress={() => openEdit(item)}
                      style={[
                        styles.catRow,
                        idx > 0 && {
                          borderTopWidth: 1,
                          borderTopColor: colors.borderSubtle,
                        },
                      ]}
                    >
                      <View style={styles.catTop}>
                        <View style={styles.catNameWrap}>
                          <Text
                            style={[styles.catName, { color: colors.text }]}
                            numberOfLines={1}
                          >
                            {item.category.name}
                          </Text>
                          {item.category.rollover_enabled ? (
                            <View
                              style={[
                                styles.miniBadge,
                                { backgroundColor: colors.infoMuted },
                              ]}
                            >
                              <RotateCcw size={10} color={colors.info} />
                              <Text style={[styles.miniBadgeText, { color: colors.info }]}>
                                {item.rollover_in_cents !== 0
                                  ? formatMoney(item.rollover_in_cents, 'USD', {
                                      masked: privacyMask,
                                    })
                                  : 'Rollover'}
                              </Text>
                            </View>
                          ) : null}
                        </View>
                        <Text
                          style={[
                            styles.availText,
                            { color: isOver ? colors.danger : colors.primaryBright },
                          ]}
                          numberOfLines={1}
                        >
                          {formatMoney(item.available_cents, 'USD', {
                            masked: privacyMask,
                          })}
                        </Text>
                      </View>
                      <View
                        style={[styles.track, { backgroundColor: colors.surfaceAlt }]}
                      >
                        <View
                          style={[
                            styles.fill,
                            { width: `${pct}%`, backgroundColor: barColor },
                          ]}
                        />
                      </View>
                      <View style={styles.catMeta}>
                        <Text style={[styles.caption, { color: colors.textSubtle, ...tabularNums }]} numberOfLines={1}>
                          Spent {formatMoney(item.spent_cents, 'USD', { masked: privacyMask })}
                        </Text>
                        <Text style={[styles.caption, { color: colors.textMuted, ...tabularNums, flexShrink: 1 }]} numberOfLines={1}>
                          Target{' '}
                          {formatMoney(item.budgeted_cents, 'USD', {
                            masked: privacyMask,
                          })}
                          {item.inherited_budget ? ' (inherited)' : ''}
                        </Text>
                      </View>
                    </Pressable>
                  );
                })}
              </View>
            ))}
          </>
        ) : null}
      </ScrollView>

      {/* Edit Monthly Target Modal */}
      <Modal
        visible={editing !== null}
        transparent
        animationType="fade"
        onRequestClose={() => setEditing(null)}
      >
        <KeyboardAvoidingView
          behavior={Platform.OS === 'ios' ? 'padding' : undefined}
          style={[styles.backdrop, { backgroundColor: colors.overlay }]}
        >
          <Pressable style={StyleSheet.absoluteFill} onPress={() => setEditing(null)} />
          <View
            style={[
              styles.modalCard,
              { backgroundColor: colors.surface, borderColor: colors.border },
            ]}
          >
            <View style={styles.modalHeader}>
              <Text style={[styles.modalTitle, { color: colors.text }]}>
                Edit Budget Target
              </Text>
              <Pressable onPress={() => setEditing(null)}>
                <X size={20} color={colors.textMuted} />
              </Pressable>
            </View>
            {editing ? (
              <>
                <Text style={[styles.caption, { color: colors.textMuted, marginBottom: spacing.md }]}>
                  {editing.category.name} · {formatMonthTitle(month)}
                </Text>
                <Text style={[styles.captionBold, { color: colors.textMuted, marginBottom: spacing.xs }]}>
                  Monthly Target ($)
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
                  keyboardType="decimal-pad"
                  keyboardAppearance={colors.mode}
                  value={targetInput}
                  onChangeText={setTargetInput}
                  autoFocus
                />
                {saveError ? (
                  <Text style={[styles.errorText, { color: colors.danger, marginTop: spacing.sm }]}>
                    {saveError}
                  </Text>
                ) : null}
                <View style={styles.modalActions}>
                  <Pressable
                    onPress={() => setEditing(null)}
                    style={[styles.cancelBtn, { borderColor: colors.border }]}
                  >
                    <Text style={[styles.captionBold, { color: colors.textMuted }]}>
                      Cancel
                    </Text>
                  </Pressable>
                  <Pressable
                    disabled={saving}
                    onPress={() => void handleSaveTarget()}
                    style={[
                      styles.saveBtn,
                      { backgroundColor: colors.primary, opacity: saving ? 0.7 : 1 },
                    ]}
                  >
                    {saving ? (
                      <ActivityIndicator size="small" color="#FFFFFF" />
                    ) : (
                      <Text style={styles.saveBtnText}>Save Target</Text>
                    )}
                  </Pressable>
                </View>
              </>
            ) : null}
          </View>
        </KeyboardAvoidingView>
      </Modal>
    </View>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1 },
  monthBar: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: spacing.lg,
    paddingVertical: spacing.md,
    borderBottomWidth: 1,
  },
  monthBtn: {
    width: 36,
    height: 36,
    borderRadius: radius.full,
    alignItems: 'center',
    justifyContent: 'center',
  },
  monthTitle: { ...typography.heading },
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
  summaryGrid: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    gap: spacing.sm,
  },
  summaryItem: { flex: 1, minWidth: 0 },
  micro: { ...typography.micro, marginBottom: 2 },
  summaryVal: { ...typography.bodyBold, ...tabularNums },
  rolloverPill: {
    marginTop: spacing.md,
    alignSelf: 'flex-start',
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    paddingHorizontal: 10,
    paddingVertical: 4,
    borderRadius: radius.full,
  },
  rolloverPillText: { ...typography.micro },
  groupHeader: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    gap: spacing.sm,
    marginBottom: spacing.sm,
  },
  groupTitle: { ...typography.heading, flex: 1, minWidth: 0 },
  groupTotals: { ...typography.captionBold, ...tabularNums, flexShrink: 0 },
  catRow: {
    paddingVertical: spacing.md,
  },
  catTop: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    marginBottom: spacing.xs,
    gap: spacing.sm,
  },
  catNameWrap: {
    flex: 1,
    minWidth: 0,
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
  },
  catName: { ...typography.bodyMedium, flexShrink: 1 },
  miniBadge: {
    flexDirection: 'row',
    alignItems: 'center',
    flexShrink: 0,
    gap: 4,
    paddingHorizontal: 6,
    paddingVertical: 2,
    borderRadius: radius.full,
  },
  miniBadgeText: { ...typography.micro },
  availText: { ...typography.bodyBold, ...tabularNums, flexShrink: 0 },
  track: {
    height: 6,
    borderRadius: 3,
    overflow: 'hidden',
  },
  fill: {
    height: '100%',
    borderRadius: 3,
  },
  catMeta: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    gap: spacing.sm,
    marginTop: 5,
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
    marginBottom: spacing.xs,
  },
  modalTitle: { ...typography.heading },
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
  saveBtnText: {
    ...typography.captionBold,
    color: '#FFFFFF',
  },
});
