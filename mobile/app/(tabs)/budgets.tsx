import React, { useCallback, useEffect, useState } from 'react';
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
import { useRouter } from 'expo-router';
import {
  AlertTriangle,
  ChevronLeft,
  ChevronRight,
  Plus,
  RotateCcw,
  Sparkles,
  X,
} from 'lucide-react-native';
import {
  applyCategoryPack,
  CATEGORY_PACKS,
  dollarsToCents,
  existingCategoryNamesSet,
  formatMoney,
  parseOptionalNonNegativeCents,
  safeHexColor,
} from '@cashcache/core';
import type {
  BudgetCategoryView,
  CategoryGroup,
  CategoryPack,
  MonthlyBudgetSummary,
} from '@cashcache/core';
import { useAuth } from '@/context/AuthContext';
import { MoneyTextInput } from '@/components/MoneyTextInput';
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

const CAT_COLORS = ['#10B981', '#38BDF8', '#818CF8', '#F59E0B', '#F43F5E', '#EC4899', '#14B8A6'];
const GROUP_KINDS: ('expense' | 'income' | 'transfer')[] = ['expense', 'income', 'transfer'];

export default function BudgetsScreen() {
  const { api, colors, privacyMask } = useAuth();
  const insets = useSafeAreaInsets();
  const router = useRouter();
  const [month, setMonth] = useState(() => new Date().toISOString().slice(0, 7));
  const [summary, setSummary] = useState<MonthlyBudgetSummary | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [autoFilling, setAutoFilling] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Edit Budget + Rollover modal
  const [editing, setEditing] = useState<BudgetCategoryView | null>(null);
  const [targetInput, setTargetInput] = useState('');
  const [rolloverEnabled, setRolloverEnabled] = useState(false);
  const [rolloverAllowNeg, setRolloverAllowNeg] = useState(false);
  const [rolloverCapInput, setRolloverCapInput] = useState('');
  const [rolloverOverrideInput, setRolloverOverrideInput] = useState('');
  const [budgetCadence, setBudgetCadence] = useState<'monthly' | 'quarterly' | 'annual'>('monthly');
  const [sinkingTargetInput, setSinkingTargetInput] = useState('');
  const [sinkingDateInput, setSinkingDateInput] = useState('');
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<string | null>(null);

  // Create Category / Group / Packs modal
  const [showAddCat, setShowAddCat] = useState(false);
  const [addMode, setAddMode] = useState<'category' | 'group' | 'packs'>('category');
  const [packBusyId, setPackBusyId] = useState<string | null>(null);
  const [newCatName, setNewCatName] = useState('');
  const [newCatGroupId, setNewCatGroupId] = useState('');
  const [newCatColor, setNewCatColor] = useState(CAT_COLORS[0]);
  const [newCatRollover, setNewCatRollover] = useState(false);
  const [newGroupName, setNewGroupName] = useState('');
  const [newGroupKind, setNewGroupKind] = useState<'expense' | 'income' | 'transfer'>('expense');
  const [addBusy, setAddBusy] = useState(false);
  const [addError, setAddError] = useState<string | null>(null);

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

  const handleAutofill = async () => {
    setAutoFilling(true);
    try {
      const res = await api.autofillBudgets(month, 3, false);
      await load(true);
      Alert.alert(
        'Auto-Fill Complete',
        res.updated > 0
          ? `Filled ${res.updated} budget target${res.updated === 1 ? '' : 's'} from your 3-month average spend.`
          : 'All budget categories already have targets set.'
      );
    } catch (e) {
      Alert.alert(
        'Auto-Fill Failed',
        e instanceof Error ? e.message : 'Unable to auto-fill budgets.'
      );
    } finally {
      setAutoFilling(false);
    }
  };

  const openAddModal = () => {
    setAddMode(summary && summary.groups.length > 0 ? 'category' : 'group');
    setNewCatName('');
    setNewCatGroupId(summary?.groups[0]?.id ?? '');
    setNewCatColor(CAT_COLORS[0]);
    setNewCatRollover(false);
    setNewGroupName('');
    setNewGroupKind('expense');
    setAddError(null);
    setShowAddCat(true);
  };

  const handleCreateCatOrGroup = async () => {
    setAddBusy(true);
    setAddError(null);
    try {
      if (addMode === 'group') {
        if (!newGroupName.trim()) {
          setAddError('Group name is required.');
          setAddBusy(false);
          return;
        }
        const g = await api.createCategoryGroup({
          name: newGroupName.trim(),
          kind: newGroupKind,
        });
        setNewCatGroupId(g.id);
        setNewGroupName('');
        setAddMode('category');
        await load(true);
        setAddBusy(false);
        return;
      }
      if (!newCatName.trim()) {
        setAddError('Category name is required.');
        setAddBusy(false);
        return;
      }
      if (!newCatGroupId) {
        setAddError('Select or create a category group first.');
        setAddBusy(false);
        return;
      }
      await api.createCategory({
        group_id: newCatGroupId,
        name: newCatName.trim(),
        color: newCatColor,
        rollover_enabled: newCatRollover,
      });
      setShowAddCat(false);
      await load(true);
    } catch (e) {
      setAddError(e instanceof Error ? e.message : 'Failed to save.');
    } finally {
      setAddBusy(false);
    }
  };

  const handleApplyPack = async (pack: CategoryPack) => {
    setPackBusyId(pack.id);
    setAddError(null);
    try {
      const existingGroups: CategoryGroup[] = (summary?.groups ?? []).map((g) => ({
        id: g.id,
        name: g.name,
        kind: g.kind,
        sort_order: 0,
        categories: g.categories.map((c) => c.category),
      }));
      const res = await applyCategoryPack(api, pack, existingGroups);
      await load(true);
      Alert.alert(
        pack.title,
        res.createdCount > 0
          ? `Added ${res.createdCount} categor${res.createdCount === 1 ? 'y' : 'ies'}${res.skippedCount > 0 ? ` (${res.skippedCount} already existed)` : ''}.`
          : 'All categories in this pack are already added.'
      );
    } catch (e) {
      setAddError(e instanceof Error ? e.message : 'Failed to add pack.');
    } finally {
      setPackBusyId(null);
    }
  };

  const openEdit = (item: BudgetCategoryView) => {
    setEditing(item);
    setTargetInput((item.budgeted_cents / 100).toFixed(2));
    setRolloverEnabled(Boolean(item.category.rollover_enabled));
    setRolloverAllowNeg(Boolean(item.category.rollover_allow_negative));
    setRolloverCapInput(
      item.category.rollover_cap_cents != null
        ? (item.category.rollover_cap_cents / 100).toFixed(2)
        : ''
    );
    setRolloverOverrideInput(
      item.rollover_override_cents != null
        ? (item.rollover_override_cents / 100).toFixed(2)
        : ''
    );
    setBudgetCadence(item.category.budget_cadence || 'monthly');
    setSinkingTargetInput(
      item.category.sinking_target_cents && item.category.sinking_target_cents > 0
        ? (item.category.sinking_target_cents / 100).toFixed(2)
        : ''
    );
    setSinkingDateInput(item.category.sinking_target_date ?? '');
    setSaveError(null);
  };

  const handleSaveTarget = async (clearOverride = false) => {
    if (!editing) return;
    const cents = dollarsToCents(targetInput);
    if (cents < 0) {
      setSaveError('Target must be $0 or greater.');
      return;
    }
    const parsedCap = parseOptionalNonNegativeCents(rolloverCapInput);
    if (!parsedCap.ok) {
      setSaveError(`Rollover cap: ${parsedCap.error}`);
      return;
    }
    setSaving(true);
    setSaveError(null);
    try {
      const sinkCents = sinkingTargetInput.trim()
        ? Math.max(0, dollarsToCents(sinkingTargetInput))
        : 0;
      await api.updateCategory(editing.category.id, {
        rollover_enabled: rolloverEnabled,
        rollover_allow_negative: rolloverAllowNeg,
        rollover_cap_cents: parsedCap.cents,
        budget_cadence: budgetCadence,
        sinking_target_cents: sinkCents > 0 ? sinkCents : undefined,
        sinking_target_date: sinkingDateInput.trim() || undefined,
        clear_sinking_target: sinkCents <= 0,
      });
      const trimmedOverride = rolloverOverrideInput.trim();
      if (clearOverride) {
        await api.upsertBudget(editing.category.id, month, {
          budgeted_cents: cents,
          clear_rollover_override: true,
        });
      } else if (trimmedOverride !== '') {
        await api.upsertBudget(editing.category.id, month, {
          budgeted_cents: cents,
          rollover_override_cents: dollarsToCents(trimmedOverride),
        });
      } else {
        await api.upsertBudget(editing.category.id, month, {
          budgeted_cents: cents,
          ...(editing.rollover_override_cents != null
            ? { clear_rollover_override: true }
            : {}),
        });
      }
      setEditing(null);
      await load(true);
    } catch (e) {
      setSaveError(e instanceof Error ? e.message : 'Failed to update budget.');
    } finally {
      setSaving(false);
    }
  };

  return (
    <View style={[styles.container, { backgroundColor: colors.bg }]}>
      {/* Month Selector + Compact Actions */}
      <View
        style={[
          styles.monthBar,
          { backgroundColor: colors.surface, borderBottomColor: colors.border },
        ]}
      >
        <View style={styles.monthNav}>
          <Pressable
            onPress={() => setMonth((m) => shiftMonth(m, -1))}
            style={[styles.monthBtn, { backgroundColor: colors.surfaceAlt }]}
          >
            <ChevronLeft size={18} color={colors.text} />
          </Pressable>
          <Text
            style={[styles.monthTitle, { color: colors.text }]}
            numberOfLines={1}
            adjustsFontSizeToFit
            minimumFontScale={0.75}
          >
            {formatMonthTitle(month)}
          </Text>
          <Pressable
            onPress={() => setMonth((m) => shiftMonth(m, 1))}
            style={[styles.monthBtn, { backgroundColor: colors.surfaceAlt }]}
          >
            <ChevronRight size={18} color={colors.text} />
          </Pressable>
        </View>
        <View style={styles.barActions}>
          <Pressable
            onPress={() => void handleAutofill()}
            disabled={autoFilling}
            style={({ pressed }) => [
              styles.actionBtn,
              {
                backgroundColor: colors.surfaceAlt,
                borderColor: colors.border,
                opacity: autoFilling || pressed ? 0.65 : 1,
              },
            ]}
          >
            <Sparkles size={12} color={colors.primaryBright} />
            <Text style={[styles.actionText, { color: colors.text }]}>
              {autoFilling ? '…' : 'Auto-Fill'}
            </Text>
          </Pressable>
          <Pressable
            onPress={openAddModal}
            style={({ pressed }) => [
              styles.actionBtn,
              {
                backgroundColor: colors.primary,
                borderColor: colors.primary,
                opacity: pressed ? 0.8 : 1,
              },
            ]}
          >
            <Plus size={12} color="#FFFFFF" />
            <Text style={[styles.actionText, { color: '#FFFFFF' }]}>Cat</Text>
          </Pressable>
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
            {/* Uncategorized spending banner */}
            {summary.uncategorized_spent_cents > 0 ? (
              <Pressable
                onPress={() => router.push('/(tabs)/transactions')}
                style={[
                  styles.banner,
                  { backgroundColor: colors.warningMuted, borderColor: colors.warning },
                ]}
              >
                <AlertTriangle size={16} color={colors.warning} />
                <Text style={[styles.bannerText, { color: colors.text }]} numberOfLines={2}>
                  {formatMoney(summary.uncategorized_spent_cents, 'USD', {
                    masked: privacyMask,
                  })}{' '}
                  in uncategorized spending this month. Tap to categorize.
                </Text>
                <ChevronRight size={16} color={colors.warning} />
              </Pressable>
            ) : null}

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
                        <Text
                          style={[styles.caption, { color: colors.textSubtle, ...tabularNums }]}
                          numberOfLines={1}
                        >
                          Spent {formatMoney(item.spent_cents, 'USD', { masked: privacyMask })}
                        </Text>
                        <Text
                          style={[
                            styles.caption,
                            { color: colors.textMuted, ...tabularNums, flexShrink: 1 },
                          ]}
                          numberOfLines={1}
                        >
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

      {/* Edit Monthly Target & Rollover Modal */}
      <Modal
        visible={editing !== null}
        transparent
        animationType="slide"
        onRequestClose={() => setEditing(null)}
      >
        <KeyboardAvoidingView
          behavior={Platform.OS === 'ios' ? 'padding' : undefined}
          style={[styles.sheetBackdrop, { backgroundColor: colors.overlay }]}
        >
          <Pressable style={StyleSheet.absoluteFill} onPress={() => setEditing(null)} />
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
              <Text style={[styles.modalTitle, { color: colors.text }]} numberOfLines={1}>
                Edit Budget & Rollover
              </Text>
              <Pressable onPress={() => setEditing(null)} hitSlop={8}>
                <X size={20} color={colors.textMuted} />
              </Pressable>
            </View>
            {editing ? (
              <ScrollView
                style={styles.sheetScroll}
                keyboardDismissMode="on-drag"
                keyboardShouldPersistTaps="handled"
                showsVerticalScrollIndicator={false}
              >
                <Text style={[styles.caption, { color: colors.textMuted, marginBottom: spacing.md }]}>
                  {editing.category.name} · {formatMonthTitle(month)}
                </Text>

                <Text style={[styles.captionBold, { color: colors.textMuted, marginBottom: spacing.xs }]}>
                  Monthly Target
                </Text>
                <MoneyTextInput
                  style={[
                    styles.input,
                    {
                      backgroundColor: colors.inputBg,
                      borderColor: colors.border,
                      color: colors.text,
                    },
                  ]}
                  prefix="$"
                  prefixColor={colors.textSubtle}
                  allowCents={true}
                  keyboardAppearance={colors.mode}
                  value={targetInput}
                  onChangeText={setTargetInput}
                />

                <View style={[styles.divider, { backgroundColor: colors.borderSubtle }]} />
                <Text style={[styles.captionBold, { color: colors.text, marginBottom: spacing.sm }]}>
                  Rollover Settings
                </Text>

                <View style={styles.switchRow}>
                  <View style={styles.flex1}>
                    <Text style={[styles.bodyMed, { color: colors.text }]}>Enable Rollover</Text>
                    <Text style={[styles.caption, { color: colors.textSubtle }]}>
                      Carry unspent funds into next month.
                    </Text>
                  </View>
                  <Switch
                    value={rolloverEnabled}
                    onValueChange={setRolloverEnabled}
                    ios_backgroundColor={colors.border}
                    trackColor={{ false: colors.border, true: colors.primary }}
                  />
                </View>

                <View style={styles.switchRow}>
                  <View style={styles.flex1}>
                    <Text style={[styles.bodyMed, { color: colors.text }]}>Allow Negative</Text>
                    <Text style={[styles.caption, { color: colors.textSubtle }]}>
                      Carry overspending debt forward.
                    </Text>
                  </View>
                  <Switch
                    value={rolloverAllowNeg}
                    onValueChange={setRolloverAllowNeg}
                    ios_backgroundColor={colors.border}
                    trackColor={{ false: colors.border, true: colors.primary }}
                  />
                </View>

                <Text style={[styles.captionBold, { color: colors.textMuted, marginBottom: spacing.xs, marginTop: spacing.sm }]}>
                  Rollover Cap — optional
                </Text>
                <MoneyTextInput
                  style={[
                    styles.input,
                    {
                      backgroundColor: colors.inputBg,
                      borderColor: colors.border,
                      color: colors.text,
                    },
                  ]}
                  prefix="$"
                  prefixColor={colors.textSubtle}
                  allowCents={true}
                  placeholder="No cap"
                  placeholderTextColor={colors.textSubtle}
                  keyboardAppearance={colors.mode}
                  value={rolloverCapInput}
                  onChangeText={setRolloverCapInput}
                />

                <View style={[styles.divider, { backgroundColor: colors.borderSubtle }]} />
                <Text style={[styles.captionBold, { color: colors.text, marginBottom: spacing.xs }]}>
                  Cadence &amp; Sinking Fund
                </Text>
                <View style={{ flexDirection: 'row', gap: spacing.xs, marginBottom: spacing.sm }}>
                  {(['monthly', 'quarterly', 'annual'] as const).map((cad) => (
                    <Pressable
                      key={cad}
                      onPress={() => setBudgetCadence(cad)}
                      style={{
                        paddingHorizontal: spacing.sm,
                        paddingVertical: 6,
                        borderRadius: radius.full,
                        borderWidth: 1,
                        backgroundColor:
                          budgetCadence === cad ? colors.primaryMuted : colors.bgElevated,
                        borderColor: budgetCadence === cad ? colors.primary : colors.border,
                      }}
                    >
                      <Text
                        style={[
                          styles.micro,
                          {
                            color: budgetCadence === cad ? colors.primary : colors.textMuted,
                            fontWeight: '600',
                          },
                        ]}
                      >
                        {cad.charAt(0).toUpperCase() + cad.slice(1)}
                      </Text>
                    </Pressable>
                  ))}
                </View>
                <View style={{ flexDirection: 'row', gap: spacing.sm }}>
                  <View style={styles.flex1}>
                    <Text style={[styles.micro, { color: colors.textMuted, marginBottom: 4 }]}>
                      Sinking Target ($)
                    </Text>
                    <MoneyTextInput
                      style={[
                        styles.input,
                        {
                          backgroundColor: colors.inputBg,
                          borderColor: colors.border,
                          color: colors.text,
                        },
                      ]}
                      prefix="$"
                      prefixColor={colors.textSubtle}
                      allowCents={true}
                      placeholder="Optional"
                      placeholderTextColor={colors.textSubtle}
                      keyboardAppearance={colors.mode}
                      value={sinkingTargetInput}
                      onChangeText={setSinkingTargetInput}
                    />
                  </View>
                  <View style={styles.flex1}>
                    <Text style={[styles.micro, { color: colors.textMuted, marginBottom: 4 }]}>
                      Target Month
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
                      placeholder="YYYY-MM"
                      placeholderTextColor={colors.textSubtle}
                      autoCapitalize="none"
                      autoCorrect={false}
                      value={sinkingDateInput}
                      onChangeText={setSinkingDateInput}
                    />
                  </View>
                </View>
                {editing.suggested_monthly_cents && editing.suggested_monthly_cents > 0 ? (
                  <Pressable
                    onPress={() =>
                      setTargetInput((editing.suggested_monthly_cents! / 100).toFixed(2))
                    }
                    style={{
                      marginTop: spacing.xs,
                      paddingHorizontal: spacing.sm,
                      paddingVertical: spacing.xs,
                      borderRadius: radius.sm,
                      backgroundColor: colors.primaryMuted,
                      flexDirection: 'row',
                      justifyContent: 'space-between',
                      alignItems: 'center',
                    }}
                  >
                    <Text style={[styles.micro, { color: colors.primary }]}>
                      Suggested: {formatMoney(editing.suggested_monthly_cents)}/mo
                    </Text>
                    <Text style={[styles.micro, { color: colors.primary, fontWeight: '700' }]}>
                      Use Target
                    </Text>
                  </Pressable>
                ) : null}

                <Text style={[styles.captionBold, { color: colors.textMuted, marginBottom: spacing.xs, marginTop: spacing.md }]}>
                  This Month Rollover Override — optional
                </Text>
                <MoneyTextInput
                  style={[
                    styles.input,
                    {
                      backgroundColor: colors.inputBg,
                      borderColor: colors.border,
                      color: colors.text,
                    },
                  ]}
                  prefix="$"
                  prefixColor={colors.textSubtle}
                  allowCents={true}
                  allowNegative={true}
                  placeholder="Auto-calculated"
                  placeholderTextColor={colors.textSubtle}
                  keyboardAppearance={colors.mode}
                  value={rolloverOverrideInput}
                  onChangeText={setRolloverOverrideInput}
                />

                {saveError ? (
                  <Text style={[styles.errorText, { color: colors.danger, marginTop: spacing.sm }]}>
                    {saveError}
                  </Text>
                ) : null}

                <View style={styles.modalActions}>
                  {editing.rollover_override_cents != null ? (
                    <Pressable
                      disabled={saving}
                      onPress={() => void handleSaveTarget(true)}
                      style={[styles.cancelBtn, { borderColor: colors.border }]}
                    >
                      <Text style={[styles.captionBold, { color: colors.textMuted }]}>
                        Clear Override
                      </Text>
                    </Pressable>
                  ) : (
                    <Pressable
                      onPress={() => setEditing(null)}
                      style={[styles.cancelBtn, { borderColor: colors.border }]}
                    >
                      <Text style={[styles.captionBold, { color: colors.textMuted }]}>
                        Cancel
                      </Text>
                    </Pressable>
                  )}
                  <Pressable
                    disabled={saving}
                    onPress={() => void handleSaveTarget(false)}
                    style={[
                      styles.saveBtn,
                      { backgroundColor: colors.primary, opacity: saving ? 0.7 : 1 },
                    ]}
                  >
                    {saving ? (
                      <ActivityIndicator size="small" color="#FFFFFF" />
                    ) : (
                      <Text style={styles.saveBtnText}>Save</Text>
                    )}
                  </Pressable>
                </View>
              </ScrollView>
            ) : null}
          </View>
        </KeyboardAvoidingView>
      </Modal>

      {/* Create Category / Group Modal */}
      <Modal
        visible={showAddCat}
        transparent
        animationType="slide"
        onRequestClose={() => setShowAddCat(false)}
      >
        <KeyboardAvoidingView
          behavior={Platform.OS === 'ios' ? 'padding' : undefined}
          style={[styles.sheetBackdrop, { backgroundColor: colors.overlay }]}
        >
          <Pressable style={StyleSheet.absoluteFill} onPress={() => setShowAddCat(false)} />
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
              <Text style={[styles.modalTitle, { color: colors.text }]} numberOfLines={1}>
                {addMode === 'category'
                  ? 'New Category'
                  : addMode === 'group'
                    ? 'New Category Group'
                    : 'Starter Category Packs'}
              </Text>
              <Pressable onPress={() => setShowAddCat(false)} hitSlop={8}>
                <X size={20} color={colors.textMuted} />
              </Pressable>
            </View>

            <View style={[styles.modeRow, { backgroundColor: colors.inputBg, borderColor: colors.border }]}>
              {(['category', 'group', 'packs'] as const).map((m) => {
                const active = addMode === m;
                return (
                  <Pressable
                    key={m}
                    onPress={() => {
                      setAddMode(m);
                      setAddError(null);
                    }}
                    style={[
                      styles.modeBtn,
                      active && { backgroundColor: colors.primary },
                    ]}
                  >
                    <Text
                      style={[
                        styles.captionBold,
                        { color: active ? '#FFFFFF' : colors.textMuted },
                      ]}
                    >
                      {m === 'category' ? 'Category' : m === 'group' ? 'Group' : 'Packs'}
                    </Text>
                  </Pressable>
                );
              })}
            </View>

            <ScrollView
              style={styles.sheetScroll}
              keyboardDismissMode="on-drag"
              keyboardShouldPersistTaps="handled"
              showsVerticalScrollIndicator={false}
            >
              {addMode === 'category' ? (
                <>
                  <Text style={[styles.captionBold, { color: colors.textMuted, marginBottom: spacing.xs }]}>
                    Category Name
                  </Text>
                  <TextInput
                    style={[
                      styles.input,
                      { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                    ]}
                    placeholder="e.g. Dining Out"
                    placeholderTextColor={colors.textSubtle}
                    keyboardAppearance={colors.mode}
                    value={newCatName}
                    onChangeText={setNewCatName}
                  />

                  <Text style={[styles.captionBold, { color: colors.textMuted, marginBottom: spacing.xs, marginTop: spacing.md }]}>
                    Group
                  </Text>
                  <ScrollView
                    horizontal
                    style={styles.pillScroll}
                    showsHorizontalScrollIndicator={false}
                    contentContainerStyle={styles.pillRow}
                  >
                    {(summary?.groups ?? []).map((g) => {
                      const active = newCatGroupId === g.id;
                      return (
                        <Pressable
                          key={g.id}
                          onPress={() => setNewCatGroupId(g.id)}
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
                            {g.name}
                          </Text>
                        </Pressable>
                      );
                    })}
                  </ScrollView>

                  <Text style={[styles.captionBold, { color: colors.textMuted, marginBottom: spacing.xs, marginTop: spacing.md }]}>
                    Color
                  </Text>
                  <View style={styles.colorRow}>
                    {CAT_COLORS.map((hex) => (
                      <Pressable
                        key={hex}
                        onPress={() => setNewCatColor(hex)}
                        style={[
                          styles.colorDot,
                          {
                            backgroundColor: hex,
                            borderColor: newCatColor === hex ? '#FFFFFF' : 'transparent',
                            borderWidth: newCatColor === hex ? 2.5 : 0,
                          },
                        ]}
                      />
                    ))}
                  </View>

                  <View style={[styles.switchRow, { marginTop: spacing.md }]}>
                    <Text style={[styles.bodyMed, { color: colors.text }]}>Enable Rollover</Text>
                    <Switch
                      value={newCatRollover}
                      onValueChange={setNewCatRollover}
                      ios_backgroundColor={colors.border}
                      trackColor={{ false: colors.border, true: colors.primary }}
                    />
                  </View>
                </>
              ) : addMode === 'packs' ? (
                <View style={styles.packList}>
                  {(() => {
                    const existingGroups: CategoryGroup[] = (summary?.groups ?? []).map((g) => ({
                      id: g.id,
                      name: g.name,
                      kind: g.kind,
                      sort_order: 0,
                      categories: g.categories.map((c) => c.category),
                    }));
                    const existingNames = existingCategoryNamesSet(existingGroups);
                    return CATEGORY_PACKS.map((pack) => {
                      const missingCount = pack.items.filter(
                        (item) => !existingNames.has(item.name.trim().toLowerCase())
                      ).length;
                      const busy = packBusyId === pack.id;
                      return (
                        <View
                          key={pack.id}
                          style={[
                            styles.packCard,
                            { backgroundColor: colors.inputBg, borderColor: colors.border },
                          ]}
                        >
                          <View style={styles.packHeader}>
                            <View style={styles.flex1}>
                              <Text style={[styles.bodyBold, { color: colors.text }]}>
                                {pack.title}
                              </Text>
                              <Text style={[styles.micro, { color: colors.textSubtle }]}>
                                {pack.description}
                              </Text>
                            </View>
                            <Pressable
                              disabled={missingCount === 0 || packBusyId !== null}
                              onPress={() => void handleApplyPack(pack)}
                              style={[
                                styles.packBtn,
                                {
                                  backgroundColor:
                                    missingCount === 0 ? colors.surfaceAlt : colors.primary,
                                  opacity: busy ? 0.7 : 1,
                                },
                              ]}
                            >
                              {busy ? (
                                <ActivityIndicator size="small" color="#FFFFFF" />
                              ) : (
                                <Text
                                  style={[
                                    styles.micro,
                                    {
                                      color:
                                        missingCount === 0 ? colors.textSubtle : '#FFFFFF',
                                      fontWeight: '700',
                                    },
                                  ]}
                                >
                                  {missingCount === 0 ? 'All Added' : `Add Pack (${missingCount})`}
                                </Text>
                              )}
                            </Pressable>
                          </View>
                          <View style={styles.packPills}>
                            {pack.items.map((item) => {
                              const exists = existingNames.has(item.name.trim().toLowerCase());
                              return (
                                <View
                                  key={item.name}
                                  style={[
                                    styles.packPill,
                                    {
                                      backgroundColor: exists
                                        ? colors.primaryMuted
                                        : colors.surface,
                                      borderColor: exists ? colors.primary : colors.border,
                                    },
                                  ]}
                                >
                                  <View
                                    style={[
                                      styles.packDot,
                                      { backgroundColor: safeHexColor(item.color, colors.primary) },
                                    ]}
                                  />
                                  <Text
                                    style={[
                                      styles.micro,
                                      {
                                        color: exists ? colors.primaryBright : colors.textMuted,
                                      },
                                    ]}
                                  >
                                    {item.name}
                                    {exists ? ' ✓' : ''}
                                  </Text>
                                </View>
                              );
                            })}
                          </View>
                        </View>
                      );
                    });
                  })()}
                </View>
              ) : (
                <>
                  <Text style={[styles.captionBold, { color: colors.textMuted, marginBottom: spacing.xs }]}>
                    Group Name
                  </Text>
                  <TextInput
                    style={[
                      styles.input,
                      { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                    ]}
                    placeholder="e.g. Lifestyle"
                    placeholderTextColor={colors.textSubtle}
                    keyboardAppearance={colors.mode}
                    value={newGroupName}
                    onChangeText={setNewGroupName}
                  />

                  <Text style={[styles.captionBold, { color: colors.textMuted, marginBottom: spacing.xs, marginTop: spacing.md }]}>
                    Kind
                  </Text>
                  <View style={styles.kindRow}>
                    {GROUP_KINDS.map((k) => {
                      const active = newGroupKind === k;
                      return (
                        <Pressable
                          key={k}
                          onPress={() => setNewGroupKind(k)}
                          style={[
                            styles.kindBtn,
                            {
                              backgroundColor: active ? colors.primaryMuted : colors.inputBg,
                              borderColor: active ? colors.primary : colors.border,
                            },
                          ]}
                        >
                          <Text
                            style={[
                              styles.captionBold,
                              {
                                color: active ? colors.primaryBright : colors.textMuted,
                                textTransform: 'capitalize',
                              },
                            ]}
                          >
                            {k}
                          </Text>
                        </Pressable>
                      );
                    })}
                  </View>
                </>
              )}

              {addError ? (
                <Text style={[styles.errorText, { color: colors.danger, marginTop: spacing.sm }]}>
                  {addError}
                </Text>
              ) : null}

              <View style={styles.modalActions}>
                <Pressable
                  onPress={() => setShowAddCat(false)}
                  style={[styles.cancelBtn, { borderColor: colors.border }]}
                >
                  <Text style={[styles.captionBold, { color: colors.textMuted }]}>
                    {addMode === 'packs' ? 'Done' : 'Cancel'}
                  </Text>
                </Pressable>
                {addMode !== 'packs' ? (
                  <Pressable
                    disabled={addBusy}
                    onPress={() => void handleCreateCatOrGroup()}
                    style={[
                      styles.saveBtn,
                      { backgroundColor: colors.primary, opacity: addBusy ? 0.7 : 1 },
                    ]}
                  >
                    {addBusy ? (
                      <ActivityIndicator size="small" color="#FFFFFF" />
                    ) : (
                      <Text style={styles.saveBtnText}>
                        {addMode === 'category' ? 'Create Category' : 'Create Group'}
                      </Text>
                    )}
                  </Pressable>
                ) : null}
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
  monthBar: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm + 2,
    borderBottomWidth: 1,
  },
  monthNav: {
    flex: 1,
    minWidth: 0,
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.xs + 2,
  },
  monthBtn: {
    width: 32,
    height: 32,
    borderRadius: radius.full,
    alignItems: 'center',
    justifyContent: 'center',
    flexShrink: 0,
  },
  monthTitle: {
    ...typography.bodyBold,
    flex: 1,
    minWidth: 0,
    textAlign: 'center',
  },
  barActions: {
    flexDirection: 'row',
    alignItems: 'center',
    flexShrink: 0,
    gap: spacing.xs + 2,
  },
  actionBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    flexShrink: 0,
    gap: 4,
    paddingHorizontal: spacing.sm + 2,
    paddingVertical: 6,
    borderRadius: radius.md,
    borderWidth: 1,
  },
  actionText: {
    ...typography.captionBold,
    fontSize: 12,
  },
  scrollContent: {
    padding: spacing.lg,
    gap: spacing.md,
  },
  center: { paddingVertical: 80, alignItems: 'center' },
  banner: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    padding: spacing.md,
    borderRadius: radius.md,
    borderWidth: 1,
  },
  bannerText: {
    ...typography.captionBold,
    flex: 1,
    minWidth: 0,
  },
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
  flex1: { flex: 1, minWidth: 0 },
  bodyMed: { ...typography.bodyMedium },
  caption: { ...typography.caption },
  captionBold: { ...typography.captionBold },
  errorText: { ...typography.caption },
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
    maxHeight: '85%',
  },
  sheetScroll: {
    flexGrow: 0,
  },
  modalHeader: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    gap: spacing.sm,
    marginBottom: spacing.md,
  },
  modalTitle: { ...typography.heading, flex: 1, minWidth: 0 },
  modeRow: {
    flexDirection: 'row',
    borderRadius: radius.md,
    borderWidth: 1,
    padding: 3,
    marginBottom: spacing.md,
    gap: 4,
  },
  modeBtn: {
    flex: 1,
    paddingVertical: 7,
    borderRadius: radius.sm,
    alignItems: 'center',
  },
  input: {
    borderWidth: 1,
    borderRadius: radius.md,
    paddingHorizontal: spacing.md,
    paddingVertical: 0,
    height: 46,
    ...typography.body,
  },
  divider: {
    height: 1,
    marginVertical: spacing.md,
  },
  switchRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.md,
    paddingVertical: spacing.xs + 2,
  },
  pillScroll: { flexGrow: 0 },
  pillRow: { gap: spacing.sm },
  pill: {
    paddingHorizontal: spacing.md,
    paddingVertical: 6,
    borderRadius: radius.full,
    borderWidth: 1,
  },
  pillText: { ...typography.captionBold, fontSize: 12 },
  colorRow: {
    flexDirection: 'row',
    gap: spacing.sm,
    alignItems: 'center',
  },
  colorDot: {
    width: 28,
    height: 28,
    borderRadius: 14,
  },
  kindRow: {
    flexDirection: 'row',
    gap: spacing.sm,
  },
  kindBtn: {
    flex: 1,
    paddingVertical: 9,
    borderRadius: radius.md,
    borderWidth: 1,
    alignItems: 'center',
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
  saveBtnText: {
    ...typography.captionBold,
    color: '#FFFFFF',
  },
  packList: {
    gap: spacing.sm,
  },
  packCard: {
    borderWidth: 1,
    borderRadius: radius.md,
    padding: spacing.md,
    gap: spacing.sm,
  },
  packHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
  },
  bodyBold: { ...typography.bodyBold },
  packBtn: {
    paddingHorizontal: spacing.md,
    paddingVertical: 6,
    borderRadius: radius.md,
    flexShrink: 0,
  },
  packPills: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 6,
  },
  packPill: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
    borderWidth: 1,
    borderRadius: radius.full,
    paddingHorizontal: 8,
    paddingVertical: 3,
  },
  packDot: {
    width: 6,
    height: 6,
    borderRadius: 3,
  },
});
