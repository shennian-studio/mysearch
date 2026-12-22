/**
 * 共享类型定义：从 main.tsx 中拆分。
 */

export type Result = {
  title: string
  url: string
  display_url: string
  snippet: string
  engine?: string
  position: number
  published_at?: string | null
  score?: number
}

export type Outcome = {
  results?: Result[]
  answer?: string
  provider?: string
  from_cache?: boolean
  from_lib?: boolean
  confidence?: number
  error?: string
  via?: string
}

export type Status = {
  templates?: number
  instances?: number
  memory_count?: number
  health?: Record<string, {
    fails: number
    success: number
    failure: number
    rate: number
    cooldown: boolean
    cooldown_left_ms: number
  }>
}

export type Overview = {
  total_requests: number
  success_count: number
  error_count: number
  success_rate: number
}

export type Block = {
  state: string
  success: number
  failure: number
  start: number
}

export type ProviderStat = {
  name: string
  status: string
  total_requests: number
  error_rate: number
  errors: number
}

export type MemInfo = {
  alloc_mb: number
  total_alloc: number
  sys_mb: number
  rss_mb: number
  hwm_mb: number
  num_gc: number
  goroutines: number
}

export type MemSample = {
  at: number
  rss_mb: number
}

export type Settings = {
  bind: string
  port: number
  token: string
  default: string
  strategy: string
  aggregateTimeoutMs: number
  cooldownMs: number
  cacheFill: boolean
  moli: {
    mode: string
    bin: string
    waitMs: number
    maxConcurrent: number
  }
  webFetch: {
    proxy: string
    proxyDomains: string[]
    defaultMode: string
  }
  memory: {
    dbPath: string
    confidenceMin: number
    maxResults: number
    scoreThreshold: number
    backupIntervalSec: number
    backupKeep: number
    dedupIntervalSec: number
  }
  search: {
    algorithm: string
    algorithmScript: string
    libFirst: boolean
    libFirstPolicy?: {
      minResults: number
      minScore: number
      maxAgeDays: number
      maxResults: number
    }
    decayTauDays: number
    decayWeight: number
    providerTimeoutMs: number
    maxResults: number
    maxResultsCap: number
    retryCount: number
    retrySleepMs: number
    minResults: number
    maxProviders: number
    blockedDomains: string[]
    cooldownStrategy: string
    cooldownMaxMs: number
    captchaCooldownMs: number
    emptyResultIsFailure: boolean
    confidence: {
      base: number
      step8: number
      step4: number
      step2: number
      step1: number
      engine3: number
      engine2: number
      answer: number
      max: number
    }
  }
}

export type ProcessInfo = {
  pid: number
  ppid: number
  name: string
  cmdline: string
  state: string
  rss_mb: number
  vms_mb: number
  peak_mb: number
  uptime_sec: number
  self: boolean
}

export type Tab =
  | 'search'
  | 'overview'
  | 'knowledge'
  | 'config'
  | 'proxy-pool'
  | 'logs'
  | 'settings'
  | 'lib'

export type ProviderPrefs = {
  density: 'compact' | 'normal' | 'relaxed'
  groupInstances: boolean
  expandTemplates: boolean
  expandInstances: boolean
  showCooldown: boolean
  showUpstream: boolean
  showDisabled: boolean
}

export const DEFAULT_PREFS: ProviderPrefs = {
  density: 'normal',
  groupInstances: true,
  expandTemplates: true,
  expandInstances: false,
  showCooldown: true,
  showUpstream: true,
  showDisabled: true,
}

export const DENSITY_PAD: Record<ProviderPrefs['density'], string> = {
  compact: 'px-3 py-2.5',
  normal: 'px-4 py-3',
  relaxed: 'px-5 py-4',
}
