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
import { ArrowRight, Server, ShieldCheck } from 'lucide-react-native';
import { useAuth } from '@/context/AuthContext';
import { radius, spacing, typography } from '@/theme';

export default function ConnectServerScreen() {
  const { serverURL, connectServer, colors } = useAuth();
  const router = useRouter();
  const [urlInput, setUrlInput] = useState(serverURL ?? '');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleConnect = async () => {
    setBusy(true);
    setError(null);
    try {
      await connectServer(urlInput);
      router.replace('/(auth)/login');
    } catch (e) {
      setError(
        e instanceof Error
          ? e.message
          : 'Could not reach CashCache server. Verify the URL and try again.'
      );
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
          <View
            style={[
              styles.logoWrap,
              { backgroundColor: colors.primaryMuted, borderColor: colors.primary },
            ]}
          >
            <ShieldCheck size={34} color={colors.primaryBright} />
          </View>

          <Text style={[styles.title, { color: colors.text }]}>Connect to CashCache</Text>
          <Text style={[styles.subtitle, { color: colors.textMuted }]}>
            Enter the URL of your self-hosted CashCache instance. We verify the server
            via <Text style={{ color: colors.text }}>/api/v1/meta</Text> before signing in.
          </Text>

          <View
            style={[
              styles.card,
              { backgroundColor: colors.surface, borderColor: colors.border },
            ]}
          >
            <Text style={[styles.label, { color: colors.textMuted }]}>Server URL</Text>
            <View
              style={[
                styles.inputWrap,
                { backgroundColor: colors.inputBg, borderColor: colors.border },
              ]}
            >
              <Server size={18} color={colors.textSubtle} />
              <TextInput
                style={[styles.input, { color: colors.text }]}
                placeholder="https://cashcache.example.com"
                placeholderTextColor={colors.textSubtle}
                autoCapitalize="none"
                autoCorrect={false}
                keyboardType="url"
                keyboardAppearance={colors.mode}
                returnKeyType="go"
                value={urlInput}
                onChangeText={setUrlInput}
                onSubmitEditing={() => void handleConnect()}
              />
            </View>

            <Text style={[styles.hint, { color: colors.textSubtle }]}>
              HTTPS is enforced on public hosts. Local HTTP (e.g. http://192.168.1.10:8080)
              is allowed for development.
            </Text>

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
                  opacity: pressed || busy || !urlInput.trim() ? 0.7 : 1,
                },
              ]}
              disabled={busy || !urlInput.trim()}
              onPress={() => void handleConnect()}
            >
              {busy ? (
                <ActivityIndicator color="#FFFFFF" />
              ) : (
                <>
                  <Text style={styles.buttonText}>Verify & Continue</Text>
                  <ArrowRight size={18} color="#FFFFFF" />
                </>
              )}
            </Pressable>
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
  logoWrap: {
    width: 68,
    height: 68,
    borderRadius: 20,
    borderWidth: 1,
    alignItems: 'center',
    justifyContent: 'center',
    marginBottom: spacing.lg,
  },
  title: {
    ...typography.title,
    marginBottom: spacing.sm,
  },
  subtitle: {
    ...typography.body,
    lineHeight: 22,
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
  hint: {
    ...typography.caption,
    marginTop: spacing.sm,
    lineHeight: 18,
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
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: spacing.sm,
    marginTop: spacing.lg,
  },
  buttonText: {
    ...typography.bodyBold,
    color: '#FFFFFF',
  },
});
