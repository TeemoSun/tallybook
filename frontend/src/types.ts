// 与后端 JSON 契约逐字段对应的类型（webapi handlers 为准）。
export type Direction = 'income' | 'expense'

export interface Transaction {
  id: number
  seq: number
  direction: Direction
  amount_cents: number
  category_id?: number | null
  category_name: string
  payment_method?: string
  note?: string
  txn_date: string
  txn_time?: string
  source: string
  batch_id?: string
  status: 'active' | 'void'
  created_at: string
  updated_at: string
}

export interface Breakdown {
  category_id?: number | null
  category_name: string
  amount_cents: number
  count: number
}

// 统计期间口径（/api/stats period 参数与响应 period 字段）
export type PeriodKind = 'month' | 'quarter' | 'year' | 'all' | 'range'

// 任意期间收支统计（GET /api/stats 响应；月/季/年/全部/自定义区间）
export interface RangeStats {
  period: { kind: PeriodKind; value?: string; start?: string; end?: string }
  direction?: Direction
  income_cents: number
  expense_cents: number
  balance_cents: number
  income_count: number
  expense_count: number
  income_breakdown: Breakdown[] | null
  expense_breakdown: Breakdown[] | null
  scope_note?: string
}

// 旧月结契约（MonthStats）已由 RangeStats 覆盖，保留别名方便逐步迁移
export type MonthStats = RangeStats

// 洞察卡数据（GET /api/insights；均值/大额/趋势等派生值全部后端算好）
export interface InsightTopTx {
  seq: number
  direction: Direction
  amount_cents: number
  amount_text: string
  category_name: string
  note?: string
  txn_date: string
  weekday?: string
}

export interface InsightBig {
  min_cents: number
  min_text: string
  count: number
  total_cents: number
  share_pct: number
  top?: InsightTopTx[]
}

export interface InsightTrendPoint {
  month: string
  income_cents: number
  expense_cents: number
  count: number
  expense_delta_cents?: number
  expense_delta_pct?: number
}

export interface InsightTrend {
  months: InsightTrendPoint[]
  last_full_month?: string
  last_full_delta_cts?: number
  last_full_delta_pct?: number
}

export interface InsightNote {
  note: string
  amount_cents: number
  count: number
}

export interface InsightWeekday {
  weekday: string
  amount_cents: number
  count: number
  pct: number
}

export interface Insights {
  period: { kind: PeriodKind; value?: string; start?: string; end?: string }
  avg_expense_cents: number
  avg_income_cents: number
  big?: InsightBig
  daily?: {
    peak_day?: string
    peak_cents: number
    avg_per_day_cents: number
    avg_per_active_cents: number
    active_days: number
  }
  trend?: InsightTrend
  notes?: InsightNote[]
  weekdays?: InsightWeekday[]
}

export interface Category {
  id: number
  direction: Direction
  name: string
  sort: number
  enabled: boolean
}

export interface SettingsItem {
  key: string
  value: string
  has_value: boolean
  secret: boolean
  required: boolean
}

export interface TxnInput {
  direction: Direction
  amount_cents: number
  category_id?: number | null
  payment_method?: string
  note?: string
  txn_date: string
  txn_time?: string
}

// 待补全草稿（GET /api/drafts）
export interface PendingDraft {
  id: number
  draft_no: number
  event_id?: number
  payload: string
  text?: string
  clarify?: string
  kind?: string
  raw_text?: string
  created_at: string
}

// 失败消息（GET /api/failed-events）
export interface FailedEvent {
  id: number
  message_id: string
  text: string
  reason: string
  retries: number
  received_at: string
}

// 绑定状态（GET /api/wechat/bind/status）
export interface BindStatus {
  phase: string
  reason?: string
  connected: boolean
  need_rescan: boolean
  last_error?: string
}

// 渠道与待处理概况（GET /api/overview）
export interface Overview {
  channel?: string
  wechat?: { connected: boolean; need_rescan: boolean; last_error: string }
  last_event_at?: string | null
  pending_events: number
  pending_drafts: number
  pending_replies: number
}

// 解析试金石结果（POST /api/parse-try，parsing.Draft）
export interface ParseEntry {
  amount_cents: number
  direction: string // income | expense | unknown
  category_hint?: string
  payment_hint?: string
  note?: string
  math_note?: string
  evidence?: string
  date?: string
  time?: string
}

export interface PendingOp {
  type: string // void | edit | record
  seq?: number
  edit_amount_cents?: number
  edit?: {
    amount_evidence?: string
    direction_hint?: string
    category_hint?: string
    payment_hint?: string
    note?: string
    time_expression?: string
    computed?: boolean
    math_note?: string
  }
  entries?: ParseEntry[]
  summary: string
}

export interface ParseDraft {
  kind: string // record | query | void | edit | clarify | help | out_of_scope | confirm_op | cancel_op | reply
  entries?: ParseEntry[]
  pending_op?: PendingOp
  total_of?: string[]
  clarify?: string
  month?: string
  draft_no?: number
  amount?: string
  reply_text?: string
  model_err?: boolean
  open_draft_no?: number
}

// 模型连接测试（POST /api/settings/test-llm）
export interface TestLlmResult {
  ok: boolean
  latency_ms?: number
  intent?: string
  items?: number
  error?: string
}
