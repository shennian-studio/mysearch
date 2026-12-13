import React from 'react'
import { useTranslation } from 'react-i18next'
import { SlidersHorizontal, X, RotateCcw } from 'lucide-react'
import { Badge } from './Badge'

export function ProviderPrefsPanel({ prefs, setPrefs, onClose }: {
  prefs: any
  setPrefs: (p: any) => void
  onClose: () => void
}) {
  const { t } = useTranslation()
  const toggle = (k: string) => setPrefs({ ...prefs, [k]: !prefs[k] })
  const rows: { key: string; label: string }[] = [
    { key: 'groupInstances', label: t('config.prefGroupInstances') },
    { key: 'expandTemplates', label: t('config.prefExpandTemplates') },
    { key: 'expandInstances', label: t('config.prefExpandInstances') },
    { key: 'showCooldown', label: t('config.prefShowCooldown') },
    { key: 'showUpstream', label: t('config.prefShowUpstream') },
    { key: 'showDisabled', label: t('config.prefShowDisabled') },
  ]

  return (
    <>
      <div className="fixed inset-0 z-40 bg-black/50" onClick={onClose} />
      <div className="fixed inset-y-0 right-0 z-50 w-full max-w-sm overflow-y-scroll border-l shadow-2xl" style={{ background: 'var(--panel)', borderColor: 'var(--border)' }}>
        <div className="sticky top-0 flex items-center gap-2 border-b px-5 py-4" style={{ background: 'var(--panel)', borderColor: 'var(--border)' }}>
          <SlidersHorizontal className="h-4 w-4" style={{ color: 'var(--text-sub)' }} />
          <span className="text-sm font-semibold" style={{ color: 'var(--text)' }}>{t('config.prefsTitle')}</span>
          <button onClick={onClose} className="ml-auto rounded p-1 hover:opacity-70" style={{ color: 'var(--text-sub)' }}><X className="h-4 w-4" /></button>
        </div>
        <div className="space-y-5 p-5">
          <div>
            <div className="mb-2 text-xs font-medium uppercase tracking-wider" style={{ color: 'var(--text-dim)' }}>{t('config.prefDensity')}</div>
            <div className="grid grid-cols-3 gap-1 rounded-lg p-1" style={{ background: 'var(--panel-2)' }}>
              {(['compact', 'normal', 'relaxed'] as const).map(d => (
                <button key={d} onClick={() => setPrefs({ ...prefs, density: d })}
                  className="rounded-md px-2 py-1.5 text-xs transition"
                  style={{
                    background: prefs.density === d ? 'var(--panel)' : 'transparent',
                    color: prefs.density === d ? 'var(--text)' : 'var(--text-dim)',
                    fontWeight: prefs.density === d ? 600 : 400,
                  }}>{t('config.density' + d[0].toUpperCase() + d.slice(1))}</button>
              ))}
            </div>
          </div>
          <div className="space-y-1">
            {rows.map(r => (
              <label key={r.key} className="flex cursor-pointer items-center gap-3 rounded-lg px-2 py-2 hover:bg-black/5">
                <span className="flex-1 text-sm" style={{ color: 'var(--text-sub)' }}>{r.label}</span>
                <input type="checkbox" checked={!!prefs[r.key]} onChange={() => toggle(r.key)}
                  className="h-4 w-4 cursor-pointer accent-emerald-500" />
              </label>
            ))}
          </div>
          <button onClick={() => setPrefs({ density: 'normal', groupInstances: true, expandTemplates: true, expandInstances: false, showCooldown: true, showUpstream: true, showDisabled: true })}
            className="flex w-full items-center justify-center gap-2 rounded-lg border px-4 py-2 text-sm outline-none transition"
            style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text-sub)' }}>
            <RotateCcw className="h-3.5 w-3.5" />{t('config.prefReset')}
          </button>
        </div>
      </div>
    </>
  )
}
