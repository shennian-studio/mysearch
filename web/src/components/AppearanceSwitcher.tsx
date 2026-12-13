import React from 'react'
import { useTranslation } from 'react-i18next'
import { Sun, Moon, Monitor as MonitorIcon, Globe } from 'lucide-react'
import { useTheme } from '../contexts/ThemeContext'

export function AppearanceSwitcher() {
  const { t, i18n } = useTranslation()
  const { theme, setTheme } = useTheme()
  const themes: { id: 'light' | 'dark' | 'system'; icon: React.ElementType; label: string }[] = [
    { id: 'light', icon: Sun, label: t('theme.light') },
    { id: 'dark', icon: Moon, label: t('theme.dark') },
    { id: 'system', icon: MonitorIcon, label: t('theme.system') },
  ]
  return (
    <div className="flex items-center gap-2">
      <button
        onClick={() => {
          const next = i18n.language === 'zh' ? 'en' : 'zh'
          i18n.changeLanguage(next)
          localStorage.setItem('language', next)
        }}
        className="inline-flex items-center gap-1 rounded-lg border px-2 py-1.5 text-xs"
        style={{ borderColor: 'var(--border)', color: 'var(--text-sub)' }}
        title={t('lang')}
      >
        <Globe className="h-3.5 w-3.5" />
        {i18n.language === 'zh' ? '中文' : 'EN'}
      </button>
      <div className="flex items-center rounded-lg border p-0.5" style={{ borderColor: 'var(--border)' }}>
        {themes.map((th) => (
          <button
            key={th.id}
            onClick={() => setTheme(th.id)}
            title={th.label}
            className="rounded p-1.5 transition"
            style={{
              background: theme === th.id ? 'var(--border)' : 'transparent',
              color: theme === th.id ? 'var(--text)' : 'var(--text-dim)',
            }}
          >
            <th.icon className="h-4 w-4" />
          </button>
        ))}
      </div>
    </div>
  )
}
