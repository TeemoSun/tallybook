// 与后端 JSON 契约对应的类型。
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

export interface MonthStats {
  month: string
  income_cents: number
  expense_cents: number
  balance_cents: number
  income_breakdown: Breakdown[] | null
  expense_breakdown: Breakdown[] | null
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
