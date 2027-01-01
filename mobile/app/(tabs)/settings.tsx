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
  Bell,
  ChevronDown,
  ChevronUp,
  CreditCard,
  Database,
  Eye,
  Fingerprint,
  Globe,
  KeyRound,
  Landmark,
  Lock,
  LogOut,
  Moon,
  Plus,
  Server,
  Shield,
  ShieldCheck,
  Smartphone,
  Sun,
  Trash2,
  Users,
  X,
} from 'lucide-react-native';
import type {
  BackupInfo,
  CardRewardsSettings,
  CMSIntegrationStatus,
  DeviceTokenInfo,
  ExternalServicesPrefs,
  ExternalServicesStatus,
  NotificationPrefs,
  TaxProfileResponse,
  TOTPSetupResponse,
  User,
} from '@cashcache/core';
import { TaxProfileSheet } from '@/components/TaxProfileSheet';
import { useAuth } from '@/context/AuthContext';
import { radius, spacing, tabularNums, typography } from '@/theme';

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

function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

function filingStatusLabel(status?: string): string {
  switch (status) {
    case 'mfj':
      return 'Married Filing Jointly';
    case 'hoh':
      return 'Head of Household';
    case 'mfs':
      return 'Married Filing Separately';
    case 'single':
      return 'Single';
    default:
      return status || 'Single';
  }
}

const DEFAULT_PREFS: NotificationPrefs = {
  enabled: true,
  privacy_mode: true,
  large_transaction_enabled: true,
  large_transaction_cents: 50000,
  large_transaction_direction: 'outflows',
  low_balance_enabled: true,
  low_balance_cents: 50000,
  low_balance_days: 30,
  upcoming_bills_enabled: true,
  upcoming_bills_days: 2,
  sync_errors_enabled: true,
  duplicates_enabled: true,
  price_hikes_enabled: true,
  uncategorized_enabled: false,
  uncategorized_min_count: 3,
  quiet_hours_enabled: false,
  quiet_start_hour: 22,
  quiet_end_hour: 7,
  timezone: 'UTC',
};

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
  const isOwner = user?.role === 'owner';

  const [devices, setDevices] = useState<DeviceTokenInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [revokingId, setRevokingId] = useState<string | null>(null);

  // Tax Profile state
  const [taxData, setTaxData] = useState<TaxProfileResponse | null>(null);
  const [taxSheetOpen, setTaxSheetOpen] = useState(false);

  // Notifications state
  const [notifExpanded, setNotifExpanded] = useState(false);
  const [notifPrefs, setNotifPrefs] = useState<NotificationPrefs>(DEFAULT_PREFS);
  const [largeTxnDollars, setLargeTxnDollars] = useState('500');
  const [lowBalanceDollars, setLowBalanceDollars] = useState('500');
  const [lowBalanceDays, setLowBalanceDays] = useState('30');
  const [upcomingBillsDays, setUpcomingBillsDays] = useState('2');
  const [uncatMinCount, setUncatMinCount] = useState('3');
  const [quietStart, setQuietStart] = useState('22');
  const [quietEnd, setQuietEnd] = useState('7');
  const [notifTimezone, setNotifTimezone] = useState('UTC');
  const [notifError, setNotifError] = useState<string | null>(null);
  const [notifSavedMsg, setNotifSavedMsg] = useState<string | null>(null);
  const [savingNotifs, setSavingNotifs] = useState(false);

  // Security state
  const [totpEnabled, setTotpEnabled] = useState(Boolean(user?.totp_enabled));
  const [revokingSessions, setRevokingSessions] = useState(false);

  // Change Password modal
  const [pwModalOpen, setPwModalOpen] = useState(false);
  const [curPass, setCurPass] = useState('');
  const [newPass, setNewPass] = useState('');
  const [confirmPass, setConfirmPass] = useState('');
  const [pwBusy, setPwBusy] = useState(false);
  const [pwError, setPwError] = useState<string | null>(null);

  // 2FA TOTP modal
  const [totpModalOpen, setTotpModalOpen] = useState(false);
  const [totpSetup, setTotpSetup] = useState<TOTPSetupResponse | null>(null);
  const [totpPassword, setTotpPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');
  const [totpBusy, setTotpBusy] = useState(false);
  const [totpError, setTotpError] = useState<string | null>(null);

  // Owner Admin state
  const [backupEngine, setBackupEngine] = useState<'sqlite' | 'postgres'>('sqlite');
  const [backups, setBackups] = useState<BackupInfo[]>([]);
  const [creatingBackup, setCreatingBackup] = useState(false);
  const [household, setHousehold] = useState<User[]>([]);
  const [adminError, setAdminError] = useState<string | null>(null);

  // Add User modal
  const [addUserOpen, setAddUserOpen] = useState(false);
  const [newUsername, setNewUsername] = useState('');
  const [newUserPass, setNewUserPass] = useState('');
  const [newUserRole, setNewUserRole] = useState<'member' | 'owner'>('member');
  const [addingUser, setAddingUser] = useState(false);
  const [addUserError, setAddUserError] = useState<string | null>(null);

  // External Internet Services toggles (owner only)
  const [extServices, setExtServices] = useState<ExternalServicesStatus>({
    market_quotes_enabled: true,
    expense_ratios_enabled: false,
    mortgage_rates_enabled: true,
    institution_icons_enabled: true,
    market_data_env_enabled: true,
  });
  const [extBusy, setExtBusy] = useState(false);

  // CMS Marketplace API key (owner only)
  const [cmsStatus, setCmsStatus] = useState<CMSIntegrationStatus>({
    configured: false,
    source: 'none',
  });
  const [cmsKeyInput, setCmsKeyInput] = useState('');
  const [cmsBusy, setCmsBusy] = useState(false);
  const [cmsMsg, setCmsMsg] = useState<string | null>(null);
  const [cmsErr, setCmsErr] = useState<string | null>(null);

  // Opt-in Credit Card Rewards Optimizer
  const OPENCARD_DB_URL =
    'https://cdn.jsdelivr.net/gh/thedavidweng/opencard-db@main/exports/cards-all.json';
  const [rewardsSettings, setRewardsSettings] = useState<CardRewardsSettings>({
    enabled: false,
    catalog_source: 'builtin',
    catalog_version: '',
    card_count: 0,
  });
  const [rewardsUrl, setRewardsUrl] = useState('');
  const [rewardsBusy, setRewardsBusy] = useState(false);
  const [rewardsMsg, setRewardsMsg] = useState<string | null>(null);
  const [rewardsErr, setRewardsErr] = useState<string | null>(null);

  useEffect(() => {
    setTotpEnabled(Boolean(user?.totp_enabled));
  }, [user?.totp_enabled]);

  const applyPrefsToInputs = (p: NotificationPrefs) => {
    setNotifPrefs(p);
    setLargeTxnDollars(String(Math.round((p.large_transaction_cents ?? 50000) / 100)));
    setLowBalanceDollars(String(Math.round((p.low_balance_cents ?? 50000) / 100)));
    setLowBalanceDays(String(p.low_balance_days ?? 30));
    setUpcomingBillsDays(String(p.upcoming_bills_days ?? 2));
    setUncatMinCount(String(p.uncategorized_min_count ?? 3));
    setQuietStart(String(p.quiet_start_hour ?? 22));
    setQuietEnd(String(p.quiet_end_hour ?? 7));
    setNotifTimezone(p.timezone || 'UTC');
  };

  const load = useCallback(
    async (isRefresh = false) => {
      if (isRefresh) {
        api.invalidateApiCache();
        setRefreshing(true);
      } else {
        setLoading(true);
      }
      setNotifError(null);
      setAdminError(null);

      try {
        const tasks: Promise<void>[] = [
          api
            .listDevices()
            .then((res) => setDevices(res.devices ?? []))
            .catch(() => {}),
          api
            .getTaxProfile()
            .then((res) => setTaxData(res))
            .catch(() => {}),
          api
            .getCardRewardsSettings()
            .then((res) => {
              setRewardsSettings(res);
              setRewardsUrl(res.auto_sync_url || res.catalog_url || '');
            })
            .catch(() => {}),
          api
            .notificationStatus()
            .then((res) => {
              if (res.prefs) applyPrefsToInputs(res.prefs);
            })
            .catch((e) => {
              setNotifError(e instanceof Error ? e.message : 'Unable to load notifications.');
            }),
        ];

        if (isOwner) {
          tasks.push(
            api
              .listBackups()
              .then((res) => {
                setBackupEngine(res.engine);
                setBackups(res.backups ?? []);
              })
              .catch((e) => {
                setAdminError(e instanceof Error ? e.message : 'Unable to load backups.');
              }),
            api
              .listUsers()
              .then((res) => setHousehold(res.users ?? []))
              .catch((e) => {
                setAdminError(e instanceof Error ? e.message : 'Unable to load users.');
              }),
            api
              .getCMSIntegration()
              .then((res) => setCmsStatus(res))
              .catch(() => {}),
            api
              .getExternalServices()
              .then((res) => setExtServices(res))
              .catch(() => {})
          );
        }

        await Promise.all(tasks);
      } finally {
        setLoading(false);
        setRefreshing(false);
      }
    },
    [api, isOwner]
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

  const handleSaveNotifications = async () => {
    const lTxn = Number(largeTxnDollars);
    const lBal = Number(lowBalanceDollars);
    const lDays = Math.round(Number(lowBalanceDays));
    const uDays = Math.round(Number(upcomingBillsDays));
    const uCount = Math.round(Number(uncatMinCount));
    const qStart = Math.round(Number(quietStart));
    const qEnd = Math.round(Number(quietEnd));

    if (!Number.isFinite(lTxn) || lTxn < 0) {
      setNotifError('Large transaction threshold must be 0 or greater.');
      return;
    }
    if (!Number.isFinite(lBal) || lBal < 0) {
      setNotifError('Low balance threshold must be 0 or greater.');
      return;
    }
    if (!Number.isFinite(qStart) || qStart < 0 || qStart > 23) {
      setNotifError('Quiet start hour must be between 0 and 23.');
      return;
    }
    if (!Number.isFinite(qEnd) || qEnd < 0 || qEnd > 23) {
      setNotifError('Quiet end hour must be between 0 and 23.');
      return;
    }

    const payload: NotificationPrefs = {
      ...notifPrefs,
      large_transaction_cents: Math.round(lTxn * 100),
      low_balance_cents: Math.round(lBal * 100),
      low_balance_days: Number.isFinite(lDays) && lDays > 0 ? lDays : 30,
      upcoming_bills_days: Number.isFinite(uDays) && uDays >= 0 ? uDays : 2,
      uncategorized_min_count: Number.isFinite(uCount) && uCount > 0 ? uCount : 3,
      quiet_start_hour: qStart,
      quiet_end_hour: qEnd,
      timezone: notifTimezone.trim() || 'UTC',
    };

    setSavingNotifs(true);
    setNotifError(null);
    setNotifSavedMsg(null);
    try {
      const saved = await api.updateNotificationPrefs(payload);
      applyPrefsToInputs(saved);
      setNotifSavedMsg('Notification preferences saved.');
    } catch (e) {
      setNotifError(e instanceof Error ? e.message : 'Failed to save notification settings.');
    } finally {
      setSavingNotifs(false);
    }
  };

  const handleOpenPasswordModal = () => {
    setCurPass('');
    setNewPass('');
    setConfirmPass('');
    setPwError(null);
    setPwModalOpen(true);
  };

  const handleChangePassword = async () => {
    if (!curPass || !newPass) {
      setPwError('Enter both your current and new password.');
      return;
    }
    if (newPass !== confirmPass) {
      setPwError('New passwords do not match.');
      return;
    }
    setPwBusy(true);
    setPwError(null);
    try {
      await api.changePassword(curPass, newPass);
      setPwModalOpen(false);
      Alert.alert('Password Updated', 'Your password has been changed successfully.');
    } catch (e) {
      setPwError(e instanceof Error ? e.message : 'Failed to update password.');
    } finally {
      setPwBusy(false);
    }
  };

  const handleOpenTotpModal = async () => {
    setTotpPassword('');
    setTotpCode('');
    setTotpError(null);
    setTotpSetup(null);
    setTotpModalOpen(true);

    if (!totpEnabled) {
      setTotpBusy(true);
      try {
        const res = await api.setupTOTP();
        setTotpSetup(res);
      } catch (e) {
        setTotpError(e instanceof Error ? e.message : 'Unable to start 2FA setup.');
      } finally {
        setTotpBusy(false);
      }
    }
  };

  const handleConfirmTotp = async () => {
    if (!totpPassword || !totpCode.trim()) {
      setTotpError('Enter your password and the 6-digit authenticator code.');
      return;
    }
    setTotpBusy(true);
    setTotpError(null);
    try {
      if (totpEnabled) {
        const res = await api.disableTOTP(totpPassword, totpCode.trim());
        setTotpEnabled(Boolean(res.totp_enabled));
        setTotpModalOpen(false);
        Alert.alert('2FA Disabled', 'Two-factor authentication has been turned off.');
      } else {
        const res = await api.enableTOTP(totpPassword, totpCode.trim());
        setTotpEnabled(Boolean(res.totp_enabled));
        setTotpModalOpen(false);
        Alert.alert('2FA Enabled', 'Two-factor authentication is now active on your account.');
      }
    } catch (e) {
      setTotpError(e instanceof Error ? e.message : 'Failed to update 2FA.');
    } finally {
      setTotpBusy(false);
    }
  };

  const handleRevokeOtherSessions = () => {
    Alert.alert(
      'Revoke Other Browser Sessions',
      'Sign out all other web browser sessions for your account? This mobile device stays connected.',
      [
        { text: 'Cancel', style: 'cancel' },
        {
          text: 'Revoke Others',
          style: 'destructive',
          onPress: async () => {
            setRevokingSessions(true);
            try {
              await api.revokeOtherSessions();
              Alert.alert('Sessions Revoked', 'All other browser sessions have been signed out.');
            } catch (e) {
              Alert.alert(
                'Revoke Failed',
                e instanceof Error ? e.message : 'Unable to revoke other sessions.'
              );
            } finally {
              setRevokingSessions(false);
            }
          },
        },
      ]
    );
  };

  const handleCreateBackup = async () => {
    setCreatingBackup(true);
    setAdminError(null);
    try {
      const created = await api.createBackup();
      setBackups((prev) => [created, ...prev]);
      Alert.alert('Backup Created', `Saved ${created.name} (${formatBytes(created.size_bytes)}).`);
    } catch (e) {
      setAdminError(e instanceof Error ? e.message : 'Failed to create backup.');
    } finally {
      setCreatingBackup(false);
    }
  };

  const handleToggleCardRewards = async (next: boolean) => {
    setRewardsBusy(true);
    setRewardsErr(null);
    setRewardsMsg(null);
    try {
      const saved = await api.saveCardRewardsSettings(next);
      setRewardsSettings(saved);
      setRewardsMsg(
        next ? 'Enabled. Open Reports → Card Rewards.' : 'Credit Card Rewards Optimizer disabled.'
      );
    } catch (e) {
      setRewardsErr(e instanceof Error ? e.message : 'Failed to update setting.');
    } finally {
      setRewardsBusy(false);
    }
  };

  const handleRefreshRewardsCatalog = async (overrideUrl?: string) => {
    const targetUrl = (overrideUrl ?? rewardsUrl).trim();
    if (!targetUrl) return;
    if (overrideUrl) setRewardsUrl(overrideUrl);
    setRewardsBusy(true);
    setRewardsErr(null);
    setRewardsMsg(null);
    try {
      const meta = await api.refreshCardRewardsCatalog({ url: targetUrl });
      setRewardsSettings((prev) => ({ ...prev, ...meta }));
      setRewardsMsg(`Updated catalog v${meta.catalog_version} (${meta.card_count} cards).`);
    } catch (e) {
      setRewardsErr(e instanceof Error ? e.message : 'Failed to fetch catalog URL.');
    } finally {
      setRewardsBusy(false);
    }
  };

  const handleSaveRewardsAutoSync = async (enabled: boolean, intervalDays: number) => {
    setRewardsBusy(true);
    setRewardsErr(null);
    setRewardsMsg(null);
    try {
      const targetUrl = rewardsUrl.trim() || OPENCARD_DB_URL;
      const saved = await api.saveCardRewardsAutoSync({
        enabled,
        interval_days: intervalDays,
        url: targetUrl,
      });
      setRewardsSettings(saved);
      if (saved.auto_sync_url) setRewardsUrl(saved.auto_sync_url);
      setRewardsMsg(
        saved.auto_sync_enabled
          ? `Auto-sync enabled (every ${saved.auto_sync_interval_days}d).`
          : 'Auto-sync disabled.'
      );
    } catch (e) {
      setRewardsErr(e instanceof Error ? e.message : 'Failed to save auto-sync schedule.');
    } finally {
      setRewardsBusy(false);
    }
  };

  const handleResetRewardsCatalog = async () => {
    setRewardsBusy(true);
    setRewardsErr(null);
    setRewardsMsg(null);
    try {
      const meta = await api.resetCardRewardsCatalog();
      setRewardsSettings((prev) => ({ ...prev, ...meta }));
      setRewardsUrl('');
      setRewardsMsg(`Reset to built-in catalog (${meta.card_count} cards).`);
    } catch (e) {
      setRewardsErr(e instanceof Error ? e.message : 'Failed to reset catalog.');
    } finally {
      setRewardsBusy(false);
    }
  };

  const saveExtPatch = async (patch: Partial<ExternalServicesPrefs>) => {
    setExtBusy(true);
    try {
      const next = await api.saveExternalServices({
        market_quotes_enabled: extServices.market_quotes_enabled,
        expense_ratios_enabled: extServices.expense_ratios_enabled,
        mortgage_rates_enabled: extServices.mortgage_rates_enabled,
        institution_icons_enabled: extServices.institution_icons_enabled,
        ...patch,
      });
      setExtServices(next);
    } catch (e) {
      Alert.alert(
        'Save Failed',
        e instanceof Error ? e.message : 'Unable to update external service settings.'
      );
    } finally {
      setExtBusy(false);
    }
  };

  const handleSaveCMSKey = async () => {
    const trimmed = cmsKeyInput.trim();
    if (!trimmed) return;
    setCmsBusy(true);
    setCmsErr(null);
    setCmsMsg(null);
    try {
      const next = await api.saveCMSIntegration(trimmed);
      setCmsStatus(next);
      setCmsKeyInput('');
      setCmsMsg('CMS Marketplace API key saved and encrypted.');
    } catch (e) {
      setCmsErr(e instanceof Error ? e.message : 'Failed to save CMS API key.');
    } finally {
      setCmsBusy(false);
    }
  };

  const handleTestCMSKey = async () => {
    setCmsBusy(true);
    setCmsErr(null);
    setCmsMsg(null);
    try {
      const res = await api.testCMSIntegration(cmsKeyInput.trim() || undefined);
      setCmsMsg(`Verified against CMS API (${res.sample_county}).`);
    } catch (e) {
      setCmsErr(e instanceof Error ? e.message : 'CMS API verification failed.');
    } finally {
      setCmsBusy(false);
    }
  };

  const handleRemoveCMSKey = () => {
    Alert.alert(
      'Remove CMS API Key',
      'Remove the UI-saved CMS Marketplace API key? Healthcare estimates will fall back to 2026 state benchmarks.',
      [
        { text: 'Cancel', style: 'cancel' },
        {
          text: 'Remove',
          style: 'destructive',
          onPress: () => {
            void (async () => {
              setCmsBusy(true);
              setCmsErr(null);
              setCmsMsg(null);
              try {
                const next = await api.deleteCMSIntegration();
                setCmsStatus(next);
                setCmsMsg('UI-saved CMS Marketplace API key removed.');
              } catch (e) {
                setCmsErr(e instanceof Error ? e.message : 'Failed to remove key.');
              } finally {
                setCmsBusy(false);
              }
            })();
          },
        },
      ]
    );
  };

  const handleOpenAddUser = () => {
    setNewUsername('');
    setNewUserPass('');
    setNewUserRole('member');
    setAddUserError(null);
    setAddUserOpen(true);
  };

  const handleCreateUser = async () => {
    const uname = newUsername.trim();
    if (!uname || !newUserPass) {
      setAddUserError('Username and password are required.');
      return;
    }
    setAddingUser(true);
    setAddUserError(null);
    try {
      const created = await api.createUser(uname, newUserPass, newUserRole);
      setHousehold((prev) => [...prev, created]);
      setAddUserOpen(false);
    } catch (e) {
      setAddUserError(e instanceof Error ? e.message : 'Failed to add user.');
    } finally {
      setAddingUser(false);
    }
  };

  const handleDeleteUser = (u: User) => {
    Alert.alert('Delete User', `Remove "${u.username}" from this household?`, [
      { text: 'Cancel', style: 'cancel' },
      {
        text: 'Delete',
        style: 'destructive',
        onPress: async () => {
          setAdminError(null);
          try {
            await api.deleteUser(u.id);
            setHousehold((prev) => prev.filter((item) => item.id !== u.id));
          } catch (e) {
            setAdminError(e instanceof Error ? e.message : 'Failed to delete user.');
          }
        },
      },
    ]);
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
        {/* Preferences & Privacy */}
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

        {/* Tax Profile */}
        <View
          style={[
            styles.card,
            { backgroundColor: colors.surface, borderColor: colors.border },
          ]}
        >
          <View style={styles.sectionHeaderBetween}>
            <View style={styles.sectionHeaderInline}>
              <Landmark size={18} color={colors.primaryBright} />
              <Text style={[styles.sectionTitle, { color: colors.text }]} numberOfLines={1}>
                Tax Profile
              </Text>
            </View>
            <Pressable
              onPress={() => setTaxSheetOpen(true)}
              style={[
                styles.compactHeaderBtn,
                { backgroundColor: colors.primaryMuted, borderColor: colors.primary },
              ]}
            >
              <Text style={[styles.captionBold, { color: colors.primaryBright }]}>Edit</Text>
            </Pressable>
          </View>

          {taxData ? (
            <>
              <View style={styles.kpiRow}>
                <View
                  style={[
                    styles.kpiBox,
                    { backgroundColor: colors.surfaceAlt, borderColor: colors.borderSubtle },
                  ]}
                >
                  <Text style={[styles.micro, { color: colors.textSubtle }]} numberOfLines={1}>
                    STATE
                  </Text>
                  <Text
                    style={[styles.kpiVal, { color: colors.text }]}
                    numberOfLines={1}
                    adjustsFontSizeToFit
                    minimumFontScale={0.68}
                  >
                    {taxData.resolved.state_code || 'Unset'}
                  </Text>
                </View>
                <View
                  style={[
                    styles.kpiBox,
                    { backgroundColor: colors.surfaceAlt, borderColor: colors.borderSubtle },
                  ]}
                >
                  <Text style={[styles.micro, { color: colors.textSubtle }]} numberOfLines={1}>
                    COMBINED ORD.
                  </Text>
                  <Text
                    style={[styles.kpiVal, styles.tabular, { color: colors.text }]}
                    numberOfLines={1}
                    adjustsFontSizeToFit
                    minimumFontScale={0.68}
                  >
                    {taxData.resolved.combined_ordinary_pct.toFixed(1)}%
                  </Text>
                </View>
                <View
                  style={[
                    styles.kpiBox,
                    { backgroundColor: colors.surfaceAlt, borderColor: colors.borderSubtle },
                  ]}
                >
                  <Text style={[styles.micro, { color: colors.textSubtle }]} numberOfLines={1}>
                    COMBINED LTCG
                  </Text>
                  <Text
                    style={[styles.kpiVal, styles.tabular, { color: colors.primaryBright }]}
                    numberOfLines={1}
                    adjustsFontSizeToFit
                    minimumFontScale={0.68}
                  >
                    {taxData.resolved.combined_ltcg_pct.toFixed(1)}%
                  </Text>
                </View>
              </View>
              <Text style={[styles.caption, { color: colors.textMuted, marginTop: spacing.sm }]}>
                {taxData.resolved.state_name || 'No state selected'} ·{' '}
                {filingStatusLabel(taxData.profile.filing_status)}
              </Text>
            </>
          ) : (
            <Text style={[styles.caption, { color: colors.textSubtle }]}>
              Configure your state and tax brackets to improve after-tax analytics.
            </Text>
          )}
        </View>

        {/* Notifications */}
        <View
          style={[
            styles.card,
            { backgroundColor: colors.surface, borderColor: colors.border },
          ]}
        >
          <Pressable
            onPress={() => setNotifExpanded((v) => !v)}
            style={styles.sectionHeaderBetween}
          >
            <View style={styles.sectionHeaderInline}>
              <Bell size={18} color={colors.warning} />
              <Text style={[styles.sectionTitle, { color: colors.text }]} numberOfLines={1}>
                Notifications
              </Text>
            </View>
            <View style={styles.notifHeaderRight}>
              <View
                style={[
                  styles.statusBadge,
                  {
                    backgroundColor: notifPrefs.enabled
                      ? colors.primaryMuted
                      : colors.surfaceAlt,
                  },
                ]}
              >
                <Text
                  style={[
                    styles.micro,
                    { color: notifPrefs.enabled ? colors.primaryBright : colors.textSubtle },
                  ]}
                >
                  {notifPrefs.enabled ? 'ON' : 'OFF'}
                </Text>
              </View>
              {notifExpanded ? (
                <ChevronUp size={18} color={colors.textMuted} />
              ) : (
                <ChevronDown size={18} color={colors.textMuted} />
              )}
            </View>
          </Pressable>

          {notifError ? (
            <View style={[styles.feedbackBox, { backgroundColor: colors.dangerMuted }]}>
              <Text style={[styles.caption, { color: colors.danger }]}>{notifError}</Text>
            </View>
          ) : null}
          {notifSavedMsg ? (
            <View style={[styles.feedbackBox, { backgroundColor: colors.primaryMuted }]}>
              <Text style={[styles.caption, { color: colors.primaryBright }]}>{notifSavedMsg}</Text>
            </View>
          ) : null}

          {!notifExpanded ? (
            <Text style={[styles.caption, { color: colors.textMuted, marginTop: spacing.xs }]}>
              Tap to configure alert thresholds, categories, privacy mode, and quiet hours.
            </Text>
          ) : (
            <View style={styles.notifBody}>
              {/* Master toggles */}
              <View style={[styles.settingRow, { borderBottomColor: colors.borderSubtle }]}>
                <Text style={[styles.bodyMed, { color: colors.text }]}>Enable Alerts</Text>
                <Switch
                  value={notifPrefs.enabled}
                  onValueChange={(v) => setNotifPrefs((p) => ({ ...p, enabled: v }))}
                  ios_backgroundColor={colors.border}
                  trackColor={{ false: colors.border, true: colors.primary }}
                />
              </View>

              <View style={[styles.settingRow, { borderBottomColor: colors.borderSubtle }]}>
                <View style={styles.flex1}>
                  <Text style={[styles.bodyMed, { color: colors.text }]}>Privacy Mode</Text>
                  <Text style={[styles.micro, { color: colors.textSubtle }]}>
                    Hide dollar amounts in push payloads
                  </Text>
                </View>
                <Switch
                  value={notifPrefs.privacy_mode}
                  onValueChange={(v) => setNotifPrefs((p) => ({ ...p, privacy_mode: v }))}
                  ios_backgroundColor={colors.border}
                  trackColor={{ false: colors.border, true: colors.primary }}
                />
              </View>

              {/* Large Transaction */}
              <View style={[styles.notifSection, { borderBottomColor: colors.borderSubtle }]}>
                <View style={styles.notifSwitchLine}>
                  <Text style={[styles.bodyMed, { color: colors.text }]}>Large Transactions</Text>
                  <Switch
                    value={notifPrefs.large_transaction_enabled}
                    onValueChange={(v) =>
                      setNotifPrefs((p) => ({ ...p, large_transaction_enabled: v }))
                    }
                    ios_backgroundColor={colors.border}
                    trackColor={{ false: colors.border, true: colors.primary }}
                  />
                </View>
                {notifPrefs.large_transaction_enabled ? (
                  <View style={styles.notifInputs}>
                    <View style={styles.twoCol}>
                      <View style={styles.flex1}>
                        <Text style={[styles.micro, { color: colors.textSubtle, marginBottom: 4 }]}>
                          Threshold ($)
                        </Text>
                        <TextInput
                          style={[
                            styles.smallInput,
                            styles.tabular,
                            {
                              backgroundColor: colors.inputBg,
                              borderColor: colors.border,
                              color: colors.text,
                            },
                          ]}
                          keyboardType="decimal-pad"
                          keyboardAppearance={colors.mode}
                          value={largeTxnDollars}
                          onChangeText={setLargeTxnDollars}
                        />
                      </View>
                      <View style={styles.flex1}>
                        <Text style={[styles.micro, { color: colors.textSubtle, marginBottom: 4 }]}>
                          Direction
                        </Text>
                        <View style={styles.miniSegRow}>
                          {(['outflows', 'both'] as const).map((dir) => {
                            const active = notifPrefs.large_transaction_direction === dir;
                            return (
                              <Pressable
                                key={dir}
                                onPress={() =>
                                  setNotifPrefs((p) => ({
                                    ...p,
                                    large_transaction_direction: dir,
                                  }))
                                }
                                style={[
                                  styles.miniSegBtn,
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
                                  {dir === 'outflows' ? 'Out' : 'Both'}
                                </Text>
                              </Pressable>
                            );
                          })}
                        </View>
                      </View>
                    </View>
                  </View>
                ) : null}
              </View>

              {/* Low Balance */}
              <View style={[styles.notifSection, { borderBottomColor: colors.borderSubtle }]}>
                <View style={styles.notifSwitchLine}>
                  <Text style={[styles.bodyMed, { color: colors.text }]}>Low Balance Forecast</Text>
                  <Switch
                    value={notifPrefs.low_balance_enabled}
                    onValueChange={(v) =>
                      setNotifPrefs((p) => ({ ...p, low_balance_enabled: v }))
                    }
                    ios_backgroundColor={colors.border}
                    trackColor={{ false: colors.border, true: colors.primary }}
                  />
                </View>
                {notifPrefs.low_balance_enabled ? (
                  <View style={[styles.twoCol, { marginTop: spacing.sm }]}>
                    <View style={styles.flex1}>
                      <Text style={[styles.micro, { color: colors.textSubtle, marginBottom: 4 }]}>
                        Min Balance ($)
                      </Text>
                      <TextInput
                        style={[
                          styles.smallInput,
                          styles.tabular,
                          {
                            backgroundColor: colors.inputBg,
                            borderColor: colors.border,
                            color: colors.text,
                          },
                        ]}
                        keyboardType="decimal-pad"
                        keyboardAppearance={colors.mode}
                        value={lowBalanceDollars}
                        onChangeText={setLowBalanceDollars}
                      />
                    </View>
                    <View style={styles.flex1}>
                      <Text style={[styles.micro, { color: colors.textSubtle, marginBottom: 4 }]}>
                        Lookahead Days
                      </Text>
                      <TextInput
                        style={[
                          styles.smallInput,
                          styles.tabular,
                          {
                            backgroundColor: colors.inputBg,
                            borderColor: colors.border,
                            color: colors.text,
                          },
                        ]}
                        keyboardType="number-pad"
                        keyboardAppearance={colors.mode}
                        value={lowBalanceDays}
                        onChangeText={setLowBalanceDays}
                      />
                    </View>
                  </View>
                ) : null}
              </View>

              {/* Upcoming Bills */}
              <View style={[styles.notifSection, { borderBottomColor: colors.borderSubtle }]}>
                <View style={styles.notifSwitchLine}>
                  <Text style={[styles.bodyMed, { color: colors.text }]}>Upcoming Bills</Text>
                  <Switch
                    value={notifPrefs.upcoming_bills_enabled}
                    onValueChange={(v) =>
                      setNotifPrefs((p) => ({ ...p, upcoming_bills_enabled: v }))
                    }
                    ios_backgroundColor={colors.border}
                    trackColor={{ false: colors.border, true: colors.primary }}
                  />
                </View>
                {notifPrefs.upcoming_bills_enabled ? (
                  <View style={{ marginTop: spacing.sm }}>
                    <Text style={[styles.micro, { color: colors.textSubtle, marginBottom: 4 }]}>
                      Lead Days
                    </Text>
                    <TextInput
                      style={[
                        styles.smallInput,
                        styles.tabular,
                        {
                          backgroundColor: colors.inputBg,
                          borderColor: colors.border,
                          color: colors.text,
                        },
                      ]}
                      keyboardType="number-pad"
                      keyboardAppearance={colors.mode}
                      value={upcomingBillsDays}
                      onChangeText={setUpcomingBillsDays}
                    />
                  </View>
                ) : null}
              </View>

              {/* Boolean alert toggles */}
              <View style={[styles.settingRow, { borderBottomColor: colors.borderSubtle }]}>
                <Text style={[styles.bodyMed, { color: colors.text }]}>Sync Errors</Text>
                <Switch
                  value={notifPrefs.sync_errors_enabled}
                  onValueChange={(v) => setNotifPrefs((p) => ({ ...p, sync_errors_enabled: v }))}
                  ios_backgroundColor={colors.border}
                  trackColor={{ false: colors.border, true: colors.primary }}
                />
              </View>
              <View style={[styles.settingRow, { borderBottomColor: colors.borderSubtle }]}>
                <Text style={[styles.bodyMed, { color: colors.text }]}>Duplicate Transactions</Text>
                <Switch
                  value={notifPrefs.duplicates_enabled}
                  onValueChange={(v) => setNotifPrefs((p) => ({ ...p, duplicates_enabled: v }))}
                  ios_backgroundColor={colors.border}
                  trackColor={{ false: colors.border, true: colors.primary }}
                />
              </View>
              <View style={[styles.settingRow, { borderBottomColor: colors.borderSubtle }]}>
                <Text style={[styles.bodyMed, { color: colors.text }]}>Price Hikes</Text>
                <Switch
                  value={notifPrefs.price_hikes_enabled}
                  onValueChange={(v) => setNotifPrefs((p) => ({ ...p, price_hikes_enabled: v }))}
                  ios_backgroundColor={colors.border}
                  trackColor={{ false: colors.border, true: colors.primary }}
                />
              </View>

              {/* Uncategorized */}
              <View style={[styles.notifSection, { borderBottomColor: colors.borderSubtle }]}>
                <View style={styles.notifSwitchLine}>
                  <Text style={[styles.bodyMed, { color: colors.text }]}>Uncategorized Digest</Text>
                  <Switch
                    value={notifPrefs.uncategorized_enabled}
                    onValueChange={(v) =>
                      setNotifPrefs((p) => ({ ...p, uncategorized_enabled: v }))
                    }
                    ios_backgroundColor={colors.border}
                    trackColor={{ false: colors.border, true: colors.primary }}
                  />
                </View>
                {notifPrefs.uncategorized_enabled ? (
                  <View style={{ marginTop: spacing.sm }}>
                    <Text style={[styles.micro, { color: colors.textSubtle, marginBottom: 4 }]}>
                      Minimum Count
                    </Text>
                    <TextInput
                      style={[
                        styles.smallInput,
                        styles.tabular,
                        {
                          backgroundColor: colors.inputBg,
                          borderColor: colors.border,
                          color: colors.text,
                        },
                      ]}
                      keyboardType="number-pad"
                      keyboardAppearance={colors.mode}
                      value={uncatMinCount}
                      onChangeText={setUncatMinCount}
                    />
                  </View>
                ) : null}
              </View>

              {/* Quiet Hours */}
              <View style={[styles.notifSection, { borderBottomWidth: 0 }]}>
                <View style={styles.notifSwitchLine}>
                  <Text style={[styles.bodyMed, { color: colors.text }]}>Quiet Hours</Text>
                  <Switch
                    value={notifPrefs.quiet_hours_enabled}
                    onValueChange={(v) =>
                      setNotifPrefs((p) => ({ ...p, quiet_hours_enabled: v }))
                    }
                    ios_backgroundColor={colors.border}
                    trackColor={{ false: colors.border, true: colors.primary }}
                  />
                </View>
                {notifPrefs.quiet_hours_enabled ? (
                  <View style={styles.notifInputs}>
                    <View style={styles.twoCol}>
                      <View style={styles.flex1}>
                        <Text style={[styles.micro, { color: colors.textSubtle, marginBottom: 4 }]}>
                          Start Hour (0-23)
                        </Text>
                        <TextInput
                          style={[
                            styles.smallInput,
                            styles.tabular,
                            {
                              backgroundColor: colors.inputBg,
                              borderColor: colors.border,
                              color: colors.text,
                            },
                          ]}
                          keyboardType="number-pad"
                          keyboardAppearance={colors.mode}
                          value={quietStart}
                          onChangeText={setQuietStart}
                        />
                      </View>
                      <View style={styles.flex1}>
                        <Text style={[styles.micro, { color: colors.textSubtle, marginBottom: 4 }]}>
                          End Hour (0-23)
                        </Text>
                        <TextInput
                          style={[
                            styles.smallInput,
                            styles.tabular,
                            {
                              backgroundColor: colors.inputBg,
                              borderColor: colors.border,
                              color: colors.text,
                            },
                          ]}
                          keyboardType="number-pad"
                          keyboardAppearance={colors.mode}
                          value={quietEnd}
                          onChangeText={setQuietEnd}
                        />
                      </View>
                    </View>
                    <View style={{ marginTop: spacing.sm }}>
                      <Text style={[styles.micro, { color: colors.textSubtle, marginBottom: 4 }]}>
                        Timezone (IANA)
                      </Text>
                      <TextInput
                        style={[
                          styles.smallInput,
                          {
                            backgroundColor: colors.inputBg,
                            borderColor: colors.border,
                            color: colors.text,
                          },
                        ]}
                        autoCapitalize="none"
                        autoCorrect={false}
                        keyboardAppearance={colors.mode}
                        value={notifTimezone}
                        onChangeText={setNotifTimezone}
                      />
                    </View>
                  </View>
                ) : null}
              </View>

              <Pressable
                disabled={savingNotifs}
                onPress={() => void handleSaveNotifications()}
                style={[
                  styles.primaryBtn,
                  { backgroundColor: colors.primary, opacity: savingNotifs ? 0.7 : 1 },
                ]}
              >
                {savingNotifs ? (
                  <ActivityIndicator color="#FFFFFF" />
                ) : (
                  <Text style={styles.primaryBtnText}>Save Notification Preferences</Text>
                )}
              </Pressable>
            </View>
          )}
        </View>

        {/* Security */}
        <View
          style={[
            styles.card,
            { backgroundColor: colors.surface, borderColor: colors.border },
          ]}
        >
          <View style={[styles.sectionHeaderInline, { marginBottom: spacing.xs }]}>
            <Shield size={18} color={colors.accent} />
            <Text style={[styles.sectionTitle, { color: colors.text }]}>Security</Text>
          </View>

          <View style={[styles.settingRow, { borderBottomColor: colors.borderSubtle }]}>
            <View style={[styles.settingLeft, styles.flex1]}>
              <Lock size={18} color={colors.textMuted} />
              <Text style={[styles.bodyMed, { color: colors.text }]}>Password</Text>
            </View>
            <Pressable
              onPress={handleOpenPasswordModal}
              style={[
                styles.compactHeaderBtn,
                { backgroundColor: colors.surfaceAlt, borderColor: colors.border },
              ]}
            >
              <Text style={[styles.captionBold, { color: colors.text }]}>Change</Text>
            </Pressable>
          </View>

          <View style={[styles.settingRow, { borderBottomColor: colors.borderSubtle }]}>
            <View style={[styles.settingLeft, styles.flex1]}>
              <ShieldCheck
                size={18}
                color={totpEnabled ? colors.primaryBright : colors.textSubtle}
              />
              <View style={styles.flex1}>
                <Text style={[styles.bodyMed, { color: colors.text }]}>2FA Authenticator</Text>
                <Text style={[styles.micro, { color: colors.textSubtle }]}>
                  {totpEnabled ? 'TOTP protection is enabled' : 'Not configured'}
                </Text>
              </View>
            </View>
            <Pressable
              onPress={() => void handleOpenTotpModal()}
              style={[
                styles.compactHeaderBtn,
                {
                  backgroundColor: totpEnabled ? colors.dangerMuted : colors.primaryMuted,
                  borderColor: totpEnabled ? colors.danger : colors.primary,
                },
              ]}
            >
              <Text
                style={[
                  styles.captionBold,
                  { color: totpEnabled ? colors.danger : colors.primaryBright },
                ]}
              >
                {totpEnabled ? 'Disable' : 'Enable'}
              </Text>
            </Pressable>
          </View>

          <View style={[styles.settingRow, { borderBottomWidth: 0 }]}>
            <View style={[styles.settingLeft, styles.flex1]}>
              <KeyRound size={18} color={colors.warning} />
              <View style={styles.flex1}>
                <Text style={[styles.bodyMed, { color: colors.text }]}>
                  Other Browser Sessions
                </Text>
                <Text style={[styles.micro, { color: colors.textSubtle }]}>
                  Sign out web sessions elsewhere
                </Text>
              </View>
            </View>
            <Pressable
              disabled={revokingSessions}
              onPress={handleRevokeOtherSessions}
              style={[
                styles.compactHeaderBtn,
                { backgroundColor: colors.warningMuted, borderColor: colors.warning },
              ]}
            >
              {revokingSessions ? (
                <ActivityIndicator size="small" color={colors.warning} />
              ) : (
                <Text style={[styles.captionBold, { color: colors.warning }]}>Revoke</Text>
              )}
            </Pressable>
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

        {/* Credit Card Rewards Optimizer (Opt-in) */}
        <View
          style={[
            styles.card,
            { backgroundColor: colors.surface, borderColor: colors.border },
          ]}
        >
          <View style={styles.sectionHeaderBetween}>
            <View style={styles.sectionHeaderInline}>
              <CreditCard size={18} color={colors.primary} />
              <Text style={[styles.sectionTitle, { color: colors.text }]} numberOfLines={1}>
                Card Rewards (Opt-in)
              </Text>
            </View>
            <Switch
              value={rewardsSettings.enabled}
              disabled={rewardsBusy}
              onValueChange={(v) => void handleToggleCardRewards(v)}
              trackColor={{ false: colors.surfaceAlt, true: colors.primary }}
              thumbColor="#FFFFFF"
            />
          </View>
          <Text style={[styles.caption, { color: colors.textMuted, marginTop: spacing.xs }]}>
            Adds a Card Rewards tab in Reports with auto-matched card profiles, missed-rewards
            audits, spend-cap tracking, and annual-fee ROI. Catalog:{' '}
            {rewardsSettings.catalog_source || 'builtin'}
            {rewardsSettings.card_count ? ` (${rewardsSettings.card_count} cards)` : ''}.
          </Text>
          {isOwner ? (
            <View style={{ marginTop: spacing.sm }}>
              <TextInput
                value={rewardsUrl}
                onChangeText={setRewardsUrl}
                autoCapitalize="none"
                autoCorrect={false}
                placeholder="https://example.com/cards-catalog.json"
                placeholderTextColor={colors.textSubtle}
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
              <View
                style={{
                  flexDirection: 'row',
                  flexWrap: 'wrap',
                  gap: spacing.xs,
                  marginTop: spacing.xs,
                }}
              >
                <Pressable
                  disabled={rewardsBusy || !rewardsUrl.trim()}
                  onPress={() => void handleRefreshRewardsCatalog()}
                  style={[
                    styles.compactHeaderBtn,
                    {
                      backgroundColor: colors.primary,
                      borderColor: colors.primary,
                      opacity: rewardsBusy || !rewardsUrl.trim() ? 0.5 : 1,
                    },
                  ]}
                >
                  <Text style={[styles.captionBold, { color: '#FFFFFF' }]}>Refresh Catalog</Text>
                </Pressable>
                <Pressable
                  disabled={rewardsBusy}
                  onPress={() => void handleRefreshRewardsCatalog(OPENCARD_DB_URL)}
                  style={[
                    styles.compactHeaderBtn,
                    {
                      backgroundColor: colors.primaryMuted,
                      borderColor: colors.primary,
                      opacity: rewardsBusy ? 0.5 : 1,
                    },
                  ]}
                >
                  <Text style={[styles.captionBold, { color: colors.primaryBright }]}>
                    Sync OpenCard DB
                  </Text>
                </Pressable>
              </View>
              <View
                style={{
                  flexDirection: 'row',
                  alignItems: 'center',
                  justifyContent: 'space-between',
                  marginTop: spacing.sm,
                  paddingTop: spacing.sm,
                  borderTopWidth: 1,
                  borderTopColor: colors.borderSubtle,
                }}
              >
                <Text style={[styles.caption, { color: colors.text }]}>Auto-sync schedule</Text>
                <Switch
                  value={Boolean(rewardsSettings.auto_sync_enabled)}
                  disabled={rewardsBusy}
                  onValueChange={(v) =>
                    void handleSaveRewardsAutoSync(
                      v,
                      rewardsSettings.auto_sync_interval_days || 7
                    )
                  }
                  trackColor={{ false: colors.surfaceAlt, true: colors.primary }}
                  thumbColor="#FFFFFF"
                />
              </View>
              <View
                style={{
                  flexDirection: 'row',
                  flexWrap: 'wrap',
                  gap: spacing.xs,
                  marginTop: spacing.xs,
                }}
              >
                {[
                  { d: 1, label: '1d' },
                  { d: 7, label: '7d' },
                  { d: 14, label: '14d' },
                  { d: 30, label: '30d' },
                ].map((opt) => {
                  const active = (rewardsSettings.auto_sync_interval_days || 7) === opt.d;
                  return (
                    <Pressable
                      key={opt.d}
                      disabled={rewardsBusy}
                      onPress={() =>
                        void handleSaveRewardsAutoSync(
                          Boolean(rewardsSettings.auto_sync_enabled),
                          opt.d
                        )
                      }
                      style={[
                        styles.compactHeaderBtn,
                        {
                          backgroundColor: active ? colors.primaryMuted : colors.bgElevated,
                          borderColor: active ? colors.primary : colors.border,
                        },
                      ]}
                    >
                      <Text
                        style={[
                          styles.micro,
                          {
                            color: active ? colors.primaryBright : colors.textMuted,
                            fontWeight: '600',
                          },
                        ]}
                      >
                        {opt.label}
                      </Text>
                    </Pressable>
                  );
                })}
              </View>
              {rewardsSettings.last_auto_sync_at ? (
                <Text style={[styles.micro, { color: colors.textSubtle, marginTop: spacing.xs }]}>
                  Last auto-sync: {rewardsSettings.last_auto_sync_at.slice(0, 16).replace('T', ' ')}{' '}
                  UTC
                </Text>
              ) : null}
              {rewardsSettings.last_auto_sync_error ? (
                <Text style={[styles.micro, { color: colors.warning, marginTop: 2 }]}>
                  Last error: {rewardsSettings.last_auto_sync_error}
                </Text>
              ) : null}
              <View style={{ flexDirection: 'row', flexWrap: 'wrap', gap: spacing.xs, marginTop: spacing.xs }}>
                {rewardsSettings.catalog_source && rewardsSettings.catalog_source !== 'builtin' ? (
                  <Pressable
                    disabled={rewardsBusy}
                    onPress={() => void handleResetRewardsCatalog()}
                    style={[
                      styles.compactHeaderBtn,
                      {
                        backgroundColor: colors.dangerMuted,
                        borderColor: colors.danger,
                        opacity: rewardsBusy ? 0.5 : 1,
                      },
                    ]}
                  >
                    <Text style={[styles.captionBold, { color: colors.danger }]}>Reset Built-in</Text>
                  </Pressable>
                ) : null}
              </View>
            </View>
          ) : null}
          {rewardsMsg ? (
            <Text style={[styles.caption, { color: colors.primary, marginTop: spacing.xs }]}>
              {rewardsMsg}
            </Text>
          ) : null}
          {rewardsErr ? (
            <Text style={[styles.caption, { color: colors.danger, marginTop: spacing.xs }]}>
              {rewardsErr}
            </Text>
          ) : null}
        </View>

        {/* Owner Admin (only when user.role === 'owner') */}
        {isOwner ? (
          <>
            {adminError ? (
              <View style={[styles.feedbackBox, { backgroundColor: colors.dangerMuted }]}>
                <Text style={[styles.caption, { color: colors.danger }]}>{adminError}</Text>
              </View>
            ) : null}

            {/* Database Backups */}
            <View
              style={[
                styles.card,
                { backgroundColor: colors.surface, borderColor: colors.border },
              ]}
            >
              <View style={styles.sectionHeaderBetween}>
                <View style={styles.sectionHeaderInline}>
                  <Database size={18} color={colors.info} />
                  <Text style={[styles.sectionTitle, { color: colors.text }]} numberOfLines={1}>
                    Database Backups
                  </Text>
                </View>
                <Pressable
                  disabled={creatingBackup}
                  onPress={() => void handleCreateBackup()}
                  style={[
                    styles.compactHeaderBtn,
                    { backgroundColor: colors.primary, borderColor: colors.primary },
                  ]}
                >
                  {creatingBackup ? (
                    <ActivityIndicator size="small" color="#FFFFFF" />
                  ) : (
                    <Text style={[styles.captionBold, { color: '#FFFFFF' }]}>Create</Text>
                  )}
                </Pressable>
              </View>

              <Text style={[styles.micro, { color: colors.textSubtle, marginTop: spacing.xs }]}>
                ENGINE: {backupEngine.toUpperCase()}
              </Text>

              {backups.length === 0 ? (
                <Text style={[styles.caption, { color: colors.textSubtle, marginTop: spacing.sm }]}>
                  No backups recorded yet.
                </Text>
              ) : (
                <View style={{ marginTop: spacing.sm }}>
                  {backups.map((b, idx) => (
                    <View
                      key={b.name}
                      style={[
                        styles.adminListRow,
                        idx > 0 && { borderTopWidth: 1, borderTopColor: colors.borderSubtle },
                      ]}
                    >
                      <View style={styles.flex1}>
                        <Text
                          style={[styles.captionBold, { color: colors.text }]}
                          numberOfLines={1}
                        >
                          {b.name}
                        </Text>
                        <Text style={[styles.micro, styles.tabular, { color: colors.textSubtle }]}>
                          {formatBytes(b.size_bytes)} · {formatShortTimestamp(b.created_at)}
                        </Text>
                      </View>
                    </View>
                  ))}
                </View>
              )}
            </View>

            {/* Household Users */}
            <View
              style={[
                styles.card,
                { backgroundColor: colors.surface, borderColor: colors.border },
              ]}
            >
              <View style={styles.sectionHeaderBetween}>
                <View style={styles.sectionHeaderInline}>
                  <Globe size={18} color={colors.primary} />
                  <Text style={[styles.sectionTitle, { color: colors.text }]} numberOfLines={1}>
                    External Services
                  </Text>
                </View>
                <Pressable
                  disabled={extBusy}
                  onPress={() =>
                    void saveExtPatch({
                      market_quotes_enabled: false,
                      expense_ratios_enabled: false,
                      mortgage_rates_enabled: false,
                      institution_icons_enabled: false,
                    })
                  }
                  style={[
                    styles.smallBtnOutline,
                    { borderColor: colors.border, opacity: extBusy ? 0.5 : 1 },
                  ]}
                >
                  <Text style={[styles.micro, { color: colors.textMuted }]}>Disable All</Text>
                </Pressable>
              </View>
              <Text style={[styles.caption, { color: colors.textMuted, marginBottom: spacing.sm }]}>
                Toggle automatic, keyless internet lookups. Manual overrides and cached data always work offline.
              </Text>
              {(
                [
                  {
                    key: 'market_quotes_enabled' as const,
                    title: 'Live Market Quotes',
                    sub: 'Yahoo Finance prices & benchmarks',
                    val: extServices.market_quotes_enabled,
                  },
                  {
                    key: 'expense_ratios_enabled' as const,
                    title: 'Auto-Fetch Expense Ratios',
                    sub: 'Opt-in 30d Yahoo fundProfile cache',
                    val: extServices.expense_ratios_enabled,
                  },
                  {
                    key: 'mortgage_rates_enabled' as const,
                    title: 'Live Mortgage Rates',
                    sub: 'FRED 30Y/15Y & 10Y Treasury',
                    val: extServices.mortgage_rates_enabled,
                  },
                  {
                    key: 'institution_icons_enabled' as const,
                    title: 'Institution Logos',
                    sub: 'Domain & favicon fetching',
                    val: extServices.institution_icons_enabled,
                  },
                ]
              ).map((item, idx) => (
                <View
                  key={item.key}
                  style={[
                    styles.switchRow,
                    idx > 0 && { borderTopWidth: 1, borderTopColor: colors.borderSubtle, paddingTop: spacing.sm },
                    { marginTop: spacing.xs },
                  ]}
                >
                  <View style={styles.flex1}>
                    <Text style={[styles.captionBold, { color: colors.text }]}>{item.title}</Text>
                    <Text style={[styles.micro, { color: colors.textSubtle }]}>{item.sub}</Text>
                  </View>
                  <Switch
                    disabled={extBusy}
                    value={item.val}
                    onValueChange={(v) => void saveExtPatch({ [item.key]: v })}
                    ios_backgroundColor={colors.border}
                    trackColor={{ false: colors.border, true: colors.primary }}
                  />
                </View>
              ))}
              <Pressable
                disabled={extBusy}
                onPress={async () => {
                  setExtBusy(true);
                  try {
                    await api.clearExpenseRatioCache();
                    Alert.alert('Cleared', 'Cached Yahoo fund expense ratios cleared.');
                  } catch (e) {
                    Alert.alert(
                      'Error',
                      e instanceof Error ? e.message : 'Unable to clear expense ratio cache.'
                    );
                  } finally {
                    setExtBusy(false);
                  }
                }}
                style={[
                  styles.smallBtnOutline,
                  {
                    borderColor: colors.border,
                    alignSelf: 'flex-start',
                    marginTop: spacing.md,
                    opacity: extBusy ? 0.5 : 1,
                  },
                ]}
              >
                <Text style={[styles.micro, { color: colors.textMuted }]}>
                  Clear Expense Ratio Cache
                </Text>
              </Pressable>
            </View>

            <View
              style={[
                styles.card,
                { backgroundColor: colors.surface, borderColor: colors.border },
              ]}
            >
              <View style={styles.sectionHeaderBetween}>
                <View style={styles.sectionHeaderInline}>
                  <KeyRound size={18} color={colors.primary} />
                  <Text style={[styles.sectionTitle, { color: colors.text }]} numberOfLines={1}>
                    CMS Marketplace API
                  </Text>
                </View>
                <View
                  style={{
                    paddingHorizontal: spacing.sm,
                    paddingVertical: 3,
                    borderRadius: radius.full,
                    backgroundColor: cmsStatus.configured
                      ? cmsStatus.source === 'ui'
                        ? colors.primaryMuted
                        : colors.infoMuted
                      : colors.bgElevated,
                  }}
                >
                  <Text
                    style={[
                      styles.micro,
                      {
                        color: cmsStatus.configured
                          ? cmsStatus.source === 'ui'
                            ? colors.primary
                            : colors.info
                          : colors.textMuted,
                        fontWeight: '600',
                      },
                    ]}
                  >
                    {cmsStatus.configured
                      ? `${cmsStatus.source === 'ui' ? 'UI' : 'Env'}${cmsStatus.masked_hint ? ` · ${cmsStatus.masked_hint}` : ''}`
                      : 'Not set'}
                  </Text>
                </View>
              </View>
              <Text style={[styles.caption, { color: colors.textMuted, marginTop: spacing.xs }]}>
                Optional HealthCare.gov API key for live county/ZIP ACA Silver benchmarks. Encrypted
                at rest; only 5-digit ZIP codes are sent.
              </Text>
              <TextInput
                value={cmsKeyInput}
                onChangeText={setCmsKeyInput}
                secureTextEntry
                autoCapitalize="none"
                autoCorrect={false}
                placeholder={
                  cmsStatus.configured ? 'Enter new key to replace' : 'Paste CMS Marketplace API key'
                }
                placeholderTextColor={colors.textSubtle}
                keyboardAppearance={colors.mode}
                style={[
                  styles.input,
                  {
                    marginTop: spacing.sm,
                    backgroundColor: colors.inputBg,
                    borderColor: colors.border,
                    color: colors.text,
                  },
                ]}
              />
              <View
                style={{
                  flexDirection: 'row',
                  flexWrap: 'wrap',
                  gap: spacing.xs,
                  marginTop: spacing.sm,
                }}
              >
                <Pressable
                  disabled={cmsBusy || !cmsKeyInput.trim()}
                  onPress={() => void handleSaveCMSKey()}
                  style={[
                    styles.compactHeaderBtn,
                    {
                      backgroundColor: colors.primary,
                      borderColor: colors.primary,
                      opacity: cmsBusy || !cmsKeyInput.trim() ? 0.5 : 1,
                    },
                  ]}
                >
                  <Text style={[styles.captionBold, { color: '#FFFFFF' }]}>Save Key</Text>
                </Pressable>
                <Pressable
                  disabled={cmsBusy || (!cmsKeyInput.trim() && !cmsStatus.configured)}
                  onPress={() => void handleTestCMSKey()}
                  style={[
                    styles.compactHeaderBtn,
                    {
                      backgroundColor: colors.bgElevated,
                      borderColor: colors.border,
                      opacity: cmsBusy || (!cmsKeyInput.trim() && !cmsStatus.configured) ? 0.5 : 1,
                    },
                  ]}
                >
                  <Text style={[styles.captionBold, { color: colors.text }]}>Test</Text>
                </Pressable>
                {cmsStatus.source === 'ui' ? (
                  <Pressable
                    disabled={cmsBusy}
                    onPress={handleRemoveCMSKey}
                    style={[
                      styles.compactHeaderBtn,
                      {
                        backgroundColor: colors.dangerMuted,
                        borderColor: colors.danger,
                        opacity: cmsBusy ? 0.5 : 1,
                      },
                    ]}
                  >
                    <Text style={[styles.captionBold, { color: colors.danger }]}>Remove</Text>
                  </Pressable>
                ) : null}
              </View>
              {cmsMsg ? (
                <Text style={[styles.caption, { color: colors.primary, marginTop: spacing.xs }]}>
                  {cmsMsg}
                </Text>
              ) : null}
              {cmsErr ? (
                <Text style={[styles.caption, { color: colors.danger, marginTop: spacing.xs }]}>
                  {cmsErr}
                </Text>
              ) : null}
            </View>

            {/* Household Users */}
            <View
              style={[
                styles.card,
                { backgroundColor: colors.surface, borderColor: colors.border },
              ]}
            >
              <View style={styles.sectionHeaderBetween}>
                <View style={styles.sectionHeaderInline}>
                  <Users size={18} color={colors.accent} />
                  <Text style={[styles.sectionTitle, { color: colors.text }]} numberOfLines={1}>
                    Household Users
                  </Text>
                </View>
                <Pressable
                  onPress={handleOpenAddUser}
                  style={[
                    styles.compactHeaderBtn,
                    {
                      backgroundColor: colors.primary,
                      borderColor: colors.primary,
                      flexDirection: 'row',
                      gap: 4,
                    },
                  ]}
                >
                  <Plus size={14} color="#FFFFFF" />
                  <Text style={[styles.captionBold, { color: '#FFFFFF' }]}>Add</Text>
                </Pressable>
              </View>

              <View style={{ marginTop: spacing.sm }}>
                {household.length === 0 ? (
                  <Text style={[styles.caption, { color: colors.textSubtle }]}>
                    No household users returned.
                  </Text>
                ) : (
                  household.map((u, idx) => {
                    const isSelf = u.id === user?.id;
                    return (
                      <View
                        key={u.id}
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
                              {u.username}
                            </Text>
                            <View
                              style={[
                                styles.currentBadge,
                                {
                                  backgroundColor:
                                    u.role === 'owner'
                                      ? colors.accentMuted
                                      : colors.surfaceAlt,
                                },
                              ]}
                            >
                              <Text
                                style={[
                                  styles.micro,
                                  {
                                    color:
                                      u.role === 'owner' ? colors.accent : colors.textMuted,
                                  },
                                ]}
                              >
                                {u.role.toUpperCase()}
                              </Text>
                            </View>
                            {u.totp_enabled ? (
                              <View
                                style={[
                                  styles.currentBadge,
                                  { backgroundColor: colors.primaryMuted },
                                ]}
                              >
                                <Text style={[styles.micro, { color: colors.primaryBright }]}>
                                  2FA
                                </Text>
                              </View>
                            ) : null}
                          </View>
                          <Text style={[styles.caption, { color: colors.textSubtle }]}>
                            Joined {formatShortTimestamp(u.created_at)}
                            {isSelf ? ' · You' : ''}
                          </Text>
                        </View>
                        {!isSelf ? (
                          <Pressable
                            onPress={() => handleDeleteUser(u)}
                            style={[styles.revokeBtn, { backgroundColor: colors.dangerMuted }]}
                          >
                            <Trash2 size={16} color={colors.danger} />
                          </Pressable>
                        ) : null}
                      </View>
                    );
                  })
                )}
              </View>
            </View>
          </>
        ) : null}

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

      {/* Tax Profile Sheet */}
      <TaxProfileSheet
        visible={taxSheetOpen}
        onClose={() => setTaxSheetOpen(false)}
        onSaved={() => void load(true)}
      />

      {/* Change Password Modal */}
      <Modal
        visible={pwModalOpen}
        transparent
        animationType="slide"
        onRequestClose={() => setPwModalOpen(false)}
      >
        <KeyboardAvoidingView
          behavior={Platform.OS === 'ios' ? 'padding' : undefined}
          style={[styles.backdrop, { backgroundColor: colors.overlay }]}
        >
          <Pressable style={StyleSheet.absoluteFill} onPress={() => setPwModalOpen(false)} />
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
                Change Password
              </Text>
              <Pressable
                onPress={() => setPwModalOpen(false)}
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
              {pwError ? (
                <View style={[styles.feedbackBox, { backgroundColor: colors.dangerMuted }]}>
                  <Text style={[styles.caption, { color: colors.danger }]}>{pwError}</Text>
                </View>
              ) : null}

              <Text style={[styles.label, { color: colors.textMuted }]}>Current Password</Text>
              <TextInput
                style={[
                  styles.input,
                  {
                    backgroundColor: colors.inputBg,
                    borderColor: colors.border,
                    color: colors.text,
                  },
                ]}
                secureTextEntry
                keyboardAppearance={colors.mode}
                value={curPass}
                onChangeText={setCurPass}
              />

              <Text style={[styles.label, { color: colors.textMuted }]}>New Password</Text>
              <TextInput
                style={[
                  styles.input,
                  {
                    backgroundColor: colors.inputBg,
                    borderColor: colors.border,
                    color: colors.text,
                  },
                ]}
                secureTextEntry
                keyboardAppearance={colors.mode}
                value={newPass}
                onChangeText={setNewPass}
              />

              <Text style={[styles.label, { color: colors.textMuted }]}>Confirm New Password</Text>
              <TextInput
                style={[
                  styles.input,
                  {
                    backgroundColor: colors.inputBg,
                    borderColor: colors.border,
                    color: colors.text,
                  },
                ]}
                secureTextEntry
                keyboardAppearance={colors.mode}
                value={confirmPass}
                onChangeText={setConfirmPass}
              />

              <Pressable
                disabled={pwBusy}
                onPress={() => void handleChangePassword()}
                style={[
                  styles.primaryBtn,
                  { backgroundColor: colors.primary, opacity: pwBusy ? 0.7 : 1 },
                ]}
              >
                {pwBusy ? (
                  <ActivityIndicator color="#FFFFFF" />
                ) : (
                  <Text style={styles.primaryBtnText}>Update Password</Text>
                )}
              </Pressable>
            </ScrollView>
          </View>
        </KeyboardAvoidingView>
      </Modal>

      {/* 2FA TOTP Modal */}
      <Modal
        visible={totpModalOpen}
        transparent
        animationType="slide"
        onRequestClose={() => setTotpModalOpen(false)}
      >
        <KeyboardAvoidingView
          behavior={Platform.OS === 'ios' ? 'padding' : undefined}
          style={[styles.backdrop, { backgroundColor: colors.overlay }]}
        >
          <Pressable style={StyleSheet.absoluteFill} onPress={() => setTotpModalOpen(false)} />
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
                {totpEnabled ? 'Disable 2FA (TOTP)' : 'Enable 2FA (TOTP)'}
              </Text>
              <Pressable
                onPress={() => setTotpModalOpen(false)}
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
              {totpError ? (
                <View style={[styles.feedbackBox, { backgroundColor: colors.dangerMuted }]}>
                  <Text style={[styles.caption, { color: colors.danger }]}>{totpError}</Text>
                </View>
              ) : null}

              {!totpEnabled ? (
                totpSetup ? (
                  <View
                    style={[
                      styles.secretBox,
                      { backgroundColor: colors.surfaceAlt, borderColor: colors.border },
                    ]}
                  >
                    <Text style={[styles.micro, { color: colors.textSubtle }]}>
                      AUTHENTICATOR SECRET KEY
                    </Text>
                    <Text
                      selectable
                      style={[styles.secretCode, { color: colors.primaryBright }]}
                    >
                      {totpSetup.secret}
                    </Text>
                    <Text style={[styles.micro, { color: colors.textMuted, marginTop: 4 }]}>
                      Add this key to your authenticator app (long-press to copy), then enter your
                      password and a generated 6-digit code.
                    </Text>
                  </View>
                ) : totpBusy ? (
                  <ActivityIndicator color={colors.primaryBright} style={{ marginVertical: 20 }} />
                ) : null
              ) : (
                <Text style={[styles.caption, { color: colors.textMuted, marginBottom: spacing.xs }]}>
                  Enter your account password and current 6-digit authenticator code to disable
                  two-factor authentication.
                </Text>
              )}

              <Text style={[styles.label, { color: colors.textMuted }]}>Current Password</Text>
              <TextInput
                style={[
                  styles.input,
                  {
                    backgroundColor: colors.inputBg,
                    borderColor: colors.border,
                    color: colors.text,
                  },
                ]}
                secureTextEntry
                keyboardAppearance={colors.mode}
                value={totpPassword}
                onChangeText={setTotpPassword}
              />

              <Text style={[styles.label, { color: colors.textMuted }]}>6-Digit TOTP Code</Text>
              <TextInput
                style={[
                  styles.input,
                  styles.tabular,
                  {
                    backgroundColor: colors.inputBg,
                    borderColor: colors.border,
                    color: colors.text,
                  },
                ]}
                placeholder="123456"
                placeholderTextColor={colors.textSubtle}
                keyboardType="number-pad"
                maxLength={6}
                keyboardAppearance={colors.mode}
                value={totpCode}
                onChangeText={setTotpCode}
              />

              <Pressable
                disabled={totpBusy}
                onPress={() => void handleConfirmTotp()}
                style={[
                  styles.primaryBtn,
                  {
                    backgroundColor: totpEnabled ? colors.danger : colors.primary,
                    opacity: totpBusy ? 0.7 : 1,
                  },
                ]}
              >
                {totpBusy ? (
                  <ActivityIndicator color="#FFFFFF" />
                ) : (
                  <Text style={styles.primaryBtnText}>
                    {totpEnabled ? 'Disable 2FA' : 'Verify & Enable 2FA'}
                  </Text>
                )}
              </Pressable>
            </ScrollView>
          </View>
        </KeyboardAvoidingView>
      </Modal>

      {/* Add User Modal (Owner) */}
      <Modal
        visible={addUserOpen}
        transparent
        animationType="slide"
        onRequestClose={() => setAddUserOpen(false)}
      >
        <KeyboardAvoidingView
          behavior={Platform.OS === 'ios' ? 'padding' : undefined}
          style={[styles.backdrop, { backgroundColor: colors.overlay }]}
        >
          <Pressable style={StyleSheet.absoluteFill} onPress={() => setAddUserOpen(false)} />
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
                Add Household User
              </Text>
              <Pressable
                onPress={() => setAddUserOpen(false)}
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
              {addUserError ? (
                <View style={[styles.feedbackBox, { backgroundColor: colors.dangerMuted }]}>
                  <Text style={[styles.caption, { color: colors.danger }]}>{addUserError}</Text>
                </View>
              ) : null}

              <Text style={[styles.label, { color: colors.textMuted }]}>Username</Text>
              <TextInput
                style={[
                  styles.input,
                  {
                    backgroundColor: colors.inputBg,
                    borderColor: colors.border,
                    color: colors.text,
                  },
                ]}
                placeholder="partner"
                placeholderTextColor={colors.textSubtle}
                autoCapitalize="none"
                autoCorrect={false}
                keyboardAppearance={colors.mode}
                value={newUsername}
                onChangeText={setNewUsername}
              />

              <Text style={[styles.label, { color: colors.textMuted }]}>Password</Text>
              <TextInput
                style={[
                  styles.input,
                  {
                    backgroundColor: colors.inputBg,
                    borderColor: colors.border,
                    color: colors.text,
                  },
                ]}
                secureTextEntry
                keyboardAppearance={colors.mode}
                value={newUserPass}
                onChangeText={setNewUserPass}
              />

              <Text style={[styles.label, { color: colors.textMuted }]}>Role</Text>
              <View style={styles.segRow}>
                {(['member', 'owner'] as const).map((r) => {
                  const active = newUserRole === r;
                  return (
                    <Pressable
                      key={r}
                      onPress={() => setNewUserRole(r)}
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
                        {r === 'owner' ? 'Owner' : 'Member'}
                      </Text>
                    </Pressable>
                  );
                })}
              </View>

              <Pressable
                disabled={addingUser}
                onPress={() => void handleCreateUser()}
                style={[
                  styles.primaryBtn,
                  { backgroundColor: colors.primary, opacity: addingUser ? 0.7 : 1 },
                ]}
              >
                {addingUser ? (
                  <ActivityIndicator color="#FFFFFF" />
                ) : (
                  <Text style={styles.primaryBtnText}>Create User</Text>
                )}
              </Pressable>
            </ScrollView>
          </View>
        </KeyboardAvoidingView>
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
  sectionHeaderBetween: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.md,
  },
  sectionHeaderInline: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    flex: 1,
    minWidth: 0,
  },
  sectionTitle: {
    ...typography.heading,
    flexShrink: 1,
  },
  compactHeaderBtn: {
    paddingHorizontal: spacing.md,
    height: 32,
    borderRadius: radius.md,
    borderWidth: 1,
    alignItems: 'center',
    justifyContent: 'center',
    flexShrink: 0,
  },
  kpiRow: {
    flexDirection: 'row',
    gap: spacing.sm,
    marginTop: spacing.md,
  },
  kpiBox: {
    flex: 1,
    minWidth: 0,
    borderRadius: radius.md,
    borderWidth: 1,
    padding: spacing.sm + 2,
  },
  kpiVal: {
    ...typography.bodyBold,
    marginTop: 2,
  },
  notifHeaderRight: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    flexShrink: 0,
  },
  statusBadge: {
    paddingHorizontal: 8,
    paddingVertical: 2,
    borderRadius: radius.full,
  },
  notifBody: {
    marginTop: spacing.sm,
  },
  notifSection: {
    paddingVertical: spacing.md,
    borderBottomWidth: 1,
  },
  notifSwitchLine: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.md,
  },
  notifInputs: {
    marginTop: spacing.sm,
  },
  twoCol: {
    flexDirection: 'row',
    gap: spacing.sm,
  },
  smallInput: {
    borderWidth: 1,
    borderRadius: radius.md,
    paddingHorizontal: spacing.sm + 2,
    paddingVertical: 0,
    height: 40,
    ...typography.caption,
  },
  miniSegRow: {
    flexDirection: 'row',
    gap: 6,
  },
  miniSegBtn: {
    flex: 1,
    minWidth: 0,
    height: 40,
    borderRadius: radius.md,
    borderWidth: 1,
    alignItems: 'center',
    justifyContent: 'center',
  },
  feedbackBox: {
    padding: spacing.sm + 2,
    borderRadius: radius.md,
    marginTop: spacing.sm,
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
  adminListRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingVertical: spacing.sm + 2,
    gap: spacing.md,
  },
  deviceTitleRow: {
    flexDirection: 'row',
    alignItems: 'center',
    flexWrap: 'wrap',
    gap: spacing.xs + 2,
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
  primaryBtn: {
    height: 46,
    borderRadius: radius.md,
    alignItems: 'center',
    justifyContent: 'center',
    marginTop: spacing.lg,
  },
  primaryBtnText: {
    ...typography.bodyBold,
    color: '#FFFFFF',
  },
  backdrop: {
    flex: 1,
    justifyContent: 'flex-end',
  },
  sheet: {
    maxHeight: '88%',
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
  secretBox: {
    borderRadius: radius.md,
    borderWidth: 1,
    padding: spacing.md,
    marginBottom: spacing.xs,
  },
  secretCode: {
    ...typography.heading,
    ...tabularNums,
    letterSpacing: 1.5,
    marginTop: spacing.xs,
  },
  segRow: {
    flexDirection: 'row',
    gap: spacing.sm,
  },
  segBtn: {
    flex: 1,
    minWidth: 0,
    height: 42,
    borderRadius: radius.md,
    borderWidth: 1,
    alignItems: 'center',
    justifyContent: 'center',
  },
  smallBtnOutline: {
    borderWidth: 1,
    borderRadius: radius.md,
    paddingHorizontal: spacing.md,
    paddingVertical: 6,
    alignItems: 'center',
    justifyContent: 'center',
  },
  switchRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.md,
    paddingVertical: spacing.xs,
  },
  flex1: { flex: 1, minWidth: 0 },
  tabular: { ...tabularNums },
  micro: { ...typography.micro },
  caption: { ...typography.caption },
  captionBold: { ...typography.captionBold },
  bodyMed: { ...typography.bodyMedium },
});
