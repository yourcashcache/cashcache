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
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import {
  AlertTriangle,
  CheckCircle2,
  History,
  Info,
  Link2,
  Plus,
  RefreshCw,
  Trash2,
  X,
} from 'lucide-react-native';
import type { ProviderConnection, SyncRun } from '@cashcache/core';
import { safeHexColor } from '@cashcache/core';
import { useAuth } from '@/context/AuthContext';
import { radius, spacing, tabularNums, typography } from '@/theme';

function formatTimestamp(iso?: string | null): string {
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

function providerLabel(provider: ProviderConnection['provider']): string {
  if (provider === 'plaid') return 'Plaid';
  if (provider === 'simplefin') return 'SimpleFIN';
  return 'Manual';
}

function statusMeta(status: ProviderConnection['status']): {
  label: string;
  tone: 'healthy' | 'warning' | 'danger';
} {
  if (status === 'healthy') return { label: 'Healthy', tone: 'healthy' };
  if (status === 'needs_reauth') return { label: 'Needs Reauth', tone: 'warning' };
  return { label: 'Error', tone: 'danger' };
}

export default function ConnectionsScreen() {
  const { api, colors } = useAuth();
  const insets = useSafeAreaInsets();

  const [connections, setConnections] = useState<ProviderConnection[]>([]);
  const [plaidConfigured, setPlaidConfigured] = useState(false);
  const [plaidEnv, setPlaidEnv] = useState('sandbox');
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const [syncingId, setSyncingId] = useState<string | null>(null);
  const [syncingMode, setSyncingMode] = useState<'delta' | 'full' | null>(null);
  const [togglingId, setTogglingId] = useState<string | null>(null);
  const [purgingId, setPurgingId] = useState<string | null>(null);

  // Add SimpleFIN modal
  const [showAddModal, setShowAddModal] = useState(false);
  const [sfinToken, setSfinToken] = useState('');
  const [sfinLabel, setSfinLabel] = useState('');
  const [sfinBusy, setSfinBusy] = useState(false);
  const [sfinError, setSfinError] = useState<string | null>(null);

  // Sync History modal
  const [historyConn, setHistoryConn] = useState<ProviderConnection | null>(null);
  const [historyRuns, setHistoryRuns] = useState<SyncRun[]>([]);
  const [historyLoading, setHistoryLoading] = useState(false);
  const [historyError, setHistoryError] = useState<string | null>(null);

  // Delete Connection options modal
  const [deleteConn, setDeleteConn] = useState<ProviderConnection | null>(null);
  const [deleteData, setDeleteData] = useState(false);
  const [revokeProvider, setRevokeProvider] = useState(false);
  const [deleteBusy, setDeleteBusy] = useState(false);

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
        const res = await api.listConnections();
        setConnections(res.connections ?? []);
        setPlaidConfigured(Boolean(res.plaid_configured));
        setPlaidEnv(res.plaid_env || 'sandbox');
      } catch (e) {
        setError(e instanceof Error ? e.message : 'Failed to load connections.');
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

  const handleOpenAddModal = () => {
    setSfinToken('');
    setSfinLabel('');
    setSfinError(null);
    setShowAddModal(true);
  };

  const handleCloseAddModal = () => {
    if (sfinBusy) return;
    setShowAddModal(false);
  };

  const handleConnectSimpleFIN = async () => {
    const token = sfinToken.trim();
    if (!token) {
      setSfinError('Paste your SimpleFIN setup token.');
      return;
    }
    setSfinBusy(true);
    setSfinError(null);
    setNotice(null);
    try {
      const res = await api.connectSimpleFIN(token, sfinLabel.trim());
      setShowAddModal(false);
      setSfinToken('');
      setSfinLabel('');
      const added = res.sync_run?.added_count ?? 0;
      setNotice(
        `Connected ${res.connection.institution_name} — imported ${added} transaction${added === 1 ? '' : 's'}.`
      );
      await load(true);
    } catch (e) {
      setSfinError(e instanceof Error ? e.message : 'SimpleFIN connection failed.');
    } finally {
      setSfinBusy(false);
    }
  };

  const handleToggleAutoSync = async (conn: ProviderConnection, next: boolean) => {
    setTogglingId(conn.id);
    setError(null);
    setNotice(null);
    try {
      await api.updateConnection(conn.id, { sync_enabled: next });
      setConnections((prev) =>
        prev.map((c) => (c.id === conn.id ? { ...c, sync_enabled: next } : c))
      );
      setNotice(
        next
          ? `Auto-sync enabled for ${conn.institution_name}.`
          : `Auto-sync paused for ${conn.institution_name}.`
      );
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to update auto-sync setting.');
    } finally {
      setTogglingId(null);
    }
  };

  const handleSync = async (conn: ProviderConnection, fullHistory: boolean) => {
    setSyncingId(conn.id);
    setSyncingMode(fullHistory ? 'full' : 'delta');
    setError(null);
    setNotice(null);
    try {
      const run = await api.syncConnection(conn.id, fullHistory);
      if (run.status === 'success') {
        const prefix = fullHistory ? 'Full sync complete' : 'Sync complete';
        setNotice(
          `${prefix} for ${conn.institution_name}: ${run.added_count} added, ${run.updated_count} updated, ${run.removed_count} removed.`
        );
      } else if (run.error_message) {
        setError(run.error_message);
      }
      await load(true);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Sync failed.');
      await load(true);
    } finally {
      setSyncingId(null);
      setSyncingMode(null);
    }
  };

  const handleOpenHistory = async (conn: ProviderConnection) => {
    setHistoryConn(conn);
    setHistoryRuns([]);
    setHistoryError(null);
    setHistoryLoading(true);
    try {
      const res = await api.listSyncRuns(conn.id);
      setHistoryRuns(res.runs ?? []);
    } catch (e) {
      setHistoryError(e instanceof Error ? e.message : 'Failed to load sync history.');
    } finally {
      setHistoryLoading(false);
    }
  };

  const handleCloseHistory = () => {
    setHistoryConn(null);
    setHistoryRuns([]);
    setHistoryError(null);
  };

  const handlePurgeData = (conn: ProviderConnection) => {
    Alert.alert(
      'Purge Connection Data',
      `Delete all ${conn.account_count} linked account${conn.account_count === 1 ? '' : 's'} and their transaction history for "${conn.institution_name}"? Connection credentials will remain so you can sync again later.`,
      [
        { text: 'Cancel', style: 'cancel' },
        {
          text: 'Purge Data',
          style: 'destructive',
          onPress: async () => {
            setPurgingId(conn.id);
            setError(null);
            setNotice(null);
            try {
              const res = await api.purgeConnectionData(conn.id);
              const count = res.deleted_accounts ?? conn.account_count;
              setNotice(
                `Purged ${count} linked account${count === 1 ? '' : 's'} for ${conn.institution_name}.`
              );
              await load(true);
            } catch (e) {
              setError(e instanceof Error ? e.message : 'Failed to purge connection data.');
            } finally {
              setPurgingId(null);
            }
          },
        },
      ]
    );
  };

  const handleOpenDelete = (conn: ProviderConnection) => {
    setDeleteConn(conn);
    setDeleteData(false);
    setRevokeProvider(conn.provider === 'plaid');
  };

  const handleCloseDelete = () => {
    if (deleteBusy) return;
    setDeleteConn(null);
  };

  const handleConfirmDelete = () => {
    if (!deleteConn) return;
    const target = deleteConn;
    const dataNote = deleteData
      ? ` This will ALSO delete ${target.account_count} linked account${target.account_count === 1 ? '' : 's'} and their transactions.`
      : ' Existing accounts and transactions will be kept.';
    const revokeNote =
      revokeProvider && target.provider === 'plaid'
        ? ' Access at Plaid will also be revoked.'
        : '';

    Alert.alert(
      'Delete Connection',
      `Remove "${target.institution_name}"?${dataNote}${revokeNote}`,
      [
        { text: 'Cancel', style: 'cancel' },
        {
          text: 'Delete',
          style: 'destructive',
          onPress: async () => {
            setDeleteBusy(true);
            setError(null);
            setNotice(null);
            try {
              await api.deleteConnection(target.id, {
                deleteData,
                revokeProvider: target.provider === 'plaid' ? revokeProvider : false,
              });
              setDeleteConn(null);
              setNotice(`Deleted connection "${target.institution_name}".`);
              await load(true);
            } catch (e) {
              setError(e instanceof Error ? e.message : 'Failed to delete connection.');
            } finally {
              setDeleteBusy(false);
            }
          },
        },
      ]
    );
  };

  const healthyCount = connections.filter((c) => c.status === 'healthy').length;
  const totalAccounts = connections.reduce((acc, c) => acc + (c.account_count || 0), 0);

  return (
    <View style={[styles.container, { backgroundColor: colors.bg }]}>
      <ScrollView
        style={styles.container}
        contentContainerStyle={[
          styles.scrollContent,
          { paddingBottom: Math.max(insets.bottom, spacing.lg) + spacing.lg },
        ]}
        keyboardDismissMode="on-drag"
        refreshControl={
          <RefreshControl
            refreshing={refreshing}
            onRefresh={() => void load(true)}
            tintColor={colors.primaryBright}
          />
        }
      >
        {/* Header */}
        <View style={styles.headerRow}>
          <Text style={[styles.screenTitle, { color: colors.text }]} numberOfLines={1}>
            Bank Connections
          </Text>
          <Pressable
            onPress={handleOpenAddModal}
            style={[styles.headerBtn, { backgroundColor: colors.primary }]}
          >
            <Plus size={15} color="#FFFFFF" />
            <Text style={styles.headerBtnText}>Add</Text>
          </Pressable>
        </View>

        {/* Plaid Web Browser Info Banner */}
        <View
          style={[
            styles.infoBanner,
            { backgroundColor: colors.infoMuted, borderColor: colors.info },
          ]}
        >
          <Info size={16} color={colors.info} style={styles.bannerIcon} />
          <Text style={[styles.caption, { color: colors.text, flex: 1, minWidth: 0 }]}>
            New Plaid OAuth links are initiated in the web browser
            {plaidConfigured ? ` (${plaidEnv})` : ''}. All existing Plaid & SimpleFIN connections can
            be synced, paused, inspected, and managed here.
          </Text>
        </View>

        {/* Summary KPIs */}
        {connections.length > 0 ? (
          <View style={styles.kpiRow}>
            <View
              style={[
                styles.kpiCard,
                { backgroundColor: colors.surface, borderColor: colors.border },
              ]}
            >
              <Text style={[styles.micro, { color: colors.textSubtle }]} numberOfLines={1}>
                CONNECTIONS
              </Text>
              <Text
                style={[styles.kpiValue, { color: colors.text }]}
                numberOfLines={1}
                adjustsFontSizeToFit
                minimumFontScale={0.68}
              >
                {connections.length}
              </Text>
            </View>
            <View
              style={[
                styles.kpiCard,
                { backgroundColor: colors.surface, borderColor: colors.border },
              ]}
            >
              <Text style={[styles.micro, { color: colors.textSubtle }]} numberOfLines={1}>
                HEALTHY
              </Text>
              <Text
                style={[styles.kpiValue, { color: colors.primaryBright }]}
                numberOfLines={1}
                adjustsFontSizeToFit
                minimumFontScale={0.68}
              >
                {healthyCount}/{connections.length}
              </Text>
            </View>
            <View
              style={[
                styles.kpiCard,
                { backgroundColor: colors.surface, borderColor: colors.border },
              ]}
            >
              <Text style={[styles.micro, { color: colors.textSubtle }]} numberOfLines={1}>
                ACCOUNTS
              </Text>
              <Text
                style={[styles.kpiValue, { color: colors.text }]}
                numberOfLines={1}
                adjustsFontSizeToFit
                minimumFontScale={0.68}
              >
                {totalAccounts}
              </Text>
            </View>
          </View>
        ) : null}

        {/* Status Feedback Banners */}
        {error ? (
          <View style={[styles.feedbackBox, { backgroundColor: colors.dangerMuted }]}>
            <AlertTriangle size={15} color={colors.danger} />
            <Text style={[styles.caption, { color: colors.danger, flex: 1, minWidth: 0 }]}>
              {error}
            </Text>
          </View>
        ) : null}
        {notice ? (
          <View style={[styles.feedbackBox, { backgroundColor: colors.primaryMuted }]}>
            <CheckCircle2 size={15} color={colors.primaryBright} />
            <Text style={[styles.caption, { color: colors.primaryBright, flex: 1, minWidth: 0 }]}>
              {notice}
            </Text>
          </View>
        ) : null}

        {/* Content */}
        {loading && connections.length === 0 ? (
          <ActivityIndicator color={colors.primaryBright} style={{ marginVertical: 40 }} />
        ) : connections.length === 0 ? (
          <View
            style={[
              styles.emptyCard,
              { backgroundColor: colors.surface, borderColor: colors.border },
            ]}
          >
            <Link2 size={28} color={colors.textSubtle} />
            <Text style={[styles.bodyMed, { color: colors.text, marginTop: spacing.sm }]}>
              No connections yet
            </Text>
            <Text
              style={[
                styles.caption,
                { color: colors.textMuted, textAlign: 'center', marginTop: 4 },
              ]}
            >
              Tap Add to link a SimpleFIN setup token, or initiate a Plaid connection from the web
              app.
            </Text>
          </View>
        ) : (
          connections.map((conn) => {
            const st = statusMeta(conn.status);
            const statusBg =
              st.tone === 'healthy'
                ? colors.primaryMuted
                : st.tone === 'warning'
                  ? colors.warningMuted
                  : colors.dangerMuted;
            const statusFg =
              st.tone === 'healthy'
                ? colors.primaryBright
                : st.tone === 'warning'
                  ? colors.warning
                  : colors.danger;
            const isSyncing = syncingId === conn.id;
            const accentColor = conn.brand_color ? safeHexColor(conn.brand_color) : colors.primary;

            return (
              <View
                key={conn.id}
                style={[
                  styles.card,
                  { backgroundColor: colors.surface, borderColor: colors.border },
                ]}
              >
                {/* Top row: Institution, Provider, Status */}
                <View style={styles.cardTopRow}>
                  <View style={[styles.instDot, { backgroundColor: accentColor }]}>
                    <Text style={styles.instInitial}>
                      {(conn.institution_name || '?').slice(0, 1).toUpperCase()}
                    </Text>
                  </View>
                  <View style={styles.flex1}>
                    <Text style={[styles.bodyBold, { color: colors.text }]} numberOfLines={1}>
                      {conn.institution_name}
                    </Text>
                    <View style={styles.badgeRow}>
                      <View
                        style={[
                          styles.badge,
                          { backgroundColor: colors.surfaceAlt, borderColor: colors.borderSubtle },
                        ]}
                      >
                        <Text style={[styles.micro, { color: colors.textMuted }]}>
                          {providerLabel(conn.provider)}
                        </Text>
                      </View>
                      <View style={[styles.statusPill, { backgroundColor: statusBg }]}>
                        <Text style={[styles.micro, { color: statusFg }]}>{st.label}</Text>
                      </View>
                    </View>
                  </View>
                </View>

                {/* Meta row: Accounts + Last Synced */}
                <View
                  style={[
                    styles.metaRow,
                    { backgroundColor: colors.surfaceAlt, borderColor: colors.borderSubtle },
                  ]}
                >
                  <View style={styles.metaCol}>
                    <Text style={[styles.micro, { color: colors.textSubtle }]}>ACCOUNTS</Text>
                    <Text
                      style={[styles.captionBold, styles.tabular, { color: colors.text }]}
                      numberOfLines={1}
                      adjustsFontSizeToFit
                      minimumFontScale={0.68}
                    >
                      {conn.account_count}
                    </Text>
                  </View>
                  <View style={styles.metaCol}>
                    <Text style={[styles.micro, { color: colors.textSubtle }]}>LAST SYNCED</Text>
                    <Text
                      style={[styles.captionBold, styles.tabular, { color: colors.text }]}
                      numberOfLines={1}
                      adjustsFontSizeToFit
                      minimumFontScale={0.68}
                    >
                      {formatTimestamp(conn.last_synced_at)}
                    </Text>
                  </View>
                </View>

                {/* Error callout */}
                {conn.last_error ? (
                  <View style={[styles.errorCallout, { backgroundColor: colors.dangerMuted }]}>
                    <AlertTriangle size={14} color={colors.danger} style={styles.bannerIcon} />
                    <Text style={[styles.caption, { color: colors.danger, flex: 1, minWidth: 0 }]}>
                      {conn.last_error}
                    </Text>
                  </View>
                ) : null}

                {/* Auto-Sync Switch */}
                <View style={[styles.switchRow, { borderTopColor: colors.borderSubtle }]}>
                  <View style={styles.flex1}>
                    <Text style={[styles.bodyMed, { color: colors.text }]}>Auto-Sync</Text>
                    <Text style={[styles.micro, { color: colors.textSubtle }]}>
                      {conn.sync_enabled
                        ? 'Included in scheduled background syncs'
                        : 'Paused — manual sync only'}
                    </Text>
                  </View>
                  {togglingId === conn.id ? (
                    <ActivityIndicator size="small" color={colors.primaryBright} />
                  ) : (
                    <Switch
                      value={conn.sync_enabled}
                      onValueChange={(next) => void handleToggleAutoSync(conn, next)}
                      ios_backgroundColor={colors.border}
                      trackColor={{ false: colors.border, true: colors.primary }}
                    />
                  )}
                </View>

                {/* Primary Sync Actions */}
                <View style={styles.actionRow}>
                  <Pressable
                    disabled={isSyncing}
                    onPress={() => void handleSync(conn, false)}
                    style={[
                      styles.actionBtn,
                      {
                        backgroundColor: colors.primaryMuted,
                        borderColor: colors.primary,
                        opacity: isSyncing && syncingMode !== 'delta' ? 0.5 : 1,
                      },
                    ]}
                  >
                    {isSyncing && syncingMode === 'delta' ? (
                      <ActivityIndicator size="small" color={colors.primaryBright} />
                    ) : (
                      <RefreshCw size={14} color={colors.primaryBright} />
                    )}
                    <Text style={[styles.captionBold, { color: colors.primaryBright }]}>Sync</Text>
                  </Pressable>

                  <Pressable
                    disabled={isSyncing}
                    onPress={() => void handleSync(conn, true)}
                    style={[
                      styles.actionBtn,
                      {
                        backgroundColor: colors.surfaceAlt,
                        borderColor: colors.border,
                        opacity: isSyncing && syncingMode !== 'full' ? 0.5 : 1,
                      },
                    ]}
                  >
                    {isSyncing && syncingMode === 'full' ? (
                      <ActivityIndicator size="small" color={colors.text} />
                    ) : (
                      <RefreshCw size={14} color={colors.textMuted} />
                    )}
                    <Text style={[styles.captionBold, { color: colors.text }]}>Full</Text>
                  </Pressable>

                  <Pressable
                    onPress={() => void handleOpenHistory(conn)}
                    style={[
                      styles.actionBtn,
                      { backgroundColor: colors.surfaceAlt, borderColor: colors.border },
                    ]}
                  >
                    <History size={14} color={colors.info} />
                    <Text style={[styles.captionBold, { color: colors.info }]}>History</Text>
                  </Pressable>
                </View>

                {/* Destructive Actions */}
                <View style={styles.secondaryActionRow}>
                  <Pressable
                    disabled={purgingId === conn.id}
                    onPress={() => handlePurgeData(conn)}
                    style={[
                      styles.secondaryBtn,
                      { backgroundColor: colors.warningMuted, borderColor: colors.warning },
                    ]}
                  >
                    {purgingId === conn.id ? (
                      <ActivityIndicator size="small" color={colors.warning} />
                    ) : (
                      <Text style={[styles.captionBold, { color: colors.warning }]}>
                        Purge Data
                      </Text>
                    )}
                  </Pressable>

                  <Pressable
                    onPress={() => handleOpenDelete(conn)}
                    style={[
                      styles.secondaryBtn,
                      { backgroundColor: colors.dangerMuted, borderColor: colors.danger },
                    ]}
                  >
                    <Trash2 size={14} color={colors.danger} />
                    <Text style={[styles.captionBold, { color: colors.danger }]}>Delete</Text>
                  </Pressable>
                </View>
              </View>
            );
          })
        )}
      </ScrollView>

      {/* Add SimpleFIN Modal */}
      <Modal
        visible={showAddModal}
        transparent
        animationType="slide"
        onRequestClose={handleCloseAddModal}
      >
        <KeyboardAvoidingView
          behavior={Platform.OS === 'ios' ? 'padding' : undefined}
          style={[styles.backdrop, { backgroundColor: colors.overlay }]}
        >
          <Pressable style={StyleSheet.absoluteFill} onPress={handleCloseAddModal} />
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
            <View style={styles.modalHeader}>
              <Text style={[styles.modalTitle, { color: colors.text }]} numberOfLines={1}>
                Add SimpleFIN Connection
              </Text>
              <Pressable
                onPress={handleCloseAddModal}
                style={[styles.closeBtn, { backgroundColor: colors.surfaceAlt }]}
              >
                <X size={18} color={colors.textMuted} />
              </Pressable>
            </View>

            <ScrollView
              style={styles.modalScroll}
              contentContainerStyle={styles.modalContent}
              keyboardShouldPersistTaps="handled"
              keyboardDismissMode="on-drag"
            >
              <Text style={[styles.caption, { color: colors.textMuted, marginBottom: spacing.sm }]}>
                Paste your one-time base64 setup token from SimpleFIN Bridge to claim your access
                URL and start syncing accounts.
              </Text>

              {sfinError ? (
                <View style={[styles.feedbackBox, { backgroundColor: colors.dangerMuted }]}>
                  <Text style={[styles.caption, { color: colors.danger }]}>{sfinError}</Text>
                </View>
              ) : null}

              <Text style={[styles.label, { color: colors.textMuted }]}>Setup Token</Text>
              <TextInput
                style={[
                  styles.input,
                  {
                    backgroundColor: colors.inputBg,
                    borderColor: colors.border,
                    color: colors.text,
                  },
                ]}
                placeholder="aHR0cHM6Ly9iZXRhLWJyaWRnZS5zaW1wbGVmaW4ub3Jn..."
                placeholderTextColor={colors.textSubtle}
                autoCapitalize="none"
                autoCorrect={false}
                keyboardAppearance={colors.mode}
                value={sfinToken}
                onChangeText={setSfinToken}
              />

              <Text style={[styles.label, { color: colors.textMuted }]}>
                Institution Label (optional)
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
                placeholder="e.g. SimpleFIN Bridge"
                placeholderTextColor={colors.textSubtle}
                keyboardAppearance={colors.mode}
                value={sfinLabel}
                onChangeText={setSfinLabel}
              />

              <Pressable
                disabled={sfinBusy}
                onPress={() => void handleConnectSimpleFIN()}
                style={[
                  styles.primarySubmitBtn,
                  { backgroundColor: colors.primary, opacity: sfinBusy ? 0.7 : 1 },
                ]}
              >
                {sfinBusy ? (
                  <ActivityIndicator color="#FFFFFF" />
                ) : (
                  <Text style={styles.primarySubmitText}>Connect & Sync</Text>
                )}
              </Pressable>
            </ScrollView>
          </View>
        </KeyboardAvoidingView>
      </Modal>

      {/* Sync History Modal */}
      <Modal
        visible={historyConn !== null}
        transparent
        animationType="slide"
        onRequestClose={handleCloseHistory}
      >
        <View style={[styles.backdrop, { backgroundColor: colors.overlay }]}>
          <Pressable style={StyleSheet.absoluteFill} onPress={handleCloseHistory} />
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
            <View style={styles.modalHeader}>
              <Text style={[styles.modalTitle, { color: colors.text }]} numberOfLines={1}>
                Sync History{historyConn ? ` · ${historyConn.institution_name}` : ''}
              </Text>
              <Pressable
                onPress={handleCloseHistory}
                style={[styles.closeBtn, { backgroundColor: colors.surfaceAlt }]}
              >
                <X size={18} color={colors.textMuted} />
              </Pressable>
            </View>

            <ScrollView
              style={styles.modalScroll}
              contentContainerStyle={styles.modalContent}
              keyboardDismissMode="on-drag"
            >
              {historyLoading ? (
                <ActivityIndicator color={colors.primaryBright} style={{ marginVertical: 28 }} />
              ) : historyError ? (
                <View style={[styles.feedbackBox, { backgroundColor: colors.dangerMuted }]}>
                  <Text style={[styles.caption, { color: colors.danger }]}>{historyError}</Text>
                </View>
              ) : historyRuns.length === 0 ? (
                <Text
                  style={[
                    styles.caption,
                    { color: colors.textSubtle, textAlign: 'center', marginVertical: 24 },
                  ]}
                >
                  No sync runs recorded for this connection yet.
                </Text>
              ) : (
                historyRuns.map((run) => {
                  const isOk = run.status === 'success';
                  const isRunning = run.status === 'running';
                  const pillBg = isOk
                    ? colors.primaryMuted
                    : isRunning
                      ? colors.infoMuted
                      : colors.dangerMuted;
                  const pillFg = isOk
                    ? colors.primaryBright
                    : isRunning
                      ? colors.info
                      : colors.danger;
                  return (
                    <View
                      key={run.id}
                      style={[
                        styles.runCard,
                        {
                          backgroundColor: colors.surfaceAlt,
                          borderColor: colors.borderSubtle,
                        },
                      ]}
                    >
                      <View style={styles.runTopRow}>
                        <Text
                          style={[styles.captionBold, styles.tabular, { color: colors.text }]}
                          numberOfLines={1}
                        >
                          {formatTimestamp(run.started_at)}
                        </Text>
                        <View style={[styles.statusPill, { backgroundColor: pillBg }]}>
                          <Text style={[styles.micro, { color: pillFg }]}>
                            {run.status.toUpperCase()}
                          </Text>
                        </View>
                      </View>
                      <View style={styles.runStatsRow}>
                        <Text
                          style={[styles.micro, styles.tabular, { color: colors.primaryBright }]}
                          numberOfLines={1}
                        >
                          +{run.added_count} added
                        </Text>
                        <Text
                          style={[styles.micro, styles.tabular, { color: colors.textMuted }]}
                          numberOfLines={1}
                        >
                          ~{run.updated_count} updated
                        </Text>
                        <Text
                          style={[styles.micro, styles.tabular, { color: colors.warning }]}
                          numberOfLines={1}
                        >
                          -{run.removed_count} removed
                        </Text>
                      </View>
                      {run.error_message ? (
                        <Text style={[styles.caption, { color: colors.danger, marginTop: 6 }]}>
                          {run.error_message}
                        </Text>
                      ) : null}
                    </View>
                  );
                })
              )}
            </ScrollView>
          </View>
        </View>
      </Modal>

      {/* Delete Connection Options Modal */}
      <Modal
        visible={deleteConn !== null}
        transparent
        animationType="slide"
        onRequestClose={handleCloseDelete}
      >
        <View style={[styles.backdrop, { backgroundColor: colors.overlay }]}>
          <Pressable style={StyleSheet.absoluteFill} onPress={handleCloseDelete} />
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
            <View style={styles.modalHeader}>
              <Text style={[styles.modalTitle, { color: colors.text }]} numberOfLines={1}>
                Delete Connection
              </Text>
              <Pressable
                onPress={handleCloseDelete}
                style={[styles.closeBtn, { backgroundColor: colors.surfaceAlt }]}
              >
                <X size={18} color={colors.textMuted} />
              </Pressable>
            </View>

            <View style={styles.modalContent}>
              <Text style={[styles.caption, { color: colors.textMuted, marginBottom: spacing.md }]}>
                Choose what happens to linked data when removing{' '}
                <Text style={{ color: colors.text, fontWeight: '600' }}>
                  {deleteConn?.institution_name}
                </Text>
                .
              </Text>

              <View
                style={[
                  styles.deleteOptionRow,
                  { backgroundColor: colors.surfaceAlt, borderColor: colors.borderSubtle },
                ]}
              >
                <View style={styles.flex1}>
                  <Text style={[styles.bodyMed, { color: colors.text }]}>
                    Delete linked data
                  </Text>
                  <Text style={[styles.micro, { color: colors.textSubtle }]}>
                    Remove {deleteConn?.account_count ?? 0} account
                    {(deleteConn?.account_count ?? 0) === 1 ? '' : 's'} & their transactions
                  </Text>
                </View>
                <Switch
                  value={deleteData}
                  onValueChange={setDeleteData}
                  ios_backgroundColor={colors.border}
                  trackColor={{ false: colors.border, true: colors.danger }}
                />
              </View>

              {deleteConn?.provider === 'plaid' ? (
                <View
                  style={[
                    styles.deleteOptionRow,
                    {
                      backgroundColor: colors.surfaceAlt,
                      borderColor: colors.borderSubtle,
                      marginTop: spacing.sm,
                    },
                  ]}
                >
                  <View style={styles.flex1}>
                    <Text style={[styles.bodyMed, { color: colors.text }]}>
                      Revoke at Plaid
                    </Text>
                    <Text style={[styles.micro, { color: colors.textSubtle }]}>
                      Disconnect access token on Plaid’s servers
                    </Text>
                  </View>
                  <Switch
                    value={revokeProvider}
                    onValueChange={setRevokeProvider}
                    ios_backgroundColor={colors.border}
                    trackColor={{ false: colors.border, true: colors.primary }}
                  />
                </View>
              ) : null}

              <View style={styles.deleteBtnRow}>
                <Pressable
                  disabled={deleteBusy}
                  onPress={handleCloseDelete}
                  style={[styles.cancelBtn, { borderColor: colors.border }]}
                >
                  <Text style={[styles.captionBold, { color: colors.textMuted }]}>Cancel</Text>
                </Pressable>
                <Pressable
                  disabled={deleteBusy}
                  onPress={handleConfirmDelete}
                  style={[
                    styles.confirmDeleteBtn,
                    { backgroundColor: colors.danger, opacity: deleteBusy ? 0.7 : 1 },
                  ]}
                >
                  {deleteBusy ? (
                    <ActivityIndicator color="#FFFFFF" />
                  ) : (
                    <Text style={styles.primarySubmitText}>Delete Connection</Text>
                  )}
                </Pressable>
              </View>
            </View>
          </View>
        </View>
      </Modal>
    </View>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1 },
  scrollContent: {
    padding: spacing.lg,
    gap: spacing.md,
  },
  headerRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.md,
  },
  screenTitle: {
    ...typography.title,
    flex: 1,
    minWidth: 0,
  },
  headerBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    paddingHorizontal: spacing.md,
    height: 36,
    borderRadius: radius.md,
    flexShrink: 0,
  },
  headerBtnText: {
    ...typography.captionBold,
    color: '#FFFFFF',
  },
  infoBanner: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: spacing.sm,
    padding: spacing.md,
    borderRadius: radius.md,
    borderWidth: 1,
  },
  bannerIcon: { marginTop: 2, flexShrink: 0 },
  kpiRow: {
    flexDirection: 'row',
    gap: spacing.sm,
  },
  kpiCard: {
    flex: 1,
    minWidth: 0,
    borderRadius: radius.md,
    borderWidth: 1,
    paddingVertical: spacing.sm + 2,
    paddingHorizontal: spacing.md,
  },
  kpiValue: {
    ...typography.heading,
    ...tabularNums,
    marginTop: 2,
  },
  feedbackBox: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: spacing.sm,
    padding: spacing.md,
    borderRadius: radius.md,
  },
  emptyCard: {
    borderRadius: radius.lg,
    borderWidth: 1,
    padding: spacing.xxl,
    alignItems: 'center',
    justifyContent: 'center',
  },
  card: {
    borderRadius: radius.lg,
    borderWidth: 1,
    padding: spacing.lg,
    gap: spacing.md,
  },
  cardTopRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
  },
  instDot: {
    width: 40,
    height: 40,
    borderRadius: radius.md,
    alignItems: 'center',
    justifyContent: 'center',
    flexShrink: 0,
  },
  instInitial: {
    ...typography.bodyBold,
    color: '#FFFFFF',
  },
  badgeRow: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    alignItems: 'center',
    gap: spacing.xs + 2,
    marginTop: 4,
  },
  badge: {
    paddingHorizontal: 8,
    paddingVertical: 2,
    borderRadius: radius.full,
    borderWidth: 1,
  },
  statusPill: {
    paddingHorizontal: 8,
    paddingVertical: 2,
    borderRadius: radius.full,
    flexShrink: 0,
  },
  metaRow: {
    flexDirection: 'row',
    borderRadius: radius.md,
    borderWidth: 1,
    padding: spacing.sm + 2,
    gap: spacing.md,
  },
  metaCol: {
    flex: 1,
    minWidth: 0,
  },
  errorCallout: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: spacing.sm,
    padding: spacing.sm + 2,
    borderRadius: radius.md,
  },
  switchRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    borderTopWidth: 1,
    paddingTop: spacing.md,
    gap: spacing.md,
  },
  actionRow: {
    flexDirection: 'row',
    gap: spacing.sm,
  },
  actionBtn: {
    flex: 1,
    minWidth: 0,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 6,
    height: 40,
    borderRadius: radius.md,
    borderWidth: 1,
  },
  secondaryActionRow: {
    flexDirection: 'row',
    gap: spacing.sm,
  },
  secondaryBtn: {
    flex: 1,
    minWidth: 0,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 6,
    height: 36,
    borderRadius: radius.md,
    borderWidth: 1,
  },
  backdrop: {
    flex: 1,
    justifyContent: 'flex-end',
  },
  sheet: {
    maxHeight: '86%',
    borderTopLeftRadius: radius.xl,
    borderTopRightRadius: radius.xl,
    borderTopWidth: 1,
  },
  handleWrap: { alignItems: 'center', paddingVertical: spacing.sm },
  handle: { width: 40, height: 4, borderRadius: 2 },
  modalHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: spacing.lg,
    paddingBottom: spacing.md,
    gap: spacing.md,
  },
  modalTitle: {
    ...typography.heading,
    flex: 1,
    minWidth: 0,
  },
  closeBtn: {
    width: 32,
    height: 32,
    borderRadius: radius.full,
    alignItems: 'center',
    justifyContent: 'center',
    flexShrink: 0,
  },
  modalScroll: { flexShrink: 1 },
  modalContent: {
    paddingHorizontal: spacing.lg,
    paddingBottom: spacing.lg,
  },
  label: {
    ...typography.captionBold,
    marginBottom: spacing.xs,
    marginTop: spacing.md,
  },
  input: {
    borderWidth: 1,
    borderRadius: radius.md,
    paddingHorizontal: spacing.md,
    paddingVertical: 0,
    height: 46,
    ...typography.body,
  },
  primarySubmitBtn: {
    height: 48,
    borderRadius: radius.md,
    alignItems: 'center',
    justifyContent: 'center',
    marginTop: spacing.lg,
  },
  primarySubmitText: {
    ...typography.bodyBold,
    color: '#FFFFFF',
  },
  runCard: {
    borderRadius: radius.md,
    borderWidth: 1,
    padding: spacing.md,
    marginBottom: spacing.sm,
  },
  runTopRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
  },
  runStatsRow: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: spacing.md,
    marginTop: spacing.xs + 2,
  },
  deleteOptionRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    borderRadius: radius.md,
    borderWidth: 1,
    padding: spacing.md,
    gap: spacing.md,
  },
  deleteBtnRow: {
    flexDirection: 'row',
    gap: spacing.sm,
    marginTop: spacing.lg,
  },
  cancelBtn: {
    flex: 1,
    height: 46,
    borderRadius: radius.md,
    borderWidth: 1,
    alignItems: 'center',
    justifyContent: 'center',
  },
  confirmDeleteBtn: {
    flex: 1,
    height: 46,
    borderRadius: radius.md,
    alignItems: 'center',
    justifyContent: 'center',
  },
  flex1: { flex: 1, minWidth: 0 },
  tabular: { ...tabularNums },
  bodyMed: { ...typography.bodyMedium },
  bodyBold: { ...typography.bodyBold },
  caption: { ...typography.caption },
  captionBold: { ...typography.captionBold },
  micro: { ...typography.micro },
});
