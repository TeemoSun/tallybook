import type { Category, Direction, MonthStats, SettingsItem, Transaction, TxnInput } from './types'

class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const resp = await fetch(path, {
    headers: init?.body != null ? { 'Content-Type': 'application/json' } : undefined,
    ...init,
  })
  const text = await resp.text()
  let body: any = null
  try {
    body = text ? JSON.parse(text) : null
  } catch {
    /* 非 JSON 响应 */
  }
  if (!resp.ok) {
    const msg = body?.error ?? `请求失败（${resp.status}）`
    throw new ApiError(resp.status, msg)
  }
  return body as T
}

export const api = {
  listTx(month: string, cursor?: number): Promise<{ items: Transaction[]; next_cursor: number }> {
    const q = new URLSearchParams({ month })
    if (cursor) q.set('cursor', String(cursor))
    return request(`/api/transactions?${q}`)
  },
  createTx(input: TxnInput): Promise<Transaction> {
    return request('/api/transactions', { method: 'POST', body: JSON.stringify(input) })
  },
  updateTx(id: number, input: TxnInput): Promise<Transaction> {
    return request(`/api/transactions/${id}`, { method: 'PUT', body: JSON.stringify(input) })
  },
  voidTx(id: number): Promise<void> {
    return request(`/api/transactions/${id}/void`, { method: 'POST' })
  },
  stats(month: string): Promise<MonthStats> {
    return request(`/api/stats?month=${month}`)
  },
  exportCsvUrl(month: string): string {
    return `/api/export.csv?month=${month}`
  },
  categories(direction?: Direction): Promise<{ items: Category[] }> {
    const q = direction ? `?direction=${direction}` : ''
    return request(`/api/categories${q}`)
  },
  createCategory(direction: Direction, name: string): Promise<Category> {
    return request('/api/categories', { method: 'POST', body: JSON.stringify({ direction, name }) })
  },
  updateCategory(id: number, patch: { name?: string; enabled?: boolean }): Promise<void> {
    return request(`/api/categories/${id}`, { method: 'PUT', body: JSON.stringify(patch) })
  },
  deleteCategory(id: number): Promise<void> {
    return request(`/api/categories/${id}`, { method: 'DELETE' })
  },
  settings(): Promise<{ items: SettingsItem[] }> {
    return request('/api/settings')
  },
  updateSettings(patch: Record<string, string>): Promise<{ items: SettingsItem[] }> {
    return request('/api/settings', { method: 'PUT', body: JSON.stringify(patch) })
  },
  parseTry(text: string): Promise<Record<string, unknown>> {
    return request('/api/parse-try', { method: 'POST', body: JSON.stringify({ text }) })
  },
  testLLM(): Promise<{ ok: boolean; latency_ms?: number; intent?: string; items?: number; error?: string }> {
    return request('/api/settings/test-llm', { method: 'POST' })
  },
}

export function centsToYuan(cents: number): string {
  const sign = cents < 0 ? '-' : ''
  const v = Math.abs(cents)
  return `${sign}${Math.floor(v / 100)}.${String(v % 100).padStart(2, '0')}`
}

export function yuanToCents(yuan: string): number {
  const v = Number.parseFloat(yuan)
  if (!Number.isFinite(v)) return NaN
  return Math.round(v * 100)
}

export function todayStr(): string {
  const d = new Date()
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
}
