// 金额格式化与解析：金额一律整数分，展示统一人民币符号、千分位、两位小数。
// 解析使用十进制字符串严格校验（0.01–99999.99，最多两位小数），拒绝非法尾缀。

const RE_YUAN = /^(\d{1,5})(\.(\d{1,2}))?$/

/** 分 → 元字符串（带千分位，负数带减号） */
export function centsToYuan(cents: number): string {
  const sign = cents < 0 ? '-' : ''
  const v = Math.abs(cents)
  const int = Math.floor(v / 100)
  return `${sign}${int.toLocaleString('en-US')}.${String(v % 100).padStart(2, '0')}`
}

/** 元字符串 → 分；非法输入返回 NaN。范围由调用方按业务校验（表单 0.01–99999.99）。 */
export function yuanToCents(input: string): number {
  const s = input.trim()
  const m = RE_YUAN.exec(s)
  if (!m) return NaN
  const intPart = m[1]
  const dec = (m[3] ?? '') + '00'
  const cents = Number(intPart) * 100 + Number(dec.slice(0, 2))
  if (cents > 9999999) return NaN // 超过 99,999.99 元
  return cents
}

/** 表单专用：校验并给出可读的非法原因 */
export function yuanFieldError(input: string): string {
  const s = input.trim()
  if (!s) return '请输入金额'
  if (!/^\d+(\.\d+)?$/.test(s)) return '金额格式不正确，示例：28.50'
  const cents = yuanToCents(s)
  if (Number.isNaN(cents)) return '金额最多两位小数，且不超过 99,999.99 元'
  if (cents <= 0) return '金额需大于 0'
  return ''
}
