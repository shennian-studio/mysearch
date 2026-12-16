import React, { useState, useCallback, useEffect } from 'react'
import { useTranslation } from 'react-i18next'
import {
  Server, Info, CheckCircle, AlertCircle, Layers, Database, Activity,
  BarChart3, TrendingUp, HardDrive, Cpu,
} from 'lucide-react'
import { Card, StatCard, Badge } from '../components/Card'
import { Drawer } from '../components/Drawer'
import api from '../api'
import type { Status, Overview, Block, ProviderStat, MemInfo, MemSample, ProcessInfo } from '../types'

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
      <div className="mt-0.5 break-all text-xs" style={{ color: 'var(--text)', fontFamily: mono ? 'monospace' : undefined }}>
        {value}
      </div>
    </div>
  )
}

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
        <span>-200min</span><span>-100min</span><span>now</span>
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

function libRateColor(rate: number): string {
  if (rate >= 50) return '#10b981'
  if (rate >= 20) return '#f59e0b'
  return '#ef4444'
}

// OverviewTabs 总览页：分页 tab 解耦信息（概览/请求/供应商/系统），
// 供应商与进程详情放抽屉，避免首屏信息堆满（信息熵骤降）。
export function OverviewTabs({ stats, onRefresh }: { stats: Status; onRefresh: () => void }) {
  const { t } = useTranslation()
  const [tab, setTab] = useState<'overview' | 'request' | 'providers' | 'system'>('overview')
  const [svc, setSvc] = useState<any>(null)
  const [moliSt, setMoliSt] = useState<any>(null)
  const [ov, setOv] = useState<Overview | null>(null)
  const [blocks, setBlocks] = useState<Block[]>([])
  const [provs, setProvs] = useState<ProviderStat[]>([])
  const [mem, setMem] = useState<{ current: MemInfo; history: MemSample[] } | null>(null)
  const [procs, setProcs] = useState<ProcessInfo[]>([])
  const [lib, setLib] = useState<{ hits: number; misses: number; total: number; hit_rate: number } | null>(null)
  const [selProv, setSelProv] = useState<ProviderStat | null>(null)
  const [selProc, setSelProc] = useState<ProcessInfo | null>(null)
  const [moliAction, setMoliAction] = useState('')

  const moliControl = async (action: 'start' | 'stop' | 'restart') => {
    setMoliAction(`${action}…`)
    try {
      const r = await api.moli.control(action)
      setMoliAction(r.ok ? `${action} 成功（pid=${r.status?.pid ?? '—'}）` : `${action} 失败：${r.error || ''}`)
      await load()
    } catch (e: any) {
      setMoliAction(`${action} 失败：${e?.message || e}`)
    }
  }
  const moliEnforce = async () => {
    setMoliAction('enforce…')
    try {
      const r = await api.moli.enforce()
      setMoliAction(r.ok ? (r.action ? `施限：${r.action}` : '施限：无动作') : `施限失败：${r.error || ''}`)
      await load()
    } catch (e: any) {
      setMoliAction(`施限失败：${e?.message || e}`)
    }
  }

  const load = useCallback(async () => {
    try {
      const [s, m, o, b, p, mm, pr, ls] = await Promise.all([
        api.service.status(), api.moli.status(), api.overview(), api.blocks(),
        api.providers(), api.memory(), api.memoryProcesses(), api.libStats(),
      ])
      setSvc(s); setMoliSt(m); setOv(o); setBlocks(b.blocks); setProvs(p); setMem(mm); setProcs(pr.processes); setLib(ls)
    } catch {}
  }, [])

  useEffect(() => {
    load()
    const timer = setInterval(() => { onRefresh(); load() }, 15000)
    return () => clearInterval(timer)
  }, [onRefresh, load])

  const health = stats.health ?? {}
  const cooling = Object.values(health).filter((h: any) => h.cooldown).length
  const totalSuccess = Object.values(health).reduce((sum: number, h: any) => sum + (h.success ?? 0), 0)
  const totalFailure = Object.values(health).reduce((sum: number, h: any) => sum + (h.failure ?? 0), 0)
  const m = mem?.current
  const provHealth = (name: string): any => (health as any)[name]

  const tabs = [
    { id: 'overview' as const, label: t('ovTab.overview') },
    { id: 'request' as const, label: t('ovTab.request') },
    { id: 'providers' as const, label: t('ovTab.providers') },
    { id: 'system' as const, label: t('ovTab.system') },
  ]

  return (
    <div className="mx-auto max-w-6xl space-y-4">
      {/* 顶部核心统计（首屏常驻） */}
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard icon={Layers} label={t('status.templates')} value={stats.templates ?? 0} color="#3b82f6" />
        <StatCard icon={Server} label={t('status.instances')} value={stats.instances ?? 0} color="#8b5cf6" />
        <StatCard icon={Database} label={t('status.memory')} value={stats.memory_count ?? 0} color="#10b981" />
        <StatCard icon={AlertCircle} label={t('status.cooling')} value={cooling} color={cooling ? '#f59e0b' : '#6b7280'} />
      </div>

      {/* 分页 tab 条 */}
      <div className="flex flex-wrap gap-2">
        {tabs.map((tb) => (
          <button
            key={tb.id}
            onClick={() => setTab(tb.id)}
            className={`rounded-xl px-4 py-2 text-sm font-medium transition ${
              tab === tb.id ? 'bg-emerald-500/15 text-emerald-600' : 'hover:bg-white/5'
            }`}
            style={{ color: tab === tb.id ? undefined : 'var(--text-sub)', border: '1px solid var(--border)' }}
          >
            {tb.label}
          </button>
        ))}
      </div>

      {/* 概览：部署 + 核心请求统计 */}
      {tab === 'overview' && (
        <div className="space-y-4">
          <Card className="p-5">
            <div className="mb-3 flex items-center gap-2 text-sm font-semibold" style={{ color: 'var(--text)' }}>
              <Server className="h-4 w-4 text-emerald-400" />{t('status.deploy')}
            </div>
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
              <DeployItem label={t('status.moliTabs')} value={moliSt?.tabs != null ? `${moliSt.tabs} / ${moliSt.maxTab ?? '?'}` : (moliSt?.ok ? (moliSt.running ? '…' : '—') : '—')} />
            </div>
          </Card>
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <StatCard icon={BarChart3} label={t('monitor.total')} value={ov?.total_requests ?? 0} color="#3b82f6" />
            <StatCard icon={CheckCircle} label={t('monitor.success')} value={ov?.success_count ?? 0} sub={`${(ov?.success_rate ?? 0).toFixed(1)}%`} color="#10b981" />
            <StatCard icon={AlertCircle} label={t('monitor.error')} value={ov?.error_count ?? 0} color="#ef4444" />
            <StatCard icon={Activity} label={t('monitor.successRate')} value={`${(ov?.success_rate ?? 0).toFixed(1)}%`} color="#8b5cf6" />
          </div>
          <Card className="p-4 text-sm leading-relaxed" style={{ color: 'var(--text-dim)' }}>
            <div className="mb-2 flex items-center gap-2"><Info className="h-3.5 w-3.5" />{t('common.refresh')}</div>
            <p>{t('status.overview')}</p>
            <p>{t('status.success')} {totalSuccess} / {t('status.failure')} {totalFailure}</p>
          </Card>
        </div>
      )}

      {/* 请求：趋势柱状图 + 内存 */}
      {tab === 'request' && (
        <div className="space-y-4">
          <div className="grid gap-4 lg:grid-cols-2">
            <Card className="p-5">
              <div className="mb-4 flex items-center gap-2 text-sm font-semibold" style={{ color: 'var(--text)' }}>
                <Activity className="h-4 w-4 text-emerald-400" />{t('monitor.blocks')}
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
            <StatCard icon={Activity} label={t('monitor.goroutines')} value={m?.goroutines ?? 0} sub={`${t('monitor.gc')} ${m?.num_gc ?? 0}`} color="#f59e0b" />
          </div>
        </div>
      )}

      {/* 供应商：源健康 + 分布（行点击 → 抽屉详情） */}
      {tab === 'providers' && (
        <div className="space-y-4">
          <Card className="p-5">
            <div className="mb-3 flex items-center gap-2 text-sm font-semibold" style={{ color: 'var(--text)' }}>
              <Activity className="h-4 w-4 text-emerald-400" />{t('status.sourceHealth')}
            </div>
            {Object.keys(health).length === 0 ? (
              <div className="text-sm" style={{ color: 'var(--text-dim)' }}>{t('status.noHealth')}</div>
            ) : (
              <div className="space-y-2">
                {Object.entries(health).sort(([a], [b]) => a.localeCompare(b)).map(([name, h]: any) => (
                  <div key={name} className="flex items-center justify-between gap-3 rounded-xl border px-3 py-2 text-sm" style={{ borderColor: 'var(--border)', background: 'var(--panel-2)' }}>
                    <div className="flex min-w-0 items-center gap-2">
                      <span className={`inline-block h-2 w-2 shrink-0 rounded-full ${h.cooldown ? 'bg-amber-400' : (h.failure > h.success && h.failure > 0) ? 'bg-red-500' : 'bg-emerald-500'}`} />
                      <span className="truncate" style={{ color: 'var(--text)' }}>{name}</span>
                      {h.cooldown && <span className="shrink-0 text-[10px]" style={{ color: 'var(--text-sub)' }}>{t('status.cooldown')} {Math.ceil(h.cooldown_left_ms / 1000)}s</span>}
                    </div>
                    <div className="flex shrink-0 items-center gap-3 text-xs" style={{ color: 'var(--text-sub)' }}>
                      <span>{t('status.success')} {h.success}</span>
                      <span>{t('status.failure')} {h.failure}</span>
                      <span>{t('status.rate')} {h.rate}%</span>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </Card>
          <Card className="overflow-hidden">
            <div className="border-b px-5 py-4 text-sm font-semibold" style={{ borderColor: 'var(--border)', color: 'var(--text)' }}>{t('monitor.providers')}</div>
            {provs.length === 0 ? (
              <div className="px-5 py-10 text-center text-sm" style={{ color: 'var(--text-dim)' }}>{t('monitor.noData')}</div>
            ) : (
              <div className="divide-y" style={{ borderColor: 'var(--border)' }}>
                {provs.map((p) => (
                  <button key={p.name} onClick={() => setSelProv(p)} className="flex w-full items-center gap-3 px-5 py-3 text-sm transition hover:bg-white/5" style={{ textAlign: 'left' }}>
                    <span className="font-mono" style={{ color: 'var(--text)' }}>{p.name}</span>
                    <span className="ml-auto flex items-center gap-2">
                      <Badge tone={p.status === 'healthy' ? 'green' : p.status === 'error' ? 'red' : 'amber'}>{p.status}</Badge>
                      <span style={{ color: 'var(--text-sub)' }}>{p.total_requests} req · {p.error_rate.toFixed(1)}%</span>
                    </span>
                  </button>
                ))}
              </div>
            )}
          </Card>
        </div>
      )}

      {/* 系统：搜索库缓存 + 子进程（行点击 → 抽屉详情） */}
      {tab === 'system' && (
        <div className="space-y-4">
          <Card className="overflow-hidden">
            <div className="border-b px-5 py-4 text-sm font-semibold" style={{ borderColor: 'var(--border)', color: 'var(--text)' }}>
              <Activity className="h-4 w-4 mr-2 inline text-emerald-400" />{t('monitor.moliTitle')}
              <span className={`ml-2 inline-block h-2 w-2 rounded-full ${moliSt?.running ? 'bg-emerald-500' : 'bg-red-500'}`} />
              <span className="ml-1 text-[10px] font-normal" style={{ color: 'var(--text-dim)' }}>{moliSt?.running ? t('monitor.moliRunning') : t('monitor.moliStopped')}</span>
            </div>
            <div className="px-5 py-4">
              <div className="grid grid-cols-2 gap-x-6 gap-y-3 text-sm sm:grid-cols-4">
                <div><div className="text-[11px]" style={{ color: 'var(--text-dim)' }}>{t('status.version')}</div><div className="font-mono text-xs" style={{ color: 'var(--text)' }}>{moliSt?.version || '—'}</div></div>
                <div><div className="text-[11px]" style={{ color: 'var(--text-dim)' }}>{t('status.pid')}</div><div className="font-mono text-xs" style={{ color: 'var(--text)' }}>{moliSt?.pid || '—'}</div></div>
                <div><div className="text-[11px]" style={{ color: 'var(--text-dim)' }}>{t('status.moliTabs')}</div><div className="font-mono text-xs" style={{ color: 'var(--text)' }}>{moliSt?.tabs ?? 0} / {moliSt?.maxTab ?? '—'}</div></div>
                <div><div className="text-[11px]" style={{ color: 'var(--text-dim)' }}>{t('status.moliMem')} / 上限</div><div className="font-mono text-xs" style={{ color: 'var(--text)' }}>{Math.round(moliSt?.rss_mb ?? 0)}MB / {moliSt?.memoryLimitMb ?? '—'}MB</div></div>
              </div>
              <div className="mt-3 flex flex-wrap gap-2">
                <button onClick={() => moliControl('restart')} className="rounded-lg border px-3 py-1.5 text-xs font-medium transition hover:bg-white/5" style={{ borderColor: 'var(--border)', color: 'var(--text)' }}>{t('monitor.moliRestart')}</button>
                <button onClick={moliEnforce} className="rounded-lg border px-3 py-1.5 text-xs font-medium transition hover:bg-white/5" style={{ borderColor: 'var(--border)', color: 'var(--text)' }}>{t('monitor.moliEnforce')}</button>
              </div>
              {moliAction && <div className="mt-2 text-xs" style={{ color: 'var(--text-sub)' }}>{moliAction}</div>}
            </div>
          </Card>
          <Card className="overflow-hidden">
            <div className="border-b px-5 py-4 text-sm font-semibold" style={{ borderColor: 'var(--border)', color: 'var(--text)' }}>
              <HardDrive className="h-4 w-4 mr-2 inline" />{t('monitor.libTitle')}
            </div>
            <div className="px-5 py-3 text-sm">
              <div className="flex justify-between"><span style={{ color: 'var(--text-sub)' }}>{t('monitor.libHits')}</span><span className="font-mono" style={{ color: 'var(--text)' }}>{lib?.hits ?? 0}</span></div>
              <div className="flex justify-between mt-1"><span style={{ color: 'var(--text-sub)' }}>{t('monitor.libMisses')}</span><span className="font-mono" style={{ color: 'var(--text)' }}>{lib?.misses ?? 0}</span></div>
              <div className="flex justify-between mt-1"><span style={{ color: 'var(--text-sub)' }}>{t('monitor.libTotal')}</span><span className="font-mono" style={{ color: 'var(--text)' }}>{lib?.total ?? 0}</span></div>
              <div className="flex justify-between mt-2"><span className="font-semibold" style={{ color: 'var(--text)' }}>{t('monitor.libRate')}</span><span className="font-mono font-bold" style={{ color: libRateColor(lib?.hit_rate ?? 0) }}>{(lib?.hit_rate ?? 0).toFixed(1)}%</span></div>
            </div>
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
                  <button key={pr.pid} onClick={() => setSelProc(pr)} className="flex w-full items-center gap-3 px-5 py-3 text-sm transition hover:bg-white/5" style={{ textAlign: 'left' }}>
                    <span className="font-mono w-24" style={{ color: 'var(--text)' }}>{pr.name}</span>
                    <span className="font-mono w-12" style={{ color: 'var(--text-dim)' }}>{pr.state}</span>
                    <span className="w-16 text-right font-mono" style={{ color: 'var(--text)' }}>{pr.rss_mb.toFixed(1)} MB</span>
                    <span className="ml-auto text-[10px] truncate max-w-[34vw]" style={{ color: 'var(--text-dim)' }} title={pr.cmdline}>{pr.cmdline}</span>
                    {pr.self && <span className="ml-2 text-[10px] bg-emerald-500/10 text-emerald-600 px-1.5 py-0.5 rounded">{t('monitor.self')}</span>}
                  </button>
                ))}
              </div>
            )}
          </Card>
        </div>
      )}

      {/* 供应商详情抽屉 */}
      <Drawer open={!!selProv} title={selProv?.name || ''} subtitle={selProv?.status} onClose={() => setSelProv(null)}>
        {selProv && (
          <div className="space-y-3 text-sm">
            <div className="flex items-center justify-between"><span style={{ color: 'var(--text-sub)' }}>{t('monitor.providers')}</span><Badge tone={selProv.status === 'healthy' ? 'green' : selProv.status === 'error' ? 'red' : 'amber'}>{selProv.status}</Badge></div>
            <div className="flex items-center justify-between"><span style={{ color: 'var(--text-sub)' }}>{t('monitor.total')}</span><span className="font-mono" style={{ color: 'var(--text)' }}>{selProv.total_requests}</span></div>
            <div className="flex items-center justify-between"><span style={{ color: 'var(--text-sub)' }}>{t('monitor.error')}</span><span className="font-mono" style={{ color: 'var(--text)' }}>{selProv.error_rate.toFixed(1)}%</span></div>
            {(() => {
              const h = provHealth(selProv.name)
              if (!h) return null
              return (
                <div className="mt-2 space-y-3 border-t pt-3" style={{ borderColor: 'var(--border)' }}>
                  <div className="flex items-center justify-between"><span style={{ color: 'var(--text-sub)' }}>{t('status.success')}</span><span className="font-mono" style={{ color: 'var(--text)' }}>{h.success ?? 0}</span></div>
                  <div className="flex items-center justify-between"><span style={{ color: 'var(--text-sub)' }}>{t('status.failure')}</span><span className="font-mono" style={{ color: 'var(--text)' }}>{h.failure ?? 0}</span></div>
                  <div className="flex items-center justify-between"><span style={{ color: 'var(--text-sub)' }}>{t('status.rate')}</span><span className="font-mono" style={{ color: 'var(--text)' }}>{h.rate ?? 0}%</span></div>
                  {h.cooldown && <div className="text-xs" style={{ color: 'var(--text-sub)' }}>{t('status.cooldown')} {Math.ceil(h.cooldown_left_ms / 1000)}s</div>}
                </div>
              )
            })()}
          </div>
        )}
      </Drawer>

      {/* 进程详情抽屉 */}
      <Drawer open={!!selProc} title={selProc?.name || ''} subtitle={selProc ? `${selProc.pid}` : ''} onClose={() => setSelProc(null)}>
        {selProc && (
          <div className="space-y-3 text-sm">
            <div className="flex items-center justify-between"><span style={{ color: 'var(--text-sub)' }}>{t('monitor.processes')}</span><span className="font-mono" style={{ color: 'var(--text)' }}>{selProc.pid}</span></div>
            <div className="flex items-center justify-between"><span style={{ color: 'var(--text-sub)' }}>state</span><span className="font-mono" style={{ color: 'var(--text)' }}>{selProc.state}</span></div>
            <div className="flex items-center justify-between"><span style={{ color: 'var(--text-sub)' }}>{t('monitor.rss')}</span><span className="font-mono" style={{ color: 'var(--text)' }}>{selProc.rss_mb.toFixed(1)} MB</span></div>
            <div className="flex items-center justify-between"><span style={{ color: 'var(--text-sub)' }}>VMS</span><span className="font-mono" style={{ color: 'var(--text)' }}>{selProc.vms_mb.toFixed(0)} MB</span></div>
            <div className="flex items-center justify-between"><span style={{ color: 'var(--text-sub)' }}>{t('monitor.hwm')}</span><span className="font-mono" style={{ color: 'var(--text)' }}>{selProc.peak_mb.toFixed(0)} MB</span></div>
            <div className="flex items-center justify-between"><span style={{ color: 'var(--text-sub)' }}>uptime</span><span className="font-mono" style={{ color: 'var(--text)' }}>{selProc.uptime_sec}s</span></div>
            {selProc.cmdline && <div className="border-t pt-3 text-xs break-all" style={{ borderColor: 'var(--border)', color: 'var(--text-dim)' }}>{selProc.cmdline}</div>}
          </div>
        )}
      </Drawer>
    </div>
  )
}
