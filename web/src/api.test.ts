import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import api from './api'
import { getToken, setToken, request, requestJSON, AUTH_REQUIRED_EVENT } from './auth'

// 测试环境是 node（无 DOM）：给 localStorage/window 最小实现
const store = new Map<string, string>()
const localStorageStub = {
  getItem: (k: string) => store.get(k) ?? null,
  setItem: (k: string, v: string) => void store.set(k, v),
  removeItem: (k: string) => void store.delete(k),
  clear: () => store.clear(),
}
;(globalThis as any).localStorage = localStorageStub
const listeners = new Map<string, Set<any>>()
;(globalThis as any).window = {
  dispatchEvent: (e: any) => {
    listeners.get(e.type)?.forEach((fn) => fn(e))
  },
  addEventListener: (t: string, fn: any) => {
    if (!listeners.has(t)) listeners.set(t, new Set())
    listeners.get(t)!.add(fn)
  },
  removeEventListener: (t: string, fn: any) => {
    listeners.get(t)?.delete(fn)
  },
}
;(globalThis as any).CustomEvent = class {
  type: string
  constructor(type: string) { this.type = type }
}

describe('api', () => {
  const originalFetch = globalThis.fetch
  beforeEach(() => {
    globalThis.fetch = vi.fn().mockResolvedValue({ ok: true, status: 200, json: async () => ({ ok: true }) })
    store.clear()
    listeners.clear()
  })
  afterEach(() => {
    globalThis.fetch = originalFetch
    vi.restoreAllMocks()
    store.clear()
  })

  // 取最后一次 fetch 调用的第一个参数（URL）
  const lastURL = () => (globalThis.fetch as any).mock.calls.at(-1)[0]
  // 取最后一次 fetch 调用的第二个参数（init）
  const lastInit = () => (globalThis.fetch as any).mock.calls.at(-1)[1]

  it('moli.control 发 POST 到 /api/moli/control?action=...', async () => {
    await api.moli.control('restart')
    expect(lastURL()).toBe('/api/moli/control?action=restart')
    expect(lastInit().method).toBe('POST')
  })

  it('moli.enforce 发 POST 到 /api/moli/enforce', async () => {
    await api.moli.enforce()
    expect(lastURL()).toBe('/api/moli/enforce')
    expect(lastInit().method).toBe('POST')
  })

  it('moli.status 发 GET（带可选 bin 参数）', async () => {
    await api.moli.status()
    expect(lastURL()).toBe('/api/moli/status')
    await api.moli.status('/usr/local/bin/moli')
    expect(lastURL()).toBe('/api/moli/status?bin=%2Fusr%2Flocal%2Fbin%2Fmoli')
  })

  it('search 发 POST 到 /api/search', async () => {
    await api.search('hello', 'duckduckgo', true)
    expect(lastURL()).toBe('/api/search')
    const init = lastInit()
    expect(init.method).toBe('POST')
    expect(JSON.parse(init.body)).toEqual({
      query: 'hello', provider: 'duckduckgo', max_results: 10, fresh: true,
    })
  })

  it('带令牌时自动附加 Authorization 头', async () => {
    setToken('secret-token')
    await api.status()
    const headers = lastInit().headers as Headers
    expect(headers.get('Authorization')).toBe('Bearer secret-token')
  })

  it('无令牌时不带 Authorization 头', async () => {
    await api.status()
    const headers = lastInit().headers as Headers
    expect(headers.get('Authorization')).toBeNull()
  })

  it('401 触发 auth-required 事件并抛错', async () => {
    const listener = vi.fn()
    window.addEventListener(AUTH_REQUIRED_EVENT, listener)
    globalThis.fetch = vi.fn().mockResolvedValue({
      ok: false, status: 401, json: async () => ({ error: 'missing bearer token' }),
    })
    await expect(request('/api/status')).rejects.toThrow(/401/)
    expect(listener).toHaveBeenCalled()
    window.removeEventListener(AUTH_REQUIRED_EVENT, listener)
  })

  it('requestJSON 解析错误信息', async () => {
    globalThis.fetch = vi.fn().mockResolvedValue({
      ok: false, status: 500, json: async () => ({ error: '内部错误' }),
    })
    await expect(requestJSON('/api/status')).rejects.toThrow('内部错误')
  })

  it('令牌存取往返', () => {
    expect(getToken()).toBe('')
    setToken('abc')
    expect(getToken()).toBe('abc')
    setToken('')
    expect(getToken()).toBe('')
  })
})
