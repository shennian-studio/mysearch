import { describe, it, expect } from 'vitest'
import { TAB_PATHS, PATH_TO_TAB, tabFromPath } from './routes'

describe('routes', () => {
  it('TAB_PATHS 与 PATH_TO_TAB 互逆（每个 tab 的 path 都能映射回来）', () => {
    for (const tab of Object.keys(TAB_PATHS) as (keyof typeof TAB_PATHS)[]) {
      expect(PATH_TO_TAB[TAB_PATHS[tab]]).toBe(tab)
    }
  })

  it('tabFromPath 解析已知路径', () => {
    expect(tabFromPath('/search')).toBe('search')
    expect(tabFromPath('/overview')).toBe('overview')
    expect(tabFromPath('/knowledge')).toBe('knowledge')
    expect(tabFromPath('/lib')).toBe('lib')
    expect(tabFromPath('/proxy-pool')).toBe('proxy-pool')
    expect(tabFromPath('/')).toBe('search')
  })

  it('tabFromPath 处理尾部斜杠与未知路径（回退 search）', () => {
    expect(tabFromPath('/overview/')).toBe('overview')
    expect(tabFromPath('/unknown')).toBe('search')
  })
})
