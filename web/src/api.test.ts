import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import api from './api'

describe('api', () => {
  const originalFetch = globalThis.fetch
  beforeEach(() => {
    globalThis.fetch = vi.fn().mockResolvedValue({ ok: true, json: async () => ({ ok: true }) })
  })
  afterEach(() => {
    globalThis.fetch = originalFetch
    vi.restoreAllMocks()
  })

  it('moli.control 发 POST 到 /api/moli/control?action=...', async () => {
    await api.moli.control('restart')
    expect(globalThis.fetch).toHaveBeenCalledWith('/api/moli/control?action=restart', { method: 'POST' })
  })

  it('moli.enforce 发 POST 到 /api/moli/enforce', async () => {
    await api.moli.enforce()
    expect(globalThis.fetch).toHaveBeenCalledWith('/api/moli/enforce', { method: 'POST' })
  })

  it('moli.status 发 GET（带可选 bin 参数）', async () => {
    await api.moli.status()
    expect(globalThis.fetch).toHaveBeenCalledWith('/api/moli/status')
    await api.moli.status('/usr/local/bin/moli')
    expect(globalThis.fetch).toHaveBeenCalledWith('/api/moli/status?bin=%2Fusr%2Flocal%2Fbin%2Fmoli')
  })

  it('search 发 POST 到 /api/search', async () => {
    await api.search('hello', 'duckduckgo', true)
    expect(globalThis.fetch).toHaveBeenCalledWith('/api/search', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ query: 'hello', provider: 'duckduckgo', max_results: 10, fresh: true }),
    })
  })
})
