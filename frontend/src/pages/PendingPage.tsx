// 待处理页：待补全草稿与失败消息两组，各自取数、各自重试、各自空态。
import { useCallback, useEffect, useRef, useState } from 'react'
import { api } from '../api'
import { beijingStamp } from '../lib/date'
import { centsToYuan, yuanFieldError, yuanToCents } from '../lib/money'
import type { Direction, FailedEvent, PendingDraft } from '../types'
import { EmptyState, ErrorBlock, LoadingRow, useConfirm } from '../ui'

const DRAFTS_MAX = 100
const FAILED_MAX = 50

type LoadState = 'loading' | 'ok' | 'error'

function SectionCard({
  title,
  state,
  error,
  onRetry,
  children,
}: {
  title: string
  state: LoadState
  error: string
  onRetry: () => void
  children: React.ReactNode
}) {
  return (
    <section>
      <h2 className="section-title">{title}</h2>
      {state === 'loading' && <LoadingRow label="正在读取…" />}
      {state === 'error' && <ErrorBlock message={`读取失败：${error}`} onRetry={onRetry} />}
      {state === 'ok' && children}
    </section>
  )
}

export function PendingPage() {
  const { confirm, dialog } = useConfirm()

  const [drafts, setDrafts] = useState<PendingDraft[]>([])
  const [draftsState, setDraftsState] = useState<LoadState>('loading')
  const [draftsError, setDraftsError] = useState('')
  const [failed, setFailed] = useState<FailedEvent[]>([])
  const [failedState, setFailedState] = useState<LoadState>('loading')
  const [failedError, setFailedError] = useState('')

  // 草稿补全：围绕同一草稿 ID 的单表单，禁止并发提交
  const [resolvingId, setResolvingId] = useState<number | null>(null)
  const [direction, setDirection] = useState<Direction | ''>('')
  const [amount, setAmount] = useState('')
  const [note, setNote] = useState('')
  const [amountErr, setAmountErr] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [resolveMsg, setResolveMsg] = useState<{ ok: boolean; text: string } | null>(null)
  // 提交期间的目标草稿：服务端消失则停止提交
  const resolvingIdRef = useRef<number | null>(null)
  resolvingIdRef.current = resolvingId

  const loadDrafts = useCallback(async () => {
    try {
      const d = await api.drafts()
      setDrafts(d)
      setDraftsState('ok')
      setDraftsError('')
    } catch (e) {
      setDraftsState('error')
      setDraftsError(e instanceof Error ? e.message : String(e))
    }
  }, [])

  const loadFailed = useCallback(async () => {
    try {
      const d = await api.failedEvents()
      setFailed(d)
      setFailedState('ok')
      setFailedError('')
    } catch (e) {
      setFailedState('error')
      setFailedError(e instanceof Error ? e.message : String(e))
    }
  }, [])

  // 首刷 + 页面可见时约每 15 秒刷新（串行轮询，卸载即停）
  useEffect(() => {
    void loadDrafts()
    void loadFailed()
    let stopped = false
    let timer: number | undefined
    const tick = async () => {
      await Promise.allSettled([loadDrafts(), loadFailed()])
      if (!stopped) timer = window.setTimeout(() => void tick(), 15000)
    }
    timer = window.setTimeout(() => void tick(), 15000)
    return () => {
      stopped = true
      if (timer !== undefined) window.clearTimeout(timer)
    }
  }, [loadDrafts, loadFailed])

  function openResolve(g: PendingDraft) {
    setResolveMsg(null)
    setResolvingId(g.id)
    setDirection('') // 缺乏明确方向时保持未选择
    setAmount('')
    setNote('')
    setAmountErr('')
  }

  async function submitResolve(g: PendingDraft) {
    if (submitting) return // 单页禁止并发提交
    const err = yuanFieldError(amount)
    if (err) {
      setAmountErr(err)
      return
    }
    if (!direction) {
      setResolveMsg({ ok: false, text: '请先选择支出或收入。' })
      return
    }
    // 目标草稿已从服务端消失（另一会话已处理）→ 停止提交
    const fresh = (await api.drafts().catch(() => null))?.find((d) => d.id === g.id)
    if (!fresh) {
      setResolvingId(null)
      setResolveMsg({ ok: false, text: `草稿 #D${g.draft_no} 已不在待补全列表，请核对后再操作。` })
      void loadDrafts()
      return
    }
    setSubmitting(true)
    try {
      const tx = await api.resolveDraft(g.id, {
        direction,
        amount_cents: yuanToCents(amount),
        note: note || undefined,
      })
      setResolvingId(null)
      setResolveMsg({ ok: true, text: `已入账，流水编号 #${tx.seq}。` })
      void loadDrafts()
    } catch (e) {
      // 结果未知（网络层失败）时先刷新草稿与流水核对
      const msg = e instanceof Error ? e.message : String(e)
      setResolveMsg({ ok: false, text: `补全失败：${msg}。已刷新草稿列表，请核对后重试。` })
      void loadDrafts()
    } finally {
      setSubmitting(false)
    }
  }

  async function cancelOne(g: PendingDraft) {
    const ok = await confirm({
      title: `放弃草稿 #D${g.draft_no}？`,
      message: '放弃后这条消息不再出现在待补全列表。',
      confirmLabel: '放弃',
      danger: true,
    })
    if (!ok) return
    try {
      await api.cancelDraft(g.id)
      if (resolvingIdRef.current === g.id) setResolvingId(null)
      void loadDrafts()
    } catch (e) {
      void confirm({
        title: '操作失败',
        message: e instanceof Error ? e.message : String(e),
        confirmLabel: '好',
        cancelLabel: null,
      })
    }
  }

  async function retryOne(f: FailedEvent): Promise<boolean> {
    try {
      await api.retryEvent(f.id)
      return true
    } catch (e) {
      void confirm({
        title: '重新处理失败',
        message: e instanceof Error ? e.message : String(e),
        confirmLabel: '好',
        cancelLabel: null,
      })
      return false
    }
  }

  const draftsFull = drafts.length >= DRAFTS_MAX
  const failedFull = failed.length >= FAILED_MAX

  return (
    <div className="page page-narrow">
      <div className="back-row">
        <a className="back-link" href="#/transactions">
          ‹ 返回流水
        </a>
      </div>
      <div className="page-head">
        <div>
          <h1 className="page-title" tabIndex={-1}>
            待处理
          </h1>
          <p className="page-sub">微信消息里需要补全或重试的内容。队列由后台自动处理，这里处理需要人工决定的部分。</p>
        </div>
      </div>

      {resolveMsg && (
        <div className={`callout ${resolveMsg.ok ? 'callout--info' : 'callout--warn'}`} role="status">
          {resolveMsg.text}
        </div>
      )}

      <SectionCard title="待补全" state={draftsState} error={draftsError} onRetry={() => void loadDrafts()}>
        {drafts.length === 0 ? (
          <EmptyState title="没有待补全的草稿" hint="微信消息解析不完整时会出现在这里。" />
        ) : (
          <div className="list-rows">
            {drafts.map((g) => (
              <div className="list-row" key={g.id} style={{ alignItems: 'flex-start' }}>
                <div className="row-main">
                  <div className="row-title num">#D{g.draft_no} 待补全</div>
                  {g.clarify && <div className="row-sub">{g.clarify}</div>}
                  <div className="row-sub">
                    {g.raw_text ? (
                      <>
                        原文：{g.raw_text}
                        {g.text && g.text !== g.raw_text ? '' : ''}
                      </>
                    ) : (
                      '原文已按保留期清理，以下为解析摘要。'
                    )}
                  </div>
                  {resolvingId === g.id && (
                    <form
                      style={{ marginTop: 12, display: 'grid', gap: 12, maxWidth: 420 }}
                      onSubmit={(e) => {
                        e.preventDefault()
                        void submitResolve(g)
                      }}
                    >
                      <div className="field">
                        <span className="field-label">方向</span>
                        <div style={{ display: 'flex', gap: 8 }}>
                          {(
                            [
                              { v: 'expense', label: '支出' },
                              { v: 'income', label: '收入' },
                            ] as { v: Direction; label: string }[]
                          ).map((o) => (
                            <button
                              key={o.v}
                              type="button"
                              className={`btn ${direction === o.v ? 'btn--primary' : 'btn--outline'}`}
                              aria-pressed={direction === o.v}
                              onClick={() => setDirection(o.v)}
                            >
                              {o.label}
                            </button>
                          ))}
                        </div>
                      </div>
                      <div className="field">
                        <label className="field-label" htmlFor={`d-amount-${g.id}`}>
                          金额（元）
                        </label>
                        <input
                          id={`d-amount-${g.id}`}
                          className="input num"
                          inputMode="decimal"
                          autoComplete="off"
                          placeholder="0.00"
                          value={amount}
                          aria-invalid={amountErr ? true : undefined}
                          aria-describedby={amountErr ? `d-amount-${g.id}-err` : undefined}
                          onChange={(e) => {
                            setAmount(e.target.value)
                            setAmountErr('')
                          }}
                        />
                        {amountErr && (
                          <p className="field-error" id={`d-amount-${g.id}-err`} role="alert">
                            {amountErr}
                          </p>
                        )}
                      </div>
                      <div className="field">
                        <label className="field-label" htmlFor={`d-note-${g.id}`}>
                          备注（可选）
                        </label>
                        <input
                          id={`d-note-${g.id}`}
                          className="input"
                          autoComplete="off"
                          value={note}
                          onChange={(e) => setNote(e.target.value)}
                        />
                      </div>
                      {direction && yuanFieldError(amount) === '' && amount && (
                        <p className="meta-line num">
                          将按{direction === 'expense' ? '支出' : '收入'} {centsToYuan(yuanToCents(amount))} 元入账。
                        </p>
                      )}
                      <div className="form-actions form-actions--start">
                        <button type="submit" className="btn btn--primary" disabled={submitting || !direction}>
                          {submitting ? '入账中…' : '入账'}
                        </button>
                        <button type="button" className="btn" disabled={submitting} onClick={() => setResolvingId(null)}>
                          收起
                        </button>
                        <button type="button" className="link-btn link-btn--danger" disabled={submitting} onClick={() => void cancelOne(g)}>
                          放弃这条草稿
                        </button>
                      </div>
                    </form>
                  )}
                </div>
                {resolvingId !== g.id && (
                  <button type="button" className="btn btn--outline" onClick={() => openResolve(g)}>
                    补全
                  </button>
                )}
              </div>
            ))}
          </div>
        )}
        {draftsFull && <p className="load-note">显示最近 {DRAFTS_MAX} 条草稿。</p>}
      </SectionCard>

      <SectionCard title="失败消息" state={failedState} error={failedError} onRetry={() => void loadFailed()}>
        {failed.length === 0 ? (
          <EmptyState title="没有失败消息" hint="微信消息处理失败时会出现在这里，可重新排队。" />
        ) : (
          <div className="list-rows">
            {failed.map((f) => (
              <FailedRow
                key={f.id}
                item={f}
                onRetry={() =>
                  retryOne(f).then((ok) => {
                    if (ok) void loadFailed() // 成功后刷新失败列表（重排的行会离开 failed 状态）
                  })
                }
              />
            ))}
          </div>
        )}
        {failedFull && <p className="load-note">显示最近 {FAILED_MAX} 条失败消息。</p>}
      </SectionCard>

      {draftsState === 'ok' && failedState === 'ok' && drafts.length === 0 && failed.length === 0 && (
        <p className="meta-line">当前没有待处理消息。</p>
      )}
      {dialog}
    </div>
  )
}

function FailedRow({ item, onRetry }: { item: FailedEvent; onRetry: () => void }) {
  const [queued, setQueued] = useState(false)
  return (
    <div className="list-row" style={{ alignItems: 'flex-start' }}>
      <div className="row-main">
        <div className="row-title">
          {beijingStamp(item.received_at) || '接收时间未知'}
          <span className="chip" style={{ marginLeft: 8 }}>
            已重试 {item.retries} 次
          </span>
        </div>
        <div className="row-sub">原文：{item.text || '（空）'}</div>
        <div className="row-sub">原因：{item.reason || '未知'}</div>
        {queued && (
          <p className="form-status form-status--ok" role="status">
            已重新排队
          </p>
        )}
      </div>
      {!queued && (
        <button
          type="button"
          className="btn btn--outline"
          onClick={() => {
            onRetry() // 仅在成功后由调用方刷新列表；这里立即表示"已重新排队"
            setQueued(true)
          }}
        >
          重新处理
        </button>
      )}
    </div>
  )
}
