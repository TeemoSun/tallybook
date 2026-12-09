// 金额格式化与解析：金额一律整数分。
// 展示统一：一个 ¥（U+00A5）、英文逗号千分位、固定两位小数、负号 −（U+2212）；
// 符号与数字同字号同基线（不单独缩小）。表单编辑用无逗号无币种的纯数字符串。

const MAX_CENTS = 9999999 // 99,999.99 元（单笔上限，与后端一致）

/** 整数分 → "1,234.50"（不带符号与币种；负数不带负号，符号由调用方决定） */
export function centsToNumberStr(cents: number): string {
  const v = Math.abs(Math.trunc(cents))
  return `${Math.floor(v / 100).toLocaleString('en-US')}.${String(v % 100).padStart(2, '0')}`
}

/** 整数分 → "¥1,234.50"；负数 "−¥1,234.50"；零 "¥0.00"（无 −0.00） */
export function fmtCents(cents: number): string {
  const negative = cents < 0
  return `${negative ? '−' : ''}¥${centsToNumberStr(cents)}`
}

/**
 * 带方向符号的完整金额：收入 "+¥8,800.00"、支出 "−¥28.50"。
 * 方向型交易（流水行、分类条目）用这个；非方向位置（月结、净额）用 fmtCents。
 */
export function fmtSigned(cents: number, direction: 'income' | 'expense'): string {
  const sign = direction === 'income' ? '+' : '−'
  return `${sign}¥${centsToNumberStr(cents)}`
}

const RE_YUAN = /^(\d{1,5})(\.(\d{1,2}))?$/

/** 表单纯数编辑字符串 → 分；非法输入返回 NaN。范围由 yuanFieldError 校验。 */
export function yuanToCents(input: string): number {
  const s = input.trim()
  const m = RE_YUAN.exec(s)
  if (!m) return NaN
  const cents = Number(m[1]) * 100 + Number(((m[3] ?? '') + '00').slice(0, 2))
  if (cents > MAX_CENTS) return NaN
  return cents
}

/** 表单校验：返回可读错误，合法返回空串 */
export function yuanFieldError(input: string): string {
  const s = input.trim()
  if (!s) return '请输入金额'
  if (!/^\d+(\.\d+)?$/.test(s)) return '金额格式不正确，示例：1234.50'
  const cents = yuanToCents(s)
  if (Number.isNaN(cents)) return '金额最多两位小数，且不超过 99,999.99 元'
  if (cents <= 0) return '金额需大于 0'
  return ''
}

/**
 * 整数分 → 表单编辑字符串（无逗号无币种，如 "1234.50"；零返回 ""）。
 * 编辑原值回填必须用这个：带千分位的展示串会被严格校验拒绝。
 */
export function centsToEditable(cents: number): string {
  if (!Number.isFinite(cents) || cents <= 0) return ''
  const v = Math.trunc(cents)
  return `${Math.floor(v / 100)}.${String(v % 100).padStart(2, '0')}`
}
