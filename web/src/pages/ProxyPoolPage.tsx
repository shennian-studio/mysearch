import React, { useState, useEffect } from 'react'
import { useTranslation } from 'react-i18next'
import {
  Filter, CheckCircle, AlertCircle, Server, Upload, Plus, RefreshCw, Copy, Edit2, Trash2, Zap, Loader2, Link,
  Search as SearchIcon, CheckCircle as CheckCircleIcon, AlertCircle as AlertCircleIcon,
} from 'lucide-react'
import { Card, StatCard, Badge, Modal } from '../components/Card'
import api from '../api'
import type { ProviderPrefs } from '../types'

export function ProxyPoolPage() {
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
  const [showImport, setShowImport] = useState(false)
  const [impBusy, setImpBusy] = useState(false)
  const [impErr, setImpErr] = useState<string | null>(null)
  const [impPreview, setImpPreview] = useState<any>(null)
  const [impMode, setImpMode] = useState<'local' | 'file'>('local')
  const [impForm, setImpForm] = useState({ path: '/etc/mihomo/config.yaml', content: '', host: '127.0.0.1', prefix: '', overwrite: true })

  useEffect(() => {
    api.config.get().then(setCfg).catch(() => {})
  }, [])

  const pools: any = cfg?.proxyPools ?? {}
  const [poolsState, setPoolsState] = useState<any>(pools)
  useEffect(() => {
    if (cfg) setPoolsState(cfg.proxyPools ?? {})
  }, [cfg])

  const persist = async (next: any) => {
    setSaving(true)
    setMsg(null)
    try {
      const payload = { ...cfg, proxyPools: next }
      await api.config.save(payload)
      setCfg(payload)
      setPoolsState(next)
      setMsg({ ok: true, text: t('config.saved') })
    } catch (err: any) {
      setMsg({ ok: false, text: t('config.saveFail', { err: err.message }) })
    } finally {
      setSaving(false)
    }
  }

  const addPool = () => {
    setEditingPool(null)
    setPoolForm({ id: '', proxyUrl: '', type: 'http', isActive: true, noProxy: '' })
    setShowPoolForm(true)
  }

  const editPool = (id: string) => {
    const p = poolsState[id]
    if (p) {
      setEditingPool(id)
      setPoolForm({ id, proxyUrl: p.proxyUrl || '', type: p.type || 'http', isActive: p.isActive !== false, noProxy: p.noProxy || '' })
      setShowPoolForm(true)
    }
  }

  const deletePool = (id: string) => {
    if (!window.confirm(t('config.confirmDelete'))) return
    const next = { ...poolsState }
    delete next[id]
    persist(next)
  }

  const savePool = () => {
    const next = { ...poolsState }
    if (editingPool) {
      next[editingPool] = { proxyUrl: poolForm.proxyUrl, type: poolForm.type, isActive: poolForm.isActive, noProxy: poolForm.noProxy }
    } else {
      next[poolForm.id || `pool-${Date.now()}`] = { proxyUrl: poolForm.proxyUrl, type: poolForm.type, isActive: poolForm.isActive, noProxy: poolForm.noProxy }
    }
    persist(next)
    setShowPoolForm(false)
  }

  const copyUrl = async (url: string, id: string) => {
    try {
      await navigator.clipboard.writeText(url)
    } catch {
      try {
        const ta = document.createElement('textarea')
        ta.value = url
        ta.style.position = 'fixed'
        ta.style.opacity = '0'
        document.body.appendChild(ta)
        ta.select()
        document.execCommand('copy')
        document.body.removeChild(ta)
      } catch {
        /* 忽略 */
      }
    }
    setCopyTooltip(id)
    setTimeout(() => setCopyTooltip(null), 1200)
  }

  const testConnection = async (id: string) => {
    const url = poolsState[id]?.proxyUrl || ''
    setTesting(id)
    setTestRes((r) => ({ ...r, [id]: {} }))
    try {
      const d = await api.proxy.test(url)
      setTestRes((r) => ({ ...r, [id]: d }))
    } catch (e: any) {
      setTestRes((r) => ({ ...r, [id]: { ok: false, error: e.message } }))
    } finally {
      setTesting(null)
    }
  }

  const bodyOf = () => ({
    path: impForm.path.trim(),
    content: impMode === 'file' ? impForm.content : '',
    host: impForm.host.trim() || '127.0.0.1',
    prefix: impForm.prefix.trim(),
    replace: impForm.overwrite,
    mode: impMode,
  })

  const doPreview = async () => {
    setImpBusy(true)
    setImpErr(null)
    setImpPreview(null)
    try {
      const d = await api.proxy.preview(bodyOf())
      if (!d.ok) {
        setImpErr(d.error || '解析失败')
        return
      }
      setImpPreview(d)
    } catch (e: any) {
      setImpErr(e.message)
    } finally {
      setImpBusy(false)
    }
  }

  const doImport = async () => {
    setImpBusy(true)
    setImpErr(null)
    try {
      const d = await api.proxy.import(bodyOf())
      if (!d.ok) {
        setImpErr(d.error || '导入失败')
        return
      }
      setMsg({ ok: true, text: `${t('config.importDone')}: +${d.created}${d.updated ? ` / ↻${d.updated}` : ''}${d.skipped ? ` / =${d.skipped}` : ''}` })
      setImpPreview(null)
      await api.config.get().then(setCfg).catch(() => {})
    } catch (e: any) {
      setImpErr(e.message)
    } finally {
      setImpBusy(false)
    }
  }

  const doResync = async () => {
    const src = cfg?.mihomoSync
    if (!src) {
      setImpErr(t('config.noSavedSource'))
      return
    }
    if ((src.mode || 'local') === 'file') {
      setImpErr(t('config.resyncLocalOnly'))
      return
    }
    setImpBusy(true)
    setImpErr(null)
    try {
      const d = await api.proxy.import({
        path: src.path || '',
        content: '',
        host: src.host || '127.0.0.1',
        prefix: src.prefix || '',
        replace: src.overwrite !== false,
        mode: 'local',
      })
      if (!d.ok) {
        setImpErr(d.error || '同步失败')
        return
      }
      setMsg({ ok: true, text: `${t('config.importDone')}: +${d.created}${d.updated ? ` / ↻${d.updated}` : ''}${d.skipped ? ` / =${d.skipped}` : ''}` })
      await api.config.get().then(setCfg).catch(() => {})
    } catch (e: any) {
      setImpErr(e.message)
    } finally {
      setImpBusy(false)
    }
  }

  const copyYaml = async (text: string) => {
    let ok = false
    try {
      await navigator.clipboard.writeText(text)
      ok = true
    } catch {
      try {
        const ta = document.createElement('textarea')
        ta.value = text
        ta.style.position = 'fixed'
        ta.style.opacity = '0'
        document.body.appendChild(ta)
        ta.select()
        ok = document.execCommand('copy')
        document.body.removeChild(ta)
      } catch {
        ok = false
      }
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

      <div className="flex flex-wrap items-center gap-3 rounded-xl border px-4 py-3" style={{ background: 'var(--panel)', borderColor: 'var(--border)' }}>
        <div className="relative min-w-[200px] flex-1">
          <SearchIcon className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2" style={{ color: 'var(--text-dim)' }} />
          <input
            value={poolFilter}
            onChange={(e) => setPoolFilter(e.target.value)}
            placeholder={t('config.poolSearch')}
            className="w-full rounded-lg border py-2 pl-9 pr-3 text-sm outline-none transition focus:border-emerald-500/40"
            style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
          />
        </div>
        <select
          value={statusFilter}
          onChange={(e) => setStatusFilter(e.target.value as any)}
          className="rounded-lg border px-3 py-2 text-sm outline-none"
          style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text-sub)' }}
        >
          <option value="all">{t('config.statusAll')}</option>
          <option value="active">{t('config.statusActive')}</option>
          <option value="inactive">{t('config.statusInactive')}</option>
        </select>
        <button
          onClick={() => { setImpPreview(null); setImpErr(null); setShowImport(true) }}
          className="inline-flex items-center gap-1.5 rounded-lg border px-3 py-2 text-xs font-medium transition"
          style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
        >
          <Upload className="h-3.5 w-3.5" />{t('config.importTitle')}
        </button>
        {(cfg?.mihomoSync?.mode ?? 'local') !== 'file' && (
          <button
            onClick={doResync}
            disabled={impBusy}
            className="inline-flex items-center gap-1.5 rounded-lg border px-3 py-2 text-xs font-medium transition disabled:opacity-50"
            style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
          >
            <RefreshCw className={`h-3.5 w-3.5 ${impBusy ? 'animate-spin' : ''}`} />{t('config.resync')}
          </button>
        )}
        <button
          onClick={addPool}
          className="inline-flex items-center gap-1.5 rounded-lg px-3 py-2 text-xs font-medium text-white transition"
          style={{ background: 'var(--accent)' }}
        >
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
                    {copied ? (
                      <span className="text-xs text-emerald-600">{t('config.copySuccess')}</span>
                    ) : (
                      <button
                        onClick={() => copyUrl(p.proxyUrl || '', id)}
                        className="rounded p-1.5 hover:bg-emerald-500/5 transition"
                        style={{ color: 'var(--text-sub)' }}
                        title={t('config.copyUrl')}
                      >
                        <Copy className="h-3.5 w-3.5" />
                      </button>
                    )}
                    <button
                      onClick={() => testConnection(id)}
                      disabled={testing === id}
                      title={t('config.testConnection')}
                      className="rounded p-1.5 hover:bg-blue-500/5 transition disabled:opacity-40"
                      style={{ color: 'var(--text-sub)' }}
                    >
                      {testing === id ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Zap className="h-3.5 w-3.5" />}
                    </button>
                    <button onClick={() => editPool(id)} className="rounded p-1.5 hover:bg-blue-500/5 transition" style={{ color: 'var(--text-sub)' }}>
                      <Edit2 className="h-3.5 w-3.5" />
                    </button>
                    <button onClick={() => deletePool(id)} className="rounded p-1.5 hover:bg-red-500/5 transition" style={{ color: 'var(--text-sub)' }}>
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                </div>
                <div className="mt-2.5 text-xs font-mono break-all" style={{ color: 'var(--text-sub)' }}>{p.proxyUrl || '—'}</div>
                <div className="mt-1.5 flex flex-wrap items-center gap-2 text-[11px]" style={{ color: 'var(--text-dim)' }}>
                  <Badge tone={active ? 'green' : 'gray'}>{p.type || 'http'}</Badge>
                  <Badge tone="gray">{p.noProxy || '—'}</Badge>
                  <span className="font-mono">{used} {t('config.instances')}</span>
                  {testRes[id] && (
                    testRes[id].ok ? (
                      <span className="font-mono" style={{ color: 'var(--success, #10b981)' }}>{testRes[id].status} · {testRes[id].latencyMs}ms</span>
                    ) : (
                      <span className="truncate max-w-[280px] font-mono" style={{ color: 'var(--danger, #ef4444)' }} title={testRes[id].error}>{testRes[id].error}</span>
                    )
                  )}
                </div>
              </div>
            )
          })}
          {poolList.length === 0 && (
            <div className="px-6 py-10 text-center">
              <div className="mx-auto h-10 w-10 rounded-full bg-amber-500/10 flex items-center justify-center mb-3">
                <Link className="h-5 w-5 text-amber-500" />
              </div>
              <p className="text-sm text-center text-amber-700 mb-1">{t('config.noPools')}</p>
              <p className="text-xs text-center text-amber-500">{t('config.noPoolsDesc')}</p>
            </div>
          )}
        </div>
      </Card>

      {showImport && (
        <Modal
          open
          title={t('config.importTitle')}
          subtitle={t('config.importSubtitle')}
          onClose={() => setShowImport(false)}
          width="max-w-2xl"
          footer={
            <div className="flex gap-2">
              <button
                onClick={() => setShowImport(false)}
                className="flex-1 rounded-xl border px-4 py-2 text-sm font-medium outline-none"
                style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }}
              >
                {t('config.cancel')}
              </button>
              <button
                onClick={doPreview}
                disabled={impBusy}
                className="flex-1 rounded-xl border px-4 py-2 text-sm font-medium outline-none disabled:opacity-40"
                style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
              >
                {impBusy ? '…' : t('config.importPreview')}
              </button>
              <button
                onClick={doImport}
                disabled={impBusy || !impPreview}
                className="flex-1 rounded-xl bg-gradient-to-r from-emerald-500 to-emerald-600 px-4 py-2 text-sm font-medium text-white disabled:opacity-40"
              >
                {t('config.importCreate')}
              </button>
            </div>
          }
        >
          <div className="space-y-3">
            <p className="whitespace-pre-line text-xs leading-5" style={{ color: 'var(--text-sub)' }}>{t('config.importHint')}</p>
            <div className="flex gap-2">
              <button
                onClick={() => { setImpMode('local'); setImpPreview(null) }}
                className="flex-1 rounded-lg border px-3 py-2 text-xs font-medium"
                style={{
                  background: impMode === 'local' ? 'var(--accent)' : 'var(--panel-2)',
                  borderColor: 'var(--border)',
                  color: impMode === 'local' ? '#fff' : 'var(--text)',
                }}
              >
                {t('config.importLocal')}
              </button>
              <button
                onClick={() => { setImpMode('file'); setImpPreview(null) }}
                className="flex-1 rounded-lg border px-3 py-2 text-xs font-medium"
                style={{
                  background: impMode === 'file' ? 'var(--accent)' : 'var(--panel-2)',
                  borderColor: 'var(--border)',
                  color: impMode === 'file' ? '#fff' : 'var(--text)',
                }}
              >
                {t('config.importFile')}
              </button>
            </div>
            {impMode === 'local' ? (
              <div className="space-y-1">
                <label className="text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.importPath')}</label>
                <input
                  value={impForm.path}
                  onChange={(e) => setImpForm({ ...impForm, path: e.target.value })}
                  placeholder="/etc/mihomo/config.yaml"
                  className="w-full rounded border px-3 py-2 font-mono text-sm outline-none"
                  style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }}
                />
              </div>
            ) : (
              <div className="space-y-1">
                <label className="text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.importContent')}</label>
                <textarea
                  value={impForm.content}
                  onChange={(e) => setImpForm({ ...impForm, content: e.target.value })}
                  rows={8}
                  placeholder="listeners:\n  - name: ...\n    port: 10000"
                  className="w-full rounded border px-3 py-2 font-mono text-xs outline-none"
                  style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }}
                />
              </div>
            )}
            <div className="grid gap-3 sm:grid-cols-2">
              <div className="space-y-1">
                <label className="text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.importHost')}</label>
                <input
                  value={impForm.host}
                  onChange={(e) => setImpForm({ ...impForm, host: e.target.value })}
                  className="w-full rounded border px-3 py-2 text-sm outline-none"
                  style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }}
                />
              </div>
              <div className="space-y-1">
                <label className="text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.importPrefix')}</label>
                <input
                  value={impForm.prefix}
                  onChange={(e) => setImpForm({ ...impForm, prefix: e.target.value })}
                  placeholder="mihomo-"
                  className="w-full rounded border px-3 py-2 text-sm outline-none"
                  style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }}
                />
              </div>
            </div>
            <div className="flex items-center gap-2">
              <input
                id="imp-overwrite"
                type="checkbox"
                checked={impForm.overwrite}
                onChange={(e) => setImpForm({ ...impForm, overwrite: e.target.checked })}
                className="h-3.5 w-3.5"
              />
              <label htmlFor="imp-overwrite" className="text-xs" style={{ color: 'var(--text-sub)' }}>
                {t('config.importOverwrite')}
              </label>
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
                    <thead style={{ color: 'var(--text-dim)' }}>
                      <tr>
                        <th className="px-2 py-1 text-left">{t('config.importNode')}</th>
                        <th className="px-2 py-1 text-right">Port</th>
                        <th className="px-2 py-1 text-right">{t('config.importState')}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {(impPreview.listeners || []).map((l: any, i: number) => (
                        <tr key={i} style={{ borderTop: '1px solid var(--border)' }}>
                          <td className="px-2 py-1" style={{ color: 'var(--text)' }}>{l.name}</td>
                          <td className="px-2 py-1 text-right font-mono" style={{ color: 'var(--text-sub)' }}>{l.port}</td>
                          <td className="px-2 py-1 text-right font-mono" style={{ color: impMode === 'local' ? (l.listening ? '#10b981' : '#ef4444') : 'var(--text-dim)' }}>
                            {impMode === 'local' ? (l.listening ? t('config.importListening') : t('config.importClosed')) : '—'}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </div>
            )}
          </div>
        </Modal>
      )}

      {showPoolForm && (
        <Modal
          open
          title={editingPool ? t('config.editPool') : t('config.addPool')}
          subtitle={editingPool || ''}
          onClose={() => setShowPoolForm(false)}
          width="max-w-lg"
          footer={
            <div className="flex gap-2">
              <button
                onClick={() => setShowPoolForm(false)}
                className="flex-1 rounded-xl border px-4 py-2 text-sm font-medium outline-none transition"
                style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }}
              >
                {t('config.cancel')}
              </button>
              <button
                onClick={savePool}
                disabled={saving}
                className="flex-1 rounded-xl bg-gradient-to-r from-emerald-500 to-emerald-600 px-4 py-2 text-sm font-medium text-white transition disabled:opacity-40"
              >
                {t('config.save')}
              </button>
            </div>
          }
        >
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-2">
              <label className="flex items-center gap-1 text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.poolId')}</label>
              <input
                value={poolForm.id}
                onChange={(e) => setPoolForm({ ...poolForm, id: e.target.value })}
                disabled={!!editingPool}
                className="w-full rounded border px-3 py-2 text-sm outline-none"
                style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }}
              />
            </div>
            <div className="space-y-2">
              <label className="flex items-center gap-1 text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.proxyUrl')}</label>
              <input
                value={poolForm.proxyUrl}
                onChange={(e) => setPoolForm({ ...poolForm, proxyUrl: e.target.value })}
                className="w-full rounded border px-3 py-2 text-sm outline-none"
                style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }}
              />
            </div>
            <div className="space-y-2">
              <label className="flex items-center gap-1 text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.proxyType')}</label>
              <select
                value={poolForm.type}
                onChange={(e) => setPoolForm({ ...poolForm, type: e.target.value })}
                className="w-full rounded border px-3 py-2 text-sm outline-none"
                style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }}
              >
                <option value="http">HTTP</option>
                <option value="socks5">SOCKS5</option>
              </select>
            </div>
            <div className="space-y-2">
              <label className="flex items-center gap-1 text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.noProxy')}</label>
              <input
                value={poolForm.noProxy}
                onChange={(e) => setPoolForm({ ...poolForm, noProxy: e.target.value })}
                className="w-full rounded border px-3 py-2 text-sm outline-none"
                style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }}
              />
            </div>
            <div className="space-y-2">
              <label className="flex items-center gap-1 text-xs" style={{ color: 'var(--text-sub)' }}>{t('config.isActive')}</label>
              <select
                value={poolForm.isActive ? 'true' : 'false'}
                onChange={(e) => setPoolForm({ ...poolForm, isActive: e.target.value === 'true' })}
                className="w-full rounded border px-3 py-2 text-sm outline-none"
                style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }}
              >
                <option value="true">{t('config.yes')}</option>
                <option value="false">{t('config.no')}</option>
              </select>
            </div>
          </div>
        </Modal>
      )}

      {msg && (
        <Card className={`p-4 border rounded-xl ${msg.ok ? 'border-emerald-500/30 bg-emerald-500/5 text-emerald-600' : 'border-red-500/30 bg-red-500/5 text-red-600'}`}>
          <div className="flex items-center gap-2">
            {msg.ok ? <CheckCircle className="h-3 w-3" /> : <AlertCircle className="h-3 w-3" />}{msg.text}
          </div>
        </Card>
      )}
    </div>
  )
}


