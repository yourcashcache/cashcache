import React, { useState } from 'react';
import {
  ActivityIndicator,
  KeyboardAvoidingView,
  Platform,
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
} from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { useRouter } from 'expo-router';
import { ArrowLeft, KeyRound, Lock, User as UserIcon } from 'lucide-react-native';
import { ApiError } from '@cashcache/core';
import { useAuth } from '@/context/AuthContext';
import { radius, spacing, typography } from '@/theme';

export default function LoginScreen() {
  const { serverURL, serverMeta, signIn, colors } = useAuth();
  const router = useRouter();
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');
  const [needsTotp, setNeedsTotp] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleLogin = async () => {
    setBusy(true);
    setError(null);
    try {
      await signIn({
        username,
        password,
        totpCode: totpCode.trim() || undefined,
      });
      router.replace('/(tabs)');
    } catch (e) {
      if (e instanceof ApiError && e.totpRequired) {
        setNeedsTotp(true);
        setError('Enter your 6-digit authenticator code to finish signing in.');
      } else {
        setError(e instanceof Error ? e.message : 'Sign-in failed.');
      }
    } finally {
      setBusy(false);
    }
  };

  return (
    <SafeAreaView style={[styles.safe, { backgroundColor: colors.bg }]}>
      <KeyboardAvoidingView
        behavior={Platform.OS === 'ios' ? 'padding' : undefined}
        style={styles.flex}
      >
        <ScrollView
          contentContainerStyle={styles.container}
          keyboardShouldPersistTaps="handled"
          keyboardDismissMode="on-drag"
        >
          <Pressable
            onPress={() => router.replace('/(auth)/connect')}
            style={styles.backBtn}
          >
            <ArrowLeft size={16} color={colors.textMuted} />
            <Text style={[styles.backText, { color: colors.textMuted }]}>
              Change server
            </Text>
          </Pressable>

          <Text style={[styles.title, { color: colors.text }]}>Sign in</Text>
          <Text style={[styles.subtitle, { color: colors.textMuted }]} numberOfLines={2}>
            {serverURL ?? 'Not connected'}
            {serverMeta ? ` · API ${serverMeta.api_version}` : ''}
          </Text>

          <View
            style={[
              styles.card,
              { backgroundColor: colors.surface, borderColor: colors.border },
            ]}
          >
            <Text style={[styles.label, { color: colors.textMuted }]}>Username</Text>
            <View
              style={[
                styles.inputWrap,
                { backgroundColor: colors.inputBg, borderColor: colors.border },
              ]}
            >
              <UserIcon size={18} color={colors.textSubtle} />
              <TextInput
                style={[styles.input, { color: colors.text }]}
                placeholder="Username"
                placeholderTextColor={colors.textSubtle}
                autoCapitalize="none"
                autoCorrect={false}
                textContentType="username"
                keyboardAppearance={colors.mode}
                value={username}
                onChangeText={setUsername}
              />
            </View>

            <Text style={[styles.label, { color: colors.textMuted, marginTop: spacing.md }]}>
              Password
            </Text>
            <View
              style={[
                styles.inputWrap,
                { backgroundColor: colors.inputBg, borderColor: colors.border },
              ]}
            >
              <Lock size={18} color={colors.textSubtle} />
              <TextInput
                style={[styles.input, { color: colors.text }]}
                placeholder="Password"
                placeholderTextColor={colors.textSubtle}
                secureTextEntry
                autoCapitalize="none"
                textContentType="password"
                keyboardAppearance={colors.mode}
                value={password}
                onChangeText={setPassword}
                onSubmitEditing={() => {
                  if (!needsTotp) void handleLogin();
                }}
              />
            </View>

            <Pressable
              onPress={() => setNeedsTotp((prev) => !prev)}
              style={styles.totpToggle}
            >
              <Text style={[styles.totpToggleText, { color: colors.primaryBright }]}>
                {needsTotp ? 'Hide 2FA code field' : 'Have a 2FA code?'}
              </Text>
            </Pressable>

            {needsTotp ? (
              <>
                <Text style={[styles.label, { color: colors.textMuted }]}>
                  Authenticator Code (TOTP)
                </Text>
                <View
                  style={[
                    styles.inputWrap,
                    { backgroundColor: colors.inputBg, borderColor: colors.border },
                  ]}
                >
                  <KeyRound size={18} color={colors.textSubtle} />
                  <TextInput
                    style={[styles.input, { color: colors.text }]}
                    placeholder="123456"
                    placeholderTextColor={colors.textSubtle}
                    keyboardType="number-pad"
                    maxLength={8}
                    textContentType="oneTimeCode"
                    keyboardAppearance={colors.mode}
                    value={totpCode}
                    onChangeText={setTotpCode}
                    onSubmitEditing={() => void handleLogin()}
                  />
                </View>
              </>
            ) : null}

            {error ? (
              <View style={[styles.errorBox, { backgroundColor: colors.dangerMuted }]}>
                <Text style={[styles.errorText, { color: colors.danger }]}>{error}</Text>
              </View>
            ) : null}

            <Pressable
              style={({ pressed }) => [
                styles.button,
                {
                  backgroundColor: colors.primary,
                  opacity:
                    pressed || busy || !username.trim() || !password ? 0.7 : 1,
                },
              ]}
              disabled={busy || !username.trim() || !password}
              onPress={() => void handleLogin()}
            >
              {busy ? (
                <ActivityIndicator color="#FFFFFF" />
              ) : (
                <Text style={styles.buttonText}>Sign In & Pair Device</Text>
              )}
            </Pressable>

            <Text style={[styles.securityNote, { color: colors.textSubtle }]}>
              Your device receives a revocable 90-day Bearer token stored in hardware-backed
              secure storage.
            </Text>
          </View>
        </ScrollView>
      </KeyboardAvoidingView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: {
    flex: 1,
  },
  flex: {
    flex: 1,
  },
  container: {
    flexGrow: 1,
    justifyContent: 'center',
    padding: spacing.xxl,
  },
  backBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.xs,
    marginBottom: spacing.lg,
    alignSelf: 'flex-start',
  },
  backText: {
    ...typography.captionBold,
  },
  title: {
    ...typography.title,
    marginBottom: spacing.xs,
  },
  subtitle: {
    ...typography.caption,
    marginBottom: spacing.xl,
  },
  card: {
    borderWidth: 1,
    borderRadius: radius.lg,
    padding: spacing.lg,
  },
  label: {
    ...typography.captionBold,
    marginBottom: spacing.sm,
  },
  inputWrap: {
    flexDirection: 'row',
    alignItems: 'center',
    borderWidth: 1,
    borderRadius: radius.md,
    paddingHorizontal: spacing.md,
    height: 48,
    gap: spacing.sm,
  },
  input: {
    flex: 1,
    paddingVertical: 0,
    ...typography.body,
  },
  totpToggle: {
    alignSelf: 'flex-start',
    marginTop: spacing.md,
    marginBottom: spacing.sm,
  },
  totpToggleText: {
    ...typography.captionBold,
  },
  errorBox: {
    borderRadius: radius.md,
    padding: spacing.md,
    marginTop: spacing.md,
  },
  errorText: {
    ...typography.caption,
  },
  button: {
    height: 50,
    borderRadius: radius.md,
    alignItems: 'center',
    justifyContent: 'center',
    marginTop: spacing.lg,
  },
  buttonText: {
    ...typography.bodyBold,
    color: '#FFFFFF',
  },
  securityNote: {
    ...typography.caption,
    textAlign: 'center',
    marginTop: spacing.md,
    lineHeight: 18,
  },
});
