import type {
  BindStatus,
  Category,
  Direction,
  FailedEvent,
  Insights,
  PeriodKind,
  RangeStats,
  Overview,
  ParseDraft,
  PendingDraft,
  SettingsItem,
  TestLlmResult,
  Transaction,
  TxnInput,
} from './types'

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

/** 列表响应的 null 归一 */
function items<T>(d: { items: T[] | null }): T[] {
  return d.items ?? []
}

export const api = {
  listTx(month: string, cursor?: number): Promise<{ items: Transaction[]; next_cursor: number }> {
    const q = new URLSearchParams({ month })
    if (cursor !== undefined && cursor > 0) q.set('cursor', String(cursor))
    return request<{ items: Transaction[] | null; next_cursor: number }>(`/api/transactions?${q}`).then((d) => ({
      items: items(d),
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
  },  // 统计：period=month|quarter|year|all|range；month 参数走 month+value 等价形式
  stats(
    period: PeriodKind,
    opts?: { value?: string; startDate?: string; endDate?: string },
  ): Promise<RangeStats> {
    const q = new URLSearchParams({ period })
    if (opts?.value) q.set('value', opts.value)
    if (opts?.startDate) q.set('start_date', opts.startDate)
    if (opts?.endDate) q.set('end_date', opts.endDate)
    return request<RangeStats>(`/api/stats?${q}`).then((s) => ({
      ...s,
      income_breakdown: s.income_breakdown ?? [],
      expense_breakdown: s.expense_breakdown ?? [],
    }))
  },
  /** 月份口径便捷封装（旧调用点等价 month 参数） */
  monthStats(month: string): Promise<RangeStats> {
    return api.stats('month', { value: month })
  },
  /** 洞察聚合：均值/大额/趋势/事项/星期（period 参数同 stats） */
  insights(period: PeriodKind, opts?: { value?: string }): Promise<Insights> {
    const q = new URLSearchParams({ period })
    if (opts?.value) q.set('value', opts.value)
    return request<Insights>(`/api/insights?${q}`)
  },
  exportCsvUrl(month: string): string {
    return `/api/export.csv?month=${month}`
  },
  categories(options?: { direction?: Direction; includeDisabled?: boolean }): Promise<Category[]> {
    const q = new URLSearchParams()
    if (options?.direction) q.set('direction', options.direction)
    if (options?.includeDisabled) q.set('include_disabled', '1')
    const qs = q.toString()
    return request<{ items: Category[] | null }>(`/api/categories${qs ? `?${qs}` : ''}`).then(items)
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
  settings(): Promise<SettingsItem[]> {
    return request<{ items: SettingsItem[] | null }>('/api/settings').then(items)
  },
  updateSettings(patch: Record<string, string>): Promise<SettingsItem[]> {
    return request<{ items: SettingsItem[] | null }>('/api/settings', { method: 'PUT', body: JSON.stringify(patch) }).then(items)
  },
  parseTry(text: string): Promise<ParseDraft> {
    return request('/api/parse-try', { method: 'POST', body: JSON.stringify({ text }) })
  },
  testLLM(): Promise<TestLlmResult> {
    return request('/api/settings/test-llm', { method: 'POST' })
  },
  wechatBindStart(): Promise<Blob> {
    return fetch('/api/wechat/bind/start', { method: 'POST' }).then(async (r) => {
      if (!r.ok) {
        let msg = `HTTP ${r.status}`
        try {
          const body = await r.json()
          if (body?.error) msg = body.error
        } catch {
          /* 非 JSON */
        }
        throw new ApiError(r.status, msg)
      }
      return r.blob()
    })
  },
  wechatBindStatus(): Promise<BindStatus> {
    return request('/api/wechat/bind/status')
  },
  wechatBindVerify(code: string): Promise<void> {
    return request('/api/wechat/bind/verify', { method: 'POST', body: JSON.stringify({ code }) })
  },
  wechatUnbind(): Promise<void> {
    return request('/api/wechat/unbind', { method: 'POST' })
  },
  drafts(): Promise<PendingDraft[]> {
    return request<{ items: PendingDraft[] | null }>('/api/drafts').then(items)
  },
  resolveDraft(
    id: number,
    input: { direction: Direction; amount_cents: number; note?: string },
  ): Promise<Transaction> {
    return request(`/api/drafts/${id}/resolve`, { method: 'POST', body: JSON.stringify(input) })
  },
  cancelDraft(id: number): Promise<void> {
    return request(`/api/drafts/${id}/cancel`, { method: 'POST' })
  },
  failedEvents(): Promise<FailedEvent[]> {
    return request<{ items: FailedEvent[] | null }>('/api/failed-events').then(items)
  },
  retryEvent(id: number): Promise<void> {
    return request(`/api/failed-events/${id}/retry`, { method: 'POST' })
  },
  overview(): Promise<Overview> {
    return request('/api/overview')
  },
}
