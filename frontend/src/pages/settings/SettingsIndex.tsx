// 设置目录：首页只负责找入口。手机单列；桌面左列微信记账、右列账本管理+系统。
// 微信摘要取 GET /api/overview（首页仅请求入口摘要）。
import { useEffect, useState } from 'react'
import type { Nav } from '../../App'
import { api } from '../../api'
import type { Overview } from '../../types'
import type { SettingsSub } from './SettingsPage'

export const SETTINGS_ENTRIES: { sub: SettingsSub; name: string; summary: string; group: string }[] = [
  { sub: 'wechat', name: '微信连接', summary: '', group: '微信记账' },
  { sub: 'model', name: '模型解析', summary: '配置模型，检查记账语句的解析结果', group: '微信记账' },
  { sub: 'categories', name: '流水分类', summary: '管理支出和收入分类', group: '账本管理' },
  { sub: 'retention', name: '消息保留', summary: '设置原文和回执的保留天数', group: '账本管理' },
  { sub: 'status', name: '运行状态', summary: '查看收消息时间与队列', group: '系统' },
]

export function WechatSummary() {
  const [ov, setOv] = useState<Overview | null>(null)
  const [state, setState] = useState<'loading' | 'ok' | 'error'>('loading')
  useEffect(() => {
    let stale = false
    api
      .overview()
      .then((o) => {
        if (stale) return
        setOv(o)
        setState('ok')
      })
      .catch(() => {
        if (!stale) setState('error')
      })
    return () => {
      stale = true
    }
  }, [])

  if (state === 'loading') return <span className="entry-summary">正在读取</span>
  if (state === 'error' || !ov?.wechat) return <span className="entry-summary">状态暂不可用</span>
  if (ov.wechat.need_rescan) return <span className="entry-summary">需要重新扫码</span>
  if (ov.wechat.connected) return <span className="entry-summary">已连接</span>
  return <span className="entry-summary">未连接</span>
}

export function SettingsIndex({ nav }: { nav: Nav }) {
  const link = (sub: SettingsSub) => `#/settings/${sub}`
  const onClick = (path: string) => (e: React.MouseEvent<HTMLAnchorElement>) => {
    if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return
    e.preventDefault()
    nav.go(path)
  }

  const groups: { title: string; entries: typeof SETTINGS_ENTRIES }[] = [
    { title: '微信记账', entries: SETTINGS_ENTRIES.filter((x) => x.group === '微信记账') },
    { title: '账本管理', entries: SETTINGS_ENTRIES.filter((x) => x.group === '账本管理') },
    { title: '系统', entries: SETTINGS_ENTRIES.filter((x) => x.group === '系统') },
  ]

  return (
    <div className="page page-narrow">
      <div className="page-head">
        <h1 className="page-title" tabIndex={-1}>
          设置
        </h1>
      </div>
      <div className="settings-grid">
        {groups.map((g) => (
          <section key={g.title} aria-label={g.title}>
            <h2 className="settings-group-title">{g.title}</h2>
            <div className="list-rows">
              {g.entries.map((entry) => (
                <a
                  key={entry.sub}
                  className="entry-card"
                  href={link(entry.sub)}
                  onClick={onClick(link(entry.sub))}
                >
                  <span className="entry-main">
                    <span className="entry-name">{entry.name}</span>
                    {entry.sub === 'wechat' ? (
                      <WechatSummary />
                    ) : (
                      <span className="entry-summary">{entry.summary}</span>
                    )}
                  </span>
                  <span className="entry-arrow" aria-hidden="true">
                    ›
                  </span>
                </a>
              ))}
            </div>
          </section>
        ))}
      </div>
    </div>
  )
}

// 供详情页复用的区块标题 + 目录（桌面 192px 目录列，手机横向目录）
export function SettingsDetailLayout({
  title,
  active,
  nav,
  children,
}: {
  title: string
  active: SettingsSub
  nav: Nav
  children: React.ReactNode
}) {
  const back = () => {
    nav.go('/settings')
  }
  const onClick = (path: string) => (e: React.MouseEvent<HTMLAnchorElement>) => {
    if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return
    e.preventDefault()
    nav.go(path)
  }
  return (
    <div className="page">
      <div className="back-row">
        <a className="back-link" href="#/settings" onClick={(e) => {
          if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return
          e.preventDefault()
          back()
        }}>
          ‹ 返回设置
        </a>
      </div>
      <h1 className="page-title" tabIndex={-1}>
        {title}
      </h1>
      <div className="detail-layout" style={{ marginTop: 24 }}>
        <nav className="toc" aria-label="设置目录">
          {SETTINGS_ENTRIES.map((entry) => (
            <a
              key={entry.sub}
              className="toc-link"
              href={`#/settings/${entry.sub}`}
              aria-current={entry.sub === active ? 'page' : undefined}
              onClick={onClick(`#/settings/${entry.sub}`)}
            >
              {entry.name}
            </a>
          ))}
        </nav>
        <div className="detail-content">{children}</div>
      </div>
    </div>
  )
}
