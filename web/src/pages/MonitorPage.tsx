import React, { useState, useCallback, useEffect } from 'react'
import { useTranslation } from 'react-i18next'
import { BarChart3, CheckCircle, AlertCircle, Activity, TrendingUp, HardDrive, Cpu, Server, Info, Layers, Activity as ActivityIcon } from 'lucide-react'
import { Card, StatCard, Badge } from '../components/Card'
import api from '../api'
import type { Overview, Block, ProviderStat, MemInfo, MemSample, ProcessInfo } from '../types'

function StatusBlocks({ blocks }: { blocks: Block[] }) {
  const { t } = useTranslation()
  const tone: Record<string, string> = { success: '#10b981', failure: '#ef4444', mixed: '#f59e0b', idle: 'var(--border)' }
  return (
    <div>
      <div className="flex h-12 items-end gap-1">
        {blocks.map((b, i) => (
          <div
            key={i}
            className="group relative flex-1 rounded-sm transition hover:opacity-80"
            title={`${new Date(b.start).toLocaleString()} · ${b.success}/${b.failure}`}
            style={{
              background: tone[b.state] || 'var(--border)',
              height: `${Math.max(12, Math.min(100, (b.success + b.failure) * 8 + 12))}%`,
            }}
          />
        ))}
      </div>
      <div className="mt-2 flex justify-between text-[10px]" style={{ color: 'var(--text-dim)' }}>
        <span>-200min</span>
        <span>-100min</span>
        <span>now</span>
      </div>
      <div className="mt-3 flex flex-wrap gap-3 text-[11px]" style={{ color: 'var(--text-sub)' }}>
        {(['success', 'mixed', 'failure', 'idle'] as const).map((s) => (
          <span key={s} className="flex items-center gap-1">
            <span className="h-2 w-2 rounded-sm" style={{ background: tone[s] }} />
            {t('monitor.' + (s === 'success' ? 'succeeded' : s === 'failure' ? 'failed' : s))}
          </span>
        ))}
      </div>
    </div>
  )
}

function MemoryChart({ history }: { history: MemSample[] }) {
  const { t } = useTranslation()
  if (history.length < 2) return <div className="py-8 text-center text-sm" style={{ color: 'var(--text-dim)' }}>{t('monitor.noData')}</div>
  const max = Math.max(...history.map((h) => h.rss_mb)) * 1.1
  const pts = history.map((h, i) => `${(i / (history.length - 1)) * 100},${100 - (h.rss_mb / max) * 100}`).join(' ')
  return (
    <div>
      <svg viewBox="0 0 100 100" preserveAspectRatio="none" className="h-24 w-full">
        <polyline points={pts} fill="none" stroke="#10b981" strokeWidth="1.5" vectorEffect="non-scaling-stroke" />
      </svg>
      <div className="mt-1 flex justify-between text-[10px]" style={{ color: 'var(--text-dim)' }}>
        <span>{new Date(history[0].at * 1000).toLocaleTimeString()}</span>
        <span>{new Date(history[history.length - 1].at * 1000).toLocaleTimeString()}</span>
      </div>
    </div>
  )
}

export function MonitorPage() {
  const { t } = useTranslation()
  const [ov, setOv] = useState<Overview | null>(null)
  const [blocks, setBlocks] = useState<Block[]>([])
  const [provs, setProvs] = useState<ProviderStat[]>([])
  const [mem, setMem] = useState<{ current: MemInfo; history: MemSample[] } | null>(null)
  const [procs, setProcs] = useState<ProcessInfo[]>([])
  const [lib, setLib] = useState<{ hits: number; misses: number; total: number; hit_rate: number } | null>(null)

  const load = useCallback(async () => {
    try {
      const [o, b, p, m, pr, ls] = await Promise.all([
        api.overview(),
        api.blocks(),
        api.providers(),
        api.memory(),
        api.memoryProcesses(),
        api.libStats(),
      ])
      setOv(o)
      setBlocks(b.blocks)
      setProvs(p)
      setMem(m)
      setProcs(pr.processes)
      setLib(ls)
    } catch {}
  }, [])

  useEffect(() => {
    load()
    const timer = setInterval(load, 10000)
    return () => clearInterval(timer)
  }, [load])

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
        <Card className="p-5">
          <div className="mb-4 flex items-center gap-2 text-sm font-semibold" style={{ color: 'var(--text)' }}>
            <ActivityIcon className="h-4 w-4 text-emerald-400" />{t('monitor.blocks')}
          </div>
          <StatusBlocks blocks={blocks} />
        </Card>
        <Card className="p-5">
          <div className="mb-4 flex items-center gap-2 text-sm font-semibold" style={{ color: 'var(--text)' }}>
            <TrendingUp className="h-4 w-4 text-emerald-400" />{t('monitor.memHistory')}
          </div>
          <MemoryChart history={mem?.history ?? []} />
        </Card>
      </div>
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard icon={HardDrive} label={t('monitor.rss')} value={`${(m?.rss_mb ?? 0).toFixed(1)} MB`} color="#10b981" />
        <StatCard icon={Cpu} label={t('monitor.heap')} value={`${(m?.alloc_mb ?? 0).toFixed(1)} MB`} sub={`${t('monitor.hwm')} ${(m?.hwm_mb ?? 0).toFixed(1)} MB`} color="#3b82f6" />
        <StatCard icon={Server} label={t('monitor.sys')} value={`${(m?.sys_mb ?? 0).toFixed(1)} MB`} color="#8b5cf6" />
        <StatCard icon={ActivityIcon} label={t('monitor.goroutines')} value={m?.goroutines ?? 0} sub={`${t('monitor.gc')} ${m?.num_gc ?? 0}`} color="#f59e0b" />
      </div>
      <Card className="overflow-hidden">
        <div className="border-b px-5 py-4 text-sm font-semibold" style={{ borderColor: 'var(--border)', color: 'var(--text)' }}>
          <HardDrive className="h-4 w-4 mr-2 inline" />{t('monitor.libTitle')}
        </div>
        <div className="px-5 py-3 text-sm">
          <div className="flex justify-between">
            <span style={{ color: 'var(--text-sub)' }}>{t('monitor.libHits')}</span>
            <span className="font-mono" style={{ color: 'var(--text)' }}>{lib?.hits ?? 0}</span>
          </div>
          <div className="flex justify-between mt-1">
            <span style={{ color: 'var(--text-sub)' }}>{t('monitor.libMisses')}</span>
            <span className="font-mono" style={{ color: 'var(--text)' }}>{lib?.misses ?? 0}</span>
          </div>
          <div className="flex justify-between mt-1">
            <span style={{ color: 'var(--text-sub)' }}>{t('monitor.libTotal')}</span>
            <span className="font-mono" style={{ color: 'var(--text)' }}>{lib?.total ?? 0}</span>
          </div>
          <div className="flex justify-between mt-2">
            <span className="font-semibold" style={{ color: 'var(--text)' }}>{t('monitor.libRate')}</span>
            <span className="font-mono font-bold" style={{ color: libRateColor(lib?.hit_rate ?? 0) }}>{(lib?.hit_rate ?? 0).toFixed(1)}%</span>
          </div>
        </div>
      </Card>
      <Card className="overflow-hidden">
        <div className="border-b px-5 py-4 text-sm font-semibold" style={{ borderColor: 'var(--border)', color: 'var(--text)' }}>{t('monitor.providers')}</div>
        {provs.length === 0 ? (
          <div className="px-5 py-10 text-center text-sm" style={{ color: 'var(--text-dim)' }}>{t('monitor.noData')}</div>
        ) : (
          <div className="divide-y" style={{ borderColor: 'var(--border)' }}>
            {provs.map((p) => (
              <div key={p.name} className="flex items-center gap-3 px-5 py-3 text-sm">
                <span className="font-mono" style={{ color: 'var(--text)' }}>{p.name}</span>
                <span className="ml-auto flex items-center gap-2">
                  <Badge tone={p.status === 'healthy' ? 'green' : p.status === 'error' ? 'red' : 'amber'}>{p.status}</Badge>
                  <span style={{ color: 'var(--text-sub)' }}>{p.total_requests} req · {p.error_rate.toFixed(1)}%</span>
                </span>
              </div>
            ))}
          </div>
        )}
      </Card>
      <Card className="overflow-hidden">
        <div className="border-b px-5 py-4 text-sm font-semibold" style={{ borderColor: 'var(--border)', color: 'var(--text)' }}>
          <Server className="h-4 w-4 mr-2 inline" />{t('monitor.processes')}
        </div>
        {procs.length === 0 ? (
          <div className="px-5 py-10 text-center text-sm" style={{ color: 'var(--text-dim)' }}>{t('monitor.noData')}</div>
        ) : (
          <div className="divide-y" style={{ borderColor: 'var(--border)' }}>
            {procs.map((pr) => (
              <div key={pr.pid} className="flex items-center gap-3 px-5 py-3 text-sm">
                <span className="font-mono w-24" style={{ color: 'var(--text)' }}>{pr.name}</span>
                <span className="font-mono w-12" style={{ color: 'var(--text-dim)' }}>{pr.state}</span>
                <span className="w-16 text-right font-mono" style={{ color: 'var(--text)' }}>{pr.rss_mb.toFixed(1)} MB</span>
                <span className="w-20 text-right font-mono text-[10px]" style={{ color: 'var(--text-sub)' }}>{pr.vms_mb.toFixed(0)} / {pr.peak_mb.toFixed(0)} MB</span>
                <span className="w-12 text-right" style={{ color: 'var(--text-sub)' }}>{pr.uptime_sec}s</span>
                <span className="ml-auto text-[10px] truncate max-w-[34vw]" style={{ color: 'var(--text-dim)' }} title={pr.cmdline}>{pr.cmdline}</span>
                {pr.self && <span className="ml-2 text-[10px] bg-emerald-500/10 text-emerald-600 px-1.5 py-0.5 rounded">{t('monitor.self')}</span>}
              </div>
            ))}
          </div>
        )}
      </Card>
      <div className="flex items-center gap-2 text-xs" style={{ color: 'var(--text-dim)' }}>
        <Info className="h-3.5 w-3.5" />{t('monitor.note')}
      </div>
    </div>
  )
}

function libRateColor(rate: number): string {
  if (rate >= 50) return '#10b981'
  if (rate >= 20) return '#f59e0b'
  return '#ef4444'
}
