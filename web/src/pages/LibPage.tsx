import { useState, useCallback, useEffect } from 'react'
import { useTranslation } from 'react-i18next'
import { Search, Trash2, Database, Plus, Loader2, Info, CheckCircle, AlertCircle, Activity } from 'lucide-react'
import { Card, StatCard, Badge } from '../components/Card'
import { LibInsight } from '../components/LibInsight'
import api from '../api'

// fmtBytes 把字节数格式化成人类可读（B/KB/MB/GB），运维面板统一用它显示体积。
function fmtBytes(n: number): string {
  if (!n || n <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB']
  let i = 0
  let v = n
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  return `${v.toFixed(i === 0 ? 0 : 2)} ${units[i]}`
}

export function LibPage() {
  const { t } = useTranslation()
  const it = t('lib', { returnObjects: true }) as any

  const [q, setQ] = useState('')
  const [res, setRes] = useState<any>(null)
  const [loading, setLoading] = useState(false)
  const [dloading, setDloading] = useState<Set<string>>(new Set())
  const [dedupLoading, setDedupLoading] = useState(false)
  const [imsg, setImsg] = useState<{ ok: boolean; text: string } | null>(null)

  // 导入表单
  const [iq, setIq] = useState('')
  const [ip, setIp] = useState('')
  const [ir, setIr] = useState('')
  const [iloading, setIloading] = useState(false)

  // 索引管理状态
  const [indexStats, setIndexStats] = useState<any>(null)
  const [indexDict, setIndexDict] = useState<any>(null)
  const [indexDoc, setIndexDoc] = useState<any>(null)
  const [dictField, setDictField] = useState('title')
  const [docId, setDocId] = useState('')
  const [dictLoading, setDictLoading] = useState(false)
  const [docLoading, setDocLoading] = useState(false)
  // Journal mode（SQLite 日志模式，WAL/DELETE 等）
  const [journalMode, setJournalMode] = useState<string | null>(null)
  const [journalLoading, setJournalLoading] = useState(false)
  const [journalModeInput, setJournalModeInput] = useState('')

  const loadIndexStats = async () => {
    try {
      const s = await api.libIndexStats()
      setIndexStats(s)
    } catch {}
  }

  const loadJournalMode = async () => {
    setJournalLoading(true)
    try {
      const m = await api.libJournalMode.get()
      setJournalMode(m.mode)
    } catch {
      setJournalMode(null)
    } finally {
      setJournalLoading(false)
    }
  }

  const handleSetJournalMode = async () => {
    if (!journalModeInput) return
    setJournalLoading(true)
    try {
      const m = await api.libJournalMode.set(journalModeInput)
      setJournalMode(m.mode)
      setJournalModeInput('')
      setImsg({ ok: true, text: t('lib.journalModeSet', { mode: m.mode }) })
    } catch (err: any) {
      setImsg({ ok: false, text: t('lib.failSetJournalMode', { err: err.message }) })
    } finally {
      setJournalLoading(false)
    }
  }

  const loadIndexDict = async () => {
    setDictLoading(true)
    try {
      const d = await api.libIndexDict(dictField)
      setIndexDict(d)
    } catch {
      setIndexDict(null)
    } finally {
      setDictLoading(false)
    }
  }

  const loadIndexDoc = async () => {
    setDocLoading(true)
    try {
      const d = await api.libIndexDoc(docId)
      setIndexDoc(d)
    } catch {
      setIndexDoc(null)
    } finally {
      setDocLoading(false)
    }
  }

  const run = useCallback(async () => {
    setLoading(true)
    try {
      setRes(await api.libSearch(q))
    } catch {
      setRes({ results: [], total: 0 })
    } finally {
      setLoading(false)
    }
  }, [q])

  useEffect(() => {
    run()
    loadIndexStats()
    loadJournalMode()
  }, [run])

  const del = async (contentHash: string) => {
    setDloading((s) => new Set([...s, contentHash]))
    try {
      await api.libDelete(contentHash)
      setRes((prev) => {
        if (!prev) return prev
        return {
          ...prev,
          results: prev.results.filter((r: any) => r.content_hash !== contentHash),
          total: Math.max(0, (prev.total ?? 0) - 1),
        }
      })
      setImsg({ ok: true, text: t('lib.deleted') })
    } catch {
      setImsg({ ok: false, text: t('lib.failDelete') })
    } finally {
      setDloading((s) => {
        const n = new Set(s)
        n.delete(contentHash)
        return n
      })
    }
  }

  const importRun = async () => {
    let results: any[] = []
    try {
      results = JSON.parse(ir)
    } catch {
      setImsg({ ok: false, text: t('lib.importFail', { err: 'results 不是有效的 JSON 数组' }) })
      return
    }
    if (!Array.isArray(results)) {
      setImsg({ ok: false, text: t('lib.importFail', { err: 'results 不是有效的 JSON 数组' }) })
      return
    }
    setIloading(true)
    setImsg(null)
    try {
      const r = await api.libImport({ query: iq, provider: ip, results })
      setImsg({ ok: true, text: t('lib.imported', { n: r.imported }) })
      setIr('')
      run()
    } catch (err: any) {
      setImsg({ ok: false, text: t('lib.importFail', { err: err.message }) })
    } finally {
      setIloading(false)
    }
  }

  const dedupRun = async () => {
    setDedupLoading(true)
    setImsg(null)
    try {
      const r = await api.libDedup()
      setImsg({ ok: true, text: t('lib.deduped', { n: r.deleted }) })
      run()
    } catch (err: any) {
      setImsg({ ok: false, text: t('lib.failDedup', { err: err.message }) })
    } finally {
      setDedupLoading(false)
    }
  }

  // ---------- 数据库运维 ----------
  const [dedupPreviewLoading, setDedupPreviewLoading] = useState(false)
  const [pq, setPq] = useState('')
  const [pp, setPp] = useState('')
  const [pst, setPst] = useState('')
  const [ptl, setPtl] = useState('')
  const [pbefore, setPbefore] = useState('')
  const [purgeLoading, setPurgeLoading] = useState(false)
  const [purgePreview, setPurgePreview] = useState<any>(null)
  const [vacuumLoading, setVacuumLoading] = useState(false)
  const [resyncLoading, setResyncLoading] = useState(false)

  const dedupPreviewRun = async () => {
    setDedupPreviewLoading(true)
    setImsg(null)
    try {
      const r = await api.libDedup(true)
      setImsg({ ok: true, text: t('lib.dedupPreviewed', { n: r.matched ?? 0 }) })
    } catch (err: any) {
      setImsg({ ok: false, text: t('lib.failDedup', { err: err.message }) })
    } finally {
      setDedupPreviewLoading(false)
    }
  }

  // 组装非空过滤条件；空条件会被后端拒绝，这里先在前端拦住给出提示
  const buildPurgeFilter = () => {
    const f: any = {}
    if (pq.trim()) f.query = pq.trim()
    if (pp.trim()) f.provider = pp.trim()
    if (pst.trim()) f.source_type = pst.trim()
    if (ptl.trim()) f.title_like = ptl.trim()
    if (pbefore) f.before = new Date(pbefore).getTime()
    return f
  }

  const purgePreviewRun = async () => {
    const f = buildPurgeFilter()
    if (Object.keys(f).length === 0) {
      setImsg({ ok: false, text: t('lib.purgeEmpty') })
      return
    }
    setPurgeLoading(true)
    setImsg(null)
    setPurgePreview(null)
    try {
      const r = await api.libPurge(f, true)
      setPurgePreview(r)
      setImsg({ ok: true, text: t('lib.purgeMatched', { n: r.matched, d: 0 }) })
    } catch (err: any) {
      setImsg({ ok: false, text: t('lib.failPurge', { err: err.message }) })
    } finally {
      setPurgeLoading(false)
    }
  }

  const purgeRun = async () => {
    const f = buildPurgeFilter()
    if (Object.keys(f).length === 0) {
      setImsg({ ok: false, text: t('lib.purgeEmpty') })
      return
    }
    setPurgeLoading(true)
    setImsg(null)
    try {
      const r = await api.libPurge(f, false)
      const kept = r.kept ? t('lib.purgeKept', { n: r.kept }) : ''
      setImsg({ ok: true, text: t('lib.purged', { n: r.deleted }) + ' ' + t('lib.purgeMatched', { n: r.matched, d: r.deleted }) + kept })
      setPurgePreview(null)
      run()
    } catch (err: any) {
      setImsg({ ok: false, text: t('lib.failPurge', { err: err.message }) })
    } finally {
      setPurgeLoading(false)
    }
  }

  const vacuumRun = async () => {
    setVacuumLoading(true)
    setImsg(null)
    try {
      const r = await api.libVacuum()
      setImsg({ ok: true, text: t('lib.vacuumDone', { freed: fmtBytes(r.freed), before: fmtBytes(r.size_before), after: fmtBytes(r.size_after) }) })
    } catch (err: any) {
      setImsg({ ok: false, text: t('lib.failVacuum', { err: err.message }) })
    } finally {
      setVacuumLoading(false)
    }
  }

  const resyncRun = async () => {
    setResyncLoading(true)
    setImsg(null)
    try {
      await api.libResync()
      setImsg({ ok: true, text: t('lib.resyncDone') })
      loadIndexStats()
    } catch (err: any) {
      setImsg({ ok: false, text: t('lib.failResync', { err: err.message }) })
    } finally {
      setResyncLoading(false)
    }
  }

  const items = (res?.results ?? []) as any[]

  return (
    <div className="mx-auto max-w-6xl space-y-6">
      <Card className="p-6">
        <div className="mb-4 flex items-center gap-2 text-sm font-semibold" style={{ color: 'var(--text)' }}>
          <Database className="h-4 w-4" />{t('lib.title')}
        </div>
        <p className="mb-4 text-sm" style={{ color: 'var(--text-sub)' }}>{it.desc}</p>
        <div className="grid gap-3 sm:grid-cols-3">
          <div className="col-span-2 relative">
            <Search className="absolute left-3 top-3 h-4 w-4" style={{ color: 'var(--text-sub)' }} />
            <input
              value={q}
              onChange={(e) => setQ(e.target.value)}
              onKeyDown={(e) => e.key === 'Enter' && run()}
              placeholder={it.placeholder}
              className="w-full rounded-xl border py-2.5 pl-10 pr-4 text-sm outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            />
          </div>
          <button
            onClick={run}
            disabled={loading}
            className="inline-flex items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-emerald-500 to-emerald-600 px-7 py-2.5 text-sm font-semibold text-white shadow-lg shadow-emerald-500/20 transition disabled:opacity-40"
          >
            {loading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Search className="h-4 w-4" />}
            {loading ? t('lib.searching') : t('lib.search')}
          </button>
          <button
            onClick={dedupRun}
            disabled={dedupLoading}
            className="inline-flex items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-amber-500 to-amber-600 px-6 py-2.5 text-sm font-semibold text-white shadow-lg shadow-amber-500/20 transition disabled:opacity-40"
          >
            {dedupLoading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Trash2 className="h-4 w-4" />}
            {dedupLoading ? t('lib.deduping') : t('lib.dedup')}
          </button>
        </div>
        <div className="mt-4 flex items-center gap-3 text-sm">
          <StatCard
            icon={Database}
            label={t('lib.total')}
            value={res?.total ?? 0}
            color="#3b82f6"
          />
          {res?.query && (
            <span className="px-3 py-1 rounded bg-emerald-500/10 text-emerald-600 text-[10px] border border-emerald-500/20">
              {t('lib.fromLib', { q: res.query })}
            </span>
          )}
        </div>
      </Card>

      {/* 导入 */}
      <Card className="p-6 overflow-hidden">
        <div className="mb-4 flex items-center gap-2 text-sm font-semibold" style={{ color: 'var(--text)' }}>
          <Plus className="h-4 w-4" />{it.importTitle}
        </div>
        <p className="mb-3 text-sm" style={{ color: 'var(--text-sub)' }}>{it.importDesc}</p>
        <div className="grid gap-3 sm:grid-cols-4">
          <div>
            <label className="block text-[10px] mb-1" style={{ color: 'var(--text-sub)' }}>{it.importQuery}</label>
            <input
              value={iq}
              onChange={(e) => setIq(e.target.value)}
              placeholder="golang regexp"
              className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            />
          </div>
          <div>
            <label className="block text-[10px] mb-1" style={{ color: 'var(--text-sub)' }}>{it.importProvider}</label>
            <input
              value={ip}
              onChange={(e) => setIp(e.target.value)}
              placeholder="manual"
              className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            />
          </div>
          <div className="col-span-2">
            <label className="block text-[10px] mb-1" style={{ color: 'var(--text-sub)' }}>{it.importResults}</label>
            <textarea
              value={ir}
              onChange={(e) => setIr(e.target.value)}
              rows={3}
              placeholder='[{"title":"Go Regexp","url":"https://example.com","snippet":"Go regexp syntax","position":1}]'
              className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none font-mono text-[11px]"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            />
          </div>
          <div className="col-span-2 flex items-end">
            <button
              onClick={importRun}
              disabled={iloading}
              className="inline-flex items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-emerald-500 to-emerald-600 px-7 py-2.5 text-sm font-semibold text-white shadow-lg shadow-emerald-500/20 transition disabled:opacity-40"
            >
              {iloading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Plus className="h-4 w-4" />}
              {iloading ? t('lib.importing') : it.importBtn}
            </button>
          </div>
        </div>
        {imsg && (
          <div className={`mt-3 p-3 rounded-xl text-sm ${
            imsg.ok ? 'border-emerald-500/30 bg-emerald-500/5 text-emerald-600' : 'border-red-500/30 bg-red-500/5 text-red-600'
          }`}>
            {imsg.ok ? <CheckCircle className="h-4 w-4 mr-2" /> : <AlertCircle className="h-4 w-4 mr-2" />}
            {imsg.text}
          </div>
        )}
      </Card>

      {/* 索引管理 */}
      <Card className="p-6 overflow-hidden">
        <div className="mb-4 flex items-center gap-2 text-sm font-semibold" style={{ color: 'var(--text)' }}>
          <Database className="h-4 w-4" />{t('lib.indexTitle')}
        </div>
        <p className="mb-4 text-sm" style={{ color: 'var(--text-sub)' }}>{t('lib.indexDesc')}</p>

        {/* 统计 */}
        <div className="mb-4 grid gap-3 sm:grid-cols-4">
          <StatCard
            icon={Database}
            label={t('lib.indexDocs')}
            value={indexStats?.doc_count ?? 0}
            color="#3b82f6"
          />
          <StatCard
            icon={Search}
            label={t('lib.indexFields')}
            value={indexStats?.fields?.length ?? 0}
            color="#10b981"
          />
          <StatCard
            icon={Info}
            label={t('lib.indexDiskSize')}
            value={((indexStats?.disk_size ?? 0) / 1024 / 1024).toFixed(2)}
            sub="MB"
            color="#8b5cf6"
          />
          <StatCard
            icon={Activity}
            label={t('lib.journalMode')}
            value={journalMode ?? '—'}
            color="#6366f1"
          />
          <div className="flex items-end">
            <div className="flex gap-1">
              <input
                value={journalModeInput}
                onChange={(e) => setJournalModeInput(e.target.value)}
                placeholder="wal/delete/memory/off"
                className="rounded-lg border px-3 py-2 text-xs outline-none"
                style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
              />
              <button
                onClick={handleSetJournalMode}
                disabled={journalLoading}
                className="inline-flex items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-indigo-500 to-indigo-600 px-6 py-2.5 text-sm font-semibold text-white shadow-lg shadow-indigo-500/20 transition disabled:opacity-40"
              >
                {journalLoading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Plus className="h-4 w-4" />}
                {journalLoading ? t('lib.loading') : t('lib.setJournalMode')}
              </button>
            </div>
          </div>
        </div>

        {/* 字段词典 */}
        <div className="mb-4 flex items-center gap-3">
          <div className="relative flex-1">
            <Search className="absolute left-3 top-3 h-4 w-4" style={{ color: 'var(--text-sub)' }} />
            <input
              value={dictField}
              onChange={(e) => setDictField(e.target.value)}
              placeholder={t('lib.indexDictField')}
              className="w-full rounded-xl border py-2.5 pl-10 pr-4 text-sm outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            />
          </div>
          <button
            onClick={loadIndexDict}
            disabled={dictLoading}
            className="inline-flex items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-blue-500 to-blue-600 px-6 py-2.5 text-sm font-semibold text-white shadow-lg shadow-blue-500/20 transition disabled:opacity-40"
          >
            {dictLoading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Plus className="h-4 w-4" />}
            {dictLoading ? t('lib.loading') : t('lib.loadDict')}
          </button>
        </div>
        {indexDict && (
          <div className="mb-4 overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead>
                <tr>
                  <th className="pb-2" style={{ color: 'var(--text-sub)' }}>{t('lib.indexTerm')}</th>
                  <th className="pb-2" style={{ color: 'var(--text-sub)' }}>{t('lib.indexFreq')}</th>
                </tr>
              </thead>
              <tbody>
                {indexDict.dict?.map((term: string, idx: number) => (
                  <tr key={idx} className="border-b" style={{ borderColor: 'var(--border)' }}>
                    <td className="py-1 font-mono" style={{ color: 'var(--text)' }}>{term}</td>
                    <td className="py-1 text-right" style={{ color: 'var(--text-sub)' }}>-</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        {dictLoading && <div className="mb-2 text-xs" style={{ color: 'var(--text-sub)' }}>{t('lib.loadingDict')}</div>}

        {/* 文档查看 */}
        <div className="mb-4 flex items-center gap-3">
          <div className="relative flex-1">
            <Search className="absolute left-3 top-3 h-4 w-4" style={{ color: 'var(--text-sub)' }} />
            <input
              value={docId}
              onChange={(e) => setDocId(e.target.value)}
              placeholder={t('lib.indexDocId')}
              className="w-full rounded-xl border py-2.5 pl-10 pr-4 text-sm outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            />
          </div>
          <button
            onClick={loadIndexDoc}
            disabled={docLoading}
            className="inline-flex items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-purple-500 to-purple-600 px-6 py-2.5 text-sm font-semibold text-white shadow-lg shadow-purple-500/20 transition disabled:opacity-40"
          >
            {docLoading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Plus className="h-4 w-4" />}
            {docLoading ? t('lib.loading') : t('lib.loadDoc')}
          </button>
        </div>
        {indexDoc && (
          <div className="bg-[var(--panel-2)] rounded-xl p-3 text-xs font-mono text-[var(--text-sub)] max-h-64 overflow-y-auto">
            {JSON.stringify(indexDoc.fields, null, 2) || t('lib.indexNoFields')}
          </div>
        )}
        {docLoading && <div className="mb-2 text-xs" style={{ color: 'var(--text-sub)' }}>{t('lib.loadingDoc')}</div>}
      </Card>

      {/* 列表 */}
      <Card className="overflow-hidden">
        <div className="border-b px-5 py-4 text-sm font-semibold" style={{ borderColor: 'var(--border)', color: 'var(--text)' }}>
          {t('lib.results')}
        </div>
        {items.length === 0 ? (
          <div className="px-5 py-10 text-center text-sm" style={{ color: 'var(--text-dim)' }}>
            {t('lib.noData')}
          </div>
        ) : (
          <div className="divide-y" style={{ borderColor: 'var(--border)' }}>
            {items.map((r) => (
              <div key={r.content_hash || r.url} className="flex items-start gap-3 px-5 py-3 text-sm">
                <div className="flex-1 min-w-0">
                  <div className="flex items-center gap-2 mb-1">
                    {r.url && /^https?:\/\//.test(r.url) ? (
                      <a
                        href={r.url}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="font-mono text-sm" style={{ color: 'var(--text)' }}
                      >
                        {r.title || r.url}
                      </a>
                    ) : (
                      <span className="font-mono text-sm" style={{ color: 'var(--text)' }}>
                        {r.title || r.url || '-'}
                      </span>
                    )}
                    <Badge tone={r.engine ? 'green' : 'gray'}>
                      {r.engine || 'lib'}
                    </Badge>
                  </div>
                  <p className="text-[11px] mb-1" style={{ color: 'var(--text-sub)', whiteSpace: 'pre-wrap' }}>
                    {r.snippet || ''}
                  </p>
                  <div className="flex items-center gap-3 text-[10px]" style={{ color: 'var(--text-dim)' }}>
                    <span className="font-mono truncate max-w-[40vw]" title={r.url}>
                      {r.url}
                    </span>
                    <span className="font-mono truncate max-w-[24vw]" title={r.content_hash}>
                      hash:{r.content_hash}
                    </span>
                    {r.position != null && <span>{`#${r.position}`}</span>}
                  </div>
                </div>
                <div className="flex items-center gap-1">
                  <button
                    onClick={() => del(r.content_hash)}
                    disabled={dloading.has(r.content_hash)}
                    className="p-1.5 rounded hover:bg-red-500/10 transition"
                    title={t('lib.delete')}
                  >
                    {dloading.has(r.content_hash) ? (
                      <Loader2 className="h-3.5 w-3.5 animate-spin" />
                    ) : (
                      <Trash2 className="h-3.5 w-3.5 text-red-500" />
                    )}
                  </button>
                </div>
              </div>
            ))}
          </div>
        )}
      </Card>
      {/* 数据理解：先看事实，再自己写规则（引擎不含任何预置判断） */}
      <LibInsight />
      {/* 数据库运维：批量清理 + 空间回收 + 索引对账 */}
      <Card className="p-6">
        <div className="mb-4 flex items-center gap-2 text-sm font-semibold" style={{ color: 'var(--text)' }}>
          <Database className="h-4 w-4" />{t('lib.opsTitle')}
        </div>
        <p className="mb-4 text-sm" style={{ color: 'var(--text-sub)' }}>{it.opsDesc}</p>

        {/* 去重预览 */}
        <div className="mb-4 flex flex-wrap items-center gap-2">
          <button
            onClick={dedupPreviewRun}
            disabled={dedupPreviewLoading}
            className="inline-flex items-center gap-2 rounded-xl border px-4 py-2 text-sm font-semibold transition disabled:opacity-40"
            style={{ borderColor: 'var(--border)', color: 'var(--text)' }}
          >
            {dedupPreviewLoading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Activity className="h-4 w-4" />}
            {t('lib.dedupPreview')}
          </button>
          <span className="text-xs" style={{ color: 'var(--text-dim)' }}>{t('lib.note')}</span>
        </div>

        {/* 批量清理 */}
        <div className="rounded-xl border p-4" style={{ borderColor: 'var(--border)' }}>
          <div className="mb-3 text-xs font-semibold" style={{ color: 'var(--text)' }}>{t('lib.purgeQuery')} / {t('lib.purgeProvider')}</div>
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="block text-[10px] mb-1" style={{ color: 'var(--text-sub)' }}>{t('lib.purgeQuery')}</label>
              <input
                value={pq}
                onChange={(e) => setPq(e.target.value)}
                placeholder="test"
                className="w-full rounded-lg border px-3 py-2 text-sm outline-none"
                style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
              />
            </div>
            <div>
              <label className="block text-[10px] mb-1" style={{ color: 'var(--text-sub)' }}>{t('lib.purgeProvider')}</label>
              <input
                value={pp}
                onChange={(e) => setPp(e.target.value)}
                placeholder="duckduckgo-moli"
                className="w-full rounded-lg border px-3 py-2 text-sm outline-none"
                style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
              />
            </div>
            <div>
              <label className="block text-[10px] mb-1" style={{ color: 'var(--text-sub)' }}>{t('lib.purgeSourceType')}</label>
              <input
                value={pst}
                onChange={(e) => setPst(e.target.value)}
                placeholder="web"
                className="w-full rounded-lg border px-3 py-2 text-sm outline-none"
                style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
              />
            </div>
            <div>
              <label className="block text-[10px] mb-1" style={{ color: 'var(--text-sub)' }}>{t('lib.purgeTitleLike')}</label>
              <input
                value={ptl}
                onChange={(e) => setPtl(e.target.value)}
                placeholder="Login"
                className="w-full rounded-lg border px-3 py-2 text-sm outline-none"
                style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
              />
            </div>
            <div>
              <label className="block text-[10px] mb-1" style={{ color: 'var(--text-sub)' }}>{t('lib.purgeBefore')}</label>
              <input
                type="datetime-local"
                value={pbefore}
                onChange={(e) => setPbefore(e.target.value)}
                className="w-full rounded-lg border px-3 py-2 text-sm outline-none"
                style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
              />
            </div>
          </div>
          <div className="mt-3 flex flex-wrap items-center gap-2">
            <button
              onClick={purgePreviewRun}
              disabled={purgeLoading}
              className="inline-flex items-center gap-2 rounded-xl border px-4 py-2 text-sm font-semibold transition disabled:opacity-40"
              style={{ borderColor: 'var(--border)', color: 'var(--text)' }}
            >
              {purgeLoading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Search className="h-4 w-4" />}
              {t('lib.purgePreview')}
            </button>
            <button
              onClick={purgeRun}
              disabled={purgeLoading}
              className="inline-flex items-center gap-2 rounded-xl bg-gradient-to-r from-red-500 to-red-600 px-4 py-2 text-sm font-semibold text-white shadow-lg shadow-red-500/20 transition disabled:opacity-40"
            >
              {purgeLoading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Trash2 className="h-4 w-4" />}
              {t('lib.purgeRun')}
            </button>
            {purgePreview && (
              <span className="text-xs" style={{ color: 'var(--text-sub)' }}>
                {t('lib.purgeMatched', { n: purgePreview.matched, d: 0 })}
              </span>
            )}
          </div>
          {purgePreview?.sample?.length > 0 && (
            <div className="mt-3 rounded-lg border p-3" style={{ borderColor: 'var(--border)' }}>
              <div className="mb-2 text-[10px] font-semibold" style={{ color: 'var(--text-sub)' }}>{t('lib.purgeSample')}</div>
              <ul className="space-y-1">
                {purgePreview.sample.map((s: string, i: number) => (
                  <li key={i} className="text-[11px] truncate" style={{ color: 'var(--text-dim)' }}>• {s}</li>
                ))}
              </ul>
            </div>
          )}
        </div>

        {/* 压缩 + 对账 */}
        <div className="mt-4 flex flex-wrap items-center gap-2">
          <button
            onClick={vacuumRun}
            disabled={vacuumLoading}
            className="inline-flex items-center gap-2 rounded-xl border px-4 py-2 text-sm font-semibold transition disabled:opacity-40"
            style={{ borderColor: 'var(--border)', color: 'var(--text)' }}
          >
            {vacuumLoading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Database className="h-4 w-4" />}
            {vacuumLoading ? t('lib.vacuuming') : t('lib.vacuum')}
          </button>
          <button
            onClick={resyncRun}
            disabled={resyncLoading}
            className="inline-flex items-center gap-2 rounded-xl border px-4 py-2 text-sm font-semibold transition disabled:opacity-40"
            style={{ borderColor: 'var(--border)', color: 'var(--text)' }}
          >
            {resyncLoading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Activity className="h-4 w-4" />}
            {resyncLoading ? t('lib.resyncing') : t('lib.resync')}
          </button>
        </div>
      </Card>

      <div className="flex items-center gap-2 text-xs" style={{ color: 'var(--text-dim)' }}>
        <Info className="h-3.5 w-3.5" />{t('lib.note')}
      </div>
    </div>
  )
}
