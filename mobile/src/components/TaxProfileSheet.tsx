import React, { useEffect, useMemo, useState } from 'react';
import {
  ActivityIndicator,
  KeyboardAvoidingView,
  Modal,
  Platform,
  Pressable,
  ScrollView,
  StyleSheet,
  Switch,
  Text,
  TextInput,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { Search, X } from 'lucide-react-native';
import type { ResolvedTaxRates, StateTaxInfo, TaxProfile } from '@cashcache/core';
import { useAuth } from '@/context/AuthContext';
import { radius, spacing, tabularNums, typography } from '@/theme';

const FILING_STATUSES: { value: TaxProfile['filing_status']; label: string }[] = [
  { value: 'single', label: 'Single' },
  { value: 'mfj', label: 'MFJ' },
  { value: 'hoh', label: 'HoH' },
  { value: 'mfs', label: 'MFS' },
];

interface TaxProfileSheetProps {
  visible: boolean;
  onClose: () => void;
  onSaved?: () => void;
}

export function TaxProfileSheet({ visible, onClose, onSaved }: TaxProfileSheetProps) {
  const { api, colors } = useAuth();
  const insets = useSafeAreaInsets();

  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [states, setStates] = useState<StateTaxInfo[]>([]);
  const [resolved, setResolved] = useState<ResolvedTaxRates | null>(null);
  const [stateSearch, setStateSearch] = useState('');
  const [showStatePicker, setShowStatePicker] = useState(false);

  const [stateCode, setStateCode] = useState('');
  const [filingStatus, setFilingStatus] = useState<TaxProfile['filing_status']>('single');
  const [fedPct, setFedPct] = useState('24');
  const [ltcgPct, setLtcgPct] = useState('15');
  const [stateOverridePct, setStateOverridePct] = useState('');
  const [treasuryPct, setTreasuryPct] = useState('4.25');
  const [syncRetirement, setSyncRetirement] = useState(true);

  useEffect(() => {
    if (!visible) return;
    let active = true;
    setLoading(true);
    setError(null);
    setShowStatePicker(false);
    setStateSearch('');
    api
      .getTaxProfile()
      .then((res) => {
        if (!active) return;
        setStates(res.states ?? []);
        setResolved(res.resolved);
        setStateCode(res.profile.state_code ?? '');
        setFilingStatus(res.profile.filing_status || 'single');
        setFedPct(String(res.profile.federal_marginal_pct ?? 24));
        setLtcgPct(String(res.profile.long_term_cap_gains_pct ?? 15));
        setStateOverridePct(
          res.profile.state_tax_rate_override_pct != null
            ? String(res.profile.state_tax_rate_override_pct)
            : ''
        );
        setTreasuryPct(String(res.profile.treasury_yield_benchmark_pct ?? 4.25));
      })
      .catch((e) => {
        if (!active) return;
        setError(e instanceof Error ? e.message : 'Unable to load tax profile.');
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [visible, api]);

  const filteredStates = useMemo(() => {
    const q = stateSearch.trim().toLowerCase();
    if (!q) return states;
    return states.filter(
      (s) => s.code.toLowerCase().includes(q) || s.name.toLowerCase().includes(q)
    );
  }, [states, stateSearch]);

  const selectedState = states.find((s) => s.code === stateCode);

  const liveCombinedOrdinary = useMemo(() => {
    const fed = Number(fedPct) || 0;
    const ov = stateOverridePct.trim() ? Number(stateOverridePct) : NaN;
    const stRate = Number.isFinite(ov) ? ov : (selectedState?.top_income_rate_pct ?? 0);
    return Math.round((fed + stRate) * 100) / 100;
  }, [fedPct, stateOverridePct, selectedState]);

  const liveCombinedLTCG = useMemo(() => {
    const ltcg = Number(ltcgPct) || 0;
    const ov = stateOverridePct.trim() ? Number(stateOverridePct) : NaN;
    const stRate = Number.isFinite(ov) ? ov : (selectedState?.top_income_rate_pct ?? 0);
    return Math.round((ltcg + stRate) * 100) / 100;
  }, [ltcgPct, stateOverridePct, selectedState]);

  const handleSave = async () => {
    const fed = Number(fedPct);
    const ltcg = Number(ltcgPct);
    const tBill = Number(treasuryPct);
    const ovRaw = stateOverridePct.trim();
    const ov = ovRaw ? Number(ovRaw) : null;

    if (!Number.isFinite(fed) || fed < 0 || fed > 50) {
      setError('Federal marginal rate must be between 0% and 50%.');
      return;
    }
    if (!Number.isFinite(ltcg) || ltcg < 0 || ltcg > 35) {
      setError('Long-term capital gains rate must be between 0% and 35%.');
      return;
    }
    if (ov !== null && (!Number.isFinite(ov) || ov < 0 || ov > 20)) {
      setError('State tax override must be between 0% and 20%.');
      return;
    }
    if (!Number.isFinite(tBill) || tBill < 0 || tBill > 20) {
      setError('Treasury benchmark yield must be between 0% and 20%.');
      return;
    }

    setSaving(true);
    setError(null);
    try {
      await api.saveTaxProfile({
        state_code: stateCode,
        filing_status: filingStatus,
        federal_marginal_pct: fed,
        long_term_cap_gains_pct: ltcg,
        state_tax_rate_override_pct: ov,
        treasury_yield_benchmark_pct: tBill,
        sync_retirement: syncRetirement,
      });
      onSaved?.();
      onClose();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to save tax profile.');
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal visible={visible} transparent animationType="slide" onRequestClose={onClose}>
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
          <View style={styles.header}>
            <Text style={[styles.title, { color: colors.text }]}>Tax Profile</Text>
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
                  <View style={[styles.errorBox, { backgroundColor: colors.dangerMuted }]}>
                    <Text style={[styles.caption, { color: colors.danger }]}>{error}</Text>
                  </View>
                ) : null}

                {/* Resolved preview */}
                <View style={[styles.previewBox, { backgroundColor: colors.surfaceAlt, borderColor: colors.borderSubtle }]}>
                  <View style={styles.previewItem}>
                    <Text style={[styles.micro, { color: colors.textSubtle }]}>Combined Ordinary</Text>
                    <Text style={[styles.previewVal, { color: colors.text }]}>
                      {liveCombinedOrdinary.toFixed(2)}%
                    </Text>
                  </View>
                  <View style={styles.previewItem}>
                    <Text style={[styles.micro, { color: colors.textSubtle }]}>Combined LTCG</Text>
                    <Text style={[styles.previewVal, { color: colors.primaryBright }]}>
                      {liveCombinedLTCG.toFixed(2)}%
                    </Text>
                  </View>
                </View>

                <Text style={[styles.label, { color: colors.textMuted }]}>State</Text>
                <Pressable
                  onPress={() => setShowStatePicker((v) => !v)}
                  style={[
                    styles.selectorBtn,
                    { backgroundColor: colors.inputBg, borderColor: colors.border },
                  ]}
                >
                  <Text style={[styles.body, { color: selectedState ? colors.text : colors.textSubtle }]}>
                    {selectedState
                      ? `${selectedState.name} (${selectedState.code}) · ${selectedState.top_income_rate_pct}%`
                      : stateCode || resolved?.state_name || 'Select US State'}
                  </Text>
                </Pressable>

                {showStatePicker ? (
                  <View style={[styles.pickerBox, { backgroundColor: colors.inputBg, borderColor: colors.border }]}>
                    <View style={[styles.searchRow, { borderBottomColor: colors.borderSubtle }]}>
                      <Search size={15} color={colors.textSubtle} />
                      <TextInput
                        style={[styles.searchInput, { color: colors.text }]}
                        placeholder="Search state..."
                        placeholderTextColor={colors.textSubtle}
                        keyboardAppearance={colors.mode}
                        value={stateSearch}
                        onChangeText={setStateSearch}
                      />
                    </View>
                    <ScrollView style={styles.stateList} nestedScrollEnabled>
                      {filteredStates.map((st) => {
                        const active = st.code === stateCode;
                        return (
                          <Pressable
                            key={st.code}
                            onPress={() => {
                              setStateCode(st.code);
                              setShowStatePicker(false);
                              setStateSearch('');
                            }}
                            style={[
                              styles.stateRow,
                              {
                                backgroundColor: active ? colors.primaryMuted : 'transparent',
                                borderBottomColor: colors.borderSubtle,
                              },
                            ]}
                          >
                            <Text style={[styles.captionBold, { color: active ? colors.primaryBright : colors.text }]}>
                              {st.name} ({st.code})
                            </Text>
                            <Text style={[styles.micro, { color: colors.textSubtle }]}>
                              {st.has_income_tax ? `${st.top_income_rate_pct}%` : 'No tax'}
                            </Text>
                          </Pressable>
                        );
                      })}
                    </ScrollView>
                  </View>
                ) : null}

                <Text style={[styles.label, { color: colors.textMuted }]}>Filing Status</Text>
                <View style={styles.segRow}>
                  {FILING_STATUSES.map((fs) => {
                    const active = filingStatus === fs.value;
                    return (
                      <Pressable
                        key={fs.value}
                        onPress={() => setFilingStatus(fs.value)}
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
                            styles.captionBold,
                            { color: active ? '#FFFFFF' : colors.textMuted },
                          ]}
                        >
                          {fs.label}
                        </Text>
                      </Pressable>
                    );
                  })}
                </View>

                <View style={styles.twoCol}>
                  <View style={styles.flex1}>
                    <Text style={[styles.label, { color: colors.textMuted }]}>Federal Marginal (%)</Text>
                    <TextInput
                      style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                      keyboardType="decimal-pad"
                      keyboardAppearance={colors.mode}
                      value={fedPct}
                      onChangeText={setFedPct}
                    />
                  </View>
                  <View style={styles.flex1}>
                    <Text style={[styles.label, { color: colors.textMuted }]}>LTCG Rate (%)</Text>
                    <TextInput
                      style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                      keyboardType="decimal-pad"
                      keyboardAppearance={colors.mode}
                      value={ltcgPct}
                      onChangeText={setLtcgPct}
                    />
                  </View>
                </View>

                <View style={styles.twoCol}>
                  <View style={styles.flex1}>
                    <Text style={[styles.label, { color: colors.textMuted }]}>State Override (%)</Text>
                    <TextInput
                      style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                      placeholder="Auto"
                      placeholderTextColor={colors.textSubtle}
                      keyboardType="decimal-pad"
                      keyboardAppearance={colors.mode}
                      value={stateOverridePct}
                      onChangeText={setStateOverridePct}
                    />
                  </View>
                  <View style={styles.flex1}>
                    <Text style={[styles.label, { color: colors.textMuted }]}>T-Bill Yield (%)</Text>
                    <TextInput
                      style={[styles.input, { backgroundColor: colors.inputBg, borderColor: colors.border, color: colors.text }]}
                      keyboardType="decimal-pad"
                      keyboardAppearance={colors.mode}
                      value={treasuryPct}
                      onChangeText={setTreasuryPct}
                    />
                  </View>
                </View>

                <View style={[styles.switchRow, { borderColor: colors.borderSubtle }]}>
                  <View style={styles.flex1}>
                    <Text style={[styles.body, { color: colors.text }]}>Sync to Retirement Planner</Text>
                    <Text style={[styles.micro, { color: colors.textSubtle }]}>
                      Updates filing status and state rate in Goals
                    </Text>
                  </View>
                  <Switch
                    value={syncRetirement}
                    onValueChange={setSyncRetirement}
                    ios_backgroundColor={colors.border}
                    trackColor={{ false: colors.border, true: colors.primary }}
                  />
                </View>

                <Pressable
                  disabled={saving}
                  onPress={() => void handleSave()}
                  style={[styles.saveBtn, { backgroundColor: colors.primary, opacity: saving ? 0.7 : 1 }]}
                >
                  {saving ? (
                    <ActivityIndicator color="#FFFFFF" />
                  ) : (
                    <Text style={styles.saveBtnText}>Save Tax Profile</Text>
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
    maxHeight: '88%',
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
  },
  title: { ...typography.heading },
  closeBtn: {
    width: 32,
    height: 32,
    borderRadius: radius.full,
    alignItems: 'center',
    justifyContent: 'center',
  },
  scroll: { flexShrink: 1 },
  content: { paddingHorizontal: spacing.lg, paddingBottom: spacing.xl },
  errorBox: { padding: spacing.md, borderRadius: radius.md, marginBottom: spacing.md },
  previewBox: {
    flexDirection: 'row',
    borderRadius: radius.md,
    borderWidth: 1,
    padding: spacing.md,
    gap: spacing.md,
    marginBottom: spacing.sm,
  },
  previewItem: { flex: 1, minWidth: 0 },
  previewVal: { ...typography.heading, ...tabularNums, marginTop: 2 },
  label: { ...typography.captionBold, marginBottom: spacing.xs, marginTop: spacing.md },
  selectorBtn: {
    borderWidth: 1,
    borderRadius: radius.md,
    paddingHorizontal: spacing.md,
    height: 46,
    justifyContent: 'center',
  },
  pickerBox: {
    borderWidth: 1,
    borderRadius: radius.md,
    marginTop: spacing.xs,
    overflow: 'hidden',
  },
  searchRow: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: spacing.md,
    borderBottomWidth: 1,
    height: 40,
    gap: spacing.sm,
  },
  searchInput: { flex: 1, paddingVertical: 0, ...typography.caption },
  stateList: { maxHeight: 180 },
  stateRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm + 2,
    borderBottomWidth: 1,
  },
  segRow: { flexDirection: 'row', gap: spacing.xs + 2 },
  segBtn: {
    flex: 1,
    height: 40,
    borderRadius: radius.md,
    borderWidth: 1,
    alignItems: 'center',
    justifyContent: 'center',
  },
  twoCol: { flexDirection: 'row', gap: spacing.md },
  flex1: { flex: 1, minWidth: 0 },
  input: {
    borderWidth: 1,
    borderRadius: radius.md,
    paddingHorizontal: spacing.md,
    paddingVertical: 0,
    height: 46,
    ...typography.body,
    ...tabularNums,
  },
  switchRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    marginTop: spacing.lg,
    paddingTop: spacing.md,
    borderTopWidth: 1,
    gap: spacing.md,
  },
  saveBtn: {
    height: 50,
    borderRadius: radius.md,
    alignItems: 'center',
    justifyContent: 'center',
    marginTop: spacing.lg,
  },
  saveBtnText: { ...typography.bodyBold, color: '#FFFFFF' },
  body: { ...typography.body },
  caption: { ...typography.caption },
  captionBold: { ...typography.captionBold },
  micro: { ...typography.micro },
});
