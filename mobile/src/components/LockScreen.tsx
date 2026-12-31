import React, { useEffect, useState } from 'react';
import {
  ActivityIndicator,
  Pressable,
  StyleSheet,
  Text,
  View,
} from 'react-native';
import { Fingerprint, Lock, LogOut } from 'lucide-react-native';
import { radius, spacing, ThemeColors, typography } from '@/theme';

interface LockScreenProps {
  colors: ThemeColors;
  username?: string;
  onUnlock: () => Promise<boolean>;
  onSignOut: () => Promise<void>;
}

export function LockScreen({ colors, username, onUnlock, onSignOut }: LockScreenProps) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleUnlock = async () => {
    setBusy(true);
    setError(null);
    try {
      const ok = await onUnlock();
      if (!ok) {
        setError('Authentication cancelled or failed. Try again.');
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Unable to unlock.');
    } finally {
      setBusy(false);
    }
  };

  useEffect(() => {
    void handleUnlock();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  return (
    <View style={[styles.container, { backgroundColor: colors.bg }]}>
      <View style={styles.content}>
        <View
          style={[
            styles.iconCircle,
            { backgroundColor: colors.primaryMuted, borderColor: colors.primary },
          ]}
        >
          <Lock size={34} color={colors.primaryBright} />
        </View>
        <Text style={[styles.title, { color: colors.text }]}>CashCache Locked</Text>
        <Text style={[styles.subtitle, { color: colors.textMuted }]}>
          {username ? `Signed in as ${username}. ` : ''}
          Unlock with Face ID or device passcode to continue.
        </Text>

        {error ? (
          <View style={[styles.errorBox, { backgroundColor: colors.dangerMuted }]}>
            <Text style={[styles.errorText, { color: colors.danger }]}>{error}</Text>
          </View>
        ) : null}

        <Pressable
          style={({ pressed }) => [
            styles.primaryBtn,
            { backgroundColor: colors.primary, opacity: pressed || busy ? 0.8 : 1 },
          ]}
          disabled={busy}
          onPress={() => void handleUnlock()}
        >
          {busy ? (
            <ActivityIndicator color="#FFFFFF" />
          ) : (
            <>
              <Fingerprint size={20} color="#FFFFFF" />
              <Text style={styles.primaryBtnText}>Unlock</Text>
            </>
          )}
        </Pressable>

        <Pressable
          style={styles.secondaryBtn}
          disabled={busy}
          onPress={() => void onSignOut()}
        >
          <LogOut size={16} color={colors.textMuted} />
          <Text style={[styles.secondaryBtnText, { color: colors.textMuted }]}>
            Sign out
          </Text>
        </Pressable>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  container: {
    position: 'absolute',
    top: 0,
    right: 0,
    bottom: 0,
    left: 0,
    zIndex: 9998,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: spacing.xxl,
  },
  content: {
    width: '100%',
    maxWidth: 360,
    alignItems: 'center',
  },
  iconCircle: {
    width: 76,
    height: 76,
    borderRadius: 24,
    borderWidth: 1,
    alignItems: 'center',
    justifyContent: 'center',
    marginBottom: spacing.lg,
  },
  title: {
    ...typography.title,
    marginBottom: spacing.sm,
    textAlign: 'center',
  },
  subtitle: {
    ...typography.body,
    textAlign: 'center',
    marginBottom: spacing.xl,
    lineHeight: 22,
  },
  errorBox: {
    width: '100%',
    borderRadius: radius.md,
    padding: spacing.md,
    marginBottom: spacing.lg,
  },
  errorText: {
    ...typography.caption,
    textAlign: 'center',
  },
  primaryBtn: {
    width: '100%',
    height: 50,
    borderRadius: radius.md,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: spacing.sm,
    marginBottom: spacing.md,
  },
  primaryBtnText: {
    ...typography.bodyBold,
    color: '#FFFFFF',
  },
  secondaryBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.xs,
    paddingVertical: spacing.sm,
    paddingHorizontal: spacing.md,
  },
  secondaryBtnText: {
    ...typography.captionBold,
  },
});
