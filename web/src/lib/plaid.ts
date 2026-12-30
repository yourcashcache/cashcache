const PLAID_SCRIPT_SRC = 'https://cdn.plaid.com/link/v2/stable/link-initialize.js';
const PLAID_LINK_TOKEN_KEY = 'plaid_link_token';
const PLAID_UPDATE_CONN_KEY = 'plaid_update_conn_id';

export function setPlaidSession(token: string, connID: string): void {
  try {
    sessionStorage.setItem(PLAID_LINK_TOKEN_KEY, token);
    sessionStorage.setItem(PLAID_UPDATE_CONN_KEY, connID);
  } catch {
    // ignore storage errors
  }
}

export function getPlaidSession(): { token: string | null; connID: string } {
  try {
    return {
      token: sessionStorage.getItem(PLAID_LINK_TOKEN_KEY),
      connID: sessionStorage.getItem(PLAID_UPDATE_CONN_KEY) || ''
    };
  } catch {
    return { token: null, connID: '' };
  }
}

export function clearPlaidSession(): void {
  try {
    sessionStorage.removeItem(PLAID_LINK_TOKEN_KEY);
    sessionStorage.removeItem(PLAID_UPDATE_CONN_KEY);
  } catch {
    // ignore storage errors
  }
}

interface PlaidMetadata {
  institution?: { name?: string };
}

interface PlaidHandler {
  open: () => void;
  exit?: () => void;
  destroy?: () => void;
}

interface PlaidGlobal {
  create: (config: {
    token: string;
    receivedRedirectUri?: string;
    onSuccess: (publicToken: string, metadata: PlaidMetadata) => void;
    onExit: (err: { display_message?: string; error_message?: string } | null) => void;
  }) => PlaidHandler;
}

declare global {
  interface Window {
    Plaid?: PlaidGlobal;
  }
}

let scriptPromise: Promise<void> | null = null;

function loadPlaidScript(): Promise<void> {
  if (window.Plaid) return Promise.resolve();
  if (scriptPromise) return scriptPromise;

  scriptPromise = new Promise((resolve, reject) => {
    const script = document.createElement('script');
    script.src = PLAID_SCRIPT_SRC;
    script.async = true;
    script.referrerPolicy = 'no-referrer';
    script.onload = () => resolve();
    script.onerror = () => {
      scriptPromise = null;
      reject(new Error('Failed to load Plaid Link SDK'));
    };
    document.head.appendChild(script);
  });
  return scriptPromise;
}

export async function openPlaidLink(opts: {
  token: string;
  receivedRedirectUri?: string;
  onSuccess: (publicToken: string, institutionName: string) => void | Promise<void>;
  onExit?: (errMessage?: string) => void;
}): Promise<void> {
  await loadPlaidScript();
  if (!window.Plaid) {
    throw new Error('Plaid Link SDK unavailable');
  }
  const handler = window.Plaid.create({
    token: opts.token,
    receivedRedirectUri: opts.receivedRedirectUri,
    onSuccess: (publicToken, metadata) => {
      void opts.onSuccess(publicToken, metadata?.institution?.name ?? '');
    },
    onExit: (err) => {
      opts.onExit?.(err?.display_message || err?.error_message || undefined);
    }
  });
  handler.open();
}

export function isIOSStandalonePWA(): boolean {
  const ua = navigator.userAgent || '';
  const isIOS = /iPad|iPhone|iPod/.test(ua);
  const isStandalone =
    window.matchMedia('(display-mode: standalone)').matches ||
    (navigator as Navigator & { standalone?: boolean }).standalone === true;
  return isIOS && isStandalone;
}
