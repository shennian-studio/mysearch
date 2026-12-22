import { useState, useEffect, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { Database, Plus, Loader2, Info, Play, Trash2, Power } from 'lucide-react'
import { Card, Badge } from '../components/Card'
import api from '../api'

// LibInsight 数据理解面板：先看数据长什么样，再自己写规则，再预演，最后自己决定执行。
//
// 设计立场（重要）：这个面板不含任何"什么算该清理"的预置判断。
// 同一份数据，有人想清、有人想留，都对。引擎只负责
//   1. 把事实摊开（形状 + 分布）
//   2. 让你把判断写成一条规则存下来
//   3. 执行前告诉你命中多少、长什么样
// 规则一条都不会预置，全部由使用者自己写。

function fmtTime(ms: number): string {
  if (!ms) return '-'
  const d = new Date(ms)
  return d.toLocaleDateString()
}

export function LibInsight() {
  const { t } = useTranslation()

  const [shape, setShape] = useState<any>(null)
  const [facets, setFacets] = useState<any[]>([])
  const [rules, setRules] = useState<any[]>([])
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null)

  const [loading, setLoading] = useState(false)
  const [previews, setPreviews] = useState<Record<string, any>>({})
  const [previewLoading, setPreviewLoading] = useState(false)
  const [applyLoading, setApplyLoading] = useState<string | null>(null)

  // 新建规则表单
  const [rname, setRname] = useState('')
  const [rquery, setRquery] = useState('')
  const [rprovider, setRprovider] = useState('')
  const [rtitle, setRtitle] = useState('')
  const [rnote, setRnote] = useState('')
  const [saveLoading, setSaveLoading] = useState(false)

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const [sh, fa, ru] = await Promise.all([
        api.libShape().catch(() => null),
        api.libFacets({ limit: 15 }).catch(() => null),
        api.libRules().catch(() => null),
      ])
      if (sh) setShape(sh.shape)
      if (fa) setFacets(fa.facets ?? [])
      if (ru) setRules(ru.rules ?? [])
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    load()
  }, [load])

  const saveRule = async () => {
    const filter: any = {}
    if (rquery.trim()) filter.query = rquery.trim()
    if (rprovider.trim()) filter.provider = rprovider.trim()
    if (rtitle.trim()) filter.title_like = rtitle.trim()
    if (!rname.trim()) {
      setMsg({ ok: false, text: t('lib.rulesFilterRequired') })
      return
    }
    if (Object.keys(filter).length === 0) {
      setMsg({ ok: false, text: t('lib.rulesFilterRequired') })
      return
    }
    setSaveLoading(true)
    setMsg(null)
    try {
      await api.libSaveRule({ name: rname.trim(), filter, enabled: true, note: rnote.trim() })
      setMsg({ ok: true, text: t('lib.rulesSaved', { name: rname.trim() }) })
      setRname('')
      setRquery('')
      setRprovider('')
      setRtitle('')
      setRnote('')
      load()
    } catch (err: any) {
      setMsg({ ok: false, text: t('lib.rulesFailSave', { err: err.message }) })
    } finally {
      setSaveLoading(false)
    }
  }

  const removeRule = async (name: string) => {
    setMsg(null)
    try {
      await api.libDeleteRule(name)
      setMsg({ ok: true, text: t('lib.rulesDeleted', { name }) })
      load()
    } catch (err: any) {
      setMsg({ ok: false, text: t('lib.rulesFailDelete', { err: err.message }) })
    }
  }

  const toggleRule = async (name: string, enabled: boolean) => {
    setMsg(null)
    try {
      await api.libToggleRule(name, enabled)
      load()
    } catch (err: any) {
      setMsg({ ok: false, text: t('lib.rulesFailSave', { err: err.message }) })
    }
  }

  const previewRules = async () => {
    setPreviewLoading(true)
    setMsg(null)
    try {
      const r = await api.libPreviewRules(false)
      const map: Record<string, any> = {}
      for (const p of r.previews ?? []) map[p.name] = p
      setPreviews(map)
    } catch (err: any) {
      setMsg({ ok: false, text: t('lib.rulesFailApply', { err: err.message }) })
    } finally {
      setPreviewLoading(false)
    }
  }

  const applyRule = async (name: string) => {
    setApplyLoading(name)
    setMsg(null)
    try {
      const r = await api.libApplyRule(name, false)
      setMsg({ ok: true, text: t('lib.rulesApplied', { name, n: r.deleted }) })
      setPreviews((p) => {
        const n = { ...p }
        delete n[name]
        return n
      })
      load()
    } catch (err: any) {
      setMsg({ ok: false, text: t('lib.rulesFailApply', { err: err.message }) })
    } finally {
      setApplyLoading(null)
    }
  }

  const dimLabel: Record<string, string> = {
    query: 'lib.rulesFilterQuery',
    provider: 'lib.rulesFilterProvider',
    source_type: 'lib.purgeSourceType',
    day: 'lib.shapeSpan',
  }

  return (
    <div className="space-y-6">
      {msg && (
        <div
          className="rounded-xl border px-4 py-2 text-sm"
          style={{
            borderColor: msg.ok ? 'rgba(16,185,129,.4)' : 'rgba(239,68,68,.4)',
            background: msg.ok ? 'rgba(16,185,129,.08)' : 'rgba(239,68,68,.08)',
            color: msg.ok ? '#10b981' : '#ef4444',
          }}
        >
          {msg.text}
        </div>
      )}

      {/* 数据长什么样 */}
      <Card className="p-6">
        <div className="mb-3 flex items-center gap-2 text-sm font-semibold" style={{ color: 'var(--text)' }}>
          <Database className="h-4 w-4" />{t('lib.shapeTitle')}
        </div>
        <p className="mb-4 text-sm" style={{ color: 'var(--text-sub)' }}>{t('lib.shapeDesc')}</p>
        {shape ? (
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
            {[
              [t('lib.shapeTotal'), shape.total],
              [t('lib.shapeDistinctHash'), shape.distinct_hash],
              [t('lib.shapeDistinctUrl'), shape.distinct_url],
              [t('lib.shapeDistinctQuery'), shape.distinct_query],
              [t('lib.shapeDupRows'), shape.duplicate_rows],
              [t('lib.shapeSharedGroups'), shape.shared_hash_groups],
              [t('lib.shapeEmptySnippet'), shape.empty_snippet],
              [t('lib.shapeSpan'), `${fmtTime(shape.oldest)} ~ ${fmtTime(shape.newest)}`],
            ].map(([label, val], i) => (
              <div key={i} className="rounded-xl border p-3" style={{ borderColor: 'var(--border)' }}>
                <div className="text-[10px]" style={{ color: 'var(--text-sub)' }}>{label}</div>
                <div className="mt-1 text-lg font-semibold" style={{ color: 'var(--text)' }}>{val}</div>
              </div>
            ))}
          </div>
        ) : (
          <div className="text-xs" style={{ color: 'var(--text-dim)' }}>
            {loading ? <Loader2 className="h-4 w-4 animate-spin" /> : t('lib.facetsEmpty')}
          </div>
        )}
      </Card>

      {/* 取值分布 */}
      <Card className="p-6">
        <div className="mb-3 flex items-center gap-2 text-sm font-semibold" style={{ color: 'var(--text)' }}>
          <Info className="h-4 w-4" />{t('lib.facetsTitle')}
        </div>
        <p className="mb-4 text-sm" style={{ color: 'var(--text-sub)' }}>{t('lib.facetsDesc')}</p>
        <div className="space-y-5">
          {facets.map((f) => (
            <div key={f.dimension}>
              <div className="mb-2 flex items-center gap-2 text-xs font-semibold" style={{ color: 'var(--text)' }}>
                <Badge tone="blue">{f.dimension}</Badge>
                <span style={{ color: 'var(--text-dim)' }}>
                  {t('lib.facetsDistinct', { n: f.distinct })}
                </span>
              </div>
              <div className="space-y-1">
                {(f.buckets ?? []).map((b: any, i: number) => {
                  const pct = f.total ? (b.count / f.total) * 100 : 0
                  return (
                    <div key={i} className="flex items-center gap-2 text-[11px]">
                      <span className="w-56 shrink-0 truncate font-mono" style={{ color: 'var(--text)' }} title={b.value}>
                        {b.value}
                      </span>
                      <div className="h-2 flex-1 overflow-hidden rounded-full" style={{ background: 'var(--panel-2)' }}>
                        <div
                          className="h-full rounded-full"
                          style={{ width: `${Math.min(pct, 100)}%`, background: 'rgba(59,130,246,.6)' }}
                        />
                      </div>
                      <span className="w-14 shrink-0 text-right font-mono" style={{ color: 'var(--text-sub)' }}>
                        {b.count}
                      </span>
                    </div>
                  )
                })}
              </div>
            </div>
          ))}
          {facets.length === 0 && (
            <div className="text-xs" style={{ color: 'var(--text-dim)' }}>{t('lib.facetsEmpty')}</div>
          )}
        </div>
      </Card>

      {/* 我的规则 */}
      <Card className="p-6">
        <div className="mb-3 flex items-center gap-2 text-sm font-semibold" style={{ color: 'var(--text)' }}>
          <Plus className="h-4 w-4" />{t('lib.rulesTitle')}
        </div>
        <p className="mb-4 text-sm" style={{ color: 'var(--text-sub)' }}>{t('lib.rulesDesc')}</p>

        {/* 新建 */}
        <div className="rounded-xl border p-4" style={{ borderColor: 'var(--border)' }}>
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-[10px]" style={{ color: 'var(--text-sub)' }}>{t('lib.rulesName')}</label>
              <input
                value={rname}
                onChange={(e) => setRname(e.target.value)}
                placeholder={t('lib.rulesName')}
                className="w-full rounded-lg border px-3 py-2 text-sm outline-none"
                style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
              />
            </div>
            <div>
              <label className="mb-1 block text-[10px]" style={{ color: 'var(--text-sub)' }}>{t('lib.rulesNote')}</label>
              <input
                value={rnote}
                onChange={(e) => setRnote(e.target.value)}
                placeholder={t('lib.rulesNote')}
                className="w-full rounded-lg border px-3 py-2 text-sm outline-none"
                style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
              />
            </div>
            <div>
              <label className="mb-1 block text-[10px]" style={{ color: 'var(--text-sub)' }}>{t('lib.rulesFilterQuery')}</label>
              <input
                value={rquery}
                onChange={(e) => setRquery(e.target.value)}
                placeholder="test"
                className="w-full rounded-lg border px-3 py-2 text-sm outline-none"
                style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
              />
            </div>
            <div>
              <label className="mb-1 block text-[10px]" style={{ color: 'var(--text-sub)' }}>{t('lib.rulesFilterProvider')}</label>
              <input
                value={rprovider}
                onChange={(e) => setRprovider(e.target.value)}
                placeholder="mcp-tavily"
                className="w-full rounded-lg border px-3 py-2 text-sm outline-none"
                style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
              />
            </div>
            <div>
              <label className="mb-1 block text-[10px]" style={{ color: 'var(--text-sub)' }}>{t('lib.rulesFilterTitle')}</label>
              <input
                value={rtitle}
                onChange={(e) => setRtitle(e.target.value)}
                placeholder="Login"
                className="w-full rounded-lg border px-3 py-2 text-sm outline-none"
                style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
              />
            </div>
          </div>
          <div className="mt-3 flex flex-wrap items-center gap-2">
            <button
              onClick={saveRule}
              disabled={saveLoading}
              className="inline-flex items-center gap-2 rounded-xl bg-gradient-to-r from-emerald-500 to-emerald-600 px-4 py-2 text-sm font-semibold text-white shadow-lg shadow-emerald-500/20 transition disabled:opacity-40"
            >
              {saveLoading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Plus className="h-4 w-4" />}
              {saveLoading ? t('lib.rulesSaving') : t('lib.rulesSave')}
            </button>
            <button
              onClick={previewRules}
              disabled={previewLoading || rules.length === 0}
              className="inline-flex items-center gap-2 rounded-xl border px-4 py-2 text-sm font-semibold transition disabled:opacity-40"
              style={{ borderColor: 'var(--border)', color: 'var(--text)' }}
            >
              {previewLoading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Play className="h-4 w-4" />}
              {previewLoading ? t('lib.rulesPreviewing') : t('lib.rulesPreview')}
            </button>
          </div>
        </div>

        {/* 规则列表 */}
        <div className="mt-4 space-y-2">
          {rules.length === 0 && (
            <div className="rounded-xl border px-4 py-3 text-xs" style={{ borderColor: 'var(--border)', color: 'var(--text-dim)' }}>
              {t('lib.rulesNone')}
            </div>
          )}
          {rules.map((r) => {
            const p = previews[r.name]
            return (
              <div key={r.name} className="rounded-xl border px-4 py-3" style={{ borderColor: 'var(--border)' }}>
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-sm font-semibold" style={{ color: 'var(--text)' }}>{r.name}</span>
                  <Badge tone={r.enabled ? 'green' : 'gray'}>
                    {r.enabled ? t('lib.rulesEnabled') : t('lib.rulesDisabled')}
                  </Badge>
                  {r.note && (
                    <span className="text-[11px]" style={{ color: 'var(--text-dim)' }}>{r.note}</span>
                  )}
                  <div className="ml-auto flex items-center gap-1">
                    <button
                      onClick={() => toggleRule(r.name, !r.enabled)}
                      className="rounded p-1.5 transition hover:bg-white/5"
                      title={r.enabled ? t('lib.rulesDisabled') : t('lib.rulesEnabled')}
                    >
                      <Power className="h-3.5 w-3.5" style={{ color: r.enabled ? '#10b981' : 'var(--text-dim)' }} />
                    </button>
                    <button
                      onClick={() => removeRule(r.name)}
                      className="rounded p-1.5 transition hover:bg-red-500/10"
                      title={t('lib.rulesDelete')}
                    >
                      <Trash2 className="h-3.5 w-3.5 text-red-500" />
                    </button>
                  </div>
                </div>
                <div className="mt-2 flex flex-wrap items-center gap-2 text-[11px]" style={{ color: 'var(--text-sub)' }}>
                  <span className="font-mono" style={{ color: 'var(--text-dim)' }}>
                    {Object.entries(r.filter ?? {})
                      .filter(([, v]) => v !== '' && v !== 0)
                      .map(([k, v]) => `${k}=${v}`)
                      .join('  ')}
                  </span>
                  {p && (
                    <span className="ml-auto" style={{ color: p.matched > 0 ? '#f59e0b' : 'var(--text-dim)' }}>
                      {p.matched > 0 ? t('lib.rulesMatched', { n: p.matched }) : t('lib.rulesNoMatch')}
                    </span>
                  )}
                  {p && p.matched > 0 && (
                    <button
                      onClick={() => applyRule(r.name)}
                      disabled={applyLoading === r.name}
                      className="inline-flex items-center gap-1 rounded-lg bg-red-500/90 px-2.5 py-1 text-[11px] font-semibold text-white transition disabled:opacity-40"
                    >
                      {applyLoading === r.name ? (
                        <Loader2 className="h-3 w-3 animate-spin" />
                      ) : (
                        <Trash2 className="h-3 w-3" />
                      )}
                      {t('lib.rulesApply')}
                    </button>
                  )}
                </div>
                {p && (p.sample ?? []).length > 0 && (
                  <ul className="mt-2 space-y-0.5">
                    {p.sample.map((s: string, i: number) => (
                      <li key={i} className="truncate text-[10px]" style={{ color: 'var(--text-dim)' }}>• {s}</li>
                    ))}
                  </ul>
                )}
              </div>
            )
          })}
        </div>
      </Card>
    </div>
  )
}

export default LibInsight
