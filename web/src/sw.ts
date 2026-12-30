/// <reference lib="webworker" />
import { cleanupOutdatedCaches, createHandlerBoundToURL, precacheAndRoute } from 'workbox-precaching';
import { NavigationRoute, registerRoute } from 'workbox-routing';
import { NetworkOnly, StaleWhileRevalidate } from 'workbox-strategies';

type PrecacheEntry = string | { url: string; revision: string | null };

declare const self: ServiceWorkerGlobalScope & {
  __WB_MANIFEST: PrecacheEntry[];
};

cleanupOutdatedCaches();
precacheAndRoute(self.__WB_MANIFEST);

// Cache downloaded institution icons offline (same-origin only; cleared on logout)
registerRoute(
  ({ url }) => url.origin === self.location.origin && url.pathname.startsWith('/api/v1/icons/'),
  new StaleWhileRevalidate({
    cacheName: 'cashcache-institution-icons'
  })
);

// Never cache authenticated API data calls
registerRoute(
  ({ url }) => url.origin === self.location.origin && url.pathname.startsWith('/api/'),
  new NetworkOnly()
);

// SPA navigation fallback for all non-API routes
registerRoute(
  new NavigationRoute(createHandlerBoundToURL('/index.html'), {
    denylist: [/^\/api\//]
  })
);

// Preserve registerType: 'prompt' Reload toast activation
self.addEventListener('message', (event: ExtendableMessageEvent) => {
  if (event.data && event.data.type === 'SKIP_WAITING') {
    void self.skipWaiting();
  }
});

interface PushPayload {
  title?: string;
  body?: string;
  url?: string;
  tag?: string;
}

// iOS 16.4+ APNs strictly requires showNotification() inside event.waitUntil() on every push event.
self.addEventListener('push', (event: PushEvent) => {
  let payload: PushPayload = {
    title: 'CashCache',
    body: 'Open CashCache to review a new alert.',
    url: '/'
  };

  if (event.data) {
    try {
      const parsed = event.data.json() as PushPayload;
      payload = {
        title: parsed.title || 'CashCache',
        body: parsed.body || 'Open CashCache to review a new alert.',
        url: parsed.url || '/',
        tag: parsed.tag
      };
    } catch {
      const text = event.data.text();
      if (text) {
        payload.body = text;
      }
    }
  }

  const options: NotificationOptions = {
    body: payload.body,
    icon: '/pwa-192x192.png',
    badge: '/pwa-192x192.png',
    tag: payload.tag,
    data: { url: payload.url || '/' }
  };

  event.waitUntil(self.registration.showNotification(payload.title || 'CashCache', options));
});

self.addEventListener('notificationclick', (event: NotificationEvent) => {
  event.notification.close();
  const rawUrl = (event.notification.data?.url as string | undefined) || '/';
  let relativePath = '/';
  try {
    const resolved = new URL(rawUrl, self.location.origin);
    if (resolved.origin === self.location.origin) {
      relativePath = `${resolved.pathname}${resolved.search}${resolved.hash}`;
    }
  } catch {
    relativePath = '/';
  }
  const safeTarget = new URL(relativePath, self.location.origin).href;

  event.waitUntil(
    (async () => {
      const clientsList = await self.clients.matchAll({ type: 'window', includeUncontrolled: true });
      for (const client of clientsList) {
        let sameOrigin = false;
        try {
          sameOrigin = new URL(client.url).origin === self.location.origin;
        } catch {
          sameOrigin = false;
        }
        if (sameOrigin && 'focus' in client) {
          await client.focus();
          client.postMessage({ type: 'NAVIGATE', url: relativePath });
          return;
        }
      }
      if (self.clients.openWindow) {
        await self.clients.openWindow(safeTarget);
      }
    })()
  );
});
