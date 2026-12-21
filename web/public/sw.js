// Ducorin service worker: shows push notifications, opens the page they point to, and shows a static
// "can't reach your computer" page when a page load fails. It caches only that page and its icon, never the
// app or any data, so every page load that does connect comes from the Mac and is never an outdated copy.
// Change OFFLINE_CACHE's name whenever offline.html changes, so phones fetch the new page.

const OFFLINE_CACHE = 'ducorin-offline-v1'
const OFFLINE_URL = '/offline.html'
const OFFLINE_FILES = [OFFLINE_URL, '/icon-192.png']
// What a proxy in front of a switched-off or sleeping Mac answers with, instead of a network error.
const UNREACHABLE_STATUSES = [502, 503, 504]

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches
      .open(OFFLINE_CACHE)
      .then((cache) => cache.addAll(OFFLINE_FILES.map((file) => new Request(file, { cache: 'reload' }))))
      .then(() => self.skipWaiting()),
  )
})

self.addEventListener('activate', (event) =>
  event.waitUntil(
    caches
      .keys()
      .then((names) => Promise.all(names.filter((name) => name !== OFFLINE_CACHE).map((name) => caches.delete(name))))
      .then(() => self.clients.claim()),
  ),
)

self.addEventListener('fetch', (event) => {
  if (event.request.mode !== 'navigate') return
  event.respondWith(
    (async () => {
      try {
        const response = await fetch(event.request)
        if (!UNREACHABLE_STATUSES.includes(response.status)) return response
      } catch {}
      return (await caches.match(OFFLINE_URL)) ?? Response.error()
    })(),
  )
})

self.addEventListener('push', (event) => {
  const message = event.data ? event.data.json() : { title: 'Ducorin', body: '', kind: 'test' }
  const needsYou = message.kind === 'attention'
  // Only a plain yes/no request gets buttons; questions and plans open the chat. iPhone shows no buttons.
  const answerable = needsYou && message.answerable === true && typeof message.permissionId === 'string'
  event.waitUntil(
    self.registration.showNotification(message.title || 'Ducorin', {
      body: message.body,
      tag: message.tag,
      // Replacing a notification with the same tag still rings and vibrates again.
      renotify: Boolean(message.tag),
      requireInteraction: needsYou,
      silent: false,
      vibrate: needsYou ? [250, 120, 250, 120, 250] : [180],
      icon: '/icon-192.png',
      badge: '/badge-96.png',
      data: { url: message.url, permissionId: answerable ? message.permissionId : undefined },
      actions: answerable
        ? [
            { action: 'allow', title: 'Allow' },
            { action: 'deny', title: 'Deny' },
          ]
        : [],
    }),
  )
})

// answer sends Allow or Deny with the login cookie, like the page does; false when it did not go through.
async function answer(permissionId, choice) {
  try {
    const response = await fetch(`/api/permissions/${encodeURIComponent(permissionId)}`, {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ choice }),
    })
    return response.ok
  } catch {
    return false
  }
}

self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  const path = typeof event.notification.data?.url === 'string' && event.notification.data.url.startsWith('/') ? event.notification.data.url : '/'
  const permissionId = event.notification.data?.permissionId
  event.waitUntil(
    (async () => {
      // A failed answer (already answered, logged out, Mac offline) opens the chat so nothing is lost.
      if ((event.action === 'allow' || event.action === 'deny') && permissionId && (await answer(permissionId, event.action))) return
      const windows = await self.clients.matchAll({ type: 'window', includeUncontrolled: true })
      const open = windows.find((client) => new URL(client.url).origin === self.location.origin)
      if (open) {
        await open.focus()
        open.postMessage({ type: 'open', path })
        return
      }
      await self.clients.openWindow(path)
    })(),
  )
})
