import { useEffect, useRef, useState, type MouseEvent as ReactMouseEvent, type ReactNode } from 'react'
import { monthOf, todayStr } from './lib/date'
import { OverviewPage } from './pages/OverviewPage'
import { PendingPage } from './pages/PendingPage'
import { TransactionsPage } from './pages/TransactionsPage'
import { SettingsPage, type SettingsSub } from './pages/settings/SettingsPage'
import { IconBook, IconChart, IconGear, IconLedger, IconPlus, IconSearch } from './icons'
import { EmptyState } from './ui'

export type Route =
  | { name: 'transactions'; raw: string }
  | { name: 'pending'; raw: string }
  | { name: 'overview'; raw: string }
  | { name: 'settings'; sub: SettingsSub | null; raw: string }
  | { name: 'unknown'; raw: string }

export interface Nav {
  /** 站内跳转：会被未保存守卫拦截 */
  go(path: string): void
  /** 用户在守卫确认框选择"放弃修改"后调用，继续被拦截的那次跳转 */
  confirmPending(): void
  /** 注册离开守卫（返回 true = 可以离开）；返回 null 注销 */
  registerGuard(g: (() => boolean) | null): void
}

// hash 路由：有效站内路径可复制/刷新/前进/后退；未知路径落在 unknown 页
function parseHash(): Route {
  const h = window.location.hash.replace(/^#/, '')
  // 容忍粘贴进来带 query 的链接（#/transactions?x=1 → /transactions）
  const path = (h.startsWith('/') ? h : `/${h}`).split('?')[0]
  const raw = path
  if (raw === '/' || raw === '/transactions') return { name: 'transactions', raw }
  if (raw === '/transactions/pending') return { name: 'pending', raw }
  if (raw === '/overview') return { name: 'overview', raw }
  const m = /^\/settings(\/(wechat|model|categories|retention|status))?$/.exec(raw)
  if (m) return { name: 'settings', sub: (m[2] as SettingsSub) ?? null, raw }
  return { name: 'unknown', raw }
}

export default function App() {
  const [route, setRoute] = useState<Route>(parseHash)
  // 流水与概览共享当前选中月；首次打开/刷新以北京时间当前月为默认
  const [month, setMonth] = useState(monthOf(todayStr()))

  // 导航守卫：设置表单的返回、一级导航与浏览器后退共享
  const guardRef = useRef<(() => boolean) | null>(null)
  const pendingNavRef = useRef<string | null>(null)
  const viaPopRef = useRef(false)
  const prevRawRef = useRef(route.raw)
  const scrollMemRef = useRef(new Map<string, number>())
  const scrollIntentRef = useRef<'top' | 'restore'>('top')
  const firstRenderRef = useRef(true)

  // 识别"历史返回"（popstate）：恢复来源入口的滚动位置
  useEffect(() => {
    const onPop = () => {
      viaPopRef.current = true
    }
    window.addEventListener('popstate', onPop)
    return () => window.removeEventListener('popstate', onPop)
  }, [])

  useEffect(() => {
    const onHash = () => {
      const next = parseHash()
      const prevRaw = prevRawRef.current
      if (viaPopRef.current) scrollMemRef.current.set(prevRaw, window.scrollY)
      viaPopRef.current = false
      // 有未保存修改：URL 暂时还原，等用户在确认框里决定
      if (guardRef.current && !guardRef.current()) {
        pendingNavRef.current = next.raw
        history.replaceState(null, '', `#${prevRaw}`)
        return
      }
      pendingNavRef.current = null
      scrollIntentRef.current = prevRaw === next.raw ? 'top' : prevRaw.startsWith('/transactions') && next.raw.startsWith('/transactions') ? 'restore' : 'top'
      prevRawRef.current = next.raw
      setRoute(next)
    }
    window.addEventListener('hashchange', onHash)
    return () => window.removeEventListener('hashchange', onHash)
  }, [])

  // 切页后聚焦页面标题（首屏不抢焦点）
  useEffect(() => {
    if (firstRenderRef.current) {
      firstRenderRef.current = false
      return
    }
    requestAnimationFrame(() => {
      if (scrollIntentRef.current === 'restore') {
        window.scrollTo(0, scrollMemRef.current.get(route.raw) ?? 0)
      } else {
        window.scrollTo(0, 0)
      }
      document.querySelector<HTMLElement>('.page-title')?.focus()
    })
  }, [route.raw])

  const nav = useRef<Nav>({
    go(path: string) {
      window.location.hash = path
    },
    confirmPending() {
      const p = pendingNavRef.current
      pendingNavRef.current = null
      if (p) window.location.hash = p
    },
    registerGuard(g) {
      guardRef.current = g
    },
  }).current

  // 站内链接：保留中键/修饰键的原生行为（新标签页等）
  const linkTo = (path: string) => (e: ReactMouseEvent<HTMLAnchorElement>) => {
    if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return
    e.preventDefault()
    nav.go(path)
  }

  let content: ReactNode
  if (route.name === 'transactions') content = <TransactionsPage month={month} onMonth={setMonth} nav={nav} />
  else if (route.name === 'pending') content = <PendingPage />
  else if (route.name === 'overview') content = <OverviewPage month={month} onMonth={setMonth} />
  else if (route.name === 'settings') content = <SettingsPage sub={route.sub} nav={nav} />
  else
    content = (
      <div className="page">
        <h1 className="page-title" tabIndex={-1}>
          页面不存在
        </h1>
        <div className="panel section-gap">
          <EmptyState
            title="这个地址没有对应页面"
            hint="链接可能已过期，可以从流水页重新进入。"
            action={
              <a className="btn btn--soft" href="#/transactions" onClick={linkTo('/transactions')}>
                回到流水
              </a>
            }
          />
        </div>
      </div>
    )

  const activeTab = route.name === 'overview' ? 'overview' : route.name === 'settings' ? 'settings' : 'transactions'
  const onTransactions = route.name === 'transactions'

  return (
    <div className="app-shell">
      {/* 跳到主内容：阻止 hash 变化误触发路由 */}
      <a
        className="skip-link"
        href="#main-content"
        onClick={(e) => {
          e.preventDefault()
          document.getElementById('main-content')?.focus()
        }}
      >
        跳到主内容
      </a>
      <header className="appbar">
        <div className="appbar-inner">
          <a className="brand" href="#/transactions" onClick={linkTo('/transactions')}>
            <IconBook size={20} />
            TallyBook
          </a>
          <div className="appbar-spacer" />
          <nav className="appbar-nav" aria-label="主导航">
            <a
              className="appbar-link"
              href="#/transactions"
              aria-current={activeTab === 'transactions' ? 'page' : undefined}
              onClick={linkTo('/transactions')}
            >
              流水
            </a>
            <a
              className="appbar-link"
              href="#/overview"
              aria-current={activeTab === 'overview' ? 'page' : undefined}
              onClick={linkTo('/overview')}
            >
              概览
            </a>
            <a
              className="appbar-link"
              href="#/settings"
              aria-current={activeTab === 'settings' ? 'page' : undefined}
              onClick={linkTo('/settings')}
            >
              设置
            </a>
          </nav>
          {/* 手机端顶栏动作（图1）：搜索视觉锚点 + 记一笔；搜索钮仅装饰性入口，真搜索未实现 */}
          <button
            type="button"
            className="appbar-iconbtn"
            aria-hidden="true"
            tabIndex={-1}
            aria-label="搜索（即将上线）"
            onClick={(e) => e.preventDefault()}
          >
            <IconSearch size={19} />
          </button>
          <button
            type="button"
            className="appbar-iconbtn appbar-iconbtn--accent"
            aria-label="记一笔"
            onClick={() => nav.go('/transactions')}
            title="记一笔"
          >
            <IconPlus size={19} />
          </button>
        </div>
      </header>
      <main id="main-content" tabIndex={-1}>
        {content}
      </main>
      {/* 手机底部标签栏（图1/图2）：流水 / 概览 / 设置 */}
      <nav className="tabbar" aria-label="底部导航">
        <a
          className={`tab-item${onTransactions ? ' tab-item--link' : ''}`}
          href="#/transactions"
          aria-current={activeTab === 'transactions' ? 'page' : undefined}
          onClick={linkTo('/transactions')}
        >
          <IconLedger />
          流水
        </a>
        <a
          className="tab-item"
          href="#/overview"
          aria-current={activeTab === 'overview' ? 'page' : undefined}
          onClick={linkTo('/overview')}
        >
          <IconChart />
          概览
        </a>
        <a
          className="tab-item"
          href="#/settings"
          aria-current={activeTab === 'settings' ? 'page' : undefined}
          onClick={linkTo('/settings')}
        >
          <IconGear />
          设置
        </a>
      </nav>
    </div>
  )
}
