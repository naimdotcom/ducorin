import { apiPost } from './api'

// Browsers allow notifications only on HTTPS pages (and on localhost); the phone gets HTTPS from Tailscale.
export type PushSupport = 'ready' | 'insecure' | 'unsupported'

export function pushSupport(): PushSupport {
  if (!window.isSecureContext) return 'insecure'
  if (!('serviceWorker' in navigator) || !('PushManager' in window) || !('Notification' in window)) return 'unsupported'
  return 'ready'
}

// The service worker only shows notifications and opens the right page; it caches nothing, so the app
// can never be served stale.
export function registerServiceWorker() {
  if (pushSupport() !== 'ready') return
  navigator.serviceWorker.register('/sw.js').catch((error: unknown) => console.warn('service worker:', error))
}

export async function currentSubscription(): Promise<PushSubscription | null> {
  if (pushSupport() !== 'ready') return null
  const registration = await navigator.serviceWorker.getRegistration()
  return registration ? registration.pushManager.getSubscription() : null
}

type SubscribeResult = { ok?: boolean; expired?: boolean }

export async function turnOnPush(publicKey: string): Promise<void> {
  const permission = await Notification.requestPermission()
  if (permission === 'denied') {
    throw new Error('Notifications are blocked for this site. Allow them in the browser’s site settings, then try again.')
  }
  if (permission !== 'granted') throw new Error('Notifications were not allowed.')
  const registration = await navigator.serviceWorker.ready
  const key = base64UrlToBytes(publicKey)
  let subscription = await registration.pushManager.getSubscription()
  // A subscription made for an older key (Ducorin's database was reset) can't receive anything.
  if (subscription && !sameBytes(subscription.options.applicationServerKey, key)) {
    await subscription.unsubscribe()
    subscription = null
  }
  subscription ??= await registration.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key })
  const result = await apiPost<SubscribeResult>('/api/push/subscribe', subscription.toJSON())
  if (!result.expired) return
  await subscription.unsubscribe()
  subscription = await registration.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key })
  const retry = await apiPost<SubscribeResult>('/api/push/subscribe', subscription.toJSON())
  if (retry.expired) throw new Error('Notifications stopped working on this device. Turn them off and on again in Settings → Notifications.')
}

export async function turnOffPush(): Promise<void> {
  const subscription = await currentSubscription()
  if (!subscription) return
  await apiPost('/api/push/unsubscribe', { endpoint: subscription.endpoint })
  await subscription.unsubscribe()
}

// Sent again at every start, so the subscription follows this device's current login (after signing in
// again, the old login is gone and with it the old binding).
export async function refreshPushSubscription(): Promise<void> {
  const subscription = await currentSubscription()
  if (!subscription || Notification.permission !== 'granted') return
  const result = await apiPost<SubscribeResult>('/api/push/subscribe', subscription.toJSON())
  if (!result.expired) return
  const key = subscription.options.applicationServerKey
  await subscription.unsubscribe()
  if (!key) return
  const registration = await navigator.serviceWorker.ready
  const fresh = await registration.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key })
  await apiPost<SubscribeResult>('/api/push/subscribe', fresh.toJSON())
}

export async function pruneExpiredSubscription(): Promise<boolean> {
  const subscription = await currentSubscription()
  if (!subscription) return false
  const result = await apiPost<SubscribeResult>('/api/push/subscribe', subscription.toJSON())
  if (!result.expired) return false
  await subscription.unsubscribe()
  return true
}

function base64UrlToBytes(text: string): Uint8Array<ArrayBuffer> {
  const base64 = (text + '='.repeat((4 - (text.length % 4)) % 4)).replace(/-/g, '+').replace(/_/g, '/')
  const binary = atob(base64)
  const bytes = new Uint8Array(binary.length)
  for (let index = 0; index < binary.length; index++) bytes[index] = binary.charCodeAt(index)
  return bytes
}

function sameBytes(buffer: ArrayBuffer | null, bytes: Uint8Array): boolean {
  if (!buffer || buffer.byteLength !== bytes.length) return false
  const view = new Uint8Array(buffer)
  return view.every((value, index) => value === bytes[index])
}
