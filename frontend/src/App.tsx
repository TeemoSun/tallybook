import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { api, centsToYuan, todayStr, yuanToCents } from './api'
import { monthLabel, monthOf, shiftMonth } from './lib/date'
import { OverviewPage } from './pages/OverviewPage'
import { SettingsPage } from './pages/settings/SettingsPage'
import type { Category, MonthStats, Transaction, TxnInput } from './types'
import { FieldRow, FormOverlay, Input, Select, Seg, TabBar, TopBar, useConfirm, useScrolledPast } from './ui'

type Tab = 'transactions' | 'overview' | 'settings'

function tabFromHash(): Tab {
  const h = window.location.hash.replace(/^#\/?/, '')
  return h === 'overview' || h === 'settings' ? h : 'transactions'
}

// 日期显示走 Intl（web-design-guidelines：不用硬编码格式）；业务日期仍是后端契约的 2006-01-02
const dayFmt = new Intl.DateTimeFormat('zh-CN', { month: 'numeric', day: 'numeric' })
function dayLabel(dateStr: string): string {
  if (dateStr === todayStr()) return '今天'
  const [y, m, d] = dateStr.split('-').map(Number)
  const dt = new Date(y, m - 1, d)
  const yesterday = new Date()
  yesterday.setDate(yesterday.getDate() - 1)
  const iso = (v: Date) => `${v.getFullYear()}-${String(v.getMonth() + 1).padStart(2, '0')}-${String(v.getDate()).padStart(2, '0')}`
  if (dateStr === iso(yesterday)) return '昨天'
  return dayFmt.format(dt)
}

// 金额显示：方向符号 + 等宽数字；撤销行灰删线
function Amount({ tx }: { tx: Transaction }) {
  const cls = tx.status === 'void' ? 'amount-void' : tx.direction === 'income' ? 'amount-income' : 'amount-expense'
  const sign = tx.direction === 'income' ? '+' : '−'
  return (
    <span className={`num ${cls}`}>
      <span className="dir-sign">{sign}</span>
      {centsToYuan(tx.amount_cents)}
    </span>
  )
}

export default function App() {
  const [tab, setTab] = useState<Tab>(tabFromHash)

  // hash 路由：浏览器返回键/手改 hash 都能切页
  useEffect(() => {
    const onHash = () => setTab(tabFromHash())
    window.addEventListener('hashchange', onHash)
    return () => window.removeEventListener('hashchange', onHash)
  }, [])

  function switchTab(t: string) {
    setTab(t as Tab)
    history.replaceState(null, '', `#/${t}`)
  }

  return (
    <div className="app">
      <a className="skip-link" href="#main-content">
        跳到主内容
      </a>
      {tab === 'transactions' && <TransactionsPage />}
      {tab === 'overview' && <OverviewPage />}
      {tab === 'settings' && <SettingsPage />}
      <TabBar tab={tab} onTab={switchTab} />
    </div>
  )
}

/* ---------------- 流水页 ---------------- */

function TransactionsPage() {
  const titleRef = useRef<HTMLHeadingElement>(null)
  const solid = useScrolledPast(titleRef)
  const { confirm, dialog } = useConfirm()

  // SCREENSHOT-ONLY: ?demo=form|confirm 直开表单/确认框，截图验收后移除
  const demo = useMemo(() => new URLSearchParams(window.location.search).get('demo'), [])
  useEffect(() => {
    if (demo === 'form') {
      const t = window.setTimeout(() => document.querySelector<HTMLButtonElement>('.fab')?.click(), 250)
      return () => window.clearTimeout(t)
    }
    return
  }, [demo])

  const [month, setMonth] = useState(monthOf(todayStr()))
  const [txs, setTxs] = useState<Transaction[]>([])
  const [stats, setStats] = useState<MonthStats | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [editing, setEditing] = useState<Transaction | null>(null)
  const [creating, setCreating] = useState(false)

  // 竞态防护：stale 标记保证慢的旧月响应不会覆盖新月数据
  const [nextCursor, setNextCursor] = useState(0)
  const [refreshTick, setRefreshTick] = useState(0)
  const reload = useCallback(() => setRefreshTick((t) => t + 1), [])
  useEffect(() => {
    let stale = false
    setLoading(true)
    setError('')
    Promise.all([api.listTx(month), api.stats(month)])
      .then(([d, s]) => {
        if (stale) return
        setTxs(d.items ?? [])
        setStats(s)
        setNextCursor(d.next_cursor)
      })
      .catch((e) => {
        if (!stale) setError(e instanceof Error ? e.message : String(e))
      })
      .finally(() => {
        if (!stale) setLoading(false)
      })
    return () => {
      stale = true
    }
  }, [month, refreshTick])

  const monthRef = useRef(month)
  monthRef.current = month
  const [loadingMore, setLoadingMore] = useState(false)
  async function loadMore() {
    // 竞态防护：进行中禁止重入；月份已切换时丢弃旧月响应
    if (!nextCursor || loadingMore) return
    const m = monthRef.current
    setLoadingMore(true)
    try {
      const d = await api.listTx(m, nextCursor)
      if (monthRef.current !== m) return
      setTxs((prev) => [...prev, ...d.items])
      setNextCursor(d.next_cursor)
    } catch (e) {
      void confirm({ title: '加载失败', message: e instanceof Error ? e.message : String(e), confirmLabel: '好', cancelLabel: null })
    } finally {
      setLoadingMore(false)
    }
  }

  // 按日分组 + 当日小计（仅 active）
  const days = useMemo(() => {
    const map = new Map<string, Transaction[]>()
    for (const tx of txs) {
      const list = map.get(tx.txn_date) ?? []
      list.push(tx)
      map.set(tx.txn_date, list)
    }
    return [...map.entries()].sort((a, b) => (a[0] < b[0] ? 1 : -1))
  }, [txs])

  async function handleVoid(tx: Transaction): Promise<boolean> {
    const ok = await confirm({
      title: `撤销 #${tx.seq}？`,
      message: `${centsToYuan(tx.amount_cents)} 元，撤销后统计立即更新。`,
      confirmLabel: '撤销',
      danger: true,
    })
    if (!ok) return false
    try {
      await api.voidTx(tx.id)
      reload()
      return true
    } catch (e) {
      void confirm({ title: '撤销失败', message: e instanceof Error ? e.message : String(e), confirmLabel: '好', cancelLabel: null })
      return false
    }
  }

  const currentMonth = monthOf(todayStr())

  return (
    <div className="app">
      <TopBar title="流水" solid={solid} />
      <main className="page" id="main-content">
        <h1 className="large-title" ref={titleRef}>
          流水
        </h1>

        <div className="month-row">
          <button className="month-nav" aria-label="上一月" onClick={() => setMonth(shiftMonth(month, -1))}>
            ‹
          </button>
          <span className="month-label num">{monthLabel(month)}</span>
          <button className="month-nav" aria-label="下一月" onClick={() => setMonth(shiftMonth(month, 1))}>
            ›
          </button>
          {month !== currentMonth && (
            <button className="month-back" onClick={() => setMonth(currentMonth)}>
              回本月
            </button>
          )}
        </div>

        {error && (
          <div className="inline-error" role="alert">
            {error}
          </div>
        )}

        {stats ? (
          <div className="stat-band">
            <div className="stat-cell">
              <div className="stat-label">支出</div>
              <div className="num stat-value expense">
                {centsToYuan(stats.expense_cents)}
                <span className="stat-currency">元</span>
              </div>
            </div>
            <div className="stat-cell">
              <div className="stat-label">收入</div>
              <div className="num stat-value income">
                {centsToYuan(stats.income_cents)}
                <span className="stat-currency">元</span>
              </div>
            </div>
            <div className="stat-cell">
              <div className="stat-label">结余</div>
              <div className="num stat-value balance">
                {centsToYuan(stats.balance_cents)}
                <span className="stat-currency">元</span>
              </div>
            </div>
          </div>
        ) : (
          <div className="stat-band" aria-hidden="true">
            <div className="stat-cell">
              <div className="skeleton" style={{ width: 32, height: 14 }} />
              <div className="skeleton" style={{ width: 88, height: 24, marginTop: 8 }} />
            </div>
            <div className="stat-cell">
              <div className="skeleton" style={{ width: 32, height: 14 }} />
              <div className="skeleton" style={{ width: 72, height: 24, marginTop: 8 }} />
            </div>
            <div className="stat-cell">
              <div className="skeleton" style={{ width: 32, height: 14 }} />
              <div className="skeleton" style={{ width: 80, height: 24, marginTop: 8 }} />
            </div>
          </div>
        )}

        {loading && !txs.length && (
          <div aria-hidden="true">
            <div className="skeleton" style={{ width: 64, height: 16, margin: '16px 4px 8px' }} />
            <div className="group">
              {[92, 72, 84, 64].map((w, i) => (
                <div className="row" key={i} style={{ minHeight: 64 }}>
                  <div style={{ flex: 1 }}>
                    <div className="skeleton" style={{ width: w, height: 16 }} />
                    <div className="skeleton" style={{ width: w + 40, height: 12, marginTop: 8 }} />
                  </div>
                  <div className="skeleton" style={{ width: 64, height: 16 }} />
                </div>
              ))}
            </div>
          </div>
        )}
        {!loading && !txs.length && !error && (
          <div className="empty">
            <div className="empty-title">本月还没有记账</div>
            <div className="empty-hint">在微信里给机器人发一句“午饭 28.5”，或点右下角 ＋ 手动记一笔。</div>
          </div>
        )}

        {days.map(([date, list]) => {
          // 净额与「结余」统计同约定：收入 − 支出
          const subtotal = list
            .filter((t) => t.status === 'active')
            .reduce((s, t) => s + (t.direction === 'income' ? t.amount_cents : -t.amount_cents), 0)
          return (
            <section key={date}>
              <div className="day-header">
                <span className="day-title">{dayLabel(date)}</span>
                <span className="num day-subtotal">净 {centsToYuan(subtotal)}</span>
              </div>
              <div className="group">
                {list.map((tx) =>
                  tx.status === 'active' ? (
                    <button
                      key={tx.id}
                      className="row tx-row"
                      onClick={() => setEditing(tx)}
                      aria-label={`修改 #${tx.seq} ${tx.note || tx.category_name} ${centsToYuan(tx.amount_cents)} 元`}
                    >
                      <div className="row-main">
                        <div className="tx-title">{tx.note || tx.category_name}</div>
                        <div className="tx-sub">
                          {tx.category_name}
                          {tx.payment_method ? `，${tx.payment_method}` : ''}
                        </div>
                      </div>
                      <div className="tx-trailing">
                        <div className="num tx-amount">
                          <Amount tx={tx} />
                        </div>
                        <div className="tx-amount-sub num">
                          {tx.txn_time && (
                            <>
                              {tx.txn_time}
                              <span className="tx-sep">　</span>
                            </>
                          )}
                          <span># {tx.seq}</span>
                        </div>
                      </div>
                    </button>
                  ) : (
                    <div className="row tx-row tx-row--void" key={tx.id} aria-label={`已撤销 #${tx.seq}`}>
                      <div className="row-main">
                        <div className="tx-title">
                          {tx.note || tx.category_name}
                          <span className="chip">已撤销</span>
                        </div>
                        <div className="tx-sub">
                          {tx.category_name}，# {tx.seq}
                        </div>
                      </div>
                      <div className="tx-trailing">
                        <div className="num tx-amount">
                          <Amount tx={tx} />
                        </div>
                      </div>
                    </div>
                  ),
                )}
              </div>
            </section>
          )
        })}

        {nextCursor > 0 && (
          <div className="load-more">
            <button className="btn-link" disabled={loadingMore} onClick={() => void loadMore()}>
              {loadingMore ? '加载中…' : '加载更早的流水'}
            </button>
          </div>
        )}

        <button className="fab" aria-label="记一笔" onClick={() => setCreating(true)}>
          +
        </button>

        <TxSheet
          open={creating || editing != null}
          tx={editing}
          month={month}
          confirm={confirm}
          onVoid={handleVoid}
          onClose={() => {
            setCreating(false)
            setEditing(null)
          }}
          onSaved={() => {
            setCreating(false)
            setEditing(null)
            void reload()
          }}
        />
        {dialog}
      </main>
    </div>
  )
}

/* ---------------- 记账表单（移动 sheet / 桌面对话框） ---------------- */

type Confirm = ReturnType<typeof useConfirm>['confirm']

function TxSheet({
  open,
  tx,
  month,
  confirm,
  onVoid,
  onClose,
  onSaved,
}: {
  open: boolean
  tx: Transaction | null
  month: string
  confirm: Confirm
  onVoid: (tx: Transaction) => Promise<boolean>
  onClose: () => void
  onSaved: () => void
}) {
  const [direction, setDirection] = useState<'expense' | 'income'>('expense')
  const [amount, setAmount] = useState('')
  const [categoryId, setCategoryId] = useState('')
  const [categories, setCategories] = useState<Category[]>([])
  const [catFailed, setCatFailed] = useState(false)
  const [date, setDate] = useState(todayStr())
  const [time, setTime] = useState('')
  const [payment, setPayment] = useState('')
  const [note, setNote] = useState('')
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const amountRef = useRef<HTMLInputElement>(null)
  const errorRef = useRef<HTMLDivElement>(null)
  // 竞态防护：保存响应迟到时若表单已被用户关闭（可能已打开另一笔的编辑），
  // 丢弃结果，避免误关新弹层。
  const openRef = useRef(open)
  useEffect(() => {
    openRef.current = open
  }, [open])

  // 离开守卫：有未保存修改时，取消/Esc/点背景先弹确认
  const dirtyRef = useRef(false)
  const onCloseRef = useRef(onClose)
  onCloseRef.current = onClose
  const guard = useCallback(() => {
    if (!dirtyRef.current) return true
    void confirm({ title: '放弃这次的修改？', message: '未保存的内容将丢失。', confirmLabel: '放弃', cancelLabel: '继续编辑', danger: true }).then(
      (ok) => {
        if (ok) onCloseRef.current()
      },
    )
    return false
  }, [confirm])
  const markDirty = () => {
    dirtyRef.current = true
  }

  useEffect(() => {
    if (!open) return
    void api
      .categories()
      .then((d) => {
        if (!openRef.current) return
        setCategories(d.items.filter((c) => c.enabled))
        setCatFailed(false)
      })
      .catch(() => {
        if (!openRef.current) return
        setCatFailed(true)
      })
  }, [open])

  useEffect(() => {
    if (!open) return
    setError('')
    dirtyRef.current = false
    setCatFailed(false)
    if (tx) {
      setDirection(tx.direction)
      setAmount(centsToYuan(tx.amount_cents))
      setCategoryId(tx.category_id ? String(tx.category_id) : '')
      // 记录编辑前的分类 id：若已停用，把它并入选项避免显示与提交不一致
      setDate(tx.txn_date)
      setTime(tx.txn_time ?? '')
      setPayment(tx.payment_method ?? '')
      setNote(tx.note ?? '')
    } else {
      setDirection('expense')
      setAmount('')
      setCategoryId('')
      setDate(month === monthOf(todayStr()) ? todayStr() : `${month}-01`)
      setTime('')
      setPayment('')
      setNote('')
    }
  }, [open, tx, month])

  // 切方向后，若当前分类不属新方向则清空（避免提交时方向与分类错位）
  useEffect(() => {
    if (!open || !categoryId) return
    const c = categories.find((x) => String(x.id) === categoryId)
    if (c && c.direction !== direction) setCategoryId('')
  }, [direction, categoryId, categories, open])

  // 打开即聚焦金额（编辑时全选便于整体替换）
  useEffect(() => {
    if (!open) return
    const t = window.setTimeout(() => {
      amountRef.current?.focus()
      if (tx) amountRef.current?.select()
    }, 0)
    return () => window.clearTimeout(t)
  }, [open, tx])

  const editingCatMissing = tx?.category_id != null && !categories.some((c) => c.id === tx.category_id)
  const dirCategories = [
    ...(editingCatMissing && tx?.category_id != null
      ? [{ id: tx.category_id, direction: tx.direction, name: `${tx.category_name}（已停用）`, sort: 0, enabled: false }]
      : []),
    ...categories.filter((c) => c.direction === direction),
  ]

  const amountCents = yuanToCents(amount)
  const amountValid = Number.isFinite(amountCents) && amountCents > 0

  function focusError() {
    // 提交失败：滚动到错误提示并聚焦出错的金额输入
    requestAnimationFrame(() => {
      errorRef.current?.scrollIntoView({ block: 'center' })
      amountRef.current?.focus()
    })
  }

  async function submit() {
    setError('')
    if (!amountValid) {
      setError('请输入大于 0 的金额')
      focusError()
      return
    }
    const input: TxnInput = {
      direction,
      amount_cents: amountCents,
      category_id: categoryId ? Number(categoryId) : null,
      txn_date: date,
      txn_time: time || undefined,
      payment_method: payment || undefined,
      note: note || undefined,
    }
    setSaving(true)
    try {
      if (tx) {
        await api.updateTx(tx.id, input)
      } else {
        await api.createTx(input)
      }
      if (openRef.current) {
        onSaved()
      }
    } catch (e) {
      if (!openRef.current) return
      setError(e instanceof Error ? e.message : String(e))
      focusError()
    } finally {
      setSaving(false)
    }
  }

  return (
    <FormOverlay
      open={open}
      onClose={onClose}
      title={tx ? `修改 #${tx.seq}` : '记一笔'}
      guard={guard}
      dirty={() => dirtyRef.current}
      leading={
        <button
          className="btn-text"
          onClick={() => {
            if (guard()) onClose()
          }}
        >
          取消
        </button>
      }
      trailing={
        <button className="btn-primary" disabled={!amountValid || saving} onClick={() => void submit()}>
          {saving ? '保存中…' : '保存'}
        </button>
      }
    >
      <form
        onSubmit={(e) => {
          e.preventDefault()
          void submit()
        }}
      >
        <div className="field-group" role="radiogroup" aria-label="方向" style={{ padding: 8 }}>
          <Seg
            value={direction}
            onChange={(v) => {
              setDirection(v)
              markDirty()
            }}
            options={[
              { value: 'expense', label: '支出' },
              { value: 'income', label: '收入' },
            ]}
            ariaLabel="方向"
          />
        </div>

        <div className="field-group">
          <label className="field-row">
            <span className="field-label">金额（元）</span>
            <div className="field-value">
              <Input
                inputRef={amountRef}
                className="input amount-input num"
                name="amount"
                inputMode="decimal"
                aria-label="金额"
                aria-invalid={!amountValid && amount !== '' ? true : undefined}
                placeholder="0.00"
                value={amount}
                onChange={(e) => {
                  setAmount(e.target.value)
                  markDirty()
                }}
              />
            </div>
          </label>
        </div>

        <div className="field-group">
          <FieldRow label="分类">
            <Select
              name="category"
              value={categoryId}
              onChange={(v) => {
                setCategoryId(v)
                markDirty()
              }}
              ariaLabel="分类"
            >
              <option value="">待分类</option>
              {dirCategories.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </Select>
          </FieldRow>
          {catFailed && <div className="field-error">分类加载失败，可留空提交。</div>}
          <FieldRow label="日期">
            <Input
              type="date"
              name="date"
              value={date}
              aria-label="交易日期"
              onChange={(e) => {
                setDate(e.target.value)
                markDirty()
              }}
            />
          </FieldRow>
          <FieldRow label="时刻">
            <Input
              type="time"
              name="time"
              value={time}
              aria-label="交易时刻"
              onChange={(e) => {
                setTime(e.target.value)
                markDirty()
              }}
            />
          </FieldRow>
          <FieldRow label="支付方式">
            <Input
              className="input"
              name="payment"
              value={payment}
              placeholder="支付宝 / 微信…"
              aria-label="支付方式"
              autoComplete="off"
              onChange={(e) => {
                setPayment(e.target.value)
                markDirty()
              }}
            />
          </FieldRow>
          <FieldRow label="备注">
            <Input
              className="input"
              name="note"
              value={note}
              placeholder="午饭、打车…"
              aria-label="备注"
              autoComplete="off"
              onChange={(e) => {
                setNote(e.target.value)
                markDirty()
              }}
            />
          </FieldRow>
        </div>

        {error && (
          <div className="field-error" role="alert" ref={errorRef}>
            {error}
          </div>
        )}

        {/* 编辑态：撤销作为破坏性操作放表单页脚（iOS 编辑页惯例，行内不再放操作按钮） */}
        {tx && (
          <div className="form-footer">
            <button
              className="btn-text btn-text--danger"
              disabled={saving}
              onClick={async () => {
                if (!guard()) return
                const done = await onVoid(tx)
                if (done) onClose()
              }}
            >
              撤销这笔流水
            </button>
          </div>
        )}
        <div style={{ height: 8 }} />
      </form>
    </FormOverlay>
  )
}

/* ---------------- 月度概览页 ---------------- */

/* ---------------- 设置页 ---------------- */
