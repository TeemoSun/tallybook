// 业务日历固定 Asia/Shanghai：日期字符串按日历日处理，时间戳展示按北京时间格式化。
export function monthOf(dateStr: string): string {
  return dateStr.slice(0, 7)
}

export function monthLabel(month: string): string {
  const [y, m] = month.split('-')
  return `${y} 年 ${Number(m)} 月`
}

export function shiftMonth(month: string, delta: number): string {
  const [y, m] = month.split('-').map(Number)
  const d = new Date(y, m - 1 + delta, 1)
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`
}

// 北京时间的今天（YYYY-MM-DD），与浏览器时区无关
export function todayStr(): string {
  // en-CA 本地化恰好输出 YYYY-MM-DD
  return new Intl.DateTimeFormat('en-CA', {
    timeZone: 'Asia/Shanghai',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).format(new Date())
}

function shiftDays(dateStr: string, delta: number): string {
  const [y, m, d] = dateStr.split('-').map(Number)
  const dt = new Date(y, m - 1, d + delta)
  const p = (n: number) => String(n).padStart(2, '0')
  return `${dt.getFullYear()}-${p(dt.getMonth() + 1)}-${p(dt.getDate())}`
}

// 账页日组标题：今天 / 昨天 搭配日期，历史日期直接写月日
export function dayLabel(dateStr: string): string {
  const [, m, d] = dateStr.split('-')
  const md = `${Number(m)} 月 ${Number(d)} 日`
  const today = todayStr()
  if (dateStr === today) return `今天 · ${md}`
  if (dateStr === shiftDays(today, -1)) return `昨天 · ${md}`
  return md
}

const bjDate = new Intl.DateTimeFormat('zh-CN', {
  timeZone: 'Asia/Shanghai',
  month: 'long',
  day: 'numeric',
})

const bjTime = new Intl.DateTimeFormat('zh-CN', {
  timeZone: 'Asia/Shanghai',
  hour: '2-digit',
  minute: '2-digit',
  hour12: false,
})

// RFC3339 时间戳 → 北京时间「12月9日 20:45」；空值返回空串
export function beijingStamp(iso?: string | null): string {
  if (!iso) return ''
  const t = new Date(iso)
  if (Number.isNaN(t.getTime())) return ''
  return `${bjDate.format(t)} ${bjTime.format(t)}`
}
