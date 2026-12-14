/**
 * 路由常量：URL pathname <-> Tab 状态的唯一来源。
 * 侧边栏点击写 URL、App 读 URL 都用这一份。
 */

import type { Tab } from './types'

export const TAB_PATHS: Record<Tab, string> = {
  search: '/search',
  overview: '/overview',
  knowledge: '/knowledge',
  config: '/config',
  'proxy-pool': '/proxy-pool',
  logs: '/logs',
  settings: '/settings',
  lib: '/lib',
}

export const PATH_TO_TAB: Record<string, Tab> = (() => {
  const m: Record<string, Tab> = { '/': 'search' }
  for (const k of Object.keys(TAB_PATHS) as Tab[]) m[TAB_PATHS[k]] = k
  return m
})()

export function tabFromPath(path: string): Tab {
  const clean = path.length > 1 ? path.replace(/\/+$/, '') : path
  return PATH_TO_TAB[clean] || 'search'
}
