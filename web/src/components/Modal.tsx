import React from 'react'
import { X } from 'lucide-react'

export function Modal({ open, title, subtitle, onClose, children, footer, width = 'max-w-lg' }: {
  open: boolean
  title: string
  subtitle?: string
  onClose: () => void
  children: React.ReactNode
  footer?: React.ReactNode
  width?: string
}) {
  if (!open) return null
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
      <div className="absolute inset-0 bg-black/60 backdrop-blur-sm" onClick={onClose} />
      <div
        className={`relative flex max-h-[88vh] w-full ${width} flex-col overflow-hidden rounded-2xl border shadow-2xl`}
        style={{ background: 'var(--panel)', borderColor: 'var(--border)' }}
      >
        <div className="flex shrink-0 items-center gap-2 border-b px-5 py-3.5" style={{ borderColor: 'var(--border)' }}>
          <span className="text-sm font-semibold" style={{ color: 'var(--text)' }}>{title}</span>
          {subtitle && <span className="truncate font-mono text-xs" style={{ color: 'var(--text-sub)' }}>{subtitle}</span>}
          <button
            onClick={onClose}
            className="ml-auto rounded p-1 transition hover:opacity-70"
            style={{ color: 'var(--text-dim)' }}
          >
            <X className="h-4 w-4" />
          </button>
        </div>
        <div className="min-h-0 flex-1 overflow-y-scroll px-5 py-4">{children}</div>
        {footer && <div className="shrink-0 border-t px-5 py-3" style={{ borderColor: 'var(--border)' }}>{footer}</div>}
      </div>
    </div>
  )
}
