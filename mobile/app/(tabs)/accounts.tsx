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
import { useRouter, type Href } from 'expo-router';
import {
  Building2,
  Calculator,
  ChevronRight,
  CreditCard,
  Home,
  Landmark,
  Plus,
  RefreshCw,
  Trash2,
  TrendingUp,
  Wallet,
  X,
} from 'lucide-react-native';
import {
  dollarsToCents,
  formatAccountType,
  formatMoney,
  isAssetPageAccount,
  todayISO,
} from '@cashcache/core';
import type {
  Account,
  AccountReconciliationResponse,
  ConnectionHealthItem,
} from '@cashcache/core';
import { MortgageEvalSheet } from '@/components/MortgageEvalSheet';
import { useAuth } from '@/context/AuthContext';
import { radius, spacing, tabularNums, typography } from '@/theme';

const ACCOUNT_TYPES: Account['type'][] = [
  'depository',
  'investment',
  'credit',
  'loan',
  'liability',
];

const LIABILITY_TYPES = new Set<Account['type']>(['credit', 'loan', 'liability']);

const SUBTYPE_OPTIONS: Record<Account['type'], string[]> = {
  depository: ['checking', 'savings', 'money_market', 'cd'],
  investment: ['brokerage', '401k', 'ira', 'roth_ira', 'hsa', '529'],
  asset: ['real_estate', 'crypto', 'precious_metals', 'vehicle', 'private_equity', 'collectible', 'other'],
  credit: ['credit_card', 'line_of_credit'],
  loan: ['mortgage', 'auto', 'student', 'personal'],
  liability: ['other', 'private_loan'],
};

function typeIcon(type: Account['type'], color: string) {
  switch (type) {
    case 'depository':
      return <Landmark size={16} color={color} />;
    case 'investment':
      return <TrendingUp size={16} color={color} />;
    case 'asset':
      return <Home size={16} color={color} />;
    case 'credit':
      return <CreditCard size={16} color={color} />;
    case 'loan':
      return <Building2 size={16} color={color} />;
    default:
      return <Wallet size={16} color={color} />;
  }
}

function effectiveCents(acc: Account): number {
  return acc.effective_balance_cents ?? acc.current_balance_cents;
}

function accountDisplayName(acc: Account): string {
  return (acc.custom_name?.trim() || acc.name).trim();
}

export default function AccountsScreen() {
  const { api, colors, privacyMask } = useAuth();
  const router = useRouter();
  const insets = useSafeAreaInsets();

  const [accounts, setAccounts] = useState<Account[]>([]);
  const [rentcastConfigured, setRentcastConfigured] = useState(false);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [refreshingValId, setRefreshingValId] = useState<string | null>(null);
  const [reconData, setReconData] = useState<AccountReconciliationResponse | null>(null);
  const [syncingConnId, setSyncingConnId] = useState<string | null>(null);

  const [evalAccount, setEvalAccount] = useState<Account | null>(null);

  // Add account modal state
  const [showAdd, setShowAdd] = useState(false);
  const [addName, setAddName] = useState('');
  const [addType, setAddType] = useState<Account['type']>('depository');
  const [addSubtype, setAddSubtype] = useState('checking');
  const [addBalance, setAddBalance] = useState('0.00');
  const [addOwnership, setAddOwnership] = useState('100');
  const [addAddress, setAddAddress] = useState('');
  const [addIncNW, setAddIncNW] = useState(true);
  const [addIncBudget, setAddIncBudget] = useState(true);
  const [addSaving, setAddSaving] = useState(false);
  const [addError, setAddError] = useState<string | null>(null);

  // Edit account modal state
  const [editAcc, setEditAcc] = useState<Account | null>(null);
  const [editCustomName, setEditCustomName] = useState('');
  const [editOwnership, setEditOwnership] = useState('100');
  const [editAddress, setEditAddress] = useState('');
  const [editLinkedLoanId, setEditLinkedLoanId] = useState('');
  const [editIncNW, setEditIncNW] = useState(true);
  const [editIncBudget, setEditIncBudget] = useState(true);
  const [editBalanceInput, setEditBalanceInput] = useState('');
  const [editSaving, setEditSaving] = useState(false);
  const [editError, setEditError] = useState<string | null>(null);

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
        const [res, recon] = await Promise.all([
          api.listAccounts(),
          api.getAccountReconciliation().catch(() => null),
        ]);
        setAccounts(res.accounts);
        setRentcastConfigured(Boolean(res.rentcast_configured));
        if (recon) {
          setReconData(recon);
        }
      } catch (e) {
        setError(e instanceof Error ? e.message : 'Unable to load accounts.');
      } finally {
        setLoading(false);
        setRefreshing(false);
      }
    },
    [api]
  );

  useEffect(() => {
    void load(false);
  }, [load]);

  const attentionConnections = useMemo(
    () => (reconData?.connections ?? []).filter((c) => c.needs_attention),
    [reconData]
  );

  const hasHealthErrors = useMemo(
    () => attentionConnections.some((c) => c.status !== 'healthy'),
    [attentionConnections]
  );

  const formatHealthStatus = useCallback((conn: ConnectionHealthItem): { text: string; isError: boolean } => {
    if (conn.status === 'needs_reauth') {
      return { text: 'Re-auth required', isError: true };
    }
    if (conn.status !== 'healthy') {
      return { text: conn.last_error || 'Sync error', isError: true };
    }
    if (conn.stale_hours && conn.stale_hours > 48) {
      const ago =
        conn.stale_hours >= 72
          ? `${Math.round(conn.stale_hours / 24)}d`
          : `${Math.round(conn.stale_hours)}h`;
      return { text: `Last synced ${ago} ago`, isError: false };
    }
    return { text: 'Never synced', isError: false };
  }, []);

  const handleSyncConnection = useCallback(
    async (conn: ConnectionHealthItem) => {
      setSyncingConnId(conn.connection_id);
      try {
        const run = await api.syncConnection(conn.connection_id);
        if (run.status !== 'success') {
          Alert.alert(
            'Sync failed',
            run.error_message || `Unable to sync ${conn.institution_name}.`
          );
        }
        await load(true);
      } catch (e) {
        Alert.alert(
          'Sync failed',
          e instanceof Error ? e.message : `Unable to sync ${conn.institution_name}.`
        );
      } finally {
        setSyncingConnId(null);
      }
    },
    [api, load]
  );

  const accountById = useMemo(
    () => new Map(accounts.map((a) => [a.id, a])),
    [accounts]
  );

  const loanAccounts = useMemo(
    () => accounts.filter((a) => a.type === 'loan' || a.type === 'liability'),
    [accounts]
  );

  const totals = useMemo(() => {
    let assets = 0;
    let liabilities = 0;
    for (const acc of accounts) {
      if (!acc.include_in_net_worth) continue;
      const eff = effectiveCents(acc);
      if (LIABILITY_TYPES.has(acc.type)) {
        liabilities += Math.abs(eff);
      } else {
        assets += eff;
      }
    }
    return { assets, liabilities, net: assets - liabilities };
  }, [accounts]);

  const groups = useMemo(() => {
    const map = new Map<Account['type'], Account[]>();
    for (const acc of accounts) {
      if (isAssetPageAccount(acc)) continue;
      const list = map.get(acc.type) ?? [];
      list.push(acc);
      map.set(acc.type, list);
    }
    return ACCOUNT_TYPES.filter((t) => map.has(t)).map((t) => {
      const items = map.get(t)!;
      const isLiability = LIABILITY_TYPES.has(t);
      const subtotal = items.reduce(
        (sum, a) => sum + (isLiability ? Math.abs(effectiveCents(a)) : effectiveCents(a)),
        0
      );
      return { type: t, label: formatAccountType(t), items, subtotal, isLiability };
    });
  }, [accounts]);

  const openAdd = () => {
    setAddName('');
    setAddType('depository');
    setAddSubtype('checking');
    setAddBalance('0.00');
    setAddOwnership('100');
    setAddAddress('');
    setAddIncNW(true);
    setAddIncBudget(true);
    setAddError(null);
    setShowAdd(true);
  };

  const handleSelectAddType = (t: Account['type']) => {
    setAddType(t);
    setAddSubtype(SUBTYPE_OPTIONS[t][0] ?? 'other');
    if (LIABILITY_TYPES.has(t) || t === 'investment' || t === 'asset') {
      setAddIncBudget(false);
    } else {
      setAddIncBudget(true);
    }
  };

  const handleCreateAccount = async () => {
    if (!addName.trim()) {
      setAddError('Account name is required.');
      return;
    }
    const ownershipNum = Math.min(100, Math.max(1, Number(addOwnership) || 100));
    const balCents = dollarsToCents(addBalance);
    setAddSaving(true);
    setAddError(null);
    try {
      await api.createAccount({
        name: addName.trim(),
        type: addType,
        subtype: addSubtype.trim() || 'other',
        current_balance_cents: balCents,
        ownership_pct: ownershipNum,
        property_address:
          addType === 'asset' && addSubtype === 'real_estate' && addAddress.trim()
            ? addAddress.trim()
            : undefined,
        valuation_provider:
          addType === 'asset' && addSubtype === 'real_estate' && addAddress.trim() && rentcastConfigured
            ? 'rentcast'
            : 'manual',
        include_in_net_worth: addIncNW,
        include_in_budget: addIncBudget,
      });
      setShowAdd(false);
      await load(true);
    } catch (e) {
      setAddError(e instanceof Error ? e.message : 'Failed to create account.');
    } finally {
      setAddSaving(false);
    }
  };

  const openEdit = (acc: Account) => {
    setEditAcc(acc);
    setEditCustomName(acc.custom_name ?? acc.name);
    setEditOwnership(String(acc.ownership_pct ?? 100));
    setEditAddress(acc.property_address ?? '');
    setEditLinkedLoanId(acc.linked_liability_account_id ?? '');
    setEditIncNW(acc.include_in_net_worth);
    setEditIncBudget(acc.include_in_budget);
    setEditBalanceInput((acc.current_balance_cents / 100).toFixed(2));
    setEditError(null);
  };

  const handleSaveEdit = async () => {
    if (!editAcc) return;
    const ownershipNum = Math.min(100, Math.max(1, Number(editOwnership) || 100));
    setEditSaving(true);
    setEditError(null);
    try {
      const payload: Record<string, unknown> = {
        custom_name: editCustomName.trim(),
        ownership_pct: ownershipNum,
        property_address: editAddress.trim(),
        include_in_net_worth: editIncNW,
        include_in_budget: editIncBudget,
      };
      if (editAcc.type === 'asset') {
        payload.linked_liability_account_id = editLinkedLoanId || '';
      }
      await api.updateAccount(editAcc.id, payload);

      const newCents = dollarsToCents(editBalanceInput);
      if (newCents !== editAcc.current_balance_cents) {
        await api.updateBalance(editAcc.id, newCents, todayISO());
      }

      setEditAcc(null);
      await load(true);
    } catch (e) {
      setEditError(e instanceof Error ? e.message : 'Failed to update account.');
    } finally {
      setEditSaving(false);
    }
  };

  const handleRefreshValuation = async (acc: Account) => {
    setRefreshingValId(acc.id);
    try {
      const res = await api.refreshAccountValuation(acc.id);
      setEditAcc(res.account);
      setEditBalanceInput((res.account.current_balance_cents / 100).toFixed(2));
      await load(true);
    } catch (e) {
      Alert.alert(
        'Valuation Refresh Failed',
        e instanceof Error ? e.message : 'Unable to refresh property valuation.'
      );
    } finally {
      setRefreshingValId(null);
    }
  };

  const confirmDelete = (acc: Account) => {
    Alert.alert(
      'Delete Account',
      `Delete "${accountDisplayName(acc)}"? This cannot be undone.`,
      [
        { text: 'Cancel', style: 'cancel' },
        {
          text: 'Delete',
          style: 'destructive',
          onPress: () => {
            void (async () => {
              try {
                await api.deleteAccount(acc.id);
                setEditAcc(null);
                await load(true);
              } catch (e) {
                Alert.alert(
                  'Delete Failed',
                  e instanceof Error ? e.message : 'Unable to delete account.'
                );
              }
            })();
          },
        },
      ]
    );
  };

  const refiTargetForAccount = (acc: Account): Account | null => {
    const isMortgageOrLoan =
      acc.type === 'loan' || (acc.subtype ?? '').toLowerCase().includes('mortgage');
    if (isMortgageOrLoan) return acc;
    if (acc.type === 'asset' && acc.linked_liability_account_id) {
      return accountById.get(acc.linked_liability_account_id) ?? null;
    }
    return null;
  };

  const scrollPaddingBottom = Math.max(insets.bottom, spacing.lg) + spacing.lg;
  const sheetPaddingBottom = Math.max(insets.bottom, spacing.lg);

  return (
    <View style={[styles.screen, { backgroundColor: colors.bg }]}>
      <ScrollView
        contentContainerStyle={[styles.scrollContent, { paddingBottom: scrollPaddingBottom }]}
        keyboardDismissMode="on-drag"
        refreshControl={
          <RefreshControl
            refreshing={refreshing}
            onRefresh={() => void load(true)}
            tintColor={colors.primary}
          />
        }
      >
        {/* Header */}
        <View style={styles.headerRow}>
          <Text style={[styles.title, { color: colors.text }]} numberOfLines={1}>
            Accounts
          </Text>
          <Pressable
            onPress={openAdd}
            style={[styles.addBtn, { backgroundColor: colors.primary }]}
          >
            <Plus size={16} color="#FFFFFF" />
            <Text style={styles.addBtnText}>Add</Text>
          </Pressable>
        </View>

        {/* Sync Health Banner */}
        {attentionConnections.length > 0 ? (
          <View
            style={{
              padding: spacing.md,
              borderRadius: radius.md,
              borderWidth: 1,
              borderColor: hasHealthErrors ? colors.danger : colors.warning,
              backgroundColor: hasHealthErrors ? colors.dangerMuted : colors.warningMuted,
              marginBottom: spacing.sm,
              gap: spacing.sm,
            }}
          >
            <View style={{ flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' }}>
              <Text style={{ color: colors.text, fontWeight: '600', fontSize: 12 }}>
                Sync Health ({attentionConnections.length})
              </Text>
              <Pressable onPress={() => router.replace('/(tabs)/connections' as Href)}>
                <Text style={{ color: colors.textMuted, fontSize: 11, fontWeight: '500' }}>
                  Manage
                </Text>
              </Pressable>
            </View>
            {attentionConnections.map((conn) => {
              const status = formatHealthStatus(conn);
              const isBusy = syncingConnId === conn.connection_id;
              return (
                <View
                  key={conn.connection_id}
                  style={{
                    flexDirection: 'row',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    gap: spacing.sm,
                  }}
                >
                  <View style={{ flex: 1 }}>
                    <Text style={{ color: colors.text, fontSize: 12, fontWeight: '600' }} numberOfLines={1}>
                      {conn.institution_name}
                    </Text>
                    <Text
                      style={{
                        color: status.isError ? colors.danger : colors.warning,
                        fontSize: 11,
                        marginTop: 1,
                      }}
                      numberOfLines={1}
                    >
                      {status.text}
                    </Text>
                  </View>
                  {conn.status === 'needs_reauth' ? (
                    <Pressable
                      onPress={() => router.replace('/(tabs)/connections' as Href)}
                      style={{
                        paddingHorizontal: spacing.sm + 2,
                        paddingVertical: 6,
                        borderRadius: radius.sm,
                        borderWidth: 1,
                        borderColor: colors.danger,
                        backgroundColor: colors.surface,
                      }}
                    >
                      <Text style={{ color: colors.danger, fontSize: 11, fontWeight: '600' }}>
                        Reconnect
                      </Text>
                    </Pressable>
                  ) : (
                    <Pressable
                      disabled={isBusy}
                      onPress={() => void handleSyncConnection(conn)}
                      style={{
                        paddingHorizontal: spacing.sm + 2,
                        paddingVertical: 6,
                        borderRadius: radius.sm,
                        borderWidth: 1,
                        borderColor: colors.borderSubtle,
                        backgroundColor: colors.surface,
                        opacity: isBusy ? 0.6 : 1,
                        minWidth: 68,
                        alignItems: 'center',
                      }}
                    >
                      {isBusy ? (
                        <ActivityIndicator size="small" color={colors.primary} />
                      ) : (
                        <Text style={{ color: colors.text, fontSize: 11, fontWeight: '600' }}>
                          Sync Now
                        </Text>
                      )}
                    </Pressable>
                  )}
                </View>
              );
            })}
          </View>
        ) : null}
        <View style={styles.totalsRow}>
          <View style={[styles.totalCard, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
            <Text style={[styles.kpiLabel, { color: colors.textSubtle }]} numberOfLines={1}>
              Assets
            </Text>
            <Text
              style={[styles.totalValue, { color: colors.primary }]}
              numberOfLines={1}
              adjustsFontSizeToFit
              minimumFontScale={0.68}
            >
              {formatMoney(totals.assets, 'USD', { masked: privacyMask })}
            </Text>
          </View>
          <View style={[styles.totalCard, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
            <Text style={[styles.kpiLabel, { color: colors.textSubtle }]} numberOfLines={1}>
              Liabilities
            </Text>
            <Text
              style={[styles.totalValue, { color: colors.danger }]}
              numberOfLines={1}
              adjustsFontSizeToFit
              minimumFontScale={0.68}
            >
              {formatMoney(totals.liabilities, 'USD', { masked: privacyMask })}
            </Text>
          </View>
          <View style={[styles.totalCard, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
            <Text style={[styles.kpiLabel, { color: colors.textSubtle }]} numberOfLines={1}>
              Net Worth
            </Text>
            <Text
              style={[
                styles.totalValue,
                { color: totals.net >= 0 ? colors.text : colors.danger },
              ]}
              numberOfLines={1}
              adjustsFontSizeToFit
              minimumFontScale={0.68}
            >
              {formatMoney(totals.net, 'USD', { masked: privacyMask })}
            </Text>
          </View>
        </View>

        {error ? (
          <View style={[styles.errorCard, { backgroundColor: colors.dangerMuted, borderColor: colors.danger }]}>
            <Text style={[styles.errorText, { color: colors.danger }]}>{error}</Text>
          </View>
        ) : null}

        {loading && accounts.length === 0 ? (
          <View style={styles.loaderWrap}>
            <ActivityIndicator size="large" color={colors.primary} />
          </View>
        ) : null}

        {!loading && accounts.length === 0 ? (
          <View style={[styles.emptyCard, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}>
            <Text style={[styles.emptyTitle, { color: colors.text }]}>No accounts yet</Text>
            <Text style={[styles.emptySub, { color: colors.textMuted }]}>
              Tap Add to create a manual bank, credit, investment, or loan account.
            </Text>
          </View>
        ) : null}

        {/* Grouped Account Lists */}
        {groups.map((grp) => (
          <View
            key={grp.type}
            style={[styles.groupCard, { backgroundColor: colors.surface, borderColor: colors.borderSubtle }]}
          >
            <View style={[styles.groupHeader, { borderBottomColor: colors.borderSubtle }]}>
              <View style={styles.groupHeaderLeft}>
                {typeIcon(grp.type, grp.isLiability ? colors.danger : colors.primary)}
                <Text style={[styles.groupTitle, { color: colors.text }]} numberOfLines={1}>
                  {grp.label}
                </Text>
                <Text style={[styles.groupCount, { color: colors.textSubtle }]}>
                  ({grp.items.length})
                </Text>
              </View>
              <Text
                style={[
                  styles.groupSubtotal,
                  { color: grp.isLiability ? colors.danger : colors.text },
                ]}
                numberOfLines={1}
              >
                {grp.isLiability ? '-' : ''}
                {formatMoney(grp.subtotal, 'USD', { masked: privacyMask })}
              </Text>
            </View>

            {grp.items.map((acc, idx) => {
              const refiTarget = refiTargetForAccount(acc);
              const eff = effectiveCents(acc);
              const displayBal = grp.isLiability ? Math.abs(eff) : eff;
              const ownershipPct = acc.ownership_pct ?? 100;
              const linkedLoan =
                acc.type === 'asset' && acc.linked_liability_account_id
                  ? accountById.get(acc.linked_liability_account_id)
                  : undefined;

              return (
                <View
                  key={acc.id}
                  style={[
                    styles.accountRowWrap,
                    idx < grp.items.length - 1
                      ? { borderBottomWidth: 1, borderBottomColor: colors.borderSubtle }
                      : null,
                  ]}
                >
                  <Pressable onPress={() => openEdit(acc)} style={styles.accountRow}>
                    <View style={styles.flexMin}>
                      <View style={styles.nameLine}>
                        <Text style={[styles.accountName, { color: colors.text }]} numberOfLines={1}>
                          {accountDisplayName(acc)}
                        </Text>
                        {acc.mask ? (
                          <Text style={[styles.maskText, { color: colors.textSubtle }]}>
                            ••••{acc.mask}
                          </Text>
                        ) : null}
                      </View>
                      <Text style={[styles.accountMeta, { color: colors.textSubtle }]} numberOfLines={1}>
                        {acc.institution_name ? `${acc.institution_name} · ` : ''}
                        {acc.subtype || acc.type}
                        {ownershipPct < 100 ? ` · ${ownershipPct}% owned` : ''}
                        {!acc.include_in_net_worth ? ' · Excl. NW' : ''}
                      </Text>
                      {linkedLoan ? (
                        <Text style={[styles.accountMeta, { color: colors.info }]} numberOfLines={1}>
                          Linked: {accountDisplayName(linkedLoan)}
                        </Text>
                      ) : null}
                    </View>
                    <View style={styles.accountRight}>
                      <Text
                        style={[
                          styles.accountBalance,
                          { color: grp.isLiability ? colors.danger : colors.text },
                        ]}
                        numberOfLines={1}
                      >
                        {grp.isLiability ? '-' : ''}
                        {formatMoney(displayBal, acc.currency || 'USD', { masked: privacyMask })}
                      </Text>
                      <ChevronRight size={15} color={colors.textSubtle} />
                    </View>
                  </Pressable>

                  {refiTarget ? (
                    <View style={styles.rowActions}>
                      <Pressable
                        onPress={() => setEvalAccount(refiTarget)}
                        style={[
                          styles.refiBtn,
                          { backgroundColor: colors.accentMuted, borderColor: colors.accent },
                        ]}
                      >
                        <Calculator size={13} color={colors.accent} />
                        <Text style={[styles.refiBtnText, { color: colors.accent }]}>
                          Evaluate Refi
                        </Text>
                      </Pressable>
                    </View>
                  ) : null}
                </View>
              );
            })}
          </View>
        ))}
      </ScrollView>

      {/* Add Account Modal */}
      <Modal
        visible={showAdd}
        transparent
        animationType="slide"
        onRequestClose={() => setShowAdd(false)}
      >
        <KeyboardAvoidingView
          style={styles.flexOne}
          behavior={Platform.OS === 'ios' ? 'padding' : undefined}
        >
          <View style={styles.backdrop}>
            <Pressable style={StyleSheet.absoluteFill} onPress={() => setShowAdd(false)} />
            <View
              style={[
                styles.sheet,
                {
                  backgroundColor: colors.surface,
                  paddingBottom: sheetPaddingBottom,
                },
              ]}
            >
              <View style={styles.sheetHeader}>
                <Text style={[styles.sheetTitle, { color: colors.text }]}>Add Account</Text>
                <Pressable onPress={() => setShowAdd(false)} hitSlop={8}>
                  <X size={20} color={colors.textMuted} />
                </Pressable>
              </View>

              <ScrollView
                keyboardDismissMode="on-drag"
                keyboardShouldPersistTaps="handled"
                contentContainerStyle={styles.sheetBody}
              >
                {addError ? (
                  <Text style={[styles.inlineError, { color: colors.danger }]}>{addError}</Text>
                ) : null}

                <View style={styles.field}>
                  <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>Account Name</Text>
                  <TextInput
                    value={addName}
                    onChangeText={setAddName}
                    placeholder="e.g. Primary Checking"
                    placeholderTextColor={colors.textSubtle}
                    keyboardAppearance={colors.mode}
                    style={[
                      styles.input,
                      {
                        backgroundColor: colors.inputBg,
                        borderColor: colors.border,
                        color: colors.text,
                      },
                    ]}
                  />
                </View>

                <View style={styles.field}>
                  <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>Type</Text>
                  <ScrollView
                    horizontal
                    showsHorizontalScrollIndicator={false}
                    keyboardDismissMode="on-drag"
                    style={{ flexGrow: 0 }}
                    contentContainerStyle={styles.pillRow}
                  >
                    {ACCOUNT_TYPES.map((t) => {
                      const active = addType === t;
                      return (
                        <Pressable
                          key={t}
                          onPress={() => handleSelectAddType(t)}
                          style={[
                            styles.chip,
                            {
                              backgroundColor: active ? colors.primary : colors.surfaceAlt,
                              borderColor: active ? colors.primary : colors.borderSubtle,
                            },
                          ]}
                        >
                          <Text
                            style={[
                              styles.chipText,
                              { color: active ? '#FFFFFF' : colors.textMuted },
                            ]}
                          >
                            {t}
                          </Text>
                        </Pressable>
                      );
                    })}
                  </ScrollView>
                </View>

                <View style={styles.field}>
                  <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>Subtype</Text>
                  <ScrollView
                    horizontal
                    showsHorizontalScrollIndicator={false}
                    keyboardDismissMode="on-drag"
                    style={{ flexGrow: 0 }}
                    contentContainerStyle={styles.pillRow}
                  >
                    {SUBTYPE_OPTIONS[addType].map((st) => {
                      const active = addSubtype === st;
                      return (
                        <Pressable
                          key={st}
                          onPress={() => setAddSubtype(st)}
                          style={[
                            styles.chip,
                            {
                              backgroundColor: active ? colors.accent : colors.surfaceAlt,
                              borderColor: active ? colors.accent : colors.borderSubtle,
                            },
                          ]}
                        >
                          <Text
                            style={[
                              styles.chipText,
                              { color: active ? '#FFFFFF' : colors.textMuted },
                            ]}
                          >
                            {st.replace(/_/g, ' ')}
                          </Text>
                        </Pressable>
                      );
                    })}
                  </ScrollView>
                </View>

                <View style={styles.twoCol}>
                  <View style={[styles.field, styles.flexOne]}>
                    <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>Balance ($)</Text>
                    <TextInput
                      value={addBalance}
                      onChangeText={setAddBalance}
                      keyboardType="decimal-pad"
                      placeholder="0.00"
                      placeholderTextColor={colors.textSubtle}
                      keyboardAppearance={colors.mode}
                      style={[
                        styles.input,
                        tabularNums,
                        {
                          backgroundColor: colors.inputBg,
                          borderColor: colors.border,
                          color: colors.text,
                        },
                      ]}
                    />
                  </View>
                  <View style={[styles.field, { width: 110 }]}>
                    <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>Ownership %</Text>
                    <TextInput
                      value={addOwnership}
                      onChangeText={setAddOwnership}
                      keyboardType="decimal-pad"
                      placeholder="100"
                      placeholderTextColor={colors.textSubtle}
                      keyboardAppearance={colors.mode}
                      style={[
                        styles.input,
                        tabularNums,
                        {
                          backgroundColor: colors.inputBg,
                          borderColor: colors.border,
                          color: colors.text,
                        },
                      ]}
                    />
                  </View>
                </View>

                {addType === 'asset' && addSubtype === 'real_estate' ? (
                  <View style={styles.field}>
                    <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>
                      Property Address (optional)
                    </Text>
                    <TextInput
                      value={addAddress}
                      onChangeText={setAddAddress}
                      placeholder="123 Main St, City, ST 12345"
                      placeholderTextColor={colors.textSubtle}
                      keyboardAppearance={colors.mode}
                      style={[
                        styles.input,
                        {
                          backgroundColor: colors.inputBg,
                          borderColor: colors.border,
                          color: colors.text,
                        },
                      ]}
                    />
                  </View>
                ) : null}

                <View style={styles.switchRow}>
                  <Text style={[styles.switchLabel, { color: colors.text }]}>
                    Include in Net Worth
                  </Text>
                  <Switch
                    value={addIncNW}
                    onValueChange={setAddIncNW}
                    trackColor={{ false: colors.border, true: colors.primary }}
                    ios_backgroundColor={colors.border}
                  />
                </View>

                <View style={styles.switchRow}>
                  <Text style={[styles.switchLabel, { color: colors.text }]}>
                    Include in Budget
                  </Text>
                  <Switch
                    value={addIncBudget}
                    onValueChange={setAddIncBudget}
                    trackColor={{ false: colors.border, true: colors.primary }}
                    ios_backgroundColor={colors.border}
                  />
                </View>

                <Pressable
                  onPress={() => void handleCreateAccount()}
                  disabled={addSaving}
                  style={[
                    styles.primaryBtn,
                    { backgroundColor: colors.primary, opacity: addSaving ? 0.65 : 1 },
                  ]}
                >
                  {addSaving ? (
                    <ActivityIndicator size="small" color="#FFFFFF" />
                  ) : (
                    <Text style={styles.primaryBtnText}>Create Account</Text>
                  )}
                </Pressable>
              </ScrollView>
            </View>
          </View>
        </KeyboardAvoidingView>
      </Modal>

      {/* Edit Account Modal */}
      <Modal
        visible={editAcc !== null}
        transparent
        animationType="slide"
        onRequestClose={() => setEditAcc(null)}
      >
        <KeyboardAvoidingView
          style={styles.flexOne}
          behavior={Platform.OS === 'ios' ? 'padding' : undefined}
        >
          <View style={styles.backdrop}>
            <Pressable style={StyleSheet.absoluteFill} onPress={() => setEditAcc(null)} />
            {editAcc ? (
              <View
                style={[
                  styles.sheet,
                  {
                    backgroundColor: colors.surface,
                    paddingBottom: sheetPaddingBottom,
                  },
                ]}
              >
                <View style={styles.sheetHeader}>
                  <Text style={[styles.sheetTitle, { color: colors.text }]} numberOfLines={1}>
                    Edit Account
                  </Text>
                  <Pressable onPress={() => setEditAcc(null)} hitSlop={8}>
                    <X size={20} color={colors.textMuted} />
                  </Pressable>
                </View>

                <ScrollView
                  keyboardDismissMode="on-drag"
                  keyboardShouldPersistTaps="handled"
                  contentContainerStyle={styles.sheetBody}
                >
                  {editError ? (
                    <Text style={[styles.inlineError, { color: colors.danger }]}>{editError}</Text>
                  ) : null}

                  <View style={styles.field}>
                    <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>Custom Name</Text>
                    <TextInput
                      value={editCustomName}
                      onChangeText={setEditCustomName}
                      placeholder={editAcc.name}
                      placeholderTextColor={colors.textSubtle}
                      keyboardAppearance={colors.mode}
                      style={[
                        styles.input,
                        {
                          backgroundColor: colors.inputBg,
                          borderColor: colors.border,
                          color: colors.text,
                        },
                      ]}
                    />
                  </View>

                  <View style={styles.twoCol}>
                    <View style={[styles.field, styles.flexOne]}>
                      <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>
                        Balance Snapshot ($)
                      </Text>
                      <TextInput
                        value={editBalanceInput}
                        onChangeText={setEditBalanceInput}
                        keyboardType="decimal-pad"
                        placeholderTextColor={colors.textSubtle}
                        keyboardAppearance={colors.mode}
                        style={[
                          styles.input,
                          tabularNums,
                          {
                            backgroundColor: colors.inputBg,
                            borderColor: colors.border,
                            color: colors.text,
                          },
                        ]}
                      />
                    </View>
                    <View style={[styles.field, { width: 110 }]}>
                      <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>
                        Ownership %
                      </Text>
                      <TextInput
                        value={editOwnership}
                        onChangeText={setEditOwnership}
                        keyboardType="decimal-pad"
                        placeholderTextColor={colors.textSubtle}
                        keyboardAppearance={colors.mode}
                        style={[
                          styles.input,
                          tabularNums,
                          {
                            backgroundColor: colors.inputBg,
                            borderColor: colors.border,
                            color: colors.text,
                          },
                        ]}
                      />
                    </View>
                  </View>

                  {editAcc.type === 'asset' && (editAcc.subtype === 'real_estate' || Boolean(editAcc.property_address)) ? (
                    <>
                      <View style={styles.field}>
                        <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>
                          Property Address
                        </Text>
                        <TextInput
                          value={editAddress}
                          onChangeText={setEditAddress}
                          placeholder="123 Main St, City, ST 12345"
                          placeholderTextColor={colors.textSubtle}
                          keyboardAppearance={colors.mode}
                          style={[
                            styles.input,
                            {
                              backgroundColor: colors.inputBg,
                              borderColor: colors.border,
                              color: colors.text,
                            },
                          ]}
                        />
                        {editAddress.trim().length > 0 ? (
                          <Pressable
                            onPress={() => void handleRefreshValuation(editAcc)}
                            disabled={refreshingValId === editAcc.id}
                            style={[
                              styles.secondaryBtn,
                              {
                                borderColor: colors.info,
                                backgroundColor: colors.infoMuted,
                                marginTop: spacing.xs,
                              },
                            ]}
                          >
                            {refreshingValId === editAcc.id ? (
                              <ActivityIndicator size="small" color={colors.info} />
                            ) : (
                              <>
                                <RefreshCw size={14} color={colors.info} />
                                <Text style={[styles.secondaryBtnText, { color: colors.info }]}>
                                  Refresh RentCast Valuation
                                </Text>
                              </>
                            )}
                          </Pressable>
                        ) : null}
                      </View>

                      {loanAccounts.length > 0 ? (
                        <View style={styles.field}>
                          <Text style={[styles.fieldLabel, { color: colors.textMuted }]}>
                            Linked Mortgage / Loan
                          </Text>
                          <ScrollView
                            horizontal
                            showsHorizontalScrollIndicator={false}
                            keyboardDismissMode="on-drag"
                            style={{ flexGrow: 0 }}
                            contentContainerStyle={styles.pillRow}
                          >
                            <Pressable
                              onPress={() => setEditLinkedLoanId('')}
                              style={[
                                styles.chip,
                                {
                                  backgroundColor:
                                    editLinkedLoanId === '' ? colors.accent : colors.surfaceAlt,
                                  borderColor:
                                    editLinkedLoanId === '' ? colors.accent : colors.borderSubtle,
                                },
                              ]}
                            >
                              <Text
                                style={[
                                  styles.chipText,
                                  { color: editLinkedLoanId === '' ? '#FFFFFF' : colors.textMuted },
                                ]}
                              >
                                None
                              </Text>
                            </Pressable>
                            {loanAccounts.map((loan) => {
                              const active = editLinkedLoanId === loan.id;
                              return (
                                <Pressable
                                  key={loan.id}
                                  onPress={() => setEditLinkedLoanId(loan.id)}
                                  style={[
                                    styles.chip,
                                    {
                                      backgroundColor: active ? colors.accent : colors.surfaceAlt,
                                      borderColor: active ? colors.accent : colors.borderSubtle,
                                    },
                                  ]}
                                >
                                  <Text
                                    style={[
                                      styles.chipText,
                                      { color: active ? '#FFFFFF' : colors.textMuted },
                                    ]}
                                    numberOfLines={1}
                                  >
                                    {accountDisplayName(loan)}
                                  </Text>
                                </Pressable>
                              );
                            })}
                          </ScrollView>
                        </View>
                      ) : null}
                    </>
                  ) : null}

                  <View style={styles.switchRow}>
                    <Text style={[styles.switchLabel, { color: colors.text }]}>
                      Include in Net Worth
                    </Text>
                    <Switch
                      value={editIncNW}
                      onValueChange={setEditIncNW}
                      trackColor={{ false: colors.border, true: colors.primary }}
                      ios_backgroundColor={colors.border}
                    />
                  </View>

                  <View style={styles.switchRow}>
                    <Text style={[styles.switchLabel, { color: colors.text }]}>
                      Include in Budget
                    </Text>
                    <Switch
                      value={editIncBudget}
                      onValueChange={setEditIncBudget}
                      trackColor={{ false: colors.border, true: colors.primary }}
                      ios_backgroundColor={colors.border}
                    />
                  </View>

                  {refiTargetForAccount(editAcc) ? (
                    <Pressable
                      onPress={() => {
                        const target = refiTargetForAccount(editAcc);
                        setEditAcc(null);
                        if (target) setEvalAccount(target);
                      }}
                      style={[
                        styles.secondaryBtn,
                        { borderColor: colors.accent, backgroundColor: colors.accentMuted },
                      ]}
                    >
                      <Calculator size={15} color={colors.accent} />
                      <Text style={[styles.secondaryBtnText, { color: colors.accent }]}>
                        Evaluate Refi
                      </Text>
                    </Pressable>
                  ) : null}

                  <Pressable
                    onPress={() => void handleSaveEdit()}
                    disabled={editSaving}
                    style={[
                      styles.primaryBtn,
                      { backgroundColor: colors.primary, opacity: editSaving ? 0.65 : 1 },
                    ]}
                  >
                    {editSaving ? (
                      <ActivityIndicator size="small" color="#FFFFFF" />
                    ) : (
                      <Text style={styles.primaryBtnText}>Save Changes</Text>
                    )}
                  </Pressable>

                  <Pressable
                    onPress={() => confirmDelete(editAcc)}
                    style={[
                      styles.secondaryBtn,
                      { borderColor: colors.danger, backgroundColor: colors.dangerMuted },
                    ]}
                  >
                    <Trash2 size={15} color={colors.danger} />
                    <Text style={[styles.secondaryBtnText, { color: colors.danger }]}>
                      Delete Account
                    </Text>
                  </Pressable>
                </ScrollView>
              </View>
            ) : null}
          </View>
        </KeyboardAvoidingView>
      </Modal>

      <MortgageEvalSheet account={evalAccount} onClose={() => setEvalAccount(null)} />
    </View>
  );
}

const styles = StyleSheet.create({
  flexOne: { flex: 1 },
  flexMin: { flex: 1, minWidth: 0 },
  screen: { flex: 1 },
  scrollContent: {
    paddingHorizontal: spacing.lg,
    paddingTop: spacing.md,
    gap: spacing.md,
  },
  headerRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.md,
  },
  title: { ...typography.title, flex: 1, minWidth: 0 },
  addBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm,
    borderRadius: radius.full,
    flexShrink: 0,
  },
  addBtnText: { ...typography.captionBold, color: '#FFFFFF' },
  totalsRow: {
    flexDirection: 'row',
    gap: spacing.sm,
  },
  totalCard: {
    flex: 1,
    minWidth: 0,
    borderWidth: 1,
    borderRadius: radius.md,
    padding: spacing.sm,
    gap: 2,
  },
  kpiLabel: { ...typography.micro },
  totalValue: { fontSize: 15, fontWeight: '700', ...tabularNums },
  errorCard: {
    borderWidth: 1,
    borderRadius: radius.md,
    padding: spacing.md,
  },
  errorText: { ...typography.caption },
  loaderWrap: { paddingVertical: spacing.xxxl, alignItems: 'center' },
  emptyCard: {
    borderWidth: 1,
    borderRadius: radius.lg,
    padding: spacing.xl,
    alignItems: 'center',
    gap: spacing.xs,
  },
  emptyTitle: { ...typography.heading },
  emptySub: { ...typography.caption, textAlign: 'center' },
  groupCard: {
    borderWidth: 1,
    borderRadius: radius.lg,
    overflow: 'hidden',
  },
  groupHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm,
    borderBottomWidth: 1,
    gap: spacing.sm,
  },
  groupHeaderLeft: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.xs,
    flex: 1,
    minWidth: 0,
  },
  groupTitle: { ...typography.captionBold, flexShrink: 1 },
  groupCount: { ...typography.micro },
  groupSubtotal: { ...typography.captionBold, flexShrink: 0, ...tabularNums },
  accountRowWrap: { paddingHorizontal: spacing.md },
  accountRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingVertical: spacing.md,
    gap: spacing.sm,
  },
  nameLine: { flexDirection: 'row', alignItems: 'center', gap: spacing.xs },
  accountName: { ...typography.bodyMedium, flexShrink: 1 },
  maskText: { ...typography.micro, flexShrink: 0 },
  accountMeta: { ...typography.micro, marginTop: 2 },
  accountRight: { flexDirection: 'row', alignItems: 'center', gap: 4, flexShrink: 0 },
  accountBalance: { ...typography.bodyBold, ...tabularNums },
  rowActions: {
    flexDirection: 'row',
    paddingBottom: spacing.sm,
  },
  refiBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
    borderWidth: 1,
    borderRadius: radius.full,
    paddingHorizontal: spacing.md,
    paddingVertical: 5,
  },
  refiBtnText: { ...typography.micro },
  backdrop: {
    flex: 1,
    justifyContent: 'flex-end',
    backgroundColor: 'rgba(2, 6, 23, 0.72)',
  },
  sheet: {
    borderTopLeftRadius: radius.xl,
    borderTopRightRadius: radius.xl,
    maxHeight: '88%',
  },
  sheetHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: spacing.lg,
    paddingVertical: spacing.md,
  },
  sheetTitle: { ...typography.heading, flex: 1, minWidth: 0 },
  sheetBody: {
    paddingHorizontal: spacing.lg,
    paddingBottom: spacing.lg,
    gap: spacing.md,
  },
  field: { gap: 6 },
  fieldLabel: { ...typography.micro },
  input: {
    height: 42,
    borderWidth: 1,
    borderRadius: radius.sm,
    paddingHorizontal: spacing.md,
    paddingVertical: 0,
    fontSize: 15,
  },
  twoCol: {
    flexDirection: 'row',
    gap: spacing.sm,
  },
  pillRow: { gap: spacing.xs, paddingVertical: 2 },
  chip: {
    borderWidth: 1,
    borderRadius: radius.full,
    paddingHorizontal: spacing.md,
    paddingVertical: 6,
  },
  chipText: { ...typography.micro, textTransform: 'capitalize' },
  switchRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingVertical: 4,
  },
  switchLabel: { ...typography.bodyMedium },
  inlineError: { ...typography.caption },
  primaryBtn: {
    height: 44,
    borderRadius: radius.md,
    alignItems: 'center',
    justifyContent: 'center',
    marginTop: spacing.xs,
  },
  primaryBtnText: { ...typography.bodyBold, color: '#FFFFFF' },
  secondaryBtn: {
    height: 40,
    borderRadius: radius.md,
    borderWidth: 1,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: spacing.xs,
  },
  secondaryBtnText: { ...typography.captionBold },
});
