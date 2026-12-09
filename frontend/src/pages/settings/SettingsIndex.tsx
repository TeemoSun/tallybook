// 设置目录：三组卡片（微信记账 2 / 账本管理 2 / 系统 1），组标签在卡片外上方。
// 行＝图标 + 名称 + 说明/状态 + ›。微信摘要取 GET /api/overview。
import { useEffect, useState } from 'react'
import type { Nav } from '../../App'
import { api } from '../../api'
import type { Overview } from '../../types'
import { IconChevronRight, IconLink, IconCube, IconLayers, IconClock, IconPulse } from '../../icons'
import type { ComponentType } from 'react'
import type { SettingsSub } from './SettingsPage'

export const SETTINGS_ENTRIES: { sub: SettingsSub; name: string; summary: string; group: string }[] = [
  { sub: 'wechat', name: '微信连接', summary: '', group: '微信记账' },
  { sub: 'model', name: '模型解析', summary: '配置模型，检查记账语句的解析结果', group: '微信记账' },
  { sub: 'categories', name: '流水分类', summary: '管理支出和收入分类', group: '账本管理' },
  { sub: 'retention', name: '消息保留', summary: '设置原文和回执的保留天数', group: '账本管理' },
  { sub: 'status', name: '运行状态', summary: '查看收消息时间与队列', group: '系统' },
]

/* 设置入口图标：图标语言与分类块一致（hue 走设置专属映射） */
function settingIconOf(sub: SettingsSub): { Cmp: ComponentType<{ size?: number }>; hue: string } | null {
  switch (sub) {
    case 'wechat':
      return { Cmp: IconLink, hue: 'cat-hue--comm' }
    case 'model':
      return { Cmp: IconCube, hue: 'cat-hue--shopping' }
    case 'categories':
      return { Cmp: IconLayers, hue: 'cat-hue--home' }
    case 'retention':
      return { Cmp: IconClock, hue: 'cat-hue--daily' }
    case 'status':
      return { Cmp: IconPulse, hue: 'cat-hue--transfer' }
  }
}

function WechatSummary() {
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
  if (ov.wechat.need_rescan) return <span className="entry-summary chip--warn">需要重新扫码</span>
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
    <div className="page">
      <div className="page-head">
        <h1 className="page-title" tabIndex={-1}>
          设置
        </h1>
      </div>
      <div className="settings-index">
        {groups.map((g) => (
          <section className="settings-group" key={g.title} aria-label={g.title}>
            <h2 className="settings-group-title">{g.title}</h2>
            <div className="panel">
              <div className="entry-list">
                {g.entries.map((entry) => {
                  const icon = settingIconOf(entry.sub)
                  return (
                    <a key={entry.sub} className="entry-card" href={link(entry.sub)} onClick={onClick(link(entry.sub))}>
                      {icon && (
                        <span className={`cat-icon cat-icon--sq cat-hue ${icon.hue}`}>
                          {icon.Cmp ? <icon.Cmp size={16} /> : null}
                        </span>
                      )}
                      <span className="row-main">
                        <span className="entry-name">{entry.name}</span>
                        {entry.sub === 'wechat' ? (
                          <WechatSummary />
                        ) : (
                          <span className="entry-summary">{entry.summary}</span>
                        )}
                      </span>
                      <span className="entry-arrow" aria-hidden="true">
                        <IconChevronRight size={16} />
                      </span>
                    </a>
                  )
                })}
              </div>
            </div>
          </section>
        ))}
      </div>
    </div>
  )
}

/* ---------------- 详情布局 ---------------- */

/**
 * <1024px：返回设置 + 当前页标题（无横滚目录）。
 * ≥1024px：192px 子目录 + 28px 列距 + 最大 640px 正文，顶边对齐。
 */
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
  const onClick = (path: string) => (e: React.MouseEvent<HTMLAnchorElement>) => {
    if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return
    e.preventDefault()
    nav.go(path)
  }
  return (
    <div className="page">
      <div className="back-row">
        <a className="back-link" href="#/settings" onClick={onClick('#/settings')}>
          ‹ 返回设置
        </a>
      </div>
      <div className="page-head">
        <h1 className="page-title" tabIndex={-1}>
          {title}
        </h1>
      </div>
      <div className="detail-layout">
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

/** 卡片：标题栏（细下缘）+ 内容 */
export function SettingsPanel({
  title,
  side,
  children,
  label,
}: {
  title: string
  side?: React.ReactNode
  children: React.ReactNode
  label?: string
}) {
  return (
    <section className="panel" aria-label={label ?? title}>
      <div className="panel-head">
        <h2 className="panel-title">{title}</h2>
        {side && <div className="panel-head-side">{side}</div>}
      </div>
      <div className="panel-body">{children}</div>
    </section>
  )
}
