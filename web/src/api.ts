/**
 * API 客户端：所有对后端 HTTP 接口的 fetch 封装。
 * 从 main.tsx 中拆分，保持与原 api 对象一致的调用签名。
 */

type Outcome = {
  results?: any[]
  answer?: string
  provider?: string
  from_cache?: boolean
  from_lib?: boolean
  confidence?: number
  error?: string
  via?: string
}

import type { ProcessInfo } from './types'
import { request } from './auth'

const api = {
  search: async (q: string, provider: string, fresh: boolean, max = 10): Promise<Outcome> => {
    const r = await request('/api/search', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ query: q, provider, max_results: max, fresh }),
    })
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
    return r.json()
  },
  knowledge: async (q: string) => (await request('/api/knowledge?q=' + encodeURIComponent(q))).json(),
  // 按需抓正文（moli 渲染 + 提取主文本），只返回不存储
  webfetch: async (url: string, waitMs = 0): Promise<any> => {
    const r = await request('/api/webfetch', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ url, wait_ms: waitMs }),
    })
    return r.json()
  },
  status: async (): Promise<any> => (await request('/api/status')).json(),
  config: {
    get: async (): Promise<any> => (await request('/api/config')).json(),
    save: async (v: any): Promise<{ ok: boolean }> => {
      const r = await request('/api/config', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(v),
      })
      if (!r.ok) throw new Error(`HTTP ${r.status}`)
      return r.json()
    },
  },
  overview: async (): Promise<any> => (await request('/api/monitor/overview')).json(),
  blocks: async (): Promise<{ blocks: any[] }> => (await request('/api/monitor/blocks')).json(),
  providers: async (): Promise<any[]> => (await request('/api/monitor/providers')).json(),
  memory: async (): Promise<{ current: any; history: any[] }> =>
    (await request('/api/monitor/memory')).json(),
  memoryProcesses: async (): Promise<{ processes: ProcessInfo[] }> =>
    (await request('/api/memory/processes')).json(),
  libStats: async (): Promise<{ hits: number; misses: number; total: number; hit_rate: number }> =>
    (await request('/api/monitor/lib')).json(),
  libSearch: async (q: string): Promise<any> => {
    const r = await request('/api/lib?q=' + encodeURIComponent(q))
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
    return r.json()
  },
  libDelete: async (contentHash: string): Promise<any> => {
    const r = await request('/api/lib?content_hash=' + encodeURIComponent(contentHash), { method: 'DELETE' })
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
    return r.json()
  },
  libImport: async (body: any): Promise<{ ok: boolean; imported: number }> => {
    const r = await request('/api/lib/import', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    })
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
    return r.json()
  },
  libDedup: async (dryRun = false): Promise<{ ok: boolean; deleted: number; matched?: number; dry_run?: boolean }> => {
    const r = await request('/api/lib/dedup' + (dryRun ? '?dry_run=1' : ''), { method: 'POST' })
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
    return r.json()
  },
  libPurge: async (filter: any, dryRun = false): Promise<{
    ok: boolean; dry_run: boolean; matched: number; deleted: number; kept: number; sample?: string[]; filter?: string
  }> => {
    const r = await request('/api/lib/purge' + (dryRun ? '?dry_run=1' : ''), {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(filter),
    })
    if (!r.ok) {
      const e = await r.json().catch(() => ({}))
      throw new Error(e.error || `HTTP ${r.status}`)
    }
    return r.json()
  },
  libVacuum: async (): Promise<{ ok: boolean; size_before: number; size_after: number; freed: number }> => {
    const r = await request('/api/lib/vacuum', { method: 'POST' })
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
    return r.json()
  },
  libResync: async (): Promise<{ ok: boolean }> => {
    const r = await request('/api/lib/resync', { method: 'POST' })
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
    return r.json()
  },
  // 规则引擎：规则全部由使用者自己写，引擎不预置任何一条
  libRules: async (): Promise<{ ok: boolean; rules: any[]; count: number }> => {
    const r = await request('/api/lib/rules')
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
    return r.json()
  },
  libSaveRule: async (body: { name: string; filter: any; enabled?: boolean; note?: string }): Promise<any> => {
    const r = await request('/api/lib/rules', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    })
    if (!r.ok) {
      const e = await r.json().catch(() => ({}))
      throw new Error(e.error || `HTTP ${r.status}`)
    }
    return r.json()
  },
  libDeleteRule: async (name: string): Promise<any> => {
    const r = await request('/api/lib/rules?name=' + encodeURIComponent(name), { method: 'DELETE' })
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
    return r.json()
  },
  libToggleRule: async (name: string, enabled: boolean): Promise<any> => {
    const r = await request(
      `/api/lib/rules?name=${encodeURIComponent(name)}&enabled=${enabled ? 1 : 0}`,
      { method: 'PATCH' },
    )
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
    return r.json()
  },
  libPreviewRules: async (onlyEnabled = true): Promise<{ ok: boolean; previews: any[]; count: number }> => {
    const r = await request('/api/lib/rules/preview', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ only_enabled: onlyEnabled }),
    })
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
    return r.json()
  },
  libApplyRule: async (name: string, dryRun = false): Promise<any> => {
    const r = await request(
      `/api/lib/rules/apply?name=${encodeURIComponent(name)}` + (dryRun ? '&dry_run=1' : ''),
      { method: 'POST' },
    )
    if (!r.ok) {
      const e = await r.json().catch(() => ({}))
      throw new Error(e.error || `HTTP ${r.status}`)
    }
    return r.json()
  },
  // 数据观察：只陈述分布与形状，不做判定
  libFacets: async (params: { limit?: number; provider?: string } = {}): Promise<{ ok: boolean; facets: any[] }> => {
    const qs = new URLSearchParams()
    if (params.limit) qs.set('limit', String(params.limit))
    if (params.provider) qs.set('provider', params.provider)
    const r = await request('/api/lib/facets' + (qs.toString() ? '?' + qs : ''))
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
    return r.json()
  },
  libShape: async (): Promise<{ ok: boolean; shape: any }> => {
    const r = await request('/api/lib/shape')
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
    return r.json()
  },
  libIndexStats: async (): Promise<any> => {
    const r = await request('/api/lib/index-stats')
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
    return r.json()
  },
  libIndexDict: async (field: string): Promise<any> => {
    const r = await request('/api/lib/index-dict?field=' + encodeURIComponent(field))
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
    return r.json()
  },
  libIndexDoc: async (id: string): Promise<any> => {
    const r = await request('/api/lib/index-doc?id=' + encodeURIComponent(id))
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
    return r.json()
  },
  libJournalMode: {
    get: async (): Promise<{ mode: string }> => {
      const r = await request('/api/lib/journal-mode')
      if (!r.ok) throw new Error(`HTTP ${r.status}`)
      return r.json()
    },
    set: async (mode: string): Promise<{ mode: string }> => {
      const r = await request('/api/lib/journal-mode', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ mode }),
      })
      if (!r.ok) throw new Error(`HTTP ${r.status}`)
      return r.json()
    },
  },
  import: async (items: any[]): Promise<{ imported: number }> => {
    const r = await request('/api/lib/import-items', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ items }),
    })
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
    return r.json()
  },
  proxy: {
    preview: async (body: any): Promise<any> => {
      const r = await request('/api/proxy/mihomo/preview', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      })
      return r.json()
    },
    import: async (body: any): Promise<any> => {
      const r = await request('/api/proxy/mihomo/import', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      })
      return r.json()
    },
    test: async (proxyUrl: string, timeoutMs = 8000): Promise<any> => {
      const r = await request('/api/proxy/test', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ proxyUrl, timeoutMs }),
      })
      return r.json()
    },
  },
  logs: {
    get: async (file = 'search', lines = 200): Promise<any> =>
      (await request(`/api/logs?file=${file}&lines=${lines}`)).json(),
    post: async (body: any): Promise<any> => {
      const r = await request('/api/logs', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      })
      return r.json()
    },
  },
  moli: {
    status: async (bin?: string): Promise<any> =>
      (await request(`/api/moli/status${bin ? `?bin=${encodeURIComponent(bin)}` : ''}`)).json(),
    control: async (action: 'start' | 'stop' | 'restart'): Promise<any> =>
      (await request(`/api/moli/control?action=${action}`, { method: 'POST' })).json(),
    enforce: async (): Promise<any> =>
      (await request('/api/moli/enforce', { method: 'POST' })).json(),
  },
  searxng: {
    instances: async (): Promise<any> => (await request('/api/searxng/instances')).json(),
    test: async (url: string, mode: string, query?: string): Promise<any> => {
      const r = await request('/api/searxng/test', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ url, mode, query: query || 'test' }),
      })
      return r.json()
    },
  },
  service: {
    status: async (): Promise<any> => (await request('/api/service/status')).json(),
    reload: async (): Promise<any> => (await request('/api/service/reload', { method: 'POST' })).json(),
    restart: async (): Promise<any> => (await request('/api/service/restart', { method: 'POST' })).json(),
  },
  settings: {
    get: async (): Promise<any> => (await request('/api/settings')).json(),
    save: async (v: any): Promise<{ ok: boolean }> => {
      const r = await request('/api/settings', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(v),
      })
      if (!r.ok) throw new Error(`HTTP ${r.status}`)
      return r.json()
    },
  },
}

export default api
export type { Outcome }
