import React from 'react'
import { ChevronDown } from 'lucide-react'

export function Section({ title, icon, count, open, onToggle, right, children }: {
  title: string
  icon: React.ReactNode
  count?: number | string
  open: boolean
  onToggle: () => void
  right?: React.ReactNode
  children: React.ReactNode
}) {
  return (
    <div className="rounded-xl border overflow-hidden" style={{ borderColor: 'var(--border)', background: 'var(--panel)' }}>
      <div className="flex items-center gap-2 px-3 py-2.5">
        <button onClick={onToggle} className="flex flex-1 min-w-0 items-center gap-2 text-left">
          <ChevronDown className={`h-4 w-4 shrink-0 transition-transform ${open ? '' : '-rotate-90'}`} style={{ color: 'var(--text-dim)' }} />
          {icon}
          <span className="truncate text-sm font-semibold" style={{ color: 'var(--text)' }}>{title}</span>
          {count !== undefined && <span className="shrink-0 text-xs font-mono" style={{ color: 'var(--text-dim)' }}>{count}</span>}
        </button>
        {right}
      </div>
      {open && <div style={{ borderColor: 'var(--border)' }} className="border-t">{children}</div>}
    </div>
  )
}
