import React, { useState } from 'react'
import { ChevronDown } from 'lucide-react'

// CollapsibleSection 可折叠分区：长设置/信息分组可折叠，展开状态存
// localStorage（key = 'sec:'+title），解耦信息，避免首屏堆满（注意力爆炸）。
export function CollapsibleSection({ title, defaultOpen = true, children }: {
  title: string
  defaultOpen?: boolean
  children: React.ReactNode
}) {
  const key = 'sec:' + title
  const [open, setOpen] = useState<boolean>(() => {
    try {
      const v = localStorage.getItem(key)
      return v === null ? defaultOpen : v === '1'
    } catch {
      return defaultOpen
    }
  })
  const toggle = () => {
    const n = !open
    setOpen(n)
    try { localStorage.setItem(key, n ? '1' : '0') } catch {}
  }
  return (
    <div className="rounded-xl border" style={{ borderColor: 'var(--border)', background: 'var(--panel)' }}>
      <button onClick={toggle} className="flex w-full items-center gap-2 px-4 py-3 text-sm font-semibold" style={{ color: 'var(--text)', textAlign: 'left' }}>
        <ChevronDown className={`h-4 w-4 shrink-0 transition ${open ? '' : '-rotate-90'}`} />
        <span className="truncate">{title}</span>
        <span className="ml-auto text-[10px] font-normal" style={{ color: 'var(--text-dim)' }}>{open ? '收起' : '展开'}</span>
      </button>
      {open && <div className="px-4 pb-4">{children}</div>}
    </div>
  )
}
