import { useCallback, useEffect, useState } from 'react'

export type ApiState<T> = {
  data: T | undefined
  error: Error | undefined
  loading: boolean
  reload: () => void
}

// apiGet is the one GET primitive; components use it through useApi or useTranscript, never directly.
export async function apiGet<T>(path: string, signal?: AbortSignal): Promise<T> {
  const response = await reach(path, { signal })
  if (!response.ok) throw await failure(response)
  return (await response.json()) as T
}

type ApiResult<T> = { path: string; requestKey: string; data?: T; error?: Error }

// The one way components fetch from the Go side. Pass null to skip fetching.
// While reloading the same path, the previous data stays visible so live updates don't flicker.
export function useApi<T>(path: string | null): ApiState<T> {
  const [reloadCount, setReloadCount] = useState(0)
  const [result, setResult] = useState<ApiResult<T>>()
  const requestKey = path === null ? null : `${path}#${reloadCount}`

  useEffect(() => {
    if (path === null || requestKey === null) return
    const controller = new AbortController()
    apiGet<T>(path, controller.signal)
      .then((data) => {
        if (controller.signal.aborted) return
        setResult({ path, requestKey, data })
      })
      .catch((caught: unknown) => {
        if (controller.signal.aborted) return
        setResult({ path, requestKey, error: caught instanceof Error ? caught : new Error(String(caught)) })
      })
    return () => controller.abort()
  }, [path, requestKey])

  const reload = useCallback(() => setReloadCount((count) => count + 1), [])
  const isCurrent = result?.requestKey === requestKey
  return {
    data: result?.path === path ? result.data : undefined,
    error: isCurrent ? result?.error : undefined,
    loading: requestKey !== null && !isCurrent,
    reload,
  }
}

export class ApiError extends Error {
  readonly status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

// Status 0 means the request never reached the computer running Ducorin.
const unreachableMessage = "Can't reach your computer. Check that it's awake and Tailscale is connected."

async function reach(path: string, init: RequestInit): Promise<Response> {
  try {
    return await fetch(path, init)
  } catch (caught) {
    if (caught instanceof DOMException && caught.name === 'AbortError') throw caught
    throw new ApiError(0, unreachableMessage)
  }
}

// failure reads the server's own sentence (JSON {error} or plain text) and words the rest for people.
async function failure(response: Response): Promise<ApiError> {
  const text = (await response.text().catch(() => '')).trim()
  let message = ''
  try {
    const parsed: unknown = JSON.parse(text)
    if (parsed && typeof parsed === 'object' && 'error' in parsed && typeof parsed.error === 'string') message = parsed.error
  } catch {
    if (text && text.length <= 300 && !text.startsWith('<')) message = text
  }
  return new ApiError(response.status, message || fallbackMessage(response.status))
}

function fallbackMessage(status: number): string {
  if (status === 401) return 'Please sign in again.'
  if (status === 403) return "You don't have access to this."
  if (status === 404) return 'This no longer exists. It may have been deleted or renamed.'
  if (status === 413) return 'That is too large to send.'
  if (status === 429) return 'Too many tries. Wait a moment and try again.'
  if (status >= 500) return 'Something went wrong on your computer. Try again, and open Diagnostics if it keeps happening.'
  return "Ducorin couldn't do that. Reload the page and try again."
}

// The one way components send changes to the Go side. Throws ApiError with the server's message.
async function send<T>(method: 'POST' | 'PUT' | 'DELETE', path: string, body?: unknown): Promise<T> {
  const response = await reach(path, {
    method,
    headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  if (!response.ok) throw await failure(response)
  return (await response.json().catch(() => ({}))) as T
}

export function apiPost<T = unknown>(path: string, body: unknown): Promise<T> {
  return send<T>('POST', path, body)
}

export function apiPut<T = unknown>(path: string, body: unknown): Promise<T> {
  return send<T>('PUT', path, body)
}

export function apiDelete<T = unknown>(path: string): Promise<T> {
  return send<T>('DELETE', path)
}

export function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error)
}
