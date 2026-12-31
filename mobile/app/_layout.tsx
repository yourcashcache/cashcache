import React, { useEffect } from 'react';
import { ActivityIndicator, StyleSheet, View } from 'react-native';
import { Slot, useRouter, useSegments } from 'expo-router';
import { StatusBar } from 'expo-status-bar';
import { SafeAreaProvider } from 'react-native-safe-area-context';
import { AuthProvider, useAuth } from '@/context/AuthContext';
import { LockScreen } from '@/components/LockScreen';
import { PrivacyShield } from '@/components/PrivacyShield';

function RootGate() {
  const {
    ready,
    serverURL,
    token,
    user,
    colors,
    themeMode,
    isLocked,
    showPrivacyShield,
    unlockWithBiometrics,
    signOut,
  } = useAuth();
  const segments = useSegments();
  const router = useRouter();

  useEffect(() => {
    if (!ready) return;
    const segs: readonly string[] = segments;
    const inAuth = segs[0] === '(auth)';
    const authScreen = inAuth ? segs[1] : undefined;

    if (!serverURL) {
      if (authScreen !== 'connect') {
        router.replace('/(auth)/connect');
      }
      return;
    }

    if (!token) {
      if (authScreen !== 'login' && authScreen !== 'connect') {
        router.replace('/(auth)/login');
      }
      return;
    }

    if (inAuth) {
      router.replace('/(tabs)');
    }
  }, [ready, serverURL, token, segments, router]);

  if (!ready) {
    return (
      <View style={[styles.loading, { backgroundColor: colors.bg }]}>
        <ActivityIndicator size="large" color={colors.primaryBright} />
        <StatusBar style={themeMode === 'dark' ? 'light' : 'dark'} />
      </View>
    );
  }

  return (
    <View style={[styles.root, { backgroundColor: colors.bg }]}>
      <StatusBar style={themeMode === 'dark' ? 'light' : 'dark'} />
      <Slot />
      {token && isLocked ? (
        <LockScreen
          colors={colors}
          username={user?.username}
          onUnlock={unlockWithBiometrics}
          onSignOut={signOut}
        />
      ) : null}
      {showPrivacyShield ? <PrivacyShield /> : null}
    </View>
  );
}

export default function RootLayout() {
  return (
    <SafeAreaProvider>
      <AuthProvider>
        <RootGate />
      </AuthProvider>
    </SafeAreaProvider>
  );
}

const styles = StyleSheet.create({
  root: {
    flex: 1,
  },
  loading: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
  },
});
