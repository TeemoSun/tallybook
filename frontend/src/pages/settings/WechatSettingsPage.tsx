// 微信连接：状态置顶 → 扫码绑定区（页内展开）→ 解绑（已连接时页尾独立操作区）。
// 绑定节奏：取码成功后短轮询（约 1.5s）；confirmed 后 15 秒内未连通转手动刷新。
import { useCallback, useEffect, useRef, useState } from 'react'
import type { Nav } from '../../App'
import { api } from '../../api'
import { beijingStamp } from '../../lib/date'
import type { BindStatus, Overview } from '../../types'
import { useConfirm, usePolling, type ConfirmFn } from '../../ui'
import { SettingsDetailLayout } from './SettingsIndex'

type ConnState = 'loading' | 'error' | Overview

function statusSummary(st: Overview | null): { label: string; cls: string } {
  if (!st?.wechat) return { label: '未连接', cls: 'chip' }
  if (st.wechat.need_rescan) return { label: '需要重新扫码', cls: 'chip chip--warn' }
  if (st.wechat.connected) return { label: '已连接', cls: 'chip chip--ok' }
  return { label: '未连接', cls: 'chip' }
}

// 绑定阶段文案（§3.2）
function phaseText(phase: string, reason?: string): string {
  switch (phase) {
    case 'waiting_scan':
      return '等待微信扫码'
    case 'scaned':
      return '已扫码，请在微信确认'
    case 'need_verifycode':
      return '请输入微信显示的验证码'
    case 'confirmed':
      return '扫码已确认，正在连接'
    case 'failed':
      return '绑定失败，请重新获取二维码'
    case 'expired':
      return '二维码已过期，请重新获取'
    default:
      return reason ? `状态：${reason}` : '正在获取状态…'
  }
}

export function WechatSettingsPage({ nav }: { nav: Nav }) {
  const { confirm, dialog } = useConfirm()
  const confirmRef = useRef<ConfirmFn>(confirm)
  confirmRef.current = confirm
  const [ov, setOv] = useState<Overview | null>(null)
  const [state, setState] = useState<ConnState>('loading')
  const [tick, setTick] = useState(0)

  const [bindOpen, setBindOpen] = useState(false)
  const [qrURL, setQrURL] = useState('')
  const [bindPhase, setBindPhase] = useState('')
  const [bindReason, setBindReason] = useState('')
  const [bindError, setBindError] = useState('')
  const [pin, setPin] = useState('')
  const [pinMsg, setPinMsg] = useState('')
  const [pinErr, setPinErr] = useState('')
  const [fetchingQr, setFetchingQr] = useState(false)
  const [postConfirmWait, setPostConfirmWait] = useState(false)
  const [postConfirmTimeout, setPostConfirmTimeout] = useState(false)
  const qrUrlRef = useRef('')
  const bindSessionRef = useRef(false)

  // 状态读取：详情页可见时约每 10 秒；扫码期间切到绑定节奏
  const refreshStatus = useCallback(async () => {
    try {
      const o = await api.overview()
      setOv(o)
      setState(o)
    } catch {
      setState('error')
    }
  }, [])

  useEffect(() => {
    void refreshStatus()
  }, [refreshStatus, tick])

  usePolling(refreshStatus, 10000, !bindOpen)

  // ObjectURL 生命周期：换码/关闭/卸载时释放
  const setQr = useCallback((next: string) => {
    if (qrUrlRef.current) URL.revokeObjectURL(qrUrlRef.current)
    qrUrlRef.current = next
    setQrURL(next)
  }, [])
  useEffect(
    () => () => {
      if (qrUrlRef.current) URL.revokeObjectURL(qrUrlRef.current)
    },
    [],
  )

  // 绑定快轮询：串行，响应后约 1.5 秒再发下一次
  usePolling(
    useCallback(async () => {
      try {
        const st: BindStatus = await api.wechatBindStatus()
        if (!bindSessionRef.current) return
        setBindPhase(st.phase)
        setBindReason(st.reason ?? '')
        if (st.phase === 'confirmed') {
          // 继续检查是否已连通；15 秒仍未连通转手动刷新
          setPostConfirmWait(true)
          const deadline = Date.now() + 15000
          const check = async () => {
            while (Date.now() < deadline) {
              try {
                const o = await api.overview()
                if (o.wechat?.connected) {
                  bindSessionRef.current = false
                  setBindOpen(false)
                  setPostConfirmWait(false)
                  setQr('')
                  setOv(o)
                  setState(o)
                  setTick((t) => t + 1)
                  return
                }
              } catch {
                /* 忽略瞬时错误 */
              }
              await new Promise((r) => setTimeout(r, 1500))
            }
            bindSessionRef.current = false
            setPostConfirmWait(false)
            setPostConfirmTimeout(true)
            setTick((t) => t + 1)
          }
          void check()
        }
        if (st.phase === 'failed' || st.phase === 'expired') {
          // 服务端明确报告失败/过期：撤下旧二维码，停在失败/过期区
          bindSessionRef.current = false
          setQr('')
        }
      } catch {
        /* 瞬时错误：下一轮继续 */
      }
    }, []),
    1500,
    bindOpen && bindPhase !== 'confirmed' && bindPhase !== 'failed' && bindPhase !== 'expired',
  )

  async function fetchQr() {
    if (fetchingQr) return // 取码请求进行时禁用重复操作
    setFetchingQr(true)
    setBindError('')
    setPinErr('')
    setPinMsg('')
    setPostConfirmTimeout(false)
    try {
      const blob = await api.wechatBindStart()
      setBindPhase('waiting_scan')
      setBindReason('')
      bindSessionRef.current = true
      setBindOpen(true)
      setQr(URL.createObjectURL(blob))
    } catch (e) {
      setBindError(e instanceof Error ? e.message : String(e))
      bindSessionRef.current = false
      setBindOpen(false)
    } finally {
      setFetchingQr(false)
    }
  }

  function closeBind() {
    bindSessionRef.current = false
    setBindOpen(false)
    setQr('')
    setBindPhase('')
    setBindReason('')
    setPin('')
    setPinMsg('')
    setPinErr('')
    setPostConfirmWait(false)
    setPostConfirmTimeout(false)
  }

  async function submitPin() {
    const code = pin.trim()
    if (!code) {
      setPinErr('请输入微信显示的验证码')
      return
    }
    setPinErr('')
    try {
      await api.wechatBindVerify(code)
      setPin('')
      setPinMsg('验证码已提交，等待确认')
    } catch (e) {
      setPinErr(e instanceof Error ? e.message : String(e))
    }
  }

  async function unbind() {
    const ok = await confirmRef.current({
      title: '解绑微信？',
      message: '解绑后将停止微信收发消息，需要重新扫码才能恢复。',
      confirmLabel: '解绑',
      danger: true,
    })
    if (!ok) return
    try {
      await api.wechatUnbind()
      setTick((t) => t + 1) // 操作成功后重新读取实际连接状态
    } catch {
      setTick((t) => t + 1) // 失败同样以重读结果为准，页内显示实际状态
    }
  }

  const summary = statusSummary(state === 'error' ? null : ov)
  const connected = state !== 'loading' && state !== 'error' && (state.wechat?.connected ?? false)
  const needRescan = state !== 'loading' && state !== 'error' && (state.wechat?.need_rescan ?? false)
  const lastEvent = state !== 'loading' && state !== 'error' ? state.last_event_at : null

  return (
    <SettingsDetailLayout title="微信连接" active="wechat" nav={nav}>
      {/* 1. 连接状态置顶 */}
      <section className="form-card" aria-label="连接状态">
        {state === 'loading' ? (
          <p className="form-status">正在读取…</p>
        ) : state === 'error' ? (
          <>
            <p className="form-status form-status--error">状态暂不可用</p>
            <div className="form-actions form-actions--start">
              <button type="button" className="link-btn" onClick={() => setTick((t) => t + 1)}>
                重试
              </button>
            </div>
          </>
        ) : (
          <>
            <p>
              <span className={`chip ${summary.cls}`}>{summary.label}</span>
            </p>
            {connected && (
              <p className="form-status">最后收消息：{beijingStamp(lastEvent) || '尚未收到微信消息'}</p>
            )}
            {!connected && !needRescan && <p className="form-status">尚未收到微信消息</p>}
            {needRescan && <p className="form-status">会话已过期，请重新扫码绑定。</p>}
            <div className="form-actions form-actions--start">
              {!connected && (
                <button type="button" className="btn btn--primary" onClick={() => void fetchQr()}>
                  {needRescan ? '重新扫码' : '扫码绑定'}
                </button>
              )}
              <a className="link-btn" href="#/settings/status">
                查看运行状态
              </a>
            </div>
          </>
        )}
      </section>

      {/* 2. 扫码绑定区（页内展开） */}
      {bindOpen && (
        <section className="form-card" aria-label="扫码绑定">
          <h2 className="form-title">扫码绑定</h2>
          <div className="qr-area">
            {qrURL && bindPhase !== 'failed' && bindPhase !== 'expired' && (
              <img className="qr-img" src={qrURL} alt="微信绑定二维码" />
            )}
            {(!qrURL || bindPhase === 'failed' || bindPhase === 'expired') && (
              <div className="qr-hint">
                {bindPhase === 'failed'
                  ? '绑定失败，请重新获取二维码。'
                  : bindPhase === 'expired'
                    ? '二维码已过期，请重新获取。'
                    : '正在获取二维码…'}
              </div>
            )}
            <p className="qr-hint">{phaseText(bindPhase, bindReason)}</p>
            {bindReason && (bindPhase === 'failed' || bindPhase === 'expired') && (
              <p className="qr-hint">原因：{bindReason}</p>
            )}
          </div>
          <p className="qr-hint" style={{ marginBottom: 12 }}>
            打开手机微信扫一扫；扫码后在微信里确认登录。二维码约 10 分钟内有效，过期请重新获取。
          </p>
          {bindPhase === 'need_verifycode' && (
            <form
              className="pin-row"
              onSubmit={(e) => {
                e.preventDefault()
                void submitPin()
              }}
            >
              <input
                className="input pin-input num"
                inputMode="text"
                autoComplete="off"
                spellCheck={false}
                placeholder="验证码"
                aria-label="微信绑定验证码"
                aria-describedby={pinErr ? 'wx-pin-err' : undefined}
                value={pin}
                onChange={(e) => {
                  setPin(e.target.value)
                  setPinErr('')
                }}
              />
              <button type="submit" className="btn btn--primary">
                提交
              </button>
            </form>
          )}
          {pinErr && (
            <p className="field-error" id="wx-pin-err" role="alert">
              {pinErr}
            </p>
          )}
          {pinMsg && (
            <p className="form-status form-status--ok" role="status">
              {pinMsg}
            </p>
          )}
          {postConfirmWait && (
            <p className="form-status" role="status">
              正在建立连接，请稍候…
            </p>
          )}
          {postConfirmTimeout && (
            <div className="callout callout--warn" role="alert">
              扫码已确认，但 15 秒内未检测到连接。可刷新状态或查看运行状态诊断。
            </div>
          )}
          <div className="form-actions form-actions--start">
            <button type="button" className="btn btn--outline" disabled={fetchingQr} onClick={() => void fetchQr()}>
              {fetchingQr ? '正在获取…' : '重新获取二维码'}
            </button>
            <button type="button" className="btn" onClick={closeBind}>
              关闭扫码界面
            </button>
          </div>
        </section>
      )}
      {bindError && (
        <div className="error-block" role="alert">
          取码失败：{bindError}
        </div>
      )}

      {/* 3. 已连接：解绑放页尾独立操作区 */}
      {connected && (
        <section className="form-card" aria-label="解绑微信">
          <h2 className="form-title">解绑微信</h2>
          <p className="form-status" style={{ marginBottom: 12 }}>
            解绑后微信收发消息停止，账本流水不受影响。重新扫码即可恢复。
          </p>
          <button type="button" className="btn btn--outline btn--danger" onClick={() => void unbind()}>
            解绑微信
          </button>
        </section>
      )}
      {dialog}
    </SettingsDetailLayout>
  )
}
