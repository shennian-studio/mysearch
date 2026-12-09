import React, { useState, useEffect, useCallback } from 'react'
import { createRoot } from 'react-dom/client'
import { useTranslation } from 'react-i18next'
import {
  Search, Database, Activity, Settings, Menu, X, Loader2, ExternalLink,
  Zap, Layers, Server, Clock, CheckCircle, AlertCircle, ChevronRight,
  Filter, RotateCcw, BarChart3, Info, Sun, Moon, Monitor as MonitorIcon,
  TrendingUp, Cpu, HardDrive, Globe, Upload, Paperclip,
} from 'lucide-react'
import { ThemeProvider, useTheme } from './contexts/ThemeContext'
import './i18n'
import './index.css'

// ---------- 类型 ----------
type Result = { title: string; url: string; display_url: string; snippet: string; engine?: string; position: number; published_at?: string | null; score?: number }
type Outcome = { results: Result[]; answer?: string; provider?: string; from_cache?: boolean; confidence?: number; error?: string; via?: string }
type Status = { templates?: number; instances?: number; memory_count?: number; health?: Record<string, { fails: number; success: number; failure: number; rate: number; cooldown: boolean; cooldown_left_ms: number }> }
type Overview = { total_requests: number; success_count: number; error_count: number; success_rate: number }
type Block = { state: string; success: number; failure: number; start: number }
type ProviderStat = { name: string; status: string; total_requests: number; error_rate: number; errors: number }
type MemInfo = { alloc_mb: number; total_alloc: number; sys_mb: number; rss_mb: number; hwm_mb: number; num_gc: number; goroutines: number }
type MemSample = { at: number; rss_mb: number }
type Settings = { bind: string; port: number; token: string; default: string; strategy: string; cooldownMs: number; memory: { dbPath: string; confidenceMin: number; maxResults: number; scoreThreshold: number } }

// ---------- API ----------
const api = {
  search: async (q: string, provider: string, fresh: boolean): Promise<Outcome> => {
    const r = await fetch('/api/search', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ query: q, provider, max_results: 10, fresh }) })
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
    return r.json()
  },
  knowledge: async (q: string) => (await fetch('/api/knowledge?q=' + encodeURIComponent(q))).json(),
  status: async (): Promise<Status> => (await fetch('/api/status')).json(),
  config: async () => (await fetch('/api/config')).json(),
  overview: async (): Promise<Overview> => (await fetch('/api/monitor/overview')).json(),
  blocks: async (): Promise<{ blocks: Block[] }> => (await fetch('/api/monitor/blocks')).json(),
  providers: async (): Promise<ProviderStat[]> => (await fetch('/api/monitor/providers')).json(),
  memory: async (): Promise<{ current: MemInfo; history: MemSample[] }> => (await fetch('/api/monitor/memory')).json(),
  import: async (items: any[]): Promise<{ imported: number }> => {
    const r = await fetch('/api/memory/import', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ items }) })
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
    return r.json()
  },
  settings: {
    get: async (): Promise<any> => (await fetch('/api/settings')).json(),
    save: async (v: any): Promise<{ ok: boolean }> => {
      const r = await fetch('/api/settings', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(v) })
      if (!r.ok) throw new Error(`HTTP ${r.status}`)
      return r.json()
    },
  },
}

// ---------- 通用组件（套用 myapi/myrelay 风格，改用 CSS 变量支持双主题） ----------
function Card({ children, className = '' }: { children: React.ReactNode; className?: string }) {
  return <div className={`rounded-2xl border shadow-lg ${className}`} style={{ background: 'var(--panel)', borderColor: 'var(--border)' }}>{children}</div>
}

function StatCard({ icon: Icon, label, value, sub, color = '#10b981' }: {
  icon: React.ElementType; label: string; value: string | number; sub?: string; color?: string
}) {
  return (
    <Card className="p-5">
      <div className="flex items-start justify-between">
        <div>
          <div className="text-xs font-medium uppercase tracking-wider" style={{ color: 'var(--text-sub)' }}>{label}</div>
          <div className="mt-2 text-3xl font-semibold tracking-tight" style={{ color: 'var(--text)' }}>{value}</div>
          {sub && <div className="mt-1 text-xs" style={{ color: 'var(--text-dim)' }}>{sub}</div>}
        </div>
        <div className="rounded-xl p-2.5" style={{ background: color + '1a', color }}><Icon className="h-5 w-5" /></div>
      </div>
    </Card>
  )
}

function Badge({ children, tone = 'gray' }: { children: React.ReactNode; tone?: string }) {
  const map: Record<string, { bg: string; fg: string }> = {
    gray: { bg: 'rgba(128,128,128,.12)', fg: 'var(--text-sub)' },
    green: { bg: 'rgba(16,185,129,.12)', fg: '#10b981' },
    blue: { bg: 'rgba(59,130,246,.12)', fg: '#3b82f6' },
    amber: { bg: 'rgba(245,158,11,.12)', fg: '#f59e0b' },
    red: { bg: 'rgba(239,68,68,.12)', fg: '#ef4444' },
    violet: { bg: 'rgba(139,92,246,.12)', fg: '#8b5cf6' },
  }
  const s = map[tone] || map.gray
  return <span className="inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] font-medium" style={{ background: s.bg, color: s.fg, borderColor: s.bg }}>{children}</span>
}

// ---------- 主题/语言切换器（经典打法） ----------
function AppearanceSwitcher() {
  const { t, i18n } = useTranslation()
  const { theme, setTheme } = useTheme()
  const themes: { id: 'light' | 'dark' | 'system'; icon: React.ElementType; label: string }[] = [
    { id: 'light', icon: Sun, label: t('theme.light') },
    { id: 'dark', icon: Moon, label: t('theme.dark') },
    { id: 'system', icon: MonitorIcon, label: t('theme.system') },
  ]
  return (
    <div className="flex items-center gap-2">
      <button onClick={() => { const next = i18n.language === 'zh' ? 'en' : 'zh'; i18n.changeLanguage(next); localStorage.setItem('language', next) }}
        className="inline-flex items-center gap-1 rounded-lg border px-2 py-1.5 text-xs" style={{ borderColor: 'var(--border)', color: 'var(--text-sub)' }} title={t('lang')}>
        <Globe className="h-3.5 w-3.5" />{i18n.language === 'zh' ? '中文' : 'EN'}
      </button>
      <div className="flex items-center rounded-lg border p-0.5" style={{ borderColor: 'var(--border)' }}>
        {themes.map(th => (
          <button key={th.id} onClick={() => setTheme(th.id)} title={th.label}
            className="rounded p-1.5 transition" style={{ background: theme === th.id ? 'var(--border)' : 'transparent', color: theme === th.id ? 'var(--text)' : 'var(--text-dim)' }}>
            <th.icon className="h-4 w-4" />
          </button>
        ))}
      </div>
    </div>
  )
}

// ---------- 侧边栏 ----------
type Tab = 'search' | 'knowledge' | 'import' | 'settings' | 'status' | 'config' | 'monitor'
const NAV: { id: Tab; label: string; desc: string; icon: React.ElementType } = {} as any

function Sidebar({ tab, setTab, open, setOpen, stats, collapsed, setCollapsed }: {
  tab: Tab; setTab: (t: Tab) => void; open: boolean; setOpen: (v: boolean) => void; stats: Status
  collapsed: boolean; setCollapsed: (v: boolean) => void
}) {
  const { t } = useTranslation()
  const nav: { id: Tab; label: string; desc: string; icon: React.ElementType }[] = [
    { id: 'search', label: t('nav.search'), desc: t('navDesc.search'), icon: Search },
    { id: 'knowledge', label: t('nav.knowledge'), desc: t('navDesc.knowledge'), icon: Database },
    { id: 'import', label: t('nav.import'), desc: t('navDesc.import'), icon: Upload },
    { id: 'settings', label: t('nav.settings'), desc: t('navDesc.settings'), icon: Settings },
    { id: 'monitor', label: t('nav.monitor'), desc: t('navDesc.monitor'), icon: Activity },
    { id: 'status', label: t('nav.status'), desc: t('navDesc.status'), icon: Server },
    { id: 'config', label: t('nav.config'), desc: t('navDesc.config'), icon: Layers },
  ]
  return (
    <>
      {open && <div className="fixed inset-0 z-20 bg-black/60 lg:hidden" onClick={() => setOpen(false)} />}
      <aside className={`fixed inset-y-0 left-0 z-30 flex flex-col border-r transition-all duration-300 lg:translate-x-0 ${collapsed ? 'w-[72px]' : 'w-64'} ${open ? 'translate-x-0 w-64' : '-translate-x-full'}`}
        style={{ background: 'var(--panel-2)', borderColor: 'var(--border)' }}>
        <div className={`flex h-16 items-center border-b gap-3 ${collapsed && !open ? 'justify-center px-2' : 'px-5'}`} style={{ borderColor: 'var(--border)' }}>
          <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-gradient-to-br from-emerald-400 to-cyan-500 shadow-lg shadow-emerald-500/20">
            <Search className="h-5 w-5 text-[#07110d]" />
          </div>
          {(!collapsed || open) && <div className="min-w-0">
            <div className="text-base font-semibold" style={{ color: 'var(--text)' }}>mysearch</div>
            <div className="text-[10px] uppercase tracking-widest" style={{ color: 'var(--text-dim)' }}>meta search</div>
          </div>}
          <button className="ml-auto lg:hidden" style={{ color: 'var(--text-sub)' }} onClick={() => setOpen(false)}><X className="h-5 w-5" /></button>
        </div>
        <nav className="flex-1 space-y-1 p-3 overflow-y-auto sidebar-scroll">
          {nav.map(n => (
            <button key={n.id} onClick={() => { setTab(n.id); setOpen(false) }} title={collapsed ? n.label : undefined}
              className={`group flex w-full items-center rounded-xl py-2.5 text-left transition ${collapsed && !open ? 'justify-center px-0' : 'gap-3 px-3'}`}
              style={{ background: tab === n.id ? 'rgba(16,185,129,.1)' : 'transparent', color: tab === n.id ? '#10b981' : 'var(--text-sub)' }}>
              <n.icon className="h-[18px] w-[18px] shrink-0" />
              {(!collapsed || open) && <div className="min-w-0 flex-1">
                <div className="text-sm font-medium">{n.label}</div>
                <div className="truncate text-[10px]" style={{ color: 'var(--text-dim)' }}>{n.desc}</div>
              </div>}
              {(!collapsed || open) && tab === n.id && <ChevronRight className="h-4 w-4" />}
            </button>
          ))}
        </nav>
        <div className={`border-t ${collapsed && !open ? 'p-2 flex justify-center' : 'p-4'}`} style={{ borderColor: 'var(--border)' }}>
          {collapsed && !open ? null : <>
            <div className="flex items-center justify-between text-xs" style={{ color: 'var(--text-sub)' }}>
              <span>{t('sidebar.memory')}</span><span className="font-mono text-emerald-400">{stats.memory_count ?? 0}</span>
            </div>
            <div className="mt-2 h-1.5 overflow-hidden rounded-full" style={{ background: 'var(--border)' }}>
              <div className="h-full rounded-full bg-gradient-to-r from-emerald-400 to-cyan-400" style={{ width: `${Math.min(100, (stats.memory_count ?? 0) * 2)}%` }} />
            </div>
            <div className="mt-2 flex items-center justify-between">
              <span className="text-[10px]" style={{ color: 'var(--text-dim)' }}>{t('sidebar.onlyGrow')}</span>
              <button onClick={() => setCollapsed(true)} title={t('sidebar.collapse')} className="rounded p-1 hover:opacity-70" style={{ color: 'var(--text-dim)' }}><ChevronRight className="h-4 w-4 rotate-180" /></button>
            </div>
          </>}
        </div>
      </aside>
    </>
  )
}

function Header({ tab, onMenu, onRefresh, refreshing, collapsed, onCollapse }: {
  tab: Tab; onMenu: () => void; onRefresh: () => void; refreshing: boolean
  collapsed: boolean; onCollapse: () => void
}) {
  const { t } = useTranslation()
  const navMap: Record<Tab, string> = { search: t('nav.search'), knowledge: t('nav.knowledge'), import: t('nav.import'), settings: t('nav.settings'), status: t('nav.status'), config: t('nav.config'), monitor: t('nav.monitor') }
  const descMap: Record<Tab, string> = { search: t('navDesc.search'), knowledge: t('navDesc.knowledge'), import: t('navDesc.import'), settings: t('navDesc.settings'), status: t('navDesc.status'), config: t('navDesc.config'), monitor: t('navDesc.monitor') }
  return (
    <header className="sticky top-0 z-10 flex h-16 items-center gap-3 border-b px-4 backdrop-blur lg:px-8" style={{ background: 'var(--bg)', borderColor: 'var(--border)' }}>
      <button className="lg:hidden" onClick={onMenu} style={{ color: 'var(--text-sub)' }}><Menu className="h-6 w-6" /></button>
      <button className="hidden lg:block rounded-lg p-1.5 transition hover:opacity-70" onClick={onCollapse} style={{ color: 'var(--text-sub)' }} title={collapsed ? t('sidebar.expand') : t('sidebar.collapse')}>
        <ChevronRight className={`h-5 w-5 transition-transform ${collapsed ? 'rotate-180' : ''}`} />
      </button>
      <div><h1 className="text-lg font-semibold" style={{ color: 'var(--text)' }}>{navMap[tab]}</h1><p className="text-xs" style={{ color: 'var(--text-dim)' }}>{descMap[tab]}</p></div>
      <div className="ml-auto flex items-center gap-2">
        <Badge tone="green"><span className="h-1.5 w-1.5 rounded-full bg-emerald-400" />{t('common.online')}</Badge>
        <AppearanceSwitcher />
        <button onClick={onRefresh} className="inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs" style={{ borderColor: 'var(--border)', color: 'var(--text-sub)' }}>
          <RotateCcw className={`h-3.5 w-3.5 ${refreshing ? 'animate-spin' : ''}`} />{t('common.refresh')}
        </button>
      </div>
    </header>
  )
}

// ---------- 搜索页 ----------
function SearchPage({ onSearched }: { onSearched: () => void }) {
  const { t } = useTranslation()
  const [query, setQuery] = useState('')
  const [provider, setProvider] = useState('')
  const [fresh, setFresh] = useState(false)
  const [providers, setProviders] = useState<string[]>([])
  const [outcome, setOutcome] = useState<Outcome | null>(null)
  const [loading, setLoading] = useState(false)
  const [elapsed, setElapsed] = useState(0)
  useEffect(() => { api.config().then((c: any) => setProviders(Object.keys(c.templates ?? {}))).catch(() => {}) }, [])
  const run = async (e?: React.FormEvent) => {
    e?.preventDefault(); if (!query.trim() || loading) return
    setLoading(true); setOutcome(null); const t0 = Date.now()
    try { const r = await api.search(query, provider, fresh); setOutcome(r); setElapsed(Date.now() - t0); onSearched() }
    catch (err: any) { setOutcome({ results: [], error: err.message }) }
    finally { setLoading(false) }
  }
  return (
    <div className="mx-auto max-w-5xl space-y-6">
      <Card className="p-6">
        <form onSubmit={run}>
          <div className="flex flex-col gap-3 sm:flex-row">
            <div className="relative flex-1">
              <Search className="absolute left-4 top-1/2 h-5 w-5 -translate-y-1/2" style={{ color: 'var(--text-dim)' }} />
              <input value={query} onChange={e => setQuery(e.target.value)} placeholder={t('search.placeholder')}
                className="w-full rounded-xl border py-3.5 pl-12 pr-4 text-sm outline-none transition focus:border-emerald-500/50 focus:ring-2 focus:ring-emerald-500/10"
                style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
            </div>
            <button type="submit" disabled={loading || !query.trim()}
              className="inline-flex items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-emerald-500 to-emerald-600 px-7 py-3.5 text-sm font-semibold text-white shadow-lg shadow-emerald-500/20 transition hover:brightness-110 disabled:opacity-40">
              {loading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Search className="h-4 w-4" />}{loading ? t('common.searching') : t('common.search')}
            </button>
          </div>
          <div className="mt-4 flex flex-wrap items-center gap-3">
            <div className="flex items-center gap-2 text-xs" style={{ color: 'var(--text-sub)' }}><Filter className="h-3.5 w-3.5" />{t('search.provider')}</div>
            <select value={provider} onChange={e => setProvider(e.target.value)} className="rounded-lg border px-3 py-1.5 text-xs outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}>
              <option value="">{t('search.allProviders')}</option>
              {providers.map(p => <option key={p} value={p}>{p}</option>)}
            </select>
            <label className="ml-auto flex cursor-pointer items-center gap-2 text-xs" style={{ color: 'var(--text-sub)' }}>
              <input type="checkbox" checked={fresh} onChange={e => setFresh(e.target.checked)} className="accent-emerald-500" />
              <Zap className="h-3.5 w-3.5 text-amber-400" />{t('search.fresh')}
            </label>
          </div>
        </form>
      </Card>
      {outcome && <div className="space-y-4">
        <div className="flex flex-wrap items-center gap-2 px-1">
          {outcome.from_cache ? <Badge tone="green"><Database className="h-3 w-3" />{t('search.cacheHit')} {outcome.confidence}%</Badge>
            : <Badge tone="blue"><Zap className="h-3 w-3" />{t('search.upstream')} · {outcome.provider ?? '—'}</Badge>}
          <Badge>{outcome.results?.length ?? 0} {t('search.results')}</Badge>
          <Badge><Clock className="h-3 w-3" />{(elapsed / 1000).toFixed(1)}s</Badge>
          {outcome.via && <Badge><Server className="h-3 w-3" />{t('search.exit')} {String(outcome.via).slice(0, 24)}</Badge>}
        </div>
        {outcome.error && <Card className="border-red-500/20 bg-red-500/5 p-4 text-sm text-red-400">{outcome.error}</Card>}
        {outcome.answer && <Card className="border-emerald-500/20 p-5" style={{ background: 'rgba(16,185,129,.05)' }}>
          <div className="mb-2 flex items-center gap-2 text-xs font-semibold text-emerald-400"><CheckCircle className="h-4 w-4" />{t('search.answer')}</div>
          <p className="text-sm leading-relaxed" style={{ color: 'var(--text)' }}>{outcome.answer}</p>
        </Card>}
        <div className="space-y-3">
          {(outcome.results ?? []).map((r, i) => (
            <Card key={i} className="p-5 transition hover:border-emerald-500/20">
              <div className="flex items-start gap-4">
                <span className="mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-lg text-[11px] font-mono" style={{ background: 'var(--border)', color: 'var(--text-sub)' }}>{r.position}</span>
                <div className="min-w-0 flex-1">
                  <a href={r.url} target="_blank" rel="noreferrer" className="inline-flex items-start gap-1.5 text-[15px] font-medium text-blue-400 hover:underline">{r.title || r.url}<ExternalLink className="mt-1 h-3 w-3 shrink-0 opacity-60" /></a>
                  <div className="mt-1 flex flex-wrap items-center gap-2 text-[11px]" style={{ color: 'var(--text-dim)' }}>
                    <span className="font-mono">{r.display_url}</span>
                    {r.engine && <Badge>{r.engine}</Badge>}{r.published_at && <Badge>{r.published_at}</Badge>}
                  </div>
                  {r.snippet && <p className="mt-2 text-sm leading-relaxed" style={{ color: 'var(--text-sub)' }}>{r.snippet}</p>}
                </div>
              </div>
            </Card>
          ))}
        </div>
      </div>}
      {!outcome && <Card className="p-12 text-center">
        <div className="mx-auto flex h-14 w-14 items-center justify-center rounded-2xl" style={{ background: 'rgba(16,185,129,.1)' }}><Search className="h-7 w-7 text-emerald-400" /></div>
        <p className="mt-4 text-sm" style={{ color: 'var(--text-sub)' }}>{t('search.empty')}</p>
        <p className="mt-1 text-xs" style={{ color: 'var(--text-dim)' }}>{t('search.emptySub')}</p>
      </Card>}
    </div>
  )
}

// ---------- 知识库页 ----------
function KnowledgePage() {
  const { t } = useTranslation()
  const [q, setQ] = useState(''); const [res, setRes] = useState<any>(null); const [loading, setLoading] = useState(false)
  const [stats, setStats] = useState<Status>({})
  useEffect(() => { api.status().then(setStats).catch(() => {}) }, [])
  const run = async (e?: React.FormEvent) => { e?.preventDefault(); setLoading(true); try { setRes(await api.knowledge(q)) } catch { setRes({ results: [] }) } finally { setLoading(false) } }
  return (
    <div className="mx-auto max-w-5xl space-y-6">
      <div className="grid gap-4 sm:grid-cols-3">
        <StatCard icon={Database} label={t('knowledge.memoryCount')} value={stats.memory_count ?? 0} sub={t('knowledge.onlyGrow')} color="#10b981" />
        <StatCard icon={Layers} label={t('knowledge.providers')} value={stats.templates ?? 0} sub={t('knowledge.enabledTpl')} color="#3b82f6" />
        <StatCard icon={Server} label={t('knowledge.instances')} value={stats.instances ?? 0} sub={t('knowledge.egress')} color="#8b5cf6" />
      </div>
      <Card className="p-6">
        <form onSubmit={run} className="flex flex-col gap-3 sm:flex-row">
          <div className="relative flex-1">
            <Search className="absolute left-4 top-1/2 h-5 w-5 -translate-y-1/2" style={{ color: 'var(--text-dim)' }} />
            <input value={q} onChange={e => setQ(e.target.value)} placeholder={t('knowledge.placeholder')}
              className="w-full rounded-xl border py-3.5 pl-12 pr-4 text-sm outline-none focus:border-emerald-500/50" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
          </div>
          <button type="submit" disabled={loading} className="inline-flex items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-emerald-500 to-emerald-600 px-7 py-3.5 text-sm font-semibold text-white disabled:opacity-40">
            {loading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Search className="h-4 w-4" />}{t('knowledge.query')}
          </button>
        </form>
      </Card>
      {res && <div className="space-y-3">
        <div className="flex items-center gap-2 px-1 text-xs" style={{ color: 'var(--text-sub)' }}><BarChart3 className="h-3.5 w-3.5" />{t('knowledge.total')} <span className="font-mono text-emerald-400">{res.total ?? 0}</span> {t('knowledge.hits')} {res.results?.length ?? 0}</div>
        {(res.results ?? []).map((h: any) => (
          <Card key={h.id} className="p-5">
            <div className="flex flex-wrap items-center gap-2">
              <Badge tone="green"><CheckCircle className="h-3 w-3" />{t('status.rate')} {h.confidence}</Badge>
              <Badge>{t('knowledge.hits')} {h.hit_count}</Badge>{h.provider && <Badge tone="blue">{h.provider}</Badge>}
            </div>
            <div className="mt-3 space-y-1.5">{(h.results ?? []).slice(0, 6).map((r: Result, i: number) => (
              <div key={i} className="flex items-start gap-2 text-sm" style={{ color: 'var(--text-sub)' }}><span className="text-emerald-500/60">·</span><a href={r.url} target="_blank" rel="noreferrer" className="truncate hover:text-blue-400 hover:underline">{r.title || r.url}</a></div>
            ))}</div>
          </Card>
        ))}
        {!res.results?.length && <Card className="p-10 text-center text-sm" style={{ color: 'var(--text-dim)' }}>{t('knowledge.noHit')}</Card>}
      </div>}
      {!res && <Card className="p-12 text-center"><div className="mx-auto flex h-14 w-14 items-center justify-center rounded-2xl" style={{ background: 'rgba(59,130,246,.1)' }}><Database className="h-7 w-7 text-blue-400" /></div><p className="mt-4 text-sm" style={{ color: 'var(--text-sub)' }}>{t('knowledge.empty')}</p></Card>}
    </div>
  )
}

// ---------- 监控页（状态块 + 内存趋势 + 供应商分布） ----------
function StatusBlocks({ blocks }: { blocks: Block[] }) {
  const { t } = useTranslation()
  const tone: Record<string, string> = { success: '#10b981', failure: '#ef4444', mixed: '#f59e0b', idle: 'var(--border)' }
  return (
    <div>
      <div className="flex h-12 items-end gap-1">
        {blocks.map((b, i) => (
          <div key={i} className="group relative flex-1 rounded-sm transition hover:opacity-80" title={`${new Date(b.start).toLocaleString()} · ${b.success}/${b.failure}`}
            style={{ background: tone[b.state] || 'var(--border)', height: `${Math.max(12, Math.min(100, (b.success + b.failure) * 8 + 12))}%` }} />
        ))}
      </div>
      <div className="mt-2 flex justify-between text-[10px]" style={{ color: 'var(--text-dim)' }}>
        <span>-200min</span><span>-100min</span><span>now</span>
      </div>
      <div className="mt-3 flex flex-wrap gap-3 text-[11px]" style={{ color: 'var(--text-sub)' }}>
        {(['success', 'mixed', 'failure', 'idle'] as const).map(s => <span key={s} className="flex items-center gap-1"><span className="h-2 w-2 rounded-sm" style={{ background: tone[s] }} />{t('monitor.' + (s === 'success' ? 'succeeded' : s === 'failure' ? 'failed' : s))}</span>)}
      </div>
    </div>
  )
}

function MemoryChart({ history }: { history: MemSample[] }) {
  const { t } = useTranslation()
  if (history.length < 2) return <div className="py-8 text-center text-sm" style={{ color: 'var(--text-dim)' }}>{t('monitor.noData')}</div>
  const max = Math.max(...history.map(h => h.rss_mb)) * 1.1
  const pts = history.map((h, i) => `${(i / (history.length - 1)) * 100},${100 - (h.rss_mb / max) * 100}`).join(' ')
  return (
    <div>
      <svg viewBox="0 0 100 100" preserveAspectRatio="none" className="h-24 w-full">
        <polyline points={pts} fill="none" stroke="#10b981" strokeWidth="1.5" vectorEffect="non-scaling-stroke" />
      </svg>
      <div className="mt-1 flex justify-between text-[10px]" style={{ color: 'var(--text-dim)' }}><span>{new Date(history[0].at * 1000).toLocaleTimeString()}</span><span>{new Date(history[history.length - 1].at * 1000).toLocaleTimeString()}</span></div>
    </div>
  )
}

function MonitorPage() {
  const { t } = useTranslation()
  const [ov, setOv] = useState<Overview | null>(null); const [blocks, setBlocks] = useState<Block[]>([])
  const [provs, setProvs] = useState<ProviderStat[]>([]); const [mem, setMem] = useState<{ current: MemInfo; history: MemSample[] } | null>(null)
  const load = useCallback(async () => {
    try {
      const [o, b, p, m] = await Promise.all([api.overview(), api.blocks(), api.providers(), api.memory()])
      setOv(o); setBlocks(b.blocks); setProvs(p); setMem(m)
    } catch {}
  }, [])
  useEffect(() => { load(); const t = setInterval(load, 10000); return () => clearInterval(t) }, [load])
  const m = mem?.current
  return (
    <div className="mx-auto max-w-6xl space-y-6">
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard icon={BarChart3} label={t('monitor.total')} value={ov?.total_requests ?? 0} color="#3b82f6" />
        <StatCard icon={CheckCircle} label={t('monitor.success')} value={ov?.success_count ?? 0} sub={`${(ov?.success_rate ?? 0).toFixed(1)}%`} color="#10b981" />
        <StatCard icon={AlertCircle} label={t('monitor.error')} value={ov?.error_count ?? 0} color="#ef4444" />
        <StatCard icon={Activity} label={t('monitor.successRate')} value={`${(ov?.success_rate ?? 0).toFixed(1)}%`} color="#8b5cf6" />
      </div>
      <div className="grid gap-4 lg:grid-cols-2">
        <Card className="p-5"><div className="mb-4 flex items-center gap-2 text-sm font-semibold" style={{ color: 'var(--text)' }}><Activity className="h-4 w-4 text-emerald-400" />{t('monitor.blocks')}</div><StatusBlocks blocks={blocks} /></Card>
        <Card className="p-5"><div className="mb-4 flex items-center gap-2 text-sm font-semibold" style={{ color: 'var(--text)' }}><TrendingUp className="h-4 w-4 text-emerald-400" />{t('monitor.memHistory')}</div><MemoryChart history={mem?.history ?? []} /></Card>
      </div>
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard icon={HardDrive} label={t('monitor.rss')} value={`${(m?.rss_mb ?? 0).toFixed(1)} MB`} color="#10b981" />
        <StatCard icon={Cpu} label={t('monitor.heap')} value={`${(m?.alloc_mb ?? 0).toFixed(1)} MB`} sub={`${t('monitor.hwm')} ${(m?.hwm_mb ?? 0).toFixed(1)} MB`} color="#3b82f6" />
        <StatCard icon={Server} label={t('monitor.sys')} value={`${(m?.sys_mb ?? 0).toFixed(1)} MB`} color="#8b5cf6" />
        <StatCard icon={Activity} label={t('monitor.goroutines')} value={m?.goroutines ?? 0} sub={`${t('monitor.gc')} ${m?.num_gc ?? 0}`} color="#f59e0b" />
      </div>
      <Card className="overflow-hidden">
        <div className="border-b px-5 py-4 text-sm font-semibold" style={{ borderColor: 'var(--border)', color: 'var(--text)' }}>{t('monitor.providers')}</div>
        {provs.length === 0 ? <div className="px-5 py-10 text-center text-sm" style={{ color: 'var(--text-dim)' }}>{t('monitor.noData')}</div> : (
          <div className="divide-y" style={{ borderColor: 'var(--border)' }}>
            {provs.map(p => <div key={p.name} className="flex items-center gap-3 px-5 py-3 text-sm">
              <span className="font-mono" style={{ color: 'var(--text)' }}>{p.name}</span>
              <span className="ml-auto flex items-center gap-2">
                <Badge tone={p.status === 'healthy' ? 'green' : p.status === 'error' ? 'red' : 'amber'}>{p.status}</Badge>
                <span style={{ color: 'var(--text-sub)' }}>{p.total_requests} req · {p.error_rate.toFixed(1)}%</span>
              </span>
            </div>)}
          </div>
        )}
      </Card>
      <div className="flex items-center gap-2 text-xs" style={{ color: 'var(--text-dim)' }}><Info className="h-3.5 w-3.5" />{t('monitor.note')}</div>
    </div>
  )
}

// ---------- 状态页 ----------
function StatusPage({ stats, onRefresh }: { stats: Status; onRefresh: () => void }) {
  const { t } = useTranslation()
  useEffect(() => { const x = setInterval(onRefresh, 15000); return () => clearInterval(x) }, [onRefresh])
  const health = stats.health ?? {}
  const cooling = Object.values(health).filter((h: any) => h.cooldown).length
  return (
    <div className="mx-auto max-w-5xl space-y-6">
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard icon={Layers} label={t('status.templates')} value={stats.templates ?? 0} color="#3b82f6" />
        <StatCard icon={Server} label={t('status.instances')} value={stats.instances ?? 0} color="#8b5cf6" />
        <StatCard icon={Database} label={t('status.memory')} value={stats.memory_count ?? 0} color="#10b981" />
        <StatCard icon={AlertCircle} label={t('status.cooling')} value={cooling} color={cooling ? '#f59e0b' : '#6b7280'} />
      </div>
      <Card className="overflow-hidden">
        <div className="flex items-center gap-2 border-b px-5 py-4 text-sm font-semibold" style={{ borderColor: 'var(--border)', color: 'var(--text)' }}><Activity className="h-4 w-4 text-emerald-400" />{t('status.healthTitle')}</div>
        {Object.keys(health).length === 0 ? <div className="px-5 py-10 text-center text-sm" style={{ color: 'var(--text-dim)' }}>{t('status.noAbnormal')}</div> : (
          <div className="divide-y" style={{ borderColor: 'var(--border)' }}>
            {Object.entries(health).map(([id, h]: [string, any]) => (
              <div key={id} className="flex flex-wrap items-center gap-3 px-5 py-3">
                <span className="font-mono text-sm" style={{ color: 'var(--text)' }}>{id}</span>
                <div className="ml-auto flex flex-wrap items-center gap-2">
                  <Badge tone={h.rate >= 90 ? 'green' : h.rate >= 60 ? 'amber' : 'red'}>{t('status.rate')} {h.rate}%</Badge>
                  <Badge>{t('status.success')} {h.success} / {t('status.failure')} {h.failure}</Badge>
                  {h.cooldown ? <Badge tone="amber">{t('status.coolingLeft')} {Math.ceil(h.cooldown_left_ms / 1000)}s</Badge> : <Badge tone="green">{t('status.healthy')}</Badge>}
                </div>
              </div>
            ))}
          </div>
        )}
      </Card>
      <Card className="p-5 text-xs leading-relaxed" style={{ color: 'var(--text-dim)' }}><div className="mb-2 flex items-center gap-2" style={{ color: 'var(--text-sub)' }}><Info className="h-3.5 w-3.5" />{t('common.refresh')}</div>{t('status.autoRefresh')}</Card>
    </div>
  )
}

// ---------- 侧导入页 ----------
function ImportPage() {
  const { t } = useTranslation()
  const it = t('import')
  const [text, setText] = useState('')
  const [file, setFile] = useState<File | null>(null)
  const [loading, setLoading] = useState(false)
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null)
  const run = async () => {
    let items: any[] = null
    if (file) {
      const buf = await file.arrayBuffer()
      try { items = JSON.parse(new TextDecoder().decode(buf)) } catch { items = null }
    } else if (text.trim()) {
      try { items = JSON.parse(text) } catch { items = null }
    }
    if (!items || !Array.isArray(items)) { setMsg({ ok: false, text: t('import.fail', { err: '不是有效的 JSON 数组' }) }); return }
    setLoading(true); setMsg(null)
    try {
      const res = await api.import(items)
      setMsg({ ok: true, text: t('import.success', { n: res.imported }) })
      setText(''); setFile(null)
    } catch (err: any) { setMsg({ ok: false, text: t('import.fail', { err: err.message }) }) }
    finally { setLoading(false) }
  }
  return (
    <div className="mx-auto max-w-5xl space-y-6">
      <Card className="p-6">
        <div className="mb-4 flex items-center gap-2 text-sm font-semibold" style={{ color: 'var(--text)' }}><Paperclip className="h-4 w-4" />{it.title}</div>
        <p className="mb-4 text-sm" style={{ color: 'var(--text-sub)' }}>{it.desc}</p>
        <div className="relative flex-1">
          <textarea value={text} onChange={e => { setText(e.target.value); setFile(null) }} placeholder={it.placeholder}
            className="w-full rounded-xl border py-4 pl-4 pr-4 text-sm outline-none" rows={12}
            style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
        </div>
        <div className="mt-4 flex items-center gap-3">
          <label className="flex items-center gap-2 cursor-pointer rounded-lg border px-3 py-2 text-xs" style={{ borderColor: 'var(--border)', color: 'var(--text-sub)', background: 'var(--panel-2)' }}>
            <input type="file" accept=".json" hidden onChange={e => { setFile(e.target.files?.[0] ?? null); if (e.target.files?.[0]) setText('') }} />
            <Upload className="h-3.5 w-3.5" />{it.fileLabel}
          </label>
          <button onClick={run} disabled={loading || (!text.trim() && !file)}
            className="inline-flex items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-emerald-500 to-emerald-600 px-7 py-3.5 text-sm font-semibold text-white shadow-lg shadow-emerald-500/20 transition disabled:opacity-40">
            {loading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Paperclip className="h-4 w-4" />}{loading ? it.importing : it.importBtn}
          </button>
        </div>
        <div className="mt-3 p-3 rounded-lg text-xs" style={{ background: 'var(--border)' }}>{it.example}</div>
      </Card>
      {msg && <Card className={`p-5 border ${msg.ok ? 'border-emerald-500/50 bg-emerald-500/5 text-emerald-400' : 'border-red-500/50 bg-red-500/5 text-red-400'}`}>{msg.text}</Card>}
    </div>
  )
}

// ---------- 供应商页 ----------
function ConfigPage() {
  const { t } = useTranslation()
  const [cfg, setCfg] = useState<any>(null)
  useEffect(() => { api.config().then(setCfg).catch(() => {}) }, [])
  const templates = cfg?.templates ?? {}; const instances: any[] = cfg?.instances ?? []; const pools = cfg?.proxyPools ?? {}
  return (
    <div className="mx-auto max-w-5xl space-y-6">
      <div className="grid gap-4 sm:grid-cols-3">
        <StatCard icon={Layers} label={t('config.templates')} value={Object.keys(templates).length} color="#3b82f6" />
        <StatCard icon={Server} label={t('config.instances')} value={instances.length} color="#8b5cf6" />
        <StatCard icon={Filter} label={t('config.pools')} value={Object.keys(pools).length} color="#f59e0b" />
      </div>

      {/* 两批来源分层：抓取源 vs API 源（排版相同，分组清晰） */}
      {(['scrape', 'api'] as const).map(kind => {
        const list = Object.entries(templates).filter(([, tp]: [string, any]) => (tp.kind || 'api') === kind)
        const isScrape = kind === 'scrape'
        const Icon = isScrape ? Globe : Zap
        return (
          <Card key={kind} className="overflow-hidden">
            <div className="flex items-center gap-3 border-b px-5 py-4" style={{ borderColor: 'var(--border)' }}>
              <div className={`rounded-lg p-2 ${isScrape ? 'bg-blue-500/10 text-blue-400' : 'bg-emerald-500/10 text-emerald-400'}`}><Icon className="h-4 w-4" /></div>
              <div>
                <div className="text-sm font-semibold" style={{ color: 'var(--text)' }}>{isScrape ? t('config.scrapeTitle') : t('config.apiTitle')}</div>
                <div className="text-[11px]" style={{ color: 'var(--text-dim)' }}>{isScrape ? t('config.scrapeDesc') : t('config.apiDesc')}</div>
              </div>
              <span className="ml-auto font-mono text-sm" style={{ color: 'var(--text-sub)' }}>{list.length}</span>
            </div>
            <div className="grid gap-px sm:grid-cols-2" style={{ background: 'var(--border)' }}>
              {list.map(([name, tp]: [string, any]) => (
                <div key={name} className="p-4" style={{ background: 'var(--panel)' }}>
                  <div className="flex items-center gap-2"><span className="font-mono text-sm font-medium" style={{ color: 'var(--text)' }}>{name}</span>{tp.noAuth ? <Badge tone="green">{t('config.noKey')}</Badge> : <Badge tone="amber">{t('config.needKey')}</Badge>}</div>
                  <div className="mt-1 text-xs" style={{ color: 'var(--text-sub)' }}>{tp.label || tp.type} · {tp.upstream || '—'}</div>
                  <div className="mt-2 flex flex-wrap items-center gap-2 text-[11px]" style={{ color: 'var(--text-dim)' }}>
                    {tp.cooldownMs ? <Badge tone="amber">{t('config.cooldown')} {tp.cooldownMs >= 3600000 ? `${tp.cooldownMs / 3600000}h` : `${tp.cooldownMs / 1000}s`}</Badge> : <Badge>{t('config.defaultCooldown')}</Badge>}
                  </div>
                </div>
              ))}
              {list.length === 0 && <div className="col-span-2 p-6 text-center text-xs" style={{ color: 'var(--text-dim)' }}>{t('config.noProviders')}</div>}
            </div>
          </Card>
        )
      })}
    </div>
  )
}

// ---------- 设置页 ----------
function SettingsPage({ s, setS }: { s: Settings | null; setS: (v: Settings) => void }) {
  const { t } = useTranslation()
  const it = t('settings')
  const [loading, setLoading] = useState(false)
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null)
  const save = async () => {
    if (!s) return
    setLoading(true); setMsg(null)
    try {
      await api.settings.save(s)
      setMsg({ ok: true, text: t('settings.saved') })
    } catch (err: any) { setMsg({ ok: false, text: t('settings.fail', { err: err.message }) }) }
    finally { setLoading(false) }
  }
  if (!s) return <Card className="p-12 text-center">{t('common.refresh')}</Card>
  return (
    <div className="mx-auto max-w-5xl space-y-6">
      <Card className="p-6">
        <div className="mb-4 flex items-center gap-2 text-sm font-semibold" style={{ color: 'var(--text)' }}><Settings className="h-4 w-4" />{it.title}</div>
        <p className="mb-6 text-sm" style={{ color: 'var(--text-sub)' }}>{it.desc}</p>
        {/* 网络设置 */}
        <div className="space-y-3">
          <div className="flex items-center gap-2 px-3 py-2 text-xs font-medium uppercase tracking-wider" style={{ color: 'var(--text-dim)', background: 'var(--panel)', borderRadius: '8px' }}>
            <Server className="h-3 w-3" />{t('settings.net')}
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-2">
              <label className="flex items-center gap-1 text-sm" style={{ color: 'var(--text)' }}>{it.bind}</label>
              <input value={s.bind} onChange={e => setS({ ...s, bind: e.target.value })} className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
              <p className="text-[10px]" style={{ color: 'var(--text-dim)' }}>修改后需重启服务生效</p>
            </div>
            <div className="space-y-2">
              <label className="flex items-center gap-1 text-sm" style={{ color: 'var(--text)' }}>{it.port}</label>
              <input type="number" value={s.port} onChange={e => setS({ ...s, port: Number(e.target.value) || s.port })} className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
              <p className="text-[10px]" style={{ color: 'var(--text-dim)' }}>修改后需重启服务生效</p>
            </div>
            <div className="space-y-2">
              <label className="flex items-center gap-1 text-sm" style={{ color: 'var(--text)' }}>{it.token}</label>
              <input value={s.token} onChange={e => setS({ ...s, token: e.target.value })} className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
              <p className="text-[10px]" style={{ color: 'var(--text-dim)' }}>空表示不鉴权</p>
            </div>
          </div>
        </div>
        {/* 路由设置 */}
        <div className="mt-6 space-y-3">
          <div className="flex items-center gap-2 px-3 py-2 text-xs font-medium uppercase tracking-wider" style={{ color: 'var(--text-dim)', background: 'var(--panel)', borderRadius: '8px' }}>
            <Layers className="h-3 w-3" />{t('settings.route')}
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-2">
              <label className="flex items-center gap-1 text-sm" style={{ color: 'var(--text)' }}>{it.default}</label>
              <input value={s.default} onChange={e => setS({ ...s, default: e.target.value })} className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
              <p className="text-[10px]" style={{ color: 'var(--text-dim)' }}>未指定供应商时的默认选择</p>
            </div>
            <div className="space-y-2">
              <label className="flex items-center gap-1 text-sm" style={{ color: 'var(--text)' }}>{it.strategy}</label>
              <select value={s.strategy} onChange={e => setS({ ...s, strategy: e.target.value })} className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}>
                <option value="round-robin">{t('settings.strategyRoundRobin')}</option>
                <option value="sticky">{t('settings.strategySticky')}</option>
              </select>
              <p className="text-[10px]" style={{ color: 'var(--text-dim)' }}>供应商选路策略</p>
            </div>
            <div className="space-y-2">
              <label className="flex items-center gap-1 text-sm" style={{ color: 'var(--text)' }}>{it.cooldownMs}</label>
              <input type="number" value={s.cooldownMs} onChange={e => setS({ ...s, cooldownMs: Number(e.target.value) || s.cooldownMs })} className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
              <p className="text-[10px]" style={{ color: 'var(--text-dim)' }}>{t('settings.cooldownDesc')}</p>
            </div>
          </div>
        </div>
        {/* 记忆设置 */}
        <div className="mt-6 space-y-3">
          <div className="flex items-center gap-2 px-3 py-2 text-xs font-medium uppercase tracking-wider" style={{ color: 'var(--text-dim)', background: 'var(--panel)', borderRadius: '8px' }}>
            <Database className="h-3 w-3" />{t('settings.memory')}
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-2">
              <label className="flex items-center gap-1 text-sm" style={{ color: 'var(--text)' }}>{it.memoryDbPath}</label>
              <input value={s.memory.dbPath} onChange={e => setS({ ...s, memory: { ...s.memory, dbPath: e.target.value } })} className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
              <p className="text-[10px]" style={{ color: 'var(--text-dim)' }}>SQLite 记忆库文件路径</p>
            </div>
            <div className="space-y-2">
              <label className="flex items-center gap-1 text-sm" style={{ color: 'var(--text)' }}>{it.memoryConfidenceMin}</label>
              <input type="number" value={s.memory.confidenceMin} onChange={e => setS({ ...s, memory: { ...s.memory, confidenceMin: Number(e.target.value) || s.memory.confidenceMin } })} className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
              <p className="text-[10px]" style={{ color: 'var(--text-dim)' }}>高于此分直接命中缓存</p>
            </div>
            <div className="space-y-2">
              <label className="flex items-center gap-1 text-sm" style={{ color: 'var(--text)' }}>{it.memoryMaxResults}</label>
              <input type="number" value={s.memory.maxResults} onChange={e => setS({ ...s, memory: { ...s.memory, maxResults: Number(e.target.value) || s.memory.maxResults } })} className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
              <p className="text-[10px]" style={{ color: 'var(--text-dim)' }}>单次返回最大结果数</p>
            </div>
            <div className="space-y-2">
              <label className="flex items-center gap-1 text-sm" style={{ color: 'var(--text)' }}>{it.memoryScoreThreshold}</label>
              <input type="number" value={s.memory.scoreThreshold} onChange={e => setS({ ...s, memory: { ...s.memory, scoreThreshold: Number(e.target.value) || s.memory.scoreThreshold } })} className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
              <p className="text-[10px]" style={{ color: 'var(--text-dim)' }}>记忆层可信度阈值</p>
            </div>
          </div>
        </div>
        <div className="mt-4 p-3 rounded-lg text-xs" style={{ background: 'var(--panel)', borderColor: 'var(--border)' }}>
          <div className="flex items-center gap-2 text-xs font-medium" style={{ color: 'var(--text-sub)' }}><Info className="h-3 w-3" />{t('settings.note')}</div>
        </div>
        <div className="mt-6 flex items-center gap-3">
          <button onClick={save} disabled={loading}
            className="inline-flex items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-emerald-500 to-emerald-600 px-8 py-3 text-sm font-semibold text-white shadow-lg shadow-emerald-500/30 transition hover:shadow-emerald-500/50 disabled:opacity-40">
            {loading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Settings className="h-4 w-4" />}{loading ? it.saving : it.saveBtn}
          </button>
          {msg && <span className={`text-xs font-medium ${msg.ok ? 'text-emerald-600' : 'text-red-600'}`}>{msg.text}</span>}
        </div>
      </Card>
      {msg && !loading && <Card className={`p-4 border rounded-xl ${msg.ok ? 'border-emerald-500/30 bg-emerald-500/5 text-emerald-600' : 'border-red-500/30 bg-red-500/5 text-red-600'}`}>
        <div className="flex items-center gap-2">
          {msg.ok ? <CheckCircle className="h-4 w-4" /> : <AlertCircle className="h-4 w-4" />}{msg.text}
        </div>
      </Card>}
    </div>
  )
}

// ---------- 主应用 ----------
function App() {
  const [tab, setTab] = useState<Tab>('search')
  const [menuOpen, setMenuOpen] = useState(false)
  const [collapsed, setCollapsed] = useState(() => localStorage.getItem('sidebar_collapsed') === '1')
  const [stats, setStats] = useState<Status>({})
  const [settings, setSettings] = useState<Settings | null>(null)
  const [refreshing, setRefreshing] = useState(false)
  const toggleCollapse = () => setCollapsed(v => { localStorage.setItem('sidebar_collapsed', v ? '0' : '1'); return !v })
  const refresh = useCallback(async () => { setRefreshing(true); try { setStats(await api.status()) } catch {} finally { setRefreshing(false) } }, [])
  useEffect(() => {
    refresh()
    api.settings.get().then(setSettings).catch(() => {})
  }, [refresh])
  return (
    <div className="min-h-screen" style={{ background: 'var(--bg)', color: 'var(--text)' }}>
      <Sidebar tab={tab} setTab={setTab} open={menuOpen} setOpen={setMenuOpen} stats={stats} collapsed={collapsed} setCollapsed={toggleCollapse} />
      <div className={`transition-all duration-300 ${collapsed ? 'lg:pl-[72px]' : 'lg:pl-64'}`}>
        <Header tab={tab} onMenu={() => setMenuOpen(true)} onRefresh={refresh} refreshing={refreshing} collapsed={collapsed} onCollapse={toggleCollapse} />
        <main className="p-4 lg:p-8">
          {tab === 'search' && <SearchPage onSearched={refresh} />}
          {tab === 'knowledge' && <KnowledgePage />}
          {tab === 'import' && <ImportPage />}
          {tab === 'monitor' && <MonitorPage />}
          {tab === 'status' && <StatusPage stats={stats} onRefresh={refresh} />}
          {tab === 'config' && <ConfigPage />}
          {tab === 'settings' && <SettingsPage s={settings} setS={setSettings} />}
        </main>
      </div>
    </div>
  )
}

createRoot(document.getElementById('root')!).render(<ThemeProvider><App /></ThemeProvider>)
