/**
 * 带鉴权的 fetch 封装：
 *   - 自动附加 Authorization: Bearer <token>（token 存 localStorage）
 *   - 401 统一处理：派发 mysearch:auth-required 事件，由 App 层弹出令牌输入框
 *   - token 变更后无需刷新页面（每次请求实时读取）
 */

const TOKEN_KEY = 'mysearch_token'

/** 读取已保存的令牌 */
export function getToken(): string {
  try {
    return localStorage.getItem(TOKEN_KEY) || ''
  } catch {
    return ''
  }
}

/** 保存令牌（空串 = 清除） */
export function setToken(t: string): void {
  try {
    if (t) localStorage.setItem(TOKEN_KEY, t)
    else localStorage.removeItem(TOKEN_KEY)
  } catch {
    /* localStorage 不可用（隐私模式）→ 静默降级 */
  }
}

/** 令牌事件：需要输入令牌 / 令牌已更新 */
export const AUTH_REQUIRED_EVENT = 'mysearch:auth-required'
export const AUTH_CHANGED_EVENT = 'mysearch:auth-changed'

/** 触发"需要令牌"事件（App 监听后弹输入框） */
export function notifyAuthRequired(): void {
  window.dispatchEvent(new CustomEvent(AUTH_REQUIRED_EVENT))
}

/** 触发"令牌已变更"事件 */
export function notifyAuthChanged(): void {
  window.dispatchEvent(new CustomEvent(AUTH_CHANGED_EVENT))
}

/**
 * 统一请求：自动带令牌、401 抛带 status 的错误。
 * 用法：await request('/api/status')
 */
export async function request(path: string, init: RequestInit = {}): Promise<Response> {
  const token = getToken()
  const headers = new Headers(init.headers || {})
  if (token) headers.set('Authorization', `Bearer ${token}`)
  const r = await fetch(path, { ...init, headers })
  if (r.status === 401) {
    notifyAuthRequired()
    const err = new Error('需要访问令牌（401）') as Error & { status?: number }
    err.status = 401
    throw err
  }
  return r
}

/** 请求并解析 JSON（非 2xx 抛错） */
export async function requestJSON<T = any>(path: string, init: RequestInit = {}): Promise<T> {
  const r = await request(path, init)
  if (!r.ok) {
    let msg = `HTTP ${r.status}`
    try {
      const j = await r.json()
      if (j?.error) msg = j.error
    } catch {
      /* 非 JSON 响应 */
    }
    const err = new Error(msg) as Error & { status?: number }
    err.status = r.status
    throw err
  }
  return r.json() as Promise<T>
}

/** 请求 JSON（不抛错，失败返回 null）——用于可降级的探测类调用 */
export async function requestJSONSafe<T = any>(path: string, init: RequestInit = {}): Promise<T | null> {
  try {
    return await requestJSON<T>(path, init)
  } catch {
    return null
  }
}
