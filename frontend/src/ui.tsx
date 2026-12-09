import { useCallback, useEffect, useRef, useState, type KeyboardEvent as ReactKeyboardEvent, type ReactNode } from 'react'
import { centsToYuan } from './lib/money'
import { monthLabel, shiftMonth } from './lib/date'
import type { Direction } from './types'

/* ---------------- 确认框（原生 dialog；Esc 归顶层） ---------------- */

export interface ConfirmOptions {
  title: string
  message?: string
  confirmLabel?: string
  cancelLabel?: string | null
  danger?: boolean
}

interface ConfirmState extends ConfirmOptions {
  resolve: (v: boolean) => void
}

export type ConfirmFn = (opts: ConfirmOptions) => Promise<boolean>

// 用法：const { confirm, dialog } = useConfirm()；dialog 渲染在页面根部。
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
        // Esc /系统关闭：一律视为取消（顶层 dialog 才会收到 cancel）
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
              <button
                type="button"
                className="btn btn--outline"
                autoFocus={state.danger === true}
                onClick={() => settle(false)}
              >
                {state.cancelLabel ?? '取消'}
              </button>
            )}
            <button
              type="button"
              className={`btn ${state.danger ? 'btn--outline btn--danger' : 'btn--primary'}`}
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

// 关闭动作（Esc/点背景/取消按钮）统一走 onCloseAttempt，由调用方实现未保存守卫。
export function EditPanel({
  open,
  title,
  onCloseAttempt,
  dirty,
  footer,
  children,
}: {
  open: boolean
  title: string
  onCloseAttempt: () => void
  dirty?: () => boolean
  footer?: ReactNode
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
      // 先聚焦面板标题，避免手机上键盘直接弹出盖住金额区
      titleRef.current?.focus()
    }
    if (!open && el.open) el.close()
  }, [open])

  // 浏览器刷新/关闭前的最后一道守卫（应用内交互守卫在调用方）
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
        // 点击背景（dialog 自身）请求关闭
        if (e.target === ref.current) attemptRef.current()
      }}
    >
      <div className="panel-head">
        <h2 className="panel-title" tabIndex={-1} ref={titleRef}>
          {title}
        </h2>
      </div>
      <div className="panel-body">{children}</div>
      {footer && <div className="panel-footer">{footer}</div>}
    </dialog>
  )
}

/* ---------------- 表单字段（标签置顶、错误就近） ---------------- */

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

/* ---------------- 分段单选（方向键可达） ---------------- */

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
          {o.label}
        </button>
      ))}
    </div>
  )
}

/* ---------------- 月份控件 ---------------- */

export function MonthNav({
  month,
  onMonth,
  currentMonth,
  children,
}: {
  month: string
  onMonth: (m: string) => void
  currentMonth?: string
  children?: ReactNode
}) {
  return (
    <div className="toolbar" role="group" aria-label="月份选择">
      <button type="button" className="month-nav" aria-label="上一月" onClick={() => onMonth(shiftMonth(month, -1))}>
        ‹
      </button>
      <span className="month-label num">{monthLabel(month)}</span>
      <button type="button" className="month-nav" aria-label="下一月" onClick={() => onMonth(shiftMonth(month, 1))}>
        ›
      </button>
      {currentMonth && month !== currentMonth && (
        <button type="button" className="link-btn month-jump" onClick={() => onMonth(currentMonth)}>
          回本月
        </button>
      )}
      {children}
    </div>
  )
}

/* ---------------- 月结横带 ---------------- */

export function BalanceBand({
  income,
  expense,
  balance,
  note,
}: {
  income: number
  expense: number
  balance: number
  note?: string
}) {
  return (
    <section className="balance-band" aria-label="本月结余">
      <div className="balance-main">
        <span className="balance-label">本月结余{note ? `（${note}）` : ''}</span>
        <span className={`balance-figure num${balance < 0 ? ' balance-neg' : ''}`}>
          {balance < 0 && <span className="dir-sign">−</span>}
          <span className="unit">¥</span>
          {centsToYuan(Math.abs(balance))}
        </span>
      </div>
      <div className="side-figures">
        <div className="side-figure">
          <span className="balance-label">收入</span>
          <span className="figure num figure-income">+{centsToYuan(income)}</span>
        </div>
        <div className="side-figure">
          <span className="balance-label">支出</span>
          <span className="figure num amount-neg">−{centsToYuan(expense)}</span>
        </div>
      </div>
    </section>
  )
}

/* ---------------- 金额 ---------------- */

export function Amount({ cents, direction }: { cents: number; direction: Direction }) {
  const cls = direction === 'income' ? 'amount-pos' : 'amount-neg'
  const sign = direction === 'income' ? '+' : '−'
  return (
    <span className={`num ${cls}`}>
      <span className="dir-sign">{sign}</span>
      <span className="unit-cny">¥</span>
      {centsToYuan(cents)}
    </span>
  )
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

export function ErrorBlock({ message, onRetry }: { message: string; onRetry?: () => void }) {
  return (
    <div className="error-block" role="alert">
      <span>{message}</span>
      {onRetry && (
        <button type="button" className="link-btn" onClick={onRetry}>
          重试
        </button>
      )}
    </div>
  )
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
