<script lang="ts">
  import { onMount } from 'svelte';
  import {
    Bell,
    BellOff,
    CreditCard,
    Database,
    Download,
    Eye,
    EyeOff,
    Fingerprint,
    Globe,
    HardDrive,
    KeyRound,
    Landmark,
    Lock,
    Monitor,
    Moon,
    Send,
    ShieldCheck,
    Smartphone,
    Sun,
    Trash2,
    Users
  } from '@lucide/svelte';
  import CategoriesManagerCard from '../components/CategoriesManagerCard.svelte';
  import DocumentVaultPanel from '../components/DocumentVaultPanel.svelte';
  import MoneyInput from '../components/MoneyInput.svelte';
  import TaxProfileForm from '../components/TaxProfileForm.svelte';
  import { api, ApiError } from '../lib/api';
  import { centsToMoneyInput, dollarsToCents } from '../lib/format';
  import type {
    AppLockPrefs,
    BackupInfo,
    CardRewardsSettings,
    CMSIntegrationStatus,
    DeviceTokenInfo,
    ExternalServicesPrefs,
    ExternalServicesStatus,
    NotificationPrefs,
    PasskeyInfo,
    PushSubscriptionInfo,
    ResolvedTaxRates,
    StateTaxInfo,
    TaxProfile,
    TOTPSetupResponse,
    User
  } from '../lib/types';
  import { ui, type ThemeMode } from '../lib/ui.svelte';
  import {
    base64urlToArrayBuffer,
    bufferToBase64url,
    inferBiometricDeviceLabel,
    isWebAuthnSupported,
    registerPasskey
  } from '../lib/webauthn';

  let {
    user,
    onUserUpdate,
    onLockPrefsChange,
    onTestLock
  }: {
    user: User;
    onUserUpdate: (u: User) => void;
    onLockPrefsChange?: (prefs: AppLockPrefs, hasPasskeys: boolean) => void;
    onTestLock?: () => void;
  } = $props();

  let engine = $state<'sqlite' | 'postgres'>('sqlite');
  let backups = $state<BackupInfo[]>([]);
  let household = $state<User[]>([]);
  let error = $state('');
  let notice = $state('');

  // Tax & State Profile state
  let taxProfile = $state<TaxProfile | null>(null);
  let taxResolved = $state<ResolvedTaxRates | null>(null);
  let taxStates = $state<StateTaxInfo[]>([]);

  // Web Push notifications state
  let pushSupported = $state(false);
  let iosNeedsInstall = $state(false);
  let vapidPublicKey = $state('');
  let subscriptions = $state<PushSubscriptionInfo[]>([]);
  let currentEndpoint = $state('');
  let pushBusy = $state(false);
  let savingPrefs = $state(false);
  let detectedTimezone = $state('UTC');

  let prefs = $state<NotificationPrefs>({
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
    timezone: 'UTC'
  });

  // Dollar inputs bound to formatted money strings
  let largeTxnDollars = $state('500');
  let lowBalanceDollars = $state('500');

  let thisDeviceSubscribed = $derived(
    currentEndpoint !== '' && subscriptions.some((s) => s.endpoint === currentEndpoint)
  );

  let curPass = $state('');
  let newPass = $state('');

  let totpSetup = $state<TOTPSetupResponse | null>(null);
  let totpEnablePass = $state('');
  let totpCode = $state('');
  let disablePass = $state('');
  let disableCode = $state('');
  let revokingSessions = $state(false);

  let newUsername = $state('');
  let newUserPass = $state('');
  let newUserRole = $state('member');
  let backingUp = $state(false);

  // Owner-only External Internet Services toggles
  let extServices = $state<ExternalServicesStatus>({
    market_quotes_enabled: true,
    expense_ratios_enabled: false,
    mortgage_rates_enabled: true,
    institution_icons_enabled: true,
    market_data_env_enabled: true
  });
  let extBusy = $state(false);
  let extMessage = $state('');
  let extError = $state('');
  let extEnabledCount = $derived(
    (extServices.market_quotes_enabled ? 1 : 0) +
      (extServices.expense_ratios_enabled ? 1 : 0) +
      (extServices.mortgage_rates_enabled ? 1 : 0) +
      (extServices.institution_icons_enabled ? 1 : 0)
  );

  // Owner-only CMS Marketplace API integration state
  let cmsStatus = $state<CMSIntegrationStatus>({ configured: false, source: 'none' });
  let cmsKeyInput = $state('');
  let cmsBusy = $state(false);
  let cmsMessage = $state('');
  let cmsError = $state('');

  // Opt-in Credit Card Rewards Optimizer state
  let rewardsSettings = $state<CardRewardsSettings>({
    enabled: false,
    catalog_source: 'builtin',
    catalog_version: '',
    card_count: 0
  });
  const OPENCARD_DB_URL =
    'https://cdn.jsdelivr.net/gh/thedavidweng/opencard-db@main/exports/cards-all.json';
  let rewardsCatalogURL = $state('');
  let rewardsAutoSyncEnabled = $state(false);
  let rewardsAutoSyncInterval = $state(7);
  let rewardsJSONOpen = $state(false);
  let rewardsCatalogJSON = $state('');
  let rewardsBusy = $state(false);
  let rewardsMessage = $state('');
  let rewardsError = $state('');

  // Passkey & App Lock state
  let passkeySupported = $state(false);
  let passkeys = $state<PasskeyInfo[]>([]);
  let passkeyLabel = $state('');
  let passkeyBusy = $state(false);
  let savingLockPrefs = $state(false);
  let lockPrefsScope = $state<'device' | 'default'>('device');
  let saveLockScope = $state<'device' | 'default'>('device');
  let defaultLockPrefs = $state<AppLockPrefs | null>(null);
  let lockPrefs = $state<AppLockPrefs>({
    enabled: false,
    timeout_minutes: 5,
    require_on_launch: true,
    privacy_blur_on_background: true
  });

  // Connected mobile devices state
  let mobileDevices = $state<DeviceTokenInfo[]>([]);
  let mobileDevicesSupported = $state(true);
  let revokingDeviceId = $state('');

  function formatDevicePlatform(platform: DeviceTokenInfo['platform']): string {
    if (platform === 'ios') return 'iOS';
    if (platform === 'android') return 'Android';
    return 'Other';
  }

  async function loadMobileDevices() {
    try {
      const res = await api.listDevices();
      mobileDevices = res.devices ?? [];
      mobileDevicesSupported = true;
    } catch (err) {
      mobileDevices = [];
      if (err instanceof ApiError && err.status === 404) {
        mobileDevicesSupported = false;
      }
    }
  }

  async function handleRevokeDevice(device: DeviceTokenInfo) {
    const ok = await ui.confirmDialog({
      title: 'Revoke mobile device',
      message: `Sign out "${device.device_name}"? It will need to sign in again to reconnect.`,
      confirmLabel: 'Revoke',
      destructive: true
    });
    if (!ok) return;
    revokingDeviceId = device.id;
    error = '';
    notice = '';
    try {
      await api.revokeDevice(device.id);
      mobileDevices = mobileDevices.filter((d) => d.id !== device.id);
      notice = `Revoked device "${device.device_name}".`;
      ui.toast.success(`Revoked "${device.device_name}"`);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed revoking mobile device';
    } finally {
      revokingDeviceId = '';
    }
  }

  async function loadPasskeys() {
    passkeySupported = isWebAuthnSupported();
    if (!passkeyLabel) passkeyLabel = inferBiometricDeviceLabel();
    try {
      const res = await api.passkeyStatus();
      passkeys = res.passkeys ?? [];
      lockPrefs = { ...res.lock_prefs };
      lockPrefsScope = res.lock_prefs_scope === 'default' ? 'default' : 'device';
      defaultLockPrefs = res.default_lock_prefs ?? null;
      onLockPrefsChange?.(lockPrefs, passkeys.length > 0);
    } catch {
      // Non-fatal if unavailable
    }
  }

  async function handleAddPasskey() {
    if (!passkeySupported) return;
    passkeyBusy = true;
    error = '';
    notice = '';
    try {
      const created = await registerPasskey(passkeyLabel);
      passkeys = [...passkeys, created];
      onLockPrefsChange?.(lockPrefs, passkeys.length > 0);
      notice = `Registered passkey "${created.label}".`;
      ui.toast.success(`Passkey "${created.label}" added`);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to register passkey';
    } finally {
      passkeyBusy = false;
    }
  }

  async function handleDeletePasskey(pk: PasskeyInfo) {
    const ok = await ui.confirmDialog({
      title: 'Remove passkey',
      message: `Remove "${pk.label}"? You will still be able to unlock or sign in with your password.`,
      confirmLabel: 'Remove',
      destructive: true
    });
    if (!ok) return;
    error = '';
    notice = '';
    try {
      await api.deletePasskey(pk.id);
      passkeys = passkeys.filter((p) => p.id !== pk.id);
      onLockPrefsChange?.(lockPrefs, passkeys.length > 0);
      notice = `Removed passkey "${pk.label}".`;
      ui.toast.success(`Removed "${pk.label}"`);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to remove passkey';
    }
  }

  async function handleSaveLockPrefs(e: Event) {
    e.preventDefault();
    savingLockPrefs = true;
    error = '';
    notice = '';
    try {
      const saved = await api.updateLockPrefs({
        ...lockPrefs,
        timeout_minutes: Number(lockPrefs.timeout_minutes),
        scope: saveLockScope
      });
      const nextPrefs: AppLockPrefs = {
        enabled: saved.enabled,
        timeout_minutes: saved.timeout_minutes,
        require_on_launch: saved.require_on_launch,
        privacy_blur_on_background: saved.privacy_blur_on_background
      };
      lockPrefs = nextPrefs;
      lockPrefsScope = saved.scope === 'default' ? 'default' : 'device';
      if (lockPrefsScope === 'default') {
        defaultLockPrefs = { ...nextPrefs };
      }
      onLockPrefsChange?.(nextPrefs, passkeys.length > 0);
      const scopeMsg =
        lockPrefsScope === 'device' ? 'for this device' : 'as account default';
      notice = `App lock settings saved ${scopeMsg}.`;
      ui.toast.success(`App lock settings saved ${scopeMsg}`);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed saving app lock settings';
    } finally {
      savingLockPrefs = false;
    }
  }

  async function handleResetLockPrefsToDefault() {
    savingLockPrefs = true;
    error = '';
    notice = '';
    try {
      const saved = await api.updateLockPrefs({
        ...lockPrefs,
        reset_to_default: true
      });
      const nextPrefs: AppLockPrefs = {
        enabled: saved.enabled,
        timeout_minutes: saved.timeout_minutes,
        require_on_launch: saved.require_on_launch,
        privacy_blur_on_background: saved.privacy_blur_on_background
      };
      lockPrefs = nextPrefs;
      lockPrefsScope = 'default';
      defaultLockPrefs = saved.default_lock_prefs ?? { ...nextPrefs };
      onLockPrefsChange?.(nextPrefs, passkeys.length > 0);
      notice = 'Reset this device to your account default app lock settings.';
      ui.toast.success('Reset to account default');
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed resetting device app lock settings';
    } finally {
      savingLockPrefs = false;
    }
  }

  function formatBytes(bytes: number): string {
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  }

  async function loadNotifications() {
    detectedTimezone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
    const isIOS = /iPhone|iPad|iPod/i.test(navigator.userAgent || '');
    const isStandalone =
      window.matchMedia('(display-mode: standalone)').matches ||
      (navigator as Navigator & { standalone?: boolean }).standalone === true;
    iosNeedsInstall = isIOS && !isStandalone;
    pushSupported =
      'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window;

    try {
      const nRes = await api.notificationStatus();
      vapidPublicKey = nRes.vapid_public_key;
      subscriptions = nRes.subscriptions ?? [];
      prefs = {
        ...nRes.prefs,
        timezone:
          nRes.prefs.timezone && nRes.prefs.timezone !== 'UTC'
            ? nRes.prefs.timezone
            : detectedTimezone
      };
      largeTxnDollars = centsToMoneyInput(prefs.large_transaction_cents || 0, { allowCents: false });
      lowBalanceDollars = centsToMoneyInput(prefs.low_balance_cents || 0, { allowCents: false });
    } catch {
      // Non-fatal if push service unavailable
    }

    if (pushSupported) {
      try {
        const reg = await navigator.serviceWorker.getRegistration();
        const existing = await reg?.pushManager.getSubscription();
        currentEndpoint = existing?.endpoint ?? '';
      } catch {
        currentEndpoint = '';
      }
    }
  }

  async function handleEnablePush() {
    if (!pushSupported || !vapidPublicKey) return;
    pushBusy = true;
    error = '';
    notice = '';
    try {
      const permission = await Notification.requestPermission();
      if (permission !== 'granted') {
        error =
          permission === 'denied'
            ? 'Notification permission is blocked in your browser/device settings.'
            : 'Notification permission was dismissed.';
        return;
      }
      const reg = await navigator.serviceWorker.ready;
      let sub = await reg.pushManager.getSubscription();
      if (!sub) {
        const appServerKey = new Uint8Array(base64urlToArrayBuffer(vapidPublicKey));
        sub = await reg.pushManager.subscribe({
          userVisibleOnly: true,
          applicationServerKey: appServerKey
        });
      }
      const p256dh = bufferToBase64url(sub.getKey('p256dh'));
      const auth = bufferToBase64url(sub.getKey('auth'));
      await api.subscribePush({
        endpoint: sub.endpoint,
        keys: { p256dh, auth },
        device_label: inferBiometricDeviceLabel()
      });
      currentEndpoint = sub.endpoint;
      notice = 'Push notifications enabled on this device.';
      await loadNotifications();
      await loadPasskeys();
      try {
        const tpRes = await api.getTaxProfile();
        taxProfile = tpRes.profile;
        taxResolved = tpRes.resolved;
        taxStates = tpRes.states;
      } catch {
        // Non-fatal if unavailable
      }
      try {
        rewardsSettings = await api.getCardRewardsSettings();
        rewardsCatalogURL = rewardsSettings.auto_sync_url || rewardsSettings.catalog_url || '';
        rewardsAutoSyncEnabled = Boolean(rewardsSettings.auto_sync_enabled);
        rewardsAutoSyncInterval = rewardsSettings.auto_sync_interval_days || 7;
      } catch {
        // Non-fatal if unavailable
      }
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed enabling push notifications';
    } finally {
      pushBusy = false;
    }
  }

  async function handleDisableThisDevice() {
    pushBusy = true;
    error = '';
    notice = '';
    try {
      const reg = await navigator.serviceWorker.getRegistration();
      const sub = await reg?.pushManager.getSubscription();
      const endpoint = sub?.endpoint || currentEndpoint;
      if (sub) {
        await sub.unsubscribe().catch(() => {});
      }
      if (endpoint) {
        await api.unsubscribePush({ endpoint }).catch(() => {});
      }
      currentEndpoint = '';
      notice = 'Push notifications disabled on this device.';
      await loadNotifications();
      await loadPasskeys();
      try {
        const tpRes = await api.getTaxProfile();
        taxProfile = tpRes.profile;
        taxResolved = tpRes.resolved;
        taxStates = tpRes.states;
      } catch {
        // Non-fatal if unavailable
      }
      try {
        rewardsSettings = await api.getCardRewardsSettings();
        rewardsCatalogURL = rewardsSettings.auto_sync_url || rewardsSettings.catalog_url || '';
        rewardsAutoSyncEnabled = Boolean(rewardsSettings.auto_sync_enabled);
        rewardsAutoSyncInterval = rewardsSettings.auto_sync_interval_days || 7;
      } catch {
        // Non-fatal if unavailable
      }
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed disabling push notifications';
    } finally {
      pushBusy = false;
    }
  }

  async function handleDevicePrivacyChange(sub: PushSubscriptionInfo, raw: string) {
    error = '';
    notice = '';
    const nextVal: boolean | null = raw === 'true' ? true : raw === 'false' ? false : null;
    try {
      const updated = await api.updatePushSubscriptionPrivacy(sub.id, nextVal);
      subscriptions = subscriptions.map((s) => (s.id === sub.id ? updated : s));
      const label = sub.device_label || 'device';
      const modeLabel =
        nextVal === null ? 'Default' : nextVal ? 'Private (hidden details)' : 'Full details';
      ui.toast.success(`Lock-screen privacy for ${label}: ${modeLabel}`);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed updating device privacy mode';
    }
  }

  async function handleRemoveSubscription(sub: PushSubscriptionInfo) {
    error = '';
    notice = '';
    try {
      await api.unsubscribePush({ id: sub.id });
      if (sub.endpoint === currentEndpoint) {
        const reg = await navigator.serviceWorker.getRegistration();
        const existing = await reg?.pushManager.getSubscription();
        if (existing?.endpoint === sub.endpoint) {
          await existing.unsubscribe().catch(() => {});
        }
        currentEndpoint = '';
      }
      notice = 'Removed notification device.';
      await loadNotifications();
      await loadPasskeys();
      try {
        const tpRes = await api.getTaxProfile();
        taxProfile = tpRes.profile;
        taxResolved = tpRes.resolved;
        taxStates = tpRes.states;
      } catch {
        // Non-fatal if unavailable
      }
      try {
        rewardsSettings = await api.getCardRewardsSettings();
        rewardsCatalogURL = rewardsSettings.auto_sync_url || rewardsSettings.catalog_url || '';
        rewardsAutoSyncEnabled = Boolean(rewardsSettings.auto_sync_enabled);
        rewardsAutoSyncInterval = rewardsSettings.auto_sync_interval_days || 7;
      } catch {
        // Non-fatal if unavailable
      }
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed removing device';
    }
  }

  async function handleSendTest() {
    pushBusy = true;
    error = '';
    notice = '';
    try {
      const res = await api.sendTestNotification();
      if (res.sent > 0) {
        const msg = `Sent test notification to ${res.sent} device(s)${res.failed > 0 ? ` (${res.failed} failed${res.detail ? `: ${res.detail}` : ''})` : ''}.`;
        notice = msg;
        ui.toast.success(msg);
      } else {
        const msg = `Test notification could not be delivered (${res.failed} failed)${res.detail ? `: ${res.detail}` : ''}.`;
        error = msg;
        ui.toast.error(msg);
      }
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Failed sending test notification';
      error = msg;
      ui.toast.error(msg);
    } finally {
      pushBusy = false;
    }
  }

  async function handleSavePrefs(e: Event) {
    e.preventDefault();
    savingPrefs = true;
    error = '';
    notice = '';
    try {
      const payload: NotificationPrefs = {
        ...prefs,
        large_transaction_cents: Math.max(100, dollarsToCents(largeTxnDollars)),
        low_balance_cents: Math.max(0, dollarsToCents(lowBalanceDollars)),
        low_balance_days: Math.min(90, Math.max(7, Math.round(Number(prefs.low_balance_days) || 30))),
        upcoming_bills_days: Math.min(14, Math.max(1, Math.round(Number(prefs.upcoming_bills_days) || 2))),
        uncategorized_min_count: Math.min(
          50,
          Math.max(1, Math.round(Number(prefs.uncategorized_min_count) || 3))
        ),
        quiet_start_hour: Math.min(23, Math.max(0, Math.round(Number(prefs.quiet_start_hour) || 0))),
        quiet_end_hour: Math.min(23, Math.max(0, Math.round(Number(prefs.quiet_end_hour) || 0))),
        timezone: prefs.timezone || detectedTimezone
      };
      const saved = await api.updateNotificationPrefs(payload);
      prefs = saved;
      largeTxnDollars = centsToMoneyInput(saved.large_transaction_cents, { allowCents: false });
      lowBalanceDollars = centsToMoneyInput(saved.low_balance_cents, { allowCents: false });
      notice = 'Notification settings saved.';
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed saving notification settings';
    } finally {
      savingPrefs = false;
    }
  }

  async function load() {
    error = '';
    try {
      if (user.role === 'owner') {
        const bRes = await api.listBackups();
        engine = bRes.engine;
        backups = bRes.backups;
        const uRes = await api.listUsers();
        household = uRes.users;
        try {
          cmsStatus = await api.getCMSIntegration();
        } catch {
          // Non-fatal
        }
        try {
          extServices = await api.getExternalServices();
        } catch {
          // Non-fatal
        }
      }
      await loadNotifications();
      await loadPasskeys();
      await loadMobileDevices();
      try {
        const tpRes = await api.getTaxProfile();
        taxProfile = tpRes.profile;
        taxResolved = tpRes.resolved;
        taxStates = tpRes.states;
      } catch {
        // Non-fatal if unavailable
      }
      try {
        rewardsSettings = await api.getCardRewardsSettings();
        rewardsCatalogURL = rewardsSettings.auto_sync_url || rewardsSettings.catalog_url || '';
        rewardsAutoSyncEnabled = Boolean(rewardsSettings.auto_sync_enabled);
        rewardsAutoSyncInterval = rewardsSettings.auto_sync_interval_days || 7;
      } catch {
        // Non-fatal if unavailable
      }
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed loading settings';
    }
  }

  async function saveExternalServicesPatch(patch: Partial<ExternalServicesPrefs>, label: string) {
    extBusy = true;
    extError = '';
    extMessage = '';
    const payload: ExternalServicesPrefs = {
      market_quotes_enabled: extServices.market_quotes_enabled,
      expense_ratios_enabled: extServices.expense_ratios_enabled,
      mortgage_rates_enabled: extServices.mortgage_rates_enabled,
      institution_icons_enabled: extServices.institution_icons_enabled,
      ...patch
    };
    try {
      extServices = await api.saveExternalServices(payload);
      extMessage = label;
      ui.toast.success(label);
    } catch (err) {
      extError = err instanceof Error ? err.message : 'Failed to save external service settings';
    } finally {
      extBusy = false;
    }
  }

  async function handleClearExpenseRatioCache() {
    extBusy = true;
    extError = '';
    extMessage = '';
    try {
      await api.clearExpenseRatioCache();
      extMessage = 'Cleared cached Yahoo fund expense ratios.';
      ui.toast.success('Expense ratio cache cleared');
    } catch (err) {
      extError = err instanceof Error ? err.message : 'Failed to clear expense ratio cache';
    } finally {
      extBusy = false;
    }
  }

  async function handleToggleCardRewards(enabled: boolean) {
    rewardsBusy = true;
    rewardsError = '';
    rewardsMessage = '';
    try {
      rewardsSettings = await api.saveCardRewardsSettings(enabled);
      rewardsMessage = enabled
        ? 'Credit Card Rewards Optimizer enabled. Open Reports → Card Rewards.'
        : 'Credit Card Rewards Optimizer disabled.';
      ui.toast.success(enabled ? 'Card Rewards Optimizer enabled' : 'Card Rewards Optimizer disabled');
    } catch (err) {
      rewardsError = err instanceof Error ? err.message : 'Failed to update Card Rewards setting';
    } finally {
      rewardsBusy = false;
    }
  }

  async function handleRefreshRewardsURL(e: SubmitEvent) {
    e.preventDefault();
    if (!rewardsCatalogURL.trim()) return;
    rewardsBusy = true;
    rewardsError = '';
    rewardsMessage = '';
    try {
      const meta = await api.refreshCardRewardsCatalog({ url: rewardsCatalogURL.trim() });
      rewardsSettings = { ...rewardsSettings, ...meta };
      rewardsMessage = `Updated catalog to v${meta.catalog_version} (${meta.card_count} cards).`;
      ui.toast.success('Rewards catalog updated');
    } catch (err) {
      rewardsError = err instanceof Error ? err.message : 'Failed to fetch catalog URL';
    } finally {
      rewardsBusy = false;
    }
  }

  async function handleSyncOpenCardDB() {
    rewardsCatalogURL = OPENCARD_DB_URL;
    rewardsBusy = true;
    rewardsError = '';
    rewardsMessage = '';
    try {
      const meta = await api.refreshCardRewardsCatalog({ url: OPENCARD_DB_URL });
      rewardsSettings = { ...rewardsSettings, ...meta };
      rewardsMessage = `Synced OpenCard DB merged with built-in cards (${meta.card_count} cards).`;
      ui.toast.success(`Synced OpenCard DB (${meta.card_count} cards)`);
    } catch (err) {
      rewardsError = err instanceof Error ? err.message : 'Failed to sync OpenCard DB';
    } finally {
      rewardsBusy = false;
    }
  }

  async function handleImportRewardsJSON() {
    rewardsBusy = true;
    rewardsError = '';
    rewardsMessage = '';
    try {
      const parsed = JSON.parse(rewardsCatalogJSON);
      const meta = await api.refreshCardRewardsCatalog({ catalog: parsed });
      rewardsSettings = { ...rewardsSettings, ...meta };
      rewardsCatalogJSON = '';
      rewardsJSONOpen = false;
      rewardsMessage = `Imported catalog v${meta.catalog_version} (${meta.card_count} cards).`;
      ui.toast.success('Rewards catalog imported');
    } catch (err) {
      rewardsError = err instanceof Error ? err.message : 'Invalid catalog JSON';
    } finally {
      rewardsBusy = false;
    }
  }

  async function handleSaveRewardsAutoSync() {
    rewardsBusy = true;
    rewardsError = '';
    rewardsMessage = '';
    try {
      const targetURL = rewardsCatalogURL.trim() || OPENCARD_DB_URL;
      const saved = await api.saveCardRewardsAutoSync({
        enabled: rewardsAutoSyncEnabled,
        interval_days: Number(rewardsAutoSyncInterval) || 7,
        url: targetURL
      });
      rewardsSettings = saved;
      rewardsAutoSyncEnabled = Boolean(saved.auto_sync_enabled);
      rewardsAutoSyncInterval = saved.auto_sync_interval_days || 7;
      rewardsCatalogURL = saved.auto_sync_url || rewardsCatalogURL;
      rewardsMessage = saved.auto_sync_enabled
        ? `Auto-sync enabled (every ${saved.auto_sync_interval_days} day${saved.auto_sync_interval_days === 1 ? '' : 's'}).`
        : 'Catalog auto-sync disabled.';
      ui.toast.success(saved.auto_sync_enabled ? 'Catalog auto-sync saved' : 'Catalog auto-sync disabled');
    } catch (err) {
      rewardsError = err instanceof Error ? err.message : 'Failed to save auto-sync schedule';
    } finally {
      rewardsBusy = false;
    }
  }

  async function handleResetRewardsCatalog() {
    rewardsBusy = true;
    rewardsError = '';
    rewardsMessage = '';
    try {
      const meta = await api.resetCardRewardsCatalog();
      rewardsSettings = { ...rewardsSettings, ...meta };
      rewardsAutoSyncEnabled = false;
      rewardsCatalogURL = '';
      rewardsMessage = `Reset to built-in catalog (${meta.card_count} cards).`;
      ui.toast.success('Rewards catalog reset to built-in');
    } catch (err) {
      rewardsError = err instanceof Error ? err.message : 'Failed to reset catalog';
    } finally {
      rewardsBusy = false;
    }
  }

  async function handleSaveCMSKey(e: SubmitEvent) {
    e.preventDefault();
    if (!cmsKeyInput.trim()) return;
    cmsBusy = true;
    cmsError = '';
    cmsMessage = '';
    try {
      cmsStatus = await api.saveCMSIntegration(cmsKeyInput.trim());
      cmsKeyInput = '';
      cmsMessage = 'CMS Marketplace API key saved and encrypted at rest.';
      ui.toast.success('CMS Marketplace API key saved');
    } catch (err) {
      cmsError = err instanceof Error ? err.message : 'Failed to save CMS API key';
    } finally {
      cmsBusy = false;
    }
  }

  async function handleTestCMSKey() {
    cmsBusy = true;
    cmsError = '';
    cmsMessage = '';
    try {
      const res = await api.testCMSIntegration(cmsKeyInput.trim() || undefined);
      cmsMessage = `Verified against CMS API (${res.sample_county}).`;
      ui.toast.success(`CMS API verified: ${res.sample_county}`);
    } catch (err) {
      cmsError = err instanceof Error ? err.message : 'CMS API verification failed';
    } finally {
      cmsBusy = false;
    }
  }

  async function handleRemoveCMSKey() {
    const ok = await ui.confirmDialog({
      title: 'Remove CMS Marketplace API key',
      message: 'Remove the UI-saved CMS Marketplace API key? Healthcare estimates will fall back to 2026 state averages (or an environment variable key, if configured).',
      confirmLabel: 'Remove',
      destructive: true
    });
    if (!ok) return;
    cmsBusy = true;
    cmsError = '';
    cmsMessage = '';
    try {
      cmsStatus = await api.deleteCMSIntegration();
      cmsMessage = 'UI-saved CMS Marketplace API key removed.';
      ui.toast.success('CMS API key removed');
    } catch (err) {
      cmsError = err instanceof Error ? err.message : 'Failed to remove CMS API key';
    } finally {
      cmsBusy = false;
    }
  }

  async function handleRevokeOtherSessions() {
    revokingSessions = true;
    error = '';
    notice = '';
    try {
      await api.revokeOtherSessions();
      notice = 'Signed out all other devices.';
      ui.toast.success('Other sessions revoked');
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to revoke other sessions';
    } finally {
      revokingSessions = false;
    }
  }

  async function handleChangePassword(e: Event) {
    e.preventDefault();
    error = '';
    notice = '';
    try {
      await api.changePassword(curPass, newPass);
      curPass = '';
      newPass = '';
      notice = 'Password updated successfully.';
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to change password';
    }
  }

  async function startTOTP() {
    error = '';
    try {
      totpSetup = await api.setupTOTP();
      totpEnablePass = '';
      totpCode = '';
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to start 2FA setup';
    }
  }

  async function confirmTOTP(e: Event) {
    e.preventDefault();
    if (!totpSetup) return;
    error = '';
    notice = '';
    try {
      await api.enableTOTP(totpEnablePass, totpCode);
      totpSetup = null;
      totpEnablePass = '';
      totpCode = '';
      onUserUpdate({ ...user, totp_enabled: true });
      notice = 'Two-factor authentication (TOTP) enabled.';
    } catch (err) {
      error = err instanceof Error ? err.message : 'Invalid verification code';
    }
  }

  async function handleDisableTOTP(e: Event) {
    e.preventDefault();
    error = '';
    notice = '';
    try {
      await api.disableTOTP(disablePass, disableCode);
      disablePass = '';
      disableCode = '';
      onUserUpdate({ ...user, totp_enabled: false });
      notice = 'Two-factor authentication disabled.';
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to disable 2FA';
    }
  }

  async function handleAddUser(e: Event) {
    e.preventDefault();
    error = '';
    notice = '';
    try {
      await api.createUser(newUsername, newUserPass, newUserRole);
      newUsername = '';
      newUserPass = '';
      notice = 'Household member added.';
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed adding user';
    }
  }

  async function handleDeleteUser(u: User) {
    const ok = await ui.confirmDialog({
      title: 'Remove household member',
      message: `Remove user "${u.username}" from this instance?`,
      confirmLabel: 'Remove',
      destructive: true
    });
    if (!ok) return;
    try {
      await api.deleteUser(u.id);
      ui.toast.success(`Removed "${u.username}"`);
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed removing user';
    }
  }

  async function handleBackupNow() {
    backingUp = true;
    error = '';
    notice = '';
    try {
      const info = await api.createBackup();
      notice = `Created backup ${info.name} (${formatBytes(info.size_bytes)}).`;
      await load();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Backup failed';
    } finally {
      backingUp = false;
    }
  }

  onMount(load);
</script>

<div class="space-y-6">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h2 class="text-2xl font-semibold text-white">Settings</h2>
      <p class="text-sm text-slate-400">Security, household users, backups &amp; data export</p>
    </div>
    <span class="inline-flex items-center gap-1.5 rounded-full border border-slate-700 bg-slate-900 px-3 py-1 text-xs text-slate-300">
      <Database class="h-3.5 w-3.5 text-emerald-400" />
      Database: <strong class="uppercase text-white">{engine}</strong>
    </span>
  </div>

  {#if error}
    <div class="rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-sm text-rose-300">{error}</div>
  {/if}
  {#if notice}
    <div class="rounded-xl border border-emerald-500/40 bg-emerald-500/10 p-3 text-sm text-emerald-200">{notice}</div>
  {/if}

  <!-- Appearance & Display -->
  <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
      <div class="flex items-center gap-2 text-sm font-semibold text-white">
        <Monitor class="h-4 w-4 text-sky-400" />
        Appearance &amp; Display
      </div>
      <div class="no-scrollbar inline-flex max-w-full flex-nowrap overflow-x-auto rounded-xl border border-slate-700 bg-slate-950 p-1 text-xs">
        {#each [
          { id: 'dark', label: 'Dark', icon: Moon },
          { id: 'light', label: 'Light', icon: Sun },
          { id: 'system', label: 'System', icon: Monitor }
        ] as opt}
          <button
            type="button"
            onclick={() => {
              ui.setTheme(opt.id as ThemeMode);
              ui.toast.info(`Theme: ${opt.label}`);
            }}
            class="inline-flex shrink-0 items-center gap-1.5 whitespace-nowrap rounded-lg px-3 py-1.5 font-medium transition {ui.themeMode === opt.id
              ? 'bg-emerald-500 text-slate-950'
              : 'text-slate-400 hover:text-white'}"
          >
            <opt.icon class="h-3.5 w-3.5" />
            {opt.label}
          </button>
        {/each}
      </div>
    </div>
    <div class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-800 bg-slate-950/50 p-3">
      <div class="text-xs">
        <div class="font-semibold text-white">Hide Balances (Privacy Mask)</div>
        <div class="text-slate-400">
          Mask dollar figures with <code class="rounded bg-slate-800 px-1">••••</code> across the app. Shortcut: <kbd class="rounded border border-slate-700 px-1 text-[10px]">Shift+P</kbd>
        </div>
      </div>
      <button
        type="button"
        onclick={() => {
          const masked = ui.togglePrivacyMask();
          ui.toast.info(masked ? 'Balances hidden' : 'Balances visible');
        }}
        class="inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-semibold transition {ui.privacyMask
          ? 'border-amber-500/40 bg-amber-500/15 text-amber-200'
          : 'border-slate-700 bg-slate-900 text-slate-300 hover:bg-slate-800'}"
      >
        {#if ui.privacyMask}
          <EyeOff class="h-3.5 w-3.5" /> Masked
        {:else}
          <Eye class="h-3.5 w-3.5" /> Visible
        {/if}
      </button>
    </div>
  </div>

  <!-- Spending & Income Categories Manager -->
  <CategoriesManagerCard />

  <!-- Tax & State Profile -->
  {#if taxProfile && taxResolved && taxStates.length > 0}
    <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
      <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
        <div class="flex items-center gap-2 text-sm font-semibold text-white">
          <Landmark class="h-4 w-4 text-emerald-400" />
          Tax &amp; State Profile
        </div>
        <span class="rounded-full bg-slate-800 px-2.5 py-0.5 text-[11px] font-medium text-slate-300 tabular-nums">
          {taxResolved.state_code || 'Fed'} · {taxResolved.combined_ordinary_pct.toFixed(1)}% Combined Ord.
        </span>
      </div>
      <TaxProfileForm
        initialProfile={taxProfile}
        states={taxStates}
        initialResolved={taxResolved}
        idPrefix="settings-tp"
        onSaved={(p, r) => {
          taxProfile = p;
          taxResolved = r;
        }}
      />
    </div>
  {/if}

  <!-- Push Notifications & Configurable Alerts -->
  <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
      <div class="flex items-center gap-2 text-sm font-semibold text-white">
        <Bell class="h-4 w-4 text-emerald-400" />
        Push Notifications &amp; Alerts
      </div>
      <div class="flex flex-wrap items-center gap-2">
        {#if thisDeviceSubscribed}
          <span class="rounded-full bg-emerald-500/15 px-2.5 py-0.5 text-[11px] font-medium text-emerald-300">
            Active on this device
          </span>
          <button
            type="button"
            onclick={handleSendTest}
            disabled={pushBusy}
            class="inline-flex items-center gap-1.5 rounded-lg border border-sky-500/40 bg-sky-500/10 px-3 py-1.5 text-xs font-semibold text-sky-200 hover:bg-sky-500/20 disabled:opacity-50"
          >
            <Send class="h-3.5 w-3.5" /> Send Test
          </button>
          <button
            type="button"
            onclick={handleDisableThisDevice}
            disabled={pushBusy}
            class="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 px-3 py-1.5 text-xs text-slate-300 hover:bg-slate-800 disabled:opacity-50"
          >
            <BellOff class="h-3.5 w-3.5" /> Disable Device
          </button>
        {:else if pushSupported}
          <button
            type="button"
            onclick={handleEnablePush}
            disabled={pushBusy || !vapidPublicKey}
            class="inline-flex items-center gap-1.5 rounded-lg bg-emerald-500 px-3.5 py-1.5 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
          >
            <Bell class="h-3.5 w-3.5" /> {pushBusy ? 'Enabling...' : 'Enable on This Device'}
          </button>
        {/if}
      </div>
    </div>

    {#if iosNeedsInstall}
      <div class="mb-4 rounded-xl border border-amber-500/30 bg-amber-500/10 p-3 text-xs text-amber-200">
        On iPhone/iPad, tap <strong>Share → Add to Home Screen</strong>, then open the installed CashCache app to enable background push notifications (iOS 16.4+).
      </div>
    {:else if !pushSupported}
      <div class="mb-4 rounded-xl border border-slate-700 bg-slate-950/60 p-3 text-xs text-slate-400">
        This browser context does not support Web Push notifications. Use HTTPS in Chrome, Firefox, Edge, Safari, or an installed Home Screen PWA.
      </div>
    {/if}

    {#if subscriptions.length > 0}
      <div class="mb-5 rounded-xl border border-slate-800 bg-slate-950/50 px-3 py-2">
        <div class="mb-1.5 text-[11px] font-medium uppercase tracking-wide text-slate-500">
          Subscribed Devices ({subscriptions.length})
        </div>
        <div class="divide-y divide-slate-800/70 text-xs">
          {#each subscriptions as sub}
            <div class="flex flex-wrap items-center justify-between gap-2 py-2">
              <div class="flex min-w-0 items-center gap-2">
                <Smartphone class="h-3.5 w-3.5 shrink-0 text-slate-400" />
                <span class="truncate text-slate-200">{sub.device_label || 'Registered device'}</span>
                {#if sub.endpoint === currentEndpoint}
                  <span class="shrink-0 whitespace-nowrap rounded bg-emerald-500/15 px-1.5 py-0.5 text-[10px] text-emerald-300">This device</span>
                {/if}
                {#if sub.last_used_at}
                  <span class="hidden text-[11px] text-slate-500 sm:inline">
                    Last sent {new Date(sub.last_used_at).toLocaleDateString()}
                  </span>
                {/if}
              </div>
              <div class="flex w-full shrink-0 items-center justify-end gap-2 sm:w-auto">
                <select
                  aria-label="Lock-screen privacy mode for {sub.device_label || 'device'}"
                  value={sub.privacy_mode === true ? 'true' : sub.privacy_mode === false ? 'false' : ''}
                  onchange={(e) => handleDevicePrivacyChange(sub, (e.currentTarget as HTMLSelectElement).value)}
                  class="min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-900 px-2 py-1 text-[11px] text-slate-200"
                >
                  <option value="">Default ({prefs.privacy_mode ? 'Private' : 'Full'})</option>
                  <option value="true">Private (hide details)</option>
                  <option value="false">Full details</option>
                </select>
                <button
                  type="button"
                  onclick={() => handleRemoveSubscription(sub)}
                  aria-label="Remove device"
                  class="shrink-0 rounded p-1 text-slate-500 hover:text-rose-400"
                >
                  <Trash2 class="h-3.5 w-3.5" />
                </button>
              </div>
            </div>
          {/each}
        </div>
      </div>
    {/if}

    <form onsubmit={handleSavePrefs} class="space-y-4">
      <!-- Master + Privacy Mode -->
      <div class="grid gap-3 md:grid-cols-2">
        <label class="flex cursor-pointer items-start gap-3 rounded-xl border border-slate-800 bg-slate-950/50 p-3">
          <input type="checkbox" bind:checked={prefs.enabled} class="mt-0.5 h-4 w-4 shrink-0 accent-emerald-500" />
          <div class="min-w-0 text-xs">
            <div class="font-semibold text-white">Enable Background Notifications</div>
            <div class="text-slate-400">Master toggle for all push alerts on your subscribed devices.</div>
          </div>
        </label>

        <label class="flex cursor-pointer items-start gap-3 rounded-xl border border-emerald-500/25 bg-emerald-500/5 p-3">
          <input type="checkbox" bind:checked={prefs.privacy_mode} class="mt-0.5 h-4 w-4 shrink-0 accent-emerald-500" />
          <div class="min-w-0 text-xs">
            <div class="flex items-center gap-1.5 font-semibold text-emerald-200">
              <EyeOff class="h-3.5 w-3.5 shrink-0" /> Default Lock-Screen Privacy Mode
            </div>
            <div class="text-slate-400">Default for subscribed devices without a per-device override above.</div>
          </div>
        </label>
      </div>

      <!-- Configurable Alert Rules -->
      <div class="grid gap-3 md:grid-cols-2">
        <!-- Large Transactions -->
        <div class="min-w-0 space-y-2 rounded-xl border border-slate-800 bg-slate-950/40 p-3">
          <label class="flex cursor-pointer items-center gap-2 text-xs font-semibold text-white">
            <input type="checkbox" bind:checked={prefs.large_transaction_enabled} class="h-4 w-4 shrink-0 accent-emerald-500" />
            Large Transactions
          </label>
          <div class="grid grid-cols-1 gap-2 sm:grid-cols-2">
            <div class="min-w-0">
              <label for="notif-large-amt" class="mb-1 block text-[11px] text-slate-400">Threshold</label>
              <MoneyInput
                id="notif-large-amt"
                prefix="$"
                allowCents={false}
                bind:value={largeTxnDollars}
                disabled={!prefs.large_transaction_enabled}
                class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white disabled:opacity-50"
              />
            </div>
            <div class="min-w-0">
              <label for="notif-large-dir" class="mb-1 block text-[11px] text-slate-400">Direction</label>
              <select
                id="notif-large-dir"
                bind:value={prefs.large_transaction_direction}
                disabled={!prefs.large_transaction_enabled}
                class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white disabled:opacity-50"
              >
                <option value="outflows">Outflows only</option>
                <option value="both">Outflows &amp; deposits</option>
              </select>
            </div>
          </div>
        </div>

        <!-- Low Projected Balance -->
        <div class="min-w-0 space-y-2 rounded-xl border border-slate-800 bg-slate-950/40 p-3">
          <label class="flex cursor-pointer items-center gap-2 text-xs font-semibold text-white">
            <input type="checkbox" bind:checked={prefs.low_balance_enabled} class="h-4 w-4 shrink-0 accent-emerald-500" />
            Low Projected Balance
          </label>
          <div class="grid grid-cols-2 gap-2">
            <div>
              <label for="notif-low-bal" class="mb-1 block text-[11px] text-slate-400">Alert below</label>
              <MoneyInput
                id="notif-low-bal"
                prefix="$"
                allowCents={false}
                bind:value={lowBalanceDollars}
                disabled={!prefs.low_balance_enabled}
                class="w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white disabled:opacity-50"
              />
            </div>
            <div>
              <label for="notif-low-days" class="mb-1 block text-[11px] text-slate-400">Lookahead (days)</label>
              <input
                id="notif-low-days"
                type="number"
                min="7"
                max="90"
                bind:value={prefs.low_balance_days}
                disabled={!prefs.low_balance_enabled}
                class="w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white tabular-nums disabled:opacity-50"
              />
            </div>
          </div>
        </div>

        <!-- Upcoming Bills -->
        <div class="min-w-0 space-y-2 rounded-xl border border-slate-800 bg-slate-950/40 p-3">
          <label class="flex cursor-pointer items-center gap-2 text-xs font-semibold text-white">
            <input type="checkbox" bind:checked={prefs.upcoming_bills_enabled} class="h-4 w-4 shrink-0 accent-emerald-500" />
            Upcoming Bills Due
          </label>
          <div>
            <label for="notif-bill-days" class="mb-1 block text-[11px] text-slate-400">Remind days before due (1–14)</label>
            <input
              id="notif-bill-days"
              type="number"
              min="1"
              max="14"
              bind:value={prefs.upcoming_bills_days}
              disabled={!prefs.upcoming_bills_enabled}
              class="w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white tabular-nums disabled:opacity-50"
            />
          </div>
        </div>

        <!-- Uncategorized Digest -->
        <div class="min-w-0 space-y-2 rounded-xl border border-slate-800 bg-slate-950/40 p-3">
          <label class="flex cursor-pointer items-center gap-2 text-xs font-semibold text-white">
            <input type="checkbox" bind:checked={prefs.uncategorized_enabled} class="h-4 w-4 shrink-0 accent-emerald-500" />
            New Uncategorized Transactions
          </label>
          <div>
            <label for="notif-uncat-min" class="mb-1 block text-[11px] text-slate-400">Minimum count per sync (1–50)</label>
            <input
              id="notif-uncat-min"
              type="number"
              min="1"
              max="50"
              bind:value={prefs.uncategorized_min_count}
              disabled={!prefs.uncategorized_enabled}
              class="w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white tabular-nums disabled:opacity-50"
            />
          </div>
        </div>
      </div>

      <!-- Simple toggles + Quiet Hours -->
      <div class="grid gap-3 md:grid-cols-2">
        <div class="min-w-0 space-y-2 rounded-xl border border-slate-800 bg-slate-950/40 p-3 text-xs">
          <div class="font-semibold text-white">Account &amp; Anomaly Alerts</div>
          <label class="flex cursor-pointer items-center gap-2 text-slate-300">
            <input type="checkbox" bind:checked={prefs.sync_errors_enabled} class="h-4 w-4 shrink-0 accent-emerald-500" />
            <span>Bank sync errors &amp; re-authentication required</span>
          </label>
          <label class="flex cursor-pointer items-center gap-2 text-slate-300">
            <input type="checkbox" bind:checked={prefs.duplicates_enabled} class="h-4 w-4 shrink-0 accent-emerald-500" />
            <span>Possible duplicate charges</span>
          </label>
          <label class="flex cursor-pointer items-center gap-2 text-slate-300">
            <input type="checkbox" bind:checked={prefs.price_hikes_enabled} class="h-4 w-4 shrink-0 accent-emerald-500" />
            <span>Recurring bill price increases (&gt;10% &amp; &ge;$2)</span>
          </label>
        </div>

        <div class="min-w-0 space-y-2 rounded-xl border border-slate-800 bg-slate-950/40 p-3">
          <div class="flex items-center justify-between gap-2">
            <label class="flex shrink-0 cursor-pointer items-center gap-2 text-xs font-semibold text-white">
              <input type="checkbox" bind:checked={prefs.quiet_hours_enabled} class="h-4 w-4 shrink-0 accent-emerald-500" />
              Quiet Hours
            </label>
            <span class="min-w-0 truncate text-[10px] text-slate-500">{prefs.timezone || detectedTimezone}</span>
          </div>
          <div class="grid grid-cols-2 gap-2">
            <div>
              <label for="notif-q-start" class="mb-1 block text-[11px] text-slate-400">Start hour (0–23)</label>
              <input
                id="notif-q-start"
                type="number"
                min="0"
                max="23"
                bind:value={prefs.quiet_start_hour}
                disabled={!prefs.quiet_hours_enabled}
                class="w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white tabular-nums disabled:opacity-50"
              />
            </div>
            <div>
              <label for="notif-q-end" class="mb-1 block text-[11px] text-slate-400">End hour (0–23)</label>
              <input
                id="notif-q-end"
                type="number"
                min="0"
                max="23"
                bind:value={prefs.quiet_end_hour}
                disabled={!prefs.quiet_hours_enabled}
                class="w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white tabular-nums disabled:opacity-50"
              />
            </div>
          </div>
        </div>
      </div>

      <div class="flex justify-end">
        <button
          type="submit"
          disabled={savingPrefs}
          class="rounded-lg bg-emerald-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-60"
        >
          {savingPrefs ? 'Saving...' : 'Save Notification Settings'}
        </button>
      </div>
    </form>
  </div>

  <!-- Face ID / Touch ID & App Lock -->
  <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
      <div class="flex items-center gap-2 text-sm font-semibold text-white">
        <Fingerprint class="h-4 w-4 text-emerald-400" />
        Face ID / Touch ID &amp; App Lock
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <span class="rounded-full bg-slate-800 px-2.5 py-0.5 text-[11px] font-medium text-slate-300">
          {lockPrefsScope === 'device' ? 'This device' : 'Account default'}
        </span>
        <span class="rounded-full px-2.5 py-0.5 text-[11px] font-medium {lockPrefs.enabled ? 'bg-emerald-500/15 text-emerald-300' : 'bg-slate-800 text-slate-400'}">
          {lockPrefs.enabled ? 'App Lock Active' : 'Off'}
        </span>
        {#if lockPrefs.enabled && onTestLock}
          <button
            type="button"
            onclick={onTestLock}
            class="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-950 px-3 py-1.5 text-xs font-medium text-slate-200 hover:bg-slate-800"
          >
            <Lock class="h-3.5 w-3.5" /> Lock Now
          </button>
        {/if}
      </div>
    </div>

    {#if !passkeySupported}
      <div class="mb-4 rounded-xl border border-slate-700 bg-slate-950/60 p-3 text-xs text-slate-400">
        This browser does not support WebAuthn platform passkeys. Password unlock and app-switcher privacy still work, or open CashCache over HTTPS in Safari/Chrome/Edge to enable Face ID or Touch ID.
      </div>
    {:else}
      <div class="mb-5 rounded-xl border border-slate-800 bg-slate-950/50 p-3.5">
        <div class="mb-2 text-xs font-semibold text-white">Registered Biometric Passkeys</div>
        <p class="mb-3 text-[11px] text-slate-400">
          Add this device to unlock CashCache and sign in with Face ID, Touch ID, or your device biometric. You can always fall back to your password.
        </p>
        <label for="passkey-label" class="mb-1 block text-[11px] font-medium text-slate-400">Device Label</label>
        <div class="flex flex-col gap-2 sm:flex-row">
          <input
            id="passkey-label"
            type="text"
            maxlength="64"
            bind:value={passkeyLabel}
            placeholder="e.g. iPhone Face ID"
            class="min-w-0 flex-1 rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
          />
          <button
            type="button"
            onclick={handleAddPasskey}
            disabled={passkeyBusy}
            class="inline-flex shrink-0 items-center justify-center gap-1.5 rounded-lg bg-emerald-500 px-3.5 py-2 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-60"
          >
            <Fingerprint class="h-3.5 w-3.5" />
            {passkeyBusy ? 'Waiting for biometric...' : 'Add Face ID / Touch ID Passkey'}
          </button>
        </div>

        {#if passkeys.length > 0}
          <div class="mt-3 divide-y divide-slate-800/70 text-xs">
            {#each passkeys as pk}
              <div class="flex items-center justify-between gap-2 py-2">
                <div class="flex min-w-0 items-center gap-2">
                  <Smartphone class="h-3.5 w-3.5 shrink-0 text-emerald-400" />
                  <div class="min-w-0">
                    <div class="truncate font-medium text-slate-100">{pk.label}</div>
                    <div class="text-[11px] text-slate-500">
                      Added {new Date(pk.created_at).toLocaleDateString()}
                      {#if pk.last_used_at}
                        · Last used {new Date(pk.last_used_at).toLocaleDateString()}
                      {/if}
                    </div>
                  </div>
                </div>
                <button
                  type="button"
                  onclick={() => handleDeletePasskey(pk)}
                  aria-label="Remove passkey"
                  class="rounded p-1 text-slate-500 hover:text-rose-400"
                >
                  <Trash2 class="h-3.5 w-3.5" />
                </button>
              </div>
            {/each}
          </div>
        {/if}
      </div>
    {/if}

    <form onsubmit={handleSaveLockPrefs} class="space-y-4">
      <div class="grid gap-3 md:grid-cols-2">
        <label class="flex cursor-pointer items-start gap-3 rounded-xl border border-slate-800 bg-slate-950/50 p-3">
          <input type="checkbox" bind:checked={lockPrefs.enabled} class="mt-0.5 h-4 w-4 shrink-0 accent-emerald-500" />
          <div class="min-w-0 text-xs">
            <div class="font-semibold text-white">Require unlock after leaving or idle</div>
            <div class="text-slate-400">
              Lock the app with Face ID / Touch ID (or password fallback) after the selected timeout.
            </div>
          </div>
        </label>

        <div class="min-w-0 rounded-xl border border-slate-800 bg-slate-950/50 p-3">
          <label for="lock-timeout" class="mb-1 block text-xs font-semibold text-white">Auto-Lock Timeout</label>
          <select
            id="lock-timeout"
            bind:value={lockPrefs.timeout_minutes}
            disabled={!lockPrefs.enabled}
            class="w-full min-w-0 max-w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white disabled:opacity-50"
          >
            <option value={0}>Immediately when leaving app</option>
            <option value={1}>After 1 minute</option>
            <option value={5}>After 5 minutes</option>
            <option value={15}>After 15 minutes</option>
            <option value={30}>After 30 minutes</option>
          </select>
        </div>

        <label class="flex cursor-pointer items-start gap-3 rounded-xl border border-slate-800 bg-slate-950/50 p-3">
          <input
            type="checkbox"
            bind:checked={lockPrefs.require_on_launch}
            disabled={!lockPrefs.enabled}
            class="mt-0.5 h-4 w-4 shrink-0 accent-emerald-500 disabled:opacity-50"
          />
          <div class="min-w-0 text-xs">
            <div class="font-semibold text-white">Lock on app launch</div>
            <div class="text-slate-400">Require unlock whenever CashCache is opened fresh from the home screen or browser.</div>
          </div>
        </label>

        <label class="flex cursor-pointer items-start gap-3 rounded-xl border border-emerald-500/25 bg-emerald-500/5 p-3">
          <input
            type="checkbox"
            bind:checked={lockPrefs.privacy_blur_on_background}
            class="mt-0.5 h-4 w-4 shrink-0 accent-emerald-500"
          />
          <div class="min-w-0 text-xs">
            <div class="font-semibold text-emerald-200">Hide balances in app switcher</div>
            <div class="text-slate-400">Cover the screen when backgrounded so iOS/macOS multitasking previews stay private.</div>
          </div>
        </label>
      </div>

      <div class="flex flex-wrap items-center justify-between gap-3 border-t border-slate-800 pt-3">
        <div class="flex flex-wrap items-center gap-2">
          <span class="text-[11px] font-medium text-slate-400">Apply to:</span>
          <div class="inline-flex rounded-lg border border-slate-700 bg-slate-950 p-0.5 text-[11px]" role="group" aria-label="App lock save scope">
            <button
              type="button"
              onclick={() => (saveLockScope = 'device')}
              class="rounded-md px-2.5 py-1 font-medium transition {saveLockScope === 'device' ? 'bg-slate-800 text-white' : 'text-slate-400 hover:text-white'}"
            >
              This device only
            </button>
            <button
              type="button"
              onclick={() => (saveLockScope = 'default')}
              class="rounded-md px-2.5 py-1 font-medium transition {saveLockScope === 'default' ? 'bg-slate-800 text-white' : 'text-slate-400 hover:text-white'}"
            >
              Account default
            </button>
          </div>
          {#if lockPrefsScope === 'device' && defaultLockPrefs !== null}
            <button
              type="button"
              onclick={handleResetLockPrefsToDefault}
              disabled={savingLockPrefs}
              class="text-[11px] font-medium text-slate-400 hover:text-emerald-300 disabled:opacity-50"
            >
              Reset to default
            </button>
          {/if}
        </div>
        <button
          type="submit"
          disabled={savingLockPrefs}
          class="rounded-lg bg-emerald-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-60"
        >
          {savingLockPrefs ? 'Saving...' : saveLockScope === 'device' ? 'Save for This Device' : 'Save Account Default'}
        </button>
      </div>
    </form>
  </div>

  <!-- Connected Mobile Devices -->
  <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
      <div class="flex items-center gap-2 text-sm font-semibold text-white">
        <Smartphone class="h-4 w-4 text-emerald-400" />
        Connected Mobile Devices
      </div>
      {#if mobileDevicesSupported}
        <span class="rounded-full bg-slate-800 px-2.5 py-0.5 text-[11px] font-medium text-slate-300">
          {mobileDevices.length} {mobileDevices.length === 1 ? 'device' : 'devices'}
        </span>
      {/if}
    </div>

    {#if !mobileDevicesSupported}
      <p class="text-xs text-slate-400">
        Mobile device tokens are not available on this server version.
      </p>
    {:else if mobileDevices.length === 0}
      <p class="text-xs text-slate-400">
        No mobile devices connected yet. Sign in from the CashCache iOS or Android app to link a device.
      </p>
    {:else}
      <div class="divide-y divide-slate-800/70 rounded-xl border border-slate-800 bg-slate-950/50 px-3 text-xs">
        {#each mobileDevices as device}
          <div class="flex flex-wrap items-center justify-between gap-3 py-3">
            <div class="flex min-w-0 items-center gap-2.5">
              <Smartphone class="h-4 w-4 shrink-0 text-emerald-400" />
              <div class="min-w-0">
                <div class="flex flex-wrap items-center gap-1.5">
                  <span class="truncate font-medium text-slate-100">{device.device_name}</span>
                  <span class="shrink-0 rounded bg-slate-800 px-1.5 py-0.5 text-[10px] font-medium text-slate-300">
                    {formatDevicePlatform(device.platform)}
                  </span>
                  {#if device.current}
                    <span class="shrink-0 rounded bg-emerald-500/15 px-1.5 py-0.5 text-[10px] text-emerald-300">
                      Current
                    </span>
                  {/if}
                </div>
                <div class="mt-0.5 text-[11px] text-slate-500">
                  {#if device.last_used_at}
                    Last used {new Date(device.last_used_at).toLocaleString()}
                  {:else}
                    Added {new Date(device.created_at).toLocaleDateString()}
                  {/if}
                  {#if device.expires_at}
                    · Expires {new Date(device.expires_at).toLocaleDateString()}
                  {/if}
                </div>
              </div>
            </div>
            <button
              type="button"
              onclick={() => handleRevokeDevice(device)}
              disabled={revokingDeviceId === device.id}
              aria-label="Revoke {device.device_name}"
              class="inline-flex shrink-0 items-center gap-1.5 rounded-lg border border-rose-500/40 bg-rose-500/10 px-2.5 py-1.5 text-[11px] font-semibold text-rose-300 hover:bg-rose-500/20 disabled:opacity-50"
            >
              <Trash2 class="h-3.5 w-3.5" />
              {revokingDeviceId === device.id ? 'Revoking...' : 'Revoke'}
            </button>
          </div>
        {/each}
      </div>
    {/if}
  </div>

  <div class="grid gap-6 lg:grid-cols-2">
    <!-- Password -->
    <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
      <div class="mb-4 flex items-center gap-2 text-sm font-semibold text-white">
        <KeyRound class="h-4 w-4 text-emerald-400" />
        Change Password
      </div>
      <form onsubmit={handleChangePassword} class="space-y-3">
        <div>
          <label for="cur-pw" class="mb-1 block text-xs text-slate-300">Current Password</label>
          <input id="cur-pw" type="password" autocomplete="current-password" required bind:value={curPass} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
        </div>
        <div>
          <label for="new-pw" class="mb-1 block text-xs text-slate-300">New Password (8+ characters)</label>
          <input id="new-pw" type="password" autocomplete="new-password" required minlength="8" bind:value={newPass} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <button type="submit" class="rounded-lg bg-emerald-500 px-4 py-2 text-xs font-semibold text-slate-950 hover:bg-emerald-400">
            Update Password
          </button>
          <button type="button" onclick={handleRevokeOtherSessions} disabled={revokingSessions} class="rounded-lg border border-slate-700 px-3 py-2 text-xs text-slate-300 hover:bg-slate-800 disabled:opacity-60">
            {revokingSessions ? 'Signing out...' : 'Sign out other devices'}
          </button>
        </div>
      </form>
    </div>

    <!-- TOTP 2FA -->
    <div class="min-w-0 rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
      <div class="mb-4 flex items-center justify-between gap-2">
        <div class="flex min-w-0 items-center gap-2 text-sm font-semibold text-white">
          <ShieldCheck class="h-4 w-4 shrink-0 text-sky-400" />
          <span class="truncate">Two-Factor Authentication (TOTP)</span>
        </div>
        <span class="shrink-0 rounded-full px-2 py-0.5 text-[11px] font-medium {user.totp_enabled ? 'bg-emerald-500/15 text-emerald-300' : 'bg-slate-800 text-slate-400'}">
          {user.totp_enabled ? 'Enabled' : 'Disabled'}
        </span>
      </div>

      {#if user.totp_enabled}
        <form onsubmit={handleDisableTOTP} class="space-y-3">
          <p class="text-xs text-slate-400">Enter your password and a current 6-digit authenticator code to disable 2FA.</p>
          <div>
            <label for="totp-disable-pw" class="mb-1 block text-xs text-slate-300">Password</label>
            <input id="totp-disable-pw" type="password" autocomplete="current-password" required placeholder="Password" bind:value={disablePass} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
          </div>
          <div>
            <label for="totp-disable-code" class="mb-1 block text-xs text-slate-300">6-digit code</label>
            <input id="totp-disable-code" type="text" inputmode="numeric" autocomplete="one-time-code" autocorrect="off" spellcheck="false" maxlength="6" required placeholder="123456" bind:value={disableCode} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
          </div>
          <button type="submit" class="rounded-lg border border-rose-500/50 bg-rose-500/10 px-4 py-2 text-xs font-semibold text-rose-300 hover:bg-rose-500/20">
            Disable 2FA
          </button>
        </form>
      {:else if totpSetup}
        <form onsubmit={confirmTOTP} class="space-y-3">
          <p class="text-xs text-slate-400">Add this key to your authenticator app (1Password, Bitwarden, Authy, Google Authenticator):</p>
          <div class="break-all rounded-lg bg-slate-950 p-2.5 font-mono text-xs text-emerald-300">{totpSetup.secret}</div>
          <div class="break-all text-[10px] text-slate-500">{totpSetup.otpauth_uri}</div>
          <div>
            <label for="totp-confirm-pw" class="mb-1 block text-xs text-slate-300">Current Password</label>
            <input id="totp-confirm-pw" type="password" autocomplete="current-password" required placeholder="Current password" bind:value={totpEnablePass} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white" />
          </div>
          <div>
            <label for="totp-confirm-code" class="mb-1 block text-xs text-slate-300">Verification code (6 digits)</label>
            <input id="totp-confirm-code" type="text" inputmode="numeric" autocomplete="one-time-code" autocorrect="off" spellcheck="false" maxlength="6" required placeholder="123456" bind:value={totpCode} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white tabular-nums" />
          </div>
          <div class="flex gap-2">
            <button type="button" onclick={() => { totpSetup = null; totpEnablePass = ''; totpCode = ''; }} class="rounded-lg border border-slate-700 px-3 py-2 text-xs text-slate-300">Cancel</button>
            <button type="submit" class="rounded-lg bg-emerald-500 px-4 py-2 text-xs font-semibold text-slate-950">Verify &amp; Enable</button>
          </div>
        </form>
      {:else}
        <p class="mb-4 text-xs text-slate-400">Protect your self-hosted ledger with RFC 6238 time-based one-time passwords.</p>
        <button onclick={startTOTP} class="rounded-lg bg-sky-500/20 px-4 py-2 text-xs font-semibold text-sky-200 hover:bg-sky-500/30">
          Set Up 2FA
        </button>
      {/if}
    </div>
  </div>

  <!-- Household Users (owner only) -->
  {#if user.role === 'owner'}
    <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
      <div class="mb-4 flex items-center gap-2 text-sm font-semibold text-white">
        <Users class="h-4 w-4 text-indigo-400" />
        Household Users
      </div>

      <div class="mb-4 divide-y divide-slate-800/70 text-sm">
        {#each household as u}
          <div class="flex items-center justify-between gap-2 py-2.5">
            <div class="flex min-w-0 flex-1 items-center gap-2">
              <span class="truncate font-medium text-white">{u.username}</span>
              <span class="shrink-0 rounded bg-slate-800 px-2 py-0.5 text-[10px] uppercase text-slate-300">{u.role}</span>
              {#if u.totp_enabled}
                <span class="shrink-0 rounded bg-emerald-500/15 px-1.5 py-0.5 text-[10px] text-emerald-300">2FA</span>
              {/if}
            </div>
            {#if u.id !== user.id}
              <button onclick={() => handleDeleteUser(u)} class="shrink-0 rounded p-1 text-slate-500 hover:text-rose-400">
                <Trash2 class="h-4 w-4" />
              </button>
            {/if}
          </div>
        {/each}
      </div>

      <form onsubmit={handleAddUser} class="grid items-end gap-2 sm:grid-cols-4">
        <div>
          <label for="new-user-name" class="mb-1 block text-[11px] font-medium text-slate-400">Username</label>
          <input id="new-user-name" autocomplete="off" spellcheck="false" required placeholder="Username" bind:value={newUsername} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white" />
        </div>
        <div>
          <label for="new-user-pass" class="mb-1 block text-[11px] font-medium text-slate-400">Password (8+)</label>
          <input id="new-user-pass" type="password" autocomplete="new-password" required minlength="8" placeholder="Password (8+)" bind:value={newUserPass} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white" />
        </div>
        <div>
          <label for="new-user-role" class="mb-1 block text-[11px] font-medium text-slate-400">Role</label>
          <select id="new-user-role" bind:value={newUserRole} class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white">
            <option value="member">Member</option>
            <option value="owner">Owner</option>
          </select>
        </div>
        <button type="submit" class="rounded-lg bg-emerald-500 px-3 py-2 text-xs font-semibold text-slate-950">Add Member</button>
      </form>
    </div>

    <!-- External Internet Services & Privacy (owner only) -->
    <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
      <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div class="flex items-center gap-2 text-sm font-semibold text-white">
          <Globe class="h-4 w-4 text-emerald-400" />
          External Internet Services &amp; Privacy
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <span class="rounded-full px-2.5 py-0.5 text-[11px] font-medium {extEnabledCount === 0 ? 'bg-slate-800 text-slate-300' : 'bg-emerald-500/15 text-emerald-300'}">
            {extEnabledCount === 0 ? 'Offline / Air-gapped' : `${extEnabledCount}/4 enabled`}
          </span>
          {#if extEnabledCount > 0}
            <button
              type="button"
              disabled={extBusy}
              onclick={() =>
                void saveExternalServicesPatch(
                  {
                    market_quotes_enabled: false,
                    expense_ratios_enabled: false,
                    mortgage_rates_enabled: false,
                    institution_icons_enabled: false
                  },
                  'Disabled all automatic external internet lookups.'
                )}
              class="rounded-lg border border-slate-700 px-2.5 py-1 text-[11px] font-medium text-slate-200 hover:bg-slate-800 disabled:opacity-50"
            >
              Disable All
            </button>
          {:else}
            <button
              type="button"
              disabled={extBusy}
              onclick={() =>
                void saveExternalServicesPatch(
                  {
                    market_quotes_enabled: true,
                    expense_ratios_enabled: false,
                    mortgage_rates_enabled: true,
                    institution_icons_enabled: true
                  },
                  'Restored default external internet settings.'
                )}
              class="rounded-lg border border-slate-700 px-2.5 py-1 text-[11px] font-medium text-slate-200 hover:bg-slate-800 disabled:opacity-50"
            >
              Reset Defaults
            </button>
          {/if}
        </div>
      </div>

      <p class="mb-3 text-xs leading-relaxed text-slate-400">
        Control every automatic, keyless outbound request CashCache can make. Bank Connections (Plaid/SimpleFIN), CMS Marketplace, Card Rewards Catalog Sync, RentCast Valuations, and Web Push each have their own opt-in controls.
      </p>

      <div class="space-y-2.5">
        <div class="flex items-start gap-2.5 rounded-xl border border-slate-800 bg-slate-950/60 px-3 py-2.5">
          <input
            id="ext-market-quotes"
            type="checkbox"
            disabled={extBusy}
            checked={extServices.market_quotes_enabled}
            onchange={(e) =>
              void saveExternalServicesPatch(
                { market_quotes_enabled: (e.currentTarget as HTMLInputElement).checked },
                (e.currentTarget as HTMLInputElement).checked
                  ? 'Live market quotes enabled.'
                  : 'Live market quotes disabled.'
              )}
            class="mt-0.5 h-4 w-4 shrink-0 accent-emerald-500"
          />
          <label for="ext-market-quotes" class="min-w-0 flex-1 text-xs leading-relaxed text-slate-300">
            <span class="font-medium text-slate-100">Live Stock/ETF Quotes &amp; Benchmarks</span>
            <span class="ml-1 text-[11px] text-slate-500">(query1.finance.yahoo.com)</span>
            {#if !extServices.market_data_env_enabled}
              <span class="ml-1.5 rounded bg-amber-500/15 px-1.5 py-0.5 text-[10px] text-amber-300">Blocked by MARKET_DATA_ENABLED=false</span>
            {/if}
            <div class="text-[11px] text-slate-500">Fetches daily ticker prices and benchmark history (S&amp;P 500, VTI, QQQ, VT, BND).</div>
          </label>
        </div>

        <div class="flex items-start justify-between gap-2.5 rounded-xl border border-slate-800 bg-slate-950/60 px-3 py-2.5">
          <div class="flex min-w-0 flex-1 items-start gap-2.5">
            <input
              id="ext-expense-ratios"
              type="checkbox"
              disabled={extBusy}
              checked={extServices.expense_ratios_enabled}
              onchange={(e) =>
                void saveExternalServicesPatch(
                  { expense_ratios_enabled: (e.currentTarget as HTMLInputElement).checked },
                  (e.currentTarget as HTMLInputElement).checked
                    ? 'Auto-fetch fund expense ratios enabled.'
                    : 'Auto-fetch fund expense ratios disabled (using built-in table + overrides).'
                )}
              class="mt-0.5 h-4 w-4 shrink-0 accent-emerald-500"
            />
            <label for="ext-expense-ratios" class="min-w-0 flex-1 text-xs leading-relaxed text-slate-300">
              <span class="font-medium text-slate-100">Auto-Fetch Fund Expense Ratios</span>
              <span class="ml-1 text-[11px] text-slate-500">(fc.yahoo.com / quoteSummary)</span>
              <div class="text-[11px] text-slate-500">Opt-in 30-day cache for ETF &amp; mutual fund fee updates. When off, uses only the local built-in table and manual overrides.</div>
            </label>
          </div>
          <button
            type="button"
            disabled={extBusy}
            onclick={() => void handleClearExpenseRatioCache()}
            class="shrink-0 rounded-lg border border-slate-700 px-2.5 py-1 text-[11px] font-medium text-slate-300 hover:bg-slate-800 disabled:opacity-50"
          >
            Clear Cache
          </button>
        </div>

        <div class="flex items-start gap-2.5 rounded-xl border border-slate-800 bg-slate-950/60 px-3 py-2.5">
          <input
            id="ext-mortgage-rates"
            type="checkbox"
            disabled={extBusy}
            checked={extServices.mortgage_rates_enabled}
            onchange={(e) =>
              void saveExternalServicesPatch(
                { mortgage_rates_enabled: (e.currentTarget as HTMLInputElement).checked },
                (e.currentTarget as HTMLInputElement).checked
                  ? 'Live mortgage market rates enabled.'
                  : 'Live mortgage market rates disabled.'
              )}
            class="mt-0.5 h-4 w-4 shrink-0 accent-emerald-500"
          />
          <label for="ext-mortgage-rates" class="min-w-0 flex-1 text-xs leading-relaxed text-slate-300">
            <span class="font-medium text-slate-100">Live Mortgage Market Rates</span>
            <span class="ml-1 text-[11px] text-slate-500">(fred.stlouisfed.org)</span>
            <div class="text-[11px] text-slate-500">Fetches Freddie Mac PMMS 30Y/15Y and 10Y Treasury benchmarks for refinance analysis.</div>
          </label>
        </div>

        <div class="flex items-start gap-2.5 rounded-xl border border-slate-800 bg-slate-950/60 px-3 py-2.5">
          <input
            id="ext-institution-icons"
            type="checkbox"
            disabled={extBusy}
            checked={extServices.institution_icons_enabled}
            onchange={(e) =>
              void saveExternalServicesPatch(
                { institution_icons_enabled: (e.currentTarget as HTMLInputElement).checked },
                (e.currentTarget as HTMLInputElement).checked
                  ? 'Institution logo & favicon fetching enabled.'
                  : 'Institution logo & favicon fetching disabled.'
              )}
            class="mt-0.5 h-4 w-4 shrink-0 accent-emerald-500"
          />
          <label for="ext-institution-icons" class="min-w-0 flex-1 text-xs leading-relaxed text-slate-300">
            <span class="font-medium text-slate-100">Institution Logos &amp; Favicons</span>
            <span class="ml-1 text-[11px] text-slate-500">(institution domains + Google/DuckDuckGo fallback)</span>
            <div class="text-[11px] text-slate-500">Already-cached logos, Plaid logos, and local monogram badges always work offline.</div>
          </label>
        </div>
      </div>

      {#if extMessage}
        <p class="mt-2.5 text-xs text-emerald-300">{extMessage}</p>
      {/if}
      {#if extError}
        <p class="mt-2.5 text-xs text-rose-300">{extError}</p>
      {/if}
    </div>

    <!-- External Integrations (owner only) -->
    <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
      <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div class="flex items-center gap-2 text-sm font-semibold text-white">
          <KeyRound class="h-4 w-4 text-emerald-400" />
          External Integrations — CMS Marketplace API
        </div>
        {#if cmsStatus.configured && cmsStatus.source === 'ui'}
          <span class="rounded-full bg-emerald-500/15 px-2.5 py-0.5 text-[11px] font-medium text-emerald-300">
            Configured (UI){cmsStatus.masked_hint ? ` · ${cmsStatus.masked_hint}` : ''}
          </span>
        {:else if cmsStatus.configured && cmsStatus.source === 'env'}
          <span class="rounded-full bg-sky-500/15 px-2.5 py-0.5 text-[11px] font-medium text-sky-300">
            Configured (Env){cmsStatus.masked_hint ? ` · ${cmsStatus.masked_hint}` : ''}
          </span>
        {:else}
          <span class="rounded-full bg-slate-800 px-2.5 py-0.5 text-[11px] font-medium text-slate-400">
            Not configured
          </span>
        {/if}
      </div>
      <p class="mb-3 text-xs leading-relaxed text-slate-400">
        Optional free API key from
        <a href="https://developer.cms.gov/marketplace-api/key-request.html" target="_blank" rel="noopener noreferrer" class="text-emerald-400 hover:underline">CMS HealthCare.gov</a>
        for live county/ZIP ACA Silver benchmark lookups in the retirement planner. Stored encrypted at rest (AES-256-GCM). Only 5-digit ZIP codes are queried — no personal income or family data leaves your server.
        {#if cmsStatus.updated_at}
          <span class="text-slate-500"> Updated {cmsStatus.updated_at.slice(0, 10)}.</span>
        {/if}
      </p>
      <form onsubmit={handleSaveCMSKey} class="flex flex-col gap-2 sm:flex-row sm:items-end">
        <div class="min-w-0 flex-1">
          <label for="cms-api-key" class="mb-1 block text-[11px] font-medium text-slate-400">CMS Marketplace API Key</label>
          <input
            id="cms-api-key"
            type="password"
            autocomplete="off"
            spellcheck="false"
            placeholder={cmsStatus.configured ? 'Enter new key to replace current key' : 'Paste CMS Marketplace API key'}
            bind:value={cmsKeyInput}
            class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
          />
        </div>
        <div class="flex flex-wrap gap-2">
          <button type="submit" disabled={cmsBusy || !cmsKeyInput.trim()} class="rounded-lg bg-emerald-500 px-3 py-2 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50">
            Save Key
          </button>
          <button type="button" onclick={handleTestCMSKey} disabled={cmsBusy || (!cmsKeyInput.trim() && !cmsStatus.configured)} class="rounded-lg border border-slate-700 px-3 py-2 text-xs font-medium text-slate-200 hover:bg-slate-800 disabled:opacity-50">
            Test Key
          </button>
          {#if cmsStatus.source === 'ui'}
            <button type="button" onclick={handleRemoveCMSKey} disabled={cmsBusy} class="rounded-lg border border-rose-500/40 px-3 py-2 text-xs font-medium text-rose-300 hover:bg-rose-500/10 disabled:opacity-50">
              Remove
            </button>
          {/if}
        </div>
      </form>
      {#if cmsMessage}
        <p class="mt-2 text-xs text-emerald-300">{cmsMessage}</p>
      {/if}
      {#if cmsError}
        <p class="mt-2 text-xs text-rose-300">{cmsError}</p>
      {/if}
    </div>
  {/if}

  <!-- Credit Card Rewards Optimizer (Opt-in) -->
  <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
    <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
      <div class="flex items-center gap-2 text-sm font-semibold text-white">
        <CreditCard class="h-4 w-4 text-emerald-400" />
        Credit Card Rewards Optimizer (Opt-in)
      </div>
      <span class="rounded-full bg-slate-800 px-2.5 py-0.5 text-[11px] font-medium text-slate-300">
        Catalog: {rewardsSettings.catalog_source || 'builtin'}{rewardsSettings.card_count ? ` · ${rewardsSettings.card_count} cards` : ''}{rewardsSettings.catalog_version ? ` · v${rewardsSettings.catalog_version}` : ''}
      </span>
    </div>
    <p class="mb-3 text-xs leading-relaxed text-slate-400">
      Adds a <strong class="text-slate-200">Card Rewards</strong> tab in Reports with auto-matched card profiles, missed-rewards audits, spend-cap trackers, annual-fee ROI, and a Best Card cheat sheet. Runs completely locally against the card catalog.
      {#if rewardsSettings.catalog_updated_at}
        <span class="text-slate-500"> Updated {rewardsSettings.catalog_updated_at.slice(0, 10)}.</span>
      {/if}
    </p>
    <div class="flex items-center gap-2.5 rounded-xl border border-slate-800 bg-slate-950/60 px-3 py-2.5">
      <input
        id="card-rewards-enabled"
        type="checkbox"
        checked={rewardsSettings.enabled}
        disabled={rewardsBusy}
        onchange={(e) => handleToggleCardRewards((e.currentTarget as HTMLInputElement).checked)}
        class="h-4 w-4 rounded border-slate-600 bg-slate-900 accent-emerald-500"
      />
      <label for="card-rewards-enabled" class="cursor-pointer text-xs font-medium text-slate-100">
        Enable Credit Card Rewards Optimizer in Reports
      </label>
    </div>

    {#if user.role === 'owner'}
      <div class="mt-4 space-y-3 border-t border-slate-800/80 pt-4">
        <div class="text-xs font-semibold text-slate-200">Catalog Updates (Owner only)</div>
        <p class="text-[11px] leading-relaxed text-slate-400">
          Accepts CashCache catalog JSON or <code class="rounded bg-slate-800 px-1 text-slate-300">thedavidweng/opencard-db</code> (<code class="rounded bg-slate-800 px-1 text-slate-300">cards-all.json</code>). OpenCard DB cards are automatically merged onto the curated built-in catalog so existing caps and exclusions stay intact.
        </p>
        <form onsubmit={handleRefreshRewardsURL} class="flex flex-col gap-2 sm:flex-row sm:items-end">
          <div class="min-w-0 flex-1">
            <label for="rewards-catalog-url" class="mb-1 block text-[11px] font-medium text-slate-400">
              HTTPS Catalog JSON URL
            </label>
            <input
              id="rewards-catalog-url"
              type="url"
              placeholder="https://example.com/cards-catalog.json"
              bind:value={rewardsCatalogURL}
              class="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
            />
          </div>
          <div class="flex flex-wrap gap-2">
            <button
              type="submit"
              disabled={rewardsBusy || !rewardsCatalogURL.trim()}
              class="rounded-lg bg-emerald-500 px-3 py-2 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
            >
              Fetch &amp; Update
            </button>
            <button
              type="button"
              onclick={handleSyncOpenCardDB}
              disabled={rewardsBusy}
              class="rounded-lg border border-emerald-500/40 bg-emerald-500/10 px-3 py-2 text-xs font-medium text-emerald-300 hover:bg-emerald-500/20 disabled:opacity-50"
            >
              Sync OpenCard DB
            </button>
            <button
              type="button"
              onclick={() => (rewardsJSONOpen = !rewardsJSONOpen)}
              class="rounded-lg border border-slate-700 px-3 py-2 text-xs font-medium text-slate-200 hover:bg-slate-800"
            >
              {rewardsJSONOpen ? 'Hide JSON' : 'Import JSON'}
            </button>
            {#if rewardsSettings.catalog_source && rewardsSettings.catalog_source !== 'builtin'}
              <button
                type="button"
                onclick={handleResetRewardsCatalog}
                disabled={rewardsBusy}
                class="rounded-lg border border-rose-500/40 px-3 py-2 text-xs font-medium text-rose-300 hover:bg-rose-500/10 disabled:opacity-50"
              >
                Reset to Built-in
              </button>
            {/if}
          </div>
        </form>

        <div class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-800 bg-slate-950/50 px-3 py-2.5">
          <div class="flex items-center gap-2">
            <input
              id="rewards-auto-sync"
              type="checkbox"
              bind:checked={rewardsAutoSyncEnabled}
              disabled={rewardsBusy}
              class="h-4 w-4 rounded border-slate-600 bg-slate-900 accent-emerald-500"
            />
            <label for="rewards-auto-sync" class="cursor-pointer text-xs font-medium text-slate-200">
              Auto-sync catalog on schedule
            </label>
          </div>
          <div class="flex flex-wrap items-center gap-2">
            <label for="rewards-auto-sync-interval" class="text-[11px] text-slate-400">Every</label>
            <select
              id="rewards-auto-sync-interval"
              bind:value={rewardsAutoSyncInterval}
              disabled={rewardsBusy}
              class="rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white"
            >
              <option value={1}>Daily</option>
              <option value={7}>Weekly</option>
              <option value={14}>Every 2 weeks</option>
              <option value={30}>Monthly</option>
            </select>
            <button
              type="button"
              onclick={handleSaveRewardsAutoSync}
              disabled={rewardsBusy}
              class="rounded-lg border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs font-medium text-slate-100 hover:bg-slate-800 disabled:opacity-50"
            >
              Save Schedule
            </button>
          </div>
        </div>

        {#if rewardsSettings.last_auto_sync_at}
          <p class="text-[11px] text-slate-400">
            Last auto-sync: {rewardsSettings.last_auto_sync_at.slice(0, 16).replace('T', ' ')} UTC
          </p>
        {/if}
        {#if rewardsSettings.last_auto_sync_error}
          <p class="text-[11px] text-amber-300">
            Last auto-sync error: {rewardsSettings.last_auto_sync_error}
          </p>
        {/if}

        {#if rewardsJSONOpen}
          <div class="space-y-2">
            <label for="rewards-catalog-json" class="block text-[11px] font-medium text-slate-400">
              Paste Catalog JSON
            </label>
            <textarea
              id="rewards-catalog-json"
              rows="5"
              bind:value={rewardsCatalogJSON}
              placeholder={'{"version":"2026.2","cards":[{"id":"my-card","issuer":"Bank","name":"Card","currency":"cashback","default_point_value_cents":1,"annual_fee_cents":0,"base_rate":2,"rules":[]}]}'}
              class="w-full rounded-lg border border-slate-700 bg-slate-950 p-2.5 font-mono text-[11px] text-white"
            ></textarea>
            <button
              type="button"
              onclick={handleImportRewardsJSON}
              disabled={rewardsBusy || !rewardsCatalogJSON.trim()}
              class="rounded-lg bg-emerald-500 px-3 py-1.5 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
            >
              Import JSON
            </button>
          </div>
        {/if}
      </div>
    {/if}

    {#if rewardsMessage}
      <p class="mt-2 text-xs text-emerald-300">{rewardsMessage}</p>
    {/if}
    {#if rewardsError}
      <p class="mt-2 text-xs text-rose-300">{rewardsError}</p>
    {/if}
  </div>

  <!-- Backups & Exports -->
  <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
    <DocumentVaultPanel entityType="general" entityID="general" title="Encrypted Household Document Vault" />
  </div>

  <div class="rounded-2xl border border-slate-800 bg-slate-900/80 p-5">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
      <div class="flex items-center gap-2 text-sm font-semibold text-white">
        <HardDrive class="h-4 w-4 text-emerald-400" />
        Backups &amp; Data Export
      </div>
      <div class="flex flex-wrap gap-2">
        <a href="/api/v1/export/json" class="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 px-3 py-1.5 text-xs text-slate-200 hover:bg-slate-800">
          <Download class="h-3.5 w-3.5" /> Export JSON
        </a>
        <a href="/api/v1/export/transactions.csv" class="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 px-3 py-1.5 text-xs text-slate-200 hover:bg-slate-800">
          <Download class="h-3.5 w-3.5" /> Export CSV
        </a>
        {#if user.role === 'owner' && engine === 'sqlite'}
          <button onclick={handleBackupNow} disabled={backingUp} class="rounded-lg bg-emerald-500 px-3 py-1.5 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-60">
            {backingUp ? 'Backing up...' : 'Backup Now'}
          </button>
        {/if}
      </div>
    </div>

    {#if user.role !== 'owner'}
      <p class="text-xs text-slate-400">Full database backups are managed by the household owner.</p>
    {:else if engine === 'sqlite'}
      {#if backups.length === 0}
        <p class="text-xs text-slate-500">No backups saved yet. Scheduled backups run daily automatically (14-day retention).</p>
      {:else}
        <div class="divide-y divide-slate-800/70 text-xs">
          {#each backups as b}
            <div class="flex items-center justify-between gap-3 py-2">
              <div class="flex min-w-0 flex-1 flex-wrap items-baseline gap-x-2">
                <span class="break-all font-mono text-slate-200">{b.name}</span>
                <span class="shrink-0 text-slate-500">{formatBytes(b.size_bytes)}</span>
              </div>
              <a href="/api/v1/system/backups/{encodeURIComponent(b.name)}/download" class="shrink-0 text-emerald-400 hover:underline">Download</a>
            </div>
          {/each}
        </div>
      {/if}
    {:else}
      <p class="text-xs text-slate-400">
        Running on PostgreSQL — use <code class="rounded bg-slate-800 px-1">pg_dump</code> for binary backups, or use the JSON/CSV exports above.
      </p>
    {/if}
  </div>
</div>
