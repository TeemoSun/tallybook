// 运行状态：微信状态 / 消息队列 / 最近错误 三块面板。
// 队列三行 label / number 右对齐；只有有错误时显示技术详情。
import { useCallback, useEffect, useState } from 'react'
import type { Nav } from '../../App'
import { api } from '../../api'
import { beijingStamp } from '../../lib/date'
import type { Overview } from '../../types'
import { usePolling } from '../../ui'
import { SettingsDetailLayout, SettingsPanel } from './SettingsIndex'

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

  useEffect(() => {
    void refresh()
  }, [refresh])
  usePolling(refresh, 10000, true)

  const o = ov
  const assembled = o != null && !notAssembled(o)

  return (
    <SettingsDetailLayout title="运行状态" active="status" nav={nav}>
      {/* 微信状态 */}
      <SettingsPanel title="微信状态">
        {state === 'loading' && !o ? (
          <p className="form-status">正在读取…</p>
        ) : state === 'error' ? (
          <p className="form-status form-status--error" style={{ margin: 0 }}>
            状态暂不可用。
          </p>
        ) : !assembled ? (
          <p className="form-status" style={{ margin: 0 }}>
            微信渠道未装配（当前构建未启用微信通道）。
          </p>
        ) : (
          <>
            <p style={{ margin: '0 0 8px' }}>
              <span className={`chip ${o!.wechat!.connected ? '' : o!.wechat!.need_rescan ? 'chip--warn' : ''}`}>
                {o!.wechat!.connected ? '已连接' : o!.wechat!.need_rescan ? '需要重新扫码' : '未连接'}
              </span>
            </p>
            <p className="form-status" style={{ margin: 0 }}>
              最后收消息：{beijingStamp(o!.last_event_at) || '尚未收到微信消息'}
            </p>
            <div className="form-actions form-actions--start" style={{ marginBottom: 0 }}>
              <a className="link-btn" href="#/settings/wechat">
                管理微信连接
              </a>
            </div>
          </>
        )}
      </SettingsPanel>

      {/* 消息队列 */}
      <SettingsPanel title="消息队列">
        {assembled ? (
          <div className="stat-rows list-rows" style={{ margin: '-4px -20px' }}>
            <div className="list-row">
              <span className="row-main">
                <span className="row-title">等待处理的消息</span>
                <span className="row-sub">已接收、正在排队等待解析入账</span>
              </span>
              <span className="stat-number num">{o!.pending_events}</span>
            </div>
            <div className="list-row">
              <span className="row-main">
                <span className="row-title">待补全草稿</span>
                <span className="row-sub">解析不完整，等待补全</span>
              </span>
              <span className="stat-number num">{o!.pending_drafts}</span>
            </div>
            <div className="list-row">
              <span className="row-main">
                <span className="row-title">待发送回执</span>
                <span className="row-sub">已入账、等待发回微信的编号回执</span>
              </span>
              <span className="stat-number num">{o!.pending_replies}</span>
            </div>
          </div>
        ) : (
          <p className="form-status" style={{ margin: 0 }}>
            {state === 'error' ? '队列数据随状态一起不可用。' : '微信渠道未装配。'}
          </p>
        )}
        <div className="form-actions form-actions--start" style={{ marginTop: 12, marginBottom: 0 }}>
          <a className="link-btn" href="#/transactions/pending">
            处理草稿和失败消息
          </a>
        </div>
      </SettingsPanel>

      {/* 最近错误 */}
      <SettingsPanel title="最近错误">
        {assembled && o!.wechat!.last_error ? (
          <details>
            <summary className="form-status" style={{ cursor: 'pointer' }}>
              有错误记录（点开查看详情）
            </summary>
            <p className="row-sub" style={{ marginTop: 8, marginBottom: 0 }}>
              {o!.wechat!.last_error}
            </p>
          </details>
        ) : (
          <p className="form-status" style={{ margin: 0 }}>
            {state === 'error' ? '—' : assembled ? '暂无连接错误。' : '—'}
          </p>
        )}
        <p className="load-note" style={{ margin: '8px 0 0' }}>
          刷新时间：{refreshedAt || '—'}（页面可见时约每 10 秒自动刷新）
        </p>
      </SettingsPanel>
    </SettingsDetailLayout>
  )
}
