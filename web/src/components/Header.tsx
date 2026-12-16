import React from 'react'
import { useTranslation } from 'react-i18next'
import { Menu, ChevronRight, RotateCcw } from 'lucide-react'
import type { Tab } from '../types'
import { Badge } from './Badge'
import { AppearanceSwitcher } from './AppearanceSwitcher'

export function Header({ tab, onMenu, onRefresh, refreshing, collapsed, onCollapse }: {
  tab: Tab
  onMenu: () => void
  onRefresh: () => void
  refreshing: boolean
  collapsed: boolean
  onCollapse: () => void
}) {
  const { t } = useTranslation()
  const navMap: Record<Tab, string> = {
    search: t('nav.search'),
    overview: t('nav.overview'),
    knowledge: t('nav.knowledge'),
    config: t('nav.config'),
    'proxy-pool': t('nav.proxyPool'),
    logs: t('nav.logs'),
    settings: t('nav.settings'),
    lib: t('nav.lib'),
  }
  const descMap: Record<Tab, string> = {
    search: t('navDesc.search'),
    overview: t('navDesc.overview'),
    knowledge: t('navDesc.knowledge'),
    config: t('navDesc.config'),
    'proxy-pool': t('navDesc.proxyPool'),
    logs: t('navDesc.logs'),
    settings: t('navDesc.settings'),
    lib: t('navDesc.lib'),
  }

  return (
    <header className="sticky top-0 z-10 flex h-16 items-center gap-3 border-b px-4 backdrop-blur lg:px-8" style={{ background: 'var(--bg)', borderColor: 'var(--border)' }}>
      <button className="lg:hidden" onClick={onMenu} style={{ color: 'var(--text-sub)' }}>
        <Menu className="h-6 w-6" />
      </button>
      <button className="hidden lg:block rounded-lg p-1.5 transition hover:opacity-70" onClick={onCollapse} style={{ color: 'var(--text-sub)' }} title={collapsed ? t('sidebar.expand') : t('sidebar.collapse')}>
        <ChevronRight className={`h-5 w-5 transition-transform ${collapsed ? 'rotate-180' : ''}`} />
      </button>
      <div>
        <h1 className="text-lg font-semibold" style={{ color: 'var(--text)' }}>{navMap[tab]}</h1>
        <p className="text-xs" style={{ color: 'var(--text-dim)' }}>{descMap[tab]}</p>
      </div>
      <div className="ml-auto flex items-center gap-2">
        <Badge tone="green"><span className="h-1.5 w-1.5 rounded-full bg-emerald-400" />{t('common.online')}</Badge>
        <AppearanceSwitcher />
        <button onClick={onRefresh} className="inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs" style={{ borderColor: 'var(--border)', color: 'var(--text-sub)' }}>
          <RotateCcw className={`h-3.5 w-3.5 ${refreshing ? 'animate-spin' : ''}`} />{t('common.refresh')}
        </button>
      </div>
    </header>
  )
}
