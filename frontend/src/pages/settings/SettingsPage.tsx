import { useCallback, useEffect, useRef, useState } from 'react'
import { api, yuanToCents } from '../../api'
import type { Category } from '../../types'
import { useSettingsGroup } from '../../hooks/useSettingsGroup'
import { FieldRow, Input, Row, Seg, Select, Switch, TopBar, useConfirm, useScrolledPast } from '../../ui'

// 待处理中心：草稿补全 + 失败消息重放（零丢失闭环的读侧）
function PendingCenter() {
  const [drafts, setDrafts] = useState<Awaited<ReturnType<typeof api.drafts>>['items']>([])
  const [failed, setFailed] = useState<Awaited<ReturnType<typeof api.failedEvents>>['items']>([])
  const [resolving, setResolving] = useState<number | null>(null)
  const [amount, setAmount] = useState('')
  const [note, setNote] = useState('')
  const [error, setError] = useState('')

  const reload = useCallback(async () => {
    try {
      const [d, f] = await Promise.all([api.drafts(), api.failedEvents()])
      setDrafts(d.items ?? [])
      setFailed(f.items ?? [])
    } catch {
      /* 静默：区块在下次轮询恢复 */
    }
  }, [])

  useEffect(() => {
    void reload()
    const t = setInterval(reload, 15000)
    return () => clearInterval(t)
  }, [reload])

  async function resolve(id: number) {
    setError('')
    const cents = yuanToCents(amount)
    if (!Number.isFinite(cents) || cents <= 0) {
      setError('请输入大于 0 的金额')
      return
    }
    try {
      await api.resolveDraft(id, { direction: 'expense', amount_cents: cents, note: note || undefined })
      setResolving(null)
      setAmount('')
      setNote('')
      await reload()
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    }
  }

  async function retry(id: number) {
    try {
      await api.retryEvent(id)
      await reload()
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    }
  }

  if (!drafts.length && !failed.length) return null

  return (
    <>
      <h2 className="section-title">待处理</h2>
      <div className="group">
        {drafts.map((g) => (
          <div className="row" key={`d-${g.id}`}>
            <div className="row-main">
              <div className="row-title"># {g.draft_no} 待补全</div>
              <div className="row-sub">{g.clarify || g.raw_text || g.text}</div>
              {resolving === g.id && (
                <div className="field-group" style={{ marginTop: 8 }}>
                  <div className="field-row">
                    <span className="field-label">金额（元）</span>
                    <div className="field-value">
                      <input
                        className="input num"
                        style={{ width: 120 }}
                        inputMode="decimal"
                        placeholder="0.00"
                        aria-label="补全金额"
                        value={amount}
                        onChange={(e) => setAmount(e.target.value)}
                      />
                    </div>
                  </div>
                  <div className="field-row">
                    <span className="field-label">备注</span>
                    <div className="field-value">
                      <input
                        className="input"
                        placeholder="可选"
                        aria-label="补全备注"
                        value={note}
                        onChange={(e) => setNote(e.target.value)}
                      />
                    </div>
                  </div>
                </div>
              )}
            </div>
            {resolving === g.id ? (
              <div style={{ display: 'grid', gap: 2 }}>
                <button className="btn-small" onClick={() => void resolve(g.id)}>
                  入账
                </button>
                <button className="btn-small" style={{ color: 'var(--on-surface-variant)' }} onClick={() => setResolving(null)}>
                  收起
                </button>
              </div>
            ) : (
              <button className="btn-small" onClick={() => setResolving(g.id)}>
                补全
              </button>
            )}
          </div>
        ))}
        {failed.map((f) => (
          <div className="row" key={`f-${f.id}`}>
            <div className="row-main">
              <div className="row-title">解析失败（已重试 {f.retries} 次）</div>
              <div className="row-sub">{f.text}</div>
              <div className="row-sub">{f.reason}</div>
            </div>
            <button className="btn-small" onClick={() => void retry(f.id)}>
              重试
            </button>
          </div>
        ))}
      </div>
      {error && (
        <div className="inline-error" role="alert">
          {error}
        </div>
      )}
    </>
  )
}

export function SettingsPage() {
  const titleRef = useRef<HTMLHeadingElement>(null)
  const solid = useScrolledPast(titleRef)
  const { confirm, dialog } = useConfirm()
  const [tryText, setTryText] = useState('')
  const [tryResult, setTryResult] = useState('')
  const [trying, setTrying] = useState(false)

  async function runTry() {
    setTrying(true)
    setTryResult('')
    try {
      const d = await api.parseTry(tryText)
      setTryResult(JSON.stringify(d, null, 1).replace(/\n\s*/g, ' '))
    } catch (e) {
      setTryResult(`错误：${e instanceof Error ? e.message : String(e)}`)
    } finally {
      setTrying(false)
    }
  }

  return (
    <div className="app">
      <TopBar title="设置" solid={solid} />
      <main className="page" id="main-content">
        <h1 className="large-title" ref={titleRef}>
          设置
        </h1>
        <PendingCenter />
        <RuntimeStatus />
        <LlmSettings />
        <WechatSettings confirm={confirm} />
        <CategorySettings confirm={confirm} />
        <RetentionSettings />
        <h2 className="section-title">解析试金石</h2>
        <div className="group" style={{ padding: '12px 16px' }}>
          <div className="field-row" style={{ padding: '8px 0' }}>
            <span className="field-label">解析裁决</span>
            <div className="field-value">
              <Input
                value={tryText}
                onChange={(e) => setTryText(e.target.value)}
                placeholder="如：昨天买了双鞋 329，支付宝"
                aria-label="试金文本"
              />
            </div>
          </div>
          <div className="row-sub" style={{ margin: '0 0 8px' }}>
            输入一句记账文本，查看解析裁决（不写库）
          </div>
          <button className="btn-primary" style={{ width: '100%' }} disabled={trying || !tryText.trim()} onClick={() => void runTry()}>
            {trying ? '解析中…' : '解析'}
          </button>
          {tryResult && (
            <div role="status" className="note" style={{ padding: '8px 0 0', wordBreak: 'break-all' }}>
              {tryResult}
            </div>
          )}
        </div>
        <p className="note" style={{ marginBottom: 24 }}>
          认证由反向代理负责；此页面无需登录。修改保存后立即生效。
        </p>
        {dialog}
      </main>
    </div>
  )
}

const llmKeys = [
  { key: 'llm.base_url', label: 'API 地址' },
  { key: 'llm.api_key', label: 'API Key' },
  { key: 'llm.model', label: '模型名' },
  { key: 'llm.effort', label: '思考强度' },
  { key: 'llm.timeout_ms', label: '超时（毫秒）' },
] as const

function LlmSettings() {
  const g = useSettingsGroup(llmKeys.map((k) => k.key))
  const [testing, setTesting] = useState(false)
  const [testResult, setTestResult] = useState('')

  async function runTest() {
    setTesting(true)
    setTestResult('')
    try {
      const r = await api.testLLM()
      if (r.ok) {
        setTestResult(`连接正常 ✓ ${r.latency_ms}ms，intent=${r.intent}，${r.items} 条`)
      } else {
        setTestResult(`失败：${r.error}`)
      }
    } catch (e) {
      setTestResult(`失败：${e instanceof Error ? e.message : String(e)}`)
    } finally {
      setTesting(false)
    }
  }

  return (
    <>
      <SettingsGroup title="模型解析" keys={llmKeys} g={g} />
      <div style={{ display: 'flex', gap: 8, alignItems: 'center', marginTop: -4, marginBottom: 8 }}>
        <button className="btn-link" disabled={testing} onClick={() => void runTest()}>
          {testing ? '测试中…' : '测试连接'}
        </button>
        {testResult && (
          <span role="status" style={{ fontSize: 12, lineHeight: '16px', color: 'var(--on-surface-variant)' }}>
            {testResult}
          </span>
        )}
      </div>
    </>
  )
}

// 运行状态区块（D15）：消费 /api/overview
function RuntimeStatus() {
  const [st, setSt] = useState<Awaited<ReturnType<typeof api.overview>> | null>(null)

  useEffect(() => {
    let stop = false
    async function tick() {
      try {
        const o = await api.overview()
        if (!stop) setSt(o)
      } catch {
        /* 忽略 */
      }
    }
    void tick()
    const t = setInterval(tick, 10000)
    return () => {
      stop = true
      clearInterval(t)
    }
  }, [])

  if (!st) return null
  const last = st.last_event_at ? new Date(st.last_event_at).toLocaleString('zh-CN') : '暂无'
  return (
    <div className="group" style={{ marginTop: 8 }}>
      <Row>
        <span className={`status-dot${st.wechat.connected ? ' ok' : ''}`} aria-hidden="true" />
        <div className="row-main">
          <div className="row-title">运行状态</div>
          <div className="row-sub">
            最后收消息 {last}，待处理事件 {st.pending_events}，待发回执 {st.pending_replies}
            {st.wechat.last_error ? `，${st.wechat.last_error}` : ''}
          </div>
        </div>
      </Row>
    </div>
  )
}

// 微信渠道：扫码绑定 + 连接状态
function WechatSettings({ confirm }: { confirm: ReturnType<typeof useConfirm>['confirm'] }) {
  const [status, setStatus] = useState<{ connected: boolean; need_rescan: boolean; last_error: string } | null>(null)
  const [binding, setBinding] = useState(false)
  const [qrURL, setQrURL] = useState('')
  const [bindPhase, setBindPhase] = useState('')
  const [bindReason, setBindReason] = useState('')
  const [pinNeeded, setPinNeeded] = useState(false)
  const [pin, setPin] = useState('')
  const [error, setError] = useState('')
  const qrUrlRef = useRef('')

  // 状态轮询：绑定中高频，平时低频
  useEffect(() => {
    let stop = false
    async function tick() {
      try {
        const st = await api.wechatBindStatus()
        if (stop) return
        setStatus({ connected: st.connected, need_rescan: st.need_rescan, last_error: st.last_error ?? '' })
        if (binding) {
          setBindPhase(st.phase)
          setBindReason(st.reason ?? '')
          if (st.phase === 'need_verifycode') setPinNeeded(true)
          // expired 是 QR 生命周期的一部分：后端自动换码，UI 提示重扫；终态只有 confirmed/failed
          if (st.phase === 'confirmed' || st.phase === 'failed') {
            setBinding(false)
            setQrURL('')
            setPinNeeded(false)
          }
        }
      } catch {
        /* 忽略瞬时错误 */
      }
    }
    void tick()
    const t = setInterval(tick, binding ? 1500 : 8000)
    return () => {
      stop = true
      clearInterval(t)
    }
  }, [binding])

  // ObjectURL 生命周期：换码/关闭/卸载时释放，避免累积泄漏
  function setQr(next: string) {
    if (qrUrlRef.current) URL.revokeObjectURL(qrUrlRef.current)
    qrUrlRef.current = next
    setQrURL(next)
  }
  useEffect(() => () => {
    if (qrUrlRef.current) URL.revokeObjectURL(qrUrlRef.current)
  }, [])

  async function startBind() {
    setError('')
    setBindPhase('')
    setBindReason('')
    setPinNeeded(false)
    setBinding(true)
    try {
      const blob = await api.wechatBindStart()
      setQr(URL.createObjectURL(blob))
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
      setBinding(false)
    }
  }

  async function submitPin() {
    if (!pin.trim()) return
    try {
      await api.wechatBindVerify(pin.trim())
      setPin('')
      setPinNeeded(false)
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    }
  }

  function closeBind() {
    setQr('')
    setBinding(false)
    setPinNeeded(false)
  }

  async function unbind() {
    const ok = await confirm({
      title: '解绑微信？',
      message: '解绑后微信收发将停止，需要重新扫码。',
      confirmLabel: '解绑',
      danger: true,
    })
    if (!ok) return
    try {
      await api.wechatUnbind()
      setStatus((s) => (s ? { ...s, connected: false, need_rescan: true } : s))
    } catch (e) {
      void confirm({ title: '解绑失败', message: e instanceof Error ? e.message : String(e), confirmLabel: '好', cancelLabel: null })
    }
  }

  const phaseText: Record<string, string> = {
    waiting_scan: '等待扫码…',
    scaned: '已扫码，请在手机上确认',
    need_verifycode: '请在手机上查看数字并输入',
    confirmed: '绑定成功 ✓',
    failed: '绑定失败',
    expired: '二维码已过期',
  }

  return (
    <>
      <h2 className="section-title">微信渠道</h2>
      <div className="group">
        <Row>
          <span className={`status-dot${status?.connected ? ' ok' : ''}`} aria-hidden="true" />
          <div className="row-main">
            <div className="row-title">{status?.connected ? '已连接' : '未连接'}</div>
            <div className="row-sub">
              {status?.need_rescan ? '会话已过期，请重新扫码' : status?.last_error || '扫码绑定你的微信个人号（官方 Bot 通道）'}
            </div>
          </div>
          {status?.connected ? (
            <button className="btn-small btn-small--danger" onClick={() => void unbind()}>
              解绑
            </button>
          ) : (
            <button className="btn-small" onClick={() => void startBind()}>
              扫码绑定
            </button>
          )}
        </Row>
      </div>
      {error && (
        <div className="inline-error" role="alert">
          {error}
        </div>
      )}
      {qrURL && (
        <div className="group" style={{ padding: 20, textAlign: 'center' }}>
          <img src={qrURL} alt="绑定二维码" style={{ width: 240, height: 240 }} />
          <div className="row-sub" style={{ marginTop: 10 }}>
            {phaseText[bindPhase] ?? '正在获取状态…'} {bindPhase === 'failed' ? bindReason : ''}
          </div>
          <div className="row-sub">打开手机微信扫一扫，确认登录{bindPhase === 'expired' ? '（二维码已过期，已自动换新，请重新扫描）' : ''}</div>
          {pinNeeded && (
            <div style={{ display: 'flex', gap: 8, justifyContent: 'center', marginTop: 12 }}>
              <input
                className="input"
                style={{ width: 140, textAlign: 'center' }}
                inputMode="numeric"
                maxLength={6}
                placeholder="6 位数字"
                aria-label="微信绑定验证码"
                spellCheck={false}
                value={pin}
                onChange={(e) => setPin(e.target.value)}
              />
              <button className="btn-primary" style={{ width: 'auto', padding: '0 18px' }} onClick={() => void submitPin()}>
                提交
              </button>
            </div>
          )}
          <button className="btn-link" style={{ marginTop: 8 }} onClick={closeBind}>
            {binding ? '取消' : '关闭'}
          </button>
        </div>
      )}
    </>
  )
}

const retentionKeys = [
  { key: 'retention.raw_days', label: '消息原文保留（天）' },
  { key: 'retention.reply_days', label: '回执记录保留（天）' },
] as const

function RetentionSettings() {
  const g = useSettingsGroup(retentionKeys.map((k) => k.key))
  return <SettingsGroup title="数据保留" keys={retentionKeys} g={g} note="到期后自动清理消息原文与回执记录；账本流水不受影响。" />
}

interface SettingsGroupState {
  values: Record<string, string>
  meta: Record<string, { secret: boolean; has_value: boolean; required: boolean }>
  setValue: (key: string, v: string) => void
  save: () => Promise<void>
  saving: boolean
  error: string
  saved: boolean
}

function SettingsGroup({
  title,
  keys,
  g,
  note,
}: {
  title: string
  keys: readonly { key: string; label: string }[]
  g: SettingsGroupState
  note?: string
}) {
  return (
    <>
      <h2 className="section-title">{title}</h2>
      <div className="group">
        {keys.map(({ key, label }) => {
          const m = g.meta[key]
          return (
            <FieldRow label={label} key={key}>
              {key === 'llm.effort' ? (
                <Select value={g.values[key] || 'low'} onChange={(v) => g.setValue(key, v)} ariaLabel={label}>
                  <option value="off">off（关闭思考）</option>
                  <option value="low">low</option>
                  <option value="medium">medium</option>
                  <option value="high">high</option>
                </Select>
              ) : (
                <Input
                  value={g.values[key]}
                  onChange={(e) => g.setValue(key, e.target.value)}
                  placeholder={m?.secret && m.has_value ? '••••' : '可选'}
                  aria-label={label}
                  autoComplete="off"
                  inputMode={key.endsWith('_ms') || key.includes('days') ? 'numeric' : undefined}
                />
              )}
            </FieldRow>
          )
        })}
        {g.error && <div className="inline-error">{g.error}</div>}
        <div className="form-footer" style={{ marginTop: 4 }}>
          <button className="btn-link" disabled={g.saving} onClick={() => void g.save()}>
            {g.saving ? '保存中…' : g.saved ? '已保存 ✓' : '保存修改'}
          </button>
        </div>
      </div>
      {note && <p className="note">{note}</p>}
    </>
  )
}

function CategorySettings({ confirm }: { confirm: ReturnType<typeof useConfirm>['confirm'] }) {
  const [cats, setCats] = useState<Category[]>([])
  const [name, setName] = useState('')
  const [direction, setDirection] = useState<'expense' | 'income'>('expense')
  const [error, setError] = useState('')

  const reload = useCallback(async () => {
    const d = await api.categories()
    setCats(d.items)
  }, [])

  useEffect(() => {
    void reload()
  }, [reload])

  async function add() {
    setError('')
    if (!name.trim()) return
    try {
      await api.createCategory(direction, name.trim())
      setName('')
      await reload()
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    }
  }

  async function toggle(c: Category) {
    try {
      await api.updateCategory(c.id, { enabled: !c.enabled })
      await reload()
    } catch (e) {
      void confirm({ title: '操作失败', message: e instanceof Error ? e.message : String(e), confirmLabel: '好', cancelLabel: null })
    }
  }

  async function remove(c: Category) {
    const ok = await confirm({
      title: `删除"${c.name}"？`,
      message: '已使用的分类请改用停用。',
      confirmLabel: '删除',
      danger: true,
    })
    if (!ok) return
    try {
      await api.deleteCategory(c.id)
      await reload()
    } catch (e) {
      void confirm({ title: '删除失败', message: e instanceof Error ? e.message : String(e), confirmLabel: '好', cancelLabel: null })
    }
  }

  return (
    <>
      <h2 className="section-title">分类</h2>
      <div className="group">
        {cats.map((c) => (
          <Row key={c.id}>
            <div className="row-main">
              <div className="row-title" style={{ opacity: c.enabled ? 1 : 0.45 }}>
                {c.name}
              </div>
              <div className="row-sub">{c.direction === 'expense' ? '支出' : '收入'}</div>
            </div>
            <Switch checked={c.enabled} onChange={() => void toggle(c)} label={`${c.enabled ? '停用' : '启用'}分类 ${c.name}`} />
            <button className="btn-small btn-small--danger" style={{ marginLeft: 4 }} onClick={() => void remove(c)}>
              删除
            </button>
          </Row>
        ))}
      </div>
      <div className="group" style={{ padding: '12px 16px' }}>
        <Seg
          value={direction}
          onChange={setDirection}
          options={[
            { value: 'expense', label: '支出分类' },
            { value: 'income', label: '收入分类' },
          ]}
          ariaLabel="新分类方向"
        />
        <div className="field-row" style={{ padding: '12px 0 4px' }}>
          <div className="field-value">
            <Input
              className="input input--plain"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="新分类名（1-20 字）"
              aria-label="新分类名"
              maxLength={20}
            />
          </div>
        </div>
        <button className="btn-primary" style={{ width: '100%' }} onClick={() => void add()}>
          添加分类
        </button>
        {error && (
          <div className="inline-error" role="alert">
            {error}
          </div>
        )}
      </div>
    </>
  )
}
