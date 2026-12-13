import React from 'react'

export function Badge({ children, tone = 'gray', style }: { children: React.ReactNode; tone?: string; style?: React.CSSProperties }) {
  const map: Record<string, { bg: string; fg: string }> = {
    gray: { bg: 'rgba(128,128,128,.12)', fg: 'var(--text-sub)' },
    green: { bg: 'rgba(16,185,129,.12)', fg: '#10b981' },
    blue: { bg: 'rgba(59,130,246,.12)', fg: '#3b82f6' },
    amber: { bg: 'rgba(245,158,11,.12)', fg: '#f59e0b' },
    red: { bg: 'rgba(239,68,68,.12)', fg: '#ef4444' },
    violet: { bg: 'rgba(139,92,246,.12)', fg: '#8b5cf6' },
  }
  const s = map[tone] || map.gray
  return (
    <span
      className="inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] font-medium"
      style={{ background: s.bg, color: s.fg, borderColor: s.bg, ...style }}
    >
      {children}
    </span>
  )
}
