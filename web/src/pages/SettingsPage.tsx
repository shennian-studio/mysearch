import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Settings as SettingsIcon, Loader2, CheckCircle, AlertCircle, Globe } from 'lucide-react'
import { Card } from '../components/Card'
import { CollapsibleSection } from '../components/CollapsibleSection'
import api from '../api'
import type { Settings as SettingsType } from '../types'

export function SettingsPage({ s, setS }: { s: SettingsType | null; setS: (v: SettingsType) => void }) {
  const { t } = useTranslation()
  const it = t('settings', { returnObjects: true }) as any
  const [loading, setLoading] = useState(false)
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null)

  const save = async () => {
    if (!s) return
    setLoading(true)
    setMsg(null)
    try {
      await api.settings.save(s)
      setMsg({ ok: true, text: t('settings.saved') })
    } catch (err: any) {
      setMsg({ ok: false, text: t('settings.fail', { err: err.message }) })
    } finally {
      setLoading(false)
    }
  }

  if (!s) return <Card className="p-12 text-center">{t('common.refresh')}</Card>

  return (
    <div className="mx-auto max-w-5xl space-y-6">
      <Card className="p-6">
        <div className="mb-4 flex items-center gap-2 text-sm font-semibold" style={{ color: 'var(--text)' }}>
          <SettingsIcon className="h-4 w-4" />{it.title}
        </div>
        <p className="mb-4 text-sm" style={{ color: 'var(--text-sub)' }}>{it.desc}</p>
        <CollapsibleSection title={it.baseTitle} defaultOpen>
        <div className="grid gap-3 sm:grid-cols-2">
          <div className="space-y-3">
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.bind}</label>
            <input
              value={s.bind}
              onChange={(e) => setS({ ...s, bind: e.target.value })}
              className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            />
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.port}</label>
            <input
              type="number"
              value={s.port}
              onChange={(e) => setS({ ...s, port: Number(e.target.value) || s.port })}
              className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            />
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.token}</label>
            <input
              type="password"
              placeholder={t('settings.tokenPlaceholder')}
              value={s.token}
              onChange={(e) => setS({ ...s, token: e.target.value })}
              className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            />
            <p className="text-xs" style={{ color: 'var(--text-dim)' }}>{t('settings.tokenHint')}</p>
          </div>
          <div className="space-y-3">
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.default}</label>
            <input
              value={s.default}
              onChange={(e) => setS({ ...s, default: e.target.value })}
              className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            />
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.strategy}</label>
            <select
              value={s.strategy}
              onChange={(e) => setS({ ...s, strategy: e.target.value })}
              className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            >
              <option value="round-robin">{t('settings.strategyRoundRobin')}</option>
              <option value="sticky">{t('settings.strategySticky')}</option>
              <option value="aggregate">{t('settings.strategyAggregate')}</option>
            </select>
            <div className="text-xs leading-relaxed" style={{ color: 'var(--text-dim)' }}>{it.strategyDesc}</div>
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.aggregateTimeout}</label>
            <input
              type="number"
              min={0}
              value={s.aggregateTimeoutMs ?? 8000}
              onChange={(e) => setS({ ...s, aggregateTimeoutMs: Number(e.target.value) || 0 })}
              className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            />
            <div className="text-xs leading-relaxed" style={{ color: 'var(--text-dim)' }}>{it.aggregateTimeoutDesc}</div>
            <label className="flex cursor-pointer items-start gap-2 text-sm" style={{ color: 'var(--text)' }}>
              <input
                type="checkbox"
                checked={!!s.cacheFill}
                onChange={(e) => setS({ ...s, cacheFill: e.target.checked })}
                className="mt-0.5 h-4 w-4 rounded accent-emerald-500"
              />
              <span>
                <span className="font-medium">{it.cacheFill}</span>
                <span className="block text-xs leading-relaxed" style={{ color: 'var(--text-sub)' }}>{it.cacheFillDesc}</span>
              </span>
            </label>
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.cooldownMs}</label>
            <input
              type="number"
              value={s.cooldownMs}
              onChange={(e) => setS({ ...s, cooldownMs: Number(e.target.value) || s.cooldownMs })}
              className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            />
            <label className="flex cursor-pointer items-start gap-2 text-sm" style={{ color: 'var(--text)' }}>
              <span className="font-medium">{it.moli}</span>
              <span className="block text-xs leading-relaxed" style={{ color: 'var(--text-sub)' }}>{it.moliMaxConcurrentDesc}</span>
            </label>
            <div className="flex items-center gap-2">
              <input
                type="number"
                min="1"
                max="32"
                value={s.moli.maxConcurrent}
                onChange={(e) => setS({ ...s, moli: { ...s.moli, maxConcurrent: Number(e.target.value) || s.moli.maxConcurrent } })}
                className="w-24 rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
                style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
              />
              <span className="text-[10px]" style={{ color: 'var(--text-sub)' }}>{it.concurrent} · {t('settings.moliMaxConcurrentNote')}</span>
            </div>
          </div>
        </div>
      </CollapsibleSection>
      <CollapsibleSection title={it.memTitle} defaultOpen={false}>
        <div className="grid gap-3 sm:grid-cols-2">
          <div className="space-y-3">
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.memoryDbPath}</label>
            <input
              value={s.memory.dbPath}
              onChange={(e) => setS({ ...s, memory: { ...s.memory, dbPath: e.target.value } })}
              className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            />
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.memoryMaxResults}</label>
            <input
              type="number"
              value={s.memory.maxResults}
              onChange={(e) => setS({ ...s, memory: { ...s.memory, maxResults: Number(e.target.value) || s.memory.maxResults } })}
              className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            />
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.memoryBackupInterval}</label>
            <input
              type="number"
              min="0"
              value={s.memory.backupIntervalSec}
              onChange={(e) => setS({ ...s, memory: { ...s.memory, backupIntervalSec: Number(e.target.value) || s.memory.backupIntervalSec } })}
              className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            />
            <span className="text-[10px]" style={{ color: 'var(--text-sub)' }}>{it.memoryBackupIntervalDesc}</span>
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.memoryBackupKeep}</label>
            <input
              type="number"
              min="0"
              value={s.memory.backupKeep}
              onChange={(e) => setS({ ...s, memory: { ...s.memory, backupKeep: Number(e.target.value) || s.memory.backupKeep } })}
              className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            />
            <span className="text-[10px]" style={{ color: 'var(--text-sub)' }}>{it.memoryBackupKeepDesc}</span>
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.memoryDedupInterval}</label>
            <input
              type="number"
              min="0"
              value={s.memory.dedupIntervalSec}
              onChange={(e) => setS({ ...s, memory: { ...s.memory, dedupIntervalSec: Number(e.target.value) || s.memory.dedupIntervalSec } })}
              className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            />
            <span className="text-[10px]" style={{ color: 'var(--text-sub)' }}>{it.memoryDedupIntervalDesc}</span>
          </div>
        </div>
      </CollapsibleSection>
      <CollapsibleSection title={it.searchTitle} defaultOpen={false}>
        <div className="grid gap-3 sm:grid-cols-2">
          <div className="space-y-3">
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.searchAlgorithm}</label>
            <select
              value={s.search?.algorithm ?? 'default'}
              onChange={(e) => setS({ ...s, search: { ...s.search, algorithm: e.target.value } })}
              className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            >
              <option value="default">{t('settings.algorithmDefault')}</option>
              <option value="lua">{t('settings.algorithmLua')}</option>
            </select>
            <div className="text-xs leading-relaxed" style={{ color: 'var(--text-dim)' }}>{it.searchAlgorithmDesc}</div>
            <label className="flex cursor-pointer items-start gap-2 text-sm" style={{ color: 'var(--text)' }}>
              <input
                type="checkbox"
                checked={!!s.search?.libFirst}
                onChange={(e) => setS({ ...s, search: { ...s.search, libFirst: e.target.checked } })}
                className="mt-0.5 h-4 w-4 rounded accent-emerald-500"
              />
              <span>
                <span className="font-medium">{t('settings.libFirst')}</span>
                <span className="block text-xs leading-relaxed" style={{ color: 'var(--text-sub)' }}>{t('settings.libFirstDesc')}</span>
              </span>
            </label>
            {s.search?.libFirst && (
              <div className="rounded-xl border p-4 space-y-3" style={{ borderColor: 'var(--border)' }}>
                <div className="text-xs leading-relaxed" style={{ color: 'var(--text-sub)' }}>
                  {t('settings.libFirstPolicyDesc')}
                </div>
                <div className="grid gap-3 sm:grid-cols-2">
                  {([
                    ['minResults', t('settings.libFirstMinResults'), '3'],
                    ['maxAgeDays', t('settings.libFirstMaxAgeDays'), '90'],
                    ['minScore', t('settings.libFirstMinScore'), '0.3'],
                    ['maxResults', t('settings.libFirstMaxResults'), '0'],
                  ] as const).map(([key, label, ph]) => (
                    <div key={key}>
                      <label className="mb-1 block text-[11px]" style={{ color: 'var(--text-sub)' }}>{label}</label>
                      <input
                        type="number"
                        step={key === 'minScore' ? '0.1' : '1'}
                        value={s.search?.libFirstPolicy?.[key] ?? ''}
                        placeholder={ph}
                        onChange={(e) => {
                          const raw = e.target.value
                          const num = raw === '' ? 0 : Number(raw)
                          setS({
                            ...s,
                            search: {
                              ...s.search,
                              libFirstPolicy: { ...(s.search?.libFirstPolicy ?? { minResults: 0, minScore: 0, maxAgeDays: 0, maxResults: 0 }), [key]: num },
                            },
                          })
                        }}
                        className="w-full rounded-xl border px-3 py-2 text-sm outline-none"
                        style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
                      />
                    </div>
                  ))}
                </div>
                <div className="text-[11px] leading-relaxed" style={{ color: 'var(--text-dim)' }}>
                  {t('settings.libFirstPolicyHint')}
                </div>
              </div>
            )}
            {s.search?.algorithm === 'lua' && (
              <>
                <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.searchAlgorithmScript}</label>
                <input
                  value={s.search?.algorithmScript ?? ''}
                  onChange={(e) => setS({ ...s, search: { ...s.search, algorithmScript: e.target.value } })}
                  placeholder="algorithms/my_rank.lua"
                  className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
                  style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
                />
                <div className="text-xs leading-relaxed" style={{ color: 'var(--text-dim)' }}>{it.searchAlgorithmScriptDesc}</div>
              </>
            )}
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.searchDecayTau}</label>
                <input
                  type="number" min="0" step="1"
                  value={s.search?.decayTauDays ?? 30}
                  onChange={(e) => setS({ ...s, search: { ...s.search, decayTauDays: Number(e.target.value) || 0 } })}
                  className="mt-1 w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
                  style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
                />
              </div>
              <div>
                <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.searchDecayWeight}</label>
                <input
                  type="number" min="0" step="0.05"
                  value={s.search?.decayWeight ?? 0.1}
                  onChange={(e) => setS({ ...s, search: { ...s.search, decayWeight: Number(e.target.value) || 0 } })}
                  className="mt-1 w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
                  style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
                />
              </div>
            </div>
            <div className="text-xs leading-relaxed" style={{ color: 'var(--text-dim)' }}>{it.searchDecayDesc}</div>
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.searchProviderTimeout}</label>
            <input
              type="number" min="0" step="1000"
              value={s.search?.providerTimeoutMs ?? 20000}
              onChange={(e) => setS({ ...s, search: { ...s.search, providerTimeoutMs: Number(e.target.value) || 0 } })}
              className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            />
            <div className="text-xs leading-relaxed" style={{ color: 'var(--text-dim)' }}>{it.searchProviderTimeoutDesc}</div>
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.searchMaxResults}</label>
                <input
                  type="number" min="1"
                  value={s.search?.maxResults ?? 5}
                  onChange={(e) => setS({ ...s, search: { ...s.search, maxResults: Number(e.target.value) || 0 } })}
                  className="mt-1 w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
                  style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
                />
              </div>
              <div>
                <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.searchMaxResultsCap}</label>
                <input
                  type="number" min="1"
                  value={s.search?.maxResultsCap ?? 50}
                  onChange={(e) => setS({ ...s, search: { ...s.search, maxResultsCap: Number(e.target.value) || 0 } })}
                  className="mt-1 w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
                  style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
                />
              </div>
            </div>
            <div className="text-xs leading-relaxed" style={{ color: 'var(--text-dim)' }}>{it.searchMaxResultsDesc}</div>
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.searchRetryCount}</label>
                <input
                  type="number" min="0"
                  value={s.search?.retryCount ?? 1}
                  onChange={(e) => setS({ ...s, search: { ...s.search, retryCount: Number(e.target.value) || 0 } })}
                  className="mt-1 w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
                  style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
                />
              </div>
              <div>
                <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.searchRetrySleep}</label>
                <input
                  type="number" min="0" step="100"
                  value={s.search?.retrySleepMs ?? 500}
                  onChange={(e) => setS({ ...s, search: { ...s.search, retrySleepMs: Number(e.target.value) || 0 } })}
                  className="mt-1 w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
                  style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
                />
              </div>
            </div>
            <div className="text-xs leading-relaxed" style={{ color: 'var(--text-dim)' }}>{it.searchRetryDesc}</div>
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{t('settings.minResults')}</label>
                <input
                  type="number" min="1"
                  value={s.search?.minResults ?? 1}
                  onChange={(e) => setS({ ...s, search: { ...s.search, minResults: Number(e.target.value) || 1 } })}
                  className="mt-1 w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
                  style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
                />
              </div>
              <div>
                <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{t('settings.maxProviders')}</label>
                <input
                  type="number" min="1"
                  value={s.search?.maxProviders ?? 1}
                  onChange={(e) => setS({ ...s, search: { ...s.search, maxProviders: Number(e.target.value) || 1 } })}
                  className="mt-1 w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
                  style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
                />
              </div>
            </div>
            <div className="text-xs leading-relaxed" style={{ color: 'var(--text-dim)' }}>{t('settings.minResultsDesc')}</div>
            <div className="text-xs leading-relaxed" style={{ color: 'var(--text-dim)' }}>{t('settings.maxProvidersDesc')}</div>
            <div className="mt-2 border-t pt-3" style={{ borderColor: 'var(--border)' }}>
              <div className="text-xs font-medium" style={{ color: 'var(--text)' }}>{t('settings.combineTitle')}</div>
              <div className="mt-1 text-xs leading-relaxed" style={{ color: 'var(--text-dim)' }}>{t('settings.combineDesc')}</div>
            </div>
            <div className="mt-2 border-t pt-3" style={{ borderColor: 'var(--border)' }}>
              <div className="text-xs font-medium" style={{ color: 'var(--text)' }}>{it.cooldownTitle}</div>
              <div className="mt-2 grid grid-cols-2 gap-3">
                <div>
                  <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.cooldownStrategy}</label>
                  <select
                    value={s.search?.cooldownStrategy || 'linear'}
                    onChange={(e) => setS({ ...s, search: { ...s.search, cooldownStrategy: e.target.value } })}
                    className="mt-1 w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
                    style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
                  >
                    <option value="fixed">{it.cooldownStrategyFixed}</option>
                    <option value="linear">{it.cooldownStrategyLinear}</option>
                    <option value="exponential">{it.cooldownStrategyExponential}</option>
                  </select>
                </div>
                <div>
                  <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.cooldownMaxMs}</label>
                  <input
                    type="number" min="0" step="10000"
                    value={s.search?.cooldownMaxMs || 1800000}
                    onChange={(e) => setS({ ...s, search: { ...s.search, cooldownMaxMs: Number(e.target.value) || 0 } })}
                    className="mt-1 w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
                    style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
                  />
                </div>
              </div>
              <div className="text-xs leading-relaxed" style={{ color: 'var(--text-dim)' }}>{it.cooldownStrategyDesc} {it.cooldownMaxMsDesc}</div>
              <div className="mt-2">
                <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.captchaCooldownMs}</label>
                <input
                  type="number" min="0" step="60000"
                  value={s.search?.captchaCooldownMs || 3600000}
                  onChange={(e) => setS({ ...s, search: { ...s.search, captchaCooldownMs: Number(e.target.value) || 0 } })}
                  className="mt-1 w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
                  style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
                />
                <div className="text-xs leading-relaxed" style={{ color: 'var(--text-dim)' }}>{it.captchaCooldownMsDesc}</div>
              </div>
              <label className="mt-2 flex cursor-pointer items-start gap-2 text-sm" style={{ color: 'var(--text)' }}>
                <input
                  type="checkbox"
                  checked={s.search?.emptyResultIsFailure !== false}
                  onChange={(e) => setS({ ...s, search: { ...s.search, emptyResultIsFailure: e.target.checked } })}
                  className="mt-0.5 h-4 w-4 rounded accent-emerald-500"
                />
                <span>
                  <span className="font-medium">{it.emptyResultIsFailure}</span>
                  <span className="block text-xs leading-relaxed" style={{ color: 'var(--text-sub)' }}>{it.emptyResultIsFailureDesc}</span>
                </span>
              </label>
            </div>
            <div className="text-xs font-medium" style={{ color: 'var(--text)' }}>{it.searchBlockedDomains}</div>
            <input
              type="text"
              placeholder="decodo.com, statproxies.com"
              value={(s.search?.blockedDomains ?? []).join(', ')}
              onChange={(e) => setS({ ...s, search: { ...s.search, blockedDomains: e.target.value.split(',').map((x) => x.trim()).filter(Boolean) } })}
              className="mt-1 w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            />
            <div className="text-xs leading-relaxed" style={{ color: 'var(--text-dim)' }}>{it.searchBlockedDomainsDesc}</div>
            <div className="text-xs font-medium" style={{ color: 'var(--text)' }}>{it.searchConfidence}</div>
            <div className="grid grid-cols-3 gap-2">
              {([
                ['base', it.confBase], ['step8', it.confStep8], ['step4', it.confStep4],
                ['step2', it.confStep2], ['step1', it.confStep1], ['engine3', it.confEngine3],
                ['engine2', it.confEngine2], ['answer', it.confAnswer], ['max', it.confMax],
              ] as [keyof typeof s.search.confidence, string][]).map(([k, label]) => (
                <div key={k}>
                  <label className="text-[11px]" style={{ color: 'var(--text-sub)' }}>{label}</label>
                  <input
                    type="number" min="0" max="100"
                    value={s.search?.confidence?.[k] ?? 0}
                    onChange={(e) => setS({ ...s, search: { ...s.search, confidence: { ...s.search.confidence, [k]: Number(e.target.value) || 0 } } })}
                    className="mt-0.5 w-full rounded-xl border py-2 pl-3 pr-2 text-sm outline-none"
                    style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
                  />
                </div>
              ))}
            </div>
          </div>
        </div>
      </CollapsibleSection>
        <div className="mt-4 text-xs" style={{ color: 'var(--text-dim)' }}>{it.note}</div>
        <div className="mt-4 flex items-center gap-3">
          <button
            onClick={save}
            disabled={loading}
            className="inline-flex items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-emerald-500 to-emerald-600 px-7 py-3 text-sm font-semibold text-white shadow-lg shadow-emerald-500/20 transition disabled:opacity-40"
          >
            {loading ? <Loader2 className="h-4 w-4 animate-spin" /> : <SettingsIcon className="h-4 w-4" />}
            {loading ? it.saving : it.saveBtn}
          </button>
          {msg && <span className={`text-xs font-medium ${msg.ok ? 'text-emerald-600' : 'text-red-600'}`}>{msg.text}</span>}
        </div>
      </Card>

      <Card className="p-6">
        <div className="mb-4 flex items-center gap-2 text-sm font-semibold" style={{ color: 'var(--text)' }}>
          <Globe className="h-4 w-4" />{it.webFetchTitle}
        </div>
        <p className="mb-4 text-sm" style={{ color: 'var(--text-sub)' }}>{it.webFetchDesc}</p>
        <div className="grid gap-3 sm:grid-cols-2">
          <div className="space-y-3">
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.webFetchProxy}</label>
            <input
              value={s.webFetch?.proxy ?? ''}
              onChange={(e) => setS({ ...s, webFetch: { ...(s.webFetch ?? { proxy: '', proxyDomains: [], defaultMode: 'proxy' }), proxy: e.target.value } })}
              placeholder="http://192.168.31.213:10020"
              className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            />
            <div className="text-xs leading-relaxed" style={{ color: 'var(--text-dim)' }}>{it.webFetchProxyDesc}</div>
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.webFetchMode}</label>
            <select
              value={s.webFetch?.defaultMode ?? 'proxy'}
              onChange={(e) => setS({ ...s, webFetch: { ...(s.webFetch ?? { proxy: '', proxyDomains: [], defaultMode: 'proxy' }), defaultMode: e.target.value } })}
              className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            >
              <option value="proxy">{it.webFetchModeProxy}</option>
              <option value="direct">{it.webFetchModeDirect}</option>
            </select>
          </div>
          <div className="space-y-3">
            <label className="flex items-center gap-2 text-sm" style={{ color: 'var(--text)' }}>{it.webFetchDomains}</label>
            <textarea
              rows={6}
              value={(s.webFetch?.proxyDomains ?? []).join('\n')}
              onChange={(e) => setS({ ...s, webFetch: { ...(s.webFetch ?? { proxy: '', proxyDomains: [], defaultMode: 'proxy' }), proxyDomains: e.target.value.split('\n').map((x) => x.trim()).filter(Boolean) } })}
              placeholder={'github.com\npypi.org\ngo.dev'}
              className="w-full rounded-xl border py-2.5 pl-4 pr-4 text-sm outline-none"
              style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
            />
            <div className="text-xs leading-relaxed" style={{ color: 'var(--text-dim)' }}>{it.webFetchDomainsDesc}</div>
          </div>
        </div>
      </Card>
      {msg && !loading && (
        <Card className={`p-4 border rounded-xl ${msg.ok ? 'border-emerald-500/30 bg-emerald-500/5 text-emerald-600' : 'border-red-500/30 bg-red-500/5 text-red-600'}`}>
          <div className="flex items-center gap-2">
            {msg.ok ? <CheckCircle className="h-4 w-4" /> : <AlertCircle className="h-4 w-4" />}{msg.text}
          </div>
        </Card>
      )}
    </div>
  )
}
