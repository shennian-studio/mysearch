import React, { useState, useEffect, useCallback } from 'react'
import { createRoot } from 'react-dom/client'
import {
  Search, Database, Activity, Settings, Menu, X, Loader2, ExternalLink,
  Zap, Layers, Server, Clock, CheckCircle, AlertCircle, ChevronRight,
  Search as SearchIcon, Filter, RotateCcw, BarChart3, Info,
} from 'lucide-react'
import './index.css'

// ---------- 类型 ----------
type Result = {
  title: string; url: string; display_url: string; snippet: string
  engine?: string; position: number; published_at?: string | null
  score?: number; source_type?: string
}
type Outcome = {
  results: Result[]; answer?: string; provider?: string
  from_cache?: boolean; confidence?: number; error?: string
  total_results?: number | null; via?: string
}
type Status = {
  templates?: number; instances?: number; memory_count?: number
  health?: Record<string, { fails: number; success: number; failure: number; rate: number; cooldown: boolean; cooldown_left_ms: number }>
}

// ---------- API ----------
const api = {
  search: async (q: string, provider: string, fresh: boolean): Promise<Outcome> => {
    const r = await fetch('/api/search', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ query: q, provider, max_results: 10, fresh }),
    })
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
    return r.json()
  },
  knowledge: async (q: string) => (await fetch('/api/knowledge?q=' + encodeURIComponent(q))).json(),
  status: async (): Promise<Status> => (await fetch('/api/status')).json(),
  config: async () => (await fetch('/api/config')).json(),
}

// ---------- 工具组件 ----------
function Card({ children, className = '' }: { children: React.ReactNode; className?: string }) {
  return <div className={`rounded-2xl border border-white/5 bg-[#121826]/80 backdrop-blur shadow-xl ${className}`}>{children}</div>
}

function StatCard({ icon: Icon, label, value, sub, tone }: {
  icon: React.ElementType; label: string; value: string | number; sub?: string; tone: string
}) {
  return (
    <Card className="p-5">
      <div className="flex items-start justify-between">
        <div>
          <div className="text-xs font-medium uppercase tracking-wider text-gray-500">{label}</div>
          <div className="mt-2 text-3xl font-semibold tracking-tight text-white">{value}</div>
          {sub && <div className="mt-1 text-xs text-gray-500">{sub}</div>}
        </div>
        <div className={`rounded-xl p-2.5 ${tone}`}><Icon className="h-5 w-5" /></div>
      </div>
    </Card>
  )
}

function Badge({ children, tone = 'gray' }: { children: React.ReactNode; tone?: string }) {
  const tones: Record<string, string> = {
    gray: 'bg-white/5 text-gray-400 border-white/10',
    green: 'bg-emerald-500/10 text-emerald-400 border-emerald-500/20',
    blue: 'bg-blue-500/10 text-blue-400 border-blue-500/20',
    amber: 'bg-amber-500/10 text-amber-400 border-amber-500/20',
    red: 'bg-red-500/10 text-red-400 border-red-500/20',
  }
  return <span className={`inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] font-medium ${tones[tone]}`}>{children}</span>
}

// ---------- 侧边栏 ----------
type Tab = 'search' | 'knowledge' | 'status' | 'config'
const NAV: { id: Tab; label: string; icon: React.ElementType; desc: string }[] = [
  { id: 'search', label: '搜索', icon: SearchIcon, desc: '记忆优先的元搜索' },
  { id: 'knowledge', label: '知识库', icon: Database, desc: '检索已沉淀的记忆' },
  { id: 'status', label: '运行状态', icon: Activity, desc: '供应商与实例健康' },
  { id: 'config', label: '供应商', icon: Layers, desc: '模板 / 实例 / 代理池' },
]

function Sidebar({ tab, setTab, open, setOpen, stats }: {
  tab: Tab; setTab: (t: Tab) => void; open: boolean; setOpen: (v: boolean) => void
  stats: Status
}) {
  return (
    <>
      {open && <div className="fixed inset-0 z-20 bg-black/60 lg:hidden" onClick={() => setOpen(false)} />}
      <aside className={`fixed inset-y-0 left-0 z-30 flex w-64 flex-col border-r border-white/5 bg-[#0d1320] transition-transform lg:translate-x-0 ${open ? 'translate-x-0' : '-translate-x-full'}`}>
        <div className="flex h-16 items-center gap-3 border-b border-white/5 px-5">
          <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-gradient-to-br from-emerald-400 to-cyan-500 shadow-lg shadow-emerald-500/20">
            <Search className="h-5 w-5 text-[#07110d]" />
          </div>
          <div>
            <div className="text-base font-semibold text-white">mysearch</div>
            <div className="text-[10px] uppercase tracking-widest text-gray-600">meta search</div>
          </div>
          <button className="ml-auto text-gray-500 lg:hidden" onClick={() => setOpen(false)}><X className="h-5 w-5" /></button>
        </div>
        <nav className="flex-1 space-y-1 p-3">
          {NAV.map(n => (
            <button key={n.id} onClick={() => { setTab(n.id); setOpen(false) }}
              className={`group flex w-full items-center gap-3 rounded-xl px-3 py-2.5 text-left transition ${
                tab === n.id ? 'bg-emerald-500/10 text-emerald-300' : 'text-gray-400 hover:bg-white/5 hover:text-gray-200'
              }`}>
              <n.icon className="h-[18px] w-[18px]" />
              <div className="min-w-0">
                <div className="text-sm font-medium">{n.label}</div>
                <div className="truncate text-[10px] text-gray-600">{n.desc}</div>
              </div>
              {tab === n.id && <ChevronRight className="ml-auto h-4 w-4" />}
            </button>
          ))}
        </nav>
        <div className="border-t border-white/5 p-4">
          <div className="flex items-center justify-between text-xs text-gray-500">
            <span>已入库记忆</span>
            <span className="font-mono text-emerald-400">{stats.memory_count ?? 0}</span>
          </div>
          <div className="mt-2 h-1.5 overflow-hidden rounded-full bg-white/5">
            <div className="h-full rounded-full bg-gradient-to-r from-emerald-400 to-cyan-400"
              style={{ width: `${Math.min(100, (stats.memory_count ?? 0) * 2)}%` }} />
          </div>
          <div className="mt-3 text-[10px] text-gray-700">只积累不消亡 · 时间戳制</div>
        </div>
      </aside>
    </>
  )
}

function Header({ tab, onMenu, onRefresh, refreshing }: {
  tab: Tab; onMenu: () => void; onRefresh: () => void; refreshing: boolean
}) {
  const cur = NAV.find(n => n.id === tab)!
  return (
    <header className="sticky top-0 z-10 flex h-16 items-center gap-3 border-b border-white/5 bg-[#0a0e17]/90 px-4 backdrop-blur lg:px-8">
      <button className="text-gray-400 lg:hidden" onClick={onMenu}><Menu className="h-6 w-6" /></button>
      <div>
        <h1 className="text-lg font-semibold text-white">{cur.label}</h1>
        <p className="text-xs text-gray-600">{cur.desc}</p>
      </div>
      <div className="ml-auto flex items-center gap-2">
        <Badge tone="green"><span className="h-1.5 w-1.5 rounded-full bg-emerald-400" />在线</Badge>
        <button onClick={onRefresh} className="inline-flex items-center gap-1.5 rounded-lg border border-white/10 bg-white/5 px-3 py-1.5 text-xs text-gray-300 hover:bg-white/10">
          <RotateCcw className={`h-3.5 w-3.5 ${refreshing ? 'animate-spin' : ''}`} />刷新
        </button>
      </div>
    </header>
  )
}

// ---------- 搜索页 ----------
function SearchPage({ onSearched }: { onSearched: () => void }) {
  const [query, setQuery] = useState('')
  const [provider, setProvider] = useState('')
  const [fresh, setFresh] = useState(false)
  const [providers, setProviders] = useState<string[]>([])
  const [outcome, setOutcome] = useState<Outcome | null>(null)
  const [loading, setLoading] = useState(false)
  const [elapsed, setElapsed] = useState(0)

  useEffect(() => { api.config().then((c: any) => setProviders(Object.keys(c.templates ?? {}))).catch(() => {}) }, [])

  const run = async (e?: React.FormEvent) => {
    e?.preventDefault()
    if (!query.trim() || loading) return
    setLoading(true); setOutcome(null)
    const t0 = Date.now()
    try {
      const r = await api.search(query, provider, fresh)
      setOutcome(r); setElapsed(Date.now() - t0)
      onSearched()
    } catch (err: any) {
      setOutcome({ results: [], error: err.message })
    } finally { setLoading(false) }
  }

  return (
    <div className="mx-auto max-w-5xl space-y-6">
      <Card className="p-6">
        <form onSubmit={run}>
          <div className="flex flex-col gap-3 sm:flex-row">
            <div className="relative flex-1">
              <Search className="absolute left-4 top-1/2 h-5 w-5 -translate-y-1/2 text-gray-500" />
              <input value={query} onChange={e => setQuery(e.target.value)}
                placeholder="搜索任何问题…（先查本地记忆，未命中再走上游）"
                className="w-full rounded-xl border border-white/10 bg-[#0b101b] py-3.5 pl-12 pr-4 text-sm text-white placeholder-gray-600 outline-none transition focus:border-emerald-500/50 focus:ring-2 focus:ring-emerald-500/10" />
            </div>
            <button type="submit" disabled={loading || !query.trim()}
              className="inline-flex items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-emerald-500 to-emerald-600 px-7 py-3.5 text-sm font-semibold text-white shadow-lg shadow-emerald-500/20 transition hover:brightness-110 disabled:opacity-40">
              {loading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Search className="h-4 w-4" />}
              {loading ? '搜索中' : '搜索'}
            </button>
          </div>
          <div className="mt-4 flex flex-wrap items-center gap-3">
            <div className="flex items-center gap-2 text-xs text-gray-500"><Filter className="h-3.5 w-3.5" />供应商</div>
            <select value={provider} onChange={e => setProvider(e.target.value)}
              className="rounded-lg border border-white/10 bg-[#0b101b] px-3 py-1.5 text-xs text-gray-300 outline-none">
              <option value="">全部（智能选路）</option>
              {providers.map(p => <option key={p} value={p}>{p}</option>)}
            </select>
            <label className="ml-auto flex cursor-pointer items-center gap-2 text-xs text-gray-400">
              <input type="checkbox" checked={fresh} onChange={e => setFresh(e.target.checked)} className="accent-emerald-500" />
              <Zap className="h-3.5 w-3.5 text-amber-400" />强制最新（跳过记忆）
            </label>
          </div>
        </form>
      </Card>

      {outcome && <div className="space-y-4">
        <div className="flex flex-wrap items-center gap-2 px-1">
          {outcome.from_cache ? (
            <Badge tone="green"><Database className="h-3 w-3" />本地知识库命中 · 可信度 {outcome.confidence}%</Badge>
          ) : (
            <Badge tone="blue"><Zap className="h-3 w-3" />上游实时 · {outcome.provider ?? '多源聚合'}</Badge>
          )}
          <Badge>{outcome.results?.length ?? 0} 条结果</Badge>
          <Badge><Clock className="h-3 w-3" />{(elapsed / 1000).toFixed(1)}s</Badge>
          {outcome.via && <Badge><Server className="h-3 w-3" />出口 {String(outcome.via).slice(0, 24)}</Badge>}
        </div>

        {outcome.error && <Card className="border-red-500/20 bg-red-500/5 p-4 text-sm text-red-400">{outcome.error}</Card>}
        {outcome.answer && <Card className="border-emerald-500/20 bg-emerald-500/5 p-5">
          <div className="mb-2 flex items-center gap-2 text-xs font-semibold text-emerald-400"><CheckCircle className="h-4 w-4" />直接回答</div>
          <p className="text-sm leading-relaxed text-gray-200">{outcome.answer}</p>
        </Card>}

        <div className="space-y-3">
          {(outcome.results ?? []).map((r, i) => (
            <Card key={i} className="group p-5 transition hover:border-emerald-500/20 hover:bg-[#161f30]">
              <div className="flex items-start gap-4">
                <span className="mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-lg bg-white/5 text-[11px] font-mono text-gray-500">{r.position}</span>
                <div className="min-w-0 flex-1">
                  <a href={r.url} target="_blank" rel="noreferrer" className="group/link inline-flex items-start gap-1.5 text-[15px] font-medium text-blue-300 hover:text-blue-200 hover:underline">
                    {r.title || r.url}<ExternalLink className="mt-1 h-3 w-3 shrink-0 opacity-0 transition group-hover/link:opacity-100" />
                  </a>
                  <div className="mt-1 flex flex-wrap items-center gap-2 text-[11px] text-gray-600">
                    <span className="font-mono">{r.display_url}</span>
                    {r.engine && <Badge>{r.engine}</Badge>}
                    {r.published_at && <Badge>{r.published_at}</Badge>}
                    {r.score != null && <Badge>score {r.score.toFixed(2)}</Badge>}
                  </div>
                  {r.snippet && <p className="mt-2 text-sm leading-relaxed text-gray-400">{r.snippet}</p>}
                </div>
              </div>
            </Card>
          ))}
        </div>
      </div>}

      {!outcome && <Card className="p-12 text-center">
        <div className="mx-auto flex h-14 w-14 items-center justify-center rounded-2xl bg-emerald-500/10"><SearchIcon className="h-7 w-7 text-emerald-400" /></div>
        <p className="mt-4 text-sm text-gray-400">输入搜索词开始 · 同样的查询会优先命中本地记忆</p>
        <p className="mt-1 text-xs text-gray-600">勾选"强制最新"可绕过记忆直接请上游</p>
      </Card>}
    </div>
  )
}

// ---------- 知识库页 ----------
function KnowledgePage() {
  const [q, setQ] = useState('')
  const [res, setRes] = useState<any>(null)
  const [loading, setLoading] = useState(false)
  const [stats, setStats] = useState<Status>({})

  useEffect(() => { api.status().then(setStats).catch(() => {}) }, [])

  const run = async (e?: React.FormEvent) => {
    e?.preventDefault(); setLoading(true)
    try { setRes(await api.knowledge(q)) } catch { setRes({ results: [] }) }
    finally { setLoading(false) }
  }

  return (
    <div className="mx-auto max-w-5xl space-y-6">
      <div className="grid gap-4 sm:grid-cols-3">
        <StatCard icon={Database} label="已入库记忆" value={stats.memory_count ?? 0} sub="只积累不消亡" tone="bg-emerald-500/10 text-emerald-400" />
        <StatCard icon={Layers} label="供应商" value={stats.templates ?? 0} sub="已启用模板" tone="bg-blue-500/10 text-blue-400" />
        <StatCard icon={Server} label="实例" value={stats.instances ?? 0} sub="可用出口" tone="bg-violet-500/10 text-violet-400" />
      </div>

      <Card className="p-6">
        <form onSubmit={run} className="flex flex-col gap-3 sm:flex-row">
          <div className="relative flex-1">
            <Search className="absolute left-4 top-1/2 h-5 w-5 -translate-y-1/2 text-gray-500" />
            <input value={q} onChange={e => setQ(e.target.value)} placeholder="倒排检索本地知识库（中文单字切分）…"
              className="w-full rounded-xl border border-white/10 bg-[#0b101b] py-3.5 pl-12 pr-4 text-sm text-white placeholder-gray-600 outline-none focus:border-emerald-500/50" />
          </div>
          <button type="submit" disabled={loading}
            className="inline-flex items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-emerald-500 to-emerald-600 px-7 py-3.5 text-sm font-semibold text-white shadow-lg shadow-emerald-500/20 disabled:opacity-40">
            {loading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Search className="h-4 w-4" />}查库
          </button>
        </form>
      </Card>

      {res && <div className="space-y-3">
        <div className="flex items-center gap-2 px-1 text-xs text-gray-500">
          <BarChart3 className="h-3.5 w-3.5" />库内共 <span className="font-mono text-emerald-400">{res.total ?? 0}</span> 条 · 命中 {res.results?.length ?? 0} 条
        </div>
        {(res.results ?? []).map((h: any) => (
          <Card key={h.id} className="p-5">
            <div className="flex flex-wrap items-center gap-2">
              <Badge tone="green"><CheckCircle className="h-3 w-3" />可信度 {h.confidence}</Badge>
              <Badge>命中 {h.hit_count} 次</Badge>
              {h.provider && <Badge tone="blue">{h.provider}</Badge>}
            </div>
            <div className="mt-3 space-y-1.5">
              {(h.results ?? []).slice(0, 6).map((r: Result, i: number) => (
                <div key={i} className="flex items-start gap-2 text-sm text-gray-400">
                  <span className="text-emerald-500/60">·</span>
                  <a href={r.url} target="_blank" rel="noreferrer" className="truncate hover:text-blue-300 hover:underline">{r.title || r.url}</a>
                </div>
              ))}
            </div>
          </Card>
        ))}
        {!res.results?.length && <Card className="p-10 text-center text-sm text-gray-600">没有命中，换个词试试</Card>}
      </div>}
      {!res && <Card className="p-12 text-center">
        <div className="mx-auto flex h-14 w-14 items-center justify-center rounded-2xl bg-blue-500/10"><Database className="h-7 w-7 text-blue-400" /></div>
        <p className="mt-4 text-sm text-gray-400">知识库只进不退 · 每次搜索的结果都会沉淀到这里</p>
      </Card>}
    </div>
  )
}

// ---------- 状态页 ----------
function StatusPage({ stats, onRefresh }: { stats: Status; onRefresh: () => void }) {
  useEffect(() => { const t = setInterval(onRefresh, 15000); return () => clearInterval(t) }, [onRefresh])
  const health = stats.health ?? {}
  const cooling = Object.values(health).filter((h: any) => h.cooldown).length
  return (
    <div className="mx-auto max-w-5xl space-y-6">
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard icon={Layers} label="供应商模板" value={stats.templates ?? 0} tone="bg-blue-500/10 text-blue-400" />
        <StatCard icon={Server} label="实例出口" value={stats.instances ?? 0} tone="bg-violet-500/10 text-violet-400" />
        <StatCard icon={Database} label="记忆条数" value={stats.memory_count ?? 0} tone="bg-emerald-500/10 text-emerald-400" />
        <StatCard icon={AlertCircle} label="冷却中" value={cooling} tone={cooling ? 'bg-amber-500/10 text-amber-400' : 'bg-white/5 text-gray-500'} />
      </div>
      <Card className="overflow-hidden">
        <div className="flex items-center gap-2 border-b border-white/5 px-5 py-4 text-sm font-semibold text-gray-300">
          <Activity className="h-4 w-4 text-emerald-400" />实例健康明细
        </div>
        {Object.keys(health).length === 0 ? (
          <div className="px-5 py-10 text-center text-sm text-gray-600">暂无异常 · 所有实例健康</div>
        ) : (
          <div className="divide-y divide-white/5">
            {Object.entries(health).map(([id, h]: [string, any]) => (
              <div key={id} className="flex flex-wrap items-center gap-3 px-5 py-3">
                <span className="font-mono text-sm text-gray-300">{id}</span>
                <div className="ml-auto flex flex-wrap items-center gap-2">
                  <Badge tone={h.rate >= 90 ? 'green' : h.rate >= 60 ? 'amber' : 'red'}>健康 {h.rate}%</Badge>
                  <Badge>成功 {h.success} / 失败 {h.failure}</Badge>
                  {h.cooldown
                    ? <Badge tone="amber">冷却 {Math.ceil(h.cooldown_left_ms / 1000)}s</Badge>
                    : <Badge tone="green">就绪</Badge>}
                </div>
              </div>
            ))}
          </div>
        )}
      </Card>
      <Card className="p-5 text-xs leading-relaxed text-gray-600">
        <div className="mb-2 flex items-center gap-2 text-gray-400"><Info className="h-3.5 w-3.5" />说明</div>
        每 15 秒自动刷新。冷却由网关在连续失败后自动触发，成功后恢复。搜索时优先选健康实例，故障实例会被暂时移出轮换。
      </Card>
    </div>
  )
}

// ---------- 供应商页 ----------
function ConfigPage() {
  const [cfg, setCfg] = useState<any>(null)
  useEffect(() => { api.config().then(setCfg).catch(() => {}) }, [])
  const templates = cfg?.templates ?? {}
  const instances: any[] = cfg?.instances ?? []
  const pools = cfg?.proxyPools ?? {}
  return (
    <div className="mx-auto max-w-5xl space-y-6">
      <div className="grid gap-4 sm:grid-cols-3">
        <StatCard icon={Layers} label="模板" value={Object.keys(templates).length} tone="bg-blue-500/10 text-blue-400" />
        <StatCard icon={Server} label="实例" value={instances.length} tone="bg-violet-500/10 text-violet-400" />
        <StatCard icon={Filter} label="代理池" value={Object.keys(pools).length} tone="bg-amber-500/10 text-amber-400" />
      </div>
      <Card className="overflow-hidden">
        <div className="border-b border-white/5 px-5 py-4 text-sm font-semibold text-gray-300">搜索供应商（provider = 模板）</div>
        <div className="grid gap-px bg-white/5 sm:grid-cols-2">
          {Object.entries(templates).map(([name, t]: [string, any]) => (
            <div key={name} className="bg-[#121826] p-4">
              <div className="flex items-center gap-2">
                <span className="font-mono text-sm font-medium text-white">{name}</span>
                {t.noAuth ? <Badge tone="green">免 key</Badge> : <Badge tone="amber">需 key</Badge>}
              </div>
              <div className="mt-1 text-xs text-gray-500">{t.label || t.type} · {t.upstream || '内置'}</div>
              <div className="mt-2 flex flex-wrap items-center gap-2 text-[11px] text-gray-600">
                {t.cooldownMs
                  ? <Badge tone="amber">冷却 {t.cooldownMs >= 3600000 ? `${t.cooldownMs / 3600000}h` : `${t.cooldownMs / 1000}s`}</Badge>
                  : <Badge>默认冷却 30s</Badge>}
                <span className="text-gray-600">{t.help || ''}</span>
              </div>
            </div>
          ))}
        </div>
      </Card>
    </div>
  )
}

// ---------- 主应用 ----------
function App() {
  const [tab, setTab] = useState<Tab>('search')
  const [menuOpen, setMenuOpen] = useState(false)
  const [stats, setStats] = useState<Status>({})
  const [refreshing, setRefreshing] = useState(false)

  const refresh = useCallback(async () => {
    setRefreshing(true)
    try { setStats(await api.status()) } catch {}
    finally { setRefreshing(false) }
  }, [])
  useEffect(() => { refresh() }, [refresh])

  return (
    <div className="min-h-screen bg-[#0a0e17] text-gray-200">
      <Sidebar tab={tab} setTab={setTab} open={menuOpen} setOpen={setMenuOpen} stats={stats} />
      <div className="lg:pl-64">
        <Header tab={tab} onMenu={() => setMenuOpen(true)} onRefresh={refresh} refreshing={refreshing} />
        <main className="p-4 lg:p-8">
          {tab === 'search' && <SearchPage onSearched={refresh} />}
          {tab === 'knowledge' && <KnowledgePage />}
          {tab === 'status' && <StatusPage stats={stats} onRefresh={refresh} />}
          {tab === 'config' && <ConfigPage />}
        </main>
      </div>
    </div>
  )
}

createRoot(document.getElementById('root')!).render(<App />)
