import {
  createApiClient,
  type ApiClient,
  type ServerMeta,
} from '@cashcache/core';

let activeServerURL = '';
let activeToken: string | null = null;
let onUnauthorizedCb: (() => void) | undefined;
let onLockedCb: (() => void) | undefined;

function buildClient(baseURL: string): ApiClient {
  return createApiClient({
    baseURL,
    getAuthToken: () => activeToken,
    onUnauthorized: () => onUnauthorizedCb?.(),
    onLocked: () => onLockedCb?.(),
  });
}

let apiClient: ApiClient = buildClient('');

export function configureApiClient(opts: {
  serverURL: string;
  token: string | null;
  onUnauthorized?: () => void;
  onLocked?: () => void;
}): ApiClient {
  const normalized = normalizeServerURL(opts.serverURL);
  const baseChanged = normalized !== activeServerURL;
  activeServerURL = normalized;
  activeToken = opts.token;
  onUnauthorizedCb = opts.onUnauthorized;
  onLockedCb = opts.onLocked;
  if (baseChanged) {
    apiClient = buildClient(normalized);
  }
  return apiClient;
}

export function setApiToken(token: string | null): void {
  activeToken = token;
  if (!token) {
    apiClient.invalidateApiCache();
  }
}

export function getApiClient(): ApiClient {
  return apiClient;
}

export function getActiveServerURL(): string {
  return activeServerURL;
}

export function isLocalHostname(hostname: string): boolean {
  const h = hostname.toLowerCase().replace(/^\[|\]$/g, '');
  if (h === 'localhost' || h === '127.0.0.1' || h === '::1' || h.endsWith('.local')) {
    return true;
  }
  if (/^10\.\d{1,3}\.\d{1,3}\.\d{1,3}$/.test(h)) return true;
  if (/^192\.168\.\d{1,3}\.\d{1,3}$/.test(h)) return true;
  const m172 = /^172\.(\d{1,3})\.\d{1,3}\.\d{1,3}$/.exec(h);
  if (m172) {
    const second = Number(m172[1]);
    if (second >= 16 && second <= 31) return true;
  }
  return false;
}

export function normalizeServerURL(raw: string): string {
  const trimmed = raw.trim().replace(/\/+$/, '');
  if (!trimmed) return '';
  if (/^https?:\/\//i.test(trimmed)) {
    return trimmed.replace(/\/api\/v1$/i, '').replace(/\/+$/, '');
  }
  return `https://${trimmed}`.replace(/\/api\/v1$/i, '').replace(/\/+$/, '');
}

export function validateServerURL(
  raw: string
): { ok: true; url: string } | { ok: false; error: string } {
  const candidate = normalizeServerURL(raw);
  if (!candidate) {
    return { ok: false, error: 'Enter your CashCache server URL.' };
  }
  let parsed: URL;
  try {
    parsed = new URL(candidate);
  } catch {
    return { ok: false, error: 'Enter a valid URL (e.g. https://cashcache.example.com).' };
  }
  if (parsed.protocol !== 'https:' && parsed.protocol !== 'http:') {
    return { ok: false, error: 'Only HTTPS (or HTTP for local dev) URLs are supported.' };
  }
  if (parsed.protocol === 'http:' && !isLocalHostname(parsed.hostname)) {
    return {
      ok: false,
      error: 'HTTPS is required for non-local servers to protect your credentials.',
    };
  }
  const cleanOrigin = `${parsed.protocol}//${parsed.host}${parsed.pathname.replace(/\/+$/, '')}`;
  return { ok: true, url: cleanOrigin };
}

export async function probeServerMeta(rawURL: string): Promise<{ url: string; meta: ServerMeta }> {
  const check = validateServerURL(rawURL);
  if (!check.ok) {
    throw new Error(check.error);
  }
  const probe = createApiClient({ baseURL: check.url });
  const meta = await probe.getMeta();
  if (!meta || meta.app !== 'cashcache') {
    throw new Error('This URL did not respond like a CashCache server.');
  }
  return { url: check.url, meta };
}
