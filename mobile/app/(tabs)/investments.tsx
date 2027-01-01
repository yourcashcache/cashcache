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
import {
  AlertTriangle,
  ArrowRightLeft,
  Pencil,
  Plus,
  RefreshCw,
  Search,
  ShieldAlert,
  TrendingUp,
  X,
} from 'lucide-react-native';
import {
  ASSET_CLASS_OPTIONS,
  cbSourceLabel,
  defaultHoldingFieldsForAccount,
  dollarsToCents,
  formatCompactDollars,
  formatMoney,
  formatPrice,
  formatShares,
  isCryptoAccount,
  isHoldingsAccount,
  isPreciousMetalsAccount,
  parseOptionalNonNegativeCents,
  todayISO,
} from '@cashcache/core';
import type {
  Account,
  AllocationSlice,
  HoldingFeeItem,
  InvestmentActivityResponse,
  PortfolioBenchmarkResponse,
  PortfolioSummary,
} from '@cashcache/core';
import { useAuth } from '@/context/AuthContext';
import { DualLineChart } from '@/components/DualLineChart';
import { BarChart } from '@/components/BarChart';
import { HoldingDetailModal } from '@/components/HoldingDetailModal';
import { TaxProfileSheet } from '@/components/TaxProfileSheet';
import { radius, spacing, tabularNums, typography } from '@/theme';

type SubTab = 'overview' | 'analytics' | 'holdings' | 'activity';
type AllocMode = 'asset_class' | 'tax_bucket' | 'security_type';
type HoldingIssueFilter = 'all' | 'missing_basis' | 'unclassified';

const SUB_TABS: { id: SubTab; label: string }[] = [
  { id: 'overview', label: 'Overview' },
  { id: 'analytics', label: 'Analytics' },
  { id: 'holdings', label: 'Holdings' },
  { id: 'activity', label: 'Activity' },
];

const BENCH_RANGES = ['1M', '3M', '6M', 'YTD', '1Y'] as const;
type BenchRange = (typeof BENCH_RANGES)[number];

const BENCHMARKS = [
  { symbol: '^GSPC', short: 'S&P 500' },
  { symbol: 'VTI', short: 'VTI' },
  { symbol: 'QQQ', short: 'QQQ' },
  { symbol: 'VT', short: 'VT' },
  { symbol: 'BND', short: 'BND' },
] as const;

const ACTIVITY_RANGES = ['1M', '3M', '6M', 'YTD', '1Y', 'ALL'] as const;
type ActivityRange = (typeof ACTIVITY_RANGES)[number];

const ACTIVITY_SUBTYPES = [
  'all',
  'buy',
  'sell',
  'dividend',
  'interest',
  'fee',
  'tax',
  'transfer',
  'split',
  'other',
] as const;

const LOG_SUBTYPES = [
  'buy',
  'sell',
  'dividend',
  'interest',
  'fee',
  'tax',
  'transfer',
  'split',
  'other',
] as const;

const TARGET_KEYS = [
  { key: 'us_equity', label: 'US Equity' },
  { key: 'intl_equity', label: 'Intl Equity' },
  { key: 'fixed_income', label: 'Fixed Income' },
  { key: 'cash', label: 'Cash' },
  { key: 'crypto', label: 'Crypto' },
  { key: 'alternatives', label: 'Alternatives' },
] as const;

const SEC_TYPES = ['etf', 'equity', 'mutual_fund', 'bond', 'cash', 'crypto', 'commodity', 'other'] as const;

const ALLOC_PALETTE = ['#10B981', '#38BDF8', '#818CF8', '#F59E0B', '#F97316', '#EC4899', '#64748B'];

function assetClassLabel(value: string): string {
  return ASSET_CLASS_OPTIONS.find((o) => o.value === value)?.label ?? value;
}

export default function InvestmentsScreen() {
  const { api, colors, privacyMask } = useAuth();
  const insets = useSafeAreaInsets();

  const [subTab, setSubTab] = useState<SubTab>('overview');
  const [portfolio, setPortfolio] = useState<PortfolioSummary | null>(null);
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [benchmark, setBenchmark] = useState<PortfolioBenchmarkResponse | null>(null);
  const [benchSymbol, setBenchSymbol] = useState('^GSPC');
  const [benchRange, setBenchRange] = useState<BenchRange>('1Y');
  const [benchLoading, setBenchLoading] = useState(false);

  const [allocMode, setAllocMode] = useState<AllocMode>('asset_class');

  // Holdings filters
  const [holdingIssueFilter, setHoldingIssueFilter] = useState<HoldingIssueFilter>('all');
  const [holdingAccountFilter, setHoldingAccountFilter] = useState('');

  // Activity state
  const [activity, setActivity] = useState<InvestmentActivityResponse | null>(null);
  const [activityLoading, setActivityLoading] = useState(false);
  const [actRange, setActRange] = useState<ActivityRange>('6M');
  const [actSubtype, setActSubtype] = useState<string>('all');
  const [actAccountId, setActAccountId] = useState<string>('');

  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [refreshingQuotes, setRefreshingQuotes] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Shared modals
  const [detailTarget, setDetailTarget] = useState<{
    securityId?: string;
    ticker?: string;
    accountId?: string;
  } | null>(null);
  const [taxSheetOpen, setTaxSheetOpen] = useState(false);

  // Edit Targets modal
  const [showTargetsModal, setShowTargetsModal] = useState(false);
  const [targetDraft, setTargetDraft] = useState<Record<string, string>>({
    us_equity: '0',
    intl_equity: '0',
    fixed_income: '0',
    cash: '0',
    crypto: '0',
    alternatives: '0',
  });
  const [targetSaving, setTargetSaving] = useState(false);
  const [targetError, setTargetError] = useState<string | null>(null);

  // Fee Expense Ratio override modal
  const [erItem, setErItem] = useState<HoldingFeeItem | null>(null);
  const [erInput, setErInput] = useState('');
  const [erSaving, setErSaving] = useState(false);
  const [erError, setErError] = useState<string | null>(null);

  // Add Manual Holding modal
  const [showAddHolding, setShowAddHolding] = useState(false);
  const [hAccId, setHAccId] = useState('');
  const [hTicker, setHTicker] = useState('');
  const [hName, setHName] = useState('');
  const [hSecType, setHSecType] = useState('etf');
  const [hAssetClass, setHAssetClass] = useState('us_equity');
  const [hShares, setHShares] = useState('');
  const [hPriceMicros, setHPriceMicros] = useState<number | null>(null);
  const [hPriceDisplay, setHPriceDisplay] = useState('');
  const [hValue, setHValue] = useState('');
  const [hCostBasis, setHCostBasis] = useState('');
  const [hLookupBusy, setHLookupBusy] = useState(false);
  const [hLookupMsg, setHLookupMsg] = useState<string | null>(null);
  const [hSaving, setHSaving] = useState(false);
  const [hError, setHError] = useState<string | null>(null);

  // Log Activity modal
  const [showLogTxn, setShowLogTxn] = useState(false);
  const [tAccId, setTAccId] = useState('');
  const [tDate, setTDate] = useState(todayISO());
  const [tSubtype, setTSubtype] = useState('dividend');
  const [tDesc, setTDesc] = useState('');
  const [tAmount, setTAmount] = useState('');
  const [tSaving, setTSaving] = useState(false);
  const [tError, setTError] = useState<string | null>(null);

  const loadPortfolio = useCallback(
    async (isRefresh = false) => {
      if (isRefresh) {
        api.invalidateApiCache();
        setRefreshing(true);
      } else {
        setLoading(true);
      }
      setError(null);
      try {
        const [portRes, benchRes, accRes] = await Promise.all([
          api.getPortfolio('6M'),
          api.getPortfolioBenchmark({ benchmark: benchSymbol, range: benchRange }).catch(() => null),
          api.listAccounts().catch(() => ({ accounts: [] })),
        ]);
        setPortfolio(portRes);
        setBenchmark(benchRes);
        setAccounts(accRes.accounts);
        const firstInv = accRes.accounts.find((a) => isHoldingsAccount(a));
        if (firstInv) {
          setHAccId((prev) => prev || firstInv.id);
          setTAccId((prev) => prev || firstInv.id);
        }
      } catch (e) {
        setError(e instanceof Error ? e.message : 'Unable to load portfolio.');
      } finally {
        setLoading(false);
        setRefreshing(false);
      }
    },
    [api, benchSymbol, benchRange]
  );

  const loadBenchmarkOnly = useCallback(
    async (nextSymbol: string, nextRange: BenchRange) => {
      setBenchLoading(true);
      try {
        const res = await api.getPortfolioBenchmark({
          benchmark: nextSymbol,
          range: nextRange,
        });
        setBenchmark(res);
      } catch {
        // leave prior data visible
      } finally {
        setBenchLoading(false);
      }
    },
    [api]
  );

  const loadActivity = useCallback(
    async (opts?: { range?: ActivityRange; subtype?: string; accountId?: string }) => {
      const nextRange = opts?.range ?? actRange;
      const nextSubtype = opts?.subtype ?? actSubtype;
      const nextAcc = opts?.accountId ?? actAccountId;
      setActivityLoading(true);
      try {
        const res = await api.getInvestmentActivity({
          range: nextRange,
          subtype: nextSubtype === 'all' ? undefined : nextSubtype,
          account_id: nextAcc || undefined,
          limit: 200,
        });
        setActivity(res);
      } catch {
        // leave existing list if transient error
      } finally {
        setActivityLoading(false);
      }
    },
    [api, actRange, actSubtype, actAccountId]
  );

  useEffect(() => {
    void loadPortfolio(false);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [api]);

  useEffect(() => {
    if (subTab === 'activity') {
      void loadActivity();
    }
  }, [subTab, actRange, actSubtype, actAccountId, loadActivity]);

  const invAccounts = useMemo(
    () => accounts.filter((a) => isHoldingsAccount(a)),
    [accounts]
  );

  const selectedHAccount = useMemo(
    () => accounts.find((a) => a.id === hAccId) ?? null,
    [accounts, hAccId]
  );
  const isSelectedAccountCrypto = isCryptoAccount(selectedHAccount);
  const isSelectedAccountMetals = isPreciousMetalsAccount(selectedHAccount);
  const isSelectedAccountLockedType = isSelectedAccountCrypto || isSelectedAccountMetals;

  const holdingAccounts = useMemo(() => {
    const seen = new Map<string, string>();
    for (const h of portfolio?.holdings ?? []) {
      if (!seen.has(h.account_id)) seen.set(h.account_id, h.account_name);
    }
    return Array.from(seen.entries()).map(([id, name]) => ({ id, name }));
  }, [portfolio]);

  const filteredHoldings = useMemo(() => {
    let list = [...(portfolio?.holdings ?? [])];
    if (holdingAccountFilter) {
      list = list.filter((h) => h.account_id === holdingAccountFilter);
    }
    if (holdingIssueFilter === 'missing_basis') {
      list = list.filter((h) => h.cost_basis_source === 'missing' || !h.cost_basis_source);
    } else if (holdingIssueFilter === 'unclassified') {
      list = list.filter((h) => !h.asset_class || h.asset_class === 'unclassified');
    }
    list.sort((a, b) => b.market_value_cents - a.market_value_cents);
    return list;
  }, [portfolio, holdingAccountFilter, holdingIssueFilter]);

  const activeSlices = useMemo((): AllocationSlice[] => {
    if (!portfolio) return [];
    if (allocMode === 'tax_bucket') return portfolio.allocation_by_tax_bucket ?? [];
    if (allocMode === 'security_type') return portfolio.allocation_by_security_type ?? [];
    return portfolio.allocation_by_asset_class ?? [];
  }, [portfolio, allocMode]);

  const benchChartData = useMemo(() => {
    const s = benchmark?.series ?? [];
    return {
      labels: s.map((p) => p.date),
      series: [
        {
          label: 'Portfolio',
          color: colors.primaryBright,
          values: s.map((p) => p.portfolio_return_pct),
        },
        {
          label:
            BENCHMARKS.find((b) => b.symbol === (benchmark?.benchmark_symbol ?? benchSymbol))
              ?.short ?? benchSymbol,
          color: colors.info,
          dashed: true,
          values: s.map((p) => p.benchmark_return_pct),
        },
      ],
    };
  }, [benchmark, benchSymbol, colors.primaryBright, colors.info]);

  const forecastBarItems = useMemo(() => {
    const months = portfolio?.analytics?.dividend_forecast?.months ?? [];
    return months.map((m) => ({
      label: m.month.slice(5),
      primary: m.projected_cents / 100,
    }));
  }, [portfolio]);

  const handleRefreshQuotes = async () => {
    setRefreshingQuotes(true);
    try {
      const res = await api.refreshMarketQuotes();
      await loadPortfolio(true);
      if (res.skipped_cooldown) {
        Alert.alert('Quotes Up to Date', 'Quotes were refreshed recently. Try again in a minute.');
      } else if (res.refreshed_symbols > 0) {
        Alert.alert(
          'Quotes Refreshed',
          `Refreshed ${res.refreshed_symbols} symbol${res.refreshed_symbols === 1 ? '' : 's'}${
            res.updated_holdings > 0
              ? ` · ${res.updated_holdings} holding${res.updated_holdings === 1 ? '' : 's'} updated`
              : ''
          }.`
        );
      }
    } catch (e) {
      Alert.alert(
        'Refresh Failed',
        e instanceof Error ? e.message : 'Unable to refresh market quotes.'
      );
    } finally {
      setRefreshingQuotes(false);
    }
  };

  const openTargetsModal = () => {
    const existing = portfolio?.allocation_targets ?? {};
    const draft: Record<string, string> = {};
    for (const tk of TARGET_KEYS) {
      draft[tk.key] = String(existing[tk.key] ?? 0);
    }
    setTargetDraft(draft);
    setTargetError(null);
    setShowTargetsModal(true);
  };

  const handleSaveTargets = async () => {
    setTargetSaving(true);
    setTargetError(null);
    const payload: Record<string, number> = {};
    for (const tk of TARGET_KEYS) {
      payload[tk.key] = Math.max(0, Number(targetDraft[tk.key]) || 0);
    }
    try {
      await api.setAllocationTargets(payload);
      setShowTargetsModal(false);
      await loadPortfolio(true);
    } catch (e) {
      setTargetError(e instanceof Error ? e.message : 'Failed to save allocation targets.');
    } finally {
      setTargetSaving(false);
    }
  };

  const openErModal = (item: HoldingFeeItem) => {
    setErItem(item);
    setErInput(item.unknown_er ? '' : String(item.expense_ratio_pct ?? ''));
    setErError(null);
  };

  const handleSaveEr = async (clear = false) => {
    if (!erItem) return;
    let val: number | null = null;
    if (!clear) {
      const parsed = parseFloat(erInput.trim());
      if (!Number.isFinite(parsed) || parsed < 0 || parsed > 10) {
        setErError('Enter an expense ratio between 0 and 10 (e.g. 0.03).');
        return;
      }
      val = parsed;
    }
    setErSaving(true);
    setErError(null);
    try {
      await api.setExpenseRatioOverride({
        security_id: erItem.security_id,
        ticker: erItem.ticker,
        expense_ratio_pct: val,
      });
      setErItem(null);
      await loadPortfolio(true);
    } catch (e) {
      setErError(e instanceof Error ? e.message : 'Failed to save expense ratio.');
    } finally {
      setErSaving(false);
    }
  };

  const handleTickerLookup = async () => {
    const sym = hTicker.trim().toUpperCase();
    if (!sym) {
      setHLookupMsg('Enter a ticker symbol first.');
      return;
    }
    setHLookupBusy(true);
    setHLookupMsg(null);
    try {
      const q = await api.lookupQuote(
        sym,
        isSelectedAccountCrypto ? 'crypto' : isSelectedAccountMetals ? 'commodity' : hSecType
      );
      setHTicker(q.symbol || sym);
      if (q.name) setHName(q.name);
      if (isSelectedAccountCrypto) {
        setHSecType('crypto');
        setHAssetClass('crypto');
      } else if (isSelectedAccountMetals) {
        setHSecType('commodity');
        setHAssetClass('alternatives');
      } else {
        if (q.security_type) setHSecType(q.security_type);
        if (q.asset_class) setHAssetClass(q.asset_class);
      }
      if (q.price_micros > 0) {
        setHPriceMicros(q.price_micros);
        setHPriceDisplay((q.price_micros / 1_000_000).toFixed(2));
        const sh = parseFloat(hShares || '0');
        if (Number.isFinite(sh) && sh > 0) {
          setHValue(((sh * q.price_micros) / 1_000_000).toFixed(2));
        }
      }
      setHLookupMsg(
        `Found ${q.symbol} · ${formatPrice(q.price_micros)} (${q.price_date})`
      );
    } catch (e) {
      setHLookupMsg(e instanceof Error ? e.message : 'Ticker lookup failed.');
    } finally {
      setHLookupBusy(false);
    }
  };

  const handleSharesChange = (txt: string) => {
    setHShares(txt);
    if (hPriceMicros != null && hPriceMicros > 0) {
      const sh = parseFloat(txt || '0');
      if (Number.isFinite(sh) && sh >= 0) {
        setHValue(((sh * hPriceMicros) / 1_000_000).toFixed(2));
      }
    }
  };

  const handlePriceChange = (txt: string) => {
    setHPriceDisplay(txt);
    const p = parseFloat(txt || '0');
    if (Number.isFinite(p) && p >= 0) {
      const micros = Math.round(p * 1_000_000);
      setHPriceMicros(micros);
      const sh = parseFloat(hShares || '0');
      if (Number.isFinite(sh) && sh >= 0) {
        setHValue(((sh * micros) / 1_000_000).toFixed(2));
      }
    } else {
      setHPriceMicros(null);
    }
  };

  const openAddHoldingModal = () => {
    const defaultAcc = invAccounts[0] ?? accounts[0] ?? null;
    const d = defaultHoldingFieldsForAccount(defaultAcc);
    setHAccId(defaultAcc?.id ?? '');
    setHTicker('');
    setHName('');
    setHSecType(d.securityType);
    setHAssetClass(d.assetClass);
    setHShares('');
    setHPriceMicros(null);
    setHPriceDisplay('');
    setHValue('');
    setHCostBasis('');
    setHLookupMsg(null);
    setHError(null);
    setShowAddHolding(true);
  };

  const handleAddHolding = async () => {
    if (!hAccId) {
      setHError('Select an investment account.');
      return;
    }
    if (!hName.trim()) {
      setHError('Security name is required.');
      return;
    }
    const parsedCB = parseOptionalNonNegativeCents(hCostBasis);
    if (!parsedCB.ok) {
      setHError(parsedCB.error);
      return;
    }
    const qtyMicros = Math.round((parseFloat(hShares || '0') || 0) * 1_000_000);
    setHSaving(true);
    setHError(null);
    try {
      await api.createHolding({
        account_id: hAccId,
        ticker: hTicker.trim().toUpperCase() || null,
        security_name: hName.trim(),
        security_type: isSelectedAccountCrypto ? 'crypto' : isSelectedAccountMetals ? 'commodity' : hSecType,
        asset_class: isSelectedAccountCrypto ? 'crypto' : isSelectedAccountMetals ? 'alternatives' : hAssetClass,
        quantity_micros: qtyMicros,
        price_micros: hPriceMicros ?? 0,
        market_value_cents: dollarsToCents(hValue),
        cost_basis_cents: parsedCB.cents,
      });
      setShowAddHolding(false);
      await loadPortfolio(true);
    } catch (e) {
      setHError(e instanceof Error ? e.message : 'Failed to create holding.');
    } finally {
      setHSaving(false);
    }
  };

  const openLogTxnModal = () => {
    setTAccId(invAccounts[0]?.id ?? accounts[0]?.id ?? '');
    setTDate(todayISO());
    setTSubtype('dividend');
    setTDesc('');
    setTAmount('');
    setTError(null);
    setShowLogTxn(true);
  };

  const handleLogActivity = async () => {
    if (!tAccId) {
      setTError('Select an account.');
      return;
    }
    if (!/^\d{4}-\d{2}-\d{2}$/.test(tDate.trim())) {
      setTError('Date must be YYYY-MM-DD.');
      return;
    }
    const cents = dollarsToCents(tAmount);
    if (cents === 0) {
      setTError('Enter a non-zero amount.');
      return;
    }
    setTSaving(true);
    setTError(null);
    try {
      await api.createInvestmentTxn({
        account_id: tAccId,
        date: tDate.trim(),
        subtype: tSubtype,
        description: tDesc.trim(),
        amount_cents: cents,
      });
      setShowLogTxn(false);
      await Promise.all([loadPortfolio(true), loadActivity()]);
    } catch (e) {
      setTError(e instanceof Error ? e.message : 'Failed to log activity.');
    } finally {
      setTSaving(false);
    }
  };

  const subtypeBadgeColor = (st: string): { bg: string; fg: string } => {
    switch (st) {
      case 'dividend':
      case 'interest':
        return { bg: colors.primaryMuted, fg: colors.primaryBright };
      case 'buy':
        return { bg: colors.infoMuted, fg: colors.info };
      case 'sell':
        return { bg: colors.accentMuted, fg: colors.accent };
      case 'fee':
      case 'tax':
        return { bg: colors.dangerMuted, fg: colors.danger };
      default:
        return { bg: colors.surfaceAlt, fg: colors.textMuted };
    }
  };

  const analytics = portfolio?.analytics;
  const gainPositive = (portfolio?.total_unrealized_gain_cents ?? 0) >= 0;
  const targetSum = useMemo(
    () =>
      TARGET_KEYS.reduce(
        (acc, tk) => acc + (Math.max(0, Number(targetDraft[tk.key]) || 0)),
        0
      ),
    [targetDraft]
  );

  return (
    <View style={[styles.container, { backgroundColor: colors.bg }]}>
      {/* Sub-Tab Bar */}
      <View
        style={[
          styles.tabBar,
          { backgroundColor: colors.surface, borderBottomColor: colors.border },
        ]}
      >
        <View
          style={[
            styles.segmented,
            { backgroundColor: colors.inputBg, borderColor: colors.border },
          ]}
        >
          {SUB_TABS.map((t) => {
            const active = subTab === t.id;
            return (
              <Pressable
                key={t.id}
                onPress={() => setSubTab(t.id)}
                style={[styles.segBtn, active && { backgroundColor: colors.primary }]}
              >
                <Text
                  style={[
                    styles.segText,
                    { color: active ? '#FFFFFF' : colors.textMuted },
                  ]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.8}
                >
                  {t.label}
                </Text>
              </Pressable>
            );
          })}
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
            onRefresh={() => {
              void loadPortfolio(true);
              if (subTab === 'activity') void loadActivity();
            }}
            tintColor={colors.primaryBright}
          />
        }
      >
        {loading && !portfolio ? (
          <View style={styles.center}>
            <ActivityIndicator size="large" color={colors.primaryBright} />
          </View>
        ) : error && !portfolio ? (
          <View
            style={[
              styles.card,
              { backgroundColor: colors.dangerMuted, borderColor: colors.danger },
            ]}
          >
            <Text style={[styles.caption, { color: colors.danger }]}>{error}</Text>
          </View>
        ) : portfolio ? (
          <>
            {/* ============ OVERVIEW TAB ============ */}
            {subTab === 'overview' ? (
              <>
                {/* KPI Strip */}
                <View
                  style={[
                    styles.card,
                    { backgroundColor: colors.surface, borderColor: colors.border },
                  ]}
                >
                  <View style={styles.headerRow}>
                    <View style={styles.titleWrap}>
                      <TrendingUp size={18} color={colors.primaryBright} />
                      <Text
                        style={[styles.sectionTitle, { color: colors.text }]}
                        numberOfLines={1}
                      >
                        Portfolio
                      </Text>
                    </View>
                    <Pressable
                      onPress={() => void handleRefreshQuotes()}
                      disabled={refreshingQuotes}
                      style={({ pressed }) => [
                        styles.compactBtn,
                        {
                          backgroundColor: colors.surfaceAlt,
                          borderColor: colors.border,
                          opacity: refreshingQuotes || pressed ? 0.65 : 1,
                        },
                      ]}
                    >
                      <RefreshCw size={12} color={colors.primaryBright} />
                      <Text style={[styles.compactBtnText, { color: colors.text }]}>
                        {refreshingQuotes ? '…' : 'Refresh'}
                      </Text>
                    </Pressable>
                  </View>

                  <View style={styles.kpiGrid}>
                    <View style={[styles.kpiBox, { backgroundColor: colors.surfaceAlt }]}>
                      <Text style={[styles.micro, { color: colors.textSubtle }]}>
                        Holdings Value
                      </Text>
                      <Text
                        style={[styles.kpiVal, { color: colors.text }]}
                        numberOfLines={1}
                        adjustsFontSizeToFit
                        minimumFontScale={0.68}
                      >
                        {formatMoney(portfolio.total_holdings_value_cents, 'USD', {
                          masked: privacyMask,
                        })}
                      </Text>
                      {portfolio.portfolio_xirr_pct != null ? (
                        <Text style={[styles.micro, { color: colors.primaryBright }]}>
                          XIRR {portfolio.portfolio_xirr_pct.toFixed(1)}%
                        </Text>
                      ) : null}
                    </View>

                    <View style={[styles.kpiBox, { backgroundColor: colors.surfaceAlt }]}>
                      <View style={styles.kpiLabelRow}>
                        <Text style={[styles.micro, { color: colors.textSubtle }]}>
                          Cost Basis
                        </Text>
                        {analytics ? (
                          <View
                            style={[
                              styles.coveragePill,
                              {
                                backgroundColor:
                                  analytics.cost_basis_coverage_pct >= 90
                                    ? colors.primaryMuted
                                    : colors.warningMuted,
                              },
                            ]}
                          >
                            <Text
                              style={[
                                styles.coverageText,
                                {
                                  color:
                                    analytics.cost_basis_coverage_pct >= 90
                                      ? colors.primaryBright
                                      : colors.warning,
                                },
                              ]}
                            >
                              {Math.round(analytics.cost_basis_coverage_pct)}%
                            </Text>
                          </View>
                        ) : null}
                      </View>
                      <Text
                        style={[styles.kpiVal, { color: colors.text }]}
                        numberOfLines={1}
                        adjustsFontSizeToFit
                        minimumFontScale={0.68}
                      >
                        {formatMoney(portfolio.total_cost_basis_cents, 'USD', {
                          masked: privacyMask,
                        })}
                      </Text>
                    </View>

                    <View style={[styles.kpiBox, { backgroundColor: colors.surfaceAlt }]}>
                      <Text style={[styles.micro, { color: colors.textSubtle }]}>
                        Unrealized G/L
                      </Text>
                      <Text
                        style={[
                          styles.kpiVal,
                          { color: gainPositive ? colors.primaryBright : colors.danger },
                        ]}
                        numberOfLines={1}
                        adjustsFontSizeToFit
                        minimumFontScale={0.68}
                      >
                        {formatMoney(portfolio.total_unrealized_gain_cents, 'USD', {
                          masked: privacyMask,
                        })}
                      </Text>
                    </View>

                    <View style={[styles.kpiBox, { backgroundColor: colors.surfaceAlt }]}>
                      <Text style={[styles.micro, { color: colors.textSubtle }]}>
                        12M Dividends
                      </Text>
                      <Text
                        style={[styles.kpiVal, { color: colors.info }]}
                        numberOfLines={1}
                        adjustsFontSizeToFit
                        minimumFontScale={0.68}
                      >
                        {formatMoney(analytics?.trailing_12m_dividends_cents ?? 0, 'USD', {
                          masked: privacyMask,
                        })}
                      </Text>
                    </View>
                  </View>
                </View>

                {/* Benchmark Card */}
                <View
                  style={[
                    styles.card,
                    { backgroundColor: colors.surface, borderColor: colors.border },
                  ]}
                >
                  <View style={styles.headerRow}>
                    <Text
                      style={[styles.sectionTitle, { color: colors.text, flex: 1, minWidth: 0 }]}
                      numberOfLines={1}
                    >
                      vs. Benchmark
                    </Text>
                    {benchLoading ? (
                      <ActivityIndicator size="small" color={colors.primaryBright} />
                    ) : null}
                  </View>

                  <ScrollView
                    horizontal
                    style={styles.pillScroll}
                    showsHorizontalScrollIndicator={false}
                    contentContainerStyle={styles.pillRow}
                  >
                    {BENCHMARKS.map((b) => {
                      const active = b.symbol === benchSymbol;
                      return (
                        <Pressable
                          key={b.symbol}
                          onPress={() => {
                            setBenchSymbol(b.symbol);
                            void loadBenchmarkOnly(b.symbol, benchRange);
                          }}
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
                            {b.short}
                          </Text>
                        </Pressable>
                      );
                    })}
                  </ScrollView>

                  <View style={styles.rangeRow}>
                    {BENCH_RANGES.map((r) => {
                      const active = r === benchRange;
                      return (
                        <Pressable
                          key={r}
                          onPress={() => {
                            setBenchRange(r);
                            void loadBenchmarkOnly(benchSymbol, r);
                          }}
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
                          >
                            {r}
                          </Text>
                        </Pressable>
                      );
                    })}
                  </View>

                  {benchmark?.has_data ? (
                    <>
                      <DualLineChart
                        series={benchChartData.series}
                        labels={benchChartData.labels}
                        colors={colors}
                        height={190}
                        zeroLine
                        formatY={(v) => `${v >= 0 ? '+' : ''}${v.toFixed(1)}%`}
                      />
                      <View style={[styles.kpiGrid, { marginTop: spacing.md }]}>
                        <View style={[styles.kpiBox, { backgroundColor: colors.surfaceAlt }]}>
                          <Text style={[styles.micro, { color: colors.textSubtle }]}>
                            Portfolio
                          </Text>
                          <Text
                            style={[
                              styles.kpiVal,
                              {
                                color:
                                  benchmark.portfolio_return_pct >= 0
                                    ? colors.primaryBright
                                    : colors.danger,
                              },
                            ]}
                            numberOfLines={1}
                            adjustsFontSizeToFit
                            minimumFontScale={0.68}
                          >
                            {benchmark.portfolio_return_pct >= 0 ? '+' : ''}
                            {benchmark.portfolio_return_pct.toFixed(1)}%
                          </Text>
                        </View>
                        <View style={[styles.kpiBox, { backgroundColor: colors.surfaceAlt }]}>
                          <Text style={[styles.micro, { color: colors.textSubtle }]}>
                            {BENCHMARKS.find((b) => b.symbol === benchmark.benchmark_symbol)
                              ?.short ?? benchmark.benchmark_symbol}
                          </Text>
                          <Text
                            style={[styles.kpiVal, { color: colors.info }]}
                            numberOfLines={1}
                            adjustsFontSizeToFit
                            minimumFontScale={0.68}
                          >
                            {benchmark.benchmark_return_pct >= 0 ? '+' : ''}
                            {benchmark.benchmark_return_pct.toFixed(1)}%
                          </Text>
                        </View>
                        <View style={[styles.kpiBox, { backgroundColor: colors.surfaceAlt }]}>
                          <Text style={[styles.micro, { color: colors.textSubtle }]}>Alpha</Text>
                          <Text
                            style={[
                              styles.kpiVal,
                              {
                                color:
                                  benchmark.alpha_pct >= 0
                                    ? colors.primaryBright
                                    : colors.danger,
                              },
                            ]}
                            numberOfLines={1}
                            adjustsFontSizeToFit
                            minimumFontScale={0.68}
                          >
                            {benchmark.alpha_pct >= 0 ? '+' : ''}
                            {benchmark.alpha_pct.toFixed(1)}%
                          </Text>
                        </View>
                        <View style={[styles.kpiBox, { backgroundColor: colors.surfaceAlt }]}>
                          <Text style={[styles.micro, { color: colors.textSubtle }]}>
                            Max DD / Vol
                          </Text>
                          <Text
                            style={[styles.kpiValSmall, { color: colors.text }]}
                            numberOfLines={1}
                            adjustsFontSizeToFit
                            minimumFontScale={0.68}
                          >
                            {benchmark.portfolio_max_drawdown_pct.toFixed(1)}% ·{' '}
                            {benchmark.portfolio_volatility_pct.toFixed(1)}%
                          </Text>
                        </View>
                      </View>

                      {benchmark.holdings_performance?.length > 0 ? (
                        <View style={{ marginTop: spacing.md }}>
                          <Text
                            style={[
                              styles.captionBold,
                              { color: colors.textMuted, marginBottom: spacing.xs },
                            ]}
                          >
                            Top Holding Movers
                          </Text>
                          {benchmark.holdings_performance.slice(0, 6).map((m, idx) => (
                            <Pressable
                              key={`${m.ticker}-${idx}`}
                              onPress={() => setDetailTarget({ ticker: m.ticker })}
                              style={[
                                styles.row,
                                idx > 0 && {
                                  borderTopWidth: 1,
                                  borderTopColor: colors.borderSubtle,
                                },
                              ]}
                            >
                              <View style={styles.flex1}>
                                <Text
                                  style={[styles.bodyMed, { color: colors.text }]}
                                  numberOfLines={1}
                                >
                                  {m.ticker}
                                </Text>
                                <Text
                                  style={[styles.caption, { color: colors.textSubtle }]}
                                  numberOfLines={1}
                                >
                                  {m.security_name} · {m.weight_pct.toFixed(1)}% wt
                                </Text>
                              </View>
                              <Text
                                style={[
                                  styles.amountText,
                                  {
                                    color:
                                      m.period_return_pct >= 0
                                        ? colors.primaryBright
                                        : colors.danger,
                                  },
                                ]}
                                numberOfLines={1}
                              >
                                {m.period_return_pct >= 0 ? '+' : ''}
                                {m.period_return_pct.toFixed(1)}%
                              </Text>
                            </Pressable>
                          ))}
                        </View>
                      ) : null}
                    </>
                  ) : (
                    <Text style={[styles.caption, { color: colors.textSubtle }]}>
                      {benchmark?.warning ?? 'Benchmark data unavailable for this selection.'}
                    </Text>
                  )}
                </View>

                {/* Allocation Breakdown */}
                <View
                  style={[
                    styles.card,
                    { backgroundColor: colors.surface, borderColor: colors.border },
                  ]}
                >
                  <Text
                    style={[styles.sectionTitle, { color: colors.text, marginBottom: spacing.sm }]}
                    numberOfLines={1}
                  >
                    Allocation Breakdown
                  </Text>
                  <View
                    style={[
                      styles.segmented,
                      {
                        backgroundColor: colors.inputBg,
                        borderColor: colors.border,
                        marginBottom: spacing.md,
                      },
                    ]}
                  >
                    {(
                      [
                        { id: 'asset_class', label: 'Asset Class' },
                        { id: 'tax_bucket', label: 'Tax Bucket' },
                        { id: 'security_type', label: 'Type' },
                      ] as const
                    ).map((m) => {
                      const active = allocMode === m.id;
                      return (
                        <Pressable
                          key={m.id}
                          onPress={() => setAllocMode(m.id)}
                          style={[styles.segBtn, active && { backgroundColor: colors.primary }]}
                        >
                          <Text
                            style={[
                              styles.segText,
                              { color: active ? '#FFFFFF' : colors.textMuted },
                            ]}
                            numberOfLines={1}
                          >
                            {m.label}
                          </Text>
                        </Pressable>
                      );
                    })}
                  </View>

                  {activeSlices.length === 0 ? (
                    <Text style={[styles.caption, { color: colors.textSubtle }]}>
                      No allocation data yet.
                    </Text>
                  ) : (
                    activeSlices.map((sl, idx) => (
                      <View key={sl.key} style={styles.allocItem}>
                        <View style={styles.allocTop}>
                          <Text
                            style={[styles.captionBold, { color: colors.text, flex: 1, minWidth: 0 }]}
                            numberOfLines={1}
                          >
                            {sl.label}
                          </Text>
                          <Text style={[styles.caption, { color: colors.textMuted, ...tabularNums }]}>
                            {formatMoney(sl.value_cents, 'USD', { masked: privacyMask })} ·{' '}
                            {sl.pct.toFixed(1)}%
                          </Text>
                        </View>
                        <View style={[styles.track, { backgroundColor: colors.surfaceAlt }]}>
                          <View
                            style={[
                              styles.fill,
                              {
                                width: `${Math.max(1, Math.min(100, sl.pct))}%`,
                                backgroundColor: ALLOC_PALETTE[idx % ALLOC_PALETTE.length],
                              },
                            ]}
                          />
                        </View>
                      </View>
                    ))
                  )}
                </View>

                {/* Target Allocation & Rebalancing */}
                <View
                  style={[
                    styles.card,
                    { backgroundColor: colors.surface, borderColor: colors.border },
                  ]}
                >
                  <View style={styles.headerRow}>
                    <View style={styles.titleWrap}>
                      <ArrowRightLeft size={16} color={colors.accent} />
                      <Text
                        style={[styles.sectionTitle, { color: colors.text }]}
                        numberOfLines={1}
                      >
                        Targets & Rebalance
                      </Text>
                    </View>
                    <Pressable
                      onPress={openTargetsModal}
                      style={[
                        styles.compactBtn,
                        { backgroundColor: colors.surfaceAlt, borderColor: colors.border },
                      ]}
                    >
                      <Pencil size={12} color={colors.primaryBright} />
                      <Text style={[styles.compactBtnText, { color: colors.text }]}>Edit</Text>
                    </Pressable>
                  </View>

                  {analytics?.tax_aware_rebalance?.has_targets ? (
                    <>
                      <View style={styles.rebalStatsRow}>
                        <View style={[styles.kpiBox, { backgroundColor: colors.surfaceAlt }]}>
                          <Text style={[styles.micro, { color: colors.textSubtle }]}>
                            Total Drift
                          </Text>
                          <Text
                            style={[styles.kpiVal, { color: colors.warning }]}
                            numberOfLines={1}
                            adjustsFontSizeToFit
                            minimumFontScale={0.68}
                          >
                            {formatMoney(
                              analytics.tax_aware_rebalance.total_drift_cents,
                              'USD',
                              { masked: privacyMask }
                            )}
                          </Text>
                        </View>
                        <View style={[styles.kpiBox, { backgroundColor: colors.surfaceAlt }]}>
                          <Text style={[styles.micro, { color: colors.textSubtle }]}>
                            Tax-Adv. Covered
                          </Text>
                          <Text
                            style={[styles.kpiVal, { color: colors.primaryBright }]}
                            numberOfLines={1}
                            adjustsFontSizeToFit
                            minimumFontScale={0.68}
                          >
                            {analytics.tax_aware_rebalance.tax_advantaged_covered_pct.toFixed(0)}%
                          </Text>
                        </View>
                      </View>
                      {analytics.tax_aware_rebalance.steps.map((step, idx) => (
                        <View
                          key={`${step.priority}-${step.asset_class}-${idx}`}
                          style={[
                            styles.row,
                            idx > 0 && { borderTopWidth: 1, borderTopColor: colors.borderSubtle },
                          ]}
                        >
                          <View style={styles.flex1}>
                            <View style={styles.badgeRow}>
                              <View
                                style={[
                                  styles.miniBadge,
                                  {
                                    backgroundColor:
                                      step.action === 'trim'
                                        ? colors.dangerMuted
                                        : colors.primaryMuted,
                                  },
                                ]}
                              >
                                <Text
                                  style={[
                                    styles.micro,
                                    {
                                      color:
                                        step.action === 'trim'
                                          ? colors.danger
                                          : colors.primaryBright,
                                      textTransform: 'uppercase',
                                    },
                                  ]}
                                >
                                  {step.action}
                                </Text>
                              </View>
                              <Text
                                style={[styles.bodyMed, { color: colors.text, flexShrink: 1 }]}
                                numberOfLines={1}
                              >
                                {step.asset_class_label}
                              </Text>
                              <Text style={[styles.micro, { color: colors.textSubtle }]}>
                                {step.bucket}
                              </Text>
                            </View>
                            <Text
                              style={[styles.caption, { color: colors.textMuted, marginTop: 3 }]}
                            >
                              {step.rationale}
                            </Text>
                          </View>
                          <Text
                            style={[styles.amountText, { color: colors.text }]}
                            numberOfLines={1}
                          >
                            {formatMoney(step.amount_cents, 'USD', { masked: privacyMask })}
                          </Text>
                        </View>
                      ))}
                    </>
                  ) : (
                    <Text style={[styles.caption, { color: colors.textSubtle }]}>
                      No target allocation set yet. Tap Edit to define your target weights and
                      generate a tax-aware rebalancing plan.
                    </Text>
                  )}
                </View>
              </>
            ) : null}

            {/* ============ ANALYTICS TAB ============ */}
            {subTab === 'analytics' ? (
              <>
                {/* Tax Profile Summary */}
                <View
                  style={[
                    styles.card,
                    { backgroundColor: colors.surface, borderColor: colors.border },
                  ]}
                >
                  <View style={styles.headerRow}>
                    <Text
                      style={[styles.sectionTitle, { color: colors.text, flex: 1, minWidth: 0 }]}
                      numberOfLines={1}
                    >
                      Tax Profile
                    </Text>
                    <Pressable
                      onPress={() => setTaxSheetOpen(true)}
                      style={[
                        styles.compactBtn,
                        { backgroundColor: colors.primary, borderColor: colors.primary },
                      ]}
                    >
                      <Pencil size={12} color="#FFFFFF" />
                      <Text style={[styles.compactBtnText, { color: '#FFFFFF' }]}>Edit</Text>
                    </Pressable>
                  </View>
                  {analytics?.tax_profile ? (
                    <View style={styles.kpiGrid}>
                      <View style={[styles.kpiBox, { backgroundColor: colors.surfaceAlt }]}>
                        <Text style={[styles.micro, { color: colors.textSubtle }]}>
                          State / Filing
                        </Text>
                        <Text
                          style={[styles.kpiVal, { color: colors.text }]}
                          numberOfLines={1}
                          adjustsFontSizeToFit
                          minimumFontScale={0.68}
                        >
                          {analytics.tax_profile.state_code || '—'} ·{' '}
                          {analytics.tax_profile.filing_status.toUpperCase()}
                        </Text>
                      </View>
                      <View style={[styles.kpiBox, { backgroundColor: colors.surfaceAlt }]}>
                        <Text style={[styles.micro, { color: colors.textSubtle }]}>
                          Federal / State
                        </Text>
                        <Text
                          style={[styles.kpiVal, { color: colors.text }]}
                          numberOfLines={1}
                          adjustsFontSizeToFit
                          minimumFontScale={0.68}
                        >
                          {analytics.tax_profile.federal_marginal_pct.toFixed(1)}% /{' '}
                          {analytics.tax_profile.effective_state_rate_pct.toFixed(1)}%
                        </Text>
                      </View>
                      <View style={[styles.kpiBox, { backgroundColor: colors.surfaceAlt }]}>
                        <Text style={[styles.micro, { color: colors.textSubtle }]}>LTCG Rate</Text>
                        <Text
                          style={[styles.kpiVal, { color: colors.info }]}
                          numberOfLines={1}
                          adjustsFontSizeToFit
                          minimumFontScale={0.68}
                        >
                          {analytics.tax_profile.long_term_cap_gains_pct.toFixed(1)}%
                        </Text>
                      </View>
                      <View style={[styles.kpiBox, { backgroundColor: colors.surfaceAlt }]}>
                        <Text style={[styles.micro, { color: colors.textSubtle }]}>
                          Combined Ord.
                        </Text>
                        <Text
                          style={[styles.kpiVal, { color: colors.warning }]}
                          numberOfLines={1}
                          adjustsFontSizeToFit
                          minimumFontScale={0.68}
                        >
                          {analytics.tax_profile.combined_ordinary_pct.toFixed(1)}%
                        </Text>
                      </View>
                    </View>
                  ) : (
                    <Text style={[styles.caption, { color: colors.textSubtle }]}>
                      Configure your state & tax bracket for accurate after-tax insights.
                    </Text>
                  )}
                </View>

                {/* Concentration & Cash Drag */}
                {analytics?.concentration ? (
                  <View
                    style={[
                      styles.card,
                      { backgroundColor: colors.surface, borderColor: colors.border },
                    ]}
                  >
                    <Text
                      style={[styles.sectionTitle, { color: colors.text, marginBottom: spacing.md }]}
                      numberOfLines={1}
                    >
                      Concentration & Cash Drag
                    </Text>
                    <View style={styles.kpiGrid}>
                      <View style={[styles.kpiBox, { backgroundColor: colors.surfaceAlt }]}>
                        <Text style={[styles.micro, { color: colors.textSubtle }]} numberOfLines={1}>
                          Top ({analytics.concentration.top_holding_label || '—'})
                        </Text>
                        <Text
                          style={[styles.kpiVal, { color: colors.text }]}
                          numberOfLines={1}
                          adjustsFontSizeToFit
                          minimumFontScale={0.68}
                        >
                          {analytics.concentration.top_holding_pct.toFixed(1)}%
                        </Text>
                      </View>
                      <View style={[styles.kpiBox, { backgroundColor: colors.surfaceAlt }]}>
                        <Text style={[styles.micro, { color: colors.textSubtle }]}>Top 3 / 5</Text>
                        <Text
                          style={[styles.kpiVal, { color: colors.text }]}
                          numberOfLines={1}
                          adjustsFontSizeToFit
                          minimumFontScale={0.68}
                        >
                          {analytics.concentration.top3_weight_pct.toFixed(0)}% /{' '}
                          {analytics.concentration.top5_weight_pct.toFixed(0)}%
                        </Text>
                      </View>
                      <View style={[styles.kpiBox, { backgroundColor: colors.surfaceAlt }]}>
                        <Text style={[styles.micro, { color: colors.textSubtle }]}>
                          Single Stocks
                        </Text>
                        <Text
                          style={[styles.kpiVal, { color: colors.text }]}
                          numberOfLines={1}
                          adjustsFontSizeToFit
                          minimumFontScale={0.68}
                        >
                          {analytics.concentration.single_stock_weight_pct.toFixed(1)}%
                        </Text>
                      </View>
                      <View style={[styles.kpiBox, { backgroundColor: colors.surfaceAlt }]}>
                        <Text style={[styles.micro, { color: colors.textSubtle }]}>Cash Drag</Text>
                        <Text
                          style={[styles.kpiVal, { color: colors.warning }]}
                          numberOfLines={1}
                          adjustsFontSizeToFit
                          minimumFontScale={0.68}
                        >
                          {analytics.concentration.cash_drag_pct.toFixed(1)}%
                        </Text>
                      </View>
                    </View>
                    {analytics.concentration.alerts?.map((al, idx) => (
                      <View
                        key={idx}
                        style={[
                          styles.inlineAlert,
                          { backgroundColor: colors.warningMuted, marginTop: spacing.sm },
                        ]}
                      >
                        <AlertTriangle size={14} color={colors.warning} />
                        <Text style={[styles.caption, { color: colors.text, flex: 1 }]}>
                          {al}
                        </Text>
                      </View>
                    ))}
                  </View>
                ) : null}

                {/* Tax Location & Cash Sweep Insights */}
                {(analytics?.tax_location_insights?.length ?? 0) > 0 ? (
                  <View
                    style={[
                      styles.card,
                      { backgroundColor: colors.surface, borderColor: colors.border },
                    ]}
                  >
                    <Text
                      style={[styles.sectionTitle, { color: colors.text, marginBottom: spacing.sm }]}
                      numberOfLines={1}
                    >
                      Tax Location & Cash Sweep
                    </Text>
                    {analytics!.tax_location_insights.map((ins, idx) => {
                      const cmp = ins.comparison;
                      return (
                        <View
                          key={`${ins.title}-${idx}`}
                          style={[
                            styles.insightBlock,
                            idx > 0 && { borderTopWidth: 1, borderTopColor: colors.borderSubtle },
                          ]}
                        >
                          <Text style={[styles.bodyMed, { color: colors.text }]}>{ins.title}</Text>
                          <Text
                            style={[
                              styles.caption,
                              { color: colors.textMuted, marginTop: 2 },
                            ]}
                          >
                            {ins.detail}
                          </Text>
                          {cmp ? (
                            <View
                              style={[
                                styles.cmpBox,
                                {
                                  backgroundColor: colors.surfaceAlt,
                                  borderColor: colors.border,
                                },
                              ]}
                            >
                              <View style={styles.cmpRow}>
                                <View style={styles.flex1}>
                                  <Text style={[styles.micro, { color: colors.textSubtle }]} numberOfLines={1}>
                                    Current: {cmp.current_label}
                                  </Text>
                                  <Text
                                    style={[styles.captionBold, { color: colors.text, ...tabularNums }]}
                                    numberOfLines={1}
                                  >
                                    {cmp.current_yield_pct.toFixed(2)}% · Net{' '}
                                    {formatMoney(cmp.current_net_annual_cents, 'USD', {
                                      masked: privacyMask,
                                    })}
                                  </Text>
                                </View>
                                <View style={styles.flex1}>
                                  <Text style={[styles.micro, { color: colors.primaryBright }]} numberOfLines={1}>
                                    Rec: {cmp.recommended_label}
                                  </Text>
                                  <Text
                                    style={[
                                      styles.captionBold,
                                      { color: colors.primaryBright, ...tabularNums },
                                    ]}
                                    numberOfLines={1}
                                  >
                                    {cmp.recommended_yield_pct.toFixed(2)}% · Net{' '}
                                    {formatMoney(cmp.recommended_net_annual_cents, 'USD', {
                                      masked: privacyMask,
                                    })}
                                  </Text>
                                </View>
                              </View>
                              <Text
                                style={[
                                  styles.micro,
                                  { color: colors.primaryBright, marginTop: spacing.xs },
                                ]}
                              >
                                Est. tax savings:{' '}
                                {formatMoney(cmp.annual_tax_savings_cents, 'USD', {
                                  masked: privacyMask,
                                })}
                                /yr · Extra net:{' '}
                                {formatMoney(cmp.annual_extra_net_cents, 'USD', {
                                  masked: privacyMask,
                                })}
                                /yr
                              </Text>
                            </View>
                          ) : null}
                        </View>
                      );
                    })}
                  </View>
                ) : null}

                {/* Tax-Loss Harvesting Candidates & Charitable Lots */}
                <View
                  style={[
                    styles.card,
                    { backgroundColor: colors.surface, borderColor: colors.border },
                  ]}
                >
                  <Text
                    style={[styles.sectionTitle, { color: colors.text, marginBottom: spacing.sm }]}
                    numberOfLines={1}
                  >
                    Tax-Loss Harvesting ({analytics?.tax_loss_candidates?.length ?? 0})
                  </Text>
                  {analytics?.tax_harvesting ? (
                    <View style={[styles.rebalStatsRow, { marginBottom: spacing.sm }]}>
                      <View style={[styles.kpiBox, { backgroundColor: colors.surfaceAlt }]}>
                        <Text style={[styles.micro, { color: colors.textSubtle }]}>
                          Harvestable Loss
                        </Text>
                        <Text
                          style={[styles.kpiVal, { color: colors.danger }]}
                          numberOfLines={1}
                          adjustsFontSizeToFit
                          minimumFontScale={0.68}
                        >
                          {formatMoney(
                            analytics.tax_harvesting.total_harvestable_loss_cents,
                            'USD',
                            { masked: privacyMask }
                          )}
                        </Text>
                      </View>
                      <View style={[styles.kpiBox, { backgroundColor: colors.surfaceAlt }]}>
                        <Text style={[styles.micro, { color: colors.textSubtle }]}>
                          Est. Tax Savings
                        </Text>
                        <Text
                          style={[styles.kpiVal, { color: colors.primaryBright }]}
                          numberOfLines={1}
                          adjustsFontSizeToFit
                          minimumFontScale={0.68}
                        >
                          {formatMoney(
                            analytics.tax_harvesting.estimated_total_tax_savings_cents,
                            'USD',
                            { masked: privacyMask }
                          )}
                        </Text>
                      </View>
                    </View>
                  ) : null}

                  {(analytics?.tax_loss_candidates?.length ?? 0) === 0 ? (
                    <Text style={[styles.caption, { color: colors.textSubtle }]}>
                      No tax-loss harvesting candidates found.
                    </Text>
                  ) : (
                    analytics!.tax_loss_candidates.map((c, idx) => (
                      <Pressable
                        key={`${c.account_id}-${c.security_id}-${idx}`}
                        onPress={() =>
                          setDetailTarget({
                            securityId: c.security_id,
                            ticker: c.ticker,
                            accountId: c.account_id,
                          })
                        }
                        style={[
                          styles.insightBlock,
                          idx > 0 && { borderTopWidth: 1, borderTopColor: colors.borderSubtle },
                        ]}
                      >
                        <View style={styles.rowTopBetween}>
                          <Text
                            style={[styles.bodyMed, { color: colors.text, flex: 1, minWidth: 0 }]}
                            numberOfLines={1}
                          >
                            {c.ticker || c.security_name} · {c.account_name}
                          </Text>
                          <Text style={[styles.amountText, { color: colors.danger }]}>
                            {formatMoney(c.unrealized_loss_cents, 'USD', { masked: privacyMask })}
                          </Text>
                        </View>
                        <View style={styles.badgeRow}>
                          <View style={[styles.miniBadge, { backgroundColor: colors.primaryMuted }]}>
                            <Text style={[styles.micro, { color: colors.primaryBright }]}>
                              Save{' '}
                              {formatMoney(c.est_tax_savings_cents, 'USD', {
                                masked: privacyMask,
                              })}
                            </Text>
                          </View>
                          {c.wash_sale_risk ? (
                            <View style={[styles.miniBadge, { backgroundColor: colors.dangerMuted }]}>
                              <ShieldAlert size={10} color={colors.danger} />
                              <Text style={[styles.micro, { color: colors.danger }]}>
                                Wash Sale
                              </Text>
                            </View>
                          ) : null}
                          {c.wash_sale_in_ira ? (
                            <View style={[styles.miniBadge, { backgroundColor: colors.warningMuted }]}>
                              <Text style={[styles.micro, { color: colors.warning }]}>
                                IRA Risk
                              </Text>
                            </View>
                          ) : null}
                          {c.wash_sale_clear_date ? (
                            <Text style={[styles.micro, { color: colors.textSubtle }]}>
                              Clear {c.wash_sale_clear_date}
                            </Text>
                          ) : null}
                        </View>
                        {c.replacement_tickers && c.replacement_tickers.length > 0 ? (
                          <Text style={[styles.caption, { color: colors.info, marginTop: 3 }]}>
                            Alts: {c.replacement_tickers.join(', ')}
                          </Text>
                        ) : null}
                      </Pressable>
                    ))
                  )}

                  {(analytics?.tax_harvesting?.charitable_candidates?.length ?? 0) > 0 ? (
                    <View style={{ marginTop: spacing.md }}>
                      <Text
                        style={[
                          styles.captionBold,
                          { color: colors.textMuted, marginBottom: spacing.xs },
                        ]}
                      >
                        Charitable Donation Lots
                      </Text>
                      {analytics!.tax_harvesting!.charitable_candidates.map((lot, idx) => (
                        <View
                          key={`${lot.account_id}-${lot.security_id}-${idx}`}
                          style={[
                            styles.row,
                            idx > 0 && { borderTopWidth: 1, borderTopColor: colors.borderSubtle },
                          ]}
                        >
                          <View style={styles.flex1}>
                            <Text style={[styles.bodyMed, { color: colors.text }]} numberOfLines={1}>
                              {lot.ticker || lot.security_name}
                            </Text>
                            <Text style={[styles.caption, { color: colors.textSubtle }]}>
                              {lot.account_name} · +{lot.gain_pct.toFixed(0)}% gain
                            </Text>
                          </View>
                          <View style={styles.alignEnd}>
                            <Text style={[styles.amountText, { color: colors.primaryBright }]}>
                              {formatMoney(lot.market_value_cents, 'USD', { masked: privacyMask })}
                            </Text>
                            <Text style={[styles.micro, { color: colors.info }]}>
                              Avoids{' '}
                              {formatMoney(lot.cap_gains_tax_avoided_cents, 'USD', {
                                masked: privacyMask,
                              })}
                            </Text>
                          </View>
                        </View>
                      ))}
                    </View>
                  ) : null}
                </View>

                {/* YTD Tax Summary */}
                {analytics?.ytd_tax ? (
                  <View
                    style={[
                      styles.card,
                      { backgroundColor: colors.surface, borderColor: colors.border },
                    ]}
                  >
                    <Text
                      style={[styles.sectionTitle, { color: colors.text, marginBottom: spacing.md }]}
                      numberOfLines={1}
                    >
                      {analytics.ytd_tax.tax_year} YTD Tax Estimate
                    </Text>
                    <View style={styles.kpiGrid}>
                      <View style={[styles.kpiBox, { backgroundColor: colors.surfaceAlt }]}>
                        <Text style={[styles.micro, { color: colors.textSubtle }]}>
                          Qual. / Ord. Div
                        </Text>
                        <Text
                          style={[styles.kpiValSmall, { color: colors.text }]}
                          numberOfLines={1}
                          adjustsFontSizeToFit
                          minimumFontScale={0.68}
                        >
                          {formatCompactDollars(
                            analytics.ytd_tax.taxable_qualified_div_cents / 100,
                            { masked: privacyMask }
                          )}{' '}
                          /{' '}
                          {formatCompactDollars(
                            analytics.ytd_tax.taxable_ordinary_div_cents / 100,
                            { masked: privacyMask }
                          )}
                        </Text>
                      </View>
                      <View style={[styles.kpiBox, { backgroundColor: colors.surfaceAlt }]}>
                        <Text style={[styles.micro, { color: colors.textSubtle }]}>
                          Taxable Interest
                        </Text>
                        <Text
                          style={[styles.kpiVal, { color: colors.text }]}
                          numberOfLines={1}
                          adjustsFontSizeToFit
                          minimumFontScale={0.68}
                        >
                          {formatMoney(analytics.ytd_tax.taxable_interest_cents, 'USD', {
                            masked: privacyMask,
                          })}
                        </Text>
                      </View>
                      <View style={[styles.kpiBox, { backgroundColor: colors.surfaceAlt }]}>
                        <Text style={[styles.micro, { color: colors.textSubtle }]}>
                          Est. Fed / State
                        </Text>
                        <Text
                          style={[styles.kpiValSmall, { color: colors.text }]}
                          numberOfLines={1}
                          adjustsFontSizeToFit
                          minimumFontScale={0.68}
                        >
                          {formatCompactDollars(
                            analytics.ytd_tax.estimated_federal_tax_cents / 100,
                            { masked: privacyMask }
                          )}{' '}
                          /{' '}
                          {formatCompactDollars(
                            analytics.ytd_tax.estimated_state_tax_cents / 100,
                            { masked: privacyMask }
                          )}
                        </Text>
                      </View>
                      <View style={[styles.kpiBox, { backgroundColor: colors.surfaceAlt }]}>
                        <Text style={[styles.micro, { color: colors.textSubtle }]}>
                          Est. Total Tax
                        </Text>
                        <Text
                          style={[styles.kpiVal, { color: colors.warning }]}
                          numberOfLines={1}
                          adjustsFontSizeToFit
                          minimumFontScale={0.68}
                        >
                          {formatMoney(analytics.ytd_tax.estimated_total_tax_cents, 'USD', {
                            masked: privacyMask,
                          })}
                        </Text>
                      </View>
                    </View>
                    {analytics.ytd_tax.note ? (
                      <Text style={[styles.caption, { color: colors.textSubtle, marginTop: spacing.sm }]}>
                        {analytics.ytd_tax.note}
                      </Text>
                    ) : null}
                  </View>
                ) : null}

                {/* Fee Drag Analysis */}
                {analytics?.fee_analysis ? (
                  <View
                    style={[
                      styles.card,
                      { backgroundColor: colors.surface, borderColor: colors.border },
                    ]}
                  >
                    <Text
                      style={[styles.sectionTitle, { color: colors.text, marginBottom: spacing.md }]}
                      numberOfLines={1}
                    >
                      Fee Drag Analysis
                    </Text>
                    <View style={[styles.summaryRow3, { marginBottom: spacing.md }]}>
                      <View style={styles.flex1}>
                        <Text style={[styles.micro, { color: colors.textSubtle }]}>
                          Weighted ER
                        </Text>
                        <Text
                          style={[styles.kpiVal, { color: colors.text }]}
                          numberOfLines={1}
                          adjustsFontSizeToFit
                          minimumFontScale={0.68}
                        >
                          {analytics.fee_analysis.weighted_expense_ratio_pct.toFixed(2)}%
                        </Text>
                      </View>
                      <View style={styles.flex1}>
                        <Text style={[styles.micro, { color: colors.textSubtle }]}>Annual Fee</Text>
                        <Text
                          style={[styles.kpiVal, { color: colors.warning }]}
                          numberOfLines={1}
                          adjustsFontSizeToFit
                          minimumFontScale={0.68}
                        >
                          {formatMoney(analytics.fee_analysis.total_annual_fee_cents, 'USD', {
                            masked: privacyMask,
                          })}
                        </Text>
                      </View>
                      <View style={styles.flex1}>
                        <Text style={[styles.micro, { color: colors.textSubtle }]}>10Y Drag</Text>
                        <Text
                          style={[styles.kpiVal, { color: colors.danger }]}
                          numberOfLines={1}
                          adjustsFontSizeToFit
                          minimumFontScale={0.68}
                        >
                          {formatCompactDollars(
                            analytics.fee_analysis.ten_year_fee_drag_cents / 100,
                            { masked: privacyMask }
                          )}
                        </Text>
                      </View>
                    </View>
                    {analytics.fee_analysis.holdings.slice(0, 15).map((fi, idx) => (
                      <Pressable
                        key={`${fi.security_id}-${idx}`}
                        onPress={() => openErModal(fi)}
                        style={[
                          styles.row,
                          idx > 0 && { borderTopWidth: 1, borderTopColor: colors.borderSubtle },
                        ]}
                      >
                        <View style={styles.flex1}>
                          <Text style={[styles.bodyMed, { color: colors.text }]} numberOfLines={1}>
                            {fi.ticker || fi.security_name}
                          </Text>
                          <Text style={[styles.caption, { color: colors.textSubtle }]} numberOfLines={1}>
                            {fi.unknown_er
                              ? 'Unknown ER — tap to set'
                              : `${fi.expense_ratio_pct.toFixed(2)}% ER (${fi.source})`}
                          </Text>
                        </View>
                        <View style={styles.alignEnd}>
                          <Text
                            style={[
                              styles.amountText,
                              { color: fi.high_fee_flag ? colors.danger : colors.text },
                            ]}
                            numberOfLines={1}
                          >
                            {formatMoney(fi.annual_fee_cents, 'USD', { masked: privacyMask })}/yr
                          </Text>
                          {fi.high_fee_flag ? (
                            <Text style={[styles.micro, { color: colors.danger }]}>High fee</Text>
                          ) : null}
                        </View>
                      </Pressable>
                    ))}
                  </View>
                ) : null}
              </>
            ) : null}

            {/* ============ HOLDINGS TAB ============ */}
            {subTab === 'holdings' ? (
              <View
                style={[
                  styles.card,
                  { backgroundColor: colors.surface, borderColor: colors.border },
                ]}
              >
                <View style={styles.headerRow}>
                  <Text
                    style={[styles.sectionTitle, { color: colors.text, flex: 1, minWidth: 0 }]}
                    numberOfLines={1}
                  >
                    Holdings ({filteredHoldings.length})
                  </Text>
                  <Pressable
                    onPress={openAddHoldingModal}
                    style={[
                      styles.compactBtn,
                      { backgroundColor: colors.primary, borderColor: colors.primary },
                    ]}
                  >
                    <Plus size={12} color="#FFFFFF" />
                    <Text style={[styles.compactBtnText, { color: '#FFFFFF' }]}>Add</Text>
                  </Pressable>
                </View>

                {/* Issue Filter Chips */}
                <ScrollView
                  horizontal
                  style={styles.pillScroll}
                  showsHorizontalScrollIndicator={false}
                  contentContainerStyle={styles.pillRow}
                >
                  {(
                    [
                      { id: 'all', label: 'All' },
                      { id: 'missing_basis', label: 'Missing Basis' },
                      { id: 'unclassified', label: 'Unclassified' },
                    ] as const
                  ).map((f) => {
                    const active = holdingIssueFilter === f.id;
                    return (
                      <Pressable
                        key={f.id}
                        onPress={() => setHoldingIssueFilter(f.id)}
                        style={[
                          styles.pill,
                          {
                            backgroundColor: active ? colors.primary : colors.inputBg,
                            borderColor: active ? colors.primary : colors.border,
                          },
                        ]}
                      >
                        <Text
                          style={[
                            styles.pillText,
                            { color: active ? '#FFFFFF' : colors.textMuted },
                          ]}
                        >
                          {f.label}
                        </Text>
                      </Pressable>
                    );
                  })}
                </ScrollView>

                {/* Account Filter Pills */}
                {holdingAccounts.length > 1 ? (
                  <ScrollView
                    horizontal
                    style={styles.pillScroll}
                    showsHorizontalScrollIndicator={false}
                    contentContainerStyle={styles.pillRow}
                  >
                    <Pressable
                      onPress={() => setHoldingAccountFilter('')}
                      style={[
                        styles.pill,
                        {
                          backgroundColor: !holdingAccountFilter
                            ? colors.accentMuted
                            : colors.inputBg,
                          borderColor: !holdingAccountFilter ? colors.accent : colors.border,
                        },
                      ]}
                    >
                      <Text
                        style={[
                          styles.pillText,
                          {
                            color: !holdingAccountFilter ? colors.accent : colors.textMuted,
                          },
                        ]}
                      >
                        All Accounts
                      </Text>
                    </Pressable>
                    {holdingAccounts.map((acc) => {
                      const active = holdingAccountFilter === acc.id;
                      return (
                        <Pressable
                          key={acc.id}
                          onPress={() => setHoldingAccountFilter(active ? '' : acc.id)}
                          style={[
                            styles.pill,
                            {
                              backgroundColor: active ? colors.accentMuted : colors.inputBg,
                              borderColor: active ? colors.accent : colors.border,
                            },
                          ]}
                        >
                          <Text
                            style={[
                              styles.pillText,
                              { color: active ? colors.accent : colors.textMuted },
                            ]}
                            numberOfLines={1}
                          >
                            {acc.name}
                          </Text>
                        </Pressable>
                      );
                    })}
                  </ScrollView>
                ) : null}

                {filteredHoldings.length === 0 ? (
                  <Text style={[styles.caption, { color: colors.textSubtle, marginTop: spacing.sm }]}>
                    No holdings match these filters.
                  </Text>
                ) : (
                  filteredHoldings.map((h, idx) => (
                    <Pressable
                      key={h.id}
                      onPress={() =>
                        setDetailTarget({
                          securityId: h.security_id,
                          ticker: h.ticker,
                          accountId: h.account_id,
                        })
                      }
                      style={[
                        styles.row,
                        idx > 0 && { borderTopWidth: 1, borderTopColor: colors.borderSubtle },
                      ]}
                    >
                      <View style={styles.flex1}>
                        <Text style={[styles.bodyMed, { color: colors.text }]} numberOfLines={1}>
                          {h.ticker || h.security_name}
                        </Text>
                        <Text style={[styles.caption, { color: colors.textSubtle }]} numberOfLines={1}>
                          {formatShares(h.quantity_micros, h.security_type)}{' '}
                          {h.security_type === 'crypto' ? 'units' : h.security_type === 'commodity' ? 'oz' : 'sh'} ·{' '}
                          {formatPrice(h.price_micros, { masked: privacyMask })} ·{' '}
                          {assetClassLabel(h.asset_class)}
                        </Text>
                        <Text style={[styles.micro, { color: colors.textSubtle }]} numberOfLines={1}>
                          {h.account_name}
                        </Text>
                      </View>
                      <View style={styles.alignEnd}>
                        <Text style={[styles.amountText, { color: colors.text }]} numberOfLines={1}>
                          {formatMoney(h.market_value_cents, 'USD', { masked: privacyMask })}
                        </Text>
                        <View
                          style={[
                            styles.miniBadge,
                            {
                              marginTop: 3,
                              backgroundColor:
                                h.cost_basis_source === 'missing' || !h.cost_basis_source
                                  ? colors.warningMuted
                                  : colors.surfaceAlt,
                            },
                          ]}
                        >
                          <Text
                            style={[
                              styles.micro,
                              {
                                color:
                                  h.cost_basis_source === 'missing' || !h.cost_basis_source
                                    ? colors.warning
                                    : colors.textMuted,
                              },
                            ]}
                          >
                            CB: {cbSourceLabel(h.cost_basis_source)}
                          </Text>
                        </View>
                      </View>
                    </Pressable>
                  ))
                )}
              </View>
            ) : null}

            {/* ============ ACTIVITY TAB ============ */}
            {subTab === 'activity' ? (
              <>
                {/* Forward 12M Dividend Forecast */}
                <View
                  style={[
                    styles.card,
                    { backgroundColor: colors.surface, borderColor: colors.border },
                  ]}
                >
                  <View style={styles.headerRow}>
                    <Text
                      style={[styles.sectionTitle, { color: colors.text, flex: 1, minWidth: 0 }]}
                      numberOfLines={1}
                    >
                      12M Dividend Forecast
                    </Text>
                    <Text style={[styles.captionBold, { color: colors.primaryBright, ...tabularNums }]}>
                      {formatMoney(
                        analytics?.dividend_forecast?.projected_annual_cents ?? 0,
                        'USD',
                        { masked: privacyMask }
                      )}
                    </Text>
                  </View>
                  <BarChart
                    items={forecastBarItems}
                    primaryLabel="Projected"
                    primaryColor={colors.primary}
                    colors={colors}
                    height={165}
                    formatValue={(v) => formatCompactDollars(v, { masked: privacyMask })}
                    emptyText="No dividend forecast data yet."
                  />
                </View>

                {/* Trailing 12M Dividends by Holding */}
                {(analytics?.dividends_by_holding?.length ?? 0) > 0 ? (
                  <View
                    style={[
                      styles.card,
                      { backgroundColor: colors.surface, borderColor: colors.border },
                    ]}
                  >
                    <Text
                      style={[styles.sectionTitle, { color: colors.text, marginBottom: spacing.sm }]}
                      numberOfLines={1}
                    >
                      Trailing 12M Dividends by Holding
                    </Text>
                    {analytics!.dividends_by_holding.slice(0, 12).map((dh, idx) => (
                      <Pressable
                        key={`${dh.key}-${idx}`}
                        onPress={() =>
                          dh.ticker ? setDetailTarget({ ticker: dh.ticker }) : undefined
                        }
                        style={[
                          styles.row,
                          idx > 0 && { borderTopWidth: 1, borderTopColor: colors.borderSubtle },
                        ]}
                      >
                        <View style={styles.flex1}>
                          <Text style={[styles.bodyMed, { color: colors.text }]} numberOfLines={1}>
                            {dh.ticker || dh.security_name}
                          </Text>
                          <Text style={[styles.caption, { color: colors.textSubtle }]} numberOfLines={1}>
                            Yield {dh.trailing_yield_pct.toFixed(2)}% · YoC{' '}
                            {dh.yield_on_cost_pct.toFixed(2)}% · {dh.payment_count} pmts
                          </Text>
                        </View>
                        <Text
                          style={[styles.amountText, { color: colors.primaryBright }]}
                          numberOfLines={1}
                        >
                          {formatMoney(dh.trailing_12m_cents, 'USD', { masked: privacyMask })}
                        </Text>
                      </Pressable>
                    ))}
                  </View>
                ) : null}

                {/* Investment Activity Feed */}
                <View
                  style={[
                    styles.card,
                    { backgroundColor: colors.surface, borderColor: colors.border },
                  ]}
                >
                  <View style={styles.headerRow}>
                    <Text
                      style={[styles.sectionTitle, { color: colors.text, flex: 1, minWidth: 0 }]}
                      numberOfLines={1}
                    >
                      Activity ({activity?.transactions.length ?? 0})
                    </Text>
                    <Pressable
                      onPress={openLogTxnModal}
                      style={[
                        styles.compactBtn,
                        { backgroundColor: colors.primary, borderColor: colors.primary },
                      ]}
                    >
                      <Plus size={12} color="#FFFFFF" />
                      <Text style={[styles.compactBtnText, { color: '#FFFFFF' }]}>Log</Text>
                    </Pressable>
                  </View>

                  <View style={styles.rangeRow}>
                    {ACTIVITY_RANGES.map((r) => {
                      const active = actRange === r;
                      return (
                        <Pressable
                          key={r}
                          onPress={() => setActRange(r)}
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
                          >
                            {r}
                          </Text>
                        </Pressable>
                      );
                    })}
                  </View>

                  <ScrollView
                    horizontal
                    style={styles.pillScroll}
                    showsHorizontalScrollIndicator={false}
                    contentContainerStyle={styles.pillRow}
                  >
                    {ACTIVITY_SUBTYPES.map((st) => {
                      const active = actSubtype === st;
                      return (
                        <Pressable
                          key={st}
                          onPress={() => setActSubtype(st)}
                          style={[
                            styles.pill,
                            {
                              backgroundColor: active ? colors.infoMuted : colors.inputBg,
                              borderColor: active ? colors.info : colors.border,
                            },
                          ]}
                        >
                          <Text
                            style={[
                              styles.pillText,
                              {
                                color: active ? colors.info : colors.textMuted,
                                textTransform: 'capitalize',
                              },
                            ]}
                          >
                            {st.replace('_', ' ')}
                          </Text>
                        </Pressable>
                      );
                    })}
                  </ScrollView>

                  {invAccounts.length > 1 ? (
                    <ScrollView
                      horizontal
                      style={styles.pillScroll}
                      showsHorizontalScrollIndicator={false}
                      contentContainerStyle={styles.pillRow}
                    >
                      <Pressable
                        onPress={() => setActAccountId('')}
                        style={[
                          styles.pill,
                          {
                            backgroundColor: !actAccountId ? colors.accentMuted : colors.inputBg,
                            borderColor: !actAccountId ? colors.accent : colors.border,
                          },
                        ]}
                      >
                        <Text
                          style={[
                            styles.pillText,
                            { color: !actAccountId ? colors.accent : colors.textMuted },
                          ]}
                        >
                          All Accounts
                        </Text>
                      </Pressable>
                      {invAccounts.map((acc) => {
                        const active = actAccountId === acc.id;
                        return (
                          <Pressable
                            key={acc.id}
                            onPress={() => setActAccountId(active ? '' : acc.id)}
                            style={[
                              styles.pill,
                              {
                                backgroundColor: active ? colors.accentMuted : colors.inputBg,
                                borderColor: active ? colors.accent : colors.border,
                              },
                            ]}
                          >
                            <Text
                              style={[
                                styles.pillText,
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
                  ) : null}

                  {activityLoading && !activity ? (
                    <View style={styles.inlineLoader}>
                      <ActivityIndicator size="small" color={colors.primaryBright} />
                    </View>
                  ) : (activity?.transactions.length ?? 0) === 0 ? (
                    <Text style={[styles.caption, { color: colors.textSubtle, marginTop: spacing.sm }]}>
                      No investment activity for this filter.
                    </Text>
                  ) : (
                    activity!.transactions.map((tx, idx) => {
                      const bc = subtypeBadgeColor(tx.subtype);
                      const clickable = Boolean(tx.security_id || tx.ticker);
                      return (
                        <Pressable
                          key={tx.id}
                          disabled={!clickable}
                          onPress={() =>
                            clickable
                              ? setDetailTarget({
                                  securityId: tx.security_id ?? undefined,
                                  ticker: tx.ticker ?? undefined,
                                  accountId: tx.account_id,
                                })
                              : undefined
                          }
                          style={[
                            styles.row,
                            idx > 0 && { borderTopWidth: 1, borderTopColor: colors.borderSubtle },
                          ]}
                        >
                          <View style={styles.flex1}>
                            <View style={styles.badgeRow}>
                              <View style={[styles.miniBadge, { backgroundColor: bc.bg }]}>
                                <Text
                                  style={[
                                    styles.micro,
                                    { color: bc.fg, textTransform: 'uppercase' },
                                  ]}
                                >
                                  {tx.subtype}
                                </Text>
                              </View>
                              <Text
                                style={[styles.bodyMed, { color: colors.text, flexShrink: 1 }]}
                                numberOfLines={1}
                              >
                                {tx.ticker
                                  ? `${tx.ticker}${tx.security_name ? ` · ${tx.security_name}` : ''}`
                                  : tx.description || tx.account_name}
                              </Text>
                            </View>
                            <Text style={[styles.caption, { color: colors.textSubtle, marginTop: 2 }]} numberOfLines={1}>
                              {tx.date} · {tx.account_name}
                              {tx.quantity_micros
                                ? ` · ${formatShares(tx.quantity_micros)} @ ${formatPrice(tx.price_micros, { masked: privacyMask })}`
                                : ''}
                            </Text>
                            {tx.fees_cents > 0 ? (
                              <Text style={[styles.micro, { color: colors.danger }]}>
                                Fee: {formatMoney(tx.fees_cents, tx.currency, { masked: privacyMask })}
                              </Text>
                            ) : null}
                            {tx.description && tx.ticker ? (
                              <Text style={[styles.caption, { color: colors.textMuted }]} numberOfLines={1}>
                                {tx.description}
                              </Text>
                            ) : null}
                          </View>
                          <Text
                            style={[
                              styles.amountText,
                              {
                                color:
                                  tx.subtype === 'dividend' || tx.subtype === 'interest'
                                    ? colors.primaryBright
                                    : colors.text,
                              },
                            ]}
                            numberOfLines={1}
                          >
                            {formatMoney(tx.amount_cents, tx.currency, { masked: privacyMask })}
                          </Text>
                        </Pressable>
                      );
                    })
                  )}
                </View>
              </>
            ) : null}
          </>
        ) : null}
      </ScrollView>

      {/* Holding Detail Modal */}
      <HoldingDetailModal
        target={detailTarget}
        onClose={() => setDetailTarget(null)}
        onUpdated={() => void loadPortfolio(true)}
      />

      {/* Tax Profile Sheet */}
      <TaxProfileSheet
        visible={taxSheetOpen}
        onClose={() => setTaxSheetOpen(false)}
        onSaved={() => void loadPortfolio(true)}
      />

      {/* Edit Allocation Targets Modal */}
      <Modal
        visible={showTargetsModal}
        transparent
        animationType="slide"
        onRequestClose={() => setShowTargetsModal(false)}
      >
        <KeyboardAvoidingView
          behavior={Platform.OS === 'ios' ? 'padding' : undefined}
          style={[styles.sheetBackdrop, { backgroundColor: colors.overlay }]}
        >
          <Pressable style={StyleSheet.absoluteFill} onPress={() => setShowTargetsModal(false)} />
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
              <Text style={[styles.sectionTitle, { color: colors.text, flex: 1, minWidth: 0 }]} numberOfLines={1}>
                Target Allocation (%)
              </Text>
              <Pressable onPress={() => setShowTargetsModal(false)} hitSlop={8}>
                <X size={20} color={colors.textMuted} />
              </Pressable>
            </View>
            <ScrollView
              style={styles.sheetScroll}
              keyboardDismissMode="on-drag"
              keyboardShouldPersistTaps="handled"
            >
              {TARGET_KEYS.map((tk) => (
                <View key={tk.key} style={styles.targetRow}>
                  <Text style={[styles.bodyMed, { color: colors.text, flex: 1 }]}>
                    {tk.label}
                  </Text>
                  <TextInput
                    style={[
                      styles.targetInput,
                      {
                        backgroundColor: colors.inputBg,
                        borderColor: colors.border,
                        color: colors.text,
                      },
                    ]}
                    keyboardType="decimal-pad"
                    keyboardAppearance={colors.mode}
                    value={targetDraft[tk.key] ?? '0'}
                    onChangeText={(v) => setTargetDraft((prev) => ({ ...prev, [tk.key]: v }))}
                  />
                </View>
              ))}
              <Text
                style={[
                  styles.captionBold,
                  {
                    color: Math.abs(targetSum - 100) < 0.1 ? colors.primaryBright : colors.warning,
                    marginTop: spacing.xs,
                  },
                ]}
              >
                Total: {targetSum.toFixed(1)}%
              </Text>
              {targetError ? (
                <Text style={[styles.caption, { color: colors.danger, marginTop: spacing.sm }]}>
                  {targetError}
                </Text>
              ) : null}
              <View style={styles.modalActions}>
                <Pressable
                  onPress={() => setShowTargetsModal(false)}
                  style={[styles.cancelBtn, { borderColor: colors.border }]}
                >
                  <Text style={[styles.captionBold, { color: colors.textMuted }]}>Cancel</Text>
                </Pressable>
                <Pressable
                  disabled={targetSaving}
                  onPress={() => void handleSaveTargets()}
                  style={[
                    styles.saveBtn,
                    { backgroundColor: colors.primary, opacity: targetSaving ? 0.7 : 1 },
                  ]}
                >
                  {targetSaving ? (
                    <ActivityIndicator size="small" color="#FFFFFF" />
                  ) : (
                    <Text style={styles.saveBtnText}>Save Targets</Text>
                  )}
                </Pressable>
              </View>
            </ScrollView>
          </View>
        </KeyboardAvoidingView>
      </Modal>

      {/* Expense Ratio Override Modal */}
      <Modal
        visible={erItem !== null}
        transparent
        animationType="fade"
        onRequestClose={() => setErItem(null)}
      >
        <KeyboardAvoidingView
          behavior={Platform.OS === 'ios' ? 'padding' : undefined}
          style={[styles.centerBackdrop, { backgroundColor: colors.overlay }]}
        >
          <Pressable style={StyleSheet.absoluteFill} onPress={() => setErItem(null)} />
          <View
            style={[
              styles.modalCard,
              { backgroundColor: colors.surface, borderColor: colors.border },
            ]}
          >
            <View style={styles.modalHeader}>
              <Text style={[styles.sectionTitle, { color: colors.text, flex: 1, minWidth: 0 }]} numberOfLines={1}>
                Expense Ratio (%)
              </Text>
              <Pressable onPress={() => setErItem(null)} hitSlop={8}>
                <X size={20} color={colors.textMuted} />
              </Pressable>
            </View>
            {erItem ? (
              <>
                <Text style={[styles.caption, { color: colors.textMuted, marginBottom: spacing.md }]}>
                  {erItem.ticker || erItem.security_name}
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
                  placeholder="e.g. 0.03"
                  placeholderTextColor={colors.textSubtle}
                  keyboardType="decimal-pad"
                  keyboardAppearance={colors.mode}
                  value={erInput}
                  onChangeText={setErInput}
                />
                {erError ? (
                  <Text style={[styles.caption, { color: colors.danger, marginTop: spacing.sm }]}>
                    {erError}
                  </Text>
                ) : null}
                <View style={styles.modalActions}>
                  <Pressable
                    disabled={erSaving}
                    onPress={() => void handleSaveEr(true)}
                    style={[styles.cancelBtn, { borderColor: colors.border }]}
                  >
                    <Text style={[styles.captionBold, { color: colors.textMuted }]}>Clear</Text>
                  </Pressable>
                  <Pressable
                    disabled={erSaving}
                    onPress={() => void handleSaveEr(false)}
                    style={[
                      styles.saveBtn,
                      { backgroundColor: colors.primary, opacity: erSaving ? 0.7 : 1 },
                    ]}
                  >
                    {erSaving ? (
                      <ActivityIndicator size="small" color="#FFFFFF" />
                    ) : (
                      <Text style={styles.saveBtnText}>Save ER</Text>
                    )}
                  </Pressable>
                </View>
              </>
            ) : null}
          </View>
        </KeyboardAvoidingView>
      </Modal>

      {/* Add Manual Holding Modal */}
      <Modal
        visible={showAddHolding}
        transparent
        animationType="slide"
        onRequestClose={() => setShowAddHolding(false)}
      >
        <KeyboardAvoidingView
          behavior={Platform.OS === 'ios' ? 'padding' : undefined}
          style={[styles.sheetBackdrop, { backgroundColor: colors.overlay }]}
        >
          <Pressable style={StyleSheet.absoluteFill} onPress={() => setShowAddHolding(false)} />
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
              <Text style={[styles.sectionTitle, { color: colors.text, flex: 1, minWidth: 0 }]} numberOfLines={1}>
                Add Manual Holding
              </Text>
              <Pressable onPress={() => setShowAddHolding(false)} hitSlop={8}>
                <X size={20} color={colors.textMuted} />
              </Pressable>
            </View>
            <ScrollView
              style={styles.sheetScroll}
              keyboardDismissMode="on-drag"
              keyboardShouldPersistTaps="handled"
              showsVerticalScrollIndicator={false}
            >
              <Text style={[styles.label, { color: colors.textMuted }]}>Account</Text>
              <ScrollView
                horizontal
                style={styles.pillScroll}
                showsHorizontalScrollIndicator={false}
                contentContainerStyle={styles.pillRow}
              >
                {(invAccounts.length > 0 ? invAccounts : accounts).map((acc) => {
                  const active = hAccId === acc.id;
                  return (
                    <Pressable
                      key={acc.id}
                      onPress={() => {
                        setHAccId(acc.id);
                        const d = defaultHoldingFieldsForAccount(acc);
                        setHSecType(d.securityType);
                        setHAssetClass(d.assetClass);
                      }}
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
                        {acc.custom_name || acc.name}
                      </Text>
                    </Pressable>
                  );
                })}
              </ScrollView>

              <Text style={[styles.label, { color: colors.textMuted }]}>Ticker</Text>
              <View style={styles.lookupRow}>
                <TextInput
                  style={[
                    styles.input,
                    styles.flex1,
                    {
                      backgroundColor: colors.inputBg,
                      borderColor: colors.border,
                      color: colors.text,
                    },
                  ]}
                  placeholder="e.g. VTI"
                  placeholderTextColor={colors.textSubtle}
                  autoCapitalize="characters"
                  keyboardAppearance={colors.mode}
                  value={hTicker}
                  onChangeText={setHTicker}
                />
                <Pressable
                  onPress={() => void handleTickerLookup()}
                  disabled={hLookupBusy}
                  style={[
                    styles.lookupBtn,
                    {
                      backgroundColor: colors.infoMuted,
                      borderColor: colors.info,
                      opacity: hLookupBusy ? 0.65 : 1,
                    },
                  ]}
                >
                  <Search size={14} color={colors.info} />
                  <Text style={[styles.captionBold, { color: colors.info }]}>
                    {hLookupBusy ? '…' : 'Lookup'}
                  </Text>
                </Pressable>
              </View>
              {hLookupMsg ? (
                <Text style={[styles.micro, { color: colors.info, marginTop: 4 }]}>
                  {hLookupMsg}
                </Text>
              ) : null}

              <Text style={[styles.label, { color: colors.textMuted }]}>Security Name</Text>
              <TextInput
                style={[
                  styles.input,
                  { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                ]}
                placeholder="e.g. Vanguard Total Stock Market ETF"
                placeholderTextColor={colors.textSubtle}
                keyboardAppearance={colors.mode}
                value={hName}
                onChangeText={setHName}
              />

              {!isSelectedAccountLockedType && (
                <>
                  <Text style={[styles.label, { color: colors.textMuted }]}>Type</Text>
                  <ScrollView
                    horizontal
                    style={styles.pillScroll}
                    showsHorizontalScrollIndicator={false}
                    contentContainerStyle={styles.pillRow}
                  >
                    {SEC_TYPES.map((st) => {
                      const active = hSecType === st;
                      return (
                        <Pressable
                          key={st}
                          onPress={() => {
                            setHSecType(st);
                            if (st === 'crypto') setHAssetClass('crypto');
                            else if (st === 'commodity') setHAssetClass('alternatives');
                            else if (st === 'cash') setHAssetClass('cash');
                            else if (st === 'bond') setHAssetClass('fixed_income');
                          }}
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
                              {
                                color: active ? colors.primaryBright : colors.textMuted,
                                textTransform: 'capitalize',
                              },
                            ]}
                          >
                            {st.replace('_', ' ')}
                          </Text>
                        </Pressable>
                      );
                    })}
                  </ScrollView>

                  <Text style={[styles.label, { color: colors.textMuted }]}>Asset Class</Text>
                  <ScrollView
                    horizontal
                    style={styles.pillScroll}
                    showsHorizontalScrollIndicator={false}
                    contentContainerStyle={styles.pillRow}
                  >
                    {ASSET_CLASS_OPTIONS.map((ac) => {
                      const active = hAssetClass === ac.value;
                      return (
                        <Pressable
                          key={ac.value}
                          onPress={() => setHAssetClass(ac.value)}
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
                            {ac.label}
                          </Text>
                        </Pressable>
                      );
                    })}
                  </ScrollView>
                </>
              )}

              <View style={styles.twoCol}>
                <View style={styles.flex1}>
                  <Text style={[styles.label, { color: colors.textMuted }]}>
                    {hSecType === 'crypto' ? 'Coins / Units' : hSecType === 'commodity' ? 'Troy Oz' : 'Shares'}
                  </Text>
                  <TextInput
                    style={[
                      styles.input,
                      { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                    ]}
                    placeholder="0"
                    placeholderTextColor={colors.textSubtle}
                    keyboardType="decimal-pad"
                    keyboardAppearance={colors.mode}
                    value={hShares}
                    onChangeText={handleSharesChange}
                  />
                </View>
                <View style={styles.flex1}>
                  <Text style={[styles.label, { color: colors.textMuted }]}>Unit Price ($)</Text>
                  <TextInput
                    style={[
                      styles.input,
                      { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                    ]}
                    placeholder="0.00"
                    placeholderTextColor={colors.textSubtle}
                    keyboardType="decimal-pad"
                    keyboardAppearance={colors.mode}
                    value={hPriceDisplay}
                    onChangeText={handlePriceChange}
                  />
                </View>
              </View>

              <View style={styles.twoCol}>
                <View style={styles.flex1}>
                  <Text style={[styles.label, { color: colors.textMuted }]}>Market Value ($)</Text>
                  <TextInput
                    style={[
                      styles.input,
                      { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                    ]}
                    placeholder="0.00"
                    placeholderTextColor={colors.textSubtle}
                    keyboardType="decimal-pad"
                    keyboardAppearance={colors.mode}
                    value={hValue}
                    onChangeText={setHValue}
                  />
                </View>
                <View style={styles.flex1}>
                  <Text style={[styles.label, { color: colors.textMuted }]}>
                    Cost Basis ($) — 0 ok
                  </Text>
                  <TextInput
                    style={[
                      styles.input,
                      { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                    ]}
                    placeholder="Optional"
                    placeholderTextColor={colors.textSubtle}
                    keyboardType="decimal-pad"
                    keyboardAppearance={colors.mode}
                    value={hCostBasis}
                    onChangeText={setHCostBasis}
                  />
                </View>
              </View>

              {hError ? (
                <Text style={[styles.caption, { color: colors.danger, marginTop: spacing.sm }]}>
                  {hError}
                </Text>
              ) : null}

              <View style={styles.modalActions}>
                <Pressable
                  onPress={() => setShowAddHolding(false)}
                  style={[styles.cancelBtn, { borderColor: colors.border }]}
                >
                  <Text style={[styles.captionBold, { color: colors.textMuted }]}>Cancel</Text>
                </Pressable>
                <Pressable
                  disabled={hSaving}
                  onPress={() => void handleAddHolding()}
                  style={[
                    styles.saveBtn,
                    { backgroundColor: colors.primary, opacity: hSaving ? 0.7 : 1 },
                  ]}
                >
                  {hSaving ? (
                    <ActivityIndicator size="small" color="#FFFFFF" />
                  ) : (
                    <Text style={styles.saveBtnText}>Save Holding</Text>
                  )}
                </Pressable>
              </View>
            </ScrollView>
          </View>
        </KeyboardAvoidingView>
      </Modal>

      {/* Log Investment Activity Modal */}
      <Modal
        visible={showLogTxn}
        transparent
        animationType="slide"
        onRequestClose={() => setShowLogTxn(false)}
      >
        <KeyboardAvoidingView
          behavior={Platform.OS === 'ios' ? 'padding' : undefined}
          style={[styles.sheetBackdrop, { backgroundColor: colors.overlay }]}
        >
          <Pressable style={StyleSheet.absoluteFill} onPress={() => setShowLogTxn(false)} />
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
              <Text style={[styles.sectionTitle, { color: colors.text, flex: 1, minWidth: 0 }]} numberOfLines={1}>
                Log Investment Activity
              </Text>
              <Pressable onPress={() => setShowLogTxn(false)} hitSlop={8}>
                <X size={20} color={colors.textMuted} />
              </Pressable>
            </View>
            <ScrollView
              style={styles.sheetScroll}
              keyboardDismissMode="on-drag"
              keyboardShouldPersistTaps="handled"
            >
              <Text style={[styles.label, { color: colors.textMuted }]}>Account</Text>
              <ScrollView
                horizontal
                style={styles.pillScroll}
                showsHorizontalScrollIndicator={false}
                contentContainerStyle={styles.pillRow}
              >
                {(invAccounts.length > 0 ? invAccounts : accounts).map((acc) => {
                  const active = tAccId === acc.id;
                  return (
                    <Pressable
                      key={acc.id}
                      onPress={() => setTAccId(acc.id)}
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
                        {acc.custom_name || acc.name}
                      </Text>
                    </Pressable>
                  );
                })}
              </ScrollView>

              <Text style={[styles.label, { color: colors.textMuted }]}>Type</Text>
              <ScrollView
                horizontal
                style={styles.pillScroll}
                showsHorizontalScrollIndicator={false}
                contentContainerStyle={styles.pillRow}
              >
                {LOG_SUBTYPES.map((st) => {
                  const active = tSubtype === st;
                  return (
                    <Pressable
                      key={st}
                      onPress={() => setTSubtype(st)}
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
                          {
                            color: active ? colors.primaryBright : colors.textMuted,
                            textTransform: 'capitalize',
                          },
                        ]}
                      >
                        {st.replace('_', ' ')}
                      </Text>
                    </Pressable>
                  );
                })}
              </ScrollView>

              <View style={styles.twoCol}>
                <View style={styles.flex1}>
                  <Text style={[styles.label, { color: colors.textMuted }]}>Date</Text>
                  <TextInput
                    style={[
                      styles.input,
                      { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                    ]}
                    autoCapitalize="none"
                    keyboardAppearance={colors.mode}
                    value={tDate}
                    onChangeText={setTDate}
                  />
                </View>
                <View style={styles.flex1}>
                  <Text style={[styles.label, { color: colors.textMuted }]}>Amount ($)</Text>
                  <TextInput
                    style={[
                      styles.input,
                      { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                    ]}
                    placeholder="50.00"
                    placeholderTextColor={colors.textSubtle}
                    keyboardType="numbers-and-punctuation"
                    keyboardAppearance={colors.mode}
                    value={tAmount}
                    onChangeText={setTAmount}
                  />
                </View>
              </View>

              <Text style={[styles.label, { color: colors.textMuted }]}>Description</Text>
              <TextInput
                style={[
                  styles.input,
                  { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                ]}
                placeholder="e.g. Quarterly VTI dividend"
                placeholderTextColor={colors.textSubtle}
                keyboardAppearance={colors.mode}
                value={tDesc}
                onChangeText={setTDesc}
              />

              {tError ? (
                <Text style={[styles.caption, { color: colors.danger, marginTop: spacing.sm }]}>
                  {tError}
                </Text>
              ) : null}

              <View style={styles.modalActions}>
                <Pressable
                  onPress={() => setShowLogTxn(false)}
                  style={[styles.cancelBtn, { borderColor: colors.border }]}
                >
                  <Text style={[styles.captionBold, { color: colors.textMuted }]}>Cancel</Text>
                </Pressable>
                <Pressable
                  disabled={tSaving}
                  onPress={() => void handleLogActivity()}
                  style={[
                    styles.saveBtn,
                    { backgroundColor: colors.primary, opacity: tSaving ? 0.7 : 1 },
                  ]}
                >
                  {tSaving ? (
                    <ActivityIndicator size="small" color="#FFFFFF" />
                  ) : (
                    <Text style={styles.saveBtnText}>Log Activity</Text>
                  )}
                </Pressable>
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
  tabBar: {
    paddingHorizontal: spacing.lg,
    paddingVertical: spacing.sm + 2,
    borderBottomWidth: 1,
  },
  segmented: {
    flexDirection: 'row',
    borderRadius: radius.md,
    borderWidth: 1,
    padding: 3,
    gap: 3,
  },
  segBtn: {
    flex: 1,
    paddingVertical: 7,
    borderRadius: radius.sm,
    alignItems: 'center',
    justifyContent: 'center',
  },
  segText: {
    ...typography.captionBold,
    fontSize: 12,
  },
  scrollContent: {
    padding: spacing.lg,
    gap: spacing.md,
  },
  center: { paddingVertical: 80, alignItems: 'center' },
  inlineLoader: { paddingVertical: 32, alignItems: 'center' },
  card: {
    borderRadius: radius.lg,
    borderWidth: 1,
    padding: spacing.lg,
  },
  headerRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
    marginBottom: spacing.md,
  },
  titleWrap: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    flex: 1,
    minWidth: 0,
  },
  sectionTitle: { ...typography.heading, flexShrink: 1 },
  compactBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    flexShrink: 0,
    gap: 5,
    paddingHorizontal: spacing.md,
    paddingVertical: 6,
    borderRadius: radius.md,
    borderWidth: 1,
  },
  compactBtnText: {
    ...typography.captionBold,
    fontSize: 12,
  },
  kpiGrid: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: spacing.sm,
  },
  kpiBox: {
    width: '48%',
    flexGrow: 1,
    minWidth: 0,
    borderRadius: radius.md,
    padding: spacing.md,
  },
  kpiLabelRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 4,
  },
  coveragePill: {
    paddingHorizontal: 5,
    paddingVertical: 1,
    borderRadius: radius.full,
  },
  coverageText: {
    ...typography.micro,
    fontSize: 10,
  },
  kpiVal: { ...typography.bodyBold, ...tabularNums, marginTop: 2 },
  kpiValSmall: { ...typography.captionBold, ...tabularNums, marginTop: 3 },
  summaryRow3: {
    flexDirection: 'row',
    gap: spacing.sm,
  },
  rebalStatsRow: {
    flexDirection: 'row',
    gap: spacing.sm,
    marginBottom: spacing.sm,
  },
  flex1: { flex: 1, minWidth: 0 },
  alignEnd: { alignItems: 'flex-end', flexShrink: 0 },
  micro: { ...typography.micro },
  caption: { ...typography.caption },
  captionBold: { ...typography.captionBold },
  bodyMed: { ...typography.bodyMedium },
  amountText: { ...typography.bodyBold, ...tabularNums, flexShrink: 0 },
  pillScroll: { flexGrow: 0, marginBottom: spacing.sm },
  pillRow: { gap: spacing.sm },
  pill: {
    paddingHorizontal: spacing.md,
    paddingVertical: 6,
    borderRadius: radius.full,
    borderWidth: 1,
    maxWidth: 180,
  },
  pillText: { ...typography.captionBold, fontSize: 12 },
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
  allocItem: {
    marginBottom: spacing.sm + 2,
  },
  allocTop: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    gap: spacing.sm,
    marginBottom: 4,
  },
  track: {
    height: 7,
    borderRadius: 4,
    overflow: 'hidden',
  },
  fill: {
    height: '100%',
    borderRadius: 4,
  },
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingVertical: spacing.md,
    gap: spacing.md,
  },
  rowTopBetween: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
  },
  badgeRow: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    alignItems: 'center',
    gap: spacing.xs + 2,
    marginTop: 2,
  },
  miniBadge: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 3,
    paddingHorizontal: 6,
    paddingVertical: 2,
    borderRadius: radius.full,
    flexShrink: 0,
  },
  inlineAlert: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: spacing.sm,
    padding: spacing.sm + 2,
    borderRadius: radius.md,
  },
  insightBlock: {
    paddingVertical: spacing.md,
  },
  cmpBox: {
    marginTop: spacing.sm,
    padding: spacing.md,
    borderRadius: radius.md,
    borderWidth: 1,
  },
  cmpRow: {
    flexDirection: 'row',
    gap: spacing.md,
  },
  sheetBackdrop: {
    flex: 1,
    justifyContent: 'flex-end',
  },
  centerBackdrop: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    padding: spacing.xl,
  },
  sheet: {
    borderTopLeftRadius: radius.xl,
    borderTopRightRadius: radius.xl,
    borderWidth: 1,
    borderBottomWidth: 0,
    paddingHorizontal: spacing.xl,
    paddingTop: spacing.lg,
    maxHeight: '88%',
  },
  sheetScroll: {
    flexGrow: 0,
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
    marginBottom: spacing.md,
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
    height: 44,
    ...typography.body,
  },
  targetRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    marginBottom: spacing.sm,
  },
  targetInput: {
    width: 96,
    borderWidth: 1,
    borderRadius: radius.md,
    paddingHorizontal: spacing.md,
    paddingVertical: 0,
    height: 42,
    textAlign: 'right',
    ...typography.bodyBold,
    ...tabularNums,
  },
  lookupRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
  },
  lookupBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    flexShrink: 0,
    gap: 5,
    height: 44,
    paddingHorizontal: spacing.md,
    borderRadius: radius.md,
    borderWidth: 1,
  },
  twoCol: {
    flexDirection: 'row',
    gap: spacing.sm,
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
  saveBtnText: { ...typography.captionBold, color: '#FFFFFF' },
});
