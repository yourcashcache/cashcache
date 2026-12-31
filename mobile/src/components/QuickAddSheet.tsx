import React, { useEffect, useMemo, useState } from 'react';
import {
  ActivityIndicator,
  KeyboardAvoidingView,
  Modal,
  Platform,
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { X } from 'lucide-react-native';
import { dollarsToCents, todayISO } from '@cashcache/core';
import type { Account, CategoryGroup, Transaction } from '@cashcache/core';
import { MoneyTextInput } from '@/components/MoneyTextInput';
import { radius, spacing, ThemeColors, typography } from '@/theme';

interface QuickAddPayload {
  account_id: string;
  date: string;
  amount_cents: number;
  display_name: string;
  category_id?: string;
  type: Transaction['type'];
  notes?: string;
}

interface QuickAddSheetProps {
  visible: boolean;
  accounts: Account[];
  categoryGroups: CategoryGroup[];
  colors: ThemeColors;
  onClose: () => void;
  onSubmit: (payload: QuickAddPayload) => Promise<void>;
}

const TXN_TYPES: { value: Transaction['type']; label: string }[] = [
  { value: 'expense', label: 'Expense' },
  { value: 'income', label: 'Income' },
  { value: 'transfer', label: 'Transfer' },
];

export function QuickAddSheet({
  visible,
  accounts,
  categoryGroups,
  colors,
  onClose,
  onSubmit,
}: QuickAddSheetProps) {
  const [txnType, setTxnType] = useState<Transaction['type']>('expense');
  const [displayName, setDisplayName] = useState('');
  const [amount, setAmount] = useState('');
  const [date, setDate] = useState(todayISO());
  const [accountId, setAccountId] = useState('');
  const [categoryId, setCategoryId] = useState('');
  const [notes, setNotes] = useState('');
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const insets = useSafeAreaInsets();

  useEffect(() => {
    if (visible) {
      setDate(todayISO());
      setError(null);
      if (!accountId && accounts.length > 0) {
        setAccountId(accounts[0].id);
      }
    }
  }, [visible, accounts, accountId]);

  const flatCategories = useMemo(() => {
    const out: { id: string; name: string; groupName: string }[] = [];
    for (const g of categoryGroups) {
      for (const c of g.categories) {
        if (!c.is_archived) {
          out.push({ id: c.id, name: c.name, groupName: g.name });
        }
      }
    }
    return out;
  }, [categoryGroups]);

  const handleSave = async () => {
    const trimmedName = displayName.trim();
    const rawCents = Math.abs(dollarsToCents(amount));
    if (!accountId) {
      setError('Select an account.');
      return;
    }
    if (!trimmedName) {
      setError('Enter a merchant or description.');
      return;
    }
    if (rawCents <= 0) {
      setError('Enter a valid amount greater than zero.');
      return;
    }
    if (!/^\d{4}-\d{2}-\d{2}$/.test(date.trim())) {
      setError('Date must be in YYYY-MM-DD format.');
      return;
    }

    const signedCents = txnType === 'expense' ? -rawCents : rawCents;

    setSaving(true);
    setError(null);
    try {
      await onSubmit({
        account_id: accountId,
        date: date.trim(),
        amount_cents: signedCents,
        display_name: trimmedName,
        category_id: categoryId || undefined,
        type: txnType,
        notes: notes.trim() || undefined,
      });
      setDisplayName('');
      setAmount('');
      setCategoryId('');
      setNotes('');
      onClose();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to create transaction');
    } finally {
      setSaving(false);
    }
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
            <Text style={[styles.title, { color: colors.text }]}>Add Transaction</Text>
            <Pressable
              onPress={onClose}
              style={[styles.closeBtn, { backgroundColor: colors.surfaceAlt }]}
            >
              <X size={18} color={colors.textMuted} />
            </Pressable>
          </View>

          <ScrollView
            style={styles.scroll}
            keyboardShouldPersistTaps="handled"
            keyboardDismissMode="on-drag"
            contentContainerStyle={styles.content}
            showsVerticalScrollIndicator={false}
          >
            {error ? (
              <View style={[styles.errorBox, { backgroundColor: colors.dangerMuted }]}>
                <Text style={[styles.errorText, { color: colors.danger }]}>{error}</Text>
              </View>
            ) : null}

            <View style={styles.segmentRow}>
              {TXN_TYPES.map((t) => {
                const active = txnType === t.value;
                return (
                  <Pressable
                    key={t.value}
                    onPress={() => setTxnType(t.value)}
                    style={[
                      styles.segmentBtn,
                      {
                        backgroundColor: active ? colors.primary : colors.inputBg,
                        borderColor: active ? colors.primary : colors.border,
                      },
                    ]}
                  >
                    <Text
                      style={[
                        styles.segmentText,
                        { color: active ? '#FFFFFF' : colors.textMuted },
                      ]}
                    >
                      {t.label}
                    </Text>
                  </Pressable>
                );
              })}
            </View>

            <Text style={[styles.label, { color: colors.textMuted }]}>Description</Text>
            <TextInput
              style={[
                styles.input,
                {
                  backgroundColor: colors.inputBg,
                  borderColor: colors.border,
                  color: colors.text,
                },
              ]}
              placeholder="Coffee Shop, Paycheck..."
              placeholderTextColor={colors.textSubtle}
              keyboardAppearance={colors.mode}
              value={displayName}
              onChangeText={setDisplayName}
            />

            <View style={styles.row}>
              <View style={styles.flex1}>
                <Text style={[styles.label, { color: colors.textMuted }]}>Amount</Text>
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
                  placeholder="0.00"
                  placeholderTextColor={colors.textSubtle}
                  keyboardAppearance={colors.mode}
                  value={amount}
                  onChangeText={setAmount}
                />
              </View>
              <View style={styles.flex1}>
                <Text style={[styles.label, { color: colors.textMuted }]}>Date</Text>
                <TextInput
                  style={[
                    styles.input,
                    {
                      backgroundColor: colors.inputBg,
                      borderColor: colors.border,
                      color: colors.text,
                    },
                  ]}
                  placeholder="YYYY-MM-DD"
                  placeholderTextColor={colors.textSubtle}
                  autoCapitalize="none"
                  keyboardAppearance={colors.mode}
                  value={date}
                  onChangeText={setDate}
                />
              </View>
            </View>

            <Text style={[styles.label, { color: colors.textMuted }]}>Account</Text>
            <ScrollView
              horizontal
              showsHorizontalScrollIndicator={false}
              contentContainerStyle={styles.chipRow}
            >
              {accounts.map((acc) => {
                const selected = acc.id === accountId;
                return (
                  <Pressable
                    key={acc.id}
                    onPress={() => setAccountId(acc.id)}
                    style={[
                      styles.chip,
                      {
                        backgroundColor: selected ? colors.primaryMuted : colors.inputBg,
                        borderColor: selected ? colors.primary : colors.border,
                      },
                    ]}
                  >
                    <Text
                      style={[
                        styles.chipText,
                        { color: selected ? colors.primaryBright : colors.textMuted },
                      ]}
                      numberOfLines={1}
                    >
                      {acc.custom_name || acc.name}
                    </Text>
                  </Pressable>
                );
              })}
            </ScrollView>

            <Text style={[styles.label, { color: colors.textMuted }]}>Category (optional)</Text>
            <ScrollView
              horizontal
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
                <Text
                  style={[
                    styles.chipText,
                    { color: !categoryId ? colors.primaryBright : colors.textMuted },
                  ]}
                >
                  None
                </Text>
              </Pressable>
              {flatCategories.map((c) => {
                const selected = c.id === categoryId;
                return (
                  <Pressable
                    key={c.id}
                    onPress={() => setCategoryId(c.id)}
                    style={[
                      styles.chip,
                      {
                        backgroundColor: selected ? colors.primaryMuted : colors.inputBg,
                        borderColor: selected ? colors.primary : colors.border,
                      },
                    ]}
                  >
                    <Text
                      style={[
                        styles.chipText,
                        { color: selected ? colors.primaryBright : colors.textMuted },
                      ]}
                      numberOfLines={1}
                    >
                      {c.name}
                    </Text>
                  </Pressable>
                );
              })}
            </ScrollView>

            <Text style={[styles.label, { color: colors.textMuted }]}>Notes (optional)</Text>
            <TextInput
              style={[
                styles.input,
                {
                  backgroundColor: colors.inputBg,
                  borderColor: colors.border,
                  color: colors.text,
                },
              ]}
              placeholder="Memo or details"
              placeholderTextColor={colors.textSubtle}
              keyboardAppearance={colors.mode}
              value={notes}
              onChangeText={setNotes}
            />

            <Pressable
              style={({ pressed }) => [
                styles.saveBtn,
                { backgroundColor: colors.primary, opacity: pressed || saving ? 0.8 : 1 },
              ]}
              disabled={saving}
              onPress={() => void handleSave()}
            >
              {saving ? (
                <ActivityIndicator color="#FFFFFF" />
              ) : (
                <Text style={styles.saveBtnText}>Save Transaction</Text>
              )}
            </Pressable>
          </ScrollView>
        </View>
      </KeyboardAvoidingView>
    </Modal>
  );
}

const styles = StyleSheet.create({
  backdrop: {
    flex: 1,
    justifyContent: 'flex-end',
  },
  sheet: {
    maxHeight: '88%',
    borderTopLeftRadius: radius.xl,
    borderTopRightRadius: radius.xl,
    borderTopWidth: 1,
  },
  scroll: {
    flexShrink: 1,
  },
  handleWrap: {
    alignItems: 'center',
    paddingVertical: spacing.sm,
  },
  handle: {
    width: 40,
    height: 4,
    borderRadius: 2,
  },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: spacing.lg,
    paddingBottom: spacing.md,
  },
  title: {
    ...typography.heading,
  },
  closeBtn: {
    width: 32,
    height: 32,
    borderRadius: radius.full,
    alignItems: 'center',
    justifyContent: 'center',
  },
  content: {
    paddingHorizontal: spacing.lg,
    paddingBottom: spacing.xl,
  },
  errorBox: {
    padding: spacing.md,
    borderRadius: radius.md,
    marginBottom: spacing.md,
  },
  errorText: {
    ...typography.caption,
  },
  segmentRow: {
    flexDirection: 'row',
    gap: spacing.sm,
    marginBottom: spacing.md,
  },
  segmentBtn: {
    flex: 1,
    paddingVertical: spacing.sm,
    borderRadius: radius.md,
    borderWidth: 1,
    alignItems: 'center',
  },
  segmentText: {
    ...typography.captionBold,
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
  row: {
    flexDirection: 'row',
    gap: spacing.md,
  },
  flex1: {
    flex: 1,
  },
  chipRow: {
    gap: spacing.sm,
    paddingVertical: spacing.xs,
  },
  chip: {
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm,
    borderRadius: radius.full,
    borderWidth: 1,
    maxWidth: 180,
  },
  chipText: {
    ...typography.captionBold,
  },
  saveBtn: {
    height: 50,
    borderRadius: radius.md,
    alignItems: 'center',
    justifyContent: 'center',
    marginTop: spacing.xl,
  },
  saveBtnText: {
    ...typography.bodyBold,
    color: '#FFFFFF',
  },
});
