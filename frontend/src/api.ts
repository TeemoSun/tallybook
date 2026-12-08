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
    if (cursor !== undefined && cursor > 0) q.set('cursor', String(cursor))
    return request<{ items: Transaction[]; next_cursor: number }>(`/api/transactions?${q}`).then((d) => ({
      // 后端空集合返回 null，防御性归一避免迭代崩溃
      items: d.items ?? [],
      next_cursor: d.next_cursor ?? 0,
    }))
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
    return request<MonthStats>(`/api/stats?month=${month}`).then((s) => ({
      ...s,
      income_breakdown: s.income_breakdown ?? [],
      expense_breakdown: s.expense_breakdown ?? [],
    }))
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
  wechatBindStart(): Promise<Blob> {
    return fetch('/api/wechat/bind/start', { method: 'POST' }).then(async (r) => {
      if (!r.ok) {
        const t = await r.text()
        throw new Error(t || `HTTP ${r.status}`)
      }
      return r.blob()
    })
  },
  wechatBindStatus(): Promise<{ phase: string; reason?: string; connected: boolean; need_rescan: boolean; last_error?: string }> {
    return request('/api/wechat/bind/status')
  },
  wechatBindVerify(code: string): Promise<void> {
    return request('/api/wechat/bind/verify', { method: 'POST', body: JSON.stringify({ code }) })
  },
  wechatUnbind(): Promise<void> {
    return request('/api/wechat/unbind', { method: 'POST' })
  },
  drafts(): Promise<{ items: { id: number; draft_no: number; text?: string; clarify?: string; kind?: string; raw_text?: string }[] }> {
    return request('/api/drafts')
  },
  resolveDraft(id: number, input: { direction: string; amount_cents: number; note?: string }): Promise<Transaction> {
    return request(`/api/drafts/${id}/resolve`, { method: 'POST', body: JSON.stringify(input) })
  },
  cancelDraft(id: number): Promise<void> {
    return request(`/api/drafts/${id}/cancel`, { method: 'POST' })
  },
  failedEvents(): Promise<{ items: { id: number; text: string; reason: string; retries: number; received_at: string }[] }> {
    return request('/api/failed-events')
  },
  retryEvent(id: number): Promise<void> {
    return request(`/api/failed-events/${id}/retry`, { method: 'POST' })
  },
  overview(): Promise<{
    wechat: { connected: boolean; need_rescan: boolean; last_error: string }
    last_event_at?: string | null
    pending_events: number
    pending_drafts: number
    pending_replies: number
  }> {
    return request('/api/overview')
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
