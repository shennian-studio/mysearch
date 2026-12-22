import { useState, useEffect, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { Search, Loader2, ExternalLink, Clock } from 'lucide-react'
import { Card, Badge } from '../components/Card'
import api from '../api'
import type { Outcome } from '../types'

export function SearchPage({ onSearched }: { onSearched: () => void }) {
  const { t } = useTranslation()
  const [query, setQuery] = useState('')
  const [provider, setProvider] = useState('')
  const [fresh, setFresh] = useState(false)
  const [max, setMax] = useState(() => {
    const n = Number(localStorage.getItem('mysearch.max'))
    return n >= 1 ? n : 5
  })
  const [providers, setProviders] = useState<string[]>([])
  const [outcome, setOutcome] = useState<Outcome | null>(null)
  const [loading, setLoading] = useState(false)
  const [elapsed, setElapsed] = useState(0)
  const [fetching, setFetching] = useState<string | null>(null)
  const [fetched, setFetched] = useState<Record<string, any>>({})

  const fetchContent = useCallback(async (url: string) => {
    if (fetched[url]) return
    setFetching(url)
    try {
      const res = await api.webfetch(url)
      setFetched((p) => ({ ...p, [url]: res }))
    } catch (err: any) {
      setFetched((p) => ({ ...p, [url]: { error: String(err?.message ?? err) } }))
    } finally {
      setFetching(null)
    }
  }, [fetched])

  useEffect(() => {
    api.config.get().then((c: any) => setProviders(Object.keys(c.templates ?? {}))).catch(() => {})
  }, [])

  const run = useCallback(async (e?: React.FormEvent) => {
    e?.preventDefault()
    if (!query.trim() || loading) return
    setLoading(true)
    setOutcome(null)
    const t0 = Date.now()
    try {
      const r = await api.search(query, provider, fresh, max)
      setOutcome(r)
      setElapsed(Date.now() - t0)
      onSearched()
    } catch (err: any) {
      setOutcome({ results: [], error: err.message })
    } finally {
      setLoading(false)
    }
  }, [query, provider, fresh, max, loading, onSearched])

  return (
    <div className="mx-auto max-w-5xl space-y-6">
      <Card className="p-6">
        <form onSubmit={run}>
          <div className="flex flex-col gap-3 sm:flex-row">
            <div className="relative flex-1">
              <Search className="absolute left-4 top-1/2 h-5 w-5 -translate-y-1/2" style={{ color: 'var(--text-dim)' }} />
              <input
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder={t('search.placeholder')}
                className="w-full rounded-xl border py-3.5 pl-12 pr-4 text-sm outline-none transition focus:border-emerald-500/50 focus:ring-2 focus:ring-emerald-500/10"
                style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
              />
            </div>
            <button
              type="submit"
              disabled={loading || !query.trim()}
              className="inline-flex items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-emerald-500 to-emerald-600 px-7 py-3.5 text-sm font-semibold text-white shadow-lg shadow-emerald-500/20 transition hover:brightness-110 disabled:opacity-40"
            >
              {loading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Search className="h-4 w-4" />}
              {loading ? t('common.searching') : t('common.search')}
            </button>
          </div>
          <div className="mt-4 flex flex-wrap items-center gap-3">
            <div className="flex items-center gap-2 text-xs" style={{ color: 'var(--text-sub)' }}>
              <FilterIcon className="h-3.5 w-3.5" />
              {t('search.provider')}
            </div>
            <select
              value={provider}
              onChange={(e) => setProvider(e.target.value)}
              className="rounded-lg border px-3 py-1.5 text-xs outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            >
              <option value="">{t('search.allProviders')}</option>
              {providers.map((p) => (
                <option key={p} value={p}>
                  {p}
                </option>
              ))}
            </select>
            <label className="flex items-center gap-2 text-xs" style={{ color: 'var(--text-sub)' }}>
              <FilterIcon className="h-3.5 w-3.5" />
              {t('search.resultsCount')}
            </label>
            <select
              value={max}
              onChange={(e) => {
                const v = Number(e.target.value)
                setMax(v)
                localStorage.setItem('mysearch.max', String(v))
              }}
              className="rounded-lg border px-3 py-1.5 text-xs outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            >
              {[5, 10, 20, 50].map((n) => (
                <option key={n} value={n}>
                  {n}
                </option>
              ))}
            </select>
            <label className="ml-auto flex cursor-pointer items-center gap-2 text-xs" style={{ color: 'var(--text-sub)' }}>
              <input type="checkbox" checked={fresh} onChange={(e) => setFresh(e.target.checked)} className="accent-emerald-500" />
              <ZapIcon className="h-3.5 w-3.5 text-amber-400" />
              {t('search.fresh')}
            </label>
          </div>
        </form>
      </Card>
      {outcome && (
        <div className="space-y-4">
          <div className="flex flex-wrap items-center gap-2 px-1">
            {outcome.from_lib || outcome.from_cache ? (
              <Badge tone="green"><DatabaseIcon className="h-3 w-3" />{t('search.cacheHit')} {outcome.confidence}%</Badge>
            ) : (
              <Badge tone="blue"><ZapIcon className="h-3 w-3" />{t('search.upstream')} · {outcome.provider ?? '—'}</Badge>
            )}
            <Badge>{outcome.results?.length ?? 0} {t('search.results')}</Badge>
            <Badge><Clock className="h-3 w-3" />{(elapsed / 1000).toFixed(1)}s</Badge>
            {outcome.via && <Badge><ServerIcon className="h-3 w-3" />{t('search.exit')} {String(outcome.via).slice(0, 24)}</Badge>}
          </div>
          {outcome.error && <Card className="border-red-500/20 bg-red-500/5 p-4 text-sm text-red-400">{outcome.error}</Card>}
          {outcome.answer && (
            <Card className="border-emerald-500/20 p-5" style={{ background: 'rgba(16,185,129,.05)' }}>
              <div className="mb-2 flex items-center gap-2 text-xs font-semibold text-emerald-400">
                <CheckCircleIcon className="h-4 w-4" />{t('search.answer')}
              </div>
              <p className="text-sm leading-relaxed" style={{ color: 'var(--text)' }}>{outcome.answer}</p>
            </Card>
          )}
          <div className="space-y-3">
            {(outcome.results ?? []).map((r, i) => (
              <Card key={i} className="p-5 transition hover:border-emerald-500/20">
                <div className="flex items-start gap-4">
                  <span className="mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-lg text-[11px] font-mono" style={{ background: 'var(--border)', color: 'var(--text-sub)' }}>
                    {i + 1}
                  </span>
                  <div className="min-w-0 flex-1">
                    {r.url && /^https?:\/\//.test(r.url) ? (
                      <a href={r.url} target="_blank" rel="noreferrer" className="inline-flex items-start gap-1.5 text-[15px] font-medium text-blue-400 hover:underline">
                        {r.title || r.url}
                        <ExternalLink className="mt-1 h-3 w-3 shrink-0 opacity-60" />
                      </a>
                    ) : (
                      <span className="inline-flex items-start gap-1.5 text-[15px] font-medium" style={{ color: 'var(--text-sub)' }}>
                        {r.title || r.url || t('search.noUrlTitle')}
                      </span>
                    )}
                    <div className="mt-1 flex flex-wrap items-center gap-2 text-[11px]" style={{ color: 'var(--text-dim)' }}>
                      {r.display_url && r.display_url !== 'null' && <span className="font-mono">{r.display_url}</span>}
                      {r.engine && <Badge>{r.engine}</Badge>}
                      {r.published_at && <Badge>{r.published_at}</Badge>}
                    </div>
                    {r.snippet && <p className="mt-2 text-sm leading-relaxed" style={{ color: 'var(--text-sub)' }}>{r.snippet}</p>}
                    <div className="mt-2 flex flex-wrap items-center gap-2">
                      {r.url && /^https?:\/\//.test(r.url) && (
                        <>
                          <button
                            onClick={() => fetchContent(r.url)}
                            disabled={fetching === r.url}
                            className="rounded-lg border px-2.5 py-1 text-[11px] transition hover:border-emerald-500/40 disabled:opacity-50"
                            style={{ borderColor: 'var(--border)', color: 'var(--text-dim)', background: 'transparent' }}
                          >
                            {fetching === r.url ? <Loader2 className="mr-1 inline h-3 w-3 animate-spin" /> : null}
                            {t('search.fetchContent')}
                          </button>
                          {fetched[r.url]?.error && (
                            <span className="text-[11px]" style={{ color: 'var(--text-sub)' }}>{fetched[r.url].error}</span>
                          )}
                        </>
                      )}
                    </div>
                    {fetched[r.url]?.text && (
                      <pre
                        className="mt-2 max-h-72 overflow-auto whitespace-pre-wrap rounded-xl p-3 text-xs leading-relaxed"
                        style={{ background: 'var(--panel-2)', color: 'var(--text-sub)', border: '1px solid var(--border)' }}
                      >
                        {fetched[r.url].text.slice(0, 20000)}
                        {fetched[r.url].text.length > 20000 && '\n… (truncated)'}
                      </pre>
                    )}
                  </div>
                </div>
              </Card>
            ))}
          </div>
        </div>
      )}
      {!outcome && (
        <Card className="p-12 text-center">
          <div className="mx-auto flex h-14 w-14 items-center justify-center rounded-2xl" style={{ background: 'rgba(16,185,129,.1)' }}>
            <Search className="h-7 w-7 text-emerald-400" />
          </div>
          <p className="mt-4 text-sm" style={{ color: 'var(--text-sub)' }}>{t('search.empty')}</p>
          <p className="mt-1 text-xs" style={{ color: 'var(--text-dim)' }}>{t('search.emptySub')}</p>
        </Card>
      )}
    </div>
  )
}

import { Filter as FilterIcon } from 'lucide-react'
import { Zap as ZapIcon } from 'lucide-react'
import { Database as DatabaseIcon } from 'lucide-react'
import { Server as ServerIcon } from 'lucide-react'
import { CheckCircle as CheckCircleIcon } from 'lucide-react'
