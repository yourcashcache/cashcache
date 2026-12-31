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
  Text,
  TextInput,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { RefreshCw, TrendingUp, X } from 'lucide-react-native';
import {
  ASSET_CLASS_OPTIONS,
  cbSourceLabel,
  formatMoney,
  formatPrice,
  formatShares,
  parseOptionalNonNegativeCents,
} from '@cashcache/core';
import type {
  HoldingView,
  PortfolioBenchmarkResponse,
  PortfolioSummary,
} from '@cashcache/core';
import { useAuth } from '@/context/AuthContext';
import { radius, spacing, tabularNums, typography } from '@/theme';

const BENCH_RANGES = ['1M', '3M', '6M', 'YTD', '1Y'] as const;
type BenchRange = (typeof BENCH_RANGES)[number];

const BENCHMARKS = [
  { symbol: '^GSPC', short: 'S&P 500' },
  { symbol: 'VTI', short: 'VTI' },
  { symbol: 'QQQ', short: 'QQQ' },
  { symbol: 'VT', short: 'VT' },
  { symbol: 'BND', short: 'BND' },
] as const;

function assetClassLabel(value: string): string {
  return ASSET_CLASS_OPTIONS.find((o) => o.value === value)?.label ?? value;
}

export default function InvestmentsScreen() {
  const { api, colors, privacyMask } = useAuth();
  const insets = useSafeAreaInsets();

  const [portfolio, setPortfolio] = useState<PortfolioSummary | null>(null);
  const [benchmark, setBenchmark] = useState<PortfolioBenchmarkResponse | null>(null);
  const [benchSymbol, setBenchSymbol] = useState('^GSPC');
  const [benchRange, setBenchRange] = useState<BenchRange>('1Y');
  const [benchLoading, setBenchLoading] = useState(false);

  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [refreshingQuotes, setRefreshingQuotes] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [cbHolding, setCbHolding] = useState<HoldingView | null>(null);
  const [cbInput, setCbInput] = useState('');
  const [cbSaving, setCbSaving] = useState(false);
  const [cbError, setCbError] = useState<string | null>(null);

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
        const [portRes, benchRes] = await Promise.all([
          api.getPortfolio('6M'),
          api.getPortfolioBenchmark({ benchmark: benchSymbol, range: benchRange }).catch(() => null),
        ]);
        setPortfolio(portRes);
        setBenchmark(benchRes);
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
        // leave previous benchmark visible if transient error
      } finally {
        setBenchLoading(false);
      }
    },
    [api]
  );

  useEffect(() => {
    void loadPortfolio(false);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [api]);

  const handleSelectBenchmark = (sym: string) => {
    setBenchSymbol(sym);
    void loadBenchmarkOnly(sym, benchRange);
  };

  const handleSelectRange = (rng: BenchRange) => {
    setBenchRange(rng);
    void loadBenchmarkOnly(benchSymbol, rng);
  };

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
              ? ` · ${res.updated_holdings} manual holding${res.updated_holdings === 1 ? '' : 's'} updated`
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

  const openCostBasisModal = (holding: HoldingView) => {
    setCbHolding(holding);
    setCbInput(
      holding.cost_basis_cents != null
        ? (holding.cost_basis_cents / 100).toFixed(2)
        : ''
    );
    setCbError(null);
  };

  const handleSaveCostBasis = async (clear = false) => {
    if (!cbHolding) return;
    let costBasisCents: number | null = null;
    if (!clear) {
      const parsed = parseOptionalNonNegativeCents(cbInput);
      if (!parsed.ok) {
        setCbError(parsed.error);
        return;
      }
      costBasisCents = parsed.cents;
    }
    setCbSaving(true);
    setCbError(null);
    try {
      await api.setCostBasisOverride({
        account_id: cbHolding.account_id,
        security_id: cbHolding.security_id,
        cost_basis_cents: costBasisCents,
      });
      setCbHolding(null);
      await loadPortfolio(true);
    } catch (e) {
      setCbError(e instanceof Error ? e.message : 'Failed to update cost basis.');
    } finally {
      setCbSaving(false);
    }
  };

  const gainPositive = (portfolio?.total_unrealized_gain_cents ?? 0) >= 0;

  return (
    <ScrollView
      style={[styles.container, { backgroundColor: colors.bg }]}
      contentContainerStyle={[
        styles.scrollContent,
        { paddingBottom: Math.max(insets.bottom, spacing.lg) + spacing.lg },
      ]}
      refreshControl={
        <RefreshControl
          refreshing={refreshing}
          onRefresh={() => void loadPortfolio(true)}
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
          {/* Portfolio Summary Card */}
          <View
            style={[
              styles.card,
              { backgroundColor: colors.surface, borderColor: colors.border },
            ]}
          >
            <View style={styles.headerRow}>
              <View style={styles.titleWrap}>
                <TrendingUp size={18} color={colors.primaryBright} />
                <Text style={[styles.sectionTitle, { color: colors.text }]} numberOfLines={1}>
                  Portfolio
                </Text>
              </View>
              <Pressable
                onPress={() => void handleRefreshQuotes()}
                disabled={refreshingQuotes}
                style={({ pressed }) => [
                  styles.refreshBtn,
                  {
                    backgroundColor: colors.surfaceAlt,
                    borderColor: colors.border,
                    opacity: refreshingQuotes || pressed ? 0.65 : 1,
                  },
                ]}
              >
                <RefreshCw size={12} color={colors.primaryBright} />
                <Text style={[styles.refreshText, { color: colors.text }]}>
                  {refreshingQuotes ? 'Updating…' : 'Refresh'}
                </Text>
              </Pressable>
            </View>

            <View style={styles.summaryRow}>
              <View style={styles.flex1}>
                <Text style={[styles.micro, { color: colors.textSubtle }]}>Holdings</Text>
                <Text
                  style={[styles.summaryVal, { color: colors.text }]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.68}
                >
                  {formatMoney(portfolio.total_holdings_value_cents, 'USD', {
                    masked: privacyMask,
                  })}
                </Text>
              </View>
              <View style={styles.flex1}>
                <Text style={[styles.micro, { color: colors.textSubtle }]}>Cost Basis</Text>
                <Text
                  style={[styles.summaryVal, { color: colors.text }]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.68}
                >
                  {formatMoney(portfolio.total_cost_basis_cents, 'USD', {
                    masked: privacyMask,
                  })}
                </Text>
              </View>
              <View style={styles.flex1}>
                <Text style={[styles.micro, { color: colors.textSubtle }]}>Unrealized</Text>
                <Text
                  style={[
                    styles.summaryVal,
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
            </View>
          </View>

          {/* Benchmark Comparison Card */}
          <View
            style={[
              styles.card,
              { backgroundColor: colors.surface, borderColor: colors.border },
            ]}
          >
            <View style={styles.headerRow}>
              <Text style={[styles.sectionTitle, { color: colors.text }]} numberOfLines={1}>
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
                    onPress={() => handleSelectBenchmark(b.symbol)}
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
                    onPress={() => handleSelectRange(r)}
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
              <View style={styles.benchGrid}>
                <View style={[styles.benchStat, { backgroundColor: colors.surfaceAlt }]}>
                  <Text style={[styles.micro, { color: colors.textSubtle }]}>Portfolio</Text>
                  <Text
                    style={[
                      styles.benchVal,
                      {
                        color:
                          benchmark.portfolio_return_pct >= 0
                            ? colors.primaryBright
                            : colors.danger,
                      },
                    ]}
                    numberOfLines={1}
                  >
                    {benchmark.portfolio_return_pct >= 0 ? '+' : ''}
                    {benchmark.portfolio_return_pct.toFixed(1)}%
                  </Text>
                </View>

                <View style={[styles.benchStat, { backgroundColor: colors.surfaceAlt }]}>
                  <Text style={[styles.micro, { color: colors.textSubtle }]} numberOfLines={1}>
                    {BENCHMARKS.find((b) => b.symbol === benchmark.benchmark_symbol)?.short ??
                      benchmark.benchmark_symbol}
                  </Text>
                  <Text style={[styles.benchVal, { color: colors.info }]} numberOfLines={1}>
                    {benchmark.benchmark_return_pct >= 0 ? '+' : ''}
                    {benchmark.benchmark_return_pct.toFixed(1)}%
                  </Text>
                </View>

                <View style={[styles.benchStat, { backgroundColor: colors.surfaceAlt }]}>
                  <Text style={[styles.micro, { color: colors.textSubtle }]}>Alpha</Text>
                  <Text
                    style={[
                      styles.benchVal,
                      {
                        color:
                          benchmark.alpha_pct >= 0
                            ? colors.primaryBright
                            : colors.danger,
                      },
                    ]}
                    numberOfLines={1}
                  >
                    {benchmark.alpha_pct >= 0 ? '+' : ''}
                    {benchmark.alpha_pct.toFixed(1)}%
                  </Text>
                </View>

                <View style={[styles.benchStat, { backgroundColor: colors.surfaceAlt }]}>
                  <Text style={[styles.micro, { color: colors.textSubtle }]}>Max DD / Vol</Text>
                  <Text style={[styles.benchValSmall, { color: colors.text }]} numberOfLines={1}>
                    {benchmark.portfolio_max_drawdown_pct.toFixed(1)}% ·{' '}
                    {benchmark.portfolio_volatility_pct.toFixed(1)}%
                  </Text>
                </View>
              </View>
            ) : (
              <Text style={[styles.caption, { color: colors.textSubtle, marginTop: spacing.xs }]}>
                {benchmark?.warning ?? 'Benchmark data unavailable for this selection.'}
              </Text>
            )}
          </View>

          {/* Holdings Card */}
          <View
            style={[
              styles.card,
              { backgroundColor: colors.surface, borderColor: colors.border },
            ]}
          >
            <View style={styles.headerRow}>
              <Text style={[styles.sectionTitle, { color: colors.text }]}>
                Holdings ({portfolio.holdings.length})
              </Text>
            </View>

            {portfolio.holdings.length === 0 ? (
              <Text style={[styles.caption, { color: colors.textSubtle }]}>
                No holdings tracked yet.
              </Text>
            ) : (
              portfolio.holdings.map((h, idx) => (
                <Pressable
                  key={h.id}
                  onPress={() => openCostBasisModal(h)}
                  style={[
                    styles.holdingRow,
                    idx > 0 && {
                      borderTopWidth: 1,
                      borderTopColor: colors.borderSubtle,
                    },
                  ]}
                >
                  <View style={styles.flex1}>
                    <Text style={[styles.bodyMed, { color: colors.text }]} numberOfLines={1}>
                      {h.ticker || h.security_name}
                    </Text>
                    <Text style={[styles.caption, { color: colors.textSubtle }]} numberOfLines={1}>
                      {formatShares(h.quantity_micros)} sh ·{' '}
                      {formatPrice(h.price_micros, { masked: privacyMask })} ·{' '}
                      {assetClassLabel(h.asset_class)}
                    </Text>
                  </View>
                  <View style={styles.alignEnd}>
                    <Text style={[styles.amountText, { color: colors.text }]} numberOfLines={1}>
                      {formatMoney(h.market_value_cents, 'USD', { masked: privacyMask })}
                    </Text>
                    <View
                      style={[
                        styles.cbBadge,
                        {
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
            <Text style={[styles.hint, { color: colors.textSubtle }]}>
              Tap any holding to set or clear a cost basis override ($0 allowed).
            </Text>
          </View>
        </>
      ) : null}

      {/* Cost Basis Override Modal ($0-capable) */}
      <Modal
        visible={cbHolding !== null}
        transparent
        animationType="fade"
        onRequestClose={() => setCbHolding(null)}
      >
        <KeyboardAvoidingView
          behavior={Platform.OS === 'ios' ? 'padding' : undefined}
          style={[styles.backdrop, { backgroundColor: colors.overlay }]}
        >
          <Pressable style={StyleSheet.absoluteFill} onPress={() => setCbHolding(null)} />
          <View
            style={[
              styles.modalCard,
              { backgroundColor: colors.surface, borderColor: colors.border },
            ]}
          >
            <View style={styles.modalHeader}>
              <Text style={[styles.sectionTitle, { color: colors.text }]}>
                Cost Basis Override
              </Text>
              <Pressable onPress={() => setCbHolding(null)}>
                <X size={20} color={colors.textMuted} />
              </Pressable>
            </View>
            {cbHolding ? (
              <>
                <Text style={[styles.caption, { color: colors.textMuted, marginBottom: spacing.md }]}>
                  {cbHolding.ticker || cbHolding.security_name} · {cbHolding.account_name}
                </Text>
                <Text
                  style={[
                    styles.captionBold,
                    { color: colors.textMuted, marginBottom: spacing.xs },
                  ]}
                >
                  Total Cost Basis ($) — enter 0 for zero basis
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
                  placeholder="e.g. 0 or 12500.00"
                  placeholderTextColor={colors.textSubtle}
                  keyboardType="decimal-pad"
                  keyboardAppearance={colors.mode}
                  value={cbInput}
                  onChangeText={setCbInput}
                />
                {cbError ? (
                  <Text style={[styles.caption, { color: colors.danger, marginTop: spacing.sm }]}>
                    {cbError}
                  </Text>
                ) : null}
                <View style={styles.modalActions}>
                  <Pressable
                    disabled={cbSaving}
                    onPress={() => void handleSaveCostBasis(true)}
                    style={[styles.outlineBtn, { borderColor: colors.border }]}
                  >
                    <Text style={[styles.captionBold, { color: colors.textMuted }]}>
                      Clear
                    </Text>
                  </Pressable>
                  <Pressable
                    disabled={cbSaving}
                    onPress={() => void handleSaveCostBasis(false)}
                    style={[
                      styles.saveBtn,
                      { backgroundColor: colors.primary, opacity: cbSaving ? 0.7 : 1 },
                    ]}
                  >
                    {cbSaving ? (
                      <ActivityIndicator size="small" color="#FFFFFF" />
                    ) : (
                      <Text style={styles.saveBtnText}>Save Override</Text>
                    )}
                  </Pressable>
                </View>
              </>
            ) : null}
          </View>
        </KeyboardAvoidingView>
      </Modal>
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1 },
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
  refreshBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    flexShrink: 0,
    gap: 6,
    paddingHorizontal: spacing.md,
    paddingVertical: 6,
    borderRadius: radius.md,
    borderWidth: 1,
  },
  refreshText: {
    ...typography.captionBold,
    fontSize: 12,
  },
  summaryRow: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    gap: spacing.sm,
  },
  summaryVal: { ...typography.bodyBold, ...tabularNums, marginTop: 2 },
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
  },
  pillText: { ...typography.captionBold, fontSize: 12 },
  rangeRow: {
    flexDirection: 'row',
    gap: spacing.xs + 2,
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
  benchGrid: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: spacing.sm,
  },
  benchStat: {
    width: '48.5%',
    flexGrow: 1,
    borderRadius: radius.md,
    padding: spacing.md,
  },
  benchVal: { ...typography.heading, ...tabularNums, marginTop: 2 },
  benchValSmall: { ...typography.bodyBold, ...tabularNums, marginTop: 3 },
  holdingRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingVertical: spacing.md,
    gap: spacing.md,
  },
  cbBadge: {
    marginTop: 3,
    paddingHorizontal: 6,
    paddingVertical: 2,
    borderRadius: radius.full,
  },
  hint: {
    ...typography.caption,
    marginTop: spacing.sm,
  },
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
    gap: spacing.sm,
    marginTop: spacing.lg,
  },
  outlineBtn: {
    flex: 1,
    borderWidth: 1,
    borderRadius: radius.md,
    height: 44,
    alignItems: 'center',
    justifyContent: 'center',
  },
  saveBtn: {
    flex: 2,
    borderRadius: radius.md,
    height: 44,
    alignItems: 'center',
    justifyContent: 'center',
  },
  saveBtnText: { ...typography.captionBold, color: '#FFFFFF' },
});
