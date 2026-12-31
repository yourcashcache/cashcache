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
import {
  CalendarClock,
  Eye,
  Fingerprint,
  LogOut,
  Moon,
  RefreshCw,
  Server,
  Smartphone,
  Sun,
  Trash2,
  TrendingUp,
  X,
} from 'lucide-react-native';
import {
  ASSET_CLASS_OPTIONS,
  cbSourceLabel,
  formatMoney,
  formatPrice,
  formatShares,
  parseOptionalNonNegativeCents,
} from '@cashcache/core';
import type {
  DeviceTokenInfo,
  HoldingView,
  PortfolioBenchmarkResponse,
  PortfolioSummary,
  ProjectionSummary,
} from '@cashcache/core';
import { useAuth } from '@/context/AuthContext';
import { radius, spacing, tabularNums, typography } from '@/theme';

function assetClassLabel(value: string): string {
  return ASSET_CLASS_OPTIONS.find((o) => o.value === value)?.label ?? value;
}

function formatShortTimestamp(iso?: string | null): string {
  if (!iso) return 'Never';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return new Intl.DateTimeFormat('en-US', {
    month: 'short',
    day: 'numeric',
    hour: 'numeric',
    minute: '2-digit',
  }).format(d);
}

export default function MoreScreen() {
  const {
    api,
    colors,
    themeMode,
    setThemeMode,
    privacyMask,
    setPrivacyMask,
    lockEnabled,
    setLockEnabled,
    biometricsAvailable,
    serverURL,
    serverMeta,
    user,
    signOut,
    disconnectServer,
  } = useAuth();

  const [portfolio, setPortfolio] = useState<PortfolioSummary | null>(null);
  const [benchmark, setBenchmark] = useState<PortfolioBenchmarkResponse | null>(null);
  const [refreshingQuotes, setRefreshingQuotes] = useState(false);
  const [projection, setProjection] = useState<ProjectionSummary | null>(null);
  const [devices, setDevices] = useState<DeviceTokenInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);

  const [cbHolding, setCbHolding] = useState<HoldingView | null>(null);
  const [cbInput, setCbInput] = useState('');
  const [cbSaving, setCbSaving] = useState(false);
  const [cbError, setCbError] = useState<string | null>(null);

  const [revokingId, setRevokingId] = useState<string | null>(null);

  const load = useCallback(
    async (isRefresh = false) => {
      if (isRefresh) {
        api.invalidateApiCache();
        setRefreshing(true);
      } else {
        setLoading(true);
      }
      try {
        const [portRes, benchRes, projRes, devRes] = await Promise.all([
          api.getPortfolio('6M').catch(() => null),
          api.getPortfolioBenchmark({ benchmark: '^GSPC', range: '1Y' }).catch(() => null),
          api.projections(90).catch(() => null),
          api.listDevices().catch(() => ({ devices: [] })),
        ]);
        setPortfolio(portRes);
        setBenchmark(benchRes);
        setProjection(projRes);
        setDevices(devRes.devices ?? []);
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

  const handleRefreshQuotes = async () => {
    setRefreshingQuotes(true);
    try {
      const res = await api.refreshMarketQuotes();
      await load(true);
      if (res.skipped_cooldown) {
        Alert.alert('Quotes Up to Date', 'Quotes were refreshed recently. Try again in a minute.');
      } else if (res.refreshed_symbols > 0) {
        Alert.alert(
          'Quotes Refreshed',
          `Refreshed ${res.refreshed_symbols} symbol${res.refreshed_symbols === 1 ? '' : 's'} (${res.updated_holdings} manual holding${res.updated_holdings === 1 ? '' : 's'} updated).`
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
      await load(true);
    } catch (e) {
      setCbError(e instanceof Error ? e.message : 'Failed to update cost basis.');
    } finally {
      setCbSaving(false);
    }
  };

  const handleToggleLock = async (next: boolean) => {
    const ok = await setLockEnabled(next);
    if (next && !ok) {
      Alert.alert(
        'Biometric Lock Unavailable',
        'Enable Face ID, Touch ID, or a device passcode to turn on app lock.'
      );
    }
  };

  const handleRevokeDevice = (dev: DeviceTokenInfo) => {
    Alert.alert(
      'Revoke Device',
      `Remove access for "${dev.device_name}"?`,
      [
        { text: 'Cancel', style: 'cancel' },
        {
          text: dev.current ? 'Revoke & Sign Out' : 'Revoke',
          style: 'destructive',
          onPress: async () => {
            setRevokingId(dev.id);
            try {
              await api.revokeDevice(dev.id);
              if (dev.current) {
                await signOut();
              } else {
                setDevices((prev) => prev.filter((d) => d.id !== dev.id));
              }
            } catch (e) {
              Alert.alert(
                'Revoke Failed',
                e instanceof Error ? e.message : 'Unable to revoke device.'
              );
            } finally {
              setRevokingId(null);
            }
          },
        },
      ]
    );
  };

  const handleSignOut = () => {
    Alert.alert('Sign Out', 'Sign out and revoke this device token?', [
      { text: 'Cancel', style: 'cancel' },
      {
        text: 'Sign Out',
        style: 'destructive',
        onPress: () => void signOut(),
      },
    ]);
  };

  const handleChangeServer = () => {
    Alert.alert(
      'Change Server',
      'This will sign you out and let you connect to a different CashCache server.',
      [
        { text: 'Cancel', style: 'cancel' },
        {
          text: 'Disconnect',
          style: 'destructive',
          onPress: () => void disconnectServer(),
        },
      ]
    );
  };

  const lowWaterAccount = (() => {
    const list = projection?.accounts ?? [];
    if (list.length === 0) return null;
    const cashAccounts = list.filter((a) => a.account_type === 'depository');
    const pool = cashAccounts.length > 0 ? cashAccounts : list;
    return pool.reduce((min, cur) =>
      cur.lowest_balance_cents < min.lowest_balance_cents ? cur : min
    );
  })();

  const gainPositive = (portfolio?.total_unrealized_gain_cents ?? 0) >= 0;

  return (
    <ScrollView
      style={[styles.container, { backgroundColor: colors.bg }]}
      contentContainerStyle={styles.scrollContent}
      refreshControl={
        <RefreshControl
          refreshing={refreshing}
          onRefresh={() => void load(true)}
          tintColor={colors.primaryBright}
        />
      }
    >
      {/* Investments Summary */}
      <View
        style={[
          styles.card,
          { backgroundColor: colors.surface, borderColor: colors.border },
        ]}
      >
        <View style={styles.sectionHeaderRow}>
          <View style={styles.sectionHeaderTitleWrap}>
            <TrendingUp size={18} color={colors.primaryBright} />
            <Text style={[styles.sectionTitle, { color: colors.text }]} numberOfLines={1}>
              Investments & Holdings
            </Text>
          </View>
          <Pressable
            onPress={() => void handleRefreshQuotes()}
            disabled={refreshingQuotes}
            style={[
              styles.quoteBtn,
              {
                borderColor: colors.border,
                backgroundColor: colors.surfaceAlt,
                opacity: refreshingQuotes ? 0.6 : 1,
              },
            ]}
          >
            <RefreshCw size={12} color={colors.primaryBright} />
            <Text style={[styles.micro, { color: colors.text }]}>
              {refreshingQuotes ? 'Refreshing...' : 'Refresh Quotes'}
            </Text>
          </Pressable>
        </View>
        {benchmark?.has_data ? (
          <View
            style={[
              styles.benchPill,
              { backgroundColor: colors.surfaceAlt, borderColor: colors.borderSubtle },
            ]}
          >
            <Text style={[styles.micro, { color: colors.textMuted }]}>
              1Y vs S&amp;P 500
            </Text>
            <Text
              style={[
                styles.micro,
                {
                  color:
                    benchmark.portfolio_return_pct >= 0
                      ? colors.primaryBright
                      : colors.danger,
                  fontWeight: '700',
                },
              ]}
            >
              {benchmark.portfolio_return_pct >= 0 ? '+' : ''}
              {benchmark.portfolio_return_pct.toFixed(1)}%
            </Text>
            <Text style={[styles.micro, { color: colors.textSubtle }]}>
              (Alpha {benchmark.alpha_pct >= 0 ? '+' : ''}
              {benchmark.alpha_pct.toFixed(1)}%)
            </Text>
          </View>
        ) : null}
        {loading && !portfolio ? (
          <ActivityIndicator color={colors.primaryBright} style={{ marginVertical: 12 }} />
        ) : portfolio ? (
          <>
            <View style={styles.summaryRow}>
              <View style={styles.flex1}>
                <Text style={[styles.micro, { color: colors.textSubtle }]}>
                  Holdings Value
                </Text>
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
                <Text style={[styles.micro, { color: colors.textSubtle }]}>
                  Cost Basis
                </Text>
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
                <Text style={[styles.micro, { color: colors.textSubtle }]}>
                  Unrealized
                </Text>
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

            {portfolio.holdings.length === 0 ? (
              <Text style={[styles.caption, { color: colors.textSubtle, marginTop: spacing.md }]}>
                No holdings tracked yet.
              </Text>
            ) : (
              portfolio.holdings.slice(0, 12).map((h, idx) => (
                <Pressable
                  key={h.id}
                  onPress={() => openCostBasisModal(h)}
                  style={[
                    styles.holdingRow,
                    {
                      borderTopWidth: 1,
                      borderTopColor: idx === 0 ? colors.border : colors.borderSubtle,
                      marginTop: idx === 0 ? spacing.md : 0,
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
          </>
        ) : (
          <Text style={[styles.caption, { color: colors.textSubtle }]}>
            Unable to load investment portfolio.
          </Text>
        )}
      </View>

      {/* Recurring 90-day Low-Water Mark Summary */}
      <View
        style={[
          styles.card,
          { backgroundColor: colors.surface, borderColor: colors.border },
        ]}
      >
        <View style={styles.sectionHeader}>
          <CalendarClock size={18} color={colors.info} />
          <Text style={[styles.sectionTitle, { color: colors.text }]}>
            Recurring & 90-Day Forecast
          </Text>
        </View>
        {loading && !projection ? (
          <ActivityIndicator color={colors.primaryBright} style={{ marginVertical: 12 }} />
        ) : projection ? (
          <>
            <View style={styles.summaryRow}>
              <View style={styles.flex1}>
                <Text style={[styles.micro, { color: colors.textSubtle }]}>
                  30d Cash Proj.
                </Text>
                <Text
                  style={[styles.summaryVal, { color: colors.info }]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.68}
                >
                  {formatMoney(projection.projected_30d_cash_cents, 'USD', {
                    masked: privacyMask,
                  })}
                </Text>
              </View>
              <View style={styles.flex1}>
                <Text style={[styles.micro, { color: colors.textSubtle }]}>
                  90d Low-Water Mark
                </Text>
                <Text
                  style={[
                    styles.summaryVal,
                    {
                      color:
                        (lowWaterAccount?.lowest_balance_cents ?? 0) < 0
                          ? colors.danger
                          : colors.text,
                    },
                  ]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.68}
                >
                  {lowWaterAccount
                    ? formatMoney(lowWaterAccount.lowest_balance_cents, 'USD', {
                        masked: privacyMask,
                      })
                    : '—'}
                </Text>
              </View>
            </View>
            {lowWaterAccount ? (
              <Text style={[styles.caption, { color: colors.textMuted, marginTop: spacing.xs }]}>
                Lowest projected balance in {lowWaterAccount.account_name} on{' '}
                {lowWaterAccount.lowest_balance_date}.
              </Text>
            ) : null}
            {projection.upcoming_events.slice(0, 4).map((ev, idx) => (
              <View
                key={`${ev.rule_id}-${ev.due_date}`}
                style={[
                  styles.eventRow,
                  {
                    borderTopWidth: 1,
                    borderTopColor: idx === 0 ? colors.border : colors.borderSubtle,
                    marginTop: idx === 0 ? spacing.md : 0,
                  },
                ]}
              >
                <View style={styles.flex1}>
                  <Text style={[styles.bodyMed, { color: colors.text }]} numberOfLines={1}>
                    {ev.rule_name}
                  </Text>
                  <Text style={[styles.caption, { color: colors.textSubtle }]}>
                    {ev.due_date} · {ev.account_name}
                  </Text>
                </View>
                <Text
                  style={[
                    styles.amountText,
                    {
                      color:
                        ev.type === 'income' ? colors.primaryBright : colors.text,
                    },
                  ]}
                  numberOfLines={1}
                >
                  {formatMoney(ev.amount_cents, 'USD', { masked: privacyMask })}
                </Text>
              </View>
            ))}
          </>
        ) : (
          <Text style={[styles.caption, { color: colors.textSubtle }]}>
            No recurring projections available.
          </Text>
        )}
      </View>

      {/* Preferences & Security */}
      <View
        style={[
          styles.card,
          { backgroundColor: colors.surface, borderColor: colors.border },
        ]}
      >
        <Text style={[styles.sectionTitle, { color: colors.text, marginBottom: spacing.sm }]}>
          Settings & Privacy
        </Text>

        <View style={[styles.settingRow, { borderBottomColor: colors.borderSubtle }]}>
          <View style={styles.settingLeft}>
            {themeMode === 'dark' ? (
              <Moon size={18} color={colors.accent} />
            ) : (
              <Sun size={18} color={colors.warning} />
            )}
            <Text style={[styles.bodyMed, { color: colors.text }]}>Dark Mode</Text>
          </View>
          <Switch
            value={themeMode === 'dark'}
            onValueChange={(val) => void setThemeMode(val ? 'dark' : 'light')}
            ios_backgroundColor={colors.border}
            trackColor={{ false: colors.border, true: colors.primary }}
          />
        </View>

        <View style={[styles.settingRow, { borderBottomColor: colors.borderSubtle }]}>
          <View style={styles.settingLeft}>
            <Eye size={18} color={colors.info} />
            <Text style={[styles.bodyMed, { color: colors.text }]}>Privacy Mask (••••)</Text>
          </View>
          <Switch
            value={privacyMask}
            onValueChange={(val) => void setPrivacyMask(val)}
            ios_backgroundColor={colors.border}
            trackColor={{ false: colors.border, true: colors.primary }}
          />
        </View>

        <View style={[styles.settingRow, { borderBottomWidth: 0 }]}>
          <View style={[styles.settingLeft, styles.flex1]}>
            <Fingerprint size={18} color={colors.primaryBright} />
            <View style={styles.flex1}>
              <Text style={[styles.bodyMed, { color: colors.text }]}>
                Face ID / Biometric Lock
              </Text>
              {!biometricsAvailable ? (
                <Text style={[styles.micro, { color: colors.textSubtle }]}>
                  Device passcode fallback will be used
                </Text>
              ) : null}
            </View>
          </View>
          <Switch
            value={lockEnabled}
            onValueChange={(val) => void handleToggleLock(val)}
            ios_backgroundColor={colors.border}
            trackColor={{ false: colors.border, true: colors.primary }}
          />
        </View>
      </View>

      {/* Connected Devices */}
      <View
        style={[
          styles.card,
          { backgroundColor: colors.surface, borderColor: colors.border },
        ]}
      >
        <View style={styles.sectionHeader}>
          <Smartphone size={18} color={colors.primaryBright} />
          <Text style={[styles.sectionTitle, { color: colors.text }]}>
            Connected Mobile Devices
          </Text>
        </View>
        {devices.length === 0 ? (
          <Text style={[styles.caption, { color: colors.textSubtle }]}>
            No paired mobile devices reported.
          </Text>
        ) : (
          devices.map((dev, idx) => (
            <View
              key={dev.id}
              style={[
                styles.deviceRow,
                idx > 0 && { borderTopWidth: 1, borderTopColor: colors.borderSubtle },
              ]}
            >
              <View style={styles.flex1}>
                <View style={styles.deviceTitleRow}>
                  <Text style={[styles.bodyMed, { color: colors.text, flexShrink: 1 }]} numberOfLines={1}>
                    {dev.device_name}
                  </Text>
                  {dev.current ? (
                    <View
                      style={[
                        styles.currentBadge,
                        { backgroundColor: colors.primaryMuted },
                      ]}
                    >
                      <Text style={[styles.micro, { color: colors.primaryBright }]}>
                        This device
                      </Text>
                    </View>
                  ) : null}
                </View>
                <Text style={[styles.caption, { color: colors.textSubtle }]}>
                  {dev.platform.toUpperCase()} · Last used{' '}
                  {formatShortTimestamp(dev.last_used_at)}
                </Text>
              </View>
              <Pressable
                disabled={revokingId === dev.id}
                onPress={() => handleRevokeDevice(dev)}
                style={[styles.revokeBtn, { backgroundColor: colors.dangerMuted }]}
              >
                {revokingId === dev.id ? (
                  <ActivityIndicator size="small" color={colors.danger} />
                ) : (
                  <Trash2 size={16} color={colors.danger} />
                )}
              </Pressable>
            </View>
          ))
        )}
      </View>

      {/* Server & Account Actions */}
      <View
        style={[
          styles.card,
          { backgroundColor: colors.surface, borderColor: colors.border },
        ]}
      >
        <View style={styles.sectionHeader}>
          <Server size={18} color={colors.textMuted} />
          <Text style={[styles.sectionTitle, { color: colors.text }]}>Account & Server</Text>
        </View>
        <Text style={[styles.caption, { color: colors.textMuted }]}>
          Signed in as <Text style={{ color: colors.text }}>{user?.username ?? '—'}</Text>
        </Text>
        <Text style={[styles.caption, { color: colors.textSubtle, marginTop: 2 }]}>
          {serverURL ?? '—'}
          {serverMeta ? ` · API ${serverMeta.api_version}` : ''}
        </Text>

        <View style={styles.accountBtns}>
          <Pressable
            onPress={handleChangeServer}
            style={[styles.outlineBtn, { borderColor: colors.border }]}
          >
            <Text style={[styles.captionBold, { color: colors.textMuted }]}>
              Change Server
            </Text>
          </Pressable>
          <Pressable
            onPress={handleSignOut}
            style={[styles.signOutBtn, { backgroundColor: colors.dangerMuted }]}
          >
            <LogOut size={16} color={colors.danger} />
            <Text style={[styles.captionBold, { color: colors.danger }]}>Sign Out</Text>
          </Pressable>
        </View>
      </View>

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
    paddingBottom: spacing.xxxl,
    gap: spacing.md,
  },
  card: {
    borderRadius: radius.lg,
    borderWidth: 1,
    padding: spacing.lg,
  },
  sectionHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    marginBottom: spacing.md,
  },
  sectionHeaderRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
    marginBottom: spacing.md,
  },
  sectionHeaderTitleWrap: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    flex: 1,
    minWidth: 0,
  },
  sectionTitle: { ...typography.heading, flexShrink: 1 },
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
  bodyBold: { ...typography.bodyBold },
  amountText: { ...typography.bodyBold, ...tabularNums, flexShrink: 0 },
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
  eventRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingVertical: spacing.sm,
    gap: spacing.md,
  },
  settingRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingVertical: spacing.md,
    borderBottomWidth: 1,
    gap: spacing.md,
  },
  settingLeft: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
  },
  deviceRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingVertical: spacing.md,
    gap: spacing.md,
  },
  deviceTitleRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
  },
  currentBadge: {
    paddingHorizontal: 6,
    paddingVertical: 2,
    borderRadius: radius.full,
  },
  revokeBtn: {
    width: 36,
    height: 36,
    borderRadius: radius.md,
    alignItems: 'center',
    justifyContent: 'center',
  },
  accountBtns: {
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
  signOutBtn: {
    flex: 1,
    borderRadius: radius.md,
    height: 44,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: spacing.xs,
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
  saveBtn: {
    flex: 2,
    borderRadius: radius.md,
    height: 44,
    alignItems: 'center',
    justifyContent: 'center',
  },
  saveBtnText: { ...typography.captionBold, color: '#FFFFFF' },
  quoteBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    flexShrink: 0,
    gap: 5,
    paddingHorizontal: spacing.sm,
    paddingVertical: 5,
    borderRadius: radius.md,
    borderWidth: 1,
  },
  benchPill: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    paddingHorizontal: spacing.md,
    paddingVertical: 6,
    borderRadius: radius.full,
    borderWidth: 1,
    alignSelf: 'flex-start',
    marginTop: spacing.xs,
  },
});
