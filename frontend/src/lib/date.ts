// 日期/月份工具（从 App.tsx 抽出，B4 拆分第一步）
import { todayStr } from '../api'

export function monthOf(dateStr: string): string {
  return dateStr.slice(0, 7)
}

export function monthLabel(month: string): string {
  const [y, m] = month.split('-')
  return `${y}年${Number(m)}月`
}

export function shiftMonth(month: string, delta: number): string {
  const [y, m] = month.split('-').map(Number)
  const d = new Date(y, m - 1 + delta, 1)
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`
}

export function dayLabel(dateStr: string): string {
  const today = todayStr()
  if (dateStr === today) return '今天'
  if (dateStr === shiftDate(today, -1)) return '昨天'
  return dateStr.slice(5).replace('-', '/')
}

function shiftDate(dateStr: string, delta: number): string {
  const [y, m, d] = dateStr.split('-').map(Number)
  const dt = new Date(y, m - 1, d + delta)
  const p = (n: number) => String(n).padStart(2, '0')
  return `${dt.getFullYear()}-${p(dt.getMonth() + 1)}-${p(dt.getDate())}`
}

