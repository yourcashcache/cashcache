import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  ActivityIndicator,
  Alert,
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
import { AlertTriangle, Pencil, Trash2, X } from 'lucide-react-native';
import {
  ASSET_CLASS_OPTIONS,
  formatMoney,
  formatPrice,
  formatShares,
  parseOptionalNonNegativeCents,
} from '@cashcache/core';
import type { HoldingDetail, HoldingView } from '@cashcache/core';
import { useAuth } from '@/context/AuthContext';
import { BalanceChart } from '@/components/BalanceChart';
import { radius, spacing, tabularNums, typography } from '@/theme';

const RANGES = ['1M', '3M', '6M', 'YTD', '1Y', 'ALL'] as const;
type DetailRange = (typeof RANGES)[number];
type ChartMode = 'price' | 'value' | 'gain';

interface HoldingDetailModalProps {
  target: { securityId?: string; ticker?: string; accountId?: string } | null;
  onClose: () => void;
  onUpdated: () => void;
}

export function HoldingDetailModal({ target, onClose, onUpdated }: HoldingDetailModalProps) {
  const { api, colors, privacyMask } = useAuth();
  const insets = useSafeAreaInsets();

  const [range, setRange] = useState<DetailRange>('1Y');
  const [chartMode, setChartMode] = useState<ChartMode>('value');
  const [detail, setDetail] = useState<HoldingDetail | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [editingER, setEditingER] = useState(false);
  const [erDraft, setErDraft] = useState('');
  const [erSaving, setErSaving] = useState(false);

  const [cbHolding, setCbHolding] = useState<HoldingView | null>(null);
  const [cbInput, setCbInput] = useState('');
  const [cbSaving, setCbSaving] = useState(false);

  const load = useCallback(
    async (nextRange: DetailRange) => {
      if (!target) return;
      setLoading(true);
      setError(null);
      try {
        const res = await api.getHoldingDetail({
          security_id: target.securityId,
          ticker: target.ticker,
          account_id: target.accountId,
          range: nextRange,
        });
        setDetail(res);
        setErDraft(res.expense_ratio_pct != null ? String(res.expense_ratio_pct) : '');
        if (
          res.snapshots.length < 2 &&
          (res.price_history?.length ?? 0) >= 2 &&
          chartMode === 'value'
        ) {
          setChartMode('price');
        }
      } catch (e) {
        setError(e instanceof Error ? e.message : 'Unable to load holding details.');
      } finally {
        setLoading(false);
      }
    },
    [api, target, chartMode]
  );

  useEffect(() => {
    if (target) {
      setEditingER(false);
      setCbHolding(null);
      void load(range);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [target]);

  const chartPoints = useMemo(() => {
    if (!detail) return [];
    if (chartMode === 'price') {
      const mkt = detail.price_history ?? [];
      if (mkt.length >= 2) {
        return mkt.map((p) => ({
          date: p.date,
          valueCents: Math.round(((p.adj_close_micros ?? p.close_micros) / 1_000_000) * 100),
        }));
      }
      return detail.snapshots.map((s) => ({
        date: s.date,
        valueCents: Math.round((s.price_micros / 1_000_000) * 100),
      }));
    }
    if (chartMode === 'gain') {
      return detail.snapshots.map((s) => ({
        date: s.date,
        valueCents: s.unrealized_gain_cents ?? 0,
      }));
    }
    return detail.snapshots.map((s) => ({
      date: s.date,
      valueCents: s.market_value_cents,
    }));
  }, [detail, chartMode]);

  const handleAssetClass = async (assetClass: string) => {
    if (!detail) return;
    try {
      await api.updateSecurity(detail.security_id, { asset_class: assetClass });
      onUpdated();
      await load(range);
    } catch (e) {
      Alert.alert('Update Failed', e instanceof Error ? e.message : 'Failed to update class.');
    }
  };

  const handleSaveER = async (clear = false) => {
    if (!detail) return;
    let val: number | null = null;
    if (!clear) {
      const num = Number(erDraft.trim());
      if (!erDraft.trim() || !Number.isFinite(num) || num < 0 || num > 5) {
        Alert.alert('Invalid Ratio', 'Enter an expense ratio between 0% and 5%.');
        return;
      }
      val = num;
    }
    setErSaving(true);
    try {
      await api.setExpenseRatioOverride({
        security_id: detail.security_id,
        ticker: detail.ticker || undefined,
        expense_ratio_pct: val,
      });
      setEditingER(false);
      onUpdated();
      await load(range);
    } catch (e) {
      Alert.alert('Save Failed', e instanceof Error ? e.message : 'Unable to save ratio.');
    } finally {
      setErSaving(false);
    }
  };

  const openCB = (h: HoldingView) => {
    setCbHolding(h);
    setCbInput(h.cost_basis_cents != null ? (h.cost_basis_cents / 100).toFixed(2) : '');
  };

  const handleSaveCB = async (clear = false) => {
    if (!cbHolding) return;
    let cents: number | null = null;
    if (!clear) {
      const parsed = parseOptionalNonNegativeCents(cbInput);
      if (!parsed.ok) {
        Alert.alert('Invalid Amount', parsed.error);
        return;
      }
      cents = parsed.cents;
    }
    setCbSaving(true);
    try {
      await api.setCostBasisOverride({
        account_id: cbHolding.account_id,
        security_id: cbHolding.security_id,
        cost_basis_cents: cents,
      });
      setCbHolding(null);
      onUpdated();
      await load(range);
    } catch (e) {
      Alert.alert('Save Failed', e instanceof Error ? e.message : 'Failed to save cost basis.');
    } finally {
      setCbSaving(false);
    }
  };

  const handleDeleteManual = (h: HoldingView) => {
    Alert.alert('Remove Holding', `Delete manual snapshot for ${h.ticker || h.security_name}?`, [
      { text: 'Cancel', style: 'cancel' },
      {
        text: 'Remove',
        style: 'destructive',
        onPress: async () => {
          try {
            await api.deleteHolding(h.id);
            onUpdated();
            onClose();
          } catch (e) {
            Alert.alert('Delete Failed', e instanceof Error ? e.message : 'Unable to remove.');
          }
        },
      },
    ]);
  };

  const subtypeColor = (sub: string) => {
    switch (sub.toLowerCase()) {
      case 'buy':
        return { bg: colors.primaryMuted, fg: colors.primaryBright };
      case 'sell':
        return { bg: colors.dangerMuted, fg: colors.danger };
      case 'dividend':
      case 'interest':
        return { bg: colors.infoMuted, fg: colors.info };
      case 'fee':
      case 'tax':
        return { bg: colors.warningMuted, fg: colors.warning };
      default:
        return { bg: colors.surfaceAlt, fg: colors.textMuted };
    }
  };

  if (!target) return null;

  return (
    <Modal visible={Boolean(target)} transparent animationType="slide" onRequestClose={onClose}>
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
          <View style={[styles.header, { borderBottomColor: colors.borderSubtle }]}>
            <View style={styles.flex1}>
              <View style={styles.titleRow}>
                {detail?.ticker || target.ticker ? (
                  <View style={[styles.tickerPill, { backgroundColor: colors.primaryMuted }]}>
                    <Text style={[styles.tickerText, { color: colors.primaryBright }]}>
                      {detail?.ticker || target.ticker}
                    </Text>
                  </View>
                ) : null}
                <Text style={[styles.title, { color: colors.text }]} numberOfLines={1}>
                  {detail?.security_name ?? 'Holding Details'}
                </Text>
              </View>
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
            {loading && !detail ? (
              <ActivityIndicator color={colors.primaryBright} style={{ marginVertical: 48 }} />
            ) : error && !detail ? (
              <View style={[styles.alertBox, { backgroundColor: colors.dangerMuted, borderColor: colors.danger }]}>
                <Text style={[styles.caption, { color: colors.danger }]}>{error}</Text>
              </View>
            ) : detail ? (
              <>
                {detail.wash_sale_risk ? (
                  <View
                    style={[
                      styles.alertBox,
                      {
                        backgroundColor: detail.wash_sale_in_ira
                          ? colors.dangerMuted
                          : colors.warningMuted,
                        borderColor: detail.wash_sale_in_ira ? colors.danger : colors.warning,
                      },
                    ]}
                  >
                    <AlertTriangle
                      size={16}
                      color={detail.wash_sale_in_ira ? colors.danger : colors.warning}
                    />
                    <View style={styles.flex1}>
                      <Text
                        style={[
                          styles.captionBold,
                          { color: detail.wash_sale_in_ira ? colors.danger : colors.warning },
                        ]}
                      >
                        {detail.wash_sale_in_ira
                          ? 'IRA Wash-Sale Warning'
                          : '30-Day Wash-Sale Window'}
                      </Text>
                      {detail.wash_sale_details ? (
                        <Text style={[styles.micro, { color: colors.textMuted, marginTop: 2 }]}>
                          {detail.wash_sale_details}
                        </Text>
                      ) : null}
                    </View>
                  </View>
                ) : null}

                {/* Asset class & Expense Ratio row */}
                <ScrollView
                  horizontal
                  style={styles.chipScroll}
                  showsHorizontalScrollIndicator={false}
                  contentContainerStyle={styles.chipRow}
                >
                  {ASSET_CLASS_OPTIONS.map((opt) => {
                    const active = detail.asset_class === opt.value;
                    return (
                      <Pressable
                        key={opt.value}
                        onPress={() => void handleAssetClass(opt.value)}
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
                          {opt.label}
                        </Text>
                      </Pressable>
                    );
                  })}
                  <Pressable
                    onPress={() => setEditingER((v) => !v)}
                    style={[
                      styles.chip,
                      { backgroundColor: colors.inputBg, borderColor: colors.border },
                    ]}
                  >
                    <Pencil size={11} color={colors.textMuted} />
                    <Text style={[styles.micro, { color: colors.text }]}>
                      ER:{' '}
                      {detail.expense_ratio_pct != null
                        ? `${detail.expense_ratio_pct.toFixed(2)}%`
                        : 'Set'}
                    </Text>
                  </Pressable>
                </ScrollView>

                {editingER ? (
                  <View style={[styles.inlineBox, { backgroundColor: colors.surfaceAlt, borderColor: colors.border }]}>
                    <TextInput
                      style={[
                        styles.erInput,
                        { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                      ]}
                      placeholder="0.03"
                      placeholderTextColor={colors.textSubtle}
                      keyboardType="decimal-pad"
                      keyboardAppearance={colors.mode}
                      value={erDraft}
                      onChangeText={setErDraft}
                    />
                    <Pressable
                      disabled={erSaving}
                      onPress={() => void handleSaveER(false)}
                      style={[styles.smallBtn, { backgroundColor: colors.primary }]}
                    >
                      <Text style={styles.smallBtnText}>Save</Text>
                    </Pressable>
                    {detail.expense_ratio_source === 'override' ? (
                      <Pressable
                        disabled={erSaving}
                        onPress={() => void handleSaveER(true)}
                        style={[styles.smallBtnOutline, { borderColor: colors.border }]}
                      >
                        <Text style={[styles.micro, { color: colors.textMuted }]}>Clear</Text>
                      </Pressable>
                    ) : null}
                  </View>
                ) : null}

                {/* Chart Controls */}
                <View style={styles.segRow}>
                  {(['price', 'value', 'gain'] as const).map((m) => {
                    const active = chartMode === m;
                    return (
                      <Pressable
                        key={m}
                        onPress={() => setChartMode(m)}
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
                            { color: active ? '#FFFFFF' : colors.textMuted },
                          ]}
                        >
                          {m === 'price' ? 'Price' : m === 'value' ? 'Value' : 'Gain'}
                        </Text>
                      </Pressable>
                    );
                  })}
                </View>

                <View style={styles.segRow}>
                  {RANGES.map((r) => {
                    const active = range === r;
                    return (
                      <Pressable
                        key={r}
                        onPress={() => {
                          setRange(r);
                          void load(r);
                        }}
                        style={[
                          styles.segBtn,
                          {
                            backgroundColor: active ? colors.surfaceAlt : 'transparent',
                            borderColor: active ? colors.border : colors.borderSubtle,
                          },
                        ]}
                      >
                        <Text
                          style={[
                            styles.micro,
                            { color: active ? colors.text : colors.textSubtle },
                          ]}
                        >
                          {r}
                        </Text>
                      </Pressable>
                    );
                  })}
                </View>

                <BalanceChart
                  points={chartPoints}
                  colors={colors}
                  height={165}
                  masked={chartMode === 'price' ? false : privacyMask}
                  strokeColor={chartMode === 'price' ? colors.info : colors.primaryBright}
                />

                {/* 4-Card KPI Grid */}
                <View style={styles.kpiGrid}>
                  <View style={[styles.kpiCard, { backgroundColor: colors.surfaceAlt }]}>
                    <Text style={[styles.micro, { color: colors.textSubtle }]}>Market Value</Text>
                    <Text style={[styles.kpiVal, { color: colors.text }]} numberOfLines={1} adjustsFontSizeToFit minimumFontScale={0.68}>
                      {formatMoney(detail.market_value_cents, 'USD', { masked: privacyMask })}
                    </Text>
                    <Text style={[styles.micro, { color: colors.textSubtle }]}>
                      {detail.portfolio_weight_pct.toFixed(1)}% weight
                    </Text>
                  </View>
                  <View style={[styles.kpiCard, { backgroundColor: colors.surfaceAlt }]}>
                    <Text style={[styles.micro, { color: colors.textSubtle }]}>Price / Avg</Text>
                    <Text style={[styles.kpiVal, { color: colors.text }]} numberOfLines={1} adjustsFontSizeToFit minimumFontScale={0.68}>
                      {formatPrice(detail.price_micros, { masked: privacyMask })}
                    </Text>
                    <Text style={[styles.micro, { color: colors.textSubtle }]} numberOfLines={1}>
                      {detail.cost_basis_cents != null
                        ? `Avg ${formatPrice(detail.avg_cost_per_share_micros, { masked: privacyMask })}`
                        : 'Basis missing'}
                    </Text>
                  </View>
                  <View style={[styles.kpiCard, { backgroundColor: colors.surfaceAlt }]}>
                    <Text style={[styles.micro, { color: colors.textSubtle }]}>Total Return</Text>
                    <Text
                      style={[
                        styles.kpiVal,
                        {
                          color:
                            detail.total_return_cents == null
                              ? colors.textSubtle
                              : detail.total_return_cents >= 0
                                ? colors.primaryBright
                                : colors.danger,
                        },
                      ]}
                      numberOfLines={1}
                      adjustsFontSizeToFit
                      minimumFontScale={0.68}
                    >
                      {detail.total_return_cents != null
                        ? formatMoney(detail.total_return_cents, 'USD', { masked: privacyMask })
                        : '—'}
                    </Text>
                    <Text style={[styles.micro, { color: colors.textSubtle }]}>
                      Gain + Div − Fee
                    </Text>
                  </View>
                  <View style={[styles.kpiCard, { backgroundColor: colors.surfaceAlt }]}>
                    <Text style={[styles.micro, { color: colors.textSubtle }]}>12M Income</Text>
                    <Text style={[styles.kpiVal, { color: colors.info }]} numberOfLines={1} adjustsFontSizeToFit minimumFontScale={0.68}>
                      {formatMoney(detail.trailing_12m_div_cents, 'USD', { masked: privacyMask })}
                    </Text>
                    <Text style={[styles.micro, { color: colors.textSubtle }]} numberOfLines={1}>
                      Yield {detail.trailing_yield_pct.toFixed(2)}%
                    </Text>
                  </View>
                </View>

                {/* Account Breakdown */}
                <Text style={[styles.sectionHeading, { color: colors.text }]}>
                  Accounts ({detail.account_breakdown.length})
                </Text>
                {detail.account_breakdown.map((h) => (
                  <View
                    key={h.id}
                    style={[styles.accRow, { borderColor: colors.borderSubtle }]}
                  >
                    <View style={styles.flex1}>
                      <Text style={[styles.captionBold, { color: colors.text }]} numberOfLines={1}>
                        {h.account_name}
                      </Text>
                      <Text style={[styles.micro, { color: colors.textSubtle }]}>
                        {formatShares(h.quantity_micros, detail?.security_type)}{' '}
                        {detail?.security_type === 'crypto' ? 'units' : detail?.security_type === 'commodity' ? 'oz' : 'sh'} · Basis{' '}
                        {h.cost_basis_cents != null
                          ? formatMoney(h.cost_basis_cents, 'USD', { masked: privacyMask })
                          : 'Missing'}
                      </Text>
                    </View>
                    <View style={styles.accActions}>
                      <Pressable
                        onPress={() => openCB(h)}
                        style={[styles.smallBtnOutline, { borderColor: colors.border }]}
                      >
                        <Text style={[styles.micro, { color: colors.primaryBright }]}>Basis</Text>
                      </Pressable>
                      {h.source === 'manual' ? (
                        <Pressable
                          onPress={() => handleDeleteManual(h)}
                          style={[styles.delBtn, { backgroundColor: colors.dangerMuted }]}
                        >
                          <Trash2 size={13} color={colors.danger} />
                        </Pressable>
                      ) : null}
                    </View>
                  </View>
                ))}

                {cbHolding ? (
                  <View style={[styles.inlineBox, { backgroundColor: colors.surfaceAlt, borderColor: colors.primary, marginTop: spacing.sm }]}>
                    <View style={styles.flex1}>
                      <Text style={[styles.micro, { color: colors.textMuted, marginBottom: 4 }]}>
                        Cost Basis ($) for {cbHolding.account_name} (0 allowed)
                      </Text>
                      <TextInput
                        style={[
                          styles.erInput,
                          { width: '100%', backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text },
                        ]}
                        placeholder="0 or 12500.00"
                        placeholderTextColor={colors.textSubtle}
                        keyboardType="decimal-pad"
                        keyboardAppearance={colors.mode}
                        value={cbInput}
                        onChangeText={setCbInput}
                      />
                    </View>
                    <Pressable
                      disabled={cbSaving}
                      onPress={() => void handleSaveCB(false)}
                      style={[styles.smallBtn, { backgroundColor: colors.primary }]}
                    >
                      <Text style={styles.smallBtnText}>Save</Text>
                    </Pressable>
                    <Pressable
                      disabled={cbSaving}
                      onPress={() => void handleSaveCB(true)}
                      style={[styles.smallBtnOutline, { borderColor: colors.border }]}
                    >
                      <Text style={[styles.micro, { color: colors.textMuted }]}>Clear</Text>
                    </Pressable>
                  </View>
                ) : null}

                {/* Period Activity */}
                <Text style={[styles.sectionHeading, { color: colors.text, marginTop: spacing.lg }]}>
                  Activity ({range})
                </Text>
                {detail.activity.length === 0 ? (
                  <Text style={[styles.caption, { color: colors.textSubtle }]}>
                    No activity recorded in {range}.
                  </Text>
                ) : (
                  detail.activity.slice(0, 20).map((act) => {
                    const badge = subtypeColor(act.subtype);
                    const meta: string[] = [];
                    if (act.quantity_micros !== 0) {
                      meta.push(`${formatShares(Math.abs(act.quantity_micros))} sh`);
                    }
                    if (act.price_micros > 0) {
                      meta.push(`@ ${formatPrice(act.price_micros, { masked: privacyMask })}`);
                    }
                    if (act.fees_cents > 0) {
                      meta.push(`Fee ${formatMoney(act.fees_cents, 'USD', { masked: privacyMask })}`);
                    }
                    return (
                      <View
                        key={act.id}
                        style={[styles.actRow, { borderBottomColor: colors.borderSubtle }]}
                      >
                        <View style={styles.flex1}>
                          <View style={styles.titleRow}>
                            <View style={[styles.subBadge, { backgroundColor: badge.bg }]}>
                              <Text style={[styles.subBadgeText, { color: badge.fg }]}>
                                {act.subtype.toUpperCase()}
                              </Text>
                            </View>
                            <Text style={[styles.captionBold, { color: colors.text, flexShrink: 1 }]} numberOfLines={1}>
                              {act.description}
                            </Text>
                          </View>
                          <Text style={[styles.micro, { color: colors.textSubtle, marginTop: 2 }]} numberOfLines={1}>
                            {act.date} · {act.account_name}
                            {meta.length > 0 ? ` · ${meta.join(' ')}` : ''}
                          </Text>
                        </View>
                        <Text style={[styles.captionBold, { color: badge.fg, ...tabularNums, flexShrink: 0 }]}>
                          {formatMoney(act.amount_cents, act.currency, { masked: privacyMask })}
                        </Text>
                      </View>
                    );
                  })
                )}
              </>
            ) : null}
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
    borderBottomWidth: 1,
    gap: spacing.sm,
  },
  titleRow: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  tickerPill: { paddingHorizontal: 7, paddingVertical: 2, borderRadius: 6, flexShrink: 0 },
  tickerText: { fontSize: 11, fontWeight: '700' },
  title: { ...typography.heading, flexShrink: 1 },
  closeBtn: {
    width: 32,
    height: 32,
    borderRadius: radius.full,
    alignItems: 'center',
    justifyContent: 'center',
    flexShrink: 0,
  },
  scroll: { flexShrink: 1 },
  content: { padding: spacing.lg, gap: spacing.sm },
  alertBox: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: spacing.sm,
    padding: spacing.md,
    borderRadius: radius.md,
    borderWidth: 1,
  },
  chipScroll: { flexGrow: 0, marginTop: spacing.xs },
  chipRow: { gap: spacing.xs + 2 },
  chip: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 4,
    paddingHorizontal: spacing.md,
    paddingVertical: 6,
    borderRadius: radius.full,
    borderWidth: 1,
  },
  inlineBox: {
    flexDirection: 'row',
    alignItems: 'flex-end',
    gap: spacing.sm,
    padding: spacing.md,
    borderRadius: radius.md,
    borderWidth: 1,
  },
  erInput: {
    width: 90,
    height: 38,
    borderWidth: 1,
    borderRadius: radius.sm,
    paddingHorizontal: spacing.sm,
    paddingVertical: 0,
    ...typography.caption,
    ...tabularNums,
  },
  smallBtn: {
    height: 38,
    paddingHorizontal: spacing.md,
    borderRadius: radius.sm,
    alignItems: 'center',
    justifyContent: 'center',
  },
  smallBtnText: { ...typography.micro, color: '#FFFFFF' },
  smallBtnOutline: {
    height: 32,
    paddingHorizontal: spacing.sm + 2,
    borderRadius: radius.sm,
    borderWidth: 1,
    alignItems: 'center',
    justifyContent: 'center',
  },
  delBtn: {
    width: 32,
    height: 32,
    borderRadius: radius.sm,
    alignItems: 'center',
    justifyContent: 'center',
  },
  segRow: { flexDirection: 'row', gap: 6 },
  segBtn: {
    flex: 1,
    paddingVertical: 6,
    borderRadius: radius.sm,
    borderWidth: 1,
    alignItems: 'center',
  },
  kpiGrid: { flexDirection: 'row', flexWrap: 'wrap', gap: spacing.sm, marginTop: spacing.xs },
  kpiCard: { width: '48.5%', flexGrow: 1, borderRadius: radius.md, padding: spacing.md },
  kpiVal: { ...typography.bodyBold, ...tabularNums, marginTop: 2 },
  sectionHeading: { ...typography.captionBold, marginTop: spacing.md, marginBottom: 2 },
  accRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
    paddingVertical: spacing.sm,
    borderBottomWidth: 1,
  },
  accActions: { flexDirection: 'row', alignItems: 'center', gap: 6, flexShrink: 0 },
  actRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
    paddingVertical: spacing.sm,
    borderBottomWidth: 1,
  },
  subBadge: { paddingHorizontal: 5, paddingVertical: 1.5, borderRadius: 4, flexShrink: 0 },
  subBadgeText: { fontSize: 9, fontWeight: '700' },
  flex1: { flex: 1, minWidth: 0 },
  caption: { ...typography.caption },
  captionBold: { ...typography.captionBold },
  micro: { ...typography.micro },
});
