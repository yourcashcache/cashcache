import React, { useMemo, useState } from 'react';
import {
  ActivityIndicator,
  Modal,
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { Check, Tag, X } from 'lucide-react-native';
import { formatMoney, safeHexColor } from '@cashcache/core';
import type { Category, CategoryGroup, Transaction } from '@cashcache/core';
import { radius, spacing, ThemeColors, typography } from '@/theme';

interface CategorizeSheetProps {
  visible: boolean;
  transaction: Transaction | null;
  categoryGroups: CategoryGroup[];
  colors: ThemeColors;
  masked: boolean;
  onClose: () => void;
  onSelectCategory: (transactionId: string, categoryId: string | null) => Promise<void>;
}

export function CategorizeSheet({
  visible,
  transaction,
  categoryGroups,
  colors,
  masked,
  onClose,
  onSelectCategory,
}: CategorizeSheetProps) {
  const [savingId, setSavingId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const insets = useSafeAreaInsets();

  const activeGroups = useMemo(() => {
    return categoryGroups
      .map((g) => ({
        ...g,
        categories: g.categories.filter((c) => !c.is_archived),
      }))
      .filter((g) => g.categories.length > 0);
  }, [categoryGroups]);

  if (!transaction) return null;

  const handlePick = async (cat: Category | null) => {
    setSavingId(cat ? cat.id : '__clear__');
    setError(null);
    try {
      await onSelectCategory(transaction.id, cat ? cat.id : null);
      onClose();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to update category');
    } finally {
      setSavingId(null);
    }
  };

  return (
    <Modal
      visible={visible}
      transparent
      animationType="slide"
      onRequestClose={onClose}
    >
      <View style={[styles.backdrop, { backgroundColor: colors.overlay }]}>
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
            <View style={styles.headerLeft}>
              <Text style={[styles.title, { color: colors.text }]} numberOfLines={1}>
                {transaction.display_name || transaction.original_description}
              </Text>
              <Text style={[styles.subtitle, { color: colors.textMuted }]}>
                {transaction.date} ·{' '}
                {formatMoney(transaction.amount_cents, transaction.currency, { masked })}
              </Text>
            </View>
            <Pressable
              onPress={onClose}
              style={[styles.closeBtn, { backgroundColor: colors.surfaceAlt }]}
            >
              <X size={18} color={colors.textMuted} />
            </Pressable>
          </View>

          {error ? (
            <View style={[styles.errorBox, { backgroundColor: colors.dangerMuted }]}>
              <Text style={[styles.errorText, { color: colors.danger }]}>{error}</Text>
            </View>
          ) : null}

          <ScrollView
            style={styles.scroll}
            contentContainerStyle={styles.scrollContent}
            showsVerticalScrollIndicator={false}
          >
            <Pressable
              style={[
                styles.catRow,
                {
                  borderColor: !transaction.category_id ? colors.primary : colors.borderSubtle,
                  backgroundColor: !transaction.category_id ? colors.primaryMuted : 'transparent',
                },
              ]}
              disabled={savingId !== null}
              onPress={() => void handlePick(null)}
            >
              <Tag size={16} color={colors.textSubtle} />
              <Text style={[styles.catName, { color: colors.textMuted }]}>Uncategorized</Text>
              {savingId === '__clear__' ? (
                <ActivityIndicator size="small" color={colors.primary} />
              ) : !transaction.category_id ? (
                <Check size={18} color={colors.primaryBright} />
              ) : null}
            </Pressable>

            {activeGroups.map((group) => (
              <View key={group.id} style={styles.groupBlock}>
                <Text style={[styles.groupTitle, { color: colors.textSubtle }]}>
                  {group.name.toUpperCase()} · {group.kind.toUpperCase()}
                </Text>
                {group.categories.map((cat) => {
                  const selected = transaction.category_id === cat.id;
                  const dotColor = safeHexColor(cat.color, colors.primary);
                  return (
                    <Pressable
                      key={cat.id}
                      style={[
                        styles.catRow,
                        {
                          borderColor: selected ? colors.primary : colors.borderSubtle,
                          backgroundColor: selected ? colors.primaryMuted : 'transparent',
                        },
                      ]}
                      disabled={savingId !== null}
                      onPress={() => void handlePick(cat)}
                    >
                      <View style={[styles.dot, { backgroundColor: dotColor }]} />
                      <Text style={[styles.catName, { color: colors.text }]} numberOfLines={1}>
                        {cat.name}
                      </Text>
                      {savingId === cat.id ? (
                        <ActivityIndicator size="small" color={colors.primary} />
                      ) : selected ? (
                        <Check size={18} color={colors.primaryBright} />
                      ) : null}
                    </Pressable>
                  );
                })}
              </View>
            ))}
          </ScrollView>
        </View>
      </View>
    </Modal>
  );
}

const styles = StyleSheet.create({
  backdrop: {
    flex: 1,
    justifyContent: 'flex-end',
  },
  sheet: {
    maxHeight: '82%',
    borderTopLeftRadius: radius.xl,
    borderTopRightRadius: radius.xl,
    borderTopWidth: 1,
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
  headerLeft: {
    flex: 1,
    marginRight: spacing.md,
  },
  title: {
    ...typography.heading,
  },
  subtitle: {
    ...typography.caption,
    marginTop: 2,
  },
  closeBtn: {
    width: 32,
    height: 32,
    borderRadius: radius.full,
    alignItems: 'center',
    justifyContent: 'center',
  },
  errorBox: {
    marginHorizontal: spacing.lg,
    marginBottom: spacing.sm,
    padding: spacing.sm,
    borderRadius: radius.sm,
  },
  errorText: {
    ...typography.caption,
  },
  scroll: {
    paddingHorizontal: spacing.lg,
    flexShrink: 1,
  },
  scrollContent: {
    paddingBottom: spacing.xl,
  },
  groupBlock: {
    marginTop: spacing.md,
  },
  groupTitle: {
    ...typography.micro,
    marginBottom: spacing.xs,
    marginLeft: spacing.xs,
  },
  catRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    paddingVertical: spacing.md,
    paddingHorizontal: spacing.md,
    borderRadius: radius.md,
    borderWidth: 1,
    marginBottom: spacing.xs,
  },
  dot: {
    width: 10,
    height: 10,
    borderRadius: 5,
  },
  catName: {
    ...typography.bodyMedium,
    flex: 1,
  },
});
