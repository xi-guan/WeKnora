import { test, beforeEach } from 'node:test'
import assert from 'node:assert/strict'
import { api, configureAuth, memoryTokenStore, ApiError, AuthError, type TokenStore } from './http'

let store: TokenStore
let loggedOut = 0
let calls: { url: string; auth?: string; body?: string }[] = []

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })

function serve(handler: (url: string, auth: string | undefined, body: string | undefined) => Response | Promise<Response>) {
  globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input)
    const auth = (init?.headers as Record<string, string> | undefined)?.Authorization
    const body = init?.body as string | undefined
    calls.push({ url, auth, body })
    return handler(url, auth, body)
  }) as typeof fetch
}

beforeEach(() => {
  store = memoryTokenStore()
  store.set('old', 'r1')
  loggedOut = 0
  calls = []
  configureAuth({ store, onLoggedOut: () => loggedOut++ })
})

test('a 401 refreshes once, stores the rotated tokens and repeats the call', async () => {
  serve((url, auth) => {
    if (url.endsWith('/auth/refresh')) return json(200, { access_token: 'new', refresh_token: 'r2' })
    return auth === 'Bearer new' ? json(200, { data: 1 }) : json(401, { error: 'expired' })
  })
  assert.deepEqual(await api('/agents'), { data: 1 })
  assert.deepEqual(store.get(), { token: 'new', refresh: 'r2' })
  assert.equal(calls.filter((c) => c.url.endsWith('/auth/refresh')).length, 1)
  assert.equal(JSON.parse(calls[1]!.body!).refreshToken, 'r1')
})

test('two calls failing at once share one refresh', async () => {
  serve(async (url, auth) => {
    if (url.endsWith('/auth/refresh')) {
      await new Promise((r) => setTimeout(r, 5))
      return json(200, { access_token: 'new', refresh_token: 'r2' })
    }
    return auth === 'Bearer new' ? json(200, { ok: url }) : json(401, {})
  })
  await Promise.all([api('/a'), api('/b')])
  assert.equal(calls.filter((c) => c.url.endsWith('/auth/refresh')).length, 1)
})

test('a failed refresh logs out and throws AuthError', async () => {
  serve((url) => (url.endsWith('/auth/refresh') ? json(401, {}) : json(401, {})))
  await assert.rejects(api('/agents'), AuthError)
  assert.equal(loggedOut, 1)
  assert.deepEqual(store.get(), { token: null, refresh: null })
})

test('backend error text reaches ApiError in both error shapes', async () => {
  serve((url) =>
    url.endsWith('/a') ? json(400, { success: false, error: { code: 1, message: 'bad agent' } }) : json(404, { error: 'no session' }),
  )
  await assert.rejects(api('/a'), (e: ApiError) => e.message === 'bad agent' && e.status === 400)
  await assert.rejects(api('/b'), (e: ApiError) => e.message === 'no session' && e.status === 404)
})
