// The API client: every request the UI makes goes through here.

let csrf = ''

export function setCSRF(token: string) { csrf = token }

export class APIError extends Error {
  status: number
  body: any
  constructor(status: number, message: string, body: any) { super(message); this.status = status; this.body = body }
}

export async function api<T = any>(method: string, path: string, body?: unknown): Promise<T> {
  if (__DEMO__) {
    const { demoAPI } = await import('./demo')
    return demoAPI(method, path, body) as Promise<T>
  }
  const headers: Record<string, string> = {}
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  if (method !== 'GET' && csrf) headers['X-CSRF-Token'] = csrf
  const resp = await fetch('/api/v1' + path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body), credentials: 'same-origin' })
  const text = await resp.text()
  let data: any = null
  try { data = text ? JSON.parse(text) : null } catch { data = { error: text } }
  if (!resp.ok) {
    if (resp.status === 401 && path !== '/auth/login') window.dispatchEvent(new CustomEvent('hz-signed-out'))
    throw new APIError(resp.status, data?.error || resp.statusText, data)
  }
  return data as T
}

/** errorText turns anything thrown into a sentence for the screen. */
export function errorText(e: unknown): string {
  if (e instanceof Error) return e.message
  return String(e)
}

/** list reads a list from a reply where null or a missing field means "empty". */
export function list<T>(v: T[] | null | undefined): T[] { return Array.isArray(v) ? v : [] }

export function bytes(n: number | undefined | null): string {
  if (!n || n < 0) return '0 B'
  const u = ['B', 'KB', 'MB', 'GB', 'TB', 'PB']
  let i = 0
  let v = n
  while (v >= 1000 && i < u.length - 1) { v /= 1000; i++ }
  return (v >= 100 || i === 0 ? v.toFixed(0) : v.toFixed(1)) + ' ' + u[i]
}

export function when(s: string | undefined): string {
  if (!s) return ''
  const d = new Date(s)
  return d.toLocaleString()
}

// The server's name as clients reach it: the address in the browser (the demo shows a made-up one).
export const serverHost = __DEMO__ ? 'family-nas.local' : location.hostname
export const serverHostPort = __DEMO__ ? 'family-nas.local:8421' : location.host
