export type Entry = {
  path: string
  name: string
  kind: 'file' | 'dir' | 'symlink' | 'other'
  size: number
  files: number
  modified: number
  denied: boolean
  cloud: boolean
  /** Why this cannot be deleted, or an empty string if it can. */
  protected: string
}

export type Info = {
  home: string
  startPath: string
  autoScan: boolean
  places: { name: string; path: string }[]
}

export type ScanStatus = {
  state: 'idle' | 'scanning' | 'ready' | 'failed'
  root: string
  files: number
  bytes: number
  denied: number
  elapsedMs: number
  error: string
}

export type View = 'folder' | 'files'
export type SortKey = 'size' | 'files' | 'modified' | 'name'
export type Order = 'asc' | 'desc'

export type Query = {
  path: string
  view: View
  sort: SortKey
  order: Order
  q: string
  limit: number
}

export type Listing = { parent: Entry; entries: Entry[]; total: number }

export type DeleteMode = 'trash' | 'permanent'
export type DeleteResult = { path: string; size: number; error: string }

const TOKEN_KEY = 'maclean-token'

/** Moves the token from the address bar to this tab's storage. */
function loadToken(): string {
  const fromUrl = new URLSearchParams(location.hash.slice(1)).get('token')
  if (fromUrl) {
    sessionStorage.setItem(TOKEN_KEY, fromUrl)
    history.replaceState(null, '', location.pathname)
  }
  return sessionStorage.getItem(TOKEN_KEY) ?? ''
}

const token = loadToken()

async function request<T>(method: string, url: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  let res: Response
  try {
    res = await fetch(url, {
      method,
      signal,
      headers: { 'X-Maclean-Token': token, 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch (err) {
    if (signal?.aborted) throw err
    throw new Error('Maclean is not running. Start it again from your terminal.', { cause: err })
  }
  const data = await res.json().catch(() => null)
  if (!res.ok) throw new Error(sentence(data?.error ?? `Request failed (${res.status})`))
  return data as T
}

function sentence(text: string): string {
  return text.charAt(0).toUpperCase() + text.slice(1)
}

export function messageOf(err: unknown): string {
  return err instanceof Error ? err.message : String(err)
}

export const api = {
  info: () => request<Info>('GET', '/api/info'),
  scanStatus: () => request<ScanStatus>('GET', '/api/scan'),
  startScan: (path: string) => request<ScanStatus>('POST', '/api/scan', { path }),
  cancelScan: () => request<ScanStatus>('DELETE', '/api/scan'),
  entries: (query: Query, signal: AbortSignal) =>
    request<Listing>(
      'GET',
      `/api/entries?${new URLSearchParams({ ...query, limit: String(query.limit) })}`,
      undefined,
      signal,
    ),
  remove: (mode: DeleteMode, paths: string[]) =>
    request<{ results: DeleteResult[]; scan: ScanStatus }>('POST', '/api/delete', { mode, paths }),
}
