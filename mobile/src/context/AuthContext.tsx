import React, {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react';
import { AppState, type AppStateStatus, Platform } from 'react-native';
import * as SecureStore from 'expo-secure-store';
import * as LocalAuthentication from 'expo-local-authentication';
import Constants from 'expo-constants';
import type { ApiClient, DevicePlatform, ServerMeta, User } from '@cashcache/core';
import {
  configureApiClient,
  getApiClient,
  probeServerMeta,
  setApiToken,
} from '@/lib/client';
import { getThemeColors, type ThemeColors, type ThemeMode } from '@/theme';

const KEYS = {
  serverURL: 'cashcache.server_url',
  token: 'cashcache.device_token',
  user: 'cashcache.user_json',
  lockEnabled: 'cashcache.lock_enabled',
  privacyMask: 'cashcache.privacy_mask',
  themeMode: 'cashcache.theme_mode',
} as const;

interface AuthContextValue {
  ready: boolean;
  serverURL: string | null;
  serverMeta: ServerMeta | null;
  token: string | null;
  user: User | null;
  api: ApiClient;
  themeMode: ThemeMode;
  colors: ThemeColors;
  privacyMask: boolean;
  lockEnabled: boolean;
  biometricsAvailable: boolean;
  isLocked: boolean;
  showPrivacyShield: boolean;
  connectServer: (rawURL: string) => Promise<ServerMeta>;
  disconnectServer: () => Promise<void>;
  signIn: (opts: {
    username: string;
    password: string;
    totpCode?: string;
    deviceName?: string;
  }) => Promise<void>;
  signOut: () => Promise<void>;
  lockNow: () => void;
  unlockWithBiometrics: () => Promise<boolean>;
  setLockEnabled: (enabled: boolean) => Promise<boolean>;
  setPrivacyMask: (masked: boolean) => Promise<void>;
  setThemeMode: (mode: ThemeMode) => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

function detectPlatform(): DevicePlatform {
  if (Platform.OS === 'ios') return 'ios';
  if (Platform.OS === 'android') return 'android';
  return 'other';
}

function defaultDeviceName(): string {
  const name = Constants.deviceName?.trim();
  if (name) return name;
  return Platform.OS === 'ios' ? 'iPhone' : Platform.OS === 'android' ? 'Android Device' : 'Mobile Device';
}

async function safeGetItem(key: string): Promise<string | null> {
  try {
    return await SecureStore.getItemAsync(key);
  } catch {
    return null;
  }
}

async function safeSetItem(key: string, value: string): Promise<void> {
  try {
    await SecureStore.setItemAsync(key, value);
  } catch {
    // ignore storage errors
  }
}

async function safeDeleteItem(key: string): Promise<void> {
  try {
    await SecureStore.deleteItemAsync(key);
  } catch {
    // ignore storage errors
  }
}

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const [ready, setReady] = useState(false);
  const [serverURL, setServerURL] = useState<string | null>(null);
  const [serverMeta, setServerMeta] = useState<ServerMeta | null>(null);
  const [token, setToken] = useState<string | null>(null);
  const [user, setUser] = useState<User | null>(null);
  const [themeMode, setThemeModeState] = useState<ThemeMode>('dark');
  const [privacyMask, setPrivacyMaskState] = useState(false);
  const [lockEnabled, setLockEnabledState] = useState(false);
  const [biometricsAvailable, setBiometricsAvailable] = useState(false);
  const [isLocked, setIsLocked] = useState(false);
  const [showPrivacyShield, setShowPrivacyShield] = useState(false);
  const [apiVersion, setApiVersion] = useState(0);

  const lockEnabledRef = useRef(false);
  const tokenRef = useRef<string | null>(null);
  const appStateRef = useRef<AppStateStatus>((AppState.currentState as AppStateStatus) || 'active');
  const backgroundedAtRef = useRef<number | null>(null);

  useEffect(() => {
    lockEnabledRef.current = lockEnabled;
  }, [lockEnabled]);

  useEffect(() => {
    tokenRef.current = token;
  }, [token]);

  const clearAuthLocal = useCallback(async () => {
    setApiToken(null);
    setToken(null);
    setUser(null);
    setIsLocked(false);
    await Promise.all([safeDeleteItem(KEYS.token), safeDeleteItem(KEYS.user)]);
  }, []);

  const syncClient = useCallback(
    (nextServerURL: string, nextToken: string | null) => {
      configureApiClient({
        serverURL: nextServerURL,
        token: nextToken,
        onUnauthorized: () => {
          void clearAuthLocal();
        },
        onLocked: () => {
          setIsLocked(true);
        },
      });
      setApiVersion((v) => v + 1);
    },
    [clearAuthLocal]
  );

  // Hydrate persisted state on launch
  useEffect(() => {
    let active = true;
    (async () => {
      const [
        storedURL,
        storedToken,
        storedUser,
        storedLock,
        storedMask,
        storedTheme,
        hasHardware,
        enrolled,
      ] = await Promise.all([
        safeGetItem(KEYS.serverURL),
        safeGetItem(KEYS.token),
        safeGetItem(KEYS.user),
        safeGetItem(KEYS.lockEnabled),
        safeGetItem(KEYS.privacyMask),
        safeGetItem(KEYS.themeMode),
        LocalAuthentication.hasHardwareAsync().catch(() => false),
        LocalAuthentication.isEnrolledAsync().catch(() => false),
      ]);

      if (!active) return;

      setBiometricsAvailable(Boolean(hasHardware && enrolled));

      if (storedTheme === 'light' || storedTheme === 'dark') {
        setThemeModeState(storedTheme);
      }
      setPrivacyMaskState(storedMask === '1');
      const lockOn = storedLock === '1';
      setLockEnabledState(lockOn);
      lockEnabledRef.current = lockOn;

      if (storedURL) {
        setServerURL(storedURL);
        syncClient(storedURL, storedToken);
        if (storedToken) {
          setToken(storedToken);
          tokenRef.current = storedToken;
          if (lockOn) {
            setIsLocked(true);
          }
          if (storedUser) {
            try {
              setUser(JSON.parse(storedUser) as User);
            } catch {
              // ignore corrupt user cache
            }
          }
        }
        // Best-effort refresh server meta in background
        probeServerMeta(storedURL)
          .then(({ meta }) => {
            if (active) setServerMeta(meta);
          })
          .catch(() => {
            // keep cached URL; user can retry on network error
          });
      }

      setReady(true);
    })();
    return () => {
      active = false;
    };
  }, [syncClient]);

  // Privacy shield & lock on background/foreground transitions
  useEffect(() => {
    const sub = AppState.addEventListener('change', (nextState: AppStateStatus) => {
      const prev = appStateRef.current;
      appStateRef.current = nextState;

      if (nextState === 'inactive' || nextState === 'background') {
        if (tokenRef.current) {
          setShowPrivacyShield(true);
        }
        if (nextState === 'background') {
          backgroundedAtRef.current = Date.now();
        }
      } else if (nextState === 'active') {
        setShowPrivacyShield(false);
        if (
          prev !== 'active' &&
          lockEnabledRef.current &&
          tokenRef.current &&
          backgroundedAtRef.current !== null &&
          Date.now() - backgroundedAtRef.current >= 1500
        ) {
          setIsLocked(true);
        }
        backgroundedAtRef.current = null;
      }
    });
    return () => sub.remove();
  }, []);

  const connectServer = useCallback(
    async (rawURL: string): Promise<ServerMeta> => {
      const { url, meta } = await probeServerMeta(rawURL);
      await safeSetItem(KEYS.serverURL, url);
      setServerURL(url);
      setServerMeta(meta);
      syncClient(url, tokenRef.current);
      return meta;
    },
    [syncClient]
  );

  const disconnectServer = useCallback(async () => {
    await clearAuthLocal();
    await safeDeleteItem(KEYS.serverURL);
    setServerURL(null);
    setServerMeta(null);
    syncClient('', null);
  }, [clearAuthLocal, syncClient]);

  const signIn = useCallback(
    async (opts: {
      username: string;
      password: string;
      totpCode?: string;
      deviceName?: string;
    }) => {
      if (!serverURL) {
        throw new Error('Connect to a CashCache server first.');
      }
      const client = getApiClient();
      const res = await client.deviceLogin({
        username: opts.username.trim(),
        password: opts.password,
        totp_code: opts.totpCode?.trim() || undefined,
        device_name: opts.deviceName?.trim() || defaultDeviceName(),
        platform: detectPlatform(),
      });
      await Promise.all([
        safeSetItem(KEYS.token, res.token),
        safeSetItem(KEYS.user, JSON.stringify(res.user)),
      ]);
      syncClient(serverURL, res.token);
      setToken(res.token);
      tokenRef.current = res.token;
      setUser(res.user);
      setIsLocked(false);
    },
    [serverURL, syncClient]
  );

  const signOut = useCallback(async () => {
    if (tokenRef.current) {
      try {
        await getApiClient().deviceLogout();
      } catch {
        // Proceed with local sign-out even if offline or token already revoked
      }
    }
    await clearAuthLocal();
  }, [clearAuthLocal]);

  const lockNow = useCallback(() => {
    if (tokenRef.current) {
      setIsLocked(true);
    }
  }, []);

  const unlockWithBiometrics = useCallback(async (): Promise<boolean> => {
    try {
      const result = await LocalAuthentication.authenticateAsync({
        promptMessage: 'Unlock CashCache',
        fallbackLabel: 'Use Passcode',
        cancelLabel: 'Cancel',
        disableDeviceFallback: false,
      });
      if (result.success) {
        setIsLocked(false);
        return true;
      }
      return false;
    } catch {
      return false;
    }
  }, []);

  const setLockEnabled = useCallback(async (enabled: boolean): Promise<boolean> => {
    if (enabled) {
      const supported = await LocalAuthentication.hasHardwareAsync().catch(() => false);
      const enrolled = await LocalAuthentication.isEnrolledAsync().catch(() => false);
      setBiometricsAvailable(Boolean(supported && enrolled));
      if (!supported) {
        return false;
      }
      const check = await LocalAuthentication.authenticateAsync({
        promptMessage: 'Enable Biometric Lock',
        cancelLabel: 'Cancel',
        disableDeviceFallback: false,
      });
      if (!check.success) {
        return false;
      }
    }
    setLockEnabledState(enabled);
    lockEnabledRef.current = enabled;
    await safeSetItem(KEYS.lockEnabled, enabled ? '1' : '0');
    return true;
  }, []);

  const setPrivacyMask = useCallback(async (masked: boolean) => {
    setPrivacyMaskState(masked);
    await safeSetItem(KEYS.privacyMask, masked ? '1' : '0');
  }, []);

  const setThemeMode = useCallback(async (mode: ThemeMode) => {
    setThemeModeState(mode);
    await safeSetItem(KEYS.themeMode, mode);
  }, []);

  const colors = useMemo(() => getThemeColors(themeMode), [themeMode]);

  // eslint-disable-next-line react-hooks/exhaustive-deps
  const api = useMemo(() => getApiClient(), [apiVersion]);

  const value = useMemo<AuthContextValue>(
    () => ({
      ready,
      serverURL,
      serverMeta,
      token,
      user,
      api,
      themeMode,
      colors,
      privacyMask,
      lockEnabled,
      biometricsAvailable,
      isLocked,
      showPrivacyShield,
      connectServer,
      disconnectServer,
      signIn,
      signOut,
      lockNow,
      unlockWithBiometrics,
      setLockEnabled,
      setPrivacyMask,
      setThemeMode,
    }),
    [
      ready,
      serverURL,
      serverMeta,
      token,
      user,
      api,
      themeMode,
      colors,
      privacyMask,
      lockEnabled,
      biometricsAvailable,
      isLocked,
      showPrivacyShield,
      connectServer,
      disconnectServer,
      signIn,
      signOut,
      lockNow,
      unlockWithBiometrics,
      setLockEnabled,
      setPrivacyMask,
      setThemeMode,
    ]
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error('useAuth must be used within AuthProvider');
  }
  return ctx;
}
