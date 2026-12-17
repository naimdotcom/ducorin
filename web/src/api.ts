import { useCallback, useEffect, useState } from 'react'

export type ApiState<T> = {
  data: T | undefined
  error: Error | undefined
  loading: boolean
  reload: () => void
}

// apiGet is the one GET primitive; components use it through useApi or useTranscript, never directly.
export async function apiGet<T>(path: string, signal?: AbortSignal): Promise<T> {
  const response = await fetch(path, { signal })
  if (!response.ok) {
    const body = await response.json().catch(() => ({}))
    throw new ApiError(response.status, body.error ?? `${response.status} ${response.statusText}`)
  }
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

// The one way components send changes to the Go side. Throws ApiError with the server's message.
async function send<T>(method: 'POST' | 'PUT' | 'DELETE', path: string, body?: unknown): Promise<T> {
  const response = await fetch(path, {
    method,
    headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  const responseBody = await response.json().catch(() => ({}))
  if (!response.ok) {
    throw new ApiError(response.status, responseBody.error ?? `${response.status} ${response.statusText}`)
  }
  return responseBody as T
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
