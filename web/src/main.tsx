import React, { useState, useEffect, useCallback } from 'react'
import { createRoot } from 'react-dom/client'
import { ThemeProvider, useTheme } from './contexts/ThemeContext'
import './i18n'
import './index.css'

import api from './api'
import type { Tab, Status, Settings, Overview } from './types'
import { tabFromPath, TAB_PATHS } from './routes'

// ---------- 组件 ----------
import { Sidebar } from './components/Sidebar'
import { Header } from './components/Header'
import { AppearanceSwitcher } from './components/AppearanceSwitcher'

// ---------- 页面 ----------
import { SearchPage } from './pages/SearchPage'
import { KnowledgePage } from './pages/KnowledgePage'
import { MonitorPage } from './pages/MonitorPage'
import { StatusPage } from './pages/StatusPage'
import { ConfigPage } from './pages/ConfigPage'
import { ProxyPoolPage } from './pages/ProxyPoolPage'
import { LogPage } from './pages/LogPage'
import { SettingsPage } from './pages/SettingsPage'
import { LibPage } from './pages/LibPage'

// ---------- 主应用 ----------
function App() {
  const [tab, setTab] = useState<Tab>('search')
  const [menuOpen, setMenuOpen] = useState(false)
  const [collapsed, setCollapsed] = useState(() => localStorage.getItem('sidebar_collapsed') === '1')
  const [stats, setStats] = useState<Status>({})
  const [settings, setSettings] = useState<Settings | null>(null)
  const [refreshing, setRefreshing] = useState(false)
  const toggleCollapse = () => setCollapsed(v => { localStorage.setItem('sidebar_collapsed', v ? '0' : '1'); return !v })
  const refresh = useCallback(async () => { setRefreshing(true); try { setStats(await api.status()) } catch {} finally { setRefreshing(false) } }, [])
  useEffect(() => {
    refresh()
    api.settings.get().then(setSettings).catch(() => {})
  }, [refresh])

  // —— 路由：URL pathname <-> Tab 状态（映射来自模块级 TAB_PATHS / PATH_TO_TAB）——
  // 初始加载：直接读 URL 决定显示哪个页面
  useEffect(() => {
    const initialTab = tabFromPath(window.location.pathname)
    setTab(initialTab)
    // 首屏若在根路径，规范化成 /search，保持地址栏与页面一致
    if (window.location.pathname === '/') {
      window.history.replaceState({ tab: initialTab }, '', TAB_PATHS[initialTab])
    }
  }, [])

  // 浏览器前进/后退 → Tab 跟着变
  useEffect(() => {
    const handler = () => setTab(tabFromPath(window.location.pathname))
    window.addEventListener('popstate', handler)
    return () => window.removeEventListener('popstate', handler)
  }, [])

  return (
    <div className="min-h-screen" style={{ background: 'var(--bg)', color: 'var(--text)' }}>
      <Sidebar tab={tab} setTab={setTab} open={menuOpen} setOpen={setMenuOpen} stats={stats} collapsed={collapsed} setCollapsed={toggleCollapse} />
      <div className={`transition-all duration-300 ${collapsed ? 'lg:pl-[72px]' : 'lg:pl-64'}`}>
        <Header tab={tab} onMenu={() => setMenuOpen(true)} onRefresh={refresh} refreshing={refreshing} collapsed={collapsed} onCollapse={toggleCollapse} />
        <main className="p-4 lg:p-8">
          {tab === 'search' && <SearchPage onSearched={refresh} />}
          {tab === 'overview' && <div className="space-y-6"><StatusPage stats={stats} onRefresh={refresh} /><MonitorPage /></div>}
          {tab === 'knowledge' && <KnowledgePage />}
          {tab === 'config' && <ConfigPage />}
          {tab === 'proxy-pool' && <ProxyPoolPage />}
          {tab === 'logs' && <LogPage />}
          {tab === 'settings' && <SettingsPage s={settings} setS={setSettings} />}
          {tab === 'lib' && <LibPage />}
        </main>
      </div>
    </div>
  )
}

createRoot(document.getElementById('root')!).render(<ThemeProvider><App /></ThemeProvider>)
