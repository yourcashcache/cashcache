import { api } from './api';
import type { PasskeyInfo, User } from './types';

export function isWebAuthnSupported(): boolean {
  return (
    typeof window !== 'undefined' &&
    typeof window.PublicKeyCredential !== 'undefined' &&
    typeof navigator !== 'undefined' &&
    !!navigator.credentials
  );
}

export function inferBiometricDeviceLabel(): string {
  const ua = typeof navigator !== 'undefined' ? navigator.userAgent || '' : '';
  if (/iPhone/i.test(ua)) return 'iPhone Face ID';
  if (/iPad/i.test(ua)) return 'iPad Face ID / Touch ID';
  if (/Android/i.test(ua)) return 'Android Biometrics';
  if (/Macintosh|Mac OS X/i.test(ua)) return 'Mac Touch ID';
  if (/Windows/i.test(ua)) return 'Windows Hello';
  return 'This Device';
}

export function base64urlToArrayBuffer(b64url: string): ArrayBuffer {
  const pad = '='.repeat((4 - (b64url.length % 4)) % 4);
  const b64 = (b64url + pad).replace(/-/g, '+').replace(/_/g, '/');
  const raw = window.atob(b64);
  const bytes = new Uint8Array(raw.length);
  for (let i = 0; i < raw.length; i++) {
    bytes[i] = raw.charCodeAt(i);
  }
  return bytes.buffer;
}

export function bufferToBase64url(buf: ArrayBuffer | null): string {
  if (!buf) return '';
  const bytes = new Uint8Array(buf);
  let binary = '';
  for (let i = 0; i < bytes.byteLength; i++) {
    binary += String.fromCharCode(bytes[i]);
  }
  return window.btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

function formatWebAuthnError(err: unknown, action: 'register' | 'verify'): Error {
  if (err instanceof DOMException) {
    if (err.name === 'NotAllowedError') {
      return new Error(
        action === 'register'
          ? 'Passkey setup was cancelled or timed out.'
          : 'Biometric verification was cancelled or timed out.'
      );
    }
    if (err.name === 'InvalidStateError') {
      return new Error('This device already has a passkey registered for this account.');
    }
    if (err.name === 'SecurityError') {
      return new Error('Passkeys require HTTPS on this domain.');
    }
    if (err.name === 'NotSupportedError') {
      return new Error('This device or browser does not support platform passkeys.');
    }
  }
  return err instanceof Error ? err : new Error('Passkey operation failed.');
}

export async function registerPasskey(label: string): Promise<PasskeyInfo> {
  if (!isWebAuthnSupported()) {
    throw new Error('Passkeys are not supported in this browser.');
  }
  const opts = await api.passkeyRegisterBegin();
  let credential: Credential | null;
  try {
    credential = await navigator.credentials.create({
      publicKey: {
        challenge: base64urlToArrayBuffer(opts.challenge),
        rp: opts.rp,
        user: {
          id: base64urlToArrayBuffer(opts.user.id),
          name: opts.user.name,
          displayName: opts.user.displayName
        },
        pubKeyCredParams: opts.pubKeyCredParams,
        timeout: opts.timeout,
        attestation: opts.attestation,
        authenticatorSelection: opts.authenticatorSelection,
        excludeCredentials: (opts.excludeCredentials ?? []).map((c) => ({
          type: 'public-key' as const,
          id: base64urlToArrayBuffer(c.id)
        }))
      }
    });
  } catch (err) {
    throw formatWebAuthnError(err, 'register');
  }
  if (!(credential instanceof PublicKeyCredential)) {
    throw new Error('No passkey credential returned.');
  }
  const response = credential.response as AuthenticatorAttestationResponse;
  return api.passkeyRegisterFinish({
    label: label.trim() || inferBiometricDeviceLabel(),
    id: credential.id,
    rawId: bufferToBase64url(credential.rawId),
    response: {
      clientDataJSON: bufferToBase64url(response.clientDataJSON),
      attestationObject: bufferToBase64url(response.attestationObject)
    }
  });
}

export async function unlockWithPasskey(): Promise<void> {
  if (!isWebAuthnSupported()) {
    throw new Error('Passkeys are not supported in this browser.');
  }
  const opts = await api.passkeyUnlockBegin();
  let credential: Credential | null;
  try {
    credential = await navigator.credentials.get({
      publicKey: {
        challenge: base64urlToArrayBuffer(opts.challenge),
        rpId: opts.rpId,
        timeout: opts.timeout,
        userVerification: opts.userVerification,
        allowCredentials: (opts.allowCredentials ?? []).map((c) => ({
          type: 'public-key' as const,
          id: base64urlToArrayBuffer(c.id)
        }))
      }
    });
  } catch (err) {
    throw formatWebAuthnError(err, 'verify');
  }
  if (!(credential instanceof PublicKeyCredential)) {
    throw new Error('No passkey assertion returned.');
  }
  const response = credential.response as AuthenticatorAssertionResponse;
  await api.passkeyUnlockFinish({
    id: credential.id,
    rawId: bufferToBase64url(credential.rawId),
    response: {
      clientDataJSON: bufferToBase64url(response.clientDataJSON),
      authenticatorData: bufferToBase64url(response.authenticatorData),
      signature: bufferToBase64url(response.signature)
    }
  });
}

export async function loginWithPasskey(username?: string): Promise<User> {
  if (!isWebAuthnSupported()) {
    throw new Error('Passkeys are not supported in this browser.');
  }
  const opts = await api.passkeyLoginBegin(username);
  let credential: Credential | null;
  try {
    credential = await navigator.credentials.get({
      publicKey: {
        challenge: base64urlToArrayBuffer(opts.challenge),
        rpId: opts.rpId,
        timeout: opts.timeout,
        userVerification: opts.userVerification,
        allowCredentials: (opts.allowCredentials ?? []).map((c) => ({
          type: 'public-key' as const,
          id: base64urlToArrayBuffer(c.id)
        }))
      }
    });
  } catch (err) {
    throw formatWebAuthnError(err, 'verify');
  }
  if (!(credential instanceof PublicKeyCredential)) {
    throw new Error('No passkey assertion returned.');
  }
  const response = credential.response as AuthenticatorAssertionResponse;
  return api.passkeyLoginFinish({
    id: credential.id,
    rawId: bufferToBase64url(credential.rawId),
    response: {
      clientDataJSON: bufferToBase64url(response.clientDataJSON),
      authenticatorData: bufferToBase64url(response.authenticatorData),
      signature: bufferToBase64url(response.signature),
      userHandle: response.userHandle ? bufferToBase64url(response.userHandle) : ''
    }
  });
}
