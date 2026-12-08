import { useCallback, useEffect, useState } from 'react'
import { api, yuanToCents } from '../../api'
import type { Category } from '../../types'
import { useSettingsGroup } from '../../hooks/useSettingsGroup'
import { Input, Row, Select } from '../../ui'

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
      window.alert(e instanceof Error ? e.message : String(e))
    }
  }

  if (!drafts.length && !failed.length) return null

  return (
    <>
      <h2 style={{ fontSize: 17, fontWeight: 600, margin: '6px 2px 10px' }}>待处理</h2>
      <div className="group">
        {drafts.map((g) => (
          <div className="row" key={`d-${g.id}`}>
            <div className="row-main">
              <div className="row-title">#{'D'}{g.draft_no} 待补全</div>
              <div className="row-sub">{g.clarify || g.raw_text || g.text}</div>
              {resolving === g.id && (
                <div style={{ display: 'flex', gap: 8, marginTop: 8 }}>
                  <input
                    className="input num"
                    style={{ width: 120 }}
                    inputMode="decimal"
                    placeholder="金额"
                    aria-label="补全金额"
                    value={amount}
                    onChange={(e) => setAmount(e.target.value)}
                  />
                  <input
                    className="input"
                    style={{ flex: 1 }}
                    placeholder="备注（可选）"
                    aria-label="补全备注"
                    value={note}
                    onChange={(e) => setNote(e.target.value)}
                  />
                  <button className="primary-btn" style={{ width: 'auto', padding: '0 14px', marginTop: 0 }} onClick={() => void resolve(g.id)}>
                    入账
                  </button>
                </div>
              )}
            </div>
            {resolving === g.id ? (
              <button style={{ color: 'var(--label-secondary)', fontSize: 14, minHeight: 44 }} onClick={() => setResolving(null)}>
                收起
              </button>
            ) : (
              <button style={{ color: 'var(--blue-text)', fontSize: 14, minHeight: 44 }} onClick={() => setResolving(g.id)}>
                补全
              </button>
            )}
          </div>
        ))}
        {failed.map((f) => (
          <div className="row" key={`f-${f.id}`}>
            <div className="row-main">
              <div className="row-title" style={{ color: 'var(--red-text)' }}>解析失败（已重试 {f.retries} 次）</div>
              <div className="row-sub">{f.text}</div>
              <div className="row-sub">{f.reason}</div>
            </div>
            <button style={{ color: 'var(--blue-text)', fontSize: 14, minHeight: 44 }} onClick={() => void retry(f.id)}>
              重试
            </button>
          </div>
        ))}
      </div>
      {error && <div className="inline-error" role="alert">{error}</div>}
    </>
  )
}


export function SettingsPage() {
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
    <main className="page">
      <h1 className="large-title">设置</h1>
      <PendingCenter />
      <RuntimeStatus />
      <LlmSettings />
      <WechatSettings />
      <CategorySettings />
      <RetentionSettings />
      <h2 style={{ fontSize: 17, fontWeight: 600, margin: '6px 2px 10px' }}>解析试金石</h2>
      <div className="group" style={{ padding: '12px 16px' }}>
        <div className="field">
          <div className="field-label">输入一句记账文本，查看解析裁决（不写库）</div>
          <div style={{ display: 'flex', gap: 8 }}>
            <Input
              value={tryText}
              onChange={(e) => setTryText(e.target.value)}
              placeholder="如：昨天买了双鞋 329，支付宝"
            />
            <button
              className="primary-btn"
              style={{ width: 'auto', padding: '0 20px', marginTop: 0 }}
              disabled={trying || !tryText.trim()}
              onClick={() => void runTry()}
            >
              {trying ? '…' : '解析'}
            </button>
          </div>
        </div>
        {tryResult && <div role="status" className="note" style={{ padding: 0, wordBreak: 'break-all' }}>{tryResult}</div>}
      </div>
      <p className="note" style={{ marginBottom: 24 }}>
        认证由反向代理负责；此页面无需登录。修改保存后立即生效。
      </p>
    </main>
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
      <div style={{ display: 'flex', gap: 10, margin: '-10px 2px 18px' }}>
        <button
          style={{ color: 'var(--blue-text)', fontSize: 15, minHeight: 44 }}
          disabled={testing}
          onClick={() => void runTest()}
        >
          {testing ? '测试中…' : '测试连接'}
        </button>
        {testResult && <span role="status" style={{ fontSize: 13, color: 'var(--label-secondary)', alignSelf: 'center' }}>{testResult}</span>}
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
    <div className="group">
      <Row>
        <span className="status-dot" style={{ background: st.wechat.connected ? 'var(--green)' : 'var(--label-tertiary)' }} />
        <div className="row-main">
          <div className="row-title">运行状态</div>
          <div className="row-sub">
            最后收消息 {last} · 待处理事件 {st.pending_events} · 待发回执 {st.pending_replies}
            {st.wechat.last_error ? ` · ${st.wechat.last_error}` : ''}
          </div>
        </div>
      </Row>
    </div>
  )
}

// 微信渠道：扫码绑定 + 连接状态
function WechatSettings() {
  const [status, setStatus] = useState<{ connected: boolean; need_rescan: boolean; last_error: string } | null>(null)
  const [binding, setBinding] = useState(false)
  const [qrURL, setQrURL] = useState('')
  const [bindPhase, setBindPhase] = useState('')
  const [bindReason, setBindReason] = useState('')
  const [pinNeeded, setPinNeeded] = useState(false)
  const [pin, setPin] = useState('')
  const [error, setError] = useState('')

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

  async function startBind() {
    setError('')
    setBindPhase('')
    setBindReason('')
    setPinNeeded(false)
    setBinding(true)
    try {
      const blob = await api.wechatBindStart()
      setQrURL(URL.createObjectURL(blob))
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
    setQrURL('')
    setBinding(false)
    setPinNeeded(false)
  }

  async function unbind() {
    if (!window.confirm('解绑后微信收发将停止，需要重新扫码。确认解绑？')) return
    try {
      await api.wechatUnbind()
      setStatus((s) => (s ? { ...s, connected: false, need_rescan: true } : s))
    } catch (e) {
      window.alert(e instanceof Error ? e.message : String(e))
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
      <h2 style={{ fontSize: 17, fontWeight: 600, margin: '6px 2px 10px' }}>微信渠道</h2>
      <div className="group">
        <Row>
          <span className="status-dot" style={{ background: status?.connected ? 'var(--green)' : 'var(--label-tertiary)' }} />
          <div className="row-main">
            <div className="row-title">{status?.connected ? '已连接' : '未连接'}</div>
            <div className="row-sub">
              {status?.need_rescan
                ? '会话已过期，请重新扫码'
                : status?.last_error || '扫码绑定你的微信个人号（官方 Bot 通道）'}
            </div>
          </div>
          {status?.connected ? (
            <button className="danger" style={{ color: 'var(--red-text)', fontSize: 14, minHeight: 44 }} onClick={() => void unbind()}>
              解绑
            </button>
          ) : (
            <button style={{ color: 'var(--blue-text)', fontSize: 15, minHeight: 44 }} onClick={() => void startBind()}>
              扫码绑定
            </button>
          )}
        </Row>
      </div>
      {error && <div className="inline-error" style={{ margin: '0 2px 12px' }}>{error}</div>}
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
              <button className="primary-btn" style={{ width: 'auto', padding: '0 18px', marginTop: 0 }} onClick={() => void submitPin()}>
                提交
              </button>
            </div>
          )}
          <button style={{ color: 'var(--blue-text)', fontSize: 14, minHeight: 44, marginTop: 8 }} onClick={closeBind}>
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
      <h2 style={{ fontSize: 17, fontWeight: 600, margin: '6px 2px 10px' }}>{title}</h2>
      <div className="group" style={{ padding: '12px 16px 4px' }}>
        {keys.map(({ key, label }) => {
          const m = g.meta[key]
          return (
            <div className="field" key={key}>
              <div className="field-label">
                {label}
                {m?.secret && m.has_value ? '（已设置，留空保持不变）' : ''}
              </div>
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
                  placeholder={m?.secret && m.has_value ? '••••' : ''}
                  autoComplete="off"
                  inputMode={key.endsWith('_ms') || key.includes('days') ? 'numeric' : undefined}
                />
              )}
            </div>
          )
        })}
        {g.error && <div className="inline-error">{g.error}</div>}
        <button className="primary-btn" disabled={g.saving} onClick={() => void g.save()} style={{ marginBottom: 12 }}>
          {g.saving ? '保存中…' : g.saved ? '已保存 ✓' : '保存'}
        </button>
      </div>
      {note && <p className="note">{note}</p>}
    </>
  )
}

function CategorySettings() {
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
      window.alert(e instanceof Error ? e.message : String(e))
    }
  }

  async function remove(c: Category) {
    if (!window.confirm(`删除分类"${c.name}"？已使用的分类请改用停用。`)) return
    try {
      await api.deleteCategory(c.id)
      await reload()
    } catch (e) {
      window.alert(e instanceof Error ? e.message : String(e))
    }
  }

  return (
    <>
      <h2 style={{ fontSize: 17, fontWeight: 600, margin: '6px 2px 10px' }}>分类</h2>
      <div className="group">
        {cats.map((c) => (
          <Row key={c.id}>
            <span className="status-dot" style={{ background: c.enabled ? 'var(--green)' : 'var(--label-tertiary)' }} />
            <div className="row-main">
              <div className="row-title" style={{ opacity: c.enabled ? 1 : 0.45 }}>
                {c.name}
              </div>
              <div className="row-sub">{c.direction === 'expense' ? '支出' : '收入'}</div>
            </div>
            <button style={{ color: 'var(--blue-text)', fontSize: 14, minHeight: 44 }} onClick={() => void toggle(c)}>
              {c.enabled ? '停用' : '启用'}
            </button>
            <button className="danger" style={{ color: 'var(--red-text)', fontSize: 14, minHeight: 44 }} onClick={() => void remove(c)}>
              删除
            </button>
          </Row>
        ))}
      </div>
      <div className="group" style={{ padding: '12px 16px' }}>
        <div className="field">
          <div className="seg" role="tablist" aria-label="新分类方向">
            <button className={direction === 'expense' ? 'active' : ''} onClick={() => setDirection('expense')}>
              支出分类
            </button>
            <button className={direction === 'income' ? 'active' : ''} onClick={() => setDirection('income')}>
              收入分类
            </button>
          </div>
        </div>
        <div className="field" style={{ display: 'flex', gap: 8 }}>
          <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="新分类名（1-20 字）" maxLength={20} />
          <button className="primary-btn" style={{ width: 'auto', padding: '0 20px', marginTop: 0 }} onClick={() => void add()}>
            添加
          </button>
        </div>
        {error && <div className="inline-error">{error}</div>}
      </div>
    </>
  )
}
