import { describe, it, expect } from 'vitest'
import zh from './i18n/zh.json'
import en from './i18n/en.json'

function flatten(o: Record<string, unknown>, prefix = ''): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  for (const [k, v] of Object.entries(o)) {
    const key = prefix ? `${prefix}.${k}` : k
    if (typeof v === 'object' && v !== null) Object.assign(out, flatten(v as Record<string, unknown>, key))
    else out[key] = v
  }
  return out
}

describe('i18n', () => {
  it('zh 与 en 的 key 集合完全一致（无缺译/多余）', () => {
    const zhKeys = Object.keys(flatten(zh as Record<string, unknown>)).sort()
    const enKeys = Object.keys(flatten(en as Record<string, unknown>)).sort()
    expect(enKeys).toEqual(zhKeys)
  })

  it('无空字符串文案（关键 key 必须有值）', () => {
    const zhFlat = flatten(zh as Record<string, unknown>)
    const empty = Object.entries(zhFlat).filter(([, v]) => String(v).trim() === '')
    expect(empty).toEqual([])
  })
})
