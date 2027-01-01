import React, { useEffect, useMemo, useState } from 'react';
import {
  ActivityIndicator,
  Alert,
  KeyboardAvoidingView,
  Modal,
  Platform,
  Pressable,
  ScrollView,
  StyleSheet,
  Switch,
  Text,
  TextInput,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { Plus, Repeat, Trash2, X } from 'lucide-react-native';
import { dollarsToCents, formatMoney, safeHexColor, todayISO } from '@cashcache/core';
import type { CategoryGroup, RecurringRule, Tag, Transaction, TransactionSplit } from '@cashcache/core';
import { useAuth } from '@/context/AuthContext';
import { MoneyTextInput } from '@/components/MoneyTextInput';
import { radius, spacing, tabularNums, typography } from '@/theme';

const TXN_TYPES: Transaction['type'][] = ['expense', 'income', 'transfer', 'investment'];
const REC_FREQS: RecurringRule['frequency'][] = ['weekly', 'biweekly', 'monthly', 'quarterly', 'yearly'];
const NEW_CAT_COLORS = ['#EC4899', '#10B981', '#38BDF8', '#6366F1', '#F59E0B', '#14B8A6', '#A855F7'];

function computeNextUpcomingISO(anchorISO: string, freq: RecurringRule['frequency']): string {
  const today = todayISO();
  let cur = anchorISO || today;
  for (let i = 0; i < 60 && cur < today; i++) {
    const [ys, ms, ds] = cur.split('-');
    const y = Number(ys);
    const m = Number(ms);
    const d = Number(ds);
    if (!Number.isFinite(y) || !Number.isFinite(m) || !Number.isFinite(d)) return today;
    if (freq === 'weekly') {
      cur = new Date(Date.UTC(y, m - 1, d + 7)).toISOString().slice(0, 10);
    } else if (freq === 'biweekly') {
      cur = new Date(Date.UTC(y, m - 1, d + 14)).toISOString().slice(0, 10);
    } else {
      const addM = freq === 'quarterly' ? 3 : freq === 'yearly' ? 12 : 1;
      const target = new Date(Date.UTC(y, m - 1 + addM, 1));
      const dim = new Date(Date.UTC(target.getUTCFullYear(), target.getUTCMonth() + 1, 0)).getUTCDate();
      cur = new Date(Date.UTC(target.getUTCFullYear(), target.getUTCMonth(), Math.min(d, dim)))
        .toISOString()
        .slice(0, 10);
    }
  }
  return cur;
}

interface TransactionEditSheetProps {
  visible: boolean;
  transaction: Transaction | null;
  categoryGroups: CategoryGroup[];
  tags: Tag[];
  onClose: () => void;
  onSaved: () => void;
  onCategoriesChanged?: () => void;
}

interface SplitDraft {
  key: string;
  categoryId: string;
  amount: string;
  notes: string;
}

export function TransactionEditSheet({
  visible,
  transaction,
  categoryGroups,
  tags,
  onClose,
  onSaved,
  onCategoriesChanged,
}: TransactionEditSheetProps) {
  const { api, colors, privacyMask } = useAuth();
  const insets = useSafeAreaInsets();

  const [displayName, setDisplayName] = useState('');
  const [amount, setAmount] = useState('');
  const [date, setDate] = useState('');
  const [txnType, setTxnType] = useState<Transaction['type']>('expense');
  const [categoryId, setCategoryId] = useState('');
  const [notes, setNotes] = useState('');
  const [excluded, setExcluded] = useState(false);
  const [selectedTagIds, setSelectedTagIds] = useState<string[]>([]);
  const [splits, setSplits] = useState<SplitDraft[]>([]);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Recurring quick-setup state
  const [showMakeRecurring, setShowMakeRecurring] = useState(false);
  const [recFreq, setRecFreq] = useState<RecurringRule['frequency']>('monthly');
  const [recNextDate, setRecNextDate] = useState(todayISO());
  const [recBusy, setRecBusy] = useState(false);
  const [linkedRuleId, setLinkedRuleId] = useState<string | null>(null);

  // Inline "+ New" category creation state
  const [showNewCat, setShowNewCat] = useState(false);
  const [newCatName, setNewCatName] = useState('');
  const [newCatGroupId, setNewCatGroupId] = useState('');
  const [newCatColor, setNewCatColor] = useState(NEW_CAT_COLORS[0]);
  const [showNewGroup, setShowNewGroup] = useState(false);
  const [newGroupName, setNewGroupName] = useState('');
  const [creatingCat, setCreatingCat] = useState(false);
  const [createCatError, setCreateCatError] = useState<string | null>(null);
  const [localAddedCats, setLocalAddedCats] = useState<{ id: string; name: string; color: string }[]>([]);

  const flatCategories = useMemo(() => {
    const out: { id: string; name: string; color: string }[] = [];
    const seen = new Set<string>();
    for (const g of categoryGroups) {
      for (const c of g.categories) {
        if (!c.is_archived) {
          seen.add(c.id);
          out.push({ id: c.id, name: c.name, color: c.color });
        }
      }
    }
    for (const lc of localAddedCats) {
      if (!seen.has(lc.id)) out.push(lc);
    }
    return out;
  }, [categoryGroups, localAddedCats]);

  useEffect(() => {
    if (!visible || !transaction) return;
    setDisplayName(transaction.display_name || transaction.original_description || '');
    setAmount((Math.abs(transaction.amount_cents) / 100).toFixed(2));
    setDate(transaction.date);
    setTxnType(transaction.type);
    setCategoryId(transaction.category_id ?? '');
    setNotes(transaction.notes ?? '');
    setExcluded(Boolean(transaction.is_excluded_from_budget));
    setSelectedTagIds((transaction.tags ?? []).map((t) => t.id));
    setSplits(
      (transaction.splits ?? []).map((s, idx) => ({
        key: s.id ?? `sp-${idx}`,
        categoryId: s.category_id ?? '',
        amount: (Math.abs(s.amount_cents) / 100).toFixed(2),
        notes: s.notes ?? '',
      }))
    );
    setError(null);
    setShowNewCat(false);
    setNewCatName('');
    setShowNewGroup(false);
    setNewGroupName('');
    setCreateCatError(null);
    setLocalAddedCats([]);
    setShowMakeRecurring(false);
    setRecFreq('monthly');
    setRecNextDate(computeNextUpcomingISO(transaction.date, 'monthly'));
    setRecBusy(false);
    setLinkedRuleId(transaction.recurring_rule_id ?? null);
    const expGroup = categoryGroups.find((g) => g.kind === 'expense') ?? categoryGroups[0];
    setNewCatGroupId(expGroup?.id ?? '');
  }, [visible, transaction, categoryGroups]);

  const handleCreateInlineCategory = async () => {
    const trimmed = newCatName.trim();
    if (!trimmed) {
      setCreateCatError('Category name is required.');
      return;
    }
    setCreatingCat(true);
    setCreateCatError(null);
    try {
      let targetGroupId = newCatGroupId;
      if (showNewGroup && newGroupName.trim()) {
        const g = await api.createCategoryGroup({
          name: newGroupName.trim(),
          kind: 'expense',
        });
        targetGroupId = g.id;
        setNewCatGroupId(g.id);
        setShowNewGroup(false);
        setNewGroupName('');
      }
      if (!targetGroupId) {
        setCreateCatError('Select or create a category group first.');
        return;
      }
      const created = await api.createCategory({
        group_id: targetGroupId,
        name: trimmed,
        color: newCatColor,
      });
      setLocalAddedCats((prev) => [
        ...prev,
        { id: created.id, name: created.name, color: created.color },
      ]);
      setCategoryId(created.id);
      setNewCatName('');
      setShowNewCat(false);
      onCategoriesChanged?.();
    } catch (e) {
      setCreateCatError(e instanceof Error ? e.message : 'Failed to create category.');
    } finally {
      setCreatingCat(false);
    }
  };

  if (!transaction) return null;

  const toggleTag = (id: string) => {
    setSelectedTagIds((prev) =>
      prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]
    );
  };

  const addSplitRow = () => {
    setSplits((prev) => [
      ...prev,
      { key: `new-${Date.now()}-${prev.length}`, categoryId: '', amount: '', notes: '' },
    ]);
  };

  const handleSave = async () => {
    const trimmedName = displayName.trim();
    const absCents = Math.abs(dollarsToCents(amount));
    if (!trimmedName) {
      setError('Display name is required.');
      return;
    }
    if (!/^\d{4}-\d{2}-\d{2}$/.test(date.trim())) {
      setError('Date must be YYYY-MM-DD.');
      return;
    }
    const signedCents =
      txnType === 'expense'
        ? -absCents
        : txnType === 'income'
          ? absCents
          : transaction.amount_cents < 0
            ? -absCents
            : absCents;

    setSaving(true);
    setError(null);
    try {
      await api.updateTransaction(transaction.id, {
        display_name: trimmedName,
        amount_cents: signedCents,
        date: date.trim(),
        type: txnType,
        category_id: categoryId || '',
        clear_category: !categoryId,
        notes: notes.trim(),
        is_excluded_from_budget: excluded,
      });

      if (tags.length > 0) {
        await api.replaceTransactionTags(transaction.id, selectedTagIds);
      }

      if (splits.length > 0 || (transaction.splits?.length ?? 0) > 0) {
        const sign = signedCents < 0 ? -1 : 1;
        const payload: TransactionSplit[] = splits
          .filter((s) => dollarsToCents(s.amount) !== 0)
          .map((s) => ({
            category_id: s.categoryId || null,
            amount_cents: sign * Math.abs(dollarsToCents(s.amount)),
            notes: s.notes.trim() || undefined,
          }));
        if (payload.length > 0 || (transaction.splits?.length ?? 0) > 0) {
          await api.replaceSplits(transaction.id, payload);
        }
      }

      onSaved();
      onClose();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to save transaction.');
    } finally {
      setSaving(false);
    }
  };

  const handleCreateRecurringFromTxn = async () => {
    if (!transaction) return;
    if (!/^\d{4}-\d{2}-\d{2}$/.test(recNextDate.trim())) {
      setError('Next due date must be YYYY-MM-DD.');
      return;
    }
    const rawName = (transaction.merchant_name || transaction.display_name || '').trim();
    const isGeneric = /^(payment|autopay|auto pay|ach payment|online payment|monthly payment|loan payment|transfer)$/i.test(rawName);
    const ruleName = isGeneric && transaction.account_name ? `${transaction.account_name} ${rawName}` : rawName;
    const ruleType: RecurringRule['type'] =
      transaction.type === 'transfer' && !transaction.transfer_pair_id && Boolean(transaction.category_id) && transaction.amount_cents < 0
        ? 'expense'
        : transaction.type;

    setRecBusy(true);
    setError(null);
    try {
      const created = await api.createRecurring({
        name: ruleName || transaction.display_name,
        account_id: transaction.account_id,
        category_id: transaction.category_id ?? null,
        amount_cents: transaction.amount_cents,
        type: ruleType,
        frequency: recFreq,
        start_date: recNextDate.trim(),
        auto_post: false,
        match_merchant_pattern: rawName || transaction.display_name,
        match_amount_tolerance_cents: Math.max(500, Math.round(Math.abs(transaction.amount_cents) * 0.15)),
        source_transaction_id: transaction.id,
        link_similar_transactions: true,
      });
      setLinkedRuleId(created.id);
      setShowMakeRecurring(false);
      onSaved();
      Alert.alert('Recurring Rule Created', `Tracking "${created.name}" (${recFreq}).`);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to create recurring rule.');
    } finally {
      setRecBusy(false);
    }
  };

  const handleUnlinkRecurring = async () => {
    if (!transaction) return;
    setRecBusy(true);
    setError(null);
    try {
      await api.updateTransaction(transaction.id, { clear_recurring_rule: true });
      setLinkedRuleId(null);
      onSaved();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to unlink recurring rule.');
    } finally {
      setRecBusy(false);
    }
  };

  const handleDelete = () => {
    Alert.alert('Delete Transaction', `Delete "${transaction.display_name}"?`, [
      { text: 'Cancel', style: 'cancel' },
      {
        text: 'Delete',
        style: 'destructive',
        onPress: async () => {
          setSaving(true);
          try {
            await api.deleteTransaction(transaction.id);
            onSaved();
            onClose();
          } catch (e) {
            setError(e instanceof Error ? e.message : 'Failed to delete transaction.');
          } finally {
            setSaving(false);
          }
        },
      },
    ]);
  };

  return (
    <Modal visible={visible} transparent animationType="slide" onRequestClose={onClose}>
      <KeyboardAvoidingView
        behavior={Platform.OS === 'ios' ? 'padding' : undefined}
        style={[styles.backdrop, { backgroundColor: colors.overlay }]}
      >
        <Pressable style={StyleSheet.absoluteFill} onPress={onClose} />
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
          <View style={styles.handleWrap}>
            <View style={[styles.handle, { backgroundColor: colors.border }]} />
          </View>
          <View style={styles.header}>
            <View style={styles.flex1}>
              <Text style={[styles.title, { color: colors.text }]} numberOfLines={1}>
                Edit Transaction
              </Text>
              <Text style={[styles.micro, { color: colors.textSubtle }]} numberOfLines={1}>
                {transaction.account_name ?? ''} ·{' '}
                {formatMoney(transaction.amount_cents, transaction.currency, {
                  masked: privacyMask,
                })}
              </Text>
            </View>
            <Pressable
              onPress={onClose}
              style={[styles.closeBtn, { backgroundColor: colors.surfaceAlt }]}
            >
              <X size={18} color={colors.textMuted} />
            </Pressable>
          </View>

          <ScrollView
            style={styles.scroll}
            contentContainerStyle={styles.content}
            keyboardShouldPersistTaps="handled"
            keyboardDismissMode="on-drag"
          >
            {error ? (
              <View style={[styles.errorBox, { backgroundColor: colors.dangerMuted }]}>
                <Text style={[styles.caption, { color: colors.danger }]}>{error}</Text>
              </View>
            ) : null}

            <View style={styles.segRow}>
              {TXN_TYPES.map((t) => {
                const active = txnType === t;
                return (
                  <Pressable
                    key={t}
                    onPress={() => setTxnType(t)}
                    style={[
                      styles.segBtn,
                      {
                        backgroundColor: active ? colors.primary : colors.inputBg,
                        borderColor: active ? colors.primary : colors.border,
                      },
                    ]}
                  >
                    <Text
                      style={[
                        styles.micro,
                        { color: active ? '#FFFFFF' : colors.textMuted, textTransform: 'capitalize' },
                      ]}
                    >
                      {t}
                    </Text>
                  </Pressable>
                );
              })}
            </View>

            <Text style={[styles.label, { color: colors.textMuted }]}>Display Name</Text>
            <TextInput
              style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
              keyboardAppearance={colors.mode}
              value={displayName}
              onChangeText={setDisplayName}
            />

            <View style={styles.twoCol}>
              <View style={styles.flex1}>
                <Text style={[styles.label, { color: colors.textMuted }]}>Amount</Text>
                <MoneyTextInput
                  style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                  prefix="$"
                  prefixColor={colors.textSubtle}
                  allowCents={true}
                  keyboardAppearance={colors.mode}
                  value={amount}
                  onChangeText={setAmount}
                />
              </View>
              <View style={styles.flex1}>
                <Text style={[styles.label, { color: colors.textMuted }]}>Date</Text>
                <TextInput
                  style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                  autoCapitalize="none"
                  keyboardAppearance={colors.mode}
                  value={date}
                  onChangeText={setDate}
                />
              </View>
            </View>

            <Text style={[styles.label, { color: colors.textMuted }]}>Category</Text>
            <ScrollView
              horizontal
              style={styles.chipScroll}
              showsHorizontalScrollIndicator={false}
              contentContainerStyle={styles.chipRow}
            >
              <Pressable
                onPress={() => setCategoryId('')}
                style={[
                  styles.chip,
                  {
                    backgroundColor: !categoryId ? colors.primaryMuted : colors.inputBg,
                    borderColor: !categoryId ? colors.primary : colors.border,
                  },
                ]}
              >
                <Text style={[styles.micro, { color: !categoryId ? colors.primaryBright : colors.textMuted }]}>
                  Uncategorized
                </Text>
              </Pressable>
              {flatCategories.map((c) => {
                const active = c.id === categoryId;
                return (
                  <Pressable
                    key={c.id}
                    onPress={() => setCategoryId(c.id)}
                    style={[
                      styles.chip,
                      {
                        backgroundColor: active ? colors.primaryMuted : colors.inputBg,
                        borderColor: active ? colors.primary : colors.border,
                      },
                    ]}
                  >
                    <View
                      style={[
                        styles.dot,
                        { backgroundColor: safeHexColor(c.color, colors.primary) },
                      ]}
                    />
                    <Text style={[styles.micro, { color: active ? colors.primaryBright : colors.text }]}>
                      {c.name}
                    </Text>
                  </Pressable>
                );
              })}
              <Pressable
                onPress={() => {
                  setShowNewCat((prev) => !prev);
                  setCreateCatError(null);
                  if (!newCatGroupId && categoryGroups.length > 0) {
                    const exp = categoryGroups.find((g) => g.kind === 'expense') ?? categoryGroups[0];
                    setNewCatGroupId(exp.id);
                  }
                }}
                style={[
                  styles.chip,
                  {
                    backgroundColor: showNewCat ? colors.primaryMuted : colors.surfaceAlt,
                    borderColor: colors.primary,
                  },
                ]}
              >
                <Plus size={12} color={colors.primaryBright} />
                <Text style={[styles.micro, { color: colors.primaryBright }]}>New</Text>
              </Pressable>
            </ScrollView>

            {showNewCat ? (
              <View
                style={[
                  styles.inlineCatCard,
                  { backgroundColor: colors.surfaceAlt, borderColor: colors.border },
                ]}
              >
                {createCatError ? (
                  <Text style={[styles.micro, { color: colors.danger, marginBottom: spacing.xs }]}>
                    {createCatError}
                  </Text>
                ) : null}
                <TextInput
                  style={[
                    styles.input,
                    {
                      backgroundColor: colors.inputBg,
                      borderColor: colors.border,
                      color: colors.text,
                      height: 40,
                    },
                  ]}
                  placeholder="New category name (e.g. Childcare)"
                  placeholderTextColor={colors.textSubtle}
                  keyboardAppearance={colors.mode}
                  value={newCatName}
                  onChangeText={setNewCatName}
                />
                <View style={styles.inlineGroupHeader}>
                  <Text style={[styles.micro, { color: colors.textMuted }]}>Group</Text>
                  <Pressable onPress={() => setShowNewGroup((prev) => !prev)}>
                    <Text style={[styles.micro, { color: colors.primaryBright }]}>
                      {showNewGroup ? 'Use Existing' : '+ New Group'}
                    </Text>
                  </Pressable>
                </View>
                {showNewGroup ? (
                  <TextInput
                    style={[
                      styles.input,
                      {
                        backgroundColor: colors.inputBg,
                        borderColor: colors.border,
                        color: colors.text,
                        height: 38,
                      },
                    ]}
                    placeholder="New group name (e.g. Family & Kids)"
                    placeholderTextColor={colors.textSubtle}
                    keyboardAppearance={colors.mode}
                    value={newGroupName}
                    onChangeText={setNewGroupName}
                  />
                ) : (
                  <ScrollView
                    horizontal
                    style={styles.chipScroll}
                    showsHorizontalScrollIndicator={false}
                    contentContainerStyle={styles.chipRow}
                  >
                    {categoryGroups.map((g) => {
                      const active = g.id === newCatGroupId;
                      return (
                        <Pressable
                          key={g.id}
                          onPress={() => setNewCatGroupId(g.id)}
                          style={[
                            styles.chip,
                            {
                              backgroundColor: active ? colors.primaryMuted : colors.inputBg,
                              borderColor: active ? colors.primary : colors.border,
                            },
                          ]}
                        >
                          <Text
                            style={[
                              styles.micro,
                              { color: active ? colors.primaryBright : colors.textMuted },
                            ]}
                          >
                            {g.name}
                          </Text>
                        </Pressable>
                      );
                    })}
                  </ScrollView>
                )}
                <View style={styles.inlineColorRow}>
                  {NEW_CAT_COLORS.map((hex) => (
                    <Pressable
                      key={hex}
                      onPress={() => setNewCatColor(hex)}
                      style={[
                        styles.inlineColorDot,
                        {
                          backgroundColor: hex,
                          borderColor: newCatColor === hex ? '#FFFFFF' : 'transparent',
                          borderWidth: newCatColor === hex ? 2 : 0,
                        },
                      ]}
                    />
                  ))}
                  <Pressable
                    disabled={creatingCat}
                    onPress={() => void handleCreateInlineCategory()}
                    style={[
                      styles.inlineCreateBtn,
                      { backgroundColor: colors.primary, opacity: creatingCat ? 0.65 : 1 },
                    ]}
                  >
                    <Text style={[styles.micro, { color: '#FFFFFF', fontWeight: '700' }]}>
                      {creatingCat ? 'Adding…' : 'Create'}
                    </Text>
                  </Pressable>
                </View>
              </View>
            ) : null}

            {tags.length > 0 ? (
              <>
                <Text style={[styles.label, { color: colors.textMuted }]}>Tags</Text>
                <View style={styles.tagWrap}>
                  {tags.map((tag) => {
                    const active = selectedTagIds.includes(tag.id);
                    const c = safeHexColor(tag.color, colors.primary);
                    return (
                      <Pressable
                        key={tag.id}
                        onPress={() => toggleTag(tag.id)}
                        style={[
                          styles.chip,
                          {
                            backgroundColor: active ? colors.primaryMuted : colors.inputBg,
                            borderColor: active ? c : colors.border,
                          },
                        ]}
                      >
                        <View style={[styles.dot, { backgroundColor: c }]} />
                        <Text style={[styles.micro, { color: active ? colors.text : colors.textMuted }]}>
                          {tag.name}
                        </Text>
                      </Pressable>
                    );
                  })}
                </View>
              </>
            ) : null}

            <View style={styles.splitHeader}>
              <Text style={[styles.label, { color: colors.textMuted, marginTop: 0, marginBottom: 0 }]}>
                Splits ({splits.length})
              </Text>
              <Pressable
                onPress={addSplitRow}
                style={[styles.addSplitBtn, { backgroundColor: colors.surfaceAlt, borderColor: colors.border }]}
              >
                <Plus size={12} color={colors.primaryBright} />
                <Text style={[styles.micro, { color: colors.text }]}>Add Split</Text>
              </Pressable>
            </View>
            {splits.map((sp, idx) => (
              <View key={sp.key} style={[styles.splitRow, { borderColor: colors.borderSubtle }]}>
                <MoneyTextInput
                  style={[styles.splitAmt, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                  allowCents={true}
                  placeholder="0.00"
                  placeholderTextColor={colors.textSubtle}
                  keyboardAppearance={colors.mode}
                  value={sp.amount}
                  onChangeText={(v) =>
                    setSplits((prev) => prev.map((x, i) => (i === idx ? { ...x, amount: v } : x)))
                  }
                />
                <TextInput
                  style={[styles.splitNote, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                  placeholder="Note"
                  placeholderTextColor={colors.textSubtle}
                  keyboardAppearance={colors.mode}
                  value={sp.notes}
                  onChangeText={(v) =>
                    setSplits((prev) => prev.map((x, i) => (i === idx ? { ...x, notes: v } : x)))
                  }
                />
                <Pressable
                  onPress={() => setSplits((prev) => prev.filter((_, i) => i !== idx))}
                  style={[styles.delIconBtn, { backgroundColor: colors.dangerMuted }]}
                >
                  <Trash2 size={14} color={colors.danger} />
                </Pressable>
              </View>
            ))}

            <Text style={[styles.label, { color: colors.textMuted }]}>Notes</Text>
            <TextInput
              style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
              placeholder="Optional memo"
              placeholderTextColor={colors.textSubtle}
              keyboardAppearance={colors.mode}
              value={notes}
              onChangeText={setNotes}
            />

            <View style={[styles.switchRow, { borderTopColor: colors.borderSubtle }]}>
              <Text style={[styles.captionBold, { color: colors.text }]}>Exclude from Budget</Text>
              <Switch
                value={excluded}
                onValueChange={setExcluded}
                ios_backgroundColor={colors.border}
                trackColor={{ false: colors.border, true: colors.primary }}
              />
            </View>

            <View
              style={[
                styles.inlineCatCard,
                { backgroundColor: colors.surfaceAlt, borderColor: colors.border, marginTop: spacing.md },
              ]}
            >
              <View style={styles.inlineGroupHeader}>
                <View style={styles.recHeader}>
                  <Repeat size={14} color={colors.info} />
                  <Text style={[styles.captionBold, { color: colors.text }]}>Recurring Schedule</Text>
                </View>
                {linkedRuleId ? (
                  <Pressable
                    disabled={recBusy}
                    onPress={() => void handleUnlinkRecurring()}
                    style={[styles.recSmallBtn, { borderColor: colors.border }]}
                  >
                    <Text style={[styles.micro, { color: colors.textMuted }]}>
                      {recBusy ? 'Unlinking…' : 'Unlink'}
                    </Text>
                  </Pressable>
                ) : (
                  <Pressable
                    onPress={() => setShowMakeRecurring((prev) => !prev)}
                    style={[
                      styles.recSmallBtn,
                      { borderColor: colors.info, backgroundColor: colors.infoMuted },
                    ]}
                  >
                    <Text style={[styles.micro, { color: colors.info, fontWeight: '700' }]}>
                      {showMakeRecurring ? 'Cancel' : 'Make Recurring'}
                    </Text>
                  </Pressable>
                )}
              </View>
              {linkedRuleId ? (
                <Text style={[styles.micro, { color: colors.textMuted }]}>
                  Linked to a recurring rule. Unlink to stop tracking this occurrence.
                </Text>
              ) : showMakeRecurring ? (
                <>
                  <ScrollView
                    horizontal
                    style={styles.chipScroll}
                    showsHorizontalScrollIndicator={false}
                    contentContainerStyle={styles.chipRow}
                  >
                    {REC_FREQS.map((f) => {
                      const active = recFreq === f;
                      return (
                        <Pressable
                          key={f}
                          onPress={() => {
                            setRecFreq(f);
                            setRecNextDate(computeNextUpcomingISO(transaction.date, f));
                          }}
                          style={[
                            styles.chip,
                            {
                              backgroundColor: active ? colors.primaryMuted : colors.inputBg,
                              borderColor: active ? colors.primary : colors.border,
                            },
                          ]}
                        >
                          <Text
                            style={[
                              styles.micro,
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
                  <Text style={[styles.micro, { color: colors.textMuted, marginTop: spacing.xs }]}>
                    Next Due Date (YYYY-MM-DD)
                  </Text>
                  <TextInput
                    style={[
                      styles.input,
                      {
                        backgroundColor: colors.inputBg,
                        borderColor: colors.border,
                        color: colors.text,
                        height: 40,
                      },
                    ]}
                    autoCapitalize="none"
                    keyboardAppearance={colors.mode}
                    value={recNextDate}
                    onChangeText={setRecNextDate}
                  />
                  <Pressable
                    disabled={recBusy}
                    onPress={() => void handleCreateRecurringFromTxn()}
                    style={[
                      styles.recCreateBtn,
                      { backgroundColor: colors.primary, opacity: recBusy ? 0.65 : 1 },
                    ]}
                  >
                    <Text style={[styles.micro, { color: '#FFFFFF', fontWeight: '700' }]}>
                      {recBusy ? 'Creating…' : 'Create Recurring Rule'}
                    </Text>
                  </Pressable>
                </>
              ) : null}
            </View>

            <View style={styles.actions}>
              <Pressable
                disabled={saving}
                onPress={handleDelete}
                style={[styles.deleteBtn, { backgroundColor: colors.dangerMuted }]}
              >
                <Trash2 size={16} color={colors.danger} />
              </Pressable>
              <Pressable
                disabled={saving}
                onPress={() => void handleSave()}
                style={[styles.saveBtn, { backgroundColor: colors.primary, opacity: saving ? 0.7 : 1 }]}
              >
                {saving ? (
                  <ActivityIndicator color="#FFFFFF" />
                ) : (
                  <Text style={styles.saveBtnText}>Save Changes</Text>
                )}
              </Pressable>
            </View>
          </ScrollView>
        </View>
      </KeyboardAvoidingView>
    </Modal>
  );
}

const styles = StyleSheet.create({
  backdrop: { flex: 1, justifyContent: 'flex-end' },
  sheet: {
    maxHeight: '92%',
    borderTopLeftRadius: radius.xl,
    borderTopRightRadius: radius.xl,
    borderTopWidth: 1,
  },
  handleWrap: { alignItems: 'center', paddingVertical: spacing.sm },
  handle: { width: 40, height: 4, borderRadius: 2 },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: spacing.lg,
    paddingBottom: spacing.md,
    gap: spacing.sm,
  },
  title: { ...typography.heading },
  closeBtn: {
    width: 32,
    height: 32,
    borderRadius: radius.full,
    alignItems: 'center',
    justifyContent: 'center',
    flexShrink: 0,
  },
  scroll: { flexShrink: 1 },
  content: { paddingHorizontal: spacing.lg, paddingBottom: spacing.xl },
  errorBox: { padding: spacing.md, borderRadius: radius.md, marginBottom: spacing.sm },
  segRow: { flexDirection: 'row', gap: 6, marginBottom: spacing.xs },
  segBtn: {
    flex: 1,
    paddingVertical: 8,
    borderRadius: radius.md,
    borderWidth: 1,
    alignItems: 'center',
  },
  label: { ...typography.captionBold, marginBottom: spacing.xs, marginTop: spacing.md },
  input: {
    borderWidth: 1,
    borderRadius: radius.md,
    paddingHorizontal: spacing.md,
    paddingVertical: 0,
    height: 44,
    ...typography.body,
  },
  twoCol: { flexDirection: 'row', gap: spacing.md },
  flex1: { flex: 1, minWidth: 0 },
  chipScroll: { flexGrow: 0 },
  chipRow: { gap: spacing.xs + 2, paddingVertical: 2 },
  tagWrap: { flexDirection: 'row', flexWrap: 'wrap', gap: spacing.xs + 2 },
  chip: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
    paddingHorizontal: spacing.md,
    paddingVertical: 6,
    borderRadius: radius.full,
    borderWidth: 1,
  },
  dot: { width: 7, height: 7, borderRadius: 4 },
  splitHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    marginTop: spacing.md,
    marginBottom: spacing.xs,
  },
  addSplitBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 4,
    paddingHorizontal: spacing.sm + 2,
    paddingVertical: 5,
    borderRadius: radius.md,
    borderWidth: 1,
  },
  splitRow: { flexDirection: 'row', gap: 6, alignItems: 'center', marginBottom: 6 },
  splitAmt: {
    width: 90,
    height: 40,
    borderWidth: 1,
    borderRadius: radius.sm,
    paddingHorizontal: spacing.sm,
    paddingVertical: 0,
    ...typography.caption,
    ...tabularNums,
  },
  splitNote: {
    flex: 1,
    height: 40,
    borderWidth: 1,
    borderRadius: radius.sm,
    paddingHorizontal: spacing.sm,
    paddingVertical: 0,
    ...typography.caption,
  },
  delIconBtn: {
    width: 36,
    height: 40,
    borderRadius: radius.sm,
    alignItems: 'center',
    justifyContent: 'center',
  },
  switchRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    marginTop: spacing.lg,
    paddingTop: spacing.md,
    borderTopWidth: 1,
  },
  actions: { flexDirection: 'row', gap: spacing.sm, marginTop: spacing.lg },
  deleteBtn: {
    width: 50,
    height: 50,
    borderRadius: radius.md,
    alignItems: 'center',
    justifyContent: 'center',
  },
  saveBtn: {
    flex: 1,
    height: 50,
    borderRadius: radius.md,
    alignItems: 'center',
    justifyContent: 'center',
  },
  saveBtnText: { ...typography.bodyBold, color: '#FFFFFF' },
  caption: { ...typography.caption },
  captionBold: { ...typography.captionBold },
  micro: { ...typography.micro },
  inlineCatCard: {
    marginTop: spacing.sm,
    padding: spacing.md,
    borderRadius: radius.md,
    borderWidth: 1,
    gap: spacing.xs + 2,
  },
  inlineGroupHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    marginTop: 2,
  },
  inlineColorRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    marginTop: spacing.xs,
  },
  inlineColorDot: {
    width: 22,
    height: 22,
    borderRadius: 11,
  },
  inlineCreateBtn: {
    marginLeft: 'auto',
    paddingHorizontal: spacing.md,
    paddingVertical: 6,
    borderRadius: radius.md,
  },
  recHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
  },
  recSmallBtn: {
    borderWidth: 1,
    borderRadius: radius.md,
    paddingHorizontal: spacing.sm + 2,
    paddingVertical: 4,
  },
  recCreateBtn: {
    marginTop: spacing.xs,
    borderRadius: radius.md,
    paddingVertical: 9,
    alignItems: 'center',
  },
});
