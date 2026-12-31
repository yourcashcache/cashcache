import React, { useCallback, useEffect, useState } from 'react';
import {
  ActivityIndicator,
  Alert,
  Pressable,
  RefreshControl,
  ScrollView,
  StyleSheet,
  Switch,
  Text,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import {
  Eye,
  Fingerprint,
  LogOut,
  Moon,
  Server,
  Smartphone,
  Sun,
  Trash2,
} from 'lucide-react-native';
import type { DeviceTokenInfo } from '@cashcache/core';
import { useAuth } from '@/context/AuthContext';
import { radius, spacing, typography } from '@/theme';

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

export default function SettingsScreen() {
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
  const insets = useSafeAreaInsets();

  const [devices, setDevices] = useState<DeviceTokenInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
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
        const res = await api.listDevices();
        setDevices(res.devices ?? []);
      } catch {
        // leave empty on error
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
    Alert.alert('Revoke Device', `Remove access for "${dev.device_name}"?`, [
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
    ]);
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
      {/* Preferences & Security */}
      <View
        style={[
          styles.card,
          { backgroundColor: colors.surface, borderColor: colors.border },
        ]}
      >
        <Text style={[styles.sectionTitle, { color: colors.text, marginBottom: spacing.sm }]}>
          Preferences & Privacy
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
        {loading && devices.length === 0 ? (
          <ActivityIndicator color={colors.primaryBright} style={{ marginVertical: 12 }} />
        ) : devices.length === 0 ? (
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
                  <Text
                    style={[styles.bodyMed, { color: colors.text, flexShrink: 1 }]}
                    numberOfLines={1}
                  >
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
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1 },
  scrollContent: {
    padding: spacing.lg,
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
  sectionTitle: { ...typography.heading },
  flex1: { flex: 1, minWidth: 0 },
  micro: { ...typography.micro },
  caption: { ...typography.caption },
  captionBold: { ...typography.captionBold },
  bodyMed: { ...typography.bodyMedium },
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
    flexShrink: 0,
  },
  revokeBtn: {
    width: 36,
    height: 36,
    borderRadius: radius.md,
    alignItems: 'center',
    justifyContent: 'center',
    flexShrink: 0,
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
});
