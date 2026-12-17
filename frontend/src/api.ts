// Tiny API client: same-origin, cookie session, CSRF header on writes.
let csrf = ''
export const setCsrf = (t: string) => { csrf = t }

export class ApiError extends Error {
  status: number
  body: any
  constructor(status: number, message: string, body: any) { super(message); this.status = status; this.body = body }
}

async function req<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {}
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  if (method !== 'GET') headers['X-CSRF-Token'] = csrf
  const r = await fetch('/api/v1' + path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body), credentials: 'same-origin' })
  const text = await r.text()
  let data: any = null
  try { data = text ? JSON.parse(text) : null } catch { data = text }
  if (!r.ok) {
    if (r.status === 401 && !path.startsWith('/auth/')) window.dispatchEvent(new Event('sov:logout'))
    throw new ApiError(r.status, (data && data.error) || r.statusText, data)
  }
  return data as T
}

export const api = {
  get: <T,>(p: string) => req<T>('GET', p),
  post: <T,>(p: string, b?: unknown) => req<T>('POST', p, b ?? {}),
  put: <T,>(p: string, b?: unknown) => req<T>('PUT', p, b ?? {}),
  del: <T,>(p: string) => req<T>('DELETE', p),
}

export function qs(o: Record<string, string | number | undefined | null | string[]>) {
  const p = new URLSearchParams()
  for (const [k, v] of Object.entries(o)) {
    if (v === undefined || v === null || v === '' || (Array.isArray(v) && v.length === 0)) continue
    p.set(k, Array.isArray(v) ? v.join(',') : String(v))
  }
  const s = p.toString()
  return s ? '?' + s : ''
}

// ---------- formatting helpers
export const fmtBytes = (b: number) => {
  if (b < 1024) return b + ' B'
  const u = ['KB', 'MB', 'GB', 'TB']
  let i = -1
  do { b /= 1024; i++ } while (b >= 1024 && i < u.length - 1)
  return b.toFixed(b < 10 ? 1 : 0) + ' ' + u[i]
}
export const fmtNum = (n: number) => n.toLocaleString('en-IN')
export const fmtDate = (s?: string) => s ? new Date(s).toLocaleString(undefined, { day: '2-digit', month: 'short', hour: '2-digit', minute: '2-digit' }) : '—'
export const fmtDay = (s: string) => new Date(s + (s.length === 10 ? 'T00:00:00' : '')).toLocaleDateString(undefined, { day: '2-digit', month: 'short' })
export const ago = (s?: string) => {
  if (!s) return '—'
  const d = (Date.now() - new Date(s).getTime()) / 1000
  if (d < 60) return 'just now'
  if (d < 3600) return Math.floor(d / 60) + ' min ago'
  if (d < 86400) return Math.floor(d / 3600) + ' h ago'
  return Math.floor(d / 86400) + ' d ago'
}
export const pct = (v: number) => (Math.round(v * 10) / 10).toFixed(1)
