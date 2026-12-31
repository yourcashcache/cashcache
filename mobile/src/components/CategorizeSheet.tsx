import React, { useEffect, useMemo, useState } from 'react';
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
  const [selectedCategoryId, setSelectedCategoryId] = useState<string | null>(
    transaction?.category_id ?? null
  );
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const insets = useSafeAreaInsets();

  useEffect(() => {
    if (visible && transaction) {
      setSelectedCategoryId(transaction.category_id ?? null);
      setError(null);
    }
  }, [visible, transaction?.id, transaction?.category_id]);

  const activeGroups = useMemo(() => {
    return categoryGroups
      .map((g) => ({
        ...g,
        categories: g.categories.filter((c) => !c.is_archived),
      }))
      .filter((g) => g.categories.length > 0);
  }, [categoryGroups]);

  if (!transaction) return null;

  const hasChange = (selectedCategoryId ?? null) !== (transaction.category_id ?? null);

  const handleApply = async () => {
    if (!hasChange || saving) return;
    setSaving(true);
    setError(null);
    try {
      await onSelectCategory(transaction.id, selectedCategoryId);
      onClose();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to update category');
    } finally {
      setSaving(false);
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
                  borderColor: selectedCategoryId === null ? colors.primary : colors.borderSubtle,
                  backgroundColor: selectedCategoryId === null ? colors.primaryMuted : 'transparent',
                },
              ]}
              disabled={saving}
              onPress={() => setSelectedCategoryId(null)}
            >
              <Tag size={16} color={colors.textSubtle} />
              <Text style={[styles.catName, { color: colors.textMuted }]}>Uncategorized</Text>
              {selectedCategoryId === null ? (
                <Check size={18} color={colors.primaryBright} />
              ) : null}
            </Pressable>

            {activeGroups.map((group) => (
              <View key={group.id} style={styles.groupBlock}>
                <Text style={[styles.groupTitle, { color: colors.textSubtle }]}>
                  {group.name.toUpperCase()} · {group.kind.toUpperCase()}
                </Text>
                {group.categories.map((cat) => {
                  const selected = selectedCategoryId === cat.id;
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
                      disabled={saving}
                      onPress={() => setSelectedCategoryId(cat.id)}
                    >
                      <View style={[styles.dot, { backgroundColor: dotColor }]} />
                      <Text style={[styles.catName, { color: colors.text }]} numberOfLines={1}>
                        {cat.name}
                      </Text>
                      {selected ? (
                        <Check size={18} color={colors.primaryBright} />
                      ) : null}
                    </Pressable>
                  );
                })}
              </View>
            ))}
          </ScrollView>

          <View style={[styles.footer, { borderTopColor: colors.borderSubtle }]}>
            <Pressable
              onPress={onClose}
              disabled={saving}
              style={[
                styles.footerBtn,
                { borderColor: colors.border, backgroundColor: colors.surfaceAlt },
              ]}
            >
              <Text style={[styles.footerCancelText, { color: colors.textMuted }]}>Cancel</Text>
            </Pressable>
            <Pressable
              onPress={() => void handleApply()}
              disabled={saving || !hasChange}
              style={[
                styles.footerBtn,
                {
                  backgroundColor: colors.primary,
                  borderColor: colors.primary,
                  opacity: saving || !hasChange ? 0.45 : 1,
                },
              ]}
            >
              {saving ? (
                <ActivityIndicator size="small" color="#FFFFFF" />
              ) : (
                <Text style={styles.footerApplyText}>Apply</Text>
              )}
            </Pressable>
          </View>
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
  footer: {
    flexDirection: 'row',
    gap: spacing.sm,
    paddingHorizontal: spacing.lg,
    paddingTop: spacing.md,
    borderTopWidth: 1,
  },
  footerBtn: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    paddingVertical: spacing.md,
    borderRadius: radius.md,
    borderWidth: 1,
  },
  footerCancelText: {
    ...typography.captionBold,
  },
  footerApplyText: {
    ...typography.captionBold,
    color: '#FFFFFF',
  },
});
