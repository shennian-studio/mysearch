import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { getToken, setToken, notifyAuthChanged, AUTH_REQUIRED_EVENT } from '../auth'

/**
 * 令牌输入弹窗：后端返回 401 时弹出，输入令牌后无需刷新即可继续。
 * 服务未配置令牌时不会出现（后端不会返回 401）。
 */
export function TokenPrompt() {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [value, setValue] = useState('')
  const [error, setError] = useState('')

  useEffect(() => {
    const onNeed = () => {
      setValue(getToken())
      setError('')
      setOpen(true)
    }
    window.addEventListener(AUTH_REQUIRED_EVENT, onNeed)
    return () => window.removeEventListener(AUTH_REQUIRED_EVENT, onNeed)
  }, [])

  const submit = useCallback(() => {
    const v = value.trim()
    if (!v) {
      setError(t('auth.tokenRequired'))
      return
    }
    setToken(v)
    notifyAuthChanged()
    setOpen(false)
    setError('')
    // 刷新当前页数据（重新拉取配置与状态）
    window.location.reload()
  }, [value, t])

  if (!open) return null

  return (
    <div
      className="fixed inset-0 z-[100] flex items-center justify-center p-4"
      style={{ background: 'rgba(0,0,0,0.55)' }}
      onClick={(e) => {
        if (e.target === e.currentTarget) setOpen(false)
      }}
    >
      <div
        className="w-full max-w-md rounded-2xl border p-6 shadow-2xl"
        style={{ background: 'var(--panel)', borderColor: 'var(--border)' }}
      >
        <h2 className="text-lg font-semibold" style={{ color: 'var(--text)' }}>
          {t('auth.title')}
        </h2>
        <p className="mt-2 text-sm" style={{ color: 'var(--text-sub)' }}>
          {t('auth.hint')}
        </p>
        <input
          type="password"
          autoFocus
          value={value}
          onChange={(e) => setValue(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') submit()
          }}
          placeholder={t('auth.placeholder')}
          className="mt-4 w-full rounded-lg border px-3 py-2 text-sm outline-none focus:border-emerald-500/60"
          style={{ background: 'var(--panel-2)', borderColor: 'var(--border)', color: 'var(--text)' }}
        />
        {error && (
          <p className="mt-2 text-xs" style={{ color: '#ef4444' }}>
            {error}
          </p>
        )}
        <div className="mt-5 flex justify-end gap-2">
          <button
            onClick={() => setOpen(false)}
            className="rounded-lg border px-3 py-1.5 text-sm transition hover:opacity-80"
            style={{ borderColor: 'var(--border)', color: 'var(--text-sub)' }}
          >
            {t('auth.cancel')}
          </button>
          <button
            onClick={submit}
            className="rounded-lg px-3 py-1.5 text-sm font-medium transition hover:opacity-90"
            style={{ background: 'var(--accent)', color: '#fff' }}
          >
            {t('auth.submit')}
          </button>
        </div>
      </div>
    </div>
  )
}
