import React, { useState, useCallback, useEffect } from 'react'
import { useTranslation } from 'react-i18next'
import {
  Search, Database, Activity, Settings, Menu, X, Loader2, ExternalLink,
  Zap, Layers, Server, Clock, CheckCircle, AlertCircle, ChevronRight, ChevronDown,
  Filter, RotateCcw, BarChart3, Info, Sun, Moon, Monitor as MonitorIcon,
  TrendingUp, Cpu, HardDrive, Globe, Upload, Paperclip, Plus, Copy, Edit2,
  Trash2, Link, FileText, RefreshCw, Power, SlidersHorizontal, Shield,
} from 'lucide-react'
import { Card, StatCard, Badge, Modal } from '../components/Card'
import { Section } from '../components/Section'
import { ProviderPrefsPanel } from '../components/ProviderPrefsPanel'
import api from '../api'
import { DEFAULT_PREFS, DENSITY_PAD } from '../types'
import type { Tab, ProviderPrefs, Status } from '../types'
import { TAB_PATHS } from '../routes'

export function ConfigPage() {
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
  const [tplOpen, setTplOpen] = useState<Record<string, boolean>>({ __sxagg: false, __inst: false })
  const [grpOpen, setGrpOpen] = useState<Record<string, boolean>>({})
  const [rowOpen, setRowOpen] = useState<Record<string, boolean>>({})
  // 模板（供应商）编辑：每个供应商自己的冷却时长等
  const [editingTpl, setEditingTpl] = useState<string | null>(null)
  const [tplForm, setTplForm] = useState({ label: '', upstream: '', kind: 'api', cooldownSec: '0', cooldownStrategy: '', captchaCooldownSec: '0', enabled: true, noAuth: false, help: '' })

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
      cooldownStrategy: tp.cooldownStrategy || '',
      captchaCooldownSec: String(Math.round((tp.captchaCooldownMs || 0) / 1000)),
      enabled: tp.enabled !== false,
      noAuth: !!tp.noAuth,
      help: tp.help || '',
    })
  }

  const saveTpl = () => {
    if (!editingTpl) return
    const sec = Math.max(0, Number(tplForm.cooldownSec) || 0)
    const csec = Math.max(0, Number(tplForm.captchaCooldownSec) || 0)
    const next = {
      ...templates,
      [editingTpl]: {
        ...templates[editingTpl],
        label: tplForm.label,
        upstream: tplForm.upstream,
        kind: tplForm.kind,
        cooldownMs: sec * 1000,
        cooldownStrategy: tplForm.cooldownStrategy || undefined,
        captchaCooldownMs: csec * 1000,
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

            {/* 退避策略 + 验证码冷却 —— 本供应商专属（覆盖全局，同 myrelay per-template） */}
            <div className="rounded-lg border p-3" style={{ borderColor: 'var(--border)', background: 'var(--panel-2)' }}>
              <div className="mb-2 flex items-center gap-2">
                <Shield className="h-3.5 w-3.5 text-amber-400" />
                <span className="text-xs font-semibold" style={{ color: 'var(--text)' }}>{t('config.tplCooldownAdv')}</span>
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-1">
                  <label className="text-[11px]" style={{ color: 'var(--text-sub)' }}>{t('config.tplStrategy')}</label>
                  <select value={tplForm.cooldownStrategy}
                    onChange={e => setTplForm({ ...tplForm, cooldownStrategy: e.target.value })}
                    className="w-full rounded border px-3 py-2 text-sm outline-none"
                    style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }}>
                    <option value="">{t('config.followGlobal')}</option>
                    <option value="fixed">{t('config.strategyFixed')}</option>
                    <option value="linear">{t('config.strategyLinear')}</option>
                    <option value="exponential">{t('config.strategyExponential')}</option>
                  </select>
                </div>
                <div className="space-y-1">
                  <label className="text-[11px]" style={{ color: 'var(--text-sub)' }}>{t('config.tplCaptchaCooldown')}</label>
                  <div className="flex items-center gap-2">
                    <input type="number" min={0} value={tplForm.captchaCooldownSec}
                      onChange={e => setTplForm({ ...tplForm, captchaCooldownSec: e.target.value })}
                      className="w-full rounded border px-3 py-2 text-sm outline-none"
                      style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }} />
                    <span className="shrink-0 text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.cooldownSec')}</span>
                  </div>
                </div>
              </div>
              <div className="mt-1.5 text-[11px]" style={{ color: 'var(--text-dim)' }}>{t('config.cooldownAdvHint')}</div>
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
                        {f.key === 'instances' && (
  <textarea
    value={instForm.extra?.[f.key] || ''}
    onChange={e => setInstForm({ ...instForm, extra: { ...(instForm.extra || {}), [f.key]: e.target.value } })}
    rows={2}
    placeholder='["https://example.com", ...]'
    className="w-full rounded border px-3 py-2 font-mono text-xs outline-none"
    style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
  />
)}
{(f.key === 'ech_proxy' || f.key === 'egress') && (
  <input
    value={instForm.extra?.[f.key] || ''}
    onChange={e => setInstForm({ ...instForm, extra: { ...(instForm.extra || {}), [f.key]: e.target.value } })}
    placeholder="http://127.0.0.1:10090"
    className="w-full rounded border px-3 py-2 text-sm outline-none"
    style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
  />
)}
{(f.key === 'ech_ca' || f.key === 'annotations_file') && (
  <input
    value={instForm.extra?.[f.key] || ''}
    onChange={e => setInstForm({ ...instForm, extra: { ...(instForm.extra || {}), [f.key]: e.target.value } })}
    placeholder={f.key === 'ech_ca' ? '/mnt/shared/echproxy/run/ca.pem' : '/mnt/shared/mysearch/data/annotations.json'}
    className="w-full rounded border px-3 py-2 font-mono text-sm outline-none"
    style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
  />
)}
{!(f.key === 'instances') && !(f.key === 'ech_proxy') && !(f.key === 'egress') && !(f.key === 'ech_ca') && !(f.key === 'annotations_file') && (
  <input
    value={instForm.extra?.[f.key] || ''}
    onChange={e => setInstForm({ ...instForm, extra: { ...(instForm.extra || {}), [f.key]: e.target.value } })}
    className="w-full rounded border px-3 py-2 text-sm outline-none"
    style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
  />
)}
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

