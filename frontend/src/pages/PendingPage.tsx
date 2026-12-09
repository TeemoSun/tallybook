// 待处理页：队列切换（待补全 / 失败消息）+ 单条详情。
// 手机：点行打开全屏详情面板，列表位置保持；桌面：左 360px 队列 + 右详情。
// 两组独立加载、独立报错；计数只取 pending_drafts，上限显示 100+ / 50+。
import { useCallback, useEffect, useRef, useState } from 'react'
import { api } from '../api'
import { beijingStamp } from '../lib/date'
import { fmtCents, yuanFieldError, yuanToCents } from '../lib/money'
import type { Direction, FailedEvent, PendingDraft } from '../types'
import { EditPanel, EmptyState, ErrorBlock, Field, LoadingRow, Seg, useConfirm } from '../ui'
import { IconChevronLeft, IconChevronRight } from '../icons'

const DRAFTS_MAX = 100
const FAILED_MAX = 50

type QueueKey = 'drafts' | 'failed'

interface DraftDetailState {
  draft: PendingDraft
  direction: Direction | ''
  amount: string
  note: string
  amountErr: string
  phase: 'read' | 'form'
}

export function PendingPage() {
  const { confirm, dialog } = useConfirm()

  const [drafts, setDrafts] = useState<PendingDraft[] | null>(null)
  const [draftsError, setDraftsError] = useState('')
  const [failed, setFailed] = useState<FailedEvent[] | null>(null)
  const [failedError, setFailedError] = useState('')
  const [reloadTick, setReloadTick] = useState(0)

  // 队列选择：首刷待补全为空、失败有数据时选失败一次；后续刷新保留用户选择
  const [queue, setQueue] = useState<QueueKey>('drafts')
  const queueTouchedRef = useRef(false)

  // 详情（单条）：null = 关闭
  const [draftDetail, setDraftDetail] = useState<DraftDetailState | null>(null)
  const [failedDetail, setFailedDetail] = useState<FailedEvent | null>(null)
  const [submitting, setSubmitting] = useState(false)
  const [detailMsg, setDetailMsg] = useState<{ ok: boolean; text: string } | null>(null)
  const detailDirtyRef = useRef(false)
  const lastRowRef = useRef<HTMLElement | null>(null)

  const loadDrafts = useCallback(async () => {
    try {
      const d = await api.drafts()
      setDrafts(d)
      setDraftsError('')
      // 首刷自动选队列（只做一次）
      if (!queueTouchedRef.current) {
        if (d.length === 0) {
          const f = await api.failedEvents().catch(() => [] as FailedEvent[])
          if (f.length > 0) setQueue('failed')
        }
      }
    } catch (e) {
      setDraftsError(e instanceof Error ? e.message : String(e))
    }
  }, [])

  const loadFailed = useCallback(async () => {
    try {
      const f = await api.failedEvents()
      setFailed(f)
      setFailedError('')
    } catch (e) {
      setFailedError(e instanceof Error ? e.message : String(e))
    }
  }, [])

  // 首刷 + 页面可见时约每 15 秒刷新（不重置队列、草稿或焦点）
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
  }, [loadDrafts, loadFailed, reloadTick])

  function switchQueue(q: QueueKey) {
    queueTouchedRef.current = true
    setQueue(q)
  }

  function openDraft(g: PendingDraft, e: React.MouseEvent<HTMLElement>) {
    lastRowRef.current = e.currentTarget
    setDetailMsg(null)
    setDraftDetail({ draft: g, direction: '', amount: '', note: '', amountErr: '', phase: 'read' })
  }

  function openFailed(f: FailedEvent, e: React.MouseEvent<HTMLElement>) {
    lastRowRef.current = e.currentTarget
    setDetailMsg(null)
    setFailedDetail(f)
  }

  function closeDetail() {
    setDraftDetail(null)
    setFailedDetail(null)
    detailDirtyRef.current = false
    setDetailMsg(null)
    // 焦点还给队列行
    const el = lastRowRef.current
    lastRowRef.current = null
    if (el && document.contains(el)) el.focus()
  }

  function updateDraftDetail(patch: Partial<DraftDetailState>) {
    setDraftDetail((prev) => (prev ? { ...prev, ...patch } : prev))
  }

  async function submitResolve() {
    const d = draftDetail
    if (!d || submitting) return // 提交锁置于第一次网络等待之前
    const err = yuanFieldError(d.amount)
    if (err) {
      updateDraftDetail({ amountErr: err })
      return
    }
    if (!d.direction) {
      setDetailMsg({ ok: false, text: '请先选择支出或收入。' })
      return
    }
    setSubmitting(true)
    setDetailMsg(null)
    try {
      const tx = await api.resolveDraft(d.draft.id, {
        direction: d.direction,
        amount_cents: yuanToCents(d.amount),
        note: d.note || undefined,
      })
      setDetailMsg({ ok: true, text: `已入账，流水编号 #${tx.seq}。` })
      detailDirtyRef.current = false
      void loadDrafts()
    } catch (e) {
      const msg = e instanceof Error ? e.message : String(e)
      setDetailMsg({ ok: false, text: `补全失败：${msg}。已刷新草稿列表，请核对后再试。` })
      void loadDrafts()
    } finally {
      setSubmitting(false)
    }
  }

  async function abandonDraft() {
    const d = draftDetail
    if (!d) return
    const ok = await confirm({
      title: `放弃草稿 #D${d.draft.draft_no}？`,
      message: '放弃后这条消息不再出现在待补全列表。',
      confirmLabel: '放弃',
      danger: true,
    })
    if (!ok) return
    try {
      await api.cancelDraft(d.draft.id)
      detailDirtyRef.current = false
      void loadDrafts()
      closeDetail()
      focusAfterRemoval()
    } catch (e) {
      setDetailMsg({ ok: false, text: e instanceof Error ? e.message : String(e) })
    }
  }

  function focusAfterRemoval() {
    const rows = document.querySelectorAll<HTMLElement>('.list-row--link')
    if (rows.length > 0) rows[0].focus()
    else document.querySelector<HTMLElement>('.queue-tab')?.focus()
  }

  async function retryFailed(f: FailedEvent) {
    try {
      await api.retryEvent(f.id)
      setDetailMsg({ ok: true, text: '已重新排队。' }) // 成功响应后才播报
      void loadFailed()
    } catch (e) {
      // 失败保留当前条目及重试入口
      setDetailMsg({ ok: false, text: e instanceof Error ? e.message : String(e) })
    }
  }

  const draftsReady = drafts != null
  const failedReady = failed != null
  const draftsFull = (drafts?.length ?? 0) >= DRAFTS_MAX
  const failedFull = (failed?.length ?? 0) >= FAILED_MAX

  const shownRows: React.ReactNode[] = []
  if (queue === 'drafts') {
    if (!draftsReady && !draftsError) shownRows.push(<LoadingRow key="l" label="正在读取…" />)
    if (draftsError && draftsReady) shownRows.push(<ErrorBlock key="e" message={`待补全读取失败：${draftsError}`} onRetry={() => setReloadTick((t) => t + 1)} flat />)
    if (draftsReady && drafts!.length === 0 && !draftsError)
      shownRows.push(
        <EmptyState key="empty" title="没有待补全的草稿" hint="微信消息解析不完整时会出现在这里。" />,
      )
    drafts?.forEach((g) =>
      shownRows.push(
        <button
          key={g.id}
          type="button"
          className="list-row list-row--link pending-row"
          onClick={(e) => openDraft(g, e)}
          aria-label={`草稿 #D${g.draft_no}，打开详情`}
        >
          <span className="row-main">
            <span className="row-title num">
              #D{g.draft_no}
              {g.clarify ? ` ${g.clarify}` : ''}
            </span>
            <span className="row-sub">{beijingStamp(g.created_at) || ''}</span>
          </span>
          <span className="entry-arrow" aria-hidden="true">
            <IconChevronRight size={16} />
          </span>
        </button>,
      ),
    )
  } else {
    if (!failedReady && !failedError) shownRows.push(<LoadingRow key="l" label="正在读取…" />)
    if (failedError && failedReady) shownRows.push(<ErrorBlock key="e" message={`失败消息读取失败：${failedError}`} onRetry={() => setReloadTick((t) => t + 1)} flat />)
    if (failedReady && failed!.length === 0 && !failedError)
      shownRows.push(<EmptyState key="empty" title="没有失败消息" hint="微信消息处理失败时会出现在这里，可重新排队。" />)
    failed?.forEach((f) =>
      shownRows.push(
        <button
          key={f.id}
          type="button"
          className="list-row list-row--link pending-row"
          onClick={(e) => openFailed(f, e)}
          aria-label={`失败消息，打开详情`}
        >
          <span className="row-main">
            <span className="row-title">{f.reason ? f.reason.split('\n')[0].slice(0, 40) : '处理失败'}</span>
            <span className="row-sub">
              {beijingStamp(f.received_at) || '时间未知'} · 已尝试 {f.retries + 1} 次
            </span>
          </span>
          <span className="entry-arrow" aria-hidden="true">
            <IconChevronRight size={16} />
          </span>
        </button>,
      ),
    )
  }

  const bothEmpty = draftsReady && failedReady && drafts!.length === 0 && failed!.length === 0

  return (
    <div className="page">
      <div className="back-row">
        <a className="back-link" href="#/transactions">
          <IconChevronLeft size={18} />
          返回流水
        </a>
      </div>
      <div className="page-head">
        <h1 className="page-title" tabIndex={-1}>
          待处理
        </h1>
      </div>

      <section className="panel" aria-label="待处理队列">
        {/* 队列栏：两个等宽分段选项 */}
        <div className="queue-tabs" role="tablist" aria-label="队列选择">
          <button
            type="button"
            role="tab"
            aria-selected={queue === 'drafts'}
            className="queue-tab"
            onClick={() => switchQueue('drafts')}
          >
            待补全{draftsReady && drafts!.length > 0 ? `（${draftsFull ? '100+' : drafts!.length}）` : ''}
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={queue === 'failed'}
            className="queue-tab"
            onClick={() => switchQueue('failed')}
          >
            失败消息{failedReady && failed!.length > 0 ? `（${failedFull ? '50+' : failed!.length}）` : ''}
          </button>
        </div>

        {bothEmpty && <EmptyState title="当前没有待处理消息" hint="两个队列都没有需要处理的内容。" />}
        {!bothEmpty && <div className="list-rows" role="tabpanel" aria-label={queue === 'drafts' ? '待补全队列' : '失败消息队列'}>{shownRows}</div>}
        {queue === 'drafts' && draftsFull && (
          <p className="load-note" style={{ padding: '8px var(--panel-pad)' }}>
            服务端只返回最近 {DRAFTS_MAX} 条草稿。
          </p>
        )}
        {queue === 'failed' && failedFull && (
          <p className="load-note" style={{ padding: '8px var(--panel-pad)' }}>
            服务端只返回最近 {FAILED_MAX} 条失败消息。
          </p>
        )}
      </section>

      {/* 草稿详情（<600px 全屏、600–1023 模态、桌面在右侧列内联展示由 CSS 承载；这里统一用面板，桌面经 queue-detail 内联） */}
      {draftDetail && (
        <EditPanel
          open
          title={`草稿 #D${draftDetail.draft.draft_no}`}
          onCloseAttempt={() => {
            if (detailDirtyRef.current) {
              void confirm({
                title: '放弃未保存的输入？',
                message: '关闭后输入不会保留。',
                confirmLabel: '放弃',
                cancelLabel: '继续编辑',
                danger: true,
              }).then((ok) => {
                if (ok) closeDetail()
              })
              return
            }
            closeDetail()
          }}
          dirty={() => detailDirtyRef.current}
          footer={
            draftDetail.phase === 'form' ? (
              <div className="form-actions" style={{ width: '100%' }}>
                <button type="button" className="btn btn--outline" disabled={submitting} onClick={closeDetail}>
                  取消
                </button>
                <button type="button" className="btn btn--primary" disabled={submitting} onClick={() => void submitResolve()}>
                  {submitting ? '入账中…' : '入账'}
                </button>
              </div>
            ) : undefined
          }
        >
          <p className="meta-line num" style={{ marginTop: 0 }}>
            {beijingStamp(draftDetail.draft.created_at) || '时间未知'}
          </p>
          {draftDetail.draft.clarify && <p className="row-title" style={{ margin: '8px 0' }}>{draftDetail.draft.clarify}</p>}
          <div className="callout callout--info">
            {draftDetail.draft.raw_text ? (
              <>微信原文：{draftDetail.draft.raw_text}</>
            ) : (
              '原文已按保留期清理，以下为解析摘要。'
            )}
          </div>
          {detailMsg && (
            <div className={`callout ${detailMsg.ok ? 'callout--info' : 'callout--error'}`} role="status">
              {detailMsg.text}
            </div>
          )}
          {draftDetail.phase === 'read' ? (
            <button
              type="button"
              className="btn btn--primary"
              onClick={() => {
                updateDraftDetail({ phase: 'form' })
                detailDirtyRef.current = true
              }}
            >
              补全
            </button>
          ) : (
            <form
              noValidate
              onSubmit={(e) => {
                e.preventDefault()
                void submitResolve()
              }}
            >
              <Field label="方向" htmlFor="pd-direction">
                <div id="pd-direction">
                  <Seg
                    value={draftDetail.direction}
                    onChange={(v) => {
                      updateDraftDetail({ direction: v })
                      detailDirtyRef.current = true
                    }}
                    options={[
                      { value: 'expense', label: '支出' },
                      { value: 'income', label: '收入' },
                    ]}
                    ariaLabel="收支方向"
                  />
                </div>
              </Field>
              <Field label="金额（元）" htmlFor="pd-amount" error={draftDetail.amountErr}>
                <input
                  id="pd-amount"
                  className="input num"
                  inputMode="decimal"
                  autoComplete="off"
                  placeholder="0.00"
                  value={draftDetail.amount}
                  aria-invalid={draftDetail.amountErr ? true : undefined}
                  onChange={(e) => {
                    updateDraftDetail({ amount: e.target.value, amountErr: '' })
                    detailDirtyRef.current = true
                  }}
                />
                {draftDetail.amount && !draftDetail.amountErr && draftDetail.direction && (
                  <p className="help-text num">
                    将按{draftDetail.direction === 'expense' ? '支出' : '收入'} {fmtCents(yuanToCents(draftDetail.amount))} 入账
                  </p>
                )}
              </Field>
              <Field label="备注（可选）" htmlFor="pd-note">
                <input
                  id="pd-note"
                  className="input"
                  autoComplete="off"
                  value={draftDetail.note}
                  onChange={(e) => {
                    updateDraftDetail({ note: e.target.value })
                    detailDirtyRef.current = true
                  }}
                />
              </Field>
              <hr className="form-divider" />
              <button type="button" className="link-btn link-btn--danger" disabled={submitting} onClick={() => void abandonDraft()}>
                放弃草稿
              </button>
            </form>
          )}
        </EditPanel>
      )}

      {/* 失败消息详情 */}
      {failedDetail && (
        <EditPanel
          open
          title="失败消息"
          onCloseAttempt={closeDetail}
        >
          <p className="meta-line">
            {beijingStamp(failedDetail.received_at) || '时间未知'} · 已尝试 {failedDetail.retries + 1} 次
          </p>
          {detailMsg && (
            <div className={`callout ${detailMsg.ok ? 'callout--info' : 'callout--error'}`} role="status">
              {detailMsg.text}
            </div>
          )}
          <div className="callout callout--error">
            失败原因：{failedDetail.reason || '未知'}
          </div>
          <div className="callout callout--info">
            {failedDetail.text ? <>微信原文：{failedDetail.text}</> : '（无原文）'}
          </div>
          <button type="button" className="btn btn--primary" onClick={() => void retryFailed(failedDetail)}>
            重新处理
          </button>
        </EditPanel>
      )}

      {dialog}
    </div>
  )
}
