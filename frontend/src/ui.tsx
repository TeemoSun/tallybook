import { useCallback, useEffect, useRef, useState, type KeyboardEvent as ReactKeyboardEvent, type ReactNode } from 'react'
import { fmtCents, fmtSigned } from './lib/money'
import { monthLabel, shiftMonth } from './lib/date'
import type { Direction } from './types'
import {
  IconArrowDownLeft,
  IconArrowUpRight,
  IconCalendar,
  IconChevronDown,
  IconChevronLeft,
  IconChevronRight,
  IconDownload,
  IconPlus,
  getCategoryIcon,
} from './icons'

/* ---------------- 图标桥接（icons.tsx 统一供给） ---------------- */

export function Icon({ children, label }: { children: ReactNode; label?: string }) {
  return (
    <span aria-hidden={label ? undefined : true} role={label ? 'img' : undefined} aria-label={label} style={{ display: 'inline-flex' }}>
      {children}
    </span>
  )
}

/* ---------------- 页头（两页同一套规格） ---------------- */

/**
 * 左栏唯一 h1（手机 22/28、桌面 26/34，700），右栏单个页头动作。
 * 两列 Grid、align-items:center、列距 12px、最小高 44px——标题与按钮共用中线。
 */
export function PageHeader({ title, action }: { title: string; action?: ReactNode }) {
  return (
    <div className="page-head">
      <h1 className="page-title" tabIndex={-1}>
        {title}
      </h1>
      {action}
    </div>
  )
}

/** 页头主操作：浅蓝底按钮 + 左侧 16px 加号（图1 记一笔） */
export function HeaderPrimaryButton({ label, onClick }: { label: string; onClick: () => void }) {
  return (
    <button type="button" className="btn btn--soft btn--head" onClick={onClick}>
      <IconPlus size={16} />
      {label}
    </button>
  )
}

/** 页头次操作：浅蓝底下载链接 + 左侧 16px 下载图标（图1 导出 CSV） */
export function HeaderDownloadLink({ label, href, title }: { label: string; href: string; title?: string }) {
  return (
    <a className="btn btn--soft btn--head" href={href} download title={title}>
      <IconDownload size={16} />
      {label}
    </a>
  )
}

/* ---------------- 确认框（原生 dialog；Esc 归顶层） ---------------- */

export interface ConfirmOptions {
  title: string
  message?: string
  confirmLabel?: string
  cancelLabel?: string | null
  danger?: boolean
}

export type ConfirmFn = (opts: ConfirmOptions) => Promise<boolean>

interface ConfirmState extends ConfirmOptions {
  resolve: (v: boolean) => void
}

export function useConfirm(): { confirm: ConfirmFn; dialog: ReactNode } {
  const [state, setState] = useState<ConfirmState | null>(null)
  const ref = useRef<HTMLDialogElement>(null)
  const stateRef = useRef(state)
  stateRef.current = state

  const confirm = useCallback(
    (opts: ConfirmOptions) => new Promise<boolean>((resolve) => setState({ ...opts, resolve })),
    [],
  )

  useEffect(() => {
    const el = ref.current
    if (!el) return
    if (state && !el.open) el.showModal()
    if (!state && el.open) el.close()
  }, [state])

  const settle = (v: boolean) => {
    const s = stateRef.current
    if (!s) return
    setState(null)
    s.resolve(v)
  }

  const dialog = (
    <dialog
      ref={ref}
      className="overlay-dialog confirm-dialog"
      aria-label={state?.title}
      onCancel={(e) => {
        e.preventDefault()
        settle(false)
      }}
      onClose={() => settle(false)}
    >
      {state && (
        <>
          <h2 className="confirm-title">{state.title}</h2>
          {state.message && <p className="confirm-message">{state.message}</p>}
          <div className="confirm-actions">
            {state.cancelLabel !== null && (
              <button type="button" className="btn btn--outline" autoFocus={state.danger === true} onClick={() => settle(false)}>
                {state.cancelLabel ?? '取消'}
              </button>
            )}
            <button
              type="button"
              className={`btn ${state.danger ? 'btn--danger-solid' : 'btn--primary'}`}
              autoFocus={state.danger !== true}
              onClick={() => settle(true)}
            >
              {state.confirmLabel ?? '确认'}
            </button>
          </div>
        </>
      )}
    </dialog>
  )
  return { confirm, dialog }
}

/* ---------------- 编辑面板（原生 dialog；桌面居中卡片 / 手机全屏） ---------------- */

export function EditPanel({
  open,
  title,
  onCloseAttempt,
  dirty,
  footer,
  closeLabel,
  children,
}: {
  open: boolean
  title: string
  onCloseAttempt: () => void
  dirty?: () => boolean
  footer?: ReactNode
  /** 提供时：手机头部渲染居中标题 + 左上 ×；桌面头部左侧标题 */
  closeLabel?: string
  children: ReactNode
}) {
  const ref = useRef<HTMLDialogElement>(null)
  const titleRef = useRef<HTMLHeadingElement>(null)
  const attemptRef = useRef(onCloseAttempt)
  attemptRef.current = onCloseAttempt

  useEffect(() => {
    const el = ref.current
    if (!el) return
    if (open && !el.open) {
      el.showModal()
      titleRef.current?.focus()
    }
    if (!open && el.open) el.close()
  }, [open])

  useEffect(() => {
    if (!open || !dirty) return
    const h = (e: BeforeUnloadEvent) => {
      if (dirty()) e.preventDefault()
    }
    window.addEventListener('beforeunload', h)
    return () => window.removeEventListener('beforeunload', h)
  }, [open, dirty])

  return (
    <dialog
      ref={ref}
      className="overlay-dialog edit-panel"
      aria-label={title}
      onCancel={(e) => {
        e.preventDefault()
        attemptRef.current()
      }}
      onClick={(e) => {
        if (e.target === ref.current) attemptRef.current()
      }}
    >
      {closeLabel !== undefined ? (
        <div className="sheet-head">
          <span className="sheet-side">
            <button type="button" className="appbar-iconbtn" aria-label={closeLabel} onClick={attemptRef.current}>
              <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round">
                <path d="M6 6l12 12M18 6L6 18" />
              </svg>
            </button>
          </span>
          <h2 className="sheet-title" tabIndex={-1} ref={titleRef}>
            {title}
          </h2>
          <span className="sheet-side" />
        </div>
      ) : (
        <div className="panel-head">
          <h2 className="panel-title" tabIndex={-1} ref={titleRef}>
            {title}
          </h2>
        </div>
      )}
      <div className="panel-body">{children}</div>
      {footer && <div className="panel-footer">{footer}</div>}
    </dialog>
  )
}

/* ---------------- 表单字段 ---------------- */

export function fieldDescId(inputId: string): string {
  return `${inputId}-desc`
}

export function Field({
  label,
  htmlFor,
  error,
  help,
  children,
}: {
  label: string
  htmlFor: string
  error?: string
  help?: ReactNode
  children: ReactNode
}) {
  const desc = error || help ? fieldDescId(htmlFor) : undefined
  return (
    <div className="field">
      <label className="field-label" htmlFor={htmlFor}>
        {label}
      </label>
      {children}
      {desc && (
        <div id={desc}>
          {error ? (
            <p className="field-error" role="alert">
              {error}
            </p>
          ) : (
            help && <p className="help-text">{help}</p>
          )}
        </div>
      )}
    </div>
  )
}

/* ---------------- 分段单选（方向键可达；图1 支出↗ / 收入↙） ---------------- */

export function Seg<T extends string>({
  value,
  options,
  onChange,
  ariaLabel,
}: {
  value: T
  options: { value: T; label: string }[]
  onChange: (v: T) => void
  ariaLabel: string
}) {
  const btnRefs = useRef(new Map<T, HTMLButtonElement>())
  const idx = Math.max(
    0,
    options.findIndex((o) => o.value === value),
  )
  const onKey = (e: ReactKeyboardEvent) => {
    if (e.key !== 'ArrowRight' && e.key !== 'ArrowLeft') return
    e.preventDefault()
    const next = e.key === 'ArrowRight' ? (idx + 1) % options.length : (idx - 1 + options.length) % options.length
    const o = options[next]
    onChange(o.value)
    btnRefs.current.get(o.value)?.focus()
  }
  return (
    <div className="seg" role="radiogroup" aria-label={ariaLabel} onKeyDown={onKey}>
      {options.map((o, i) => (
        <button
          key={o.value}
          type="button"
          role="radio"
          aria-checked={value === o.value}
          tabIndex={i === idx ? 0 : -1}
          ref={(el) => {
            if (el) btnRefs.current.set(o.value, el)
            else btnRefs.current.delete(o.value)
          }}
          className="seg-btn"
          onClick={() => onChange(o.value)}
        >
          {/* 收支方向图标：支出↗ 收入↙（其他分段无图标） */}
          {o.value === 'expense' && <IconArrowUpRight size={15} />}
          {o.value === 'income' && <IconArrowDownLeft size={15} />}
          {o.label}
        </button>
      ))}
    </div>
  )
}

/* ---------------- 月份控制（月份条） ---------------- */

export function MonthBar({
  month,
  onMonth,
  currentMonth,
}: {
  month: string
  onMonth: (m: string) => void
  currentMonth?: string
}) {
  return (
    <div role="group" aria-label="月份选择" style={{ display: 'flex', alignItems: 'center', gap: 4, width: '100%' }}>
      <button type="button" className="month-nav" aria-label="上一月" onClick={() => onMonth(shiftMonth(month, -1))}>
        <IconChevronLeft size={18} />
      </button>
      <span className="month-label num">{monthLabel(month)}</span>
      <button type="button" className="month-nav" aria-label="下一月" onClick={() => onMonth(shiftMonth(month, 1))}>
        <IconChevronRight size={18} />
      </button>
      {currentMonth && month !== currentMonth && (
        <button type="button" className="link-btn month-jump" onClick={() => onMonth(currentMonth)}>
          回本月
        </button>
      )}
    </div>
  )
}

/** 月份条：月份控制独立成行（图1：‹ 2026 年 12 月 ›） */
export function MonthStrip(props: Parameters<typeof MonthBar>[0]) {
  return (
    <div className="month-strip">
      <MonthBar {...props} />
    </div>
  )
}

/* ---------------- 月结卡（淡紫蓝底；流水与概览共用） ---------------- */

/**
 * 手机：结余一行（细内线分开）→ 两格收支。
 * ≥600px：结余 + 收入 + 支出 三段横排（段间细线），数字底部同线。
 */
export function BalanceBand({
  income,
  expense,
  balance,
  note,
  loading,
  stale,
}: {
  income: number | null
  expense: number | null
  balance: number | null
  note?: string
  /** 兼容旧签名：月份控制已上移为独立 MonthStrip，这里保留占位 */
  month?: string
  onMonth?: (m: string) => void
  currentMonth?: string
  loading?: boolean
  stale?: boolean
}) {
  return (
    <section className="statement" aria-label="月结">
      <div className="statement-grid">
        <div className="statement-cell statement-cell--balance">
          <span className="statement-label">
            月度结余{note ? `（${note}）` : ''}
          </span>
          {balance == null ? (
            <SkeletonLine w={150} h={32} />
          ) : (
            <span className="statement-figure statement-figure--main num">{fmtCents(balance)}</span>
          )}
        </div>
        <div className="statement-grid--sides">
          <div className="statement-cell">
            <span className="statement-label">收入</span>
            {income == null ? (
              <SkeletonLine w={90} h={20} />
            ) : (
              <span className="statement-figure statement-figure--side num">{fmtCents(income)}</span>
            )}
          </div>
          <div className="statement-cell">
            <span className="statement-label">支出</span>
            {expense == null ? (
              <SkeletonLine w={90} h={20} />
            ) : (
              <span className="statement-figure statement-figure--side num">{fmtCents(expense)}</span>
            )}
          </div>
        </div>
      </div>
      {loading && (
        <p className="load-note" role="status" style={{ margin: 0, padding: '0 var(--sp-4) 12px' }}>
          正在读取…
        </p>
      )}
      {stale && (
        <p className="load-note" role="status" style={{ margin: 0, padding: '0 var(--sp-4) 12px', color: 'var(--warning-text)' }}>
          更新失败，显示上次结果
        </p>
      )}
    </section>
  )
}

/* ---------------- 金额 ---------------- */

/** 方向型金额：收入 "+¥8,800.00"、支出 "−¥28.50"；符号与数字同字号同基线 */
export function Amount({ cents, direction }: { cents: number; direction: Direction }) {
  return <span className="num">{fmtSigned(cents, direction)}</span>
}

/* ---------------- 分类图标块 ---------------- */

/** 分类色相图标块：hue 只落在这里（tokens.css .cat-hue--*） */
export function CategoryIcon({ name, square }: { name?: string; square?: boolean }) {
  const Cmp = getCategoryIcon(name)
  const hue = hueClass(name)
  return (
    <span className={`cat-icon${square ? ' cat-icon--sq' : ''} cat-hue ${hue}`}>
      {Cmp ? <Cmp size={16} /> : null}
    </span>
  )
}

function hueClass(name?: string): string {
  switch (name) {
    case '餐饮':
      return 'cat-hue--dining'
    case '交通':
      return 'cat-hue--transport'
    case '购物':
      return 'cat-hue--shopping'
    case '居住':
      return 'cat-hue--home'
    case '娱乐':
      return 'cat-hue--fun'
    case '医疗':
      return 'cat-hue--medical'
    case '日用':
      return 'cat-hue--daily'
    case '通讯':
      return 'cat-hue--comm'
    case '转账':
    case '还款':
    case '退款':
      return 'cat-hue--transfer'
    case '工资':
      return 'cat-hue--salary'
    default:
      return 'cat-hue--default'
  }
}

/* ---------------- 反馈态 ---------------- */

export function SkeletonLine({ w, h = 16 }: { w: number; h?: number }) {
  return <div className="skeleton" style={{ width: w, height: h }} aria-hidden="true" />
}

export function LoadingRow({ label }: { label: string }) {
  return (
    <div className="loading-row" role="status">
      <span>{label}</span>
    </div>
  )
}

export function EmptyState({ title, hint, action }: { title: string; hint?: ReactNode; action?: ReactNode }) {
  return (
    <div className="empty-state">
      <div className="empty-title">{title}</div>
      {hint && <div className="empty-hint">{hint}</div>}
      {action}
    </div>
  )
}

export function ErrorBlock({ message, onRetry, flat }: { message: string; onRetry?: () => void; flat?: boolean }) {
  return (
    <div className={`error-block${flat ? ' error-block--panel' : ''}`} role="alert">
      <span>{message}</span>
      {onRetry && (
        <button type="button" className="link-btn" onClick={onRetry}>
          重试
        </button>
      )}
    </div>
  )
}

/* ---------------- 表单装饰图标（供页面用） ---------------- */

export function FieldCalendarIcon() {
  return <IconCalendar size={16} />
}

export function FieldChevron() {
  return <IconChevronDown size={16} />
}

/* ---------------- 串行轮询：页面可见才跑，卸载即停 ---------------- */

export function usePolling(fn: () => Promise<void>, intervalMs: number, enabled: boolean) {
  const fnRef = useRef(fn)
  fnRef.current = fn
  useEffect(() => {
    if (!enabled) return
    let stopped = false
    let timer: number | undefined
    let running = false
    const tick = async () => {
      if (stopped || running) return
      running = true
      try {
        await fnRef.current()
      } catch {
        /* 瞬时错误由调用方处理，轮询继续 */
      } finally {
        running = false
      }
      if (!stopped) timer = window.setTimeout(() => void tick(), intervalMs)
    }
    void tick()
    return () => {
      stopped = true
      if (timer !== undefined) window.clearTimeout(timer)
    }
  }, [enabled, intervalMs])
}
