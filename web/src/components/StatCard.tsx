import React from 'react'
import { Card } from './Card'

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
          <div className="text-xs font-medium uppercase tracking-wider" style={{ color: 'var(--text-sub)' }}>
            {label}
          </div>
          <div className="mt-2 text-3xl font-semibold tracking-tight" style={{ color: 'var(--text)' }}>
            {value}
          </div>
          {sub && <div className="mt-1 text-xs" style={{ color: 'var(--text-dim)' }}>{sub}</div>}
        </div>
        <div className="rounded-xl p-2.5" style={{ background: color + '1a', color }}>
          <Icon className="h-5 w-5" />
        </div>
      </div>
    </Card>
  )
}
