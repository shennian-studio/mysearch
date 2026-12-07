import React, { useState } from 'react'
import { createRoot } from 'react-dom/client'

type Result = { title: string; url: string; display_url: string; snippet: string; engine?: string; position: number }
type Outcome = { results: Result[]; answer?: string; provider?: string; from_cache?: boolean; confidence?: number; confidence_note?: string; error?: string; total?: number }

const api = {
  search: async (q: string, provider: string, fresh: boolean): Promise<Outcome> => {
    const r = await fetch('/api/search', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ query: q, provider, max_results: 10, fresh }) })
    return r.json()
  },
  knowledge: async (q: string) => {
    const r = await fetch('/api/knowledge?q=' + encodeURIComponent(q))
    return r.json()
  },
  status: async () => (await fetch('/api/status')).json(),
}

function App() {
  const [tab, setTab] = useState<'search' | 'knowledge' | 'status'>('search')
  const [query, setQuery] = useState('')
  const [provider, setProvider] = useState('')
  const [fresh, setFresh] = useState(false)
  const [outcome, setOutcome] = useState<Outcome | null>(null)
  const [loading, setLoading] = useState(false)
  const [kq, setKq] = useState('')
  const [kres, setKres] = useState<any>(null)
  const [status, setStatus] = useState<any>(null)

  async function runSearch(e?: React.FormEvent) {
    e?.preventDefault()
    if (!query.trim()) return
    setLoading(true)
    try { setOutcome(await api.search(query, provider, fresh)) }
    catch (e: any) { setOutcome({ results: [], error: e.message }) }
    finally { setLoading(false) }
  }

  async function runKnowledge(e?: React.FormEvent) {
    e?.preventDefault()
    if (!kq.trim()) return
    setKres(await api.knowledge(kq))
  }

  async function loadStatus() { setStatus(await api.status()) }

  return (
    <div style={{ maxWidth: 900, margin: '0 auto', padding: 20, fontFamily: 'system-ui, sans-serif', color: '#e5e7eb', background: '#0b0f19', minHeight: '100vh' }}>
      <header style={{ display: 'flex', alignItems: 'center', gap: 12, marginBottom: 24 }}>
        <span style={{ fontSize: 26 }}>🔎</span>
        <div><h1 style={{ margin: 0, fontSize: 22 }}>mysearch</h1><div style={{ color: '#6b7280', fontSize: 12 }}>带记忆的多 provider 元搜索网关</div></div>
        <nav style={{ marginLeft: 'auto', display: 'flex', gap: 8 }}>
          {(['search', 'knowledge', 'status'] as const).map(t => (
            <button key={t} onClick={() => { setTab(t); if (t === 'status') loadStatus() }}
              style={{ padding: '6px 14px', borderRadius: 8, border: '1px solid #374151', background: tab === t ? '#065f46' : '#1f2937', color: 'white', cursor: 'pointer' }}>
              {t === 'search' ? '搜索' : t === 'knowledge' ? '知识库' : '状态'}
            </button>
          ))}
        </nav>
      </header>

      {tab === 'search' && <>
        <form onSubmit={runSearch} style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
          <input value={query} onChange={e => setQuery(e.target.value)} placeholder="输入搜索词…"
            style={{ flex: 1, minWidth: 240, padding: 12, borderRadius: 8, border: '1px solid #374151', background: '#1f2937', color: 'white', fontSize: 16 }} />
          <input value={provider} onChange={e => setProvider(e.target.value)} placeholder="供应商(留空=全部)"
            style={{ width: 160, padding: 12, borderRadius: 8, border: '1px solid #374151', background: '#1f2937', color: 'white' }} />
          <label style={{ display: 'flex', alignItems: 'center', gap: 4, color: '#9ca3af', fontSize: 13 }}>
            <input type="checkbox" checked={fresh} onChange={e => setFresh(e.target.checked)} />强制最新(跳过记忆)
          </label>
          <button type="submit" disabled={loading} style={{ padding: '12px 20px', borderRadius: 8, border: 0, background: '#059669', color: 'white', cursor: 'pointer' }}>
            {loading ? '搜索中…' : '搜索'}
          </button>
        </form>

        {outcome && <div style={{ marginTop: 20 }}>
          <div style={{ color: '#9ca3af', fontSize: 13, marginBottom: 8 }}>
            {outcome.from_cache ? <span style={{ color: '#34d399' }}>● 来自本地知识库（可信度 {outcome.confidence}%）</span>
              : <span>上游：{outcome.provider || '—'} · 已沉淀入库（可信度 {outcome.confidence}%）· {outcome.results?.length || 0} 条</span>}
          </div>
          {outcome.answer && <div style={{ padding: 12, borderRadius: 8, background: '#064e3b55', marginBottom: 12 }}>{outcome.answer}</div>}
          {outcome.error && <div style={{ color: '#f87171' }}>{outcome.error}</div>}
          {(outcome.results || []).map((r, i) => (
            <div key={i} style={{ padding: 14, borderBottom: '1px solid #1f2937' }}>
              <div style={{ fontSize: 15, color: '#60a5fa' }}><a href={r.url} target="_blank" rel="noreferrer">{r.title || r.url}</a></div>
              <div style={{ color: '#6b7280', fontSize: 12, margin: '4px 0' }}>{r.display_url} {r.engine && `· ${r.engine}`}</div>
              <div style={{ color: '#d1d5db', fontSize: 14 }}>{r.snippet}</div>
            </div>
          ))}
        </div>}
      </>}

      {tab === 'knowledge' && <>
        <form onSubmit={runKnowledge} style={{ display: 'flex', gap: 8 }}>
          <input value={kq} onChange={e => setKq(e.target.value)} placeholder="检索本地知识库…"
            style={{ flex: 1, padding: 12, borderRadius: 8, border: '1px solid #374151', background: '#1f2937', color: 'white' }} />
          <button type="submit" style={{ padding: '12px 20px', borderRadius: 8, border: 0, background: '#059669', color: 'white', cursor: 'pointer' }}>查库</button>
        </form>
        {kres && <div style={{ marginTop: 16 }}>
          <div style={{ color: '#9ca3af', fontSize: 13 }}>库内共 {kres.total} 条 · 命中 {kres.results?.length || 0} 条</div>
          {(kres.results || []).map((h: any) => (
            <div key={h.id} style={{ padding: 12, borderBottom: '1px solid #1f2937', marginTop: 8 }}>
              <div style={{ color: '#34d399' }}>可信度 {h.confidence}% · 命中 {h.hit_count} 次 · {h.provider}</div>
              {(h.results || []).slice(0, 5).map((r: Result, i: number) => (
                <div key={i} style={{ fontSize: 13, color: '#d1d5db', paddingLeft: 12 }}>· {r.title}</div>
              ))}
            </div>
          ))}
        </div>}
      </>}

      {tab === 'status' && status && <pre style={{ background: '#1f2937', padding: 16, borderRadius: 8, overflow: 'auto' }}>{JSON.stringify(status, null, 2)}</pre>}
    </div>
  )
}

createRoot(document.getElementById('root')!).render(<App />)
