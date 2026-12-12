import React, { useState, useEffect, useCallback } from 'react'
import { createRoot } from 'react-dom/client'
import { useTranslation } from 'react-i18next'
import {
  Search, Database, Activity, Settings, Menu, X, Loader2, ExternalLink,
  Zap, Layers, Server, Clock, CheckCircle, AlertCircle, ChevronRight, ChevronDown,
  Filter, RotateCcw, BarChart3, Info, Sun, Moon, Monitor as MonitorIcon,
  TrendingUp, Cpu, HardDrive, Globe, Upload, Paperclip, SlidersHorizontal,
  Plus, Copy, Edit2, Trash2, Link, FileText, RefreshCw, Power,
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
  config: {
    get: async (): Promise<any> => (await fetch('/api/config')).json(),
    save: async (v: any): Promise<{ ok: boolean }> => {
      const r = await fetch('/api/config', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(v) })
      if (!r.ok) throw new Error(`HTTP ${r.status}`)
      return r.json()
    },
  },
  overview: async (): Promise<Overview> => (await fetch('/api/monitor/overview')).json(),
  blocks: async (): Promise<{ blocks: Block[] }> => (await fetch('/api/monitor/blocks')).json(),
  providers: async (): Promise<ProviderStat[]> => (await fetch('/api/monitor/providers')).json(),
  memory: async (): Promise<{ current: MemInfo; history: MemSample[] }> => (await fetch('/api/monitor/memory')).json(),
  import: async (items: any[]): Promise<{ imported: number }> => {
    const r = await fetch('/api/memory/import', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ items }) })
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
    return r.json()
  },
  proxy: {
    preview: async (body: any): Promise<any> => {
      const r = await fetch('/api/proxy/mihomo/preview', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
      return r.json()
    },
    import: async (body: any): Promise<any> => {
      const r = await fetch('/api/proxy/mihomo/import', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
      return r.json()
    },
    test: async (proxyUrl: string, timeoutMs = 8000): Promise<any> => {
      const r = await fetch('/api/proxy/test', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ proxyUrl, timeoutMs }) })
      return r.json()
    },
  },
  logs: {
    get: async (file = 'search', lines = 200): Promise<any> => (await fetch(`/api/logs?file=${file}&lines=${lines}`)).json(),
    post: async (body: any): Promise<any> => {
      const r = await fetch('/api/logs', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
      return r.json()
    },
  },
  moli: {
    status: async (bin?: string): Promise<any> => (await fetch(`/api/moli/status${bin ? `?bin=${encodeURIComponent(bin)}` : ''}`)).json(),
  },
  searxng: {
    instances: async (): Promise<any> => (await fetch('/api/searxng/instances')).json(),
    test: async (url: string, mode: string, query?: string): Promise<any> => {
      const r = await fetch('/api/searxng/test', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ url, mode, query: query || 'test' }),
      })
      return r.json()
    },
  },
  service: {
    status: async (): Promise<any> => (await fetch('/api/service/status')).json(),
    reload: async (): Promise<any> => (await fetch('/api/service/reload', { method: 'POST' })).json(),
    restart: async (): Promise<any> => (await fetch('/api/service/restart', { method: 'POST' })).json(),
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
function Card({ children, className = '', style }: { children: React.ReactNode; className?: string; style?: React.CSSProperties }) {
  return <div className={`rounded-2xl border shadow-lg ${className}`}
    style={{ background: 'var(--panel)', borderColor: 'var(--border)', ...style }}>{children}</div>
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

function Badge({ children, tone = 'gray', style }: { children: React.ReactNode; tone?: string; style?: React.CSSProperties }) {
  const map: Record<string, { bg: string; fg: string }> = {
    gray: { bg: 'rgba(128,128,128,.12)', fg: 'var(--text-sub)' },
    green: { bg: 'rgba(16,185,129,.12)', fg: '#10b981' },
    blue: { bg: 'rgba(59,130,246,.12)', fg: '#3b82f6' },
    amber: { bg: 'rgba(245,158,11,.12)', fg: '#f59e0b' },
    red: { bg: 'rgba(239,68,68,.12)', fg: '#ef4444' },
    violet: { bg: 'rgba(139,92,246,.12)', fg: '#8b5cf6' },
  }
  const s = map[tone] || map.gray
  return <span className="inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] font-medium"
    style={{ background: s.bg, color: s.fg, borderColor: s.bg, ...style }}>{children}</span>
}

// 通用弹窗：所有编辑类内容都走这里，不占用页面固定位置
function Modal({ open, title, subtitle, onClose, children, footer, width = 'max-w-lg' }: {
  open: boolean; title: string; subtitle?: string; onClose: () => void
  children: React.ReactNode; footer?: React.ReactNode; width?: string
}) {
  if (!open) return null
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
      <div className="absolute inset-0 bg-black/60 backdrop-blur-sm" onClick={onClose} />
      <div className={`relative flex max-h-[88vh] w-full ${width} flex-col overflow-hidden rounded-2xl border shadow-2xl`}
        style={{ background: 'var(--panel)', borderColor: 'var(--border)' }}>
        <div className="flex shrink-0 items-center gap-2 border-b px-5 py-3.5" style={{ borderColor: 'var(--border)' }}>
          <span className="text-sm font-semibold" style={{ color: 'var(--text)' }}>{title}</span>
          {subtitle && <span className="truncate font-mono text-xs" style={{ color: 'var(--text-sub)' }}>{subtitle}</span>}
          <button onClick={onClose} className="ml-auto rounded p-1 transition hover:opacity-70" style={{ color: 'var(--text-dim)' }}><X className="h-4 w-4" /></button>
        </div>
        <div className="min-h-0 flex-1 overflow-y-scroll px-5 py-4">{children}</div>
        {footer && <div className="shrink-0 border-t px-5 py-3" style={{ borderColor: 'var(--border)' }}>{footer}</div>}
      </div>
    </div>
  )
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
type Tab = 'search' | 'overview' | 'knowledge' | 'config' | 'proxy-pool' | 'logs' | 'settings'

// 路由唯一来源：侧边栏点击写 URL、App 读 URL 都用这一份
const TAB_PATHS: Record<Tab, string> = {
  'search': '/search',
  'overview': '/overview',
  'knowledge': '/knowledge',
  'config': '/config',
  'proxy-pool': '/proxy-pool',
  'logs': '/logs',
  'settings': '/settings',
}
const PATH_TO_TAB: Record<string, Tab> = (() => {
  const m: Record<string, Tab> = { '/': 'search' }
  for (const k of Object.keys(TAB_PATHS) as Tab[]) m[TAB_PATHS[k]] = k
  return m
})()

function tabFromPath(path: string): Tab {
  const clean = path.length > 1 ? path.replace(/\/+$/, '') : path
  return PATH_TO_TAB[clean] || 'search'
}

const NAV: { id: Tab; label: string; desc: string; icon: React.ElementType } = {} as any

function Sidebar({ tab, setTab, open, setOpen, stats, collapsed, setCollapsed }: {
  tab: Tab; setTab: (t: Tab) => void; open: boolean; setOpen: (v: boolean) => void; stats: Status
  collapsed: boolean; setCollapsed: (v: boolean) => void
}) {
  const { t } = useTranslation()
  const nav: { id: Tab; label: string; desc: string; icon: React.ElementType }[] = [
    { id: 'search', label: t('nav.search'), desc: t('navDesc.search'), icon: Search },
    { id: 'overview', label: t('nav.overview'), desc: t('navDesc.overview'), icon: Activity },
    { id: 'knowledge', label: t('nav.knowledge'), desc: t('navDesc.knowledge'), icon: Database },
    { id: 'config', label: t('nav.config'), desc: t('navDesc.config'), icon: Layers },
    { id: 'proxy-pool', label: t('nav.proxyPool'), desc: t('navDesc.proxyPool'), icon: Globe },
    { id: 'logs', label: t('nav.logs'), desc: t('navDesc.logs'), icon: FileText },
    { id: 'settings', label: t('nav.settings'), desc: t('navDesc.settings'), icon: Settings },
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
        <nav className="flex-1 space-y-1 p-3 overflow-y-scroll sidebar-scroll">
          {nav.map(n => (
            <button key={n.id} onClick={() => {
              setTab(n.id)
              setOpen(false)
              // 点侧边栏 → URL 必须真的变
              const path = TAB_PATHS[n.id]
              if (window.location.pathname !== path) {
                window.history.pushState({ tab: n.id }, '', path)
              }
            }} title={collapsed ? n.label : undefined}
              className={`group flex w-full items-center rounded-xl py-2.5 text-left transition ${collapsed && !open ? 'justify-center px-0' : 'gap-3 px-3'}`}
              style={{ background: tab === n.id ? 'rgba(16,185,129,.1)' : 'transparent', color: tab === n.id ? '#10b981' : 'var(--text-sub)' }}>
              <n.icon className="h-[18px] w-[18px] shrink-0" />
              {(!collapsed || open) && <div className="min-w-0 flex-1">
                <div className="font-medium" style={{ fontSize: 'clamp(12px, 2vw, 14px)' }}>{n.label}</div>
              </div>}
              {(!collapsed || open) && tab === n.id && <ChevronRight className="h-4 w-4" />}
            </button>
          ))}
        </nav>
      </aside>
    </>
  )
}

function Header({ tab, onMenu, onRefresh, refreshing, collapsed, onCollapse }: {
  tab: Tab; onMenu: () => void; onRefresh: () => void; refreshing: boolean
  collapsed: boolean; onCollapse: () => void
}) {
  const { t } = useTranslation()
  const navMap: Record<Tab, string> = { search: t('nav.search'), overview: t('nav.overview'), knowledge: t('nav.knowledge'), config: t('nav.config'), 'proxy-pool': t('nav.proxyPool'), logs: t('nav.logs'), settings: t('nav.settings') }
  const descMap: Record<Tab, string> = { search: t('navDesc.search'), overview: t('navDesc.overview'), knowledge: t('navDesc.knowledge'), config: t('navDesc.config'), 'proxy-pool': t('navDesc.proxyPool'), logs: t('navDesc.logs'), settings: t('navDesc.settings') }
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
  useEffect(() => { api.config.get().then((c: any) => setProviders(Object.keys(c.templates ?? {}))).catch(() => {}) }, [])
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
  const it = t('import', { returnObjects: true }) as any
  const [q, setQ] = useState(''); const [res, setRes] = useState<any>(null); const [loading, setLoading] = useState(false)
  const [stats, setStats] = useState<Status>({})
  const [text, setText] = useState('')
  const [file, setFile] = useState<File | null>(null)
  const [iloading, setIloading] = useState(false)
  const [imsg, setImsg] = useState<{ ok: boolean; text: string } | null>(null)
  useEffect(() => { api.status().then(setStats).catch(() => {}) }, [])
  const run = async (e?: React.FormEvent) => { e?.preventDefault(); setLoading(true); try { setRes(await api.knowledge(q)) } catch { setRes({ results: [] }) } finally { setLoading(false) } }
  const importRun = async () => {
    let items: any[] = null
    if (file) {
      const buf = await file.arrayBuffer()
      try { items = JSON.parse(new TextDecoder().decode(buf)) } catch { items = null }
    } else if (text.trim()) {
      try { items = JSON.parse(text) } catch { items = null }
    }
    if (!items || !Array.isArray(items)) { setImsg({ ok: false, text: t('import.fail', { err: '不是有效的 JSON 数组' }) }); return }
    setIloading(true); setImsg(null)
    try {
      const r = await api.import(items)
      setImsg({ ok: true, text: t('import.success', { n: r.imported }) })
      setText(''); setFile(null)
    } catch (err: any) { setImsg({ ok: false, text: t('import.fail', { err: err.message }) }) }
    finally { setIloading(false) }
  }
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

      {/* 侧导入（并入知识库） */}
      <Card className="p-6">
        <div className="mb-4 flex items-center gap-2 text-sm font-semibold" style={{ color: 'var(--text)' }}><Upload className="h-4 w-4" />{it.title}</div>
        <p className="mb-4 text-sm" style={{ color: 'var(--text-sub)' }}>{it.desc}</p>
        <div className="relative flex-1">
          <textarea value={text} onChange={e => { setText(e.target.value); setFile(null) }} placeholder={it.placeholder}
            className="w-full rounded-xl border py-4 pl-4 pr-4 text-sm outline-none" rows={12}
            style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
        </div>
        <div className="mt-4 flex items-center gap-3">
          <label className="flex items-center gap-2 cursor-pointer rounded-lg border px-3 py-2 text-xs" style={{ borderColor: 'var(--border)', color: 'var(--text-sub)', background: 'var(--panel-2)' }}>
            <input type="file" accept=".json" hidden onChange={e => { setFile(e.target.files?.[0] ?? null); if (e.target.files?.[0]) setText('') }} />
            <Paperclip className="h-3.5 w-3.5" />{it.fileLabel}
          </label>
          <button onClick={importRun} disabled={iloading || (!text.trim() && !file)}
            className="inline-flex items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-emerald-500 to-emerald-600 px-7 py-3.5 text-sm font-semibold text-white shadow-lg shadow-emerald-500/20 transition disabled:opacity-40">
            {iloading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Paperclip className="h-4 w-4" />}{iloading ? it.importing : it.importBtn}
          </button>
        </div>
        <div className="mt-3 p-3 rounded-lg text-xs" style={{ background: 'var(--border)' }}>{it.example}</div>
        {imsg && <Card className={`p-4 border rounded-lg ${imsg.ok ? 'border-emerald-500/30 bg-emerald-500/5 text-emerald-600' : 'border-red-500/30 bg-red-500/5 text-red-600'}`}>
          <div className="flex items-center gap-2">
            {imsg.ok ? <CheckCircle className="h-3 w-3" /> : <AlertCircle className="h-3 w-3" />}{imsg.text}
          </div>
        </Card>}
      </Card>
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
function fmtUptime(sec: number): string {
  if (!sec && sec !== 0) return '—'
  if (sec < 60) return `${sec}s`
  const m = Math.floor(sec / 60) % 60
  const h = Math.floor(sec / 3600) % 24
  const d = Math.floor(sec / 86400)
  if (d) return `${d}d ${h}h ${m}m`
  if (h) return `${h}h ${m}m`
  return `${m}m`
}

function DeployItem({ label, value, mono = true }: { label: string; value: React.ReactNode; mono?: boolean }) {
  return (
    <div className="rounded-lg border px-3 py-2" style={{ borderColor: 'var(--border)', background: 'var(--panel-2)' }}>
      <div className="text-[11px] uppercase tracking-wide" style={{ color: 'var(--text-dim)' }}>{label}</div>
      <div className="mt-0.5 break-all text-xs" style={{ color: 'var(--text)', fontFamily: mono ? 'monospace' : undefined }}>{value}</div>
    </div>
  )
}

function StatusPage({ stats, onRefresh }: { stats: Status; onRefresh: () => void }) {
  const { t } = useTranslation()
  const [svc, setSvc] = useState<any>(null)
  const [moliSt, setMoliSt] = useState<any>(null)
  const loadSvc = useCallback(() => {
    api.service.status().then(setSvc).catch(() => {})
    api.moli.status().then(setMoliSt).catch(() => {})
  }, [])
  useEffect(() => { loadSvc(); const x = setInterval(() => { onRefresh(); loadSvc() }, 15000); return () => clearInterval(x) }, [onRefresh, loadSvc])
  const health = stats.health ?? {}
  const cooling = Object.values(health).filter((h: any) => h.cooldown).length
  const totalSuccess = Object.values(health).reduce((sum: number, h: any) => sum + (h.success ?? 0), 0)
  const totalFailure = Object.values(health).reduce((sum: number, h: any) => sum + (h.failure ?? 0), 0)
  return (
    <div className="mx-auto max-w-5xl space-y-4">
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard icon={Layers} label={t('status.templates')} value={stats.templates ?? 0} color="#3b82f6" />
        <StatCard icon={Server} label={t('status.instances')} value={stats.instances ?? 0} color="#8b5cf6" />
        <StatCard icon={Database} label={t('status.memory')} value={stats.memory_count ?? 0} color="#10b981" />
        <StatCard icon={AlertCircle} label={t('status.cooling')} value={cooling} color={cooling ? '#f59e0b' : '#6b7280'} />
      </div>
      <Card className="p-5">
        <div className="mb-3 flex items-center gap-2 text-sm font-semibold" style={{ color: 'var(--text)' }}><Server className="h-4 w-4 text-emerald-400" />{t('status.deploy')}</div>
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <DeployItem label={t('status.uptime')} value={svc ? fmtUptime(svc.uptime_sec) : '—'} />
          <DeployItem label={t('status.version')} value={svc?.version || '—'} />
          <DeployItem label={t('status.pid')} value={svc?.pid ?? '—'} />
          <DeployItem label={t('status.listen')} value={svc?.listen || '—'} />
          <DeployItem label={t('status.cfgPath')} value={svc?.cfg_path || '—'} />
          <DeployItem label={t('status.logDir')} value={svc?.log_dir || '—'} />
          <DeployItem label={t('status.logLevel')} value={svc?.log_level || '—'} />
          <DeployItem label={t('status.go')} value={svc?.go_version || '—'} />
          <DeployItem label={t('status.moli')} value={moliSt?.ok ? (moliSt.version || '—') : (moliSt?.error ? t('status.moliMissing') : '—')} />
          <DeployItem label={t('status.moliMem')} value={moliSt?.rss_mb != null ? Math.round(moliSt.rss_mb) + 'MB' : (moliSt?.ok ? (moliSt.running ? '…' : t('status.moliIdle')) : '—')} />
        </div>
      </Card>
      <Card className="p-4 text-sm leading-relaxed" style={{ color: 'var(--text-dim)' }}>
        <div className="mb-2 flex items-center gap-2">
          <Info className="h-3.5 w-3.5" />{t('common.refresh')}
        </div>
        <p>{t('status.overview')}</p>
        <p>{t('status.success')} {totalSuccess} / {t('status.failure')} {totalFailure}</p>
        {cooling > 0 && <p>{t('status.coolingLeft')} {cooling} 个实例冷却中</p>}
      </Card>
    </div>
  )
}

// ---------- 供应商页 ----------
type ProviderPrefs = {
  density: 'compact' | 'normal' | 'relaxed'
  groupInstances: boolean
  expandTemplates: boolean
  expandInstances: boolean
  showCooldown: boolean
  showUpstream: boolean
  showDisabled: boolean
}

const DEFAULT_PREFS: ProviderPrefs = {
  density: 'normal',
  groupInstances: true,
  expandTemplates: true,
  expandInstances: false,
  showCooldown: true,
  showUpstream: true,
  showDisabled: true,
}

const DENSITY_PAD: Record<ProviderPrefs['density'], string> = {
  compact: 'px-3 py-2.5',
  normal: 'px-4 py-3',
  relaxed: 'px-5 py-4',
}

// 可折叠区块：受控 open，标题栏可点
function Section({ title, icon, count, open, onToggle, right, children }: {
  title: string; icon: React.ReactNode; count?: number | string; open: boolean
  onToggle: () => void; right?: React.ReactNode; children: React.ReactNode
}) {
  return (
    <div className="rounded-xl border overflow-hidden" style={{ borderColor: 'var(--border)', background: 'var(--panel)' }}>
      <div className="flex items-center gap-2 px-3 py-2.5">
        <button onClick={onToggle} className="flex flex-1 min-w-0 items-center gap-2 text-left">
          <ChevronDown className={`h-4 w-4 shrink-0 transition-transform ${open ? '' : '-rotate-90'}`} style={{ color: 'var(--text-dim)' }} />
          {icon}
          <span className="truncate text-sm font-semibold" style={{ color: 'var(--text)' }}>{title}</span>
          {count !== undefined && <span className="shrink-0 text-xs font-mono" style={{ color: 'var(--text-dim)' }}>{count}</span>}
        </button>
        {right}
      </div>
      {open && <div style={{ borderColor: 'var(--border)' }} className="border-t">{children}</div>}
    </div>
  )
}

function ProviderPrefsPanel({ prefs, setPrefs, onClose }: {
  prefs: ProviderPrefs; setPrefs: (p: ProviderPrefs) => void; onClose: () => void
}) {
  const { t } = useTranslation()
  const toggle = (k: keyof ProviderPrefs) => setPrefs({ ...prefs, [k]: !prefs[k] })
  const rows: { key: keyof ProviderPrefs; label: string }[] = [
    { key: 'groupInstances', label: t('config.prefGroupInstances') },
    { key: 'expandTemplates', label: t('config.prefExpandTemplates') },
    { key: 'expandInstances', label: t('config.prefExpandInstances') },
    { key: 'showCooldown', label: t('config.prefShowCooldown') },
    { key: 'showUpstream', label: t('config.prefShowUpstream') },
    { key: 'showDisabled', label: t('config.prefShowDisabled') },
  ]
  return (
    <>
      <div className="fixed inset-0 z-40 bg-black/50" onClick={onClose} />
      <div className="fixed inset-y-0 right-0 z-50 w-full max-w-sm overflow-y-scroll border-l shadow-2xl"
        style={{ background: 'var(--panel)', borderColor: 'var(--border)' }}>
        <div className="sticky top-0 flex items-center gap-2 border-b px-5 py-4" style={{ background: 'var(--panel)', borderColor: 'var(--border)' }}>
          <SlidersHorizontal className="h-4 w-4" style={{ color: 'var(--text-sub)' }} />
          <span className="text-sm font-semibold" style={{ color: 'var(--text)' }}>{t('config.prefsTitle')}</span>
          <button onClick={onClose} className="ml-auto rounded p-1 hover:opacity-70" style={{ color: 'var(--text-sub)' }}><X className="h-4 w-4" /></button>
        </div>
        <div className="space-y-5 p-5">
          <div>
            <div className="mb-2 text-xs font-medium uppercase tracking-wider" style={{ color: 'var(--text-dim)' }}>{t('config.prefDensity')}</div>
            <div className="grid grid-cols-3 gap-1 rounded-lg p-1" style={{ background: 'var(--panel-2)' }}>
              {(['compact', 'normal', 'relaxed'] as const).map(d => (
                <button key={d} onClick={() => setPrefs({ ...prefs, density: d })}
                  className="rounded-md px-2 py-1.5 text-xs transition"
                  style={{
                    background: prefs.density === d ? 'var(--panel)' : 'transparent',
                    color: prefs.density === d ? 'var(--text)' : 'var(--text-dim)',
                    fontWeight: prefs.density === d ? 600 : 400,
                  }}>{t('config.density' + d[0].toUpperCase() + d.slice(1))}</button>
              ))}
            </div>
          </div>
          <div className="space-y-1">
            {rows.map(r => (
              <label key={r.key} className="flex cursor-pointer items-center gap-3 rounded-lg px-2 py-2 hover:bg-black/5">
                <span className="flex-1 text-sm" style={{ color: 'var(--text-sub)' }}>{r.label}</span>
                <input type="checkbox" checked={!!prefs[r.key]} onChange={() => toggle(r.key)}
                  className="h-4 w-4 cursor-pointer accent-emerald-500" />
              </label>
            ))}
          </div>
          <button onClick={() => setPrefs({ ...DEFAULT_PREFS })}
            className="flex w-full items-center justify-center gap-2 rounded-lg border px-4 py-2 text-sm outline-none transition"
            style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text-sub)' }}>
            <RotateCcw className="h-3.5 w-3.5" />{t('config.prefReset')}
          </button>
        </div>
      </div>
    </>
  )
}

function ConfigPage() {
  const { t } = useTranslation()
  const [cfg, setCfg] = useState<any>(null)
  const [saving, setSaving] = useState(false)
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null)
  // 实例表单状态
  const [showInstanceForm, setShowInstanceForm] = useState(false)
  const [editingInstance, setEditingInstance] = useState<string | null>(null)
  const [instForm, setInstForm] = useState<any>({ id: '', template: '', name: '', enabled: true, apiKey: '', proxyPool: '', proxy: '', ipFamily: '', noProxy: '', weight: '', extra: {} })
  // Moli（无头浏览器，CLI 一次性 fetch）检测
  const [moliBusy, setMoliBusy] = useState(false)
  const [moliRes, setMoliRes] = useState<any>(null)
  // SearXNG 聚合实例（searx.space 注册表 + 每站推荐访问方式 + 单站测试）
  const [sxAgg, setSxAgg] = useState<any>(null)
  const [sxBusy, setSxBusy] = useState(false)
  const [sxTest, setSxTest] = useState<Record<string, any>>({})
  const [sxFilter, setSxFilter] = useState('')
  const loadSxAgg = useCallback(async () => {
    setSxBusy(true)
    try { setSxAgg(await api.searxng.instances()) } catch { /* ignore */ } finally { setSxBusy(false) }
  }, [])
  useEffect(() => { loadSxAgg() }, [loadSxAgg])
  const testSx = async (u: string, mode: string) => {
    setSxTest((p) => ({ ...p, [u]: { busy: true } }))
    try {
      const res = await api.searxng.test(u, mode)
      setSxTest((p) => ({ ...p, [u]: res }))
    } catch (e: any) {
      setSxTest((p) => ({ ...p, [u]: { ok: false, detail: String(e) } }))
    }
  }
  const isMoliTpl = instForm.template.endsWith('-moli')
  const testMoli = async () => {
    setMoliBusy(true); setMoliRes(null)
    try {
      setMoliRes(await api.moli.status(instForm.extra?.moli_bin || undefined))
    } catch (e: any) {
      setMoliRes({ ok: false, error: String(e) })
    } finally {
      setMoliBusy(false)
    }
  }
  // 视图状态
  const [filter, setFilter] = useState('')
  const [sortBy, setSortBy] = useState<'name' | 'kind' | 'status'>('name')
  const [showPrefs, setShowPrefs] = useState(false)
  const [prefs, setPrefs] = useState<ProviderPrefs>(() => {
    try {
      const raw = localStorage.getItem('provider_page_prefs')
      return raw ? { ...DEFAULT_PREFS, ...JSON.parse(raw) } : DEFAULT_PREFS
    } catch { return DEFAULT_PREFS }
  })
  const [tplOpen, setTplOpen] = useState<Record<string, boolean>>({})
  const [grpOpen, setGrpOpen] = useState<Record<string, boolean>>({})
  const [rowOpen, setRowOpen] = useState<Record<string, boolean>>({})
  // 模板（供应商）编辑：每个供应商自己的冷却时长等
  const [editingTpl, setEditingTpl] = useState<string | null>(null)
  const [tplForm, setTplForm] = useState({ label: '', upstream: '', kind: 'api', cooldownSec: '0', enabled: true, noAuth: false, help: '' })

  useEffect(() => { localStorage.setItem('provider_page_prefs', JSON.stringify(prefs)) }, [prefs])
  useEffect(() => { setTplOpen(prev => ({ ...prev, scrape: prefs.expandTemplates, api: prefs.expandTemplates })) }, [prefs.expandTemplates])

  useEffect(() => { api.config.get().then(setCfg).catch(() => {}) }, [])
  const templates = cfg?.templates ?? {}
  const instances: any[] = cfg?.instances ?? []
  const pools: any = cfg?.proxyPools ?? {}
  const [instancesState, setInstancesState] = useState<any[]>(instances)
  useEffect(() => { if (cfg) setInstancesState(cfg.instances ?? []) }, [cfg])

  // 实例操作
  const addInstance = () => { setEditingInstance(null); setInstForm({ id: '', template: '', name: '', enabled: true, apiKey: '', proxyPool: '', proxy: '', ipFamily: '', noProxy: '', weight: '', extra: {} }); setShowInstanceForm(true) }
  const editInstance = (id: string) => { const inst = instancesState.find((i: any) => i.id === id); if (inst) { setEditingInstance(id); setInstForm({ id: inst.id, template: inst.template, name: inst.name, enabled: inst.enabled !== false, apiKey: inst.apiKey || '', proxyPool: inst.proxyPool || '', proxy: inst.proxy || '', ipFamily: inst.ipFamily || '', noProxy: inst.noProxy || '', weight: String(inst.weight || ''), extra: inst.extra || {} }); setShowInstanceForm(true) } }
  const deleteInstance = (id: string) => { if (!window.confirm(t('config.confirmDelete'))) return; persistInstances(instancesState.filter((i: any) => i.id !== id)) }

  // 所有实例变更立即落盘：先算好 next，再带着 next 调 API（不能用 setState 的旧值）
  const persistInstances = async (next: any[]) => {
    setSaving(true); setMsg(null)
    try {
      const payload = { ...cfg, templates, instances: next, proxyPools: pools }
      await api.config.save(payload)
      setCfg(payload)
      setInstancesState(next)
      setMsg({ ok: true, text: t('config.saved') })
    } catch (err: any) { setMsg({ ok: false, text: t('config.saveFail', { err: err.message }) }) }
    finally { setSaving(false) }
  }

  // 模板（供应商）变更落盘：每个供应商可单独设冷却时长
  const persistTemplates = async (next: any) => {
    setSaving(true); setMsg(null)
    try {
      const payload = { ...cfg, templates: next, instances: instancesState, proxyPools: pools }
      await api.config.save(payload)
      setCfg(payload)
      setMsg({ ok: true, text: t('config.saved') })
    } catch (err: any) { setMsg({ ok: false, text: t('config.saveFail', { err: err.message }) }) }
    finally { setSaving(false) }
  }

  const openTplEditor = (name: string) => {
    const tp = templates[name]
    if (!tp) return
    setEditingTpl(name)
    setTplForm({
      label: tp.label || '',
      upstream: tp.upstream || '',
      kind: tp.kind || 'api',
      cooldownSec: String(Math.round((tp.cooldownMs || 0) / 1000)),
      enabled: tp.enabled !== false,
      noAuth: !!tp.noAuth,
      help: tp.help || '',
    })
  }

  const saveTpl = () => {
    if (!editingTpl) return
    const sec = Math.max(0, Number(tplForm.cooldownSec) || 0)
    const next = {
      ...templates,
      [editingTpl]: {
        ...templates[editingTpl],
        label: tplForm.label,
        upstream: tplForm.upstream,
        kind: tplForm.kind,
        cooldownMs: sec * 1000,
        enabled: tplForm.enabled,
        noAuth: tplForm.noAuth,
        help: tplForm.help,
      },
    }
    setEditingTpl(null)
    persistTemplates(next)
  }

  const saveInstance = () => {
    const next = [...instancesState]
    if (editingInstance) {
      const idx = next.findIndex((i: any) => i.id === editingInstance)
      if (idx >= 0) next[idx] = { id: editingInstance, template: instForm.template, name: instForm.name, enabled: instForm.enabled, apiKey: instForm.apiKey, proxyPool: instForm.proxyPool, proxy: instForm.proxy, ipFamily: instForm.ipFamily, noProxy: instForm.noProxy, weight: Number(instForm.weight) || 0, extra: instForm.extra || {} }
    } else {
      next.push({ id: instForm.id || `inst-${Date.now()}`, template: instForm.template, name: instForm.name, enabled: instForm.enabled, apiKey: instForm.apiKey, proxyPool: instForm.proxyPool, proxy: instForm.proxy, ipFamily: instForm.ipFamily, noProxy: instForm.noProxy, weight: Number(instForm.weight) || 0, extra: instForm.extra || {} })
    }
    setShowInstanceForm(false)
    persistInstances(next)
  }

  const pad = DENSITY_PAD[prefs.density]
  const q = filter.trim().toLowerCase()
  const match = (...fields: any[]) => !q || fields.some(f => String(f ?? '').toLowerCase().includes(q))

  let templateList = (Object.entries(templates) as [string, any][])
    .filter(([name, tp]) => match(name, tp.label, tp.type, tp.help))
  const instancesFiltered = instancesState.filter(i => match(i.id, i.name, i.template))

  const kindOf = (tp: any) => (tp?.kind || 'api') as 'scrape' | 'api' | 'moli'
  if (sortBy === 'kind') templateList = [...templateList].sort((a, b) => kindOf(a[1]).localeCompare(kindOf(b[1])) || a[0].localeCompare(b[0]))
  else if (sortBy === 'status') templateList = [...templateList].sort((a, b) => Number(!!a[1].noAuth) - Number(!!b[1].noAuth) || a[0].localeCompare(b[0]))
  else templateList = [...templateList].sort((a, b) => a[0].localeCompare(b[0]))

  // 注意：必须在 templateList 声明之后计算（此前放在前面会触发 TDZ ReferenceError，配置页白屏）
  const tplFields: any[] = (templateList.find(([tn]) => tn === instForm.template)?.[1] as any)?.fields || []

  const visibleInstances = prefs.showDisabled ? instancesFiltered : instancesFiltered.filter(i => i.enabled !== false)
  const groups = new Map<string, any[]>()
  for (const i of visibleInstances) {
    const k = i.template || '—'
    if (!groups.has(k)) groups.set(k, [])
    groups.get(k)!.push(i)
  }
  const groupList = [...groups.entries()].sort((a, b) => a[0].localeCompare(b[0]))

  const editingInstLabel = () => {
    if (!editingInstance) return ''
    const inst = instancesState.find((i: any) => i.id === editingInstance)
    return inst ? (inst.name || inst.id) : editingInstance
  }


  const instRow = (inst: any) => {
    const open = !!rowOpen[inst.id]
    const masked = inst.apiKey ? (inst.apiKey.length > 6 ? '••••••' + inst.apiKey.slice(-4) : '••••') : '—'
    return (
      <div key={inst.id}>
        <div className={'flex items-center gap-2 ' + pad} style={{ background: 'var(--panel)' }}>
          <button onClick={() => setRowOpen({ ...rowOpen, [inst.id]: !open })} className="flex min-w-0 flex-1 items-center gap-2 text-left">
            <ChevronDown className={`h-3.5 w-3.5 shrink-0 transition-transform ${open ? '' : '-rotate-90'}`} style={{ color: 'var(--text-dim)' }} />
            <span className="truncate font-mono text-sm" style={{ color: 'var(--text)' }}>{inst.id}</span>
            <span className="truncate text-xs" style={{ color: 'var(--text-sub)' }}>{inst.name || '—'}</span>
          </button>
          <div className="flex shrink-0 items-center gap-1.5">
            {inst.proxyPool ? <Badge tone="blue">{inst.proxyPool}</Badge> : <Badge>{t('config.direct')}</Badge>}
            {inst.enabled !== false ? <Badge tone="green">{t('config.active')}</Badge> : <Badge tone="red">{t('config.inactive')}</Badge>}
            <button onClick={() => editInstance(inst.id)} className="rounded border px-2 py-1 text-[11px] outline-none transition" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text-sub)' }}>{t('config.edit')}</button>
            <button onClick={() => deleteInstance(inst.id)} className="rounded border px-2 py-1 text-[11px] outline-none text-red-500 transition" style={{ borderColor: 'var(--border)' }}>{t('config.delete')}</button>
          </div>
        </div>
        {open && (
          <div className={'grid gap-x-4 gap-y-1.5 border-t text-xs ' + pad} style={{ background: 'var(--panel-2)', borderColor: 'var(--border)' }}>
            <div className="flex gap-2"><span style={{ color: 'var(--text-dim)' }}>{t('config.template')}</span><span className="font-mono" style={{ color: 'var(--text-sub)' }}>{inst.template}</span></div>
            <div className="flex gap-2"><span style={{ color: 'var(--text-dim)' }}>{t('config.apiKey')}</span><span className="font-mono" style={{ color: 'var(--text-sub)' }}>{masked}</span></div>
            <div className="flex gap-2"><span style={{ color: 'var(--text-dim)' }}>{t('config.proxy')}</span><span className="font-mono break-all" style={{ color: 'var(--text-sub)' }}>{inst.proxy || '—'}</span></div>
            <div className="flex gap-2"><span style={{ color: 'var(--text-dim)' }}>{t('config.ipFamily')}</span><span className="font-mono" style={{ color: 'var(--text-sub)' }}>{inst.ipFamily || '—'}</span></div>
            <div className="flex gap-2"><span style={{ color: 'var(--text-dim)' }}>{t('config.weight')}</span><span className="font-mono" style={{ color: 'var(--text-sub)' }}>{inst.weight || 0}</span></div>
            <div className="flex gap-2"><span style={{ color: 'var(--text-dim)' }}>{t('config.noProxy')}</span><span className="font-mono break-all" style={{ color: 'var(--text-sub)' }}>{inst.noProxy || '—'}</span></div>
          </div>
        )}
      </div>
    )
  }

  return (
    <div className="mx-auto max-w-5xl space-y-4">
      {/* 页面头 + 自定义 */}
      <div className="flex flex-wrap items-center gap-3">
        <h1 className="text-lg font-semibold" style={{ color: 'var(--text)' }}>{t('config.title')}</h1>
        <span className="text-xs font-mono" style={{ color: 'var(--text-dim)' }}>{Object.keys(templates).length} · {instancesState.length}</span>
        <button onClick={() => setShowPrefs(true)}
          className="ml-auto inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs outline-none transition"
          style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text-sub)' }}>
          <SlidersHorizontal className="h-3.5 w-3.5" />{t('config.prefsBtn')}
        </button>
      </div>

      {/* 工具条 */}
      <div className="flex flex-wrap items-center gap-2 rounded-xl border px-3 py-2" style={{ background: 'var(--panel)', borderColor: 'var(--border)' }}>
        <div className="relative min-w-0 flex-1">
          <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2" style={{ color: 'var(--text-dim)' }} />
          <input value={filter} onChange={e => setFilter(e.target.value)} placeholder={t('config.filterPlaceholder')}
            className="w-full rounded-lg border py-2 pl-9 pr-3 text-sm outline-none transition focus:border-emerald-500/40"
            style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
        </div>
        <select value={sortBy} onChange={e => setSortBy(e.target.value as any)}
          className="rounded-lg border px-3 py-2 text-xs outline-none"
          style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text-sub)' }}>
          <option value="name">{t('config.sortName')}</option>
          <option value="kind">{t('config.sortKind')}</option>
          <option value="status">{t('config.sortStatus')}</option>
        </select>
        <button onClick={addInstance}
          className="inline-flex items-center gap-1.5 rounded-lg px-3 py-2 text-xs font-medium text-white transition"
          style={{ background: 'var(--accent)' }}>
          <Server className="h-3.5 w-3.5" />{t('config.addInstance')}
        </button>
      </div>

      {/* 供应商模板 */}
      <Section title={t('config.templatesTitle')} icon={<Layers className="h-4 w-4 text-blue-400" />}
        count={templateList.length} open={tplOpen.__all !== false} onToggle={() => setTplOpen({ ...tplOpen, __all: tplOpen.__all === false })}>
        <div className="divide-y" style={{ borderColor: 'var(--border)' }}>
          {(['scrape', 'moli', 'api'] as const).map(kind => {
            const list = templateList.filter(([, tp]) => kindOf(tp) === kind)
            if (list.length === 0) return null
            const isScrape = kind === 'scrape'
            const isMoli = kind === 'moli'
            const Icon = isScrape ? Globe : isMoli ? MonitorIcon : Zap
            const titleKey = isScrape ? 'config.scrapeTitle' : isMoli ? 'config.moliTitle' : 'config.apiTitle'
            const open = tplOpen[kind] !== false
            return (
              <div key={kind}>
                <button onClick={() => setTplOpen({ ...tplOpen, [kind]: !open })}
                  className="flex w-full items-center gap-2 px-4 py-2.5 text-left">
                  <ChevronDown className={`h-3.5 w-3.5 transition-transform ${open ? '' : '-rotate-90'}`} style={{ color: 'var(--text-dim)' }} />
                  <div className={`rounded p-1 ${isScrape ? 'bg-blue-500/10 text-blue-400' : isMoli ? 'bg-cyan-500/10 text-cyan-400' : 'bg-emerald-500/10 text-emerald-400'}`}><Icon className="h-3.5 w-3.5" /></div>
                  <span className="text-xs font-semibold" style={{ color: 'var(--text-sub)' }}>{t(titleKey)}</span>
                  <span className="ml-auto text-xs font-mono" style={{ color: 'var(--text-dim)' }}>{list.length}</span>
                </button>
                {open && (
                  <div className="grid gap-px sm:grid-cols-2 lg:grid-cols-3" style={{ background: 'var(--border)' }}>
                    {list.map(([name, tp]) => (
                      <div key={name} className={pad} style={{ background: 'var(--panel-2)' }}>
                        <div className="flex items-center gap-1.5">
                          <span className="truncate font-mono text-sm font-medium" style={{ color: 'var(--text)' }}>{name}</span>
                          {tp.noAuth ? <Badge tone="green">{t('config.noKey')}</Badge> : <Badge tone="amber">{t('config.needKey')}</Badge>}
                          {tp.enabled === false && <Badge tone="red">{t('config.inactive')}</Badge>}
                          <button onClick={() => openTplEditor(name)} title={t('config.tplEdit')}
                            className="ml-auto rounded p-1 transition hover:opacity-70" style={{ color: 'var(--text-dim)' }}>
                            <Settings className="h-3.5 w-3.5" />
                          </button>
                        </div>
                        <div className="mt-0.5 truncate text-xs" style={{ color: 'var(--text-sub)' }}>{tp.label || tp.type}</div>
                        {(prefs.showUpstream || prefs.showCooldown) && (
                          <div className="mt-1.5 flex flex-wrap items-center gap-1 text-[11px]" style={{ color: 'var(--text-dim)' }}>
                            {prefs.showUpstream && tp.upstream && <span className="truncate font-mono">{tp.upstream}</span>}
                            {prefs.showCooldown && (
                              <Badge tone={tp.cooldownMs ? 'amber' : 'gray'}>
                                {tp.cooldownMs ? `${t('config.cooldown')} ${tp.cooldownMs >= 3600000 ? `${tp.cooldownMs / 3600000}h` : `${tp.cooldownMs / 1000}s`}` : t('config.defaultCooldown')}
                              </Badge>
                            )}
                          </div>
                        )}
                      </div>
                    ))}
                  </div>
                )}
              </div>
            )
          })}
          {templateList.length === 0 && <div className="p-6 text-center text-xs" style={{ color: 'var(--text-dim)' }}>{t('config.noMatch')}</div>}
        </div>
      </Section>

      {/* SearXNG 聚合实例：来自 searx.space 注册表，标注每站推荐访问方式，可逐站测试 */}
      <Section title={t('config.sxAggTitle')} icon={<Globe className="h-4 w-4 text-cyan-400" />}
        count={sxAgg?.count ?? '—'} open={tplOpen.__sxagg !== false}
        onToggle={() => setTplOpen({ ...tplOpen, __sxagg: tplOpen.__sxagg === false })}
        right={
          <button onClick={loadSxAgg} disabled={sxBusy}
            className="rounded border px-2 py-1 text-[11px] outline-none transition disabled:opacity-40"
            style={{ borderColor: 'var(--border)', color: 'var(--text-sub)' }}>
            {sxBusy ? '…' : t('common.refresh')}
          </button>
        }>
        <div className="space-y-2 p-3">
          <p className="text-[11px] leading-relaxed" style={{ color: 'var(--text-dim)' }}>{t('config.sxAggDesc')}</p>
          <div className="flex items-center gap-2">
            <input value={sxFilter} onChange={e => setSxFilter(e.target.value)} placeholder={t('config.sxAggFilter')}
              className="flex-1 rounded border px-2.5 py-1.5 text-xs outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
          </div>
          <div className="max-h-96 overflow-y-auto divide-y" style={{ borderColor: 'var(--border)' }}>
            {(sxAgg?.instances || []).filter((i: any) => !sxFilter || (i.url + (i.note || '')).toLowerCase().includes(sxFilter.toLowerCase())).map((i: any) => {
              const tr = sxTest[i.url]
              const mode = i.mode || 'direct'
              return (
                <div key={i.url} className="flex flex-wrap items-center gap-2 py-1.5 text-xs">
                  <span className="truncate font-mono" style={{ color: 'var(--text)' }}>{i.url.replace(/^https?:\/\//, '')}</span>
                  {i.grade && <Badge tone={i.grade === 'A+' ? 'green' : i.grade === 'A' ? 'blue' : 'gray'}>{i.grade}</Badge>}
                  <Badge tone={mode === 'ech+moli' ? 'blue' : mode === 'mihomo' ? 'amber' : 'gray'}>{mode}</Badge>
                  {i.note && <span className="truncate text-[11px]" style={{ color: 'var(--text-dim)' }}>{i.note}</span>}
                  <div className="ml-auto flex items-center gap-1.5">
                    {tr && (
                      <span className="text-[11px]" style={{ color: tr.ok ? 'var(--text-sub)' : 'var(--text-dim)' }}>
                        {tr.busy ? '…' : tr.ok ? `${tr.results} ✓ ${tr.elapsed_ms}ms` : (tr.detail || '✗').slice(0, 40)}
                      </span>
                    )}
                    <button onClick={() => testSx(i.url, mode)} disabled={tr?.busy}
                      className="rounded border px-2 py-1 text-[11px] outline-none transition disabled:opacity-40"
                      style={{ borderColor: 'var(--border)', color: 'var(--text-sub)' }}>
                      {tr?.busy ? '…' : t('config.sxTest')}
                    </button>
                  </div>
                </div>
              )
            })}
            {sxAgg && sxAgg.instances?.length === 0 && (
              <div className="py-4 text-center text-xs" style={{ color: 'var(--text-dim)' }}>{t('config.sxAggEmpty')}</div>
            )}
          </div>
        </div>
      </Section>

      {/* 供应商编辑弹窗：每个供应商自己的冷却时长 */}
      {editingTpl && (
        <Modal open title={t('config.tplEdit')} subtitle={editingTpl} onClose={() => setEditingTpl(null)} width="max-w-lg" footer={
          <div className="flex gap-2">
            <button onClick={() => setEditingTpl(null)} className="flex-1 rounded-lg border px-4 py-2 text-sm outline-none transition" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}>{t('config.cancel')}</button>
            <button onClick={saveTpl} disabled={saving} className="flex-1 rounded-lg bg-gradient-to-r from-emerald-500 to-emerald-600 px-4 py-2 text-sm font-medium text-white transition disabled:opacity-40">{t('config.saveTpl')}</button>
          </div>
        }>
          <div className="space-y-4">
            {/* 冷却时长 —— 本供应商专属 */}
            <div className="rounded-lg border p-3" style={{ borderColor: 'var(--border)', background: 'var(--panel-2)' }}>
              <div className="mb-1 flex items-center gap-2">
                <Clock className="h-3.5 w-3.5 text-amber-400" />
                <span className="text-xs font-semibold" style={{ color: 'var(--text)' }}>{t('config.tplCooldown')}</span>
                <span className="ml-auto text-[11px]" style={{ color: 'var(--text-dim)' }}>
                  {t('config.globalNow')} {(cfg?.cooldownMs ?? 0) / 1000}s
                </span>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <input type="number" min={0} value={tplForm.cooldownSec}
                  onChange={e => setTplForm({ ...tplForm, cooldownSec: e.target.value })}
                  className="w-24 rounded border px-3 py-2 text-sm outline-none"
                  style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }} />
                <span className="text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.cooldownSec')}</span>
                {[[0, t('config.followGlobal')], [30, '30s'], [60, '1m'], [300, '5m'], [1800, '30m'], [3600, '1h']].map(([v, label]: any) => (
                  <button key={v} onClick={() => setTplForm({ ...tplForm, cooldownSec: String(v) })}
                    className="rounded border px-2 py-1 text-[11px] outline-none transition"
                    style={{
                      background: Number(tplForm.cooldownSec) === v ? 'var(--panel)' : 'transparent',
                      borderColor: 'var(--border)',
                      color: Number(tplForm.cooldownSec) === v ? 'var(--text)' : 'var(--text-dim)',
                    }}>{label}</button>
                ))}
              </div>
              <div className="mt-1.5 text-[11px]" style={{ color: 'var(--text-dim)' }}>{t('config.escalationHint')}</div>
            </div>

            <div className="grid gap-3 sm:grid-cols-2">
              <div className="space-y-2">
                <label className="flex items-center gap-1 text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.tplLabel')}</label>
                <input value={tplForm.label} onChange={e => setTplForm({ ...tplForm, label: e.target.value })}
                  className="w-full rounded border px-3 py-2 text-sm outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
              </div>
              <div className="space-y-2">
                <label className="flex items-center gap-1 text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.tplUpstream')}</label>
                <input value={tplForm.upstream} onChange={e => setTplForm({ ...tplForm, upstream: e.target.value })}
                  className="w-full rounded border px-3 py-2 text-sm outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
              </div>
              <div className="space-y-2">
                <label className="flex items-center gap-1 text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.tplKind')}</label>
                <select value={tplForm.kind} onChange={e => setTplForm({ ...tplForm, kind: e.target.value })}
                  className="w-full rounded border px-3 py-2 text-sm outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}>
                  <option value="scrape">{t('config.kindScrape')}</option>
                  <option value="api">{t('config.kindApi')}</option>
                </select>
              </div>
              <div className="space-y-2">
                <label className="flex items-center gap-1 text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.tplHelp')}</label>
                <input value={tplForm.help} onChange={e => setTplForm({ ...tplForm, help: e.target.value })}
                  className="w-full rounded border px-3 py-2 text-sm outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-4">
              <label className="flex cursor-pointer items-center gap-2 text-xs" style={{ color: 'var(--text-sub)' }}>
                <input type="checkbox" checked={tplForm.enabled} onChange={e => setTplForm({ ...tplForm, enabled: e.target.checked })}
                  className="h-3.5 w-3.5 cursor-pointer accent-emerald-500" />
                {t('config.tplEnabled')}
              </label>
              <label className="flex cursor-pointer items-center gap-2 text-xs" style={{ color: 'var(--text-sub)' }}>
                <input type="checkbox" checked={tplForm.noAuth} onChange={e => setTplForm({ ...tplForm, noAuth: e.target.checked })}
                  className="h-3.5 w-3.5 cursor-pointer accent-emerald-500" />
                {t('config.tplNoAuth')}
              </label>
            </div>
          </div>
        </Modal>
      )}

      {/* 实例 */}
      <Section title={t('config.instancesTitle')} icon={<Server className="h-4 w-4 text-violet-400" />}
        count={visibleInstances.length} open={tplOpen.__inst !== false} onToggle={() => setTplOpen({ ...tplOpen, __inst: tplOpen.__inst === false })}>
        {showInstanceForm && (
          <Modal open title={editingInstance ? t('config.editInstance') : t('config.addInstance')} subtitle={editingInstLabel()} onClose={() => setShowInstanceForm(false)} width="max-w-lg" footer={
            <div className="flex gap-2">
              <button onClick={() => setShowInstanceForm(false)} className="flex-1 rounded-xl border px-4 py-2 text-sm font-medium outline-none transition" style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }}>{t('config.cancel')}</button>
              <button onClick={saveInstance} disabled={saving} className="flex-1 rounded-xl bg-gradient-to-r from-emerald-500 to-emerald-600 px-4 py-2 text-sm font-medium text-white transition disabled:opacity-40">{t('config.save')}</button>
            </div>
          }>
            <div className="grid gap-3 sm:grid-cols-2">
              <div className="space-y-2">
                <label className="flex items-center gap-1 text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.instanceId')}</label>
                <input value={instForm.id} onChange={e => setInstForm({ ...instForm, id: e.target.value })} disabled={!!editingInstance} className="w-full rounded border px-3 py-2 text-sm outline-none" style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }} />
              </div>
              <div className="space-y-2">
                <label className="flex items-center gap-1 text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.template')}</label>
                <select value={instForm.template} onChange={e => setInstForm({ ...instForm, template: e.target.value })} className="w-full rounded border px-3 py-2 text-sm outline-none" style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }}>
                  {templateList.map(([tname, tp]) => <option key={tname} value={tname}>{tname} ({tp.label || tp.type})</option>)}
                </select>
              </div>
              <div className="space-y-2">
                <label className="flex items-center gap-1 text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.instanceName')}</label>
                <input value={instForm.name} onChange={e => setInstForm({ ...instForm, name: e.target.value })} className="w-full rounded border px-3 py-2 text-sm outline-none" style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }} />
              </div>
              <div className="space-y-2">
                <label className="flex items-center gap-1 text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.apiKey')}</label>
                <input value={instForm.apiKey} onChange={e => setInstForm({ ...instForm, apiKey: e.target.value })} className="w-full rounded border px-3 py-2 text-sm outline-none" style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }} />
              </div>
              <div className="space-y-2">
                <label className="flex items-center gap-1 text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.pool')}</label>
                <select value={instForm.proxyPool} onChange={e => setInstForm({ ...instForm, proxyPool: e.target.value })} className="w-full rounded border px-3 py-2 text-sm outline-none" style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }}>
                  <option value="">{t('config.direct')}</option>
                  {Object.keys(pools).map((pid: string) => <option key={pid} value={pid}>{pid}</option>)}
                </select>
              </div>
              <div className="space-y-2">
                <label className="flex items-center gap-1 text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.proxy')}</label>
                <input value={instForm.proxy} onChange={e => setInstForm({ ...instForm, proxy: e.target.value })} className="w-full rounded border px-3 py-2 text-sm outline-none" style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }} />
              </div>
              <div className="space-y-2">
                <label className="flex items-center gap-1 text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.ipFamily')}</label>
                <input value={instForm.ipFamily} onChange={e => setInstForm({ ...instForm, ipFamily: e.target.value })} className="w-full rounded border px-3 py-2 text-sm outline-none" style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }} />
              </div>
              <div className="space-y-2">
                <label className="flex items-center gap-1 text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.weight')}</label>
                <input type="number" value={instForm.weight} onChange={e => setInstForm({ ...instForm, weight: e.target.value })} className="w-full rounded border px-3 py-2 text-sm outline-none" style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }} />
              </div>
              <div className="space-y-2">
                <label className="flex items-center gap-1 text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.enabled')}</label>
                <select value={instForm.enabled ? 'true' : 'false'} onChange={e => setInstForm({ ...instForm, enabled: e.target.value === 'true' })} className="w-full rounded border px-3 py-2 text-sm outline-none" style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }}>
                  <option value="true">{t('config.yes')}</option>
                  <option value="false">{t('config.no')}</option>
                </select>
              </div>
              {tplFields.length > 0 && (
                <div className="space-y-2 sm:col-span-2">
                  <label className="flex items-center gap-1 text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.moli.extra')}</label>
                  <div className="grid gap-3 sm:grid-cols-2">
                    {tplFields.map(f => (
                      <div key={f.key} className="space-y-1">
                        <label className="flex items-center gap-1 text-xs" style={{ color: 'var(--text-sub)' }}>{f.label}{f.required ? ' *' : ''}</label>
                        <input value={instForm.extra?.[f.key] || ''} onChange={e => setInstForm({ ...instForm, extra: { ...(instForm.extra || {}), [f.key]: e.target.value } })} className="w-full rounded border px-3 py-2 text-sm outline-none" style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }} />
                        {f.help && <p className="text-[11px]" style={{ color: 'var(--text-dim)' }}>{f.help}</p>}
                      </div>
                    ))}
                  </div>
                </div>
              )}
              {isMoliTpl && (
                <div className="space-y-2 rounded-xl border p-3 sm:col-span-2" style={{ borderColor: 'var(--border)', background: 'var(--panel)' }}>
                  <div className="flex flex-wrap items-center gap-2">
                    <button onClick={testMoli} disabled={moliBusy} className="rounded-lg bg-gradient-to-r from-cyan-500 to-sky-600 px-3 py-1.5 text-xs font-medium text-white transition disabled:opacity-40">
                      {moliBusy ? t('config.moli.checking') : t('config.moli.check')}
                    </button>
                    {moliRes && (
                      <span className="text-xs font-mono" style={{ color: moliRes.ok ? 'var(--text)' : 'var(--danger, #ef4444)' }}>
                        {moliRes.ok
                          ? `${t('config.moli.ok')} ${moliRes.version || ''}${moliRes.running ? ` · ${t('config.moli.running')}${moliRes.rss_mb != null ? ' ' + Math.round(moliRes.rss_mb) + 'MB' : ''}` : ` · ${t('config.moli.idle')}`}`
                          : (moliRes.error || '…')}
                      </span>
                    )}
                  </div>
                  <p className="text-[11px] leading-relaxed" style={{ color: 'var(--text-dim)' }}>{t('config.moli.tutorial')}</p>
                  <pre className="overflow-x-auto rounded-lg p-2 font-mono text-[11px] leading-relaxed" style={{ background: 'var(--bg)', color: 'var(--text-sub)' }}>{t('config.moli.tutorialCmd')}</pre>
                </div>
              )}
            </div>
          </Modal>
        )}
        {prefs.groupInstances ? (
          <div className="divide-y" style={{ borderColor: 'var(--border)' }}>
            {groupList.map(([gname, list]) => {
              const open = grpOpen[gname] ?? prefs.expandInstances
              return (
                <div key={gname}>
                  <button onClick={() => setGrpOpen({ ...grpOpen, [gname]: !open })}
                    className="flex w-full items-center gap-2 px-4 py-2 text-left">
                    <ChevronDown className={`h-3.5 w-3.5 transition-transform ${open ? '' : '-rotate-90'}`} style={{ color: 'var(--text-dim)' }} />
                    <span className="font-mono text-xs" style={{ color: 'var(--text-sub)' }}>{gname}</span>
                    <span className="text-[11px]" style={{ color: 'var(--text-dim)' }}>{list.length}</span>
                  </button>
                  {open && <div className="divide-y" style={{ borderColor: 'var(--border)' }}>{list.map(instRow)}</div>}
                </div>
              )
            })}
            {groupList.length === 0 && <div className="p-6 text-center text-xs" style={{ color: 'var(--text-dim)' }}>{t('config.noInstances')}</div>}
          </div>
        ) : (
          <div className="divide-y" style={{ borderColor: 'var(--border)' }}>
            {visibleInstances.map(instRow)}
            {visibleInstances.length === 0 && <div className="p-6 text-center text-xs" style={{ color: 'var(--text-dim)' }}>{t('config.noInstances')}</div>}
          </div>
        )}
      </Section>

      {msg && (
        <div className={`flex items-center gap-2 rounded-xl border px-4 py-3 text-sm ${msg.ok ? 'border-emerald-500/30 bg-emerald-500/5 text-emerald-600' : 'border-red-500/30 bg-red-500/5 text-red-600'}`}>
          {msg.ok ? <CheckCircle className="h-3.5 w-3.5" /> : <AlertCircle className="h-3.5 w-3.5" />}{msg.text}
        </div>
      )}

      {showPrefs && <ProviderPrefsPanel prefs={prefs} setPrefs={setPrefs} onClose={() => setShowPrefs(false)} />}
    </div>
  )
}

// ---------- 代理池页 ----------
function logLevelColor(lv: string): string {
  switch (lv) {
    case 'error': return 'text-red-400'
    case 'warn': return 'text-amber-400'
    case 'info': return 'text-sky-400'
    default: return 'text-gray-500'
  }
}

// ---------- 日志页：服务操作（重载/重启）+ JSONL 日志查看 ----------
function LogPage() {
  const { t } = useTranslation()
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null)
  const [svcBusy, setSvcBusy] = useState<string | null>(null)
  const [file, setFile] = useState('search')
  const [files, setFiles] = useState<string[]>(['search', 'system'])
  const [lines, setLines] = useState(200)
  const [level, setLevel] = useState('info')
  const [entries, setEntries] = useState<any[]>([])

  const load = useCallback(async (f = file, n = lines) => {
    try {
      const d = await api.logs.get(f, n)
      if (d.ok) {
        setEntries(d.lines || [])
        setFiles(d.files?.length ? d.files : ['search', 'system'])
        setLevel(d.level || 'info')
      }
    } catch { /* 服务未起 */ }
  }, [file, lines])
  useEffect(() => { load() }, [])

  const setLevelTo = async (lv: string) => {
    setLevel(lv)
    try {
      const d = await api.logs.post({ action: 'level', level: lv })
      if (!d.ok) setMsg({ ok: false, text: d.error || '失败' })
    } catch (e: any) { setMsg({ ok: false, text: e.message }) }
  }
  const clearLog = async () => {
    if (!window.confirm(t('logs.confirmClear'))) return
    try {
      const d = await api.logs.post({ action: 'clear', file })
      if (d.ok) { setEntries([]); setMsg({ ok: true, text: t('logs.cleared') }) }
      else setMsg({ ok: false, text: d.error || '失败' })
    } catch (e: any) { setMsg({ ok: false, text: e.message }) }
  }
  const doReload = async () => {
    setSvcBusy('reload'); setMsg(null)
    try {
      const d = await api.service.reload()
      setMsg(d.ok ? { ok: true, text: t('logs.reloaded') } : { ok: false, text: d.error || '失败' })
    } catch (e: any) { setMsg({ ok: false, text: e.message }) } finally { setSvcBusy(null) }
  }
  const doRestart = async () => {
    if (!window.confirm(t('logs.confirmRestart'))) return
    setSvcBusy('restart'); setMsg(null)
    try {
      const d = await api.service.restart()
      setMsg(d.ok ? { ok: true, text: t('logs.restarting') } : { ok: false, text: d.error || '失败' })
    } catch (e: any) { setMsg({ ok: false, text: e.message }) } finally { setSvcBusy(null) }
  }

  return (
    <div className="mx-auto max-w-5xl space-y-6">
      {msg && <div className="rounded-xl border px-4 py-2 text-sm" style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: msg.ok ? 'var(--accent)' : '#ef4444' }}>{msg.text}</div>}

      {/* 服务操作 */}
      <Card className="p-5">
        <div className="mb-3 text-sm font-medium" style={{ color: 'var(--text)' }}>{t('logs.service')}</div>
        <div className="flex flex-wrap gap-3">
          <button onClick={doReload} disabled={svcBusy === 'reload'}
            className="inline-flex items-center gap-1.5 rounded-lg border px-3 py-2 text-xs font-medium transition disabled:opacity-50"
            style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}>
            <RefreshCw className={`h-3.5 w-3.5 ${svcBusy === 'reload' ? 'animate-spin' : ''}`} />{t('logs.reload')}
          </button>
          <button onClick={doRestart} disabled={svcBusy === 'restart'}
            className="inline-flex items-center gap-1.5 rounded-lg px-3 py-2 text-xs font-medium text-white transition disabled:opacity-50"
            style={{ background: '#ef4444' }}>
            <Power className={`h-3.5 w-3.5 ${svcBusy === 'restart' ? 'animate-spin' : ''}`} />{t('logs.restart')}
          </button>
          <span className="ml-auto self-center text-xs" style={{ color: 'var(--text-dim)' }}>{t('logs.reloadHint')}</span>
        </div>
      </Card>

      {/* 日志查看 */}
      <Card className="overflow-hidden">
        <div className="flex flex-wrap items-center gap-2 border-b px-4 py-3" style={{ borderColor: 'var(--border)' }}>
          <select value={file} onChange={e => { setFile(e.target.value); load(e.target.value, lines) }}
            className="rounded-lg border px-2 py-1.5 text-xs outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}>
            {files.map(f => <option key={f} value={f}>{f === 'search' ? t('logs.searchStream') : t('logs.systemStream')}</option>)}
          </select>
          <select value={lines} onChange={e => { setLines(Number(e.target.value)); load(file, Number(e.target.value)) }}
            className="rounded-lg border px-2 py-1.5 text-xs outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}>
            {[100, 200, 500].map(n => <option key={n} value={n}>{n}</option>)}
          </select>
          <select value={level} onChange={e => setLevelTo(e.target.value)}
            className="rounded-lg border px-2 py-1.5 text-xs outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}>
            {['silent', 'error', 'warn', 'info', 'debug'].map(l => <option key={l} value={l}>{l}</option>)}
          </select>
          <button onClick={() => load()} className="inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1.5 text-xs font-medium transition" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}>
            <RefreshCw className="h-3 w-3" />{t('logs.refresh')}
          </button>
          <button onClick={clearLog} className="inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1.5 text-xs font-medium transition" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: '#ef4444' }}>
            <Trash2 className="h-3 w-3" />{t('logs.clear')}
          </button>
        </div>
        <div className="max-h-[540px] overflow-auto font-mono text-xs">
          {entries.length === 0
            ? <div className="p-10 text-center" style={{ color: 'var(--text-dim)' }}>{t('logs.empty')}</div>
            : entries.map((e: any, i: number) => (
              <div key={i} className="flex gap-3 border-b px-4 py-1.5" style={{ borderColor: 'var(--border)' }}>
                <span className="shrink-0" style={{ color: 'var(--text-dim)' }}>{(e.time || '').slice(11, 19)}</span>
                <span className={`w-12 shrink-0 ${logLevelColor(e.level)}`}>{e.level || 'info'}</span>
                <span className="min-w-0 flex-1 break-all" style={{ color: 'var(--text)' }}>
                  {e.msg || e.query || ''}
                  {e.fields?.provider ? <span className="ml-1" style={{ color: 'var(--text-dim)' }}>· {e.fields.provider}</span> : null}
                  {e.fields?.ms !== undefined ? <span className="ml-1" style={{ color: 'var(--text-dim)' }}>· {e.fields.ms}ms</span> : null}
                  {e.fields?.status !== undefined ? <span className="ml-1" style={{ color: 'var(--text-dim)' }}>· HTTP {e.fields.status}</span> : null}
                  {e.fields?.error ? <span className="ml-1 text-red-400">· {e.fields.error}</span> : null}
                </span>
              </div>
            ))}
        </div>
      </Card>
    </div>
  )
}

function ProxyPoolPage() {
  const { t } = useTranslation()
  const [cfg, setCfg] = useState<any>(null)
  const [saving, setSaving] = useState(false)
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null)
  const [showPoolForm, setShowPoolForm] = useState(false)
  const [editingPool, setEditingPool] = useState<string | null>(null)
  const [poolForm, setPoolForm] = useState({ id: '', proxyUrl: '', type: 'http', isActive: true, noProxy: '' })
  const [poolFilter, setPoolFilter] = useState('')
  const [statusFilter, setStatusFilter] = useState<'all' | 'active' | 'inactive'>('all')
  const [copyTooltip, setCopyTooltip] = useState<string | null>(null)
  const [testing, setTesting] = useState<string | null>(null)
  const [testRes, setTestRes] = useState<Record<string, { ok?: boolean; status?: number; latencyMs?: number; error?: string }>>({})
  // mihomo 配置导入
  const [showImport, setShowImport] = useState(false)
  const [impBusy, setImpBusy] = useState(false)
  const [impErr, setImpErr] = useState<string | null>(null)
  const [impPreview, setImpPreview] = useState<any>(null)
  const [impMode, setImpMode] = useState<'local' | 'file'>('local')
  const [impForm, setImpForm] = useState({ path: '/etc/mihomo/config.yaml', content: '', host: '127.0.0.1', prefix: '', overwrite: true })

  useEffect(() => { api.config.get().then(setCfg).catch(() => {}) }, [])
  const pools: any = cfg?.proxyPools ?? {}
  const [poolsState, setPoolsState] = useState<any>(pools)
  useEffect(() => { if (cfg) setPoolsState(cfg.proxyPools ?? {}) }, [cfg])

  const persist = async (next: any) => {
    setSaving(true); setMsg(null)
    try {
      const payload = { ...cfg, proxyPools: next }
      await api.config.save(payload)
      setCfg(payload)
      setPoolsState(next)
      setMsg({ ok: true, text: t('config.saved') })
    } catch (err: any) { setMsg({ ok: false, text: t('config.saveFail', { err: err.message }) }) }
    finally { setSaving(false) }
  }

  const addPool = () => { setEditingPool(null); setPoolForm({ id: '', proxyUrl: '', type: 'http', isActive: true, noProxy: '' }); setShowPoolForm(true) }
  const editPool = (id: string) => { const p = poolsState[id]; if (p) { setEditingPool(id); setPoolForm({ id, proxyUrl: p.proxyUrl || '', type: p.type || 'http', isActive: p.isActive !== false, noProxy: p.noProxy || '' }); setShowPoolForm(true) } }
  const deletePool = (id: string) => { if (!window.confirm(t('config.confirmDelete'))) return; const next = { ...poolsState }; delete next[id]; persist(next) }

  const savePool = () => {
    const next = { ...poolsState }
    if (editingPool) { next[editingPool] = { proxyUrl: poolForm.proxyUrl, type: poolForm.type, isActive: poolForm.isActive, noProxy: poolForm.noProxy } }
    else { next[poolForm.id || `pool-${Date.now()}`] = { proxyUrl: poolForm.proxyUrl, type: poolForm.type, isActive: poolForm.isActive, noProxy: poolForm.noProxy } }
    persist(next); setShowPoolForm(false)
  }

  const copyUrl = async (url: string, id: string) => {
    try { await navigator.clipboard.writeText(url) } catch {
      try {
        const ta = document.createElement('textarea'); ta.value = url
        ta.style.position = 'fixed'; ta.style.opacity = '0'
        document.body.appendChild(ta); ta.select()
        document.execCommand('copy'); document.body.removeChild(ta)
      } catch { /* 忽略 */ }
    }
    setCopyTooltip(id)
    setTimeout(() => setCopyTooltip(null), 1200)
  }

  const testConnection = async (id: string) => {
    const url = poolsState[id]?.proxyUrl || ''
    setTesting(id)
    setTestRes(r => ({ ...r, [id]: {} }))
    try {
      const d = await api.proxy.test(url)
      setTestRes(r => ({ ...r, [id]: d }))
    } catch (e: any) {
      setTestRes(r => ({ ...r, [id]: { ok: false, error: e.message } }))
    } finally { setTesting(null) }
  }

  const bodyOf = () => ({
    path: impForm.path.trim(), content: impMode === 'file' ? impForm.content : '',
    host: impForm.host.trim() || '127.0.0.1', prefix: impForm.prefix.trim(),
    replace: impForm.overwrite, mode: impMode,
  })

  const doPreview = async () => {
    setImpBusy(true); setImpErr(null); setImpPreview(null)
    try {
      const d = await api.proxy.preview(bodyOf())
      if (!d.ok) { setImpErr(d.error || '解析失败'); return }
      setImpPreview(d)
    } catch (e: any) { setImpErr(e.message) }
    finally { setImpBusy(false) }
  }

  const doImport = async () => {
    setImpBusy(true); setImpErr(null)
    try {
      const d = await api.proxy.import(bodyOf())
      if (!d.ok) { setImpErr(d.error || '导入失败'); return }
      setMsg({ ok: true, text: `${t('config.importDone')}: +${d.created}${d.updated ? ` / ↻${d.updated}` : ''}${d.skipped ? ` / =${d.skipped}` : ''}` })
      setImpPreview(null)
      await api.config.get().then(setCfg).catch(() => {})
    } catch (e: any) { setImpErr(e.message) }
    finally { setImpBusy(false) }
  }

  // 重新同步：仅对本机配置目录生效（local）。跨机配置走网络，请手动粘贴导入，不做 url 模式。
  const doResync = async () => {
    const src = cfg?.mihomoSync
    if (!src) { setImpErr(t('config.noSavedSource')); return }
    if ((src.mode || 'local') === 'file') { setImpErr(t('config.resyncLocalOnly')); return }
    setImpBusy(true); setImpErr(null)
    try {
      const d = await api.proxy.import({
        path: src.path || '', content: '',
        host: src.host || '127.0.0.1', prefix: src.prefix || '',
        replace: src.overwrite !== false, mode: 'local',
      })
      if (!d.ok) { setImpErr(d.error || '同步失败'); return }
      setMsg({ ok: true, text: `${t('config.importDone')}: +${d.created}${d.updated ? ` / ↻${d.updated}` : ''}${d.skipped ? ` / =${d.skipped}` : ''}` })
      await api.config.get().then(setCfg).catch(() => {})
    } catch (e: any) { setImpErr(e.message) }
    finally { setImpBusy(false) }
  }

  const copyYaml = async (text: string) => {
    let ok = false
    try { await navigator.clipboard.writeText(text); ok = true } catch {
      try {
        const ta = document.createElement('textarea'); ta.value = text
        ta.style.position = 'fixed'; ta.style.opacity = '0'
        document.body.appendChild(ta); ta.select()
        ok = document.execCommand('copy'); document.body.removeChild(ta)
      } catch { ok = false }
    }
    setMsg(ok ? { ok: true, text: t('config.copySuccess') } : { ok: false, text: t('config.copyFail') })
    setTimeout(() => setMsg(null), 1800)
  }

  if (!cfg) return <div className="mx-auto max-w-5xl space-y-6"><Card className="p-12 text-center">{t('common.refresh')}</Card></div>

  const poolList = Object.entries(poolsState).filter(([id, p]: [string, any]) => {
    const match = !poolFilter || id.toLowerCase().includes(poolFilter.toLowerCase()) || String(p.proxyUrl || '').toLowerCase().includes(poolFilter.toLowerCase())
    const active = p.isActive !== false
    const statusMatch = statusFilter === 'all' || (statusFilter === 'active') === active
    return match && statusMatch
  })

  const activeCount = Object.values(poolsState).filter((p: any) => p.isActive !== false).length
  const inactiveCount = Object.values(poolsState).filter((p: any) => p.isActive === false).length
  const totalUsed = Object.entries(poolsState).reduce((sum: number, [pid]: [string, any]) => sum + ((cfg.instances ?? []).filter((i: any) => i.proxyPool === pid).length), 0)

  return (
    <div className="mx-auto max-w-5xl space-y-6">
      <div className="grid gap-4 sm:grid-cols-4">
        <StatCard icon={Filter} label={t('config.pools')} value={Object.keys(poolsState).length} color="#f59e0b" />
        <StatCard icon={CheckCircle} label={t('config.poolActivePools')} value={activeCount} color="#10b981" />
        <StatCard icon={AlertCircle} label={t('config.poolInactivePools')} value={inactiveCount} color="#ef4444" />
        <StatCard icon={Server} label={t('config.totalUsedBy')} value={totalUsed} color="#3b82f6" />
      </div>

      {/* 工具条 */}
      <div className="flex flex-wrap items-center gap-3 rounded-xl border px-4 py-3" style={{ background: 'var(--panel)', borderColor: 'var(--border)' }}>
        <div className="relative min-w-[200px] flex-1">
          <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2" style={{ color: 'var(--text-dim)' }} />
          <input value={poolFilter} onChange={e => setPoolFilter(e.target.value)} placeholder={t('config.poolSearch')}
            className="w-full rounded-lg border py-2 pl-9 pr-3 text-sm outline-none transition focus:border-emerald-500/40"
            style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
        </div>
        <select value={statusFilter} onChange={e => setStatusFilter(e.target.value as any)}
          className="rounded-lg border px-3 py-2 text-sm outline-none"
          style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text-sub)' }}>
          <option value="all">{t('config.statusAll')}</option>
          <option value="active">{t('config.statusActive')}</option>
          <option value="inactive">{t('config.statusInactive')}</option>
        </select>
        <button onClick={() => { setImpPreview(null); setImpErr(null); setShowImport(true) }}
          className="inline-flex items-center gap-1.5 rounded-lg border px-3 py-2 text-xs font-medium transition"
          style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}>
          <Upload className="h-3.5 w-3.5" />{t('config.importTitle')}
        </button>
        {(cfg?.mihomoSync?.mode ?? 'local') !== 'file' && (
          <button onClick={doResync} disabled={impBusy}
            className="inline-flex items-center gap-1.5 rounded-lg border px-3 py-2 text-xs font-medium transition disabled:opacity-50"
            style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}>
            <RefreshCw className={`h-3.5 w-3.5 ${impBusy ? 'animate-spin' : ''}`} />{t('config.resync')}
          </button>
        )}
        <button onClick={addPool}
          className="inline-flex items-center gap-1.5 rounded-lg px-3 py-2 text-xs font-medium text-white transition"
          style={{ background: 'var(--accent)' }}>
          <Plus className="h-3.5 w-3.5" />{t('config.addPool')}
        </button>
      </div>

      <Card className="overflow-hidden">
        <div className="divide-y" style={{ borderColor: 'var(--border)' }}>
          {poolList.map(([id, p]: [string, any]) => {
            const active = p.isActive !== false
            const used = (cfg.instances ?? []).filter((i: any) => i.proxyPool === id).length
            const copied = copyTooltip === id
            return (
              <div key={id} className="px-5 py-4" style={{ background: 'var(--panel)' }}>
                <div className="flex items-center justify-between">
                  <div className="flex items-center gap-2 min-w-0">
                    <span className="truncate font-mono text-sm font-medium" style={{ color: 'var(--text)' }}>{id}</span>
                    {active ? <Badge tone="green">{t('config.statusActive')}</Badge> : <Badge tone="red">{t('config.statusInactive')}</Badge>}
                  </div>
                  <div className="flex items-center gap-1">
                    {copied ? <span className="text-xs text-emerald-600">{t('config.copySuccess')}</span> : <button onClick={() => copyUrl(p.proxyUrl || '', id)} className="rounded p-1.5 hover:bg-emerald-500/5 transition" style={{ color: 'var(--text-sub)' }}><Copy className="h-3.5 w-3.5" /></button>}
                    <button onClick={() => testConnection(id)} disabled={testing === id} title={t('config.testConnection')} className="rounded p-1.5 hover:bg-blue-500/5 transition disabled:opacity-40" style={{ color: 'var(--text-sub)' }}>{testing === id ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Zap className="h-3.5 w-3.5" />}</button>
                    <button onClick={() => editPool(id)} className="rounded p-1.5 hover:bg-blue-500/5 transition" style={{ color: 'var(--text-sub)' }}><Edit2 className="h-3.5 w-3.5" /></button>
                    <button onClick={() => deletePool(id)} className="rounded p-1.5 hover:bg-red-500/5 transition" style={{ color: 'var(--text-sub)' }}><Trash2 className="h-3.5 w-3.5" /></button>
                  </div>
                </div>
                <div className="mt-2.5 text-xs font-mono break-all" style={{ color: 'var(--text-sub)' }}>{p.proxyUrl || '—'}</div>
                <div className="mt-1.5 flex flex-wrap items-center gap-2 text-[11px]" style={{ color: 'var(--text-dim)' }}>
                  <Badge tone={active ? 'green' : 'gray'}>{p.type || 'http'}</Badge>
                  <Badge tone="gray">{p.noProxy || '—'}</Badge>
                  <span className="font-mono">{used} {t('config.instances')}</span>
                  {testRes[id] && (testRes[id].ok
                    ? <span className="font-mono" style={{ color: 'var(--success, #10b981)' }}>{testRes[id].status} · {testRes[id].latencyMs}ms</span>
                    : <span className="truncate max-w-[280px] font-mono" style={{ color: 'var(--danger, #ef4444)' }} title={testRes[id].error}>{testRes[id].error}</span>)}
                </div>
              </div>
            )
          })}
          {poolList.length === 0 && <div className="px-6 py-10 text-center">
            <div className="mx-auto h-10 w-10 rounded-full bg-amber-500/10 flex items-center justify-center mb-3">
              <Link className="h-5 w-5 text-amber-500" />
            </div>
            <p className="text-sm text-center text-amber-700 mb-1">{t('config.noPools')}</p>
            <p className="text-xs text-center text-amber-500">{t('config.noPoolsDesc')}</p>
          </div>}
        </div>
      </Card>

      {showImport && (
        <Modal open title={t('config.importTitle')} subtitle={t('config.importSubtitle')} onClose={() => setShowImport(false)} width="max-w-2xl" footer={
          <div className="flex gap-2">
            <button onClick={() => setShowImport(false)} className="flex-1 rounded-xl border px-4 py-2 text-sm font-medium outline-none" style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }}>{t('config.cancel')}</button>
            <button onClick={doPreview} disabled={impBusy} className="flex-1 rounded-xl border px-4 py-2 text-sm font-medium outline-none disabled:opacity-40" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}>{impBusy ? '…' : t('config.importPreview')}</button>
            <button onClick={doImport} disabled={impBusy || !impPreview} className="flex-1 rounded-xl bg-gradient-to-r from-emerald-500 to-emerald-600 px-4 py-2 text-sm font-medium text-white disabled:opacity-40">{t('config.importCreate')}</button>
          </div>
        }>
          <div className="space-y-3">
            <p className="whitespace-pre-line text-xs leading-5" style={{ color: 'var(--text-sub)' }}>{t('config.importHint')}</p>
            <div className="flex gap-2">
              <button onClick={() => { setImpMode('local'); setImpPreview(null) }}
                className="flex-1 rounded-lg border px-3 py-2 text-xs font-medium"
                style={{ background: impMode === 'local' ? 'var(--accent)' : 'var(--panel-2)', borderColor: 'var(--border)', color: impMode === 'local' ? '#fff' : 'var(--text)' }}>{t('config.importLocal')}</button>
              <button onClick={() => { setImpMode('file'); setImpPreview(null) }}
                className="flex-1 rounded-lg border px-3 py-2 text-xs font-medium"
                style={{ background: impMode === 'file' ? 'var(--accent)' : 'var(--panel-2)', borderColor: 'var(--border)', color: impMode === 'file' ? '#fff' : 'var(--text)' }}>{t('config.importFile')}</button>
            </div>
            {impMode === 'local' ? (
              <div className="space-y-1">
                <label className="text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.importPath')}</label>
                <input value={impForm.path} onChange={e => setImpForm({ ...impForm, path: e.target.value })} placeholder="/etc/mihomo/config.yaml" className="w-full rounded border px-3 py-2 font-mono text-sm outline-none" style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }} />
              </div>
            ) : (
              <div className="space-y-1">
                <label className="text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.importContent')}</label>
                <textarea value={impForm.content} onChange={e => setImpForm({ ...impForm, content: e.target.value })} rows={8} placeholder="listeners:\n  - name: ...\n    port: 10000" className="w-full rounded border px-3 py-2 font-mono text-xs outline-none" style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }} />
              </div>
            )}
            <div className="grid gap-3 sm:grid-cols-2">
              <div className="space-y-1">
                <label className="text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.importHost')}</label>
                <input value={impForm.host} onChange={e => setImpForm({ ...impForm, host: e.target.value })} className="w-full rounded border px-3 py-2 text-sm outline-none" style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }} />
              </div>
              <div className="space-y-1">
                <label className="text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.importPrefix')}</label>
                <input value={impForm.prefix} onChange={e => setImpForm({ ...impForm, prefix: e.target.value })} placeholder="mihomo-" className="w-full rounded border px-3 py-2 text-sm outline-none" style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }} />
              </div>
            </div>
            <div className="flex items-center gap-2">
              <input id="imp-overwrite" type="checkbox" checked={impForm.overwrite} onChange={e => setImpForm({ ...impForm, overwrite: e.target.checked })} className="h-3.5 w-3.5" />
              <label htmlFor="imp-overwrite" className="text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.importOverwrite')}</label>
            </div>
            {cfg?.mihomoSync && (
              <div className="rounded-lg border px-3 py-2 text-xs" style={{ borderColor: 'var(--border)', background: 'var(--panel-2)', color: 'var(--text-dim)' }}>
                <span className="font-medium" style={{ color: 'var(--text-sub)' }}>{t('config.savedSource')}: </span>
                {cfg.mihomoSync.mode || 'local'} · {cfg.mihomoSync.path || '—'} · host={cfg.mihomoSync.host || '127.0.0.1'}{cfg.mihomoSync.prefix ? ` · prefix=${cfg.mihomoSync.prefix}` : ''} · overwrite={String(cfg.mihomoSync.overwrite !== false)}
              </div>
            )}
            {impErr && <div className="rounded border px-3 py-2 text-xs" style={{ borderColor: 'rgba(239,68,68,.4)', background: 'rgba(239,68,68,.08)', color: '#ef4444' }}>{impErr}</div>}
            {impPreview && (
              <div className="space-y-2 rounded-lg border p-3" style={{ borderColor: 'var(--border)', background: 'var(--panel-2)' }}>
                <div className="flex items-center justify-between text-xs" style={{ color: 'var(--text-sub)' }}>
                  <span>{t('config.importMatched', { n: impPreview.total })}</span>
                  <span className="truncate font-mono">{impPreview.source}</span>
                </div>
                <div className="max-h-56 overflow-y-auto rounded border" style={{ borderColor: 'var(--border)' }}>
                  <table className="w-full text-xs">
                    <thead style={{ color: 'var(--text-dim)' }}><tr><th className="px-2 py-1 text-left">{t('config.importNode')}</th><th className="px-2 py-1 text-right">Port</th><th className="px-2 py-1 text-right">{t('config.importState')}</th></tr></thead>
                    <tbody>{(impPreview.listeners || []).map((l: any, i: number) => (
                      <tr key={i} style={{ borderTop: '1px solid var(--border)' }}>
                        <td className="px-2 py-1" style={{ color: 'var(--text)' }}>{l.name}</td>
                        <td className="px-2 py-1 text-right font-mono" style={{ color: 'var(--text-sub)' }}>{l.port}</td>
                        <td className="px-2 py-1 text-right font-mono" style={{ color: impMode === 'local' ? (l.listening ? '#10b981' : '#ef4444') : 'var(--text-dim)' }}>{impMode === 'local' ? (l.listening ? t('config.importListening') : t('config.importClosed')) : '—'}</td>
                      </tr>
                    ))}</tbody>
                  </table>
                </div>
              </div>
            )}
          </div>
        </Modal>
      )}

      {showPoolForm && (
        <Modal open title={editingPool ? t('config.editPool') : t('config.addPool')} subtitle={editingPool || ''} onClose={() => setShowPoolForm(false)} width="max-w-lg" footer={
          <div className="flex gap-2">
            <button onClick={() => setShowPoolForm(false)} className="flex-1 rounded-xl border px-4 py-2 text-sm font-medium outline-none transition" style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }}>{t('config.cancel')}</button>
            <button onClick={savePool} disabled={saving} className="flex-1 rounded-xl bg-gradient-to-r from-emerald-500 to-emerald-600 px-4 py-2 text-sm font-medium text-white transition disabled:opacity-40">{t('config.save')}</button>
          </div>
        }>
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-2">
              <label className="flex items-center gap-1 text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.poolId')}</label>
              <input value={poolForm.id} onChange={e => setPoolForm({ ...poolForm, id: e.target.value })} disabled={!!editingPool} className="w-full rounded border px-3 py-2 text-sm outline-none" style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }} />
            </div>
            <div className="space-y-2">
              <label className="flex items-center gap-1 text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.proxyUrl')}</label>
              <input value={poolForm.proxyUrl} onChange={e => setPoolForm({ ...poolForm, proxyUrl: e.target.value })} className="w-full rounded border px-3 py-2 text-sm outline-none" style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }} />
            </div>
            <div className="space-y-2">
              <label className="flex items-center gap-1 text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.proxyType')}</label>
              <select value={poolForm.type} onChange={e => setPoolForm({ ...poolForm, type: e.target.value })} className="w-full rounded border px-3 py-2 text-sm outline-none" style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }}>
                <option value="http">HTTP</option>
                <option value="socks5">SOCKS5</option>
              </select>
            </div>
            <div className="space-y-2">
              <label className="flex items-center gap-1 text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.noProxy')}</label>
              <input value={poolForm.noProxy} onChange={e => setPoolForm({ ...poolForm, noProxy: e.target.value })} className="w-full rounded border px-3 py-2 text-sm outline-none" style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }} />
            </div>
            <div className="space-y-2">
              <label className="flex items-center gap-1 text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.isActive')}</label>
              <select value={poolForm.isActive ? 'true' : 'false'} onChange={e => setPoolForm({ ...poolForm, isActive: e.target.value === 'true' })} className="w-full rounded border px-3 py-2 text-sm outline-none" style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }}>
                <option value="true">{t('config.yes')}</option>
                <option value="false">{t('config.no')}</option>
              </select>
            </div>
          </div>
        </Modal>
      )}

      {msg && <Card className={`p-4 border rounded-xl ${msg.ok ? 'border-emerald-500/30 bg-emerald-500/5 text-emerald-600' : 'border-red-500/30 bg-red-500/5 text-red-600'}`}>
        <div className="flex items-center gap-2">
          {msg.ok ? <CheckCircle className="h-3 w-3" /> : <AlertCircle className="h-3 w-3" />}{msg.text}
        </div>
      </Card>}
    </div>
  )
}

// ---------- 设置页 ----------
// ---------- 设置页 ----------
function SettingsPage({ s, setS }: { s: Settings | null; setS: (v: Settings) => void }) {
  const { t } = useTranslation()
  const it = t('settings', { returnObjects: true }) as any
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
        <p className="mb-4 text-sm" style={{ color: 'var(--text-sub)' }}>{it.desc}</p>
        <div className="grid gap-3 sm:grid-cols-2">
          <div className="space-y-3">
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.bind}</label>
            <input value={s.bind} onChange={e => setS({ ...s, bind: e.target.value })} className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.port}</label>
            <input type="number" value={s.port} onChange={e => setS({ ...s, port: Number(e.target.value) || s.port })} className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.token}</label>
            <input value={s.token} onChange={e => setS({ ...s, token: e.target.value })} className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
          </div>
          <div className="space-y-3">
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.default}</label>
            <input value={s.default} onChange={e => setS({ ...s, default: e.target.value })} className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.strategy}</label>
            <select value={s.strategy} onChange={e => setS({ ...s, strategy: e.target.value })} className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}>
              <option value="round-robin">{t('settings.strategyRoundRobin')}</option>
              <option value="sticky">{t('settings.strategySticky')}</option>
            </select>
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.cooldownMs}</label>
            <input type="number" value={s.cooldownMs} onChange={e => setS({ ...s, cooldownMs: Number(e.target.value) || s.cooldownMs })} className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
          </div>
          <div className="space-y-3">
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.memoryDbPath}</label>
            <input value={s.memory.dbPath} onChange={e => setS({ ...s, memory: { ...s.memory, dbPath: e.target.value } })} className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.memoryConfidenceMin}</label>
            <input type="number" value={s.memory.confidenceMin} onChange={e => setS({ ...s, memory: { ...s.memory, confidenceMin: Number(e.target.value) || s.memory.confidenceMin } })} className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.memoryMaxResults}</label>
            <input type="number" value={s.memory.maxResults} onChange={e => setS({ ...s, memory: { ...s.memory, maxResults: Number(e.target.value) || s.memory.maxResults } })} className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.memoryScoreThreshold}</label>
            <input type="number" value={s.memory.scoreThreshold} onChange={e => setS({ ...s, memory: { ...s.memory, scoreThreshold: Number(e.target.value) || s.memory.scoreThreshold } })} className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none" style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }} />
          </div>
        </div>
        <div className="mt-4 text-xs" style={{ color: 'var(--text-dim)' }}>{it.note}</div>
        <div className="mt-4 flex items-center gap-3">
          <button onClick={save} disabled={loading}
            className="inline-flex items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-emerald-500 to-emerald-600 px-7 py-3 text-sm font-semibold text-white shadow-lg shadow-emerald-500/20 transition disabled:opacity-40">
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

  // —— 路由：URL pathname <-> Tab 状态（映射来自模块级 TAB_PATHS / PATH_TO_TAB）——
  // 初始加载：直接读 URL 决定显示哪个页面
  useEffect(() => {
    const initialTab = tabFromPath(window.location.pathname)
    setTab(initialTab)
    // 首屏若在根路径，规范化成 /search，保持地址栏与页面一致
    if (window.location.pathname === '/') {
      window.history.replaceState({ tab: initialTab }, '', TAB_PATHS[initialTab])
    }
  }, [])

  // 浏览器前进/后退 → Tab 跟着变
  useEffect(() => {
    const handler = () => setTab(tabFromPath(window.location.pathname))
    window.addEventListener('popstate', handler)
    return () => window.removeEventListener('popstate', handler)
  }, [])

  return (
    <div className="min-h-screen" style={{ background: 'var(--bg)', color: 'var(--text)' }}>
      <Sidebar tab={tab} setTab={setTab} open={menuOpen} setOpen={setMenuOpen} stats={stats} collapsed={collapsed} setCollapsed={toggleCollapse} />
      <div className={`transition-all duration-300 ${collapsed ? 'lg:pl-[72px]' : 'lg:pl-64'}`}>
        <Header tab={tab} onMenu={() => setMenuOpen(true)} onRefresh={refresh} refreshing={refreshing} collapsed={collapsed} onCollapse={toggleCollapse} />
        <main className="p-4 lg:p-8">
          {tab === 'search' && <SearchPage onSearched={refresh} />}
          {tab === 'overview' && <div className="space-y-6"><StatusPage stats={stats} onRefresh={refresh} /><MonitorPage /></div>}
          {tab === 'knowledge' && <KnowledgePage />}
          {tab === 'config' && <ConfigPage />}
          {tab === 'proxy-pool' && <ProxyPoolPage />}
          {tab === 'logs' && <LogPage />}
          {tab === 'settings' && <SettingsPage s={settings} setS={setSettings} />}
        </main>
      </div>
    </div>
  )
}

createRoot(document.getElementById('root')!).render(<ThemeProvider><App /></ThemeProvider>)
