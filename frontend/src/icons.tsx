// TallyBook 图标集：全部内联 SVG（viewBox 24，stroke 1.7，round cap/join，无 fill 依赖）。
// 规格：单一 Svg 基组件；装饰性 aria-hidden；16px 下清晰。分类图标经 CATEGORY_ICONS 按名取用。
import type { ComponentType, ReactNode } from 'react'

function Svg({ size = 16, children, sw = 1.7 }: { size?: number; children: ReactNode; sw?: number }) {
  return (
    <svg
      viewBox="0 0 24 24"
      width={size}
      height={size}
      aria-hidden="true"
      focusable="false"
      fill="none"
      stroke="currentColor"
      strokeWidth={sw}
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      {children}
    </svg>
  )
}

export type IconProps = { size?: number }

/* ---------------- 导航 / 品牌 ---------------- */

/** 品牌：翻开的书本 */
export function IconBook({ size }: IconProps) {
  return (
    <Svg size={size}>
      <path d="M12 6.6C10.5 5.1 8.3 4.5 6 4.7c-.9.1-1.6.8-1.6 1.7v10.9c0 1.1 1 1.9 2 1.8 2.1-.2 4.2.4 5.6 1.7 1.4-1.3 3.5-1.9 5.6-1.7 1 .1 2-.7 2-1.8V6.4c0-.9-.7-1.6-1.6-1.7-2.3-.2-4.5.4-6 1.9Z" />
      <path d="M12 6.6v14" />
    </Svg>
  )
}

/** 流水 tab：账目列表（行首圆点 + 横线） */
export function IconLedger({ size }: IconProps) {
  return (
    <Svg size={size}>
      <circle cx="5.8" cy="6.8" r="1.35" fill="currentColor" stroke="none" />
      <circle cx="5.8" cy="12" r="1.35" fill="currentColor" stroke="none" />
      <circle cx="5.8" cy="17.2" r="1.35" fill="currentColor" stroke="none" />
      <path d="M10.4 6.8h8.2M10.4 12h8.2M10.4 17.2h8.2" />
    </Svg>
  )
}

/** 概览 tab：三柱图 */
export function IconChart({ size }: IconProps) {
  return (
    <Svg size={size} sw={2}>
      <path d="M6 18.5v-6M12 18.5v-13M18 18.5v-9" />
    </Svg>
  )
}

/** 设置 tab：齿轮 */
export function IconGear({ size }: IconProps) {
  return (
    <Svg size={size}>
      <circle cx="12" cy="12" r="3" />
      <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1 0 2.83 2 2 0 0 1-2.83 0l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-2 2 2 2 0 0 1-2-2v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83 0 2 2 0 0 1 0-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1-2-2 2 2 0 0 1 2-2h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 0-2.83 2 2 0 0 1 2.83 0l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 2-2 2 2 0 0 1 2 2v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 0 2 2 0 0 1 0 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 2 2 2 2 0 0 1-2 2h-.09a1.65 1.65 0 0 0-1.51 1Z" />
    </Svg>
  )
}

/* ---------------- 通用动作 ---------------- */

export function IconSearch({ size }: IconProps) {
  return (
    <Svg size={size}>
      <circle cx="11" cy="11" r="6.5" />
      <path d="m20 20-3.2-3.2" />
    </Svg>
  )
}

export function IconPlus({ size }: IconProps) {
  return (
    <Svg size={size} sw={2}>
      <path d="M12 5v14M5 12h14" />
    </Svg>
  )
}

export function IconDownload({ size }: IconProps) {
  return (
    <Svg size={size}>
      <path d="M12 4v11M7.5 11l4.5 4.5L16.5 11M5 20h14" />
    </Svg>
  )
}

export function IconChevronLeft({ size }: IconProps) {
  return (
    <Svg size={size} sw={2}>
      <path d="m14.5 6-6 6 6 6" />
    </Svg>
  )
}

export function IconChevronRight({ size }: IconProps) {
  return (
    <Svg size={size} sw={2}>
      <path d="m9.5 6 6 6-6 6" />
    </Svg>
  )
}

export function IconChevronDown({ size }: IconProps) {
  return (
    <Svg size={size} sw={2}>
      <path d="m6 9.5 6 6 6-6" />
    </Svg>
  )
}

export function IconClose({ size }: IconProps) {
  return (
    <Svg size={size} sw={2}>
      <path d="M6.5 6.5l11 11M17.5 6.5l-11 11" />
    </Svg>
  )
}

/** ↗（支出方向） */
export function IconArrowUpRight({ size }: IconProps) {
  return (
    <Svg size={size} sw={2}>
      <path d="M7 17 17 7M9.5 7H17v7.5" />
    </Svg>
  )
}

/** ↙（收入方向） */
export function IconArrowDownLeft({ size }: IconProps) {
  return (
    <Svg size={size} sw={2}>
      <path d="M17 7 7 17M7 9.5V17h7.5" />
    </Svg>
  )
}

export function IconCalendar({ size }: IconProps) {
  return (
    <Svg size={size}>
      <rect x="3.5" y="5" width="17" height="15.5" rx="2.5" />
      <path d="M3.5 9.5h17M8 3v4M16 3v4" />
    </Svg>
  )
}

export function IconPencil({ size }: IconProps) {
  return (
    <Svg size={size}>
      <path d="m4 20 1-4L16.5 4.5a2.12 2.12 0 0 1 3 3L8 19l-4 1Z" />
      <path d="m14.5 6.5 3 3" />
    </Svg>
  )
}

/** 四宫格（待分类 / 通用网格） */
export function IconGrid({ size }: IconProps) {
  return (
    <Svg size={size}>
      <rect x="4" y="4" width="7" height="7" rx="2" />
      <rect x="13" y="4" width="7" height="7" rx="2" />
      <rect x="4" y="13" width="7" height="7" rx="2" />
      <rect x="13" y="13" width="7" height="7" rx="2" />
    </Svg>
  )
}

/* ---------------- 设置页 ---------------- */

export function IconLink({ size }: IconProps) {
  return (
    <Svg size={size}>
      <path d="M10 13a5 5 0 0 0 7.5.5l3-3a5 5 0 0 0-7-7l-1.7 1.7" />
      <path d="M14 11a5 5 0 0 0-7.5-.5l-3 3a5 5 0 0 0 7 7l1.7-1.7" />
    </Svg>
  )
}

export function IconCube({ size }: IconProps) {
  return (
    <Svg size={size}>
      <path d="M21 16V8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16Z" />
      <path d="M3.3 7 12 12l8.7-5M12 22V12" />
    </Svg>
  )
}

export function IconLayers({ size }: IconProps) {
  return (
    <Svg size={size}>
      <path d="M12 2 2 7l10 5 10-5-10-5Z" />
      <path d="m2 12 10 5 10-5M2 17l10 5 10-5" />
    </Svg>
  )
}

export function IconClock({ size }: IconProps) {
  return (
    <Svg size={size}>
      <circle cx="12" cy="12" r="8.5" />
      <path d="M12 7.5V12l3 1.8" />
    </Svg>
  )
}

/** 心电图（运行状态） */
export function IconPulse({ size }: IconProps) {
  return (
    <Svg size={size} sw={2}>
      <path d="M3 12h4l2.3-5.5 3.4 11 2.3-5.5h6" />
    </Svg>
  )
}

/* ---------------- 分类 ---------------- */

/** 餐饮：餐叉 + 餐刀 */
export function IconDining({ size }: IconProps) {
  return (
    <Svg size={size}>
      <path d="M5.5 2.5v6a2 2 0 0 0 4 0v-6M7.5 2.5v10.5M7.5 13v8.5" />
      <path d="M20.5 2.5c-2.3 1.3-3.5 3.8-3.5 6.5v3.5h3.5M20.5 2.5V21.5" />
    </Svg>
  )
}

/** 交通：巴士正面 */
export function IconBus({ size }: IconProps) {
  return (
    <Svg size={size}>
      <rect x="4" y="3.5" width="16" height="14" rx="2.5" />
      <path d="M4 10h16M12 3.5V10" />
      <circle cx="7.8" cy="19.8" r="1.3" fill="currentColor" stroke="none" />
      <circle cx="16.2" cy="19.8" r="1.3" fill="currentColor" stroke="none" />
    </Svg>
  )
}

/** 购物：购物袋 */
export function IconBag({ size }: IconProps) {
  return (
    <Svg size={size}>
      <path d="M6 2 3 6v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2V6l-3-4Z" />
      <path d="M3 6h18M16 10a4 4 0 0 1-8 0" />
    </Svg>
  )
}

/** 居住：房子 */
export function IconHome({ size }: IconProps) {
  return (
    <Svg size={size}>
      <path d="m4.5 10.2 7.5-6.4 7.5 6.4V20a1.3 1.3 0 0 1-1.3 1.3H15v-6h-6v6H5.8A1.3 1.3 0 0 1 4.5 20Z" />
    </Svg>
  )
}

/** 娱乐：游戏手柄 */
export function IconGame({ size }: IconProps) {
  return (
    <Svg size={size}>
      <path d="M7.5 7.5h9a4.6 4.6 0 0 1 4.6 4.6c0 2.6-1.9 4.9-4.2 4.9-1.4 0-2.6-.7-3.4-1.8h-3c-.8 1.1-2 1.8-3.4 1.8-2.3 0-4.2-2.3-4.2-4.9a4.6 4.6 0 0 1 4.6-4.6Z" />
      <path d="M9.3 12.8H6.2M7.75 11.25v3.1" />
      <circle cx="15.4" cy="11.9" r="1" fill="currentColor" stroke="none" />
      <circle cx="17.8" cy="14" r="1" fill="currentColor" stroke="none" />
    </Svg>
  )
}

/** 医疗： healthcare 十字 */
export function IconMedical({ size }: IconProps) {
  return (
    <Svg size={size}>
      <path d="M9 3.5h6a.9.9 0 0 1 .9.9V8.6h4.2a.9.9 0 0 1 .9.9v5a.9.9 0 0 1-.9.9h-4.2v4.2a.9.9 0 0 1-.9.9H9a.9.9 0 0 1-.9-.9v-4.2H3.9a.9.9 0 0 1-.9-.9v-5a.9.9 0 0 1 .9-.9h4.2V4.4a.9.9 0 0 1 .9-.9Z" />
    </Svg>
  )
}

/** 日用：带柄杯 */
export function IconCup({ size }: IconProps) {
  return (
    <Svg size={size}>
      <path d="M4.5 8.5h11.5v5.5a5.5 5.5 0 0 1-5.5 5.5h-.5a5.5 5.5 0 0 1-5.5-5.5Z" />
      <path d="M16 10h1.8a2.7 2.7 0 0 1 0 5.4H16M8 3.5v2.5M11.5 3.5v2.5" />
    </Svg>
  )
}

/** 通讯：电话听筒 */
export function IconPhone({ size }: IconProps) {
  return (
    <Svg size={size}>
      <path d="M22 16.92v3a2 2 0 0 1-2.18 2 19.79 19.79 0 0 1-8.63-3.07 19.5 19.5 0 0 1-6-6 19.79 19.79 0 0 1-3.07-8.67A2 2 0 0 1 4.11 2h3a2 2 0 0 1 2 1.72c.13.96.36 1.9.7 2.81a2 2 0 0 1-.45 2.11L8.09 9.91a16 16 0 0 0 6 6l1.27-1.27a2 2 0 0 1 2.11-.45c.91.34 1.85.57 2.81.7A2 2 0 0 1 22 16.92Z" />
    </Svg>
  )
}

/** 转账：双向横箭头 */
export function IconSwap({ size }: IconProps) {
  return (
    <Svg size={size} sw={2}>
      <path d="M4 8h13M14 4.5 17.5 8 14 11.5M20 16H7M10 12.5 6.5 16l3.5 3.5" />
    </Svg>
  )
}

/** 退款：箭头朝回 */
export function IconSwapRefund({ size }: IconProps) {
  return (
    <Svg size={size} sw={2}>
      <path d="M20 8H7M10 4.5 6.5 8l3.5 3.5M4 16h13M14 12.5l3.5 3.5-3.5 3.5" />
    </Svg>
  )
}

/** 还款：钱包 */
export function IconWallet({ size }: IconProps) {
  return (
    <Svg size={size}>
      <rect x="3.5" y="6" width="17" height="13.5" rx="2.5" />
      <path d="M16.5 10.5h4v5h-4a2.5 2.5 0 0 1 0-5Z" />
      <circle cx="16.3" cy="13" r="1.05" fill="currentColor" stroke="none" />
    </Svg>
  )
}

/** 工资：钞票 */
export function IconBanknote({ size }: IconProps) {
  return (
    <Svg size={size}>
      <rect x="2.5" y="7" width="19" height="10" rx="2" />
      <circle cx="12" cy="12" r="2.2" />
      <circle cx="6.3" cy="12" r="0.9" fill="currentColor" stroke="none" />
      <circle cx="17.7" cy="12" r="0.9" fill="currentColor" stroke="none" />
    </Svg>
  )
}

/** 其他：标签牌 */
export function IconTag({ size }: IconProps) {
  return (
    <Svg size={size}>
      <path d="M20.59 13.41l-7.17 7.17a2 2 0 0 1-2.83 0L2 12V2h10l8.59 8.59a2 2 0 0 1 0 2.82Z" />
      <circle cx="7" cy="7" r="0.9" fill="currentColor" stroke="none" />
    </Svg>
  )
}

/* ---------------- 分类映射 ---------------- */

export const CATEGORY_ICONS: Record<string, ComponentType<IconProps>> = {
  餐饮: IconDining,
  交通: IconBus,
  购物: IconBag,
  居住: IconHome,
  娱乐: IconGame,
  医疗: IconMedical,
  日用: IconCup,
  通讯: IconPhone,
  转账: IconSwap,
  还款: IconWallet,
  退款: IconSwapRefund,
  工资: IconBanknote,
  其他: IconTag,
  待分类: IconGrid,
}

/** 精确匹配分类名 → 图标组件；未匹配返回 undefined（调用方决定兜底） */
export function getCategoryIcon(name?: string): ComponentType<IconProps> | undefined {
  if (!name) return undefined
  return CATEGORY_ICONS[name]
}
