import { describe, it, expect } from 'vitest'
import { DEFAULT_PREFS, DENSITY_PAD } from './types'
import zh from './i18n/zh.json'
import en from './i18n/en.json'

describe('types 常量', () => {
  it('DEFAULT_PREFS 字段完整（ProviderPrefs 每个键都有默认值）', () => {
    const expected = [
      'density', 'groupInstances', 'expandTemplates', 'expandInstances',
      'showCooldown', 'showUpstream', 'showDisabled',
    ]
    for (const k of expected) {
      expect(DEFAULT_PREFS).toHaveProperty(k)
    }
    expect(Object.keys(DEFAULT_PREFS).sort()).toEqual([...expected].sort())
  })

  it('DEFAULT_PREFS.density 是合法枚举值', () => {
    expect(Object.keys(DENSITY_PAD)).toContain(DEFAULT_PREFS.density)
  })

  it('DENSITY_PAD 覆盖全部 density 取值且值非空', () => {
    for (const [k, v] of Object.entries(DENSITY_PAD)) {
      expect(v, `density=${k} 的 padding 不应为空`).toBeTruthy()
    }
    expect(Object.keys(DENSITY_PAD).sort()).toEqual(['compact', 'normal', 'relaxed'])
  })
})

// i18n 完整性：zh/en 的叶子键必须一一对应（漏翻 = 界面显示 key 原文）
function leaves(obj: any, prefix = ''): string[] {
  const out: string[] = []
  for (const [k, v] of Object.entries(obj)) {
    const key = prefix ? `${prefix}.${k}` : k
    if (v && typeof v === 'object' && !Array.isArray(v)) out.push(...leaves(v, key))
    else out.push(key)
  }
  return out
}

describe('i18n 完整性', () => {
  const zhKeys = leaves(zh).sort()
  const enKeys = leaves(en).sort()

  it('zh 与 en 的叶子键完全一致', () => {
    const onlyZh = zhKeys.filter((k) => !enKeys.includes(k))
    const onlyEn = enKeys.filter((k) => !zhKeys.includes(k))
    expect({ onlyZh, onlyEn }).toEqual({ onlyZh: [], onlyEn: [] })
  })

  it('每个叶子键的值非空', () => {
    for (const lang of [zh, en]) {
      for (const [k, v] of Object.entries(lang)) {
        if (v && typeof v === 'object') {
          for (const [k2, v2] of Object.entries(v as any)) {
            if (typeof v2 === 'string') {
              expect(v2.trim(), `${k}.${k2} 的文案不应为空`).not.toBe('')
            }
          }
        }
      }
    }
  })

  it('关键鉴权文案存在（401 弹窗依赖）', () => {
    for (const key of ['auth.title', 'auth.hint', 'auth.placeholder', 'auth.submit', 'auth.cancel']) {
      expect(zhKeys, `zh 缺少 ${key}`).toContain(key)
      expect(enKeys, `en 缺少 ${key}`).toContain(key)
    }
  })

  it('关键限流/搜索文案存在', () => {
    for (const key of ['search.fetchContent', 'search.noUrlTitle', 'settings.tokenPlaceholder', 'settings.tokenHint']) {
      expect(zhKeys, `zh 缺少 ${key}`).toContain(key)
      expect(enKeys, `en 缺少 ${key}`).toContain(key)
    }
  })
})
