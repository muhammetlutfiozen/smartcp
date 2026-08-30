/** Typed fetch wrapper around the Smart CP API. */

export interface Envelope<T> {
  data: T
  meta?: PageMeta
  message?: string
}

export interface PageMeta {
  page: number
  per_page: number
  total: number
  total_pages: number
}

export interface ApiErrorBody {
  error: {
    code: string
    message: string
    fields?: Record<string, string>
    trace_id?: string
  }
}

/** ApiError carries the server's machine code and per-field messages. */
export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly fields: Record<string, string>
  readonly traceId?: string

  constructor(status: number, body: ApiErrorBody | null, fallback: string) {
    super(body?.error?.message ?? fallback)
    this.name = 'ApiError'
    this.status = status
    this.code = body?.error?.code ?? 'unknown'
    this.fields = body?.error?.fields ?? {}
    this.traceId = body?.error?.trace_id
  }
}

const TOKEN_KEY = 'scp-access-token'
const REFRESH_KEY = 'scp-refresh-token'

export const tokens = {
  get access(): string | null {
    try {
      return localStorage.getItem(TOKEN_KEY)
    } catch {
      return null
    }
  },
  get refresh(): string | null {
    try {
      return localStorage.getItem(REFRESH_KEY)
    } catch {
      return null
    }
  },
  set(access: string, refresh?: string) {
    try {
      localStorage.setItem(TOKEN_KEY, access)
      if (refresh) localStorage.setItem(REFRESH_KEY, refresh)
    } catch {
      /* private browsing: the session simply does not persist */
    }
  },
  clear() {
    try {
      localStorage.removeItem(TOKEN_KEY)
      localStorage.removeItem(REFRESH_KEY)
    } catch {
      /* ignore */
    }
  },
}

const BASE = '/api/v1'

/** refreshPromise de-duplicates concurrent refreshes so a burst of expired
 *  requests results in exactly one token exchange. */
let refreshPromise: Promise<boolean> | null = null

async function refreshSession(): Promise<boolean> {
  const refresh = tokens.refresh
  if (!refresh) return false

  if (!refreshPromise) {
    refreshPromise = fetch(`${BASE}/auth/refresh`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ refresh_token: refresh }),
    })
      .then(async (res) => {
        if (!res.ok) return false
        const body = (await res.json()) as Envelope<{
          access_token: string
          refresh_token: string
        }>
        tokens.set(body.data.access_token, body.data.refresh_token)
        return true
      })
      .catch(() => false)
      .finally(() => {
        refreshPromise = null
      })
  }
  return refreshPromise
}

export interface RequestOptions {
  method?: string
  body?: unknown
  query?: Record<string, string | number | boolean | undefined | null>
  signal?: AbortSignal
  /** Set for the login endpoints, which must not attempt a token refresh. */
  anonymous?: boolean
}

function buildURL(path: string, query?: RequestOptions['query']): string {
  const url = new URL(BASE + path, window.location.origin)
  if (query) {
    for (const [key, value] of Object.entries(query)) {
      if (value === undefined || value === null || value === '') continue
      url.searchParams.set(key, String(value))
    }
  }
  return url.pathname + url.search
}

async function send<T>(path: string, options: RequestOptions, retry = true): Promise<Envelope<T>> {
  const headers: Record<string, string> = { Accept: 'application/json' }
  if (options.body !== undefined) headers['Content-Type'] = 'application/json'

  const access = tokens.access
  if (access && !options.anonymous) headers.Authorization = `Bearer ${access}`

  const response = await fetch(buildURL(path, options.query), {
    method: options.method ?? 'GET',
    headers,
    body: options.body === undefined ? undefined : JSON.stringify(options.body),
    signal: options.signal,
  })

  if (response.status === 204) return { data: undefined as T }

  // An expired access token is refreshed once, transparently.
  if (response.status === 401 && retry && !options.anonymous && tokens.refresh) {
    if (await refreshSession()) return send<T>(path, options, false)
    tokens.clear()
  }

  const text = await response.text()
  const parsed = text ? JSON.parse(text) : null

  if (!response.ok) {
    throw new ApiError(response.status, parsed as ApiErrorBody, response.statusText)
  }
  return parsed as Envelope<T>
}

export const api = {
  get: <T>(path: string, query?: RequestOptions['query'], signal?: AbortSignal) =>
    send<T>(path, { query, signal }),
  post: <T>(path: string, body?: unknown, options: RequestOptions = {}) =>
    send<T>(path, { ...options, method: 'POST', body }),
  put: <T>(path: string, body?: unknown) => send<T>(path, { method: 'PUT', body }),
  patch: <T>(path: string, body?: unknown) => send<T>(path, { method: 'PATCH', body }),
  delete: <T>(path: string) => send<T>(path, { method: 'DELETE' }),
}

/** download fetches an authenticated binary response (PDF, CSV) and hands it
 *  to the browser as a file. The fetch cannot be a plain link because the API
 *  authenticates with a bearer token rather than a cookie. */
export async function download(path: string, query?: RequestOptions['query']): Promise<void> {
  const headers: Record<string, string> = {}
  const access = tokens.access
  if (access) headers.Authorization = `Bearer ${access}`

  let response = await fetch(buildURL(path, query), { headers })
  if (response.status === 401 && (await refreshSession())) {
    const retryToken = tokens.access
    if (retryToken) headers.Authorization = `Bearer ${retryToken}`
    response = await fetch(buildURL(path, query), { headers })
  }
  if (!response.ok) {
    const text = await response.text()
    throw new ApiError(response.status, text ? JSON.parse(text) : null, response.statusText)
  }

  // The server names the file in Content-Disposition; fall back to the path.
  const disposition = response.headers.get('Content-Disposition') ?? ''
  const match = /filename\*?=(?:UTF-8'')?"?([^";]+)"?/i.exec(disposition)
  const name = match ? decodeURIComponent(match[1]) : path.split('/').pop() || 'indirme'

  const blob = await response.blob()
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = name
  document.body.append(link)
  link.click()
  link.remove()
  // Revoking immediately can cancel the download in Safari.
  setTimeout(() => URL.revokeObjectURL(url), 10_000)
}

/** unwrap returns just the payload, for the common case. */
export async function fetchData<T>(
  path: string,
  query?: RequestOptions['query'],
  signal?: AbortSignal,
): Promise<T> {
  const envelope = await api.get<T>(path, query, signal)
  return envelope.data
}
