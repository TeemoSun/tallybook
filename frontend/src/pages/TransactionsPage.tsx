// 流水页：大标题（记一笔）→ 月份条 → 月结卡 → 流水明细卡。
// 日期带为独立层；桌面加列头；待处理入口固定在明细标题栏右边。
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { api } from '../api'
import { dayLabel, monthOf, todayStr } from '../lib/date'
import { fmtCents } from '../lib/money'
import type { Direction, Transaction } from '../types'
import {
  Amount,
  BalanceBand,
  CategoryIcon,
  EmptyState,
  ErrorBlock,
  HeaderPrimaryButton,
  MonthStrip,
  PageHeader,
  SkeletonLine,
  useConfirm,
} from '../ui'
import { TxForm } from './TxForm'

interface DayGroup {
  date: string
  txs: Transaction[]
  subtotal: number
  /** false = 还有游标，写"已加载小计" */
  complete: boolean
}

export function TransactionsPage({
  month,
  onMonth,
  nav,
}: {
  month: string
  onMonth: (m: string) => void
  nav: import('../App').Nav
}) {
  const { confirm, dialog } = useConfirm()
  const [txs, setTxs] = useState<Transaction[] | null>(null) // null = 该月首载等待
  const [stats, setStats] = useState<{ income: number; expense: number; balance: number } | null>(null)
  const [statsError, setStatsError] = useState('')
  const [statsStale, setStatsStale] = useState(false)
  const [listError, setListError] = useState('')
  const [moreError, setMoreError] = useState('')
  const [loadingMore, setLoadingMore] = useState(false)
  const [nextCursor, setNextCursor] = useState(0)
  const [exhausted, setExhausted] = useState(true)
  const [tick, setTick] = useState(0)

  const [creating, setCreating] = useState(false)
  const [editing, setEditing] = useState<Transaction | null>(null)
  const anchorElRef = useRef<HTMLElement | null>(null)
  const anchorIdxRef = useRef(-1)

  // 月归属代次：分页回包验证发起月份
  const monthRef = useRef(month)
  monthRef.current = month

  const reload = useCallback(() => setTick((t) => t + 1), [])

  // 首屏读取：新月等待期不显示旧月数据
  useEffect(() => {
    let stale = false
    setTxs(null)
    setListError('')
    setMoreError('')
    setNextCursor(0)
    setExhausted(true)
    api
      .listTx(month)
      .then((d) => {
        if (stale) return
        setTxs(d.items)
        setNextCursor(d.next_cursor)
        setExhausted(d.next_cursor === 0)
      })
      .catch((e) => {
        if (!stale) {
          setTxs([])
          setListError(e instanceof Error ? e.message : String(e))
        }
      })
    return () => {
      stale = true
    }
  }, [month, tick])

  // 月结单独读取：刷新失败保留旧数字并标注；等待期不给虚构零
  useEffect(() => {
    let stale = false
    setStatsStale(false)
    setStatsError('')
    api
      .stats(month)
      .then((s) => {
        if (stale) return
        setStats({ income: s.income_cents, expense: s.expense_cents, balance: s.balance_cents })
      })
      .catch((e) => {
        if (!stale) setStatsStale(true)
        if (!stale) setStatsError(e instanceof Error ? e.message : String(e))
      })
    return () => {
      stale = true
    }
  }, [month, tick])

  async function loadMore() {
    if (!nextCursor || loadingMore) return
    const m = monthRef.current
    setLoadingMore(true)
    setMoreError('')
    try {
      const d = await api.listTx(m, nextCursor)
      if (monthRef.current !== m) return // 回包月份验证
      setTxs((prev) => [...(prev ?? []), ...d.items])
      setNextCursor(d.next_cursor)
      if (d.next_cursor === 0) setExhausted(true)
    } catch (e) {
      if (monthRef.current === m) setMoreError(e instanceof Error ? e.message : String(e))
    } finally {
      setLoadingMore(false)
    }
  }

  const days = useMemo<DayGroup[]>(() => {
    if (!txs) return []
    const map = new Map<string, Transaction[]>()
    for (const tx of txs) {
      const list = map.get(tx.txn_date) ?? []
      list.push(tx)
      map.set(tx.txn_date, list)
    }
    return [...map.entries()]
      .sort((a, b) => (a[0] < b[0] ? 1 : -1))
      .map(([date, list]) => ({
        date,
        txs: list,
        subtotal: list.reduce(
          (s, t) => (t.status === 'void' ? s : s + (t.direction === 'income' ? t.amount_cents : -t.amount_cents)),
          0,
        ),
        complete: exhausted,
      }))
  }, [txs, exhausted])

  // 待处理计数（只取 pending_drafts）；加载/失败时省略数字，入口始终保留
  const [pendingCount, setPendingCount] = useState<number | null>(null)
  useEffect(() => {
    let stale = false
    api
      .overview()
      .then((o) => {
        if (!stale) setPendingCount(o.pending_drafts)
      })
      .catch(() => {
        if (!stale) setPendingCount(null)
      })
    return () => {
      stale = true
    }
  }, [tick])

  function rememberAnchor(e: React.MouseEvent<HTMLElement>, idx: number) {
    anchorElRef.current = e.currentTarget
    anchorIdxRef.current = idx
  }
  function restoreFocus(activeIdx: number) {
    const el = anchorElRef.current
    anchorElRef.current = null
    anchorIdxRef.current = -1
    if (el && document.contains(el)) {
      el.focus()
      return
    }
    const rows = document.querySelectorAll<HTMLElement>('button.txn-grid')
    const target = activeIdx >= 0 ? rows[Math.min(activeIdx, rows.length - 1)] : undefined
    if (target) {
      target.focus()
      return
    }
    document.querySelector<HTMLElement>('.page-title')?.focus()
  }

  async function handleVoid(tx: Transaction): Promise<boolean> {
    const ok = await confirm({
      title: `撤销 #${tx.seq}？`,
      message: `金额 ${fmtCents(tx.amount_cents)}。撤销后统计立即更新，记录保留原编号。`,
      confirmLabel: '撤销',
      danger: true,
    })
    if (!ok) return false
    try {
      await api.voidTx(tx.id)
      reload()
      return true
    } catch (e) {
      void confirm({
        title: '撤销失败',
        message: e instanceof Error ? e.message : String(e),
        confirmLabel: '好',
        cancelLabel: null,
      })
      return false
    }
  }

  const currentMonth = monthOf(todayStr())
  const formOpen = creating || editing != null

  // 表单脏状态 → 页面级导航守卫
  const formDirtyRef = useRef(false)
  useEffect(() => {
    if (!formOpen) {
      formDirtyRef.current = false
      nav.registerGuard(null)
      return
    }
    nav.registerGuard(() => !formDirtyRef.current)
  }, [formOpen, nav])
  const handleFormDirty = useCallback((d: boolean) => {
    formDirtyRef.current = d
  }, [])

  const editAnchorIdx = editing ? (txs ?? []).findIndex((t) => t.id === editing.id) : -1

  return (
    <div className="page">
      <PageHeader title="流水" action={<HeaderPrimaryButton label="记一笔" onClick={() => setCreating(true)} />} />

      {/* 月份条 */}
      <MonthStrip month={month} onMonth={onMonth} currentMonth={currentMonth} />

      {/* 月结卡：淡紫蓝底 */}
      <BalanceBand
        month={month}
        onMonth={onMonth}
        currentMonth={currentMonth}
        income={stats?.income ?? null}
        expense={stats?.expense ?? null}
        balance={stats?.balance ?? null}
        stale={statsStale}
        loading={stats == null && !statsError}
      />
      {statsError && stats == null && (
        <div className="panel panel-gap">
          <ErrorBlock message={`月结读取失败：${statsError}`} onRetry={reload} flat />
        </div>
      )}

      {/* 流水明细卡 */}
      <section className="panel panel-gap" aria-label="流水明细">
        <div className="panel-head">
          <h2 className="panel-title">流水明细</h2>
          <div className="panel-head-side">
            <a
              className="link-btn"
              href="#/transactions/pending"
              aria-label={pendingCount != null && pendingCount > 0 ? `${pendingCount} 份待补全，进入待处理` : '进入待处理'}
            >
              待处理
              {pendingCount != null && pendingCount > 0 && (
                <span className="chip chip--count num">{pendingCount > 999 ? '999+' : pendingCount}</span>
              )}
              <svg viewBox="0 0 24 24" width="14" height="14" aria-hidden="true" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round">
                <path d="M10 7l5 5-5 5" />
              </svg>
            </a>
          </div>
        </div>

        {/* 桌面视觉列头（与交易行共用 Grid） */}
        <div className="txn-cols" aria-hidden="true">
          <span className="txn-col-icon" />
          <span className="txn-col-seq">编号</span>
          <span className="txn-col-note">事项</span>
          <span className="txn-col-cat">分类</span>
          <span className="txn-col-time">时刻</span>
          <span className="txn-col-amount">金额</span>
        </div>

        {txs == null && (
          <div aria-hidden="true">
            <div className="day-band">
              <SkeletonLine w={96} h={14} />
              <SkeletonLine w={64} h={14} />
            </div>
            <ul className="txn-list">
              {[92, 72, 84, 64].map((w, i) => (
                <li className="txn-grid" key={i}>
                  <span className="txn-cell-icon">
                    <SkeletonLine w={28} h={28} />
                  </span>
                  <span className="txn-cell-main">
                    <SkeletonLine w={w} />
                    <SkeletonLine w={w + 40} h={12} />
                  </span>
                  <SkeletonLine w={72} />
                </li>
              ))}
            </ul>
          </div>
        )}

        {txs != null && listError && <ErrorBlock message={`流水读取失败：${listError}`} onRetry={reload} flat />}

        {txs != null && !listError && days.length === 0 && (
          <EmptyState
            title="这个月还没有流水"
            hint="在微信里给机器人发一句“午饭 28.5”，或点右上角“记一笔”。"
            action={
              <button type="button" className="btn btn--primary" onClick={() => setCreating(true)}>
                记一笔
              </button>
            }
          />
        )}

        {days.map((g) => (
          <div className="day-group" key={g.date}>
            <div className="day-band">
              <span className="day-title">{dayLabel(g.date)}</span>
              <span className="day-subtotal num">
                {g.complete ? '当日净额' : '已加载小计'} {fmtCents(g.subtotal)}
              </span>
            </div>
            <ul className="txn-list">
              {g.txs.map((tx) =>
                tx.status === 'active' ? (
                  <li key={tx.id}>
                    <button
                      type="button"
                      className="txn-grid"
                      onClick={(e) => {
                        rememberAnchor(e, txs?.findIndex((t) => t.id === tx.id) ?? -1)
                        setEditing(tx)
                      }}
                      aria-label={`编辑 #${tx.seq}，${tx.note || tx.category_name}，${fmtCents(tx.amount_cents)} 元`}
                    >
                      <span className="txn-cell-icon">
                        <CategoryIcon name={tx.category_name} />
                      </span>
                      <span className="txn-cell-main">
                        <span className="txn-note">{tx.note || tx.category_name}</span>
                        {tx.note && <span className="txn-sub">{tx.payment_method ?? ''}</span>}
                        {tx.txn_time && <span className="txn-time-inline"> · {tx.txn_time}</span>}
                      </span>
                      <span className="txn-cell-cat">{tx.category_name}</span>
                      <span className="txn-cell-time num">{tx.txn_time ?? ''}</span>
                      <span className="txn-cell-amount">
                        <Amount cents={tx.amount_cents} direction={tx.direction as Direction} />
                      </span>
                      <span className="txn-cell-seq num" aria-hidden="true">
                        #{tx.seq}
                      </span>
                    </button>
                  </li>
                ) : (
                  <li key={tx.id}>
                    <div className="txn-grid txn-grid--void" aria-label={`已撤销 #${tx.seq}`}>
                      <span className="txn-cell-icon">
                        <CategoryIcon name={tx.category_name} />
                      </span>
                      <span className="txn-cell-main">
                        <span className="txn-note">
                          {tx.note || tx.category_name} <span className="chip">已撤销</span>
                        </span>
                      </span>
                      <span className="txn-cell-cat">{tx.category_name}</span>
                      <span className="txn-cell-time num" />
                      <span className="txn-cell-amount">
                        <Amount cents={tx.amount_cents} direction={tx.direction as Direction} />
                      </span>
                      <span className="txn-cell-seq num" aria-hidden="true">
                        #{tx.seq}
                      </span>
                    </div>
                  </li>
                ),
              )}
            </ul>
          </div>
        ))}

        {txs != null && !exhausted && days.length > 0 && (
          <div style={{ padding: '12px var(--panel-pad)' }}>
            <button type="button" className="link-btn" disabled={loadingMore} onClick={() => void loadMore()}>
              {loadingMore ? '加载中…' : '加载更早的流水'}
            </button>
            {moreError && <ErrorBlock message={moreError} onRetry={() => void loadMore()} flat />}
          </div>
        )}
      </section>

      <TxForm
        open={formOpen}
        tx={editing}
        month={month}
        onCloseAttempt={() => {
          void (async () => {
            const ok = await confirm({
              title: '放弃这次的修改？',
              message: '未保存的内容将丢失。',
              confirmLabel: '放弃修改',
              cancelLabel: '继续编辑',
              danger: true,
            })
            if (ok) {
              setCreating(false)
              setEditing(null)
            }
          })()
        }}
        onClosed={() => {
          setCreating(false)
          setEditing(null)
          restoreFocus(editAnchorIdx)
        }}
        onSaved={() => {
          reload()
        }}
        onViewMonth={(m) => {
          setCreating(false)
          setEditing(null)
          onMonth(m)
        }}
        onVoidRequested={() => {
          if (editing)
            void handleVoid(editing).then((done) => {
              if (done) {
                setEditing(null)
                restoreFocus(editAnchorIdx)
              }
            })
        }}
        onDirtyChange={handleFormDirty}
      />
      {dialog}
    </div>
  )
}
