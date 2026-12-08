import { useEffect, useRef, type ReactNode } from 'react'

// iOS 分组列表行。可点击行用 role=button 的 div：行内可能包含子按钮，
// <button> 嵌套 <button> 是非法 HTML 且破坏辅助技术树。
export function Row({ children, onClick }: { children: ReactNode; onClick?: () => void }) {
  if (onClick) {
    return (
      <div
        className="row row--clickable"
        role="button"
        tabIndex={0}
        onClick={onClick}
        onKeyDown={(e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault()
            onClick()
          }
        }}
      >
        {children}
      </div>
    )
  }
  return <div className="row">{children}</div>
}

// 标准 select
export function Select({
  value,
  onChange,
  children,
  ariaLabel,
}: {
  value: string
  onChange: (v: string) => void
  children: React.ReactNode
  ariaLabel?: string
}) {
  return (
    <select className="select" value={value} onChange={(e) => onChange(e.target.value)} aria-label={ariaLabel}>
      {children}
    </select>
  )
}

// 标准输入
export function Input(props: React.InputHTMLAttributes<HTMLInputElement>) {
  return <input className={props.className ?? 'input'} {...props} />
}

// Bottom Sheet 容器：Esc 关闭、点击背景关闭、打开时锁背景滚动
export function Sheet({
  open,
  onClose,
  title,
  children,
}: {
  open: boolean
  onClose: () => void
  title: string
  children: ReactNode
}) {
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!open) return
    // 焦点管理：打开时移入弹层、Tab 循环封闭、关闭时归还触发元素（评审 C1）
    const prevFocus = document.activeElement as HTMLElement | null
    const sheet = ref.current
    sheet?.focus()
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        onClose()
        return
      }
      if (e.key === 'Tab' && sheet) {
        const focusables = sheet.querySelectorAll<HTMLElement>(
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
    return () => {
      document.removeEventListener('keydown', onKey)
      document.body.style.overflow = ''
      prevFocus?.focus()
    }
  }, [open, onClose])

  if (!open) return null
  return (
    <div className="sheet-backdrop" onClick={(e) => e.target === e.currentTarget && onClose()}>
      <div className="sheet" role="dialog" aria-modal="true" aria-label={title} tabIndex={-1} ref={ref}>
        <div className="sheet-grabber" />
        <div className="sheet-header">
          <button className="sheet-cancel" onClick={onClose}>
            取消
          </button>
          <div className="sheet-title">{title}</div>
          {/* 右侧占位保持标题居中 */}
          <span style={{ width: 44 }} />
        </div>
        {children}
      </div>
    </div>
  )
}

// 底部标签栏（自绘 SVG 图标：列表 / 图表 / 齿轮）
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
        <button key={it.id} className={tab === it.id ? 'active' : ''} onClick={() => onTab(it.id)}>
          {it.icon}
          <span>{it.label}</span>
        </button>
      ))}
    </nav>
  )
}
