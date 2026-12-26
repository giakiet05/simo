/** A request the server refused. The interface translates code, never message. */
export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly details: { field: string; code: string }[]

  constructor(status: number, code: string, details: { field: string; code: string }[] = []) {
    super(code)
    this.status = status
    this.code = code
    this.details = details
  }
}

/** A request that never got an answer from the server. */
export class OfflineError extends Error {}

/** A successful answer. */
export interface Reply<T> {
  data: T
  undoId?: string
  nextCursor?: string
}

const base = '/api/v1'

type Listener = () => void

/** Knows whether the last request reached the server and when data was last loaded. */
export const connection = {
  offline: false,
  loadedAt: Date.now(),
  listeners: new Set<Listener>(),
  onExpired: (() => {}) as Listener,
  report(offline: boolean) {
    if (!offline) connection.loadedAt = Date.now()
    if (connection.offline === offline) return
    connection.offline = offline
    for (const listener of connection.listeners) listener()
  },
}

/** Sends a request and returns the raw response, or throws ApiError or OfflineError. */
export async function send(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<Response> {
  let response: Response
  try {
    response = await fetch(base + path, {
      method,
      signal,
      credentials: 'same-origin',
      headers: body === undefined ? {} : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch (error) {
    if (signal?.aborted) throw error
    connection.report(true)
    throw new OfflineError()
  }
  if (response.ok) {
    connection.report(false)
    return response
  }
  let failure: { error?: { code?: string; details?: { field: string; code: string }[] } } = {}
  try {
    failure = await response.json()
  } catch {
    // Only a proxy in front of a stopped server answers without JSON.
    connection.report(true)
    throw new OfflineError()
  }
  connection.report(false)
  if (response.status === 401) connection.onExpired()
  throw new ApiError(response.status, failure.error?.code ?? 'INTERNAL', failure.error?.details)
}

async function request<T>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<Reply<T>> {
  const response = await send(method, path, body, signal)
  const { data, meta } = (await response.json()) as { data: T; meta?: { undo_id?: string; next_cursor?: string | null } }
  return { data, undoId: meta?.undo_id, nextCursor: meta?.next_cursor ?? undefined }
}

export const api = {
  get: <T>(path: string, signal?: AbortSignal) => request<T>('GET', path, undefined, signal),
  post: <T>(path: string, body: unknown = {}) => request<T>('POST', path, body),
  patch: <T>(path: string, body: unknown) => request<T>('PATCH', path, body),
  put: <T>(path: string, body: unknown) => request<T>('PUT', path, body),
  delete: <T>(path: string) => request<T>('DELETE', path),
}

/** Builds a query string, skipping empty values and repeating lists. */
export function query(values: Record<string, string | string[] | undefined>): string {
  const params = new URLSearchParams()
  for (const [name, value] of Object.entries(values)) {
    for (const item of Array.isArray(value) ? value : [value]) if (item) params.append(name, item)
  }
  const text = params.toString()
  return text && `?${text}`
}
