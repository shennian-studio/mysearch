import React from 'react'
import { useTranslation } from 'react-i18next'
import {
  Search, Activity, Database, Layers, Globe, FileText, Settings, X, ChevronRight, Save,
} from 'lucide-react'
import type { Tab } from '../types'
import { TAB_PATHS } from '../routes'

export function Sidebar({ tab, setTab, open, setOpen, stats, collapsed, setCollapsed }: {
  tab: Tab
  setTab: (t: Tab) => void
  open: boolean
  setOpen: (v: boolean) => void
  stats: any
  collapsed: boolean
  setCollapsed: (v: boolean) => void
}) {
  const { t } = useTranslation()
  const nav: { id: Tab; label: string; desc: string; icon: React.ElementType }[] = [
    { id: 'search', label: t('nav.search'), desc: t('navDesc.search'), icon: Search },
    { id: 'overview', label: t('nav.overview'), desc: t('navDesc.overview'), icon: Activity },
    { id: 'knowledge', label: t('nav.knowledge'), desc: t('navDesc.knowledge'), icon: Database },
    { id: 'lib', label: t('nav.lib'), desc: t('navDesc.lib'), icon: Save },
    { id: 'config', label: t('nav.config'), desc: t('navDesc.config'), icon: Layers },
    { id: 'proxy-pool', label: t('nav.proxyPool'), desc: t('navDesc.proxyPool'), icon: Globe },
    { id: 'logs', label: t('nav.logs'), desc: t('navDesc.logs'), icon: FileText },
    { id: 'settings', label: t('nav.settings'), desc: t('navDesc.settings'), icon: Settings },
  ]

  return (
    <>
      {open && <div className="fixed inset-0 z-20 bg-black/60 lg:hidden" onClick={() => setOpen(false)} />}
      <aside
        className={`fixed inset-y-0 left-0 z-30 flex flex-col border-r transition-all duration-300 lg:translate-x-0 ${collapsed ? 'w-[72px]' : 'w-64'} ${open ? 'translate-x-0 w-64' : '-translate-x-full'}`}
        style={{ background: 'var(--panel-2)', borderColor: 'var(--border)' }}
      >
        <div className={`flex h-16 items-center border-b gap-3 ${collapsed && !open ? 'justify-center px-2' : 'px-5'}`} style={{ borderColor: 'var(--border)' }}>
          <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-gradient-to-br from-emerald-400 to-cyan-500 shadow-lg shadow-emerald-500/20">
            <Search className="h-5 w-5 text-[#07110d]" />
          </div>
          {(!collapsed || open) && <div className="min-w-0">
            <div className="text-base font-semibold" style={{ color: 'var(--text)' }}>mysearch</div>
            <div className="text-[10px] uppercase tracking-widest" style={{ color: 'var(--text-dim)' }}>meta search</div>
          </div>}
          <button className="ml-auto lg:hidden" style={{ color: 'var(--text-sub)' }} onClick={() => setOpen(false)}>
            <X className="h-5 w-5" />
          </button>
        </div>
        <nav className="flex-1 space-y-1 p-3 overflow-y-scroll sidebar-scroll">
          {nav.map((n) => (
            <button
              key={n.id}
              onClick={() => {
                setTab(n.id)
                setOpen(false)
                const path = TAB_PATHS[n.id]
                if (window.location.pathname !== path) {
                  window.history.pushState({ tab: n.id }, '', path)
                }
              }}
              title={collapsed ? n.label : undefined}
              className={`group flex w-full items-center rounded-xl py-2.5 text-left transition ${collapsed && !open ? 'justify-center px-0' : 'gap-3 px-3'}`}
              style={{
                background: tab === n.id ? 'rgba(16,185,129,.1)' : 'transparent',
                color: tab === n.id ? '#10b981' : 'var(--text-sub)',
              }}
            >
              <n.icon className="h-[18px] w-[18px] shrink-0" />
              {(!collapsed || open) && <div className="min-w-0 flex-1">
                <div className="font-medium" style={{ fontSize: 'clamp(12px, 2vw, 14px)' }}>{n.label}</div>
              </div>}
              {(!collapsed || open) && tab === n.id && <ChevronRight className="h-4 w-4" />}
            </button>
          ))}
        </nav>
      </aside>
    </>
  )
}
