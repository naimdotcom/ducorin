// Tether service worker: shows push notifications and opens the page they point to. It has no fetch
// handler on purpose, so every page load comes from the Mac and is never an outdated cached copy.

self.addEventListener('install', () => self.skipWaiting())
self.addEventListener('activate', (event) => event.waitUntil(self.clients.claim()))

self.addEventListener('push', (event) => {
  const message = event.data ? event.data.json() : { title: 'Tether', body: '', kind: 'test' }
  const needsYou = message.kind === 'attention'
  event.waitUntil(
    self.registration.showNotification(message.title || 'Tether', {
      body: message.body,
      tag: message.tag,
      // Replacing a notification with the same tag still rings and vibrates again.
      renotify: Boolean(message.tag),
      requireInteraction: needsYou,
      silent: false,
      vibrate: needsYou ? [250, 120, 250, 120, 250] : [180],
      icon: '/icon-192.png',
      badge: '/badge-96.png',
      data: { url: message.url },
    }),
  )
})

self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  const path = typeof event.notification.data?.url === 'string' && event.notification.data.url.startsWith('/') ? event.notification.data.url : '/'
  event.waitUntil(
    (async () => {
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
