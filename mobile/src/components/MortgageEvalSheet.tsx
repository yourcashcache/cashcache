import React, { useCallback, useEffect, useState } from 'react';
import {
  ActivityIndicator,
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
import { RefreshCw, X } from 'lucide-react-native';
import { dollarsToCents, formatMoney } from '@cashcache/core';
import type {
  Account,
  MortgageEvaluation,
  MortgageMarketRates,
  MortgageProfile,
} from '@cashcache/core';
import { useAuth } from '@/context/AuthContext';
import { MoneyTextInput } from '@/components/MoneyTextInput';
import { radius, spacing, tabularNums, typography } from '@/theme';

interface MortgageEvalSheetProps {
  account: Account | null;
  onClose: () => void;
}

export function MortgageEvalSheet({ account, onClose }: MortgageEvalSheetProps) {
  const { api, colors, privacyMask } = useAuth();
  const insets = useSafeAreaInsets();

  const [loading, setLoading] = useState(false);
  const [evaluating, setEvaluating] = useState(false);
  const [refreshingRates, setRefreshingRates] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [market, setMarket] = useState<MortgageMarketRates | null>(null);
  const [evaluation, setEvaluation] = useState<MortgageEvaluation | null>(null);

  const [ratePct, setRatePct] = useState('6.5');
  const [remainingMonths, setRemainingMonths] = useState('300');
  const [monthlyPI, setMonthlyPI] = useState('');
  const [monthlyPMI, setMonthlyPMI] = useState('0');
  const [extraMonthly, setExtraMonthly] = useState('0');
  const [stayYears, setStayYears] = useState('7');
  const [closingPct, setClosingPct] = useState('2');
  const [investReturnPct, setInvestReturnPct] = useState('7');

  const applyProfile = (p: MortgageProfile) => {
    setRatePct(String(p.interest_rate_pct || 6.5));
    setRemainingMonths(String(p.remaining_months || 300));
    setMonthlyPI(p.monthly_pi_cents > 0 ? (p.monthly_pi_cents / 100).toFixed(2) : '');
    setMonthlyPMI(p.monthly_pmi_cents > 0 ? (p.monthly_pmi_cents / 100).toFixed(2) : '0');
    setExtraMonthly(p.extra_monthly_cents > 0 ? (p.extra_monthly_cents / 100).toFixed(2) : '0');
    setStayYears(String(p.stay_years || 7));
    setClosingPct(String(p.closing_cost_pct || 2));
    setInvestReturnPct(String(p.expected_invest_return_pct || 7));
  };

  const buildProfilePayload = (accId: string): MortgageProfile => ({
    account_id: accId,
    interest_rate_pct: Number(ratePct) || 0,
    monthly_pi_cents: monthlyPI.trim() ? Math.abs(dollarsToCents(monthlyPI)) : 0,
    monthly_pmi_cents: Math.abs(dollarsToCents(monthlyPMI || '0')),
    remaining_months: Math.max(1, parseInt(remainingMonths || '300', 10) || 300),
    original_term_months: 360,
    extra_monthly_cents: Math.abs(dollarsToCents(extraMonthly || '0')),
    closing_cost_pct: Number(closingPct) || 0,
    closing_cost_cents: 0,
    stay_years: Math.max(1, parseInt(stayYears || '7', 10) || 7),
    expected_invest_return_pct: Number(investReturnPct) || 7,
    marginal_tax_rate_pct: 24,
    custom_refi_30_pct: 0,
    custom_refi_15_pct: 0,
  });

  const loadInitial = useCallback(async () => {
    if (!account) return;
    setLoading(true);
    setError(null);
    try {
      const [mktRes, profRes] = await Promise.all([
        api.getMortgageMarketRates(false).catch(() => null),
        api.getMortgageProfile(account.id).catch(() => null),
      ]);
      if (mktRes) setMarket(mktRes);
      if (profRes?.profile) applyProfile(profRes.profile);
      const ev = await api
        .evaluateMortgage({
          account_id: account.id,
          profile: profRes?.profile ?? buildProfilePayload(account.id),
        })
        .catch(() => null);
      if (ev) setEvaluation(ev);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Unable to load mortgage data.');
    } finally {
      setLoading(false);
    }
  }, [api, account]);

  useEffect(() => {
    if (account) {
      void loadInitial();
    }
  }, [account, loadInitial]);

  const handleRefreshRates = async () => {
    setRefreshingRates(true);
    try {
      const res = await api.getMortgageMarketRates(true);
      setMarket(res);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Unable to refresh market rates.');
    } finally {
      setRefreshingRates(false);
    }
  };

  const handleEvaluate = async () => {
    if (!account) return;
    setEvaluating(true);
    setError(null);
    try {
      const profile = buildProfilePayload(account.id);
      await api.saveMortgageProfile(account.id, profile);
      const ev = await api.evaluateMortgage({ account_id: account.id, profile });
      setEvaluation(ev);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Evaluation failed.');
    } finally {
      setEvaluating(false);
    }
  };

  if (!account) return null;

  const verdictColor =
    evaluation?.verdict === 'refinance'
      ? colors.primaryBright
      : evaluation?.verdict === 'watch'
        ? colors.warning
        : colors.info;

  return (
    <Modal visible={Boolean(account)} transparent animationType="slide" onRequestClose={onClose}>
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
              <Text style={[styles.title, { color: colors.text }]} numberOfLines={1}>
                Mortgage Refi Evaluator
              </Text>
              <Text style={[styles.micro, { color: colors.textSubtle }]} numberOfLines={1}>
                {account.custom_name || account.name}
              </Text>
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
            {loading ? (
              <ActivityIndicator color={colors.primaryBright} style={{ marginVertical: 40 }} />
            ) : (
              <>
                {error ? (
                  <View style={[styles.errBox, { backgroundColor: colors.dangerMuted }]}>
                    <Text style={[styles.caption, { color: colors.danger }]}>{error}</Text>
                  </View>
                ) : null}

                {market ? (
                  <View style={[styles.card, { backgroundColor: colors.surfaceAlt, borderColor: colors.borderSubtle }]}>
                    <View style={styles.cardHeader}>
                      <Text style={[styles.captionBold, { color: colors.text }]}>
                        FRED Market Rates
                      </Text>
                      <Pressable
                        onPress={() => void handleRefreshRates()}
                        disabled={refreshingRates}
                        style={[styles.smallBtn, { borderColor: colors.border }]}
                      >
                        <RefreshCw size={12} color={colors.primaryBright} />
                        <Text style={[styles.micro, { color: colors.text }]}>
                          {refreshingRates ? 'Updating…' : 'Refresh'}
                        </Text>
                      </Pressable>
                    </View>
                    <View style={styles.rateStrip}>
                      <View style={styles.flex1}>
                        <Text style={[styles.micro, { color: colors.textSubtle }]}>30Y Fixed</Text>
                        <Text style={[styles.rateVal, { color: colors.text }]}>
                          {market.rate_30y.current_pct.toFixed(2)}%
                        </Text>
                      </View>
                      <View style={styles.flex1}>
                        <Text style={[styles.micro, { color: colors.textSubtle }]}>15Y Fixed</Text>
                        <Text style={[styles.rateVal, { color: colors.text }]}>
                          {market.rate_15y.current_pct.toFixed(2)}%
                        </Text>
                      </View>
                      <View style={styles.flex1}>
                        <Text style={[styles.micro, { color: colors.textSubtle }]}>10Y Treas.</Text>
                        <Text style={[styles.rateVal, { color: colors.info }]}>
                          {market.treasury_10y.current_pct.toFixed(2)}%
                        </Text>
                      </View>
                    </View>
                  </View>
                ) : null}

                {evaluation && !evaluation.error ? (
                  <View style={[styles.card, { backgroundColor: colors.surfaceAlt, borderColor: verdictColor }]}>
                    <Text style={[styles.captionBold, { color: verdictColor }]}>
                      {evaluation.verdict_title}
                    </Text>
                    <Text style={[styles.caption, { color: colors.textMuted, marginTop: 4 }]}>
                      {evaluation.verdict_summary}
                    </Text>
                    <View style={[styles.rateStrip, { marginTop: spacing.sm }]}>
                      <View style={styles.flex1}>
                        <Text style={[styles.micro, { color: colors.textSubtle }]}>LTV</Text>
                        <Text style={[styles.captionBold, { color: colors.text, ...tabularNums }]}>
                          {evaluation.ltv_pct.toFixed(1)}%
                        </Text>
                      </View>
                      <View style={styles.flex1}>
                        <Text style={[styles.micro, { color: colors.textSubtle }]}>Equity</Text>
                        <Text style={[styles.captionBold, { color: colors.primaryBright, ...tabularNums }]}>
                          {formatMoney(evaluation.equity_cents, 'USD', { masked: privacyMask })}
                        </Text>
                      </View>
                    </View>
                  </View>
                ) : null}

                {evaluation?.refi_30y ? (
                  <View style={[styles.card, { backgroundColor: colors.surfaceAlt, borderColor: colors.borderSubtle }]}>
                    <Text style={[styles.captionBold, { color: colors.text }]}>
                      {evaluation.refi_30y.label} @ {evaluation.refi_30y.new_rate_pct.toFixed(2)}%
                    </Text>
                    <Text style={[styles.micro, { color: colors.textMuted, marginTop: 2, ...tabularNums }]}>
                      Monthly savings:{' '}
                      {formatMoney(evaluation.refi_30y.monthly_savings_cents, 'USD', { masked: privacyMask })}
                      {' · '}Breakeven: {evaluation.refi_30y.cash_flow_breakeven_months} mo
                    </Text>
                    <Text style={[styles.micro, { color: evaluation.refi_30y.stay_horizon_net_savings_cents >= 0 ? colors.primaryBright : colors.danger, marginTop: 2, ...tabularNums }]}>
                      Net {evaluation.stay_years}Y savings:{' '}
                      {formatMoney(evaluation.refi_30y.stay_horizon_net_savings_cents, 'USD', { masked: privacyMask })}
                    </Text>
                  </View>
                ) : null}

                {evaluation?.refi_15y ? (
                  <View style={[styles.card, { backgroundColor: colors.surfaceAlt, borderColor: colors.borderSubtle }]}>
                    <Text style={[styles.captionBold, { color: colors.text }]}>
                      {evaluation.refi_15y.label} @ {evaluation.refi_15y.new_rate_pct.toFixed(2)}%
                    </Text>
                    <Text style={[styles.micro, { color: colors.textMuted, marginTop: 2, ...tabularNums }]}>
                      Monthly diff:{' '}
                      {formatMoney(evaluation.refi_15y.monthly_savings_cents, 'USD', { masked: privacyMask })}
                      {' · '}Net {evaluation.stay_years}Y:{' '}
                      {formatMoney(evaluation.refi_15y.stay_horizon_net_savings_cents, 'USD', { masked: privacyMask })}
                    </Text>
                  </View>
                ) : null}

                {evaluation?.payoff_vs_invest ? (
                  <View style={[styles.card, { backgroundColor: colors.surfaceAlt, borderColor: colors.borderSubtle }]}>
                    <Text style={[styles.captionBold, { color: colors.text }]}>
                      Payoff vs. Invest ({evaluation.payoff_vs_invest.verdict.toUpperCase()})
                    </Text>
                    <Text style={[styles.micro, { color: colors.textMuted, marginTop: 3 }]}>
                      {evaluation.payoff_vs_invest.summary}
                    </Text>
                  </View>
                ) : null}

                <Text style={[styles.sectionTitle, { color: colors.text }]}>Loan Terms</Text>
                <View style={styles.twoCol}>
                  <View style={styles.flex1}>
                    <Text style={[styles.label, { color: colors.textMuted }]}>Interest Rate (%)</Text>
                    <TextInput
                      style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                      keyboardType="decimal-pad"
                      keyboardAppearance={colors.mode}
                      value={ratePct}
                      onChangeText={setRatePct}
                    />
                  </View>
                  <View style={styles.flex1}>
                    <Text style={[styles.label, { color: colors.textMuted }]}>Remaining Months</Text>
                    <TextInput
                      style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                      keyboardType="number-pad"
                      keyboardAppearance={colors.mode}
                      value={remainingMonths}
                      onChangeText={setRemainingMonths}
                    />
                  </View>
                </View>

                <View style={styles.twoCol}>
                  <View style={styles.flex1}>
                    <Text style={[styles.label, { color: colors.textMuted }]}>Monthly P&amp;I</Text>
                    <MoneyTextInput
                      style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                      prefix="$"
                      prefixColor={colors.textSubtle}
                      allowCents={true}
                      placeholder="Auto"
                      placeholderTextColor={colors.textSubtle}
                      keyboardAppearance={colors.mode}
                      value={monthlyPI}
                      onChangeText={setMonthlyPI}
                    />
                  </View>
                  <View style={styles.flex1}>
                    <Text style={[styles.label, { color: colors.textMuted }]}>Monthly PMI</Text>
                    <MoneyTextInput
                      style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                      prefix="$"
                      prefixColor={colors.textSubtle}
                      allowCents={true}
                      keyboardAppearance={colors.mode}
                      value={monthlyPMI}
                      onChangeText={setMonthlyPMI}
                    />
                  </View>
                </View>

                <View style={styles.twoCol}>
                  <View style={styles.flex1}>
                    <Text style={[styles.label, { color: colors.textMuted }]}>Extra / Mo</Text>
                    <MoneyTextInput
                      style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                      prefix="$"
                      prefixColor={colors.textSubtle}
                      allowCents={true}
                      keyboardAppearance={colors.mode}
                      value={extraMonthly}
                      onChangeText={setExtraMonthly}
                    />
                  </View>
                  <View style={styles.flex1}>
                    <Text style={[styles.label, { color: colors.textMuted }]}>Stay Horizon (yrs)</Text>
                    <TextInput
                      style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                      keyboardType="number-pad"
                      keyboardAppearance={colors.mode}
                      value={stayYears}
                      onChangeText={setStayYears}
                    />
                  </View>
                </View>

                <View style={styles.twoCol}>
                  <View style={styles.flex1}>
                    <Text style={[styles.label, { color: colors.textMuted }]}>Closing Cost (%)</Text>
                    <TextInput
                      style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                      keyboardType="decimal-pad"
                      keyboardAppearance={colors.mode}
                      value={closingPct}
                      onChangeText={setClosingPct}
                    />
                  </View>
                  <View style={styles.flex1}>
                    <Text style={[styles.label, { color: colors.textMuted }]}>Invest Return (%)</Text>
                    <TextInput
                      style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                      keyboardType="decimal-pad"
                      keyboardAppearance={colors.mode}
                      value={investReturnPct}
                      onChangeText={setInvestReturnPct}
                    />
                  </View>
                </View>

                <Pressable
                  disabled={evaluating}
                  onPress={() => void handleEvaluate()}
                  style={[styles.saveBtn, { backgroundColor: colors.primary, opacity: evaluating ? 0.7 : 1 }]}
                >
                  {evaluating ? (
                    <ActivityIndicator color="#FFFFFF" />
                  ) : (
                    <Text style={styles.saveBtnText}>Save & Evaluate</Text>
                  )}
                </Pressable>
              </>
            )}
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
  title: { ...typography.heading },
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
  errBox: { padding: spacing.md, borderRadius: radius.md },
  card: {
    borderRadius: radius.md,
    borderWidth: 1,
    padding: spacing.md,
  },
  cardHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    marginBottom: spacing.sm,
  },
  smallBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 4,
    borderWidth: 1,
    borderRadius: radius.sm,
    paddingHorizontal: spacing.sm,
    paddingVertical: 4,
  },
  rateStrip: { flexDirection: 'row', gap: spacing.sm },
  rateVal: { ...typography.bodyBold, ...tabularNums, marginTop: 2 },
  sectionTitle: { ...typography.captionBold, marginTop: spacing.sm },
  twoCol: { flexDirection: 'row', gap: spacing.md },
  flex1: { flex: 1, minWidth: 0 },
  label: { ...typography.micro, marginBottom: 4, marginTop: spacing.xs },
  input: {
    borderWidth: 1,
    borderRadius: radius.md,
    paddingHorizontal: spacing.md,
    paddingVertical: 0,
    height: 44,
    ...typography.body,
    ...tabularNums,
  },
  saveBtn: {
    height: 50,
    borderRadius: radius.md,
    alignItems: 'center',
    justifyContent: 'center',
    marginTop: spacing.md,
  },
  saveBtnText: { ...typography.bodyBold, color: '#FFFFFF' },
  caption: { ...typography.caption },
  captionBold: { ...typography.captionBold },
  micro: { ...typography.micro },
});
