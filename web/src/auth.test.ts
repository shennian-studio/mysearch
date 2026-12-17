import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import {
  getToken, setToken, notifyAuthRequired, notifyAuthChanged,
  request, requestJSON, requestJSONSafe,
  AUTH_REQUIRED_EVENT, AUTH_CHANGED_EVENT,
} from './auth'

// 测试环境是 node（无 DOM）：给 localStorage/window 最小实现
const store = new Map<string, string>()
const listeners = new Map<string, Set<(e: any) => void>>()
;(globalThis as any).localStorage = {
  getItem: (k: string) => store.get(k) ?? null,
  setItem: (k: string, v: string) => void store.set(k, v),
  removeItem: (k: string) => void store.delete(k),
  clear: () => store.clear(),
}
;(globalThis as any).window = {
  dispatchEvent: (e: any) => listeners.get(e.type)?.forEach((fn) => fn(e)),
  addEventListener: (t: string, fn: any) => {
    if (!listeners.has(t)) listeners.set(t, new Set())
    listeners.get(t)!.add(fn)
  },
  removeEventListener: (t: string, fn: any) => listeners.get(t)?.delete(fn),
}
;(globalThis as any).CustomEvent = class {
  type: string
  constructor(type: string) { this.type = type }
}

describe('auth', () => {
  const originalFetch = globalThis.fetch
  beforeEach(() => {
    store.clear()
    listeners.clear()
    globalThis.fetch = vi.fn().mockResolvedValue({
      ok: true, status: 200, json: async () => ({ ok: true }),
    })
  })
  afterEach(() => {
    globalThis.fetch = originalFetch
    vi.restoreAllMocks()
  })

  const lastInit = () => (globalThis.fetch as any).mock.calls.at(-1)[1]
  const lastURL = () => (globalThis.fetch as any).mock.calls.at(-1)[0]

  it('令牌存取往返', () => {
    expect(getToken()).toBe('')
    setToken('abc')
    expect(getToken()).toBe('abc')
    setToken('')
    expect(getToken()).toBe('')
  })

  it('localStorage 不可用时静默降级', () => {
    const orig = (globalThis as any).localStorage
    ;(globalThis as any).localStorage = {
      getItem: () => { throw new Error('denied') },
      setItem: () => { throw new Error('denied') },
      removeItem: () => { throw new Error('denied') },
      clear: () => {},
    }
    expect(() => setToken('x')).not.toThrow()
    expect(getToken()).toBe('')
    ;(globalThis as any).localStorage = orig
  })

  it('request 带令牌时设置 Authorization', async () => {
    setToken('secret')
    await request('/api/status')
    const headers = lastInit().headers as Headers
    expect(headers.get('Authorization')).toBe('Bearer secret')
    expect(lastURL()).toBe('/api/status')
  })

  it('request 无令牌时不带 Authorization', async () => {
    await request('/api/status')
    const headers = lastInit().headers as Headers
    expect(headers.get('Authorization')).toBeNull()
  })

  it('request 保留调用方传入的 headers', async () => {
    await request('/api/x', { headers: { 'Content-Type': 'application/json' } })
    const headers = lastInit().headers as Headers
    expect(headers.get('Content-Type')).toBe('application/json')
  })

  it('401 触发 auth-required 事件并抛出带 status 的错误', async () => {
    const spy = vi.fn()
    window.addEventListener(AUTH_REQUIRED_EVENT, spy)
    globalThis.fetch = vi.fn().mockResolvedValue({
      ok: false, status: 401, json: async () => ({ error: 'missing bearer token' }),
    })
    await expect(request('/api/status')).rejects.toThrow(/401/)
    expect(spy).toHaveBeenCalled()
    window.removeEventListener(AUTH_REQUIRED_EVENT, spy)
  })

  it('requestJSON 解析 JSON 结果', async () => {
    globalThis.fetch = vi.fn().mockResolvedValue({
      ok: true, status: 200, json: async () => ({ value: 42 }),
    })
    const r = await requestJSON<{ value: number }>('/api/x')
    expect(r.value).toBe(42)
  })

  it('requestJSON 失败时抛服务端 error 消息', async () => {
    globalThis.fetch = vi.fn().mockResolvedValue({
      ok: false, status: 500, json: async () => ({ error: '内部错误' }),
    })
    await expect(requestJSON('/api/x')).rejects.toThrow('内部错误')
  })

  it('requestJSON 失败且响应非 JSON 时用状态码兜底', async () => {
    globalThis.fetch = vi.fn().mockResolvedValue({
      ok: false, status: 502, json: async () => { throw new Error('not json') },
    })
    await expect(requestJSON('/api/x')).rejects.toThrow('HTTP 502')
  })

  it('requestJSONSafe 失败返回 null 而不抛', async () => {
    globalThis.fetch = vi.fn().mockResolvedValue({
      ok: false, status: 500, json: async () => ({ error: 'boom' }),
    })
    await expect(requestJSONSafe('/api/x')).resolves.toBeNull()
  })

  it('notifyAuthChanged 触发事件', () => {
    const spy = vi.fn()
    window.addEventListener(AUTH_CHANGED_EVENT, spy)
    notifyAuthChanged()
    expect(spy).toHaveBeenCalled()
    window.removeEventListener(AUTH_CHANGED_EVENT, spy)
  })

  it('notifyAuthRequired 触发事件', () => {
    const spy = vi.fn()
    window.addEventListener(AUTH_REQUIRED_EVENT, spy)
    notifyAuthRequired()
    expect(spy).toHaveBeenCalled()
    window.removeEventListener(AUTH_REQUIRED_EVENT, spy)
  })
})
