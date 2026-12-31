import React, { useCallback, useEffect, useState } from 'react';
import {
  ActivityIndicator,
  RefreshControl,
  ScrollView,
  StyleSheet,
  Text,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { CalendarClock } from 'lucide-react-native';
import { formatMoney } from '@cashcache/core';
import type { ProjectionSummary } from '@cashcache/core';
import { useAuth } from '@/context/AuthContext';
import { radius, spacing, tabularNums, typography } from '@/theme';

export default function RecurringScreen() {
  const { api, colors, privacyMask } = useAuth();
  const insets = useSafeAreaInsets();

  const [projection, setProjection] = useState<ProjectionSummary | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);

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
        const res = await api.projections(90);
        setProjection(res);
      } catch (e) {
        setError(e instanceof Error ? e.message : 'Unable to load projections.');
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

  const lowWaterAccount = (() => {
    const list = projection?.accounts ?? [];
    if (list.length === 0) return null;
    const cashAccounts = list.filter((a) => a.account_type === 'depository');
    const pool = cashAccounts.length > 0 ? cashAccounts : list;
    return pool.reduce((min, cur) =>
      cur.lowest_balance_cents < min.lowest_balance_cents ? cur : min
    );
  })();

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
          onRefresh={() => void load(true)}
          tintColor={colors.primaryBright}
        />
      }
    >
      {loading && !projection ? (
        <View style={styles.center}>
          <ActivityIndicator size="large" color={colors.primaryBright} />
        </View>
      ) : error && !projection ? (
        <View
          style={[
            styles.card,
            { backgroundColor: colors.dangerMuted, borderColor: colors.danger },
          ]}
        >
          <Text style={[styles.caption, { color: colors.danger }]}>{error}</Text>
        </View>
      ) : projection ? (
        <>
          {/* Summary Card */}
          <View
            style={[
              styles.card,
              { backgroundColor: colors.surface, borderColor: colors.border },
            ]}
          >
            <View style={styles.sectionHeader}>
              <CalendarClock size={18} color={colors.info} />
              <Text style={[styles.sectionTitle, { color: colors.text }]}>
                90-Day Forecast
              </Text>
            </View>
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
              <Text style={[styles.caption, { color: colors.textMuted, marginTop: spacing.sm }]}>
                Lowest projected balance in {lowWaterAccount.account_name} on{' '}
                {lowWaterAccount.lowest_balance_date}.
              </Text>
            ) : null}
          </View>

          {/* Account Low-Water Marks */}
          {projection.accounts.length > 0 ? (
            <View
              style={[
                styles.card,
                { backgroundColor: colors.surface, borderColor: colors.border },
              ]}
            >
              <Text style={[styles.sectionTitle, { color: colors.text, marginBottom: spacing.sm }]}>
                Account Lows (90d)
              </Text>
              {projection.accounts.map((acc, idx) => (
                <View
                  key={acc.account_id}
                  style={[
                    styles.row,
                    idx > 0 && { borderTopWidth: 1, borderTopColor: colors.borderSubtle },
                  ]}
                >
                  <View style={styles.flex1}>
                    <Text style={[styles.bodyMed, { color: colors.text }]} numberOfLines={1}>
                      {acc.account_name}
                    </Text>
                    <Text style={[styles.caption, { color: colors.textSubtle }]}>
                      Low on {acc.lowest_balance_date}
                    </Text>
                  </View>
                  <Text
                    style={[
                      styles.amountText,
                      {
                        color:
                          acc.lowest_balance_cents < 0 ? colors.danger : colors.text,
                      },
                    ]}
                    numberOfLines={1}
                  >
                    {formatMoney(acc.lowest_balance_cents, 'USD', {
                      masked: privacyMask,
                    })}
                  </Text>
                </View>
              ))}
            </View>
          ) : null}

          {/* Upcoming Events */}
          <View
            style={[
              styles.card,
              { backgroundColor: colors.surface, borderColor: colors.border },
            ]}
          >
            <Text style={[styles.sectionTitle, { color: colors.text, marginBottom: spacing.sm }]}>
              Upcoming Recurring ({projection.upcoming_events.length})
            </Text>
            {projection.upcoming_events.length === 0 ? (
              <Text style={[styles.caption, { color: colors.textSubtle }]}>
                No upcoming recurring events in the next 90 days.
              </Text>
            ) : (
              projection.upcoming_events.slice(0, 25).map((ev, idx) => (
                <View
                  key={`${ev.rule_id}-${ev.due_date}`}
                  style={[
                    styles.row,
                    idx > 0 && { borderTopWidth: 1, borderTopColor: colors.borderSubtle },
                  ]}
                >
                  <View style={styles.flex1}>
                    <Text style={[styles.bodyMed, { color: colors.text }]} numberOfLines={1}>
                      {ev.rule_name}
                    </Text>
                    <Text style={[styles.caption, { color: colors.textSubtle }]} numberOfLines={1}>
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
              ))
            )}
          </View>
        </>
      ) : null}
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
  sectionHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    marginBottom: spacing.md,
  },
  sectionTitle: { ...typography.heading },
  summaryRow: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    gap: spacing.md,
  },
  flex1: { flex: 1, minWidth: 0 },
  micro: { ...typography.micro },
  caption: { ...typography.caption },
  bodyMed: { ...typography.bodyMedium },
  summaryVal: { ...typography.heading, ...tabularNums, marginTop: 2 },
  amountText: { ...typography.bodyBold, ...tabularNums, flexShrink: 0 },
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingVertical: spacing.md,
    gap: spacing.md,
  },
});
