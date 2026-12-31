import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  ActivityIndicator,
  FlatList,
  Pressable,
  RefreshControl,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { Plus, Search, Tag, X } from 'lucide-react-native';
import { formatDateHeading, formatMoney, safeHexColor } from '@cashcache/core';
import type { Account, CategoryGroup, Transaction } from '@cashcache/core';
import { useAuth } from '@/context/AuthContext';
import { CategorizeSheet } from '@/components/CategorizeSheet';
import { QuickAddSheet } from '@/components/QuickAddSheet';
import { radius, spacing, tabularNums, typography } from '@/theme';

const PAGE_SIZE = 30;

type FilterChip = 'all' | 'uncategorized' | 'expense' | 'income' | 'transfer' | 'pending';

const CHIPS: { id: FilterChip; label: string }[] = [
  { id: 'all', label: 'All' },
  { id: 'uncategorized', label: 'Uncategorized' },
  { id: 'expense', label: 'Expenses' },
  { id: 'income', label: 'Income' },
  { id: 'transfer', label: 'Transfers' },
  { id: 'pending', label: 'Pending' },
];

export default function TransactionsScreen() {
  const { api, colors, privacyMask } = useAuth();
  const insets = useSafeAreaInsets();
  const [items, setItems] = useState<Transaction[]>([]);
  const [total, setTotal] = useState(0);
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [categoryGroups, setCategoryGroups] = useState<CategoryGroup[]>([]);
  const [searchInput, setSearchInput] = useState('');
  const [debouncedSearch, setDebouncedSearch] = useState('');
  const [activeChip, setActiveChip] = useState<FilterChip>('all');
  const [loading, setLoading] = useState(true);
  const [loadingMore, setLoadingMore] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [categorizeTxn, setCategorizeTxn] = useState<Transaction | null>(null);
  const [quickAddOpen, setQuickAddOpen] = useState(false);

  const fetchSeqRef = useRef(0);

  // Debounce search input
  useEffect(() => {
    const timer = setTimeout(() => {
      setDebouncedSearch(searchInput.trim());
    }, 280);
    return () => clearTimeout(timer);
  }, [searchInput]);

  // Load metadata (accounts + categories) once
  useEffect(() => {
    let active = true;
    Promise.all([
      api.listAccounts().catch(() => ({ accounts: [] })),
      api.listCategories().catch(() => ({ groups: [] })),
    ]).then(([accRes, catRes]) => {
      if (!active) return;
      setAccounts(accRes.accounts);
      setCategoryGroups(catRes.groups);
    });
    return () => {
      active = false;
    };
  }, [api]);

  const buildParams = useCallback(
    (offset: number): Record<string, string> => {
      const params: Record<string, string> = {
        limit: String(PAGE_SIZE),
        offset: String(offset),
      };
      if (debouncedSearch) params.search = debouncedSearch;
      if (activeChip === 'uncategorized') params.category_id = 'uncategorized';
      else if (activeChip === 'pending') params.status = 'pending';
      else if (activeChip !== 'all') params.type = activeChip;
      return params;
    },
    [debouncedSearch, activeChip]
  );

  const loadPage = useCallback(
    async (opts: { reset: boolean; isRefresh?: boolean }) => {
      const seq = ++fetchSeqRef.current;
      const offset = opts.reset ? 0 : items.length;
      if (opts.isRefresh) {
        api.invalidateApiCache();
        setRefreshing(true);
      } else if (opts.reset) {
        setLoading(true);
      } else {
        setLoadingMore(true);
      }
      setError(null);
      try {
        const res = await api.listTransactions(buildParams(offset));
        if (seq !== fetchSeqRef.current) return;
        setTotal(res.total);
        if (opts.reset) {
          setItems(res.transactions);
        } else {
          setItems((prev) => {
            const seen = new Set(prev.map((t) => t.id));
            const merged = [...prev];
            for (const row of res.transactions) {
              if (!seen.has(row.id)) merged.push(row);
            }
            return merged;
          });
        }
      } catch (e) {
        if (seq !== fetchSeqRef.current) return;
        setError(e instanceof Error ? e.message : 'Unable to load transactions.');
      } finally {
        if (seq === fetchSeqRef.current) {
          setLoading(false);
          setLoadingMore(false);
          setRefreshing(false);
        }
      }
    },
    [api, buildParams, items.length]
  );

  useEffect(() => {
    void loadPage({ reset: true });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [api, debouncedSearch, activeChip]);

  const handleLoadMore = () => {
    if (loading || loadingMore || refreshing) return;
    if (items.length >= total) return;
    void loadPage({ reset: false });
  };

  const handleCategorize = async (txnId: string, categoryId: string | null) => {
    const updated = await api.updateTransaction(txnId, {
      category_id: categoryId ?? '',
      clear_category: categoryId === null,
    });
    setItems((prev) => prev.map((t) => (t.id === txnId ? { ...t, ...updated } : t)));
  };

  const handleCreate = async (payload: {
    account_id: string;
    date: string;
    amount_cents: number;
    display_name: string;
    category_id?: string;
    type: Transaction['type'];
    notes?: string;
  }) => {
    await api.createTransaction(payload);
    await loadPage({ reset: true, isRefresh: true });
  };

  const renderItem = ({ item }: { item: Transaction }) => {
    const isPositive = item.amount_cents > 0;
    const catColor = safeHexColor(item.category_color, colors.textSubtle);
    return (
      <Pressable
        onPress={() => setCategorizeTxn(item)}
        style={[
          styles.row,
          { backgroundColor: colors.surface, borderBottomColor: colors.borderSubtle },
        ]}
      >
        <View style={styles.rowLeft}>
          <Text style={[styles.title, { color: colors.text }]} numberOfLines={1}>
            {item.display_name || item.original_description}
          </Text>
          <View style={styles.metaRow}>
            <Text style={[styles.caption, { color: colors.textSubtle }]} numberOfLines={1}>
              {formatDateHeading(item.date)}
              {item.account_name ? ` · ${item.account_name}` : ''}
            </Text>
          </View>
          <View style={styles.badgeRow}>
            <View style={[styles.catBadge, { backgroundColor: colors.surfaceAlt }]}>
              {item.category_name ? (
                <View style={[styles.dot, { backgroundColor: catColor }]} />
              ) : (
                <Tag size={10} color={colors.warning} />
              )}
              <Text
                style={[
                  styles.badgeText,
                  { color: item.category_name ? colors.textMuted : colors.warning },
                ]}
                numberOfLines={1}
              >
                {item.category_name || 'Uncategorized'}
              </Text>
            </View>
            {item.status === 'pending' ? (
              <View style={[styles.catBadge, { backgroundColor: colors.infoMuted }]}>
                <Text style={[styles.badgeText, { color: colors.info }]}>Pending</Text>
              </View>
            ) : null}
          </View>
        </View>
        <Text
          style={[
            styles.amount,
            { color: isPositive ? colors.primaryBright : colors.text },
          ]}
          numberOfLines={1}
        >
          {formatMoney(item.amount_cents, item.currency, { masked: privacyMask })}
        </Text>
      </Pressable>
    );
  };

  return (
    <View style={[styles.container, { backgroundColor: colors.bg }]}>
      {/* Search + Chips Header */}
      <View
        style={[
          styles.controlsWrap,
          { backgroundColor: colors.bg, borderBottomColor: colors.border },
        ]}
      >
        <View
          style={[
            styles.searchBox,
            { backgroundColor: colors.surface, borderColor: colors.border },
          ]}
        >
          <Search size={16} color={colors.textSubtle} />
          <TextInput
            style={[styles.searchInput, { color: colors.text }]}
            placeholder="Search merchants, notes..."
            placeholderTextColor={colors.textSubtle}
            value={searchInput}
            onChangeText={setSearchInput}
            autoCapitalize="none"
            autoCorrect={false}
            returnKeyType="search"
            keyboardAppearance={colors.mode}
          />
          {searchInput ? (
            <Pressable onPress={() => setSearchInput('')}>
              <X size={16} color={colors.textSubtle} />
            </Pressable>
          ) : null}
        </View>

        <ScrollView
          horizontal
          style={styles.chipsScroll}
          showsHorizontalScrollIndicator={false}
          contentContainerStyle={styles.chipsRow}
        >
          {CHIPS.map((chip) => {
            const active = activeChip === chip.id;
            return (
              <Pressable
                key={chip.id}
                onPress={() => setActiveChip(chip.id)}
                style={[
                  styles.chip,
                  {
                    backgroundColor: active ? colors.primary : colors.surface,
                    borderColor: active ? colors.primary : colors.border,
                  },
                ]}
              >
                <Text
                  style={[
                    styles.chipText,
                    { color: active ? '#FFFFFF' : colors.textMuted },
                  ]}
                >
                  {chip.label}
                </Text>
              </Pressable>
            );
          })}
        </ScrollView>
      </View>

      {error ? (
        <View style={[styles.errorBanner, { backgroundColor: colors.dangerMuted }]}>
          <Text style={[styles.errorText, { color: colors.danger }]}>{error}</Text>
        </View>
      ) : null}

      {loading && items.length === 0 ? (
        <View style={styles.center}>
          <ActivityIndicator size="large" color={colors.primaryBright} />
        </View>
      ) : (
        <FlatList
          data={items}
          keyExtractor={(item) => item.id}
          renderItem={renderItem}
          keyboardDismissMode="on-drag"
          onEndReached={handleLoadMore}
          onEndReachedThreshold={0.4}
          refreshControl={
            <RefreshControl
              refreshing={refreshing}
              onRefresh={() => void loadPage({ reset: true, isRefresh: true })}
              tintColor={colors.primaryBright}
            />
          }
          ListHeaderComponent={
            items.length > 0 ? (
              <Text style={[styles.countLabel, { color: colors.textSubtle }]}>
                Showing {items.length} of {total}
              </Text>
            ) : undefined
          }
          ListEmptyComponent={
            <View style={styles.emptyWrap}>
              <Text style={[styles.emptyTitle, { color: colors.text }]}>
                No transactions found
              </Text>
              <Text style={[styles.caption, { color: colors.textSubtle }]}>
                Try adjusting your search or filter chips.
              </Text>
            </View>
          }
          ListFooterComponent={
            loadingMore ? (
              <View style={styles.footerLoader}>
                <ActivityIndicator size="small" color={colors.primaryBright} />
              </View>
            ) : (
              <View style={{ height: 88 + Math.max(insets.bottom, spacing.md) }} />
            )
          }
        />
      )}

      {/* Quick-Add FAB */}
      <Pressable
        onPress={() => setQuickAddOpen(true)}
        style={({ pressed }) => [
          styles.fab,
          {
            bottom: Math.max(insets.bottom, spacing.md) + spacing.md,
            backgroundColor: colors.primary,
            opacity: pressed ? 0.85 : 1,
          },
        ]}
      >
        <Plus size={26} color="#FFFFFF" />
      </Pressable>

      <CategorizeSheet
        visible={categorizeTxn !== null}
        transaction={categorizeTxn}
        categoryGroups={categoryGroups}
        colors={colors}
        masked={privacyMask}
        onClose={() => setCategorizeTxn(null)}
        onSelectCategory={handleCategorize}
      />

      <QuickAddSheet
        visible={quickAddOpen}
        accounts={accounts}
        categoryGroups={categoryGroups}
        colors={colors}
        onClose={() => setQuickAddOpen(false)}
        onSubmit={handleCreate}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1 },
  controlsWrap: {
    paddingHorizontal: spacing.lg,
    paddingTop: spacing.md,
    paddingBottom: spacing.md,
    borderBottomWidth: 1,
    gap: spacing.sm,
  },
  searchBox: {
    flexDirection: 'row',
    alignItems: 'center',
    borderWidth: 1,
    borderRadius: radius.md,
    paddingHorizontal: spacing.md,
    height: 42,
    gap: spacing.sm,
  },
  searchInput: {
    flex: 1,
    paddingVertical: 0,
    ...typography.body,
  },
  chipsScroll: {
    flexGrow: 0,
  },
  chipsRow: {
    gap: spacing.sm,
    paddingVertical: 2,
  },
  chip: {
    paddingHorizontal: spacing.md,
    paddingVertical: 6,
    borderRadius: radius.full,
    borderWidth: 1,
  },
  chipText: {
    ...typography.captionBold,
  },
  errorBanner: {
    margin: spacing.md,
    padding: spacing.md,
    borderRadius: radius.md,
  },
  errorText: {
    ...typography.caption,
  },
  center: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
  },
  countLabel: {
    ...typography.micro,
    paddingHorizontal: spacing.lg,
    paddingVertical: spacing.sm,
  },
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: spacing.lg,
    paddingVertical: spacing.md,
    borderBottomWidth: 1,
    gap: spacing.md,
  },
  rowLeft: {
    flex: 1,
    minWidth: 0,
  },
  title: {
    ...typography.bodyMedium,
  },
  metaRow: {
    marginTop: 2,
  },
  badgeRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.xs,
    marginTop: 5,
  },
  catBadge: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
    paddingHorizontal: 8,
    paddingVertical: 2,
    borderRadius: radius.full,
    maxWidth: 160,
  },
  dot: {
    width: 6,
    height: 6,
    borderRadius: 3,
  },
  badgeText: {
    ...typography.micro,
  },
  caption: {
    ...typography.caption,
  },
  amount: {
    ...typography.bodyBold,
    ...tabularNums,
    flexShrink: 0,
  },
  emptyWrap: {
    paddingVertical: 80,
    alignItems: 'center',
    gap: spacing.xs,
  },
  emptyTitle: {
    ...typography.heading,
  },
  footerLoader: {
    paddingVertical: spacing.lg,
    alignItems: 'center',
  },
  fab: {
    position: 'absolute',
    right: spacing.xl,
    width: 56,
    height: 56,
    borderRadius: 28,
    alignItems: 'center',
    justifyContent: 'center',
    elevation: 5,
    shadowColor: '#000',
    shadowOffset: { width: 0, height: 3 },
    shadowOpacity: 0.25,
    shadowRadius: 5,
  },
});
