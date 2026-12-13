import React from 'react'

export function Card({ children, className = '', style }: { children: React.ReactNode; className?: string; style?: React.CSSProperties }) {
  return (
    <div className={`rounded-2xl border shadow-lg ${className}`}
      style={{ background: 'var(--panel)', borderColor: 'var(--border)', ...style }}>
      {children}
    </div>
  )
}

export function StatCard({ icon: Icon, label, value, sub, color = '#10b981' }: {
  icon: React.ElementType
  label: string
  value: string | number
  sub?: string
  color?: string
}) {
  return (
    <Card className="p-5">
      <div className="flex items-start justify-between">
        <div>
          <div className="text-xs font-medium uppercase tracking-wider" style={{ color: 'var(--text-sub)' }}>{label}</div>
          <div className="mt-2 text-3xl font-semibold tracking-tight" style={{ color: 'var(--text)' }}>{value}</div>
          {sub && <div className="mt-1 text-xs" style={{ color: 'var(--text-dim)' }}>{sub}</div>}
        </div>
        <div className="rounded-xl p-2.5" style={{ background: color + '1a', color }}><Icon className="h-5 w-5" /></div>
      </div>
    </Card>
  )
}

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

import { X } from 'lucide-react'
