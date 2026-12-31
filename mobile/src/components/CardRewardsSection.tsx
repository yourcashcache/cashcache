import React, { useCallback, useEffect, useState } from 'react';
import {
  ActivityIndicator,
  Modal,
  Pressable,
  ScrollView,
  StyleSheet,
  Switch,
  Text,
  TextInput,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import {
  CreditCard,
  Pencil,
  RotateCcw,
  Sparkles,
  X,
} from 'lucide-react-native';
import { formatMoney } from '@cashcache/core';
import type {
  CardProfile,
  CardRewardsCatalog,
  CardSummary,
  RewardsReport,
} from '@cashcache/core';
import { useAuth } from '@/context/AuthContext';
import { radius, spacing, tabularNums, typography } from '@/theme';

const REWARD_RANGES: Array<{ key: '90d' | 'ytd' | '12m'; label: string }> = [
  { key: '90d', label: '90D' },
  { key: 'ytd', label: 'YTD' },
  { key: '12m', label: '12M' },
];

function formatRate(rate: number, currency: string): string {
  const clean = Number.isInteger(rate) ? String(rate) : rate.toFixed(1);
  return currency === 'cashback' ? `${clean}%` : `${clean}x`;
}

export function CardRewardsSection() {
  const { api, colors, privacyMask } = useAuth();
  const insets = useSafeAreaInsets();

  const [range, setRange] = useState<'90d' | 'ytd' | '12m'>('90d');
  const [report, setReport] = useState<RewardsReport | null>(null);
  const [catalog, setCatalog] = useState<CardRewardsCatalog | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  // Configure Card modal state
  const [editing, setEditing] = useState<CardSummary | null>(null);
  const [selectedPresetId, setSelectedPresetId] = useState('');
  const [draftName, setDraftName] = useState('');
  const [draftIssuer, setDraftIssuer] = useState('');
  const [draftCurrency, setDraftCurrency] = useState<'cashback' | 'points' | 'miles'>('cashback');
  const [draftBaseRate, setDraftBaseRate] = useState('1');
  const [draftPointValue, setDraftPointValue] = useState('1');
  const [draftAnnualFee, setDraftAnnualFee] = useState('0');
  const [draftExcluded, setDraftExcluded] = useState(false);
  const [saving, setSaving] = useState(false);
  const [modalError, setModalError] = useState<string | null>(null);

  const load = useCallback(
    async (nextRange = range) => {
      setLoading(true);
      setError(null);
      try {
        const [rep, cat] = await Promise.all([
          api.getCardRewardsReport(nextRange),
          catalog ? Promise.resolve(catalog) : api.getCardRewardsCatalog(),
        ]);
        setReport(rep);
        setCatalog(cat);
      } catch (e) {
        setError(e instanceof Error ? e.message : 'Unable to load card rewards.');
      } finally {
        setLoading(false);
      }
    },
    [api, catalog, range]
  );

  useEffect(() => {
    void load(range);
  }, [range]);

  const openEdit = (cs: CardSummary) => {
    setEditing(cs);
    setSelectedPresetId(cs.profile.catalog_id ?? '');
    setDraftName(cs.profile.card_name);
    setDraftIssuer(cs.profile.issuer ?? '');
    setDraftCurrency(cs.profile.currency);
    setDraftBaseRate(String(cs.profile.base_rate ?? 1));
    setDraftPointValue(String(cs.profile.point_value_cents ?? 1));
    setDraftAnnualFee(String((cs.profile.annual_fee_cents ?? 0) / 100));
    setDraftExcluded(Boolean(cs.profile.excluded));
    setModalError(null);
  };

  const applyPreset = (id: string) => {
    setSelectedPresetId(id);
    const found = catalog?.cards.find((c) => c.id === id);
    if (!found) return;
    setDraftName(found.name);
    setDraftIssuer(found.issuer);
    setDraftCurrency(found.currency);
    setDraftBaseRate(String(found.base_rate));
    setDraftPointValue(String(found.default_point_value_cents));
    setDraftAnnualFee(String(found.annual_fee_cents / 100));
  };

  const handleSave = async () => {
    if (!editing) return;
    setSaving(true);
    setModalError(null);
    try {
      const preset = catalog?.cards.find((c) => c.id === selectedPresetId);
      const profile: Partial<CardProfile> = {
        catalog_id: selectedPresetId || undefined,
        card_name: draftName.trim() || editing.account_name,
        issuer: draftIssuer.trim(),
        currency: draftCurrency,
        base_rate: Math.max(0, parseFloat(draftBaseRate) || 0),
        point_value_cents: Math.max(0.1, parseFloat(draftPointValue) || 1),
        annual_fee_cents: Math.max(0, Math.round((parseFloat(draftAnnualFee) || 0) * 100)),
        excluded: draftExcluded,
        rules: preset ? preset.rules : editing.profile.rules,
      };
      await api.saveCardRewardsProfile(editing.account_id, profile);
      setEditing(null);
      await load(range);
    } catch (e) {
      setModalError(e instanceof Error ? e.message : 'Unable to save card profile.');
    } finally {
      setSaving(false);
    }
  };

  const handleReset = async () => {
    if (!editing) return;
    setSaving(true);
    setModalError(null);
    try {
      await api.resetCardRewardsProfile(editing.account_id);
      setEditing(null);
      await load(range);
    } catch (e) {
      setModalError(e instanceof Error ? e.message : 'Unable to reset card profile.');
    } finally {
      setSaving(false);
    }
  };

  return (
    <View style={styles.container}>
      {/* Range pills */}
      <View style={styles.headerRow}>
        <View style={styles.titleWithIcon}>
          <CreditCard size={17} color={colors.primaryBright} />
          <Text style={[styles.sectionTitle, { color: colors.text }]} numberOfLines={1}>
            Card Rewards
          </Text>
        </View>
        <View
          style={[
            styles.rangeRow,
            { backgroundColor: colors.surface, borderColor: colors.borderSubtle },
          ]}
        >
          {REWARD_RANGES.map((opt) => {
            const active = range === opt.key;
            return (
              <Pressable
                key={opt.key}
                onPress={() => setRange(opt.key)}
                style={[
                  styles.rangePill,
                  active ? { backgroundColor: colors.primary } : null,
                ]}
              >
                <Text
                  style={[
                    styles.rangePillText,
                    { color: active ? '#FFFFFF' : colors.textMuted },
                  ]}
                >
                  {opt.label}
                </Text>
              </Pressable>
            );
          })}
        </View>
      </View>

      {error ? (
        <View
          style={[
            styles.card,
            { backgroundColor: colors.dangerMuted, borderColor: colors.danger },
          ]}
        >
          <Text style={[styles.caption, { color: colors.danger }]}>{error}</Text>
        </View>
      ) : null}

      {loading && !report ? (
        <View style={styles.loaderWrap}>
          <ActivityIndicator size="large" color={colors.primary} />
        </View>
      ) : report ? (
        <>
          {/* Summary KPIs */}
          <View style={styles.kpiGrid}>
            <View
              style={[
                styles.kpiCard,
                { backgroundColor: colors.surface, borderColor: colors.borderSubtle },
              ]}
            >
              <Text style={[styles.micro, { color: colors.textSubtle }]}>Est. Earned</Text>
              <Text
                style={[styles.kpiValue, { color: colors.primaryBright }]}
                numberOfLines={1}
                adjustsFontSizeToFit
                minimumFontScale={0.7}
              >
                {formatMoney(report.summary.estimated_rewards_cents, 'USD', { masked: privacyMask })}
              </Text>
              <Text style={[styles.micro, { color: colors.textMuted }]}>
                {report.summary.avg_effective_return_pct.toFixed(2)}% avg
              </Text>
            </View>
            <View
              style={[
                styles.kpiCard,
                { backgroundColor: colors.surface, borderColor: colors.borderSubtle },
              ]}
            >
              <Text style={[styles.micro, { color: colors.textSubtle }]}>Missed</Text>
              <Text
                style={[
                  styles.kpiValue,
                  {
                    color:
                      report.summary.missed_rewards_cents > 0 ? colors.warning : colors.text,
                  },
                ]}
                numberOfLines={1}
                adjustsFontSizeToFit
                minimumFontScale={0.7}
              >
                {formatMoney(report.summary.missed_rewards_cents, 'USD', { masked: privacyMask })}
              </Text>
              <Text style={[styles.micro, { color: colors.textMuted }]}>
                Opt {formatMoney(report.summary.optimal_rewards_cents, 'USD', { masked: privacyMask })}
              </Text>
            </View>
            <View
              style={[
                styles.kpiCard,
                { backgroundColor: colors.surface, borderColor: colors.borderSubtle },
              ]}
            >
              <Text style={[styles.micro, { color: colors.textSubtle }]}>Actual Inflows</Text>
              <Text
                style={[styles.kpiValue, { color: colors.info }]}
                numberOfLines={1}
                adjustsFontSizeToFit
                minimumFontScale={0.7}
              >
                {formatMoney(report.summary.actual_cashback_inflows_cents, 'USD', {
                  masked: privacyMask,
                })}
              </Text>
              <Text style={[styles.micro, { color: colors.textMuted }]}>Cash Back ledger</Text>
            </View>
            <View
              style={[
                styles.kpiCard,
                { backgroundColor: colors.surface, borderColor: colors.borderSubtle },
              ]}
            >
              <Text style={[styles.micro, { color: colors.textSubtle }]}>Annual Fees</Text>
              <Text
                style={[styles.kpiValue, { color: colors.text }]}
                numberOfLines={1}
                adjustsFontSizeToFit
                minimumFontScale={0.7}
              >
                {formatMoney(report.summary.total_annual_fees_cents, 'USD', { masked: privacyMask })}
              </Text>
              <Text style={[styles.micro, { color: colors.textMuted }]}>
                {report.summary.active_card_count} active
              </Text>
            </View>
          </View>

          {report.cards.length === 0 ? (
            <View
              style={[
                styles.card,
                { backgroundColor: colors.surface, borderColor: colors.borderSubtle },
              ]}
            >
              <Text style={[styles.caption, { color: colors.textMuted }]}>
                No credit card accounts found. Link or add a credit card to evaluate rewards.
              </Text>
            </View>
          ) : (
            <>
              {/* Best Card to Use */}
              <View
                style={[
                  styles.card,
                  { backgroundColor: colors.surface, borderColor: colors.borderSubtle },
                ]}
              >
                <View style={styles.cardHeader}>
                  <Sparkles size={16} color={colors.primaryBright} />
                  <Text style={[styles.cardTitle, { color: colors.text }]}>
                    Best Card to Use
                  </Text>
                </View>
                <View style={styles.cheatGrid}>
                  {report.best_card_by_category.map((b) => (
                    <View
                      key={b.category}
                      style={[
                        styles.cheatTile,
                        { backgroundColor: colors.bgElevated, borderColor: colors.borderSubtle },
                      ]}
                    >
                      <Text style={[styles.micro, { color: colors.textSubtle }]} numberOfLines={1}>
                        {b.category}
                      </Text>
                      <Text style={[styles.bodyBold, { color: colors.text }]} numberOfLines={1}>
                        {b.card_name}
                      </Text>
                      <Text style={[styles.captionBold, { color: colors.primaryBright }]}>
                        {formatRate(b.rate, b.currency)}
                        {b.currency !== 'cashback' ? ` (${b.effective_pct.toFixed(1)}%)` : ''}
                      </Text>
                    </View>
                  ))}
                </View>
              </View>

              {/* Spend-Cap Tracker */}
              {report.cap_progress.length > 0 ? (
                <View
                  style={[
                    styles.card,
                    { backgroundColor: colors.surface, borderColor: colors.borderSubtle },
                  ]}
                >
                  <Text style={[styles.cardTitle, { color: colors.text, marginBottom: spacing.sm }]}>
                    Spend-Cap Progress
                  </Text>
                  {report.cap_progress.map((cp, idx) => (
                    <View
                      key={`${cp.account_id}-${cp.label}-${cp.period_key}`}
                      style={[
                        styles.listRowBlock,
                        idx > 0 && { borderTopWidth: 1, borderTopColor: colors.borderSubtle },
                      ]}
                    >
                      <View style={styles.rowBetween}>
                        <Text
                          style={[styles.bodyBold, { color: colors.text, flex: 1 }]}
                          numberOfLines={1}
                        >
                          {cp.card_name} · {cp.label}
                        </Text>
                        <Text
                          style={[
                            styles.captionBold,
                            { color: cp.used_pct >= 90 ? colors.warning : colors.primaryBright },
                          ]}
                        >
                          {cp.used_pct.toFixed(0)}%
                        </Text>
                      </View>
                      <View style={[styles.track, { backgroundColor: colors.surfaceAlt }]}>
                        <View
                          style={[
                            styles.fill,
                            {
                              width: `${Math.min(100, cp.used_pct)}%`,
                              backgroundColor:
                                cp.used_pct >= 100
                                  ? colors.danger
                                  : cp.used_pct >= 80
                                    ? colors.warning
                                    : colors.primary,
                            },
                          ]}
                        />
                      </View>
                      <Text style={[styles.micro, { color: colors.textMuted }]}>
                        {formatMoney(cp.spent_cents, 'USD', { masked: privacyMask })} /{' '}
                        {formatMoney(cp.cap_cents, 'USD', { masked: privacyMask })} ·{' '}
                        {cp.cap_period} ({cp.period_key})
                      </Text>
                    </View>
                  ))}
                </View>
              ) : null}

              {/* Missed Rewards by Category */}
              {report.missed_by_category.length > 0 ? (
                <View
                  style={[
                    styles.card,
                    { backgroundColor: colors.surface, borderColor: colors.borderSubtle },
                  ]}
                >
                  <Text style={[styles.cardTitle, { color: colors.text, marginBottom: spacing.sm }]}>
                    Missed Rewards by Category
                  </Text>
                  {report.missed_by_category.map((row, idx) => (
                    <View
                      key={row.category}
                      style={[
                        styles.rowBetween,
                        styles.listRowPad,
                        idx > 0 && { borderTopWidth: 1, borderTopColor: colors.borderSubtle },
                      ]}
                    >
                      <View style={styles.flex1}>
                        <Text style={[styles.bodyBold, { color: colors.text }]} numberOfLines={1}>
                          {row.category}
                        </Text>
                        <Text style={[styles.micro, { color: colors.textMuted }]} numberOfLines={1}>
                          Use {row.best_card_name}
                        </Text>
                      </View>
                      <Text style={[styles.bodyBold, { color: colors.warning }]}>
                        -{formatMoney(row.missed_cents, 'USD', { masked: privacyMask })}
                      </Text>
                    </View>
                  ))}
                </View>
              ) : null}

              {/* Your Cards & ROI */}
              <View
                style={[
                  styles.card,
                  { backgroundColor: colors.surface, borderColor: colors.borderSubtle },
                ]}
              >
                <Text style={[styles.cardTitle, { color: colors.text, marginBottom: spacing.sm }]}>
                  Your Cards &amp; Annual Fee ROI
                </Text>
                {report.cards.map((cs, idx) => (
                  <View
                    key={cs.account_id}
                    style={[
                      styles.rowBetween,
                      styles.listRowPad,
                      idx > 0 && { borderTopWidth: 1, borderTopColor: colors.borderSubtle },
                      cs.profile.excluded && { opacity: 0.55 },
                    ]}
                  >
                    <View style={styles.flex1}>
                      <Text style={[styles.bodyBold, { color: colors.text }]} numberOfLines={1}>
                        {cs.profile.card_name}
                        {cs.mask ? ` ··${cs.mask}` : ''}
                      </Text>
                      <Text style={[styles.micro, { color: colors.textMuted }]} numberOfLines={1}>
                        {cs.profile.excluded
                          ? 'Excluded'
                          : `${formatMoney(cs.estimated_rewards_cents, 'USD', { masked: privacyMask })} (${cs.effective_return_pct.toFixed(1)}%) · ROI ${cs.net_annual_value_cents >= 0 ? '+' : ''}${formatMoney(cs.net_annual_value_cents, 'USD', { masked: privacyMask })}/yr`}
                      </Text>
                    </View>
                    <Pressable
                      onPress={() => openEdit(cs)}
                      style={[
                        styles.editBtn,
                        { backgroundColor: colors.bgElevated, borderColor: colors.border },
                      ]}
                    >
                      <Pencil size={13} color={colors.text} />
                      <Text style={[styles.micro, { color: colors.text, fontWeight: '600' }]}>
                        Edit
                      </Text>
                    </Pressable>
                  </View>
                ))}
              </View>
            </>
          )}
        </>
      ) : null}

      {/* Configure Card Modal */}
      <Modal
        visible={editing !== null}
        transparent
        animationType="slide"
        onRequestClose={() => setEditing(null)}
      >
        <View style={[styles.modalBackdrop, { backgroundColor: colors.overlay }]}>
          <View
            style={[
              styles.modalSheet,
              {
                backgroundColor: colors.bgElevated,
                borderColor: colors.border,
                paddingBottom: Math.max(insets.bottom, spacing.lg),
              },
            ]}
          >
            <View style={styles.rowBetween}>
              <Text style={[styles.sectionTitle, { color: colors.text, flex: 1 }]} numberOfLines={1}>
                {editing ? `Configure ${editing.account_name}` : 'Configure Card'}
              </Text>
              <Pressable onPress={() => setEditing(null)} hitSlop={8}>
                <X size={20} color={colors.textMuted} />
              </Pressable>
            </View>

            <ScrollView style={styles.modalScroll} contentContainerStyle={{ gap: spacing.sm }}>
              {catalog && catalog.cards.length > 0 ? (
                <View>
                  <Text style={[styles.micro, { color: colors.textMuted, marginBottom: 4 }]}>
                    Catalog Preset
                  </Text>
                  <ScrollView
                    horizontal
                    showsHorizontalScrollIndicator={false}
                    contentContainerStyle={{ gap: 6 }}
                  >
                    {catalog.cards.map((c) => {
                      const active = selectedPresetId === c.id;
                      return (
                        <Pressable
                          key={c.id}
                          onPress={() => applyPreset(c.id)}
                          style={[
                            styles.presetPill,
                            {
                              backgroundColor: active ? colors.primaryMuted : colors.surface,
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
                            {c.issuer} {c.name}
                          </Text>
                        </Pressable>
                      );
                    })}
                  </ScrollView>
                </View>
              ) : null}

              <View style={styles.inputGroup}>
                <Text style={[styles.micro, { color: colors.textMuted }]}>Card Name</Text>
                <TextInput
                  value={draftName}
                  onChangeText={setDraftName}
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

              <View style={styles.row2}>
                <View style={styles.flex1}>
                  <Text style={[styles.micro, { color: colors.textMuted }]}>Base Rate</Text>
                  <TextInput
                    value={draftBaseRate}
                    onChangeText={setDraftBaseRate}
                    keyboardType="decimal-pad"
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
                <View style={styles.flex1}>
                  <Text style={[styles.micro, { color: colors.textMuted }]}>¢ per Point</Text>
                  <TextInput
                    value={draftPointValue}
                    onChangeText={setDraftPointValue}
                    keyboardType="decimal-pad"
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
                <View style={styles.flex1}>
                  <Text style={[styles.micro, { color: colors.textMuted }]}>Fee ($/yr)</Text>
                  <TextInput
                    value={draftAnnualFee}
                    onChangeText={setDraftAnnualFee}
                    keyboardType="numeric"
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
              </View>

              <View style={styles.rowBetween}>
                <Text style={[styles.caption, { color: colors.text }]}>
                  Exclude from optimization
                </Text>
                <Switch
                  value={draftExcluded}
                  onValueChange={setDraftExcluded}
                  trackColor={{ false: colors.surfaceAlt, true: colors.primary }}
                  thumbColor="#FFFFFF"
                />
              </View>

              {modalError ? (
                <Text style={[styles.caption, { color: colors.danger }]}>{modalError}</Text>
              ) : null}
            </ScrollView>

            <View style={styles.modalFooter}>
              {editing?.profile.customized ? (
                <Pressable
                  disabled={saving}
                  onPress={() => void handleReset()}
                  style={[
                    styles.editBtn,
                    { backgroundColor: colors.surface, borderColor: colors.border },
                  ]}
                >
                  <RotateCcw size={13} color={colors.textMuted} />
                  <Text style={[styles.micro, { color: colors.textMuted }]}>Reset</Text>
                </Pressable>
              ) : (
                <View />
              )}
              <Pressable
                disabled={saving}
                onPress={() => void handleSave()}
                style={[styles.saveBtn, { backgroundColor: colors.primary }]}
              >
                <Text style={styles.saveBtnText}>{saving ? 'Saving…' : 'Save'}</Text>
              </Pressable>
            </View>
          </View>
        </View>
      </Modal>
    </View>
  );
}

const styles = StyleSheet.create({
  container: { gap: spacing.md },
  headerRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
  },
  titleWithIcon: { flexDirection: 'row', alignItems: 'center', gap: spacing.xs, flex: 1 },
  sectionTitle: { ...typography.heading },
  rangeRow: {
    flexDirection: 'row',
    borderRadius: radius.md,
    borderWidth: 1,
    padding: 2,
  },
  rangePill: { paddingHorizontal: 10, paddingVertical: 5, borderRadius: radius.sm },
  rangePillText: { ...typography.micro, fontWeight: '600' },
  loaderWrap: { paddingVertical: 48, alignItems: 'center' },
  kpiGrid: { flexDirection: 'row', flexWrap: 'wrap', gap: spacing.sm },
  kpiCard: {
    width: '48%',
    flexGrow: 1,
    borderRadius: radius.lg,
    borderWidth: 1,
    padding: spacing.md,
  },
  kpiValue: { ...typography.heading, ...tabularNums, marginTop: 2 },
  card: { borderRadius: radius.lg, borderWidth: 1, padding: spacing.lg },
  cardHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.xs,
    marginBottom: spacing.sm,
  },
  cardTitle: { ...typography.bodyBold },
  cheatGrid: { flexDirection: 'row', flexWrap: 'wrap', gap: spacing.xs },
  cheatTile: {
    width: '48%',
    flexGrow: 1,
    borderRadius: radius.md,
    borderWidth: 1,
    padding: spacing.sm,
    gap: 2,
  },
  listRowBlock: { paddingVertical: spacing.sm, gap: 6 },
  listRowPad: { paddingVertical: spacing.sm, gap: spacing.sm },
  rowBetween: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: spacing.sm },
  row2: { flexDirection: 'row', gap: spacing.sm },
  flex1: { flex: 1, minWidth: 0 },
  track: { height: 7, borderRadius: 4, overflow: 'hidden' },
  fill: { height: '100%', borderRadius: 4 },
  editBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 4,
    paddingHorizontal: spacing.sm,
    paddingVertical: 6,
    borderRadius: radius.md,
    borderWidth: 1,
  },
  micro: { ...typography.micro },
  caption: { ...typography.caption },
  captionBold: { ...typography.captionBold, ...tabularNums },
  bodyBold: { ...typography.bodyBold, ...tabularNums },
  modalBackdrop: { flex: 1, justifyContent: 'flex-end' },
  modalSheet: {
    borderTopLeftRadius: radius.xl,
    borderTopRightRadius: radius.xl,
    borderTopWidth: 1,
    padding: spacing.lg,
    maxHeight: '85%',
  },
  modalScroll: { marginVertical: spacing.md },
  inputGroup: { gap: 4 },
  input: {
    borderWidth: 1,
    borderRadius: radius.md,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm,
    fontSize: 13,
  },
  presetPill: {
    paddingHorizontal: spacing.sm,
    paddingVertical: 6,
    borderRadius: radius.full,
    borderWidth: 1,
  },
  modalFooter: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
  },
  saveBtn: { paddingHorizontal: spacing.xl, paddingVertical: spacing.sm, borderRadius: radius.md },
  saveBtnText: { ...typography.captionBold, color: '#FFFFFF' },
});
