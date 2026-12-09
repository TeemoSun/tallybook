// 运行状态：微信连接与最后收消息 → 三行队列 → 失败消息入口 → 最近连接错误。
import { useCallback, useEffect, useState } from 'react'
import type { Nav } from '../../App'
import { api } from '../../api'
import { beijingStamp } from '../../lib/date'
import type { Overview } from '../../types'
import { usePolling } from '../../ui'
import { SettingsDetailLayout } from './SettingsIndex'

function notAssembled(o: Overview): boolean {
  return o.channel === 'not_assembled' || !o.wechat
}

export function StatusSettingsPage({ nav }: { nav: Nav }) {
  const [ov, setOv] = useState<Overview | null>(null)
  const [state, setState] = useState<'loading' | 'error' | 'ok'>('loading')
  const [refreshedAt, setRefreshedAt] = useState('')

  const refresh = useCallback(async () => {
    try {
      const o = await api.overview()
      setOv(o)
      setState('ok')
      setRefreshedAt(beijingStamp(new Date().toISOString()))
    } catch {
      setState('error')
    }
  }, [])

  // 首刷 + 可见时约每 10 秒（串行轮询，页面退出即停）
  useEffect(() => {
    void refresh()
  }, [refresh])
  usePolling(refresh, 10000, true)

  const o = ov
  const assembled = o != null && !notAssembled(o)

  return (
    <SettingsDetailLayout title="运行状态" active="status" nav={nav}>
      {state === 'loading' && !o && <p className="form-status">正在读取…</p>}
      {state === 'error' && (
        <div className="error-block" role="alert">
          状态暂不可用。
          <button type="button" className="link-btn" onClick={() => void refresh()}>
            重试
          </button>
        </div>
      )}

      {o && (
        <>
          <section className="form-card" aria-label="微信连接">
            <h2 className="form-title">微信连接</h2>
            {!assembled ? (
              <p className="form-status">微信渠道未装配（当前构建未启用微信通道）。</p>
            ) : (
              <>
                <p>
                  <span className={`chip ${o.wechat!.connected ? 'chip--ok' : o.wechat!.need_rescan ? 'chip--warn' : ''}`}>
                    {o.wechat!.connected ? '已连接' : o.wechat!.need_rescan ? '需要重新扫码' : '未连接'}
                  </span>
                </p>
                <p className="form-status">
                  最后收消息：{beijingStamp(o.last_event_at) || '尚未收到微信消息'}
                </p>
                <div className="form-actions form-actions--start">
                  <a className="link-btn" href="#/settings/wechat">
                    管理微信连接
                  </a>
                </div>
              </>
            )}
          </section>

          <section className="form-card" aria-label="队列">
            <h2 className="form-title">队列</h2>
            {assembled ? (
              <div className="list-rows">
                <div className="list-row">
                  <span className="row-main">
                    <span className="row-title">等待处理的消息</span>
                    <span className="row-sub">已接收、正在排队等待解析入账</span>
                  </span>
                  <span className="num">{o.pending_events}</span>
                </div>
                <div className="list-row">
                  <span className="row-main">
                    <span className="row-title">待补全草稿</span>
                    <span className="row-sub">解析不完整，等待你在聊天或待处理页补全</span>
                  </span>
                  <span className="num">{o.pending_drafts}</span>
                </div>
                <div className="list-row">
                  <span className="row-main">
                    <span className="row-title">待发送回执</span>
                    <span className="row-sub">已入账、等待发回微信的编号回执</span>
                  </span>
                  <span className="num">{o.pending_replies}</span>
                </div>
              </div>
            ) : (
              <p className="form-status">微信渠道未装配。</p>
            )}
            <div className="form-actions form-actions--start" style={{ marginTop: 12 }}>
              <a className="link-btn" href="#/transactions/pending">
                处理草稿和失败消息
              </a>
            </div>
          </section>

          <section className="form-card" aria-label="最近连接错误">
            <h2 className="form-title">最近连接错误</h2>
            {assembled && o.wechat!.last_error ? (
              <details>
                <summary style={{ cursor: 'pointer' }} className="form-status">
                  有错误记录（点开查看详情）
                </summary>
                <p className="row-sub" style={{ marginTop: 8 }}>
                  {o.wechat!.last_error}
                </p>
              </details>
            ) : (
              <p className="form-status">{assembled ? '暂无连接错误。' : '—'}</p>
            )}
            <p className="load-note">刷新时间：{refreshedAt || '—'}（页面可见时约每 10 秒自动刷新）</p>
          </section>
        </>
      )}
    </SettingsDetailLayout>
  )
}
