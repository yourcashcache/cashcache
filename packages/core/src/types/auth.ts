export interface User {
  id: string;
  username: string;
  role: string;
  totp_enabled: boolean;
  created_at: string;
}

export interface BackupInfo {
  name: string;
  size_bytes: number;
  created_at: string;
}

export interface BackupsResponse {
  engine: 'sqlite' | 'postgres';
  backups: BackupInfo[];
}

export interface TOTPSetupResponse {
  secret: string;
  otpauth_uri: string;
}

export interface AuthStatus {
  initialized: boolean;
  authenticated: boolean;
  user: User | null;
  trusted_header_mode: boolean;
  passkey_login_available?: boolean;
  lock_prefs?: AppLockPrefs;
  has_passkeys?: boolean;
  locked?: boolean;
}

export interface PasskeyInfo {
  id: string;
  label: string;
  alg: number;
  created_at: string;
  last_used_at?: string;
}

export interface PasskeyPubKeyCredParam {
  type: 'public-key';
  alg: number;
}

export interface PasskeyAuthenticatorSelection {
  authenticatorAttachment?: 'platform' | 'cross-platform';
  residentKey?: 'discouraged' | 'preferred' | 'required';
  requireResidentKey?: boolean;
  userVerification?: 'discouraged' | 'preferred' | 'required';
}

export type PasskeyAttestation = 'direct' | 'enterprise' | 'indirect' | 'none';
export type PasskeyUserVerification = 'discouraged' | 'preferred' | 'required';

export interface AppLockPrefs {
  enabled: boolean;
  timeout_minutes: number;
  require_on_launch: boolean;
  privacy_blur_on_background: boolean;
}

export interface PasskeyStatusResponse {
  passkeys: PasskeyInfo[];
  lock_prefs: AppLockPrefs;
  default_lock_prefs?: AppLockPrefs;
  lock_prefs_scope?: 'device' | 'default';
  has_passkeys: boolean;
}

export type DevicePlatform = 'ios' | 'android' | 'other';

export interface DeviceTokenInfo {
  id: string;
  device_name: string;
  platform: DevicePlatform;
  last_used_at?: string | null;
  expires_at: string;
  created_at: string;
  current?: boolean;
}

export interface DeviceLoginRequest {
  username: string;
  password: string;
  totp_code?: string;
  device_name: string;
  platform: DevicePlatform;
}

export interface DeviceLoginResponse {
  token: string;
  device: DeviceTokenInfo;
  user: User;
}

export interface ServerMeta {
  app: string;
  api_version: string;
  min_mobile_version: string;
  features: string[];
}
