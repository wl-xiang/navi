export class ApiError extends Error { status: number; code: string; constructor(status: number, code: string, message: string) { super(message); this.status = status; this.code = code } }
export async function request<T>(path: string, init: RequestInit = {}, emitUnauthorized = true): Promise<T> {
  const headers = new Headers(init.headers)
  if (init.body && !(init.body instanceof FormData) && !headers.has('Content-Type')) headers.set('Content-Type', 'application/json')
  const response = await fetch(path, { ...init, headers, credentials: 'same-origin' })
  if (!response.ok) {
    let code = 'request_failed', message = `请求失败（${response.status}）`
    try { const body = await response.json(); code = body.error?.code || code; message = body.error?.message || message } catch { /* non-json response */ }
    // 登录接口返回的 401 是「密码错误」而不是会话失效，不能触发全局登出事件把页面跳回登录页刷新掉错误信息。
    if (response.status === 401 && emitUnauthorized && path !== '/api/auth/login') window.dispatchEvent(new CustomEvent('navi:unauthorized'))
    throw new ApiError(response.status, code, message)
  }
  const type = response.headers.get('Content-Type') || ''
  return (type.includes('json') ? response.json() : response.blob()) as Promise<T>
}
export const api = {
  me: () => request<import('../types').User | null>('/api/auth/me', {}, false).catch(error => { if (error instanceof ApiError && error.status === 401) return null; throw error }),
  get: <T>(path: string) => request<T>(path),
  post: <T>(path: string, body?: unknown) => request<T>(path, { method: 'POST', body: body === undefined ? undefined : JSON.stringify(body) }),
  put: <T>(path: string, body?: unknown) => request<T>(path, { method: 'PUT', body: JSON.stringify(body ?? {}) }),
  patch: <T>(path: string, body: unknown) => request<T>(path, { method: 'PATCH', body: JSON.stringify(body) }),
  delete: <T>(path: string, body?: unknown) => request<T>(path, { method: 'DELETE', body: body === undefined ? undefined : JSON.stringify(body) }),
  upload: <T>(path: string, file: File, fields: Record<string, string> = {}, method = 'POST') => { const data = new FormData(); data.append('file', file); Object.entries(fields).forEach(([key, value]) => data.append(key, value)); return request<T>(path, { method, body: data }) },
}
