import React from 'react'
import { X } from 'lucide-react'

// Drawer 右侧滑出面板：详情/子级信息放抽屉，不占主屏（解耦信息，避免堆满）。
// open 控制显隐；title/subtitle 头部；children 内容；width 可调（默认 26rem）。
export function Drawer({ open, title, subtitle, onClose, children, width = 'w-[26rem]' }: {
  open: boolean
  title: string
  subtitle?: string
  onClose: () => void
  children: React.ReactNode
  width?: string
}) {
  if (!open) return null
  return (
    <div className="fixed inset-0 z-50 flex justify-end">
      <div className="absolute inset-0 bg-black/50 backdrop-blur-sm" onClick={onClose} />
      <div
        className={`relative flex h-full ${width} max-w-full flex-col overflow-hidden border-l shadow-2xl`}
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
      </div>
    </div>
  )
}
