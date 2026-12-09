import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'

/* ---------------- 顶栏 ---------------- */

// 大标题滚出视口顶（48px 栏高）后顶栏转实底：瞬时切换，无动画
export function useScrolledPast(ref: React.RefObject<HTMLElement | null>) {
  const [past, setPast] = useState(false)
  useEffect(() => {
    const el = ref.current
    if (!el) return
    const io = new IntersectionObserver(([e]) => setPast(!e.isIntersecting), { rootMargin: '-49px 0px 0px 0px' })
    io.observe(el)
    return () => io.disconnect()
  }, [ref])
  return past
}

export function TopBar({ title, solid, leading, trailing }: { title: string; solid: boolean; leading?: ReactNode; trailing?: ReactNode }) {
  return (
    <div className={`topbar${solid ? ' topbar--solid' : ''}`}>
      <div className="topbar-title">{title}</div>
      <div className="topbar-side">{leading}</div>
      <div className="topbar-side topbar-side--trailing">{trailing}</div>
    </div>
  )
}

/* ---------------- 确认对话框（iOS Alert 制式） ---------------- */

export interface ConfirmOptions {
  title: string
  message?: string
  confirmLabel?: string
  cancelLabel?: string | null
  danger?: boolean
}

function AlertDialog({
  title,
  message,
  confirmLabel = '好',
  cancelLabel = '取消',
  danger,
  onConfirm,
  onCancel,
}: ConfirmOptions & { onConfirm: () => void; onCancel: () => void }) {
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const prev = document.activeElement as HTMLElement | null
    // Apple Alert：破坏性对话框默认聚焦"取消"，其余聚焦确认按钮；Esc = 取消；关闭归还焦点
    const target = danger ? '.alert-btn--cancel' : '.alert-btn--action'
    ref.current?.querySelector<HTMLElement>(target)?.focus()
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault()
        onCancel()
      }
    }
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('keydown', onKey)
      prev?.focus()
    }
  }, [onCancel, danger])
  return (
    <div className="alert-backdrop" onClick={(e) => e.target === e.currentTarget && onCancel()}>
      <div className="alert" role="alertdialog" aria-modal="true" aria-label={title} ref={ref}>
        <div className="alert-title">{title}</div>
        {message && <div className="alert-message">{message}</div>}
        <div className="alert-actions">
          {cancelLabel && (
            <button className="alert-btn alert-btn--cancel" onClick={onCancel}>
              {cancelLabel}
            </button>
          )}
          <button className={`alert-btn alert-btn--action${danger ? ' alert-btn--danger' : ''}`} onClick={onConfirm}>
            {confirmLabel}
          </button>
        </div>
      </div>
    </div>
  )
}

// 用法：const { confirm, dialog } = useConfirm()
// if (await confirm({ title: '撤销这笔流水？', danger: true, confirmLabel: '撤销' })) { ... }
// dialog 渲染在页面根部。
export function useConfirm() {
  const [state, setState] = useState<(ConfirmOptions & { resolve: (v: boolean) => void }) | null>(null)
  const confirm = useCallback(
    (opts: ConfirmOptions) => new Promise<boolean>((resolve) => setState({ ...opts, resolve })),
    [],
  )
  const close = (v: boolean) => {
    state?.resolve(v)
    setState(null)
  }
  const dialog = state ? (
    <AlertDialog {...state} onConfirm={() => close(true)} onCancel={() => close(false)} />
  ) : null
  return { confirm, dialog }
}

/* ---------------- 表单动线（移动 sheet / 桌面对话框） ---------------- */

// guard: 可选的关闭守卫（返回 false 阻止关闭，由调用方先弹确认）。
// Esc / 点背景走守卫；头部按钮由调用方自行接入同一守卫。
export function FormOverlay({
  open,
  onClose,
  title,
  leading,
  trailing,
  guard,
  dirty,
  children,
}: {
  open: boolean
  onClose: () => void
  title: string
  leading?: ReactNode
  trailing?: ReactNode
  guard?: () => boolean
  dirty?: () => boolean
  children: ReactNode
}) {
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!open) return
    const prev = document.activeElement as HTMLElement | null
    const panel = ref.current
    panel?.focus()
    const requestClose = () => {
      if (guard?.() === false) return
      onClose()
    }
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault()
        requestClose()
        return
      }
      if (e.key === 'Tab' && panel) {
        const focusables = panel.querySelectorAll<HTMLElement>(
          'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])',
        )
        if (focusables.length === 0) return
        const first = focusables[0]
        const last = focusables[focusables.length - 1]
        if (e.shiftKey && document.activeElement === first) {
          e.preventDefault()
          last.focus()
        } else if (!e.shiftKey && document.activeElement === last) {
          e.preventDefault()
          first.focus()
        }
      }
    }
    document.addEventListener('keydown', onKey)
    document.body.style.overflow = 'hidden'
    // 有未保存修改时浏览器刷新/关闭也要拦一道（表单内守卫只覆盖应用内交互）
    const onBeforeUnload = (e: BeforeUnloadEvent) => {
      if (dirty?.()) e.preventDefault()
    }
    if (dirty) window.addEventListener('beforeunload', onBeforeUnload)
    return () => {
      document.removeEventListener('keydown', onKey)
      window.removeEventListener('beforeunload', onBeforeUnload)
      document.body.style.overflow = ''
      prev?.focus()
    }
  }, [open, onClose, guard, dirty])
  if (!open) return null
  return (
    <div
      className="form-backdrop"
      onClick={(e) => {
        if (e.target !== e.currentTarget) return
        if (guard?.() === false) return
        onClose()
      }}
    >
      <div className="form-panel" role="dialog" aria-modal="true" aria-label={title} tabIndex={-1} ref={ref}>
        <div className="form-grabber" />
        <div className="form-header">
          <div className="form-title">{title}</div>
          <div className="form-header-side">{leading}</div>
          <div className="form-header-side form-header-side--trailing">{trailing}</div>
        </div>
        {children}
      </div>
    </div>
  )
}

/* ---------------- 基础控件 ---------------- */

// 设置页等静态分组行（行内可含按钮；行本身不可点击）
export function Row({ children }: { children: ReactNode }) {
  return <div className="row">{children}</div>
}

export function Select({
  value,
  onChange,
  children,
  ariaLabel,
  name,
}: {
  value: string
  onChange: (v: string) => void
  children: React.ReactNode
  ariaLabel?: string
  name?: string
}) {
  return (
    <select className="select" name={name} value={value} onChange={(e) => onChange(e.target.value)} aria-label={ariaLabel}>
      {children}
    </select>
  )
}

export function Input({ inputRef, ...props }: React.InputHTMLAttributes<HTMLInputElement> & { inputRef?: React.Ref<HTMLInputElement> }) {
  return <input ref={inputRef} className={props.className ?? 'input'} {...props} />
}

// 表单字段行：label 左、控件右；label 包裹控件（可点击聚焦）
export function FieldRow({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="field-row">
      <span className="field-label">{label}</span>
      <div className="field-value">{children}</div>
    </label>
  )
}

// iOS 开关（UISwitch 制式）：51×31 轨道 + 27 滑块，44×44 命中区
export function Switch({ checked, onChange, label }: { checked: boolean; onChange: (v: boolean) => void; label: string }) {
  return (
    <button
      role="switch"
      aria-checked={checked}
      aria-label={label}
      className={`switch${checked ? ' switch--on' : ''}`}
      onClick={() => onChange(!checked)}
    >
      <span className="switch-knob" />
    </button>
  )
}

// 分段单选（radiogroup 语义；选项用按钮承载，Tab + Enter 可达）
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
  return (
    <div className="seg" role="radiogroup" aria-label={ariaLabel}>
      {options.map((o) => (
        <button key={o.value} role="radio" aria-checked={value === o.value} onClick={() => onChange(o.value)}>
          {o.label}
        </button>
      ))}
    </div>
  )
}

/* ---------------- 底部标签栏 ---------------- */

const iconStroke = { fill: 'none', stroke: 'currentColor', strokeWidth: 1.8, strokeLinecap: 'round' as const, strokeLinejoin: 'round' as const }

export function TabBar({ tab, onTab }: { tab: string; onTab: (t: string) => void }) {
  const items = [
    {
      id: 'transactions',
      label: '流水',
      icon: (
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path {...iconStroke} d="M4 6h16M4 12h16M4 18h10" />
        </svg>
      ),
    },
    {
      id: 'overview',
      label: '概览',
      icon: (
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path {...iconStroke} d="M5 20V10M12 20V4M19 20v-8" />
        </svg>
      ),
    },
    {
      id: 'settings',
      label: '设置',
      icon: (
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <circle {...iconStroke} cx="12" cy="12" r="3.2" />
          <path {...iconStroke} d="M12 3v2.2M12 18.8V21M4.2 7.5l1.9 1.1M17.9 15.4l1.9 1.1M4.2 16.5l1.9-1.1M17.9 8.6l1.9-1.1" />
        </svg>
      ),
    },
  ]
  return (
    <nav className="tabbar" aria-label="主导航">
      {items.map((it) => (
        <button key={it.id} className={tab === it.id ? 'active' : ''} aria-current={tab === it.id ? 'page' : undefined} onClick={() => onTab(it.id)}>
          {it.icon}
          <span>{it.label}</span>
        </button>
      ))}
    </nav>
  )
}
