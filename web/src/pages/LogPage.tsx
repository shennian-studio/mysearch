import React, { useState, useCallback, useEffect } from 'react'
import { useTranslation } from 'react-i18next'
import { RefreshCw, Power, Trash2 } from 'lucide-react'
import { Card } from '../components/Card'
import api from '../api'

export function LogPage() {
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
    } catch {
      /* 服务未起 */
    }
  }, [file, lines])

  useEffect(() => {
    load()
  }, [])

  const logLevelColor = (lv: string): string => {
    switch (lv) {
      case 'error': return 'text-red-400'
      case 'warn': return 'text-amber-400'
      case 'info': return 'text-sky-400'
      default: return 'text-gray-500'
    }
  }

  const setLevelTo = async (lv: string) => {
    setLevel(lv)
    try {
      const d = await api.logs.post({ action: 'level', level: lv })
      if (!d.ok) setMsg({ ok: false, text: d.error || '失败' })
    } catch (e: any) {
      setMsg({ ok: false, text: e.message })
    }
  }

  const clearLog = async () => {
    if (!window.confirm(t('logs.confirmClear'))) return
    try {
      const d = await api.logs.post({ action: 'clear', file })
      if (d.ok) {
        setEntries([])
        setMsg({ ok: true, text: t('logs.cleared') })
      } else setMsg({ ok: false, text: d.error || '失败' })
    } catch (e: any) {
      setMsg({ ok: false, text: e.message })
    }
  }

  const doReload = async () => {
    setSvcBusy('reload')
    setMsg(null)
    try {
      const d = await api.service.reload()
      setMsg(d.ok ? { ok: true, text: t('logs.reloaded') } : { ok: false, text: d.error || '失败' })
    } catch (e: any) {
      setMsg({ ok: false, text: e.message })
    } finally {
      setSvcBusy(null)
    }
  }

  const doRestart = async () => {
    if (!window.confirm(t('logs.confirmRestart'))) return
    setSvcBusy('restart')
    setMsg(null)
    try {
      const d = await api.service.restart()
      setMsg(d.ok ? { ok: true, text: t('logs.restarting') } : { ok: false, text: d.error || '失败' })
    } catch (e: any) {
      setMsg({ ok: false, text: e.message })
    } finally {
      setSvcBusy(null)
    }
  }

  return (
    <div className="mx-auto max-w-5xl space-y-6">
      {msg && (
        <div className="rounded-xl border px-4 py-2 text-sm" style={{ background: 'var(--panel)', borderColor: 'var(--border)', color: msg.ok ? 'var(--accent)' : '#ef4444' }}>
          {msg.text}
        </div>
      )}

      {/* 服务操作 */}
      <Card className="p-5">
        <div className="mb-3 text-sm font-medium" style={{ color: 'var(--text)' }}>{t('logs.service')}</div>
        <div className="flex flex-wrap gap-3">
          <button
            onClick={doReload}
            disabled={svcBusy === 'reload'}
            className="inline-flex items-center gap-1.5 rounded-lg border px-3 py-2 text-xs font-medium transition disabled:opacity-50"
            style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
          >
            <RefreshCw className={`h-3.5 w-3.5 ${svcBusy === 'reload' ? 'animate-spin' : ''}`} />{t('logs.reload')}
          </button>
          <button
            onClick={doRestart}
            disabled={svcBusy === 'restart'}
            className="inline-flex items-center gap-1.5 rounded-lg px-3 py-2 text-xs font-medium text-white transition disabled:opacity-50"
            style={{ background: '#ef4444' }}
          >
            <Power className={`h-3.5 w-3.5 ${svcBusy === 'restart' ? 'animate-spin' : ''}`} />{t('logs.restart')}
          </button>
          <span className="ml-auto self-center text-xs" style={{ color: 'var(--text-dim)' }}>{t('logs.reloadHint')}</span>
        </div>
      </Card>

      {/* 日志查看 */}
      <Card className="overflow-hidden">
        <div className="flex flex-wrap items-center gap-2 border-b px-4 py-3" style={{ borderColor: 'var(--border)' }}>
          <select
            value={file}
            onChange={(e) => { setFile(e.target.value); load(e.target.value, lines) }}
            className="rounded-lg border px-2 py-1.5 text-xs outline-none"
            style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
          >
            {files.map((f) => (
              <option key={f} value={f}>
                {f === 'search' ? t('logs.searchStream') : t('logs.systemStream')}
              </option>
            ))}
          </select>
          <select
            value={lines}
            onChange={(e) => { setLines(Number(e.target.value)); load(file, Number(e.target.value)) }}
            className="rounded-lg border px-2 py-1.5 text-xs outline-none"
            style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
          >
            {[100, 200, 500].map((n) => (
              <option key={n} value={n}>{n}</option>
            ))}
          </select>
          <select
            value={level}
            onChange={(e) => setLevelTo(e.target.value)}
            className="rounded-lg border px-2 py-1.5 text-xs outline-none"
            style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
          >
            {['silent', 'error', 'warn', 'info', 'debug'].map((l) => (
              <option key={l} value={l}>{l}</option>
            ))}
          </select>
          <button
            onClick={() => load()}
            className="inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1.5 text-xs font-medium transition"
            style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
          >
            <RefreshCw className="h-3 w-3" />{t('logs.refresh')}
          </button>
          <button
            onClick={clearLog}
            className="inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1.5 text-xs font-medium transition"
            style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: '#ef4444' }}
          >
            <Trash2 className="h-3 w-3" />{t('logs.clear')}
          </button>
        </div>
        <div className="max-h-[540px] overflow-auto font-mono text-xs">
          {entries.length === 0 ? (
            <div className="p-10 text-center" style={{ color: 'var(--text-dim)' }}>{t('logs.empty')}</div>
          ) : (
            entries.map((e: any, i: number) => (
              <div key={i} className="flex gap-3 border-b px-4 py-1.5" style={{ borderColor: 'var(--border)' }}>
                <span className="shrink-0" style={{ color: 'var(--text-dim)' }}>{(e.time || '').slice(11, 19)}</span>
                <span className={`w-12 shrink-0 ${logLevelColor(e.level)}`}>{e.level || 'info'}</span>
                <span className="min-w-0 flex-1 break-all" style={{ color: 'var(--text)' }}>
                  {e.msg || e.query || ''}
                  {e.fields?.provider ? <span className="ml-1" style={{ color: 'var(--text-sub)' }}>· {e.fields.provider}</span> : null}
                  {e.fields?.ms !== undefined ? <span className="ml-1" style={{ color: 'var(--text-sub)' }}>· {e.fields.ms}ms</span> : null}
                  {e.fields?.status !== undefined ? <span className="ml-1" style={{ color: 'var(--text-sub)' }}>· HTTP {e.fields.status}</span> : null}
                  {e.fields?.error ? <span className="ml-1 text-red-400">· {e.fields.error}</span> : null}
                </span>
              </div>
            ))
          )}
        </div>
      </Card>
    </div>
  )
}
