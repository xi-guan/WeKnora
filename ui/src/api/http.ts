// Every call goes through apiFetch: bearer token, one refresh-and-retry on 401, backend error text in ApiError.
import { t } from '@/i18n'

export class ApiError extends Error {
  constructor(message: string, readonly status: number) {
    super(message)
  }
}

export class AuthError extends ApiError {}

export interface TokenStore {
  get(): { token: string | null; refresh: string | null }
  set(token: string, refresh: string): void
  clear(): void
}

const TOKEN_KEY = 'ui_token'
const REFRESH_KEY = 'ui_refresh_token'

export const localTokenStore: TokenStore = {
  get: () => ({ token: localStorage.getItem(TOKEN_KEY), refresh: localStorage.getItem(REFRESH_KEY) }),
  set(token, refresh) {
    localStorage.setItem(TOKEN_KEY, token)
    localStorage.setItem(REFRESH_KEY, refresh)
  },
  clear() {
    localStorage.removeItem(TOKEN_KEY)
    localStorage.removeItem(REFRESH_KEY)
  },
}

let store: TokenStore = typeof localStorage === 'undefined' ? memoryTokenStore() : localTokenStore
let onLoggedOut: () => void = () => {}

export function memoryTokenStore(): TokenStore {
  let token: string | null = null
  let refresh: string | null = null
  return {
    get: () => ({ token, refresh }),
    set(t, r) {
      token = t
      refresh = r
    },
    clear() {
      token = null
      refresh = null
    },
  }
}

export function configureAuth(opts: { store?: TokenStore; onLoggedOut?: () => void }) {
  if (opts.store) store = opts.store
  if (opts.onLoggedOut) onLoggedOut = opts.onLoggedOut
}

export const tokens = () => store.get()
export const saveTokens = (token: string, refresh: string) => store.set(token, refresh)

export function logout() {
  store.clear()
  onLoggedOut()
}

export async function errorText(res: Response): Promise<string> {
  const text = await res.text().catch(() => '')
  try {
    const body = JSON.parse(text)
    const msg = typeof body.error === 'string' ? body.error : body.error?.message || body.message
    if (msg) return String(msg)
  } catch {
    // not JSON: fall through to the raw text
  }
  return text || `HTTP ${res.status}`
}

let refreshing: Promise<string> | null = null

// refreshToken runs one refresh at a time: the backend rotates the refresh token, so a second concurrent refresh would fail
export function refreshToken(): Promise<string> {
  if (!refreshing) {
    refreshing = (async () => {
      const { refresh } = store.get()
      if (!refresh) throw new AuthError(t('common.signInAgain'), 401)
      const res = await fetch('/api/v1/auth/refresh', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ refreshToken: refresh }),
      })
      if (!res.ok) throw new AuthError(t('common.signInAgain'), res.status)
      const body = await res.json()
      if (!body.access_token || !body.refresh_token) throw new AuthError(t('common.signInAgain'), 401)
      store.set(body.access_token, body.refresh_token)
      return body.access_token as string
    })().finally(() => {
      refreshing = null
    })
  }
  return refreshing
}

export function authHeaders(token: string | null, json: boolean): Record<string, string> {
  const h: Record<string, string> = {}
  if (token) h.Authorization = `Bearer ${token}`
  if (json) h['Content-Type'] = 'application/json'
  return h
}

// authedFetch sends the request with the stored token and, on a 401, refreshes once and sends it again
export async function authedFetch(path: string, init: RequestInit & { json?: unknown } = {}): Promise<Response> {
  const { json, ...rest } = init
  const send = (token: string | null) =>
    fetch(`/api/v1${path}`, {
      ...rest,
      headers: { ...authHeaders(token, json !== undefined), ...(rest.headers as Record<string, string>) },
      body: json !== undefined ? JSON.stringify(json) : rest.body,
    })
  let res = await send(store.get().token)
  if (res.status !== 401) return res
  let token: string
  try {
    token = await refreshToken()
  } catch (err) {
    logout()
    throw err
  }
  res = await send(token)
  if (res.status === 401) {
    logout()
    throw new AuthError(t('common.signInAgain'), 401)
  }
  return res
}

export async function api<T>(path: string, init: RequestInit & { json?: unknown } = {}): Promise<T> {
  const res = await authedFetch(path, init)
  if (!res.ok) throw new ApiError(await errorText(res), res.status)
  return (await res.json()) as T
}
