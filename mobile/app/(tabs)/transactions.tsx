import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  ActivityIndicator,
  Alert,
  FlatList,
  Modal,
  Pressable,
  RefreshControl,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { Check, Plus, Search, Sparkles, Tag as TagIcon, X } from 'lucide-react-native';
import { formatDateHeading, formatMoney, safeHexColor, todayISO } from '@cashcache/core';
import type {
  Account,
  CategoryGroup,
  MerchantInsights,
  ReviewQueueResponse,
  Tag,
  Transaction,
} from '@cashcache/core';
import { useAuth } from '@/context/AuthContext';
import { TransactionEditSheet } from '@/components/TransactionEditSheet';
import { QuickAddSheet } from '@/components/QuickAddSheet';
import { radius, spacing, tabularNums, typography } from '@/theme';

const PAGE_SIZE = 30;

type FilterChip = 'all' | 'review' | 'uncategorized' | 'expense' | 'income' | 'transfer' | 'pending';
type DateRangeKey = 'all' | '30D' | '90D' | 'YTD';

const CHIPS: { id: FilterChip; label: string }[] = [
  { id: 'all', label: 'All' },
  { id: 'review', label: 'Review' },
  { id: 'uncategorized', label: 'Uncategorized' },
  { id: 'expense', label: 'Expenses' },
  { id: 'income', label: 'Income' },
  { id: 'transfer', label: 'Transfers' },
  { id: 'pending', label: 'Pending' },
];

const DATE_RANGES: { id: DateRangeKey; label: string }[] = [
  { id: 'all', label: 'All Dates' },
  { id: '30D', label: '30D' },
  { id: '90D', label: '90D' },
  { id: 'YTD', label: 'YTD' },
];

function computeDateBounds(range: DateRangeKey): { start_date?: string; end_date?: string } {
  if (range === 'all') return {};
  const today = todayISO();
  if (range === 'YTD') {
    return { start_date: `${today.slice(0, 4)}-01-01`, end_date: today };
  }
  const days = range === '30D' ? 30 : 90;
  const dt = new Date(`${today}T12:00:00Z`);
  dt.setUTCDate(dt.getUTCDate() - days);
  return { start_date: dt.toISOString().slice(0, 10), end_date: today };
}

export default function TransactionsScreen() {
  const { api, colors, privacyMask } = useAuth();
  const insets = useSafeAreaInsets();
  const [items, setItems] = useState<Transaction[]>([]);
  const [total, setTotal] = useState(0);
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [categoryGroups, setCategoryGroups] = useState<CategoryGroup[]>([]);
  const [tags, setTags] = useState<Tag[]>([]);
  const [searchInput, setSearchInput] = useState('');
  const [debouncedSearch, setDebouncedSearch] = useState('');
  const [activeChip, setActiveChip] = useState<FilterChip>('all');
  const [dateRange, setDateRange] = useState<DateRangeKey>('all');
  const [accountFilter, setAccountFilter] = useState<string>('');
  const [loading, setLoading] = useState(true);
  const [loadingMore, setLoadingMore] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [autoBusy, setAutoBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [editTxn, setEditTxn] = useState<Transaction | null>(null);
  const [quickAddOpen, setQuickAddOpen] = useState(false);
  const [reviewQueue, setReviewQueue] = useState<ReviewQueueResponse | null>(null);
  const [merchantSheetName, setMerchantSheetName] = useState<string | null>(null);
  const [merchantData, setMerchantData] = useState<MerchantInsights | null>(null);
  const [merchantLoading, setMerchantLoading] = useState(false);
  const [aliasInput, setAliasInput] = useState('');
  const [aliasSaving, setAliasSaving] = useState(false);

  const loadReview = useCallback(async () => {
    try {
      const rq = await api.getReviewQueue(false);
      setReviewQueue(rq);
    } catch {
      // Non-fatal
    }
  }, [api]);

  useEffect(() => {
    void loadReview();
  }, [loadReview]);

  const openMerchantSheet = async (name: string) => {
    setMerchantSheetName(name);
    setMerchantLoading(true);
    setMerchantData(null);
    try {
      const res = await api.getMerchantInsights(name);
      setMerchantData(res);
      setAliasInput(res.alias?.canonical_name || res.canonical_name);
    } catch {
      setAliasInput(name);
    } finally {
      setMerchantLoading(false);
    }
  };

  const handleSaveAlias = async () => {
    if (!merchantSheetName || !aliasInput.trim()) return;
    setAliasSaving(true);
    try {
      const pat = merchantData?.alias?.pattern || merchantData?.canonical_name || merchantSheetName;
      await api.upsertMerchantAlias({
        pattern: pat,
        canonical_name: aliasInput.trim(),
        apply_to_existing: true,
      });
      setMerchantSheetName(null);
      await Promise.all([loadPage({ reset: true, isRefresh: true }), loadReview()]);
    } catch (e) {
      Alert.alert('Error', e instanceof Error ? e.message : 'Unable to save alias.');
    } finally {
      setAliasSaving(false);
    }
  };

  const handleMarkReviewed = async (ids: string[]) => {
    try {
      await api.markTransactionsReviewed(ids, true);
      await Promise.all([loadReview(), loadPage({ reset: true, isRefresh: true })]);
    } catch (e) {
      Alert.alert('Error', e instanceof Error ? e.message : 'Unable to mark reviewed.');
    }
  };

  const fetchSeqRef = useRef(0);

  // Debounce search input
  useEffect(() => {
    const timer = setTimeout(() => {
      setDebouncedSearch(searchInput.trim());
    }, 280);
    return () => clearTimeout(timer);
  }, [searchInput]);

  const loadCategories = useCallback(async () => {
    try {
      const catRes = await api.listCategories();
      setCategoryGroups(catRes.groups);
    } catch {
      // Ignore transient refresh failure
    }
  }, [api]);

  // Load metadata (accounts + categories + tags) once
  useEffect(() => {
    let active = true;
    Promise.all([
      api.listAccounts().catch(() => ({ accounts: [] })),
      api.listCategories().catch(() => ({ groups: [] })),
      api.listTags().catch(() => ({ tags: [] })),
    ]).then(([accRes, catRes, tagRes]) => {
      if (!active) return;
      setAccounts(accRes.accounts);
      setCategoryGroups(catRes.groups);
      setTags(tagRes.tags);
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
      else if (activeChip === 'review') params.unreviewed = 'true';
      else if (activeChip === 'pending') params.status = 'pending';
      else if (activeChip !== 'all') params.type = activeChip;
      if (accountFilter) params.account_id = accountFilter;
      const bounds = computeDateBounds(dateRange);
      if (bounds.start_date) params.start_date = bounds.start_date;
      if (bounds.end_date) params.end_date = bounds.end_date;
      return params;
    },
    [debouncedSearch, activeChip, accountFilter, dateRange]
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
  }, [api, debouncedSearch, activeChip, accountFilter, dateRange]);

  const handleLoadMore = () => {
    if (loading || loadingMore || refreshing) return;
    if (items.length >= total) return;
    void loadPage({ reset: false });
  };

  const handleAutoCategorize = async () => {
    setAutoBusy(true);
    try {
      const res = await api.autoCategorizeTransactions();
      await loadPage({ reset: true, isRefresh: true });
      Alert.alert(
        'Auto-Categorize Complete',
        `Scanned ${res.scanned} transaction${res.scanned === 1 ? '' : 's'} and categorized ${res.categorized} (rules: ${res.by_rules}, history: ${res.by_history}, smart: ${res.by_heuristic}).`
      );
    } catch (e) {
      Alert.alert(
        'Auto-Categorize Failed',
        e instanceof Error ? e.message : 'Unable to auto-categorize transactions.'
      );
    } finally {
      setAutoBusy(false);
    }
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
        onPress={() => setEditTxn(item)}
        onLongPress={() => void openMerchantSheet(item.merchant_name || item.display_name)}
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
                <TagIcon size={10} color={colors.warning} />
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
            {item.splits && item.splits.length > 0 ? (
              <View style={[styles.catBadge, { backgroundColor: colors.accentMuted }]}>
                <Text style={[styles.badgeText, { color: colors.accent }]}>
                  Split ({item.splits.length})
                </Text>
              </View>
            ) : null}
            {item.status === 'pending' ? (
              <View style={[styles.catBadge, { backgroundColor: colors.infoMuted }]}>
                <Text style={[styles.badgeText, { color: colors.info }]}>Pending</Text>
              </View>
            ) : null}
            {item.tags && item.tags.length > 0
              ? item.tags.slice(0, 2).map((tg) => (
                  <View
                    key={tg.id}
                    style={[styles.catBadge, { backgroundColor: colors.surfaceAlt }]}
                  >
                    <View
                      style={[
                        styles.dot,
                        { backgroundColor: safeHexColor(tg.color, colors.accent) },
                      ]}
                    />
                    <Text
                      style={[styles.badgeText, { color: colors.textMuted }]}
                      numberOfLines={1}
                    >
                      {tg.name}
                    </Text>
                  </View>
                ))
              : null}
          </View>
        </View>
        <View style={styles.amountCol}>
          <Text
            style={[
              styles.amount,
              { color: isPositive ? colors.primaryBright : colors.text },
            ]}
            numberOfLines={1}
          >
            {formatMoney(item.amount_cents, item.currency, { masked: privacyMask })}
          </Text>
          {item.estimated_reward ? (
            <Text
              style={[
                styles.rewardHint,
                {
                  color:
                    (item.estimated_reward.missed_cents ?? 0) > 0
                      ? colors.warning
                      : colors.primaryBright,
                },
              ]}
              numberOfLines={1}
            >
              +{formatMoney(item.estimated_reward.estimated_cents, item.currency, {
                masked: privacyMask,
              })}{' '}
              ({item.estimated_reward.effective_pct.toFixed(1)}%)
            </Text>
          ) : null}
        </View>
        {activeChip === 'review' && !item.reviewed_at ? (
          <Pressable
            onPress={() => void handleMarkReviewed([item.id])}
            hitSlop={8}
            style={{
              marginLeft: 6,
              padding: 4,
              borderRadius: radius.full,
              backgroundColor: colors.primaryMuted,
            }}
          >
            <Check size={14} color={colors.primary} />
          </Pressable>
        ) : null}
      </Pressable>
    );
  };

  return (
    <View style={[styles.container, { backgroundColor: colors.bg }]}>
      {/* Search + Auto + Chips Header */}
      <View
        style={[
          styles.controlsWrap,
          { backgroundColor: colors.bg, borderBottomColor: colors.border },
        ]}
      >
        <View style={styles.searchRow}>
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
              <Pressable onPress={() => setSearchInput('')} hitSlop={8}>
                <X size={16} color={colors.textSubtle} />
              </Pressable>
            ) : null}
          </View>
          <Pressable
            onPress={() => void handleAutoCategorize()}
            disabled={autoBusy}
            style={({ pressed }) => [
              styles.autoBtn,
              {
                backgroundColor: colors.surface,
                borderColor: colors.border,
                opacity: autoBusy || pressed ? 0.65 : 1,
              },
            ]}
          >
            <Sparkles size={14} color={colors.primaryBright} />
            <Text style={[styles.autoBtnText, { color: colors.text }]}>
              {autoBusy ? '…' : 'Auto'}
            </Text>
          </Pressable>
        </View>

        {/* Type / status filter chips */}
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
                  {chip.id === 'review' && (reviewQueue?.counts.unreviewed ?? 0) > 0
                    ? `Review (${reviewQueue!.counts.unreviewed})`
                    : chip.label}
                </Text>
              </Pressable>
            );
          })}
        </ScrollView>

        {/* Date range + account filter chips */}
        <ScrollView
          horizontal
          style={styles.chipsScroll}
          showsHorizontalScrollIndicator={false}
          contentContainerStyle={styles.chipsRow}
        >
          {DATE_RANGES.map((dr) => {
            const active = dateRange === dr.id;
            return (
              <Pressable
                key={dr.id}
                onPress={() => setDateRange(dr.id)}
                style={[
                  styles.subChip,
                  {
                    backgroundColor: active ? colors.infoMuted : colors.inputBg,
                    borderColor: active ? colors.info : colors.border,
                  },
                ]}
              >
                <Text
                  style={[
                    styles.subChipText,
                    { color: active ? colors.info : colors.textMuted },
                  ]}
                >
                  {dr.label}
                </Text>
              </Pressable>
            );
          })}
          {accounts.length > 0 ? (
            <View style={[styles.chipDivider, { backgroundColor: colors.border }]} />
          ) : null}
          {accounts.length > 0 ? (
            <Pressable
              onPress={() => setAccountFilter('')}
              style={[
                styles.subChip,
                {
                  backgroundColor: !accountFilter ? colors.accentMuted : colors.inputBg,
                  borderColor: !accountFilter ? colors.accent : colors.border,
                },
              ]}
            >
              <Text
                style={[
                  styles.subChipText,
                  { color: !accountFilter ? colors.accent : colors.textMuted },
                ]}
              >
                All Accounts
              </Text>
            </Pressable>
          ) : null}
          {accounts.map((acc) => {
            const active = accountFilter === acc.id;
            return (
              <Pressable
                key={acc.id}
                onPress={() => setAccountFilter(active ? '' : acc.id)}
                style={[
                  styles.subChip,
                  {
                    backgroundColor: active ? colors.accentMuted : colors.inputBg,
                    borderColor: active ? colors.accent : colors.border,
                  },
                ]}
              >
                <Text
                  style={[
                    styles.subChipText,
                    { color: active ? colors.accent : colors.textMuted },
                  ]}
                  numberOfLines={1}
                >
                  {acc.custom_name || acc.name}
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

      <TransactionEditSheet
        visible={editTxn !== null}
        transaction={editTxn}
        categoryGroups={categoryGroups}
        tags={tags}
        onClose={() => setEditTxn(null)}
        onSaved={() => void loadPage({ reset: true, isRefresh: true })}
        onCategoriesChanged={() => void loadCategories()}
      />

      <QuickAddSheet
        visible={quickAddOpen}
        accounts={accounts}
        categoryGroups={categoryGroups}
        colors={colors}
        onClose={() => setQuickAddOpen(false)}
        onSubmit={handleCreate}
      />

      <Modal
        visible={merchantSheetName !== null}
        transparent
        animationType="slide"
        onRequestClose={() => setMerchantSheetName(null)}
      >
        <View style={{ flex: 1, justifyContent: 'flex-end', backgroundColor: colors.overlay }}>
          <View
            style={{
              backgroundColor: colors.surface,
              borderTopLeftRadius: radius.lg,
              borderTopRightRadius: radius.lg,
              padding: spacing.lg,
              gap: spacing.sm,
            }}
          >
            <View style={{ flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center' }}>
              <Text style={[styles.badgeText, { color: colors.text, fontSize: 16, fontWeight: '700' }]}>
                {merchantData?.canonical_name || merchantSheetName}
              </Text>
              <Pressable onPress={() => setMerchantSheetName(null)} hitSlop={8}>
                <X size={20} color={colors.textMuted} />
              </Pressable>
            </View>
            {merchantLoading ? (
              <ActivityIndicator size="small" color={colors.primary} />
            ) : merchantData ? (
              <View style={{ flexDirection: 'row', gap: spacing.sm }}>
                <View style={{ flex: 1, padding: spacing.sm, borderRadius: radius.sm, backgroundColor: colors.bgElevated }}>
                  <Text style={{ color: colors.textSubtle, fontSize: 10 }}>Visits</Text>
                  <Text style={{ color: colors.text, fontSize: 15, fontWeight: '700' }}>{merchantData.visit_count}</Text>
                </View>
                <View style={{ flex: 1, padding: spacing.sm, borderRadius: radius.sm, backgroundColor: colors.bgElevated }}>
                  <Text style={{ color: colors.textSubtle, fontSize: 10 }}>Total (2Y)</Text>
                  <Text style={{ color: colors.text, fontSize: 15, fontWeight: '700' }}>
                    {formatMoney(merchantData.total_spent_cents, 'USD', { masked: privacyMask })}
                  </Text>
                </View>
              </View>
            ) : null}
            <Text style={{ color: colors.textMuted, fontSize: 11 }}>Clean Merchant Name (Alias)</Text>
            <TextInput
              value={aliasInput}
              onChangeText={setAliasInput}
              style={{
                borderWidth: 1,
                borderColor: colors.border,
                borderRadius: radius.sm,
                paddingHorizontal: spacing.sm,
                paddingVertical: spacing.xs,
                backgroundColor: colors.inputBg,
                color: colors.text,
              }}
            />
            <Pressable
              disabled={aliasSaving || !aliasInput.trim()}
              onPress={() => void handleSaveAlias()}
              style={{
                backgroundColor: colors.primary,
                borderRadius: radius.sm,
                paddingVertical: spacing.sm,
                alignItems: 'center',
                opacity: aliasSaving || !aliasInput.trim() ? 0.5 : 1,
              }}
            >
              <Text style={{ color: '#FFFFFF', fontWeight: '700' }}>
                {aliasSaving ? 'Saving…' : 'Save & Normalize Past'}
              </Text>
            </Pressable>
          </View>
        </View>
      </Modal>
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
  searchRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
  },
  searchBox: {
    flex: 1,
    minWidth: 0,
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
  autoBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    flexShrink: 0,
    gap: 5,
    height: 42,
    paddingHorizontal: spacing.md,
    borderRadius: radius.md,
    borderWidth: 1,
  },
  autoBtnText: {
    ...typography.captionBold,
    fontSize: 12,
  },
  chipsScroll: {
    flexGrow: 0,
  },
  chipsRow: {
    alignItems: 'center',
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
  subChip: {
    paddingHorizontal: spacing.md,
    paddingVertical: 5,
    borderRadius: radius.full,
    borderWidth: 1,
    maxWidth: 160,
  },
  subChipText: {
    ...typography.micro,
  },
  chipDivider: {
    width: 1,
    height: 18,
    marginHorizontal: 2,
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
    flexWrap: 'wrap',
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
    flexShrink: 1,
  },
  caption: {
    ...typography.caption,
  },
  amountCol: {
    alignItems: 'flex-end',
    flexShrink: 0,
  },
  amount: {
    ...typography.bodyBold,
    ...tabularNums,
    flexShrink: 0,
  },
  rewardHint: {
    ...typography.micro,
    ...tabularNums,
    fontSize: 10,
    marginTop: 2,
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
