import { useState, useEffect } from 'react'
import { useTranslation } from 'react-i18next'
import { Search, Loader2, Database, Layers, Server, Upload, Paperclip, CheckCircle, AlertCircle, BarChart3 } from 'lucide-react'
import { Card, StatCard, Badge } from '../components/Card'
import api from '../api'
import type { Status, Result } from '../types'

export function KnowledgePage() {
  const { t } = useTranslation()
  const it = t('import', { returnObjects: true }) as any
  const [q, setQ] = useState('')
  const [res, setRes] = useState<any>(null)
  const [loading, setLoading] = useState(false)
  const [stats, setStats] = useState<Status>({})
  const [text, setText] = useState('')
  const [file, setFile] = useState<File | null>(null)
  const [iloading, setIloading] = useState(false)
  const [imsg, setImsg] = useState<{ ok: boolean; text: string } | null>(null)

  useEffect(() => {
    api.status().then(setStats).catch(() => {})
  }, [])

  const run = async (e?: React.FormEvent) => {
    e?.preventDefault()
    setLoading(true)
    try {
      setRes(await api.knowledge(q))
    } catch {
      setRes({ results: [] })
    } finally {
      setLoading(false)
    }
  }

  const importRun = async () => {
    let items: any[] = null
    if (file) {
      const buf = await file.arrayBuffer()
      try {
        items = JSON.parse(new TextDecoder().decode(buf))
      } catch {
        items = null
      }
    } else if (text.trim()) {
      try {
        items = JSON.parse(text)
      } catch {
        items = null
      }
    }
    if (!items || !Array.isArray(items)) {
      setImsg({ ok: false, text: t('import.fail', { err: '不是有效的 JSON 数组' }) })
      return
    }
    setIloading(true)
    setImsg(null)
    try {
      const r = await api.import(items)
      setImsg({ ok: true, text: t('import.success', { n: r.imported }) })
      setText('')
      setFile(null)
    } catch (err: any) {
      setImsg({ ok: false, text: t('import.fail', { err: err.message }) })
    } finally {
      setIloading(false)
    }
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
            <input
              value={q}
              onChange={(e) => setQ(e.target.value)}
              placeholder={t('knowledge.placeholder')}
              className="w-full rounded-xl border py-3.5 pl-12 pr-4 text-sm outline-none focus:border-emerald-500/50"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            />
          </div>
          <button
            type="submit"
            disabled={loading}
            className="inline-flex items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-emerald-500 to-emerald-600 px-7 py-3.5 text-sm font-semibold text-white disabled:opacity-40"
          >
            {loading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Search className="h-4 w-4" />}{t('knowledge.query')}
          </button>
        </form>
      </Card>
      {res && (
        <div className="space-y-3">
          <div className="flex items-center gap-2 px-1 text-xs" style={{ color: 'var(--text-sub)' }}>
            <BarChart3 className="h-3.5 w-3.5" />
            {t('knowledge.total')} <span className="font-mono text-emerald-400">{res.total ?? 0}</span> {t('knowledge.hits')} {res.results?.length ?? 0}
          </div>
          {(res.results ?? []).map((h: any) => (
            <Card key={h.id} className="p-5">
              <div className="flex flex-wrap items-center gap-2">
                <Badge tone="green"><CheckCircle className="h-3 w-3" />{t('status.rate')} {h.confidence}</Badge>
                {h.provider && <Badge tone="blue">{h.provider}</Badge>}
              </div>
              <div className="mt-3 space-y-1.5">
                {(h.results ?? []).slice(0, 6).map((r: Result, i: number) => (
                  <div key={i} className="flex items-start gap-2 text-sm" style={{ color: 'var(--text-sub)' }}>
                    <span className="text-emerald-500/60">·</span>
                    {r.url && /^https?:\/\//.test(r.url) ? (
                      <a href={r.url} target="_blank" rel="noreferrer" className="truncate hover:text-blue-400 hover:underline">
                        {r.title || r.url}
                      </a>
                    ) : (
                      <span className="truncate">{r.title || r.url || '-'}</span>
                    )}
                  </div>
                ))}
              </div>
            </Card>
          ))}
          {!res.results?.length && <Card className="p-10 text-center text-sm" style={{ color: 'var(--text-dim)' }}>{t('knowledge.noHit')}</Card>}
        </div>
      )}
      {!res && (
        <Card className="p-12 text-center">
          <div className="mx-auto flex h-14 w-14 items-center justify-center rounded-2xl" style={{ background: 'rgba(59,130,246,.1)' }}>
            <Database className="h-7 w-7 text-blue-400" />
          </div>
          <p className="mt-4 text-sm" style={{ color: 'var(--text-sub)' }}>{t('knowledge.empty')}</p>
        </Card>
      )}

      {/* 侧导入（并入知识库） */}
      <Card className="p-6">
        <div className="mb-4 flex items-center gap-2 text-sm font-semibold" style={{ color: 'var(--text)' }}>
          <Upload className="h-4 w-4" />{it.title}
        </div>
        <p className="mb-4 text-sm" style={{ color: 'var(--text-sub)' }}>{it.desc}</p>
        <div className="relative flex-1">
          <textarea
            value={text}
            onChange={(e) => {
              setText(e.target.value)
              setFile(null)
            }}
            placeholder={it.placeholder}
            className="w-full rounded-xl border py-4 pl-4 pr-4 text-sm outline-none"
            rows={12}
            style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
          />
        </div>
        <div className="mt-4 flex items-center gap-3">
          <label className="flex items-center gap-2 cursor-pointer rounded-lg border px-3 py-2 text-xs" style={{ borderColor: 'var(--border)', color: 'var(--text-sub)', background: 'var(--panel-2)' }}>
            <input type="file" accept=".json" hidden onChange={(e) => { setFile(e.target.files?.[0] ?? null); if (e.target.files?.[0]) setText('') }} />
            <Paperclip className="h-3.5 w-3.5" />{it.fileLabel}
          </label>
          <button
            onClick={importRun}
            disabled={iloading || (!text.trim() && !file)}
            className="inline-flex items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-emerald-500 to-emerald-600 px-7 py-3.5 text-sm font-semibold text-white shadow-lg shadow-emerald-500/20 transition disabled:opacity-40"
          >
            {iloading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Paperclip className="h-4 w-4" />}{iloading ? it.importing : it.importBtn}
          </button>
        </div>
        <div className="mt-3 p-3 rounded-lg text-xs" style={{ background: 'var(--border)' }}>{it.example}</div>
        {imsg && (
          <Card className={`p-4 border rounded-lg ${imsg.ok ? 'border-emerald-500/30 bg-emerald-500/5 text-emerald-600' : 'border-red-500/30 bg-red-500/5 text-red-600'}`}>
            <div className="flex items-center gap-2">
              {imsg.ok ? <CheckCircle className="h-3 w-3" /> : <AlertCircle className="h-3 w-3" />}{imsg.text}
            </div>
          </Card>
        )}
      </Card>
    </div>
  )
}
