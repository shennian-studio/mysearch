import React, { useState, useCallback, useEffect } from 'react'
import { useTranslation } from 'react-i18next'
import { Server, Info, CheckCircle, AlertCircle, Layers, Database, Activity } from 'lucide-react'
import { Card, StatCard, Badge } from '../components/Card'
import api from '../api'
import type { Status } from '../types'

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

export function StatusPage({ stats, onRefresh }: { stats: Status; onRefresh: () => void }) {
  const { t } = useTranslation()
  const [svc, setSvc] = useState<any>(null)
  const [moliSt, setMoliSt] = useState<any>(null)

  const loadSvc = useCallback(() => {
    api.service.status().then(setSvc).catch(() => {})
    api.moli.status().then(setMoliSt).catch(() => {})
  }, [])

  useEffect(() => {
    loadSvc()
    const timer = setInterval(() => {
      onRefresh()
      loadSvc()
    }, 15000)
    return () => clearInterval(timer)
  }, [onRefresh, loadSvc])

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
          <DeployItem
            label={t('status.moli')}
            value={moliSt?.ok ? (moliSt.version || '—') : (moliSt?.error ? t('status.moliMissing') : '—')}
          />
          <DeployItem
            label={t('status.moliMem')}
            value={moliSt?.rss_mb != null ? Math.round(moliSt.rss_mb) + 'MB' : (moliSt?.ok ? (moliSt.running ? '…' : t('status.moliIdle')) : '—')}
          />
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
      <Card className="p-5">
        <div className="mb-3 flex items-center gap-2 text-sm font-semibold" style={{ color: 'var(--text)' }}>
          <Activity className="h-4 w-4 text-emerald-400" />{t('status.sourceHealth')}
        </div>
        {Object.keys(health).length === 0 ? (
          <div className="text-sm" style={{ color: 'var(--text-dim)' }}>{t('status.noHealth')}</div>
        ) : (
          <div className="space-y-2">
            {Object.entries(health).sort(([a], [b]) => a.localeCompare(b)).map(([name, h]: any) => (
              <div
                key={name}
                className="flex items-center justify-between gap-3 rounded-xl border px-3 py-2 text-sm"
                style={{ borderColor: 'var(--border)', background: 'var(--panel-2)' }}
              >
                <div className="flex min-w-0 items-center gap-2">
                  <span
                    className={`inline-block h-2 w-2 shrink-0 rounded-full ${
                      h.cooldown ? 'bg-amber-400' : (h.failure > h.success && h.failure > 0) ? 'bg-red-500' : 'bg-emerald-500'
                    }`}
                  />
                  <span className="truncate" style={{ color: 'var(--text)' }}>{name}</span>
                  {h.cooldown && (
                    <span className="shrink-0 text-[10px]" style={{ color: 'var(--text-sub)' }}>
                      {t('status.cooldown')} {Math.ceil(h.cooldown_left_ms / 1000)}s
                    </span>
                  )}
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
    </div>
  )
}
