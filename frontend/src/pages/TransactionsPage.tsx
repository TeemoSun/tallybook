// 流水页：一张连续账页。标题和操作 → 月份 → 月结 → 按日分组的记录。
// 桌面：主账列 + 272px 月结列（与第一组流水顶端对齐）；手机：单列。
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { api } from '../api'
import { dayLabel, monthOf, shiftMonth, todayStr } from '../lib/date'
import { centsToYuan } from '../lib/money'
import type { Direction, Transaction } from '../types'
import { Amount, BalanceBand, EmptyState, ErrorBlock, SkeletonLine, useConfirm } from '../ui'
import { TxForm } from './TxForm'

interface DayGroup {
  date: string
  txs: Transaction[]
  /** 已加载有效条目的净额（撤销项不计） */
  subtotal: number
  /** false = 还有游标，小计写"已加载小计" */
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
  const [txs, setTxs] = useState<Transaction[]>([])
  const [stats, setStats] = useState<{ income: number; expense: number; balance: number } | null>(null)
  const [statsError, setStatsError] = useState('')
  const [statsStale, setStatsStale] = useState(false)
  const [listError, setListError] = useState('')
  const [listLoading, setListLoading] = useState(true)
  const [moreError, setMoreError] = useState('')
  const [loadingMore, setLoadingMore] = useState(false)
  const [nextCursor, setNextCursor] = useState(0)
  const [exhausted, setExhausted] = useState(true)
  const [tick, setTick] = useState(0)

  const [creating, setCreating] = useState(false)
  const [editing, setEditing] = useState<Transaction | null>(null)

  const reload = useCallback(() => setTick((t) => t + 1), [])

  // 首屏读取：月归属代次防护（旧月响应不写进新月）
  useEffect(() => {
    let stale = false
    setListLoading(true)
    setListError('')
    setMoreError('')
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
          setNextCursor(0)
          setExhausted(true)
          setListError(e instanceof Error ? e.message : String(e))
        }
      })
      .finally(() => {
        if (!stale) setListLoading(false)
      })
    return () => {
      stale = true
    }
  }, [month, tick])

  // 月结单独读取：刷新失败时保留旧数字并标注"更新失败，显示上次结果"
  useEffect(() => {
    let stale = false
    setStatsStale(false)
    api
      .stats(month)
      .then((s) => {
        if (stale) return
        setStats({ income: s.income_cents, expense: s.expense_cents, balance: s.balance_cents })
        setStatsError('')
      })
      .catch((e) => {
        if (!stale) {
          setStatsError(e instanceof Error ? e.message : String(e))
          setStatsStale(true)
        }
      })
    return () => {
      stale = true
    }
  }, [month, tick])

  // 分页：按 ID 游标；失败保留已读列表就地重试
  async function loadMore() {
    if (!nextCursor || loadingMore) return
    setLoadingMore(true)
    setMoreError('')
    try {
      const d = await api.listTx(month, nextCursor)
      setTxs((prev) => [...prev, ...d.items])
      setNextCursor(d.next_cursor)
      if (d.next_cursor === 0) setExhausted(true)
    } catch (e) {
      setMoreError(e instanceof Error ? e.message : String(e))
    } finally {
      setLoadingMore(false)
    }
  }

  // 按业务日期分组；有游标时全体日组写"已加载小计"
  const days = useMemo<DayGroup[]>(() => {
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

  // 待补全计数（只取 pending_drafts）；失败静默，链接始终可用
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

  // 编辑入口锚点：保存/撤销成功后焦点回到原始入口或相邻记录
  const anchorElRef = useRef<HTMLElement | null>(null)
  function rememberAnchor(e: React.MouseEvent<HTMLElement>) {
    anchorElRef.current = e.currentTarget
  }
  function restoreFocus(activeIdx: number) {
    const el = anchorElRef.current
    anchorElRef.current = null
    if (el && document.contains(el)) {
      el.focus()
      return
    }
    // 原入口不可聚焦（撤销后变只读行）→ 落到相邻记录；列表为空则回到页面标题
    const rows = document.querySelectorAll<HTMLElement>('button.txn-row')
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
      message: `金额 ${centsToYuan(tx.amount_cents)} 元。撤销后统计立即更新，记录保留原编号。`,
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

  // 表单脏状态 → 页面级导航守卫（顶栏/返回共享）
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

  const editAnchorIdx = editing ? txs.findIndex((t) => t.id === editing.id) : -1

  return (
    <div className="page">
      <div className="page-head">
        <h1 className="page-title" tabIndex={-1}>
          流水
        </h1>
        <button type="button" className="btn btn--primary" onClick={() => setCreating(true)}>
          记一笔
        </button>
      </div>

      <div className="toolbar">
        <button type="button" className="month-nav" aria-label="上一月" onClick={() => onMonth(shiftMonth(month, -1))}>
          ‹
        </button>
        <span className="month-label num">{`${month.slice(0, 4)} 年 ${Number(month.slice(5, 7))} 月`}</span>
        <button type="button" className="month-nav" aria-label="下一月" onClick={() => onMonth(shiftMonth(month, 1))}>
          ›
        </button>
        {month !== currentMonth && (
          <button type="button" className="link-btn month-jump" onClick={() => onMonth(currentMonth)}>
            回本月
          </button>
        )}
        <span className="toolbar-spacer" />
        <a className="link-btn" href="#/transactions/pending">
          待处理
          {pendingCount != null && pendingCount > 0 && (
            <span className="chip chip--warn num">（{pendingCount} 份待补全）</span>
          )}
        </a>
      </div>

      <div className="ledger-layout">
        <aside className="ledger-side" aria-label="本月月结">
          <BalanceBand
            income={stats?.income ?? 0}
            expense={stats?.expense ?? 0}
            balance={stats?.balance ?? 0}
            note={statsStale ? '更新失败，显示上次结果' : statsError ? '状态暂不可用' : undefined}
          />
          {statsError && (
            <div className="error-block" role="alert">
              <span>月结读取失败：{statsError}</span>
              <button type="button" className="link-btn" onClick={reload}>
                重试
              </button>
            </div>
          )}
        </aside>
        <div className="ledger-main">
          {listLoading && (
            <div aria-hidden="true">
              <div className="day-head" style={{ marginTop: 16 }}>
                <SkeletonLine w={96} h={14} />
                <SkeletonLine w={64} h={14} />
              </div>
              <ul className="txn-list">
                {[92, 72, 84, 64].map((w, i) => (
                  <li className="txn-row" key={i} style={{ minHeight: 64 }}>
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
          {!listLoading && listError && <ErrorBlock message={`流水读取失败：${listError}`} onRetry={reload} />}
          {!listLoading && !listError && days.length === 0 && (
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
            <section className="day-section" key={g.date}>
              <div className="day-head">
                <span className="day-title">{dayLabel(g.date)}</span>
                <span className="day-subtotal num">
                  {g.complete ? `当日净额 ${centsToYuan(g.subtotal)}` : `已加载小计 ${centsToYuan(g.subtotal)}`}
                </span>
              </div>
              <ul className="txn-list">
                {g.txs.map((tx) =>
                  tx.status === 'active' ? (
                    <li key={tx.id} style={{ padding: 0 }}>
                      <button
                        type="button"
                        className="txn-row"
                        onClick={(e) => {
                          rememberAnchor(e)
                          setEditing(tx)
                        }}
                        aria-label={`编辑 #${tx.seq}，${tx.note || tx.category_name}，${centsToYuan(tx.amount_cents)} 元`}
                      >
                        <span className="txn-cell-seq num" aria-hidden="true">
                          #{tx.seq}
                        </span>
                        <span className="txn-cell-main">
                          <span className="txn-note">{tx.note || tx.category_name}</span>
                          <span className="txn-sub">
                            {tx.category_name}
                            {tx.payment_method ? `，${tx.payment_method}` : ''}
                            {tx.txn_time && <span className="txn-time-inline"> · {tx.txn_time}</span>}
                          </span>
                        </span>
                        <span className="txn-cell-time num">{tx.txn_time ?? ''}</span>
                        <span className="txn-cell-amount">
                          <Amount cents={tx.amount_cents} direction={tx.direction as Direction} />
                        </span>
                      </button>
                    </li>
                  ) : (
                    <li className="txn-row txn-row--void" key={tx.id} aria-label={`已撤销 #${tx.seq}`}>
                      <span className="txn-cell-seq num" aria-hidden="true">
                        #{tx.seq}
                      </span>
                      <span className="txn-cell-main">
                        <span className="txn-note">
                          {tx.note || tx.category_name} <span className="chip">已撤销</span>
                        </span>
                        <span className="txn-sub">{tx.category_name}</span>
                      </span>
                      <span className="txn-cell-time num" />
                      <span className="txn-cell-amount">
                        <Amount cents={tx.amount_cents} direction={tx.direction as Direction} />
                      </span>
                    </li>
                  ),
                )}
              </ul>
            </section>
          ))}
          {!exhausted && !listLoading && (
            <div className="load-more">
              <button type="button" className="link-btn" disabled={loadingMore} onClick={() => void loadMore()}>
                {loadingMore ? '加载中…' : '加载更早的流水'}
              </button>
              {moreError && (
                <div className="error-block" role="alert">
                  <span>{moreError}</span>
                  <button type="button" className="link-btn" onClick={() => void loadMore()}>
                    重试
                  </button>
                </div>
              )}
            </div>
          )}
        </div>
      </div>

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
