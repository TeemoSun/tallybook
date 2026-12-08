import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { api, centsToYuan, todayStr, yuanToCents } from './api'
import { dayLabel, monthLabel, monthOf, shiftMonth } from './lib/date'
import { OverviewPage } from './pages/OverviewPage'
import { SettingsPage } from './pages/settings/SettingsPage'
import type { Category, MonthStats, Transaction, TxnInput } from './types'
import { Input, Row, Select, Sheet, TabBar } from './ui'

type Tab = 'transactions' | 'overview' | 'settings'

function tabFromHash(): Tab {
  const h = window.location.hash.replace(/^#\/?/, '')
  return h === 'overview' || h === 'settings' ? h : 'transactions'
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

  // hash 路由：浏览器返回键/手改 hash 都能切页（评审 C 组）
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
      {tab === 'transactions' && <TransactionsPage />}
      {tab === 'overview' && <OverviewPage />}
      {tab === 'settings' && <SettingsPage />}
      <TabBar tab={tab} onTab={switchTab} />
    </div>
  )
}

/* ---------------- 流水页 ---------------- */

function TransactionsPage() {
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

  async function loadMore() {
    if (!nextCursor) return
    const d = await api.listTx(month, nextCursor)
    setTxs((prev) => [...prev, ...d.items])
    setNextCursor(d.next_cursor)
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

  async function handleVoid(tx: Transaction) {
    if (!window.confirm(`撤销 #${tx.seq} ${centsToYuan(tx.amount_cents)} 元？撤销后统计立即更新。`)) return
    try {
      await api.voidTx(tx.id)
      reload()
    } catch (e) {
      window.alert(e instanceof Error ? e.message : String(e))
    }
  }

  return (
    <main className="page">
      <h1 className="large-title">流水</h1>
      <div className="subtitle-row">
        <button className="row-chevron" aria-label="上一月" onClick={() => setMonth(shiftMonth(month, -1))}>
          ‹
        </button>
        <span className="subtitle">{monthLabel(month)}</span>
        <button className="row-chevron" aria-label="下一月" onClick={() => setMonth(shiftMonth(month, 1))}>
          ›
        </button>
        {month !== monthOf(todayStr()) && (
          <button style={{ color: 'var(--blue-text)', fontSize: 14 }} onClick={() => setMonth(monthOf(todayStr()))}>
            回本月
          </button>
        )}
      </div>

      {error && <div className="inline-error">{error}</div>}

      {stats && (
        <div className="capsules">
          <div className="capsule">
            <div className="cap-label">支出</div>
            <div className="num cap-value expense">
              {centsToYuan(stats.expense_cents)}
              <span className="cap-currency">元</span>
            </div>
          </div>
          <div className="capsule">
            <div className="cap-label">收入</div>
            <div className="num cap-value income">
              {centsToYuan(stats.income_cents)}
              <span className="cap-currency">元</span>
            </div>
          </div>
          <div className="capsule">
            <div className="cap-label">结余</div>
            <div className="num cap-value balance">
              {centsToYuan(stats.balance_cents)}
              <span className="cap-currency">元</span>
            </div>
          </div>
        </div>
      )}

      {loading && !txs.length && <div className="empty">加载中…</div>}
      {!loading && !txs.length && !error && (
        <div className="empty">
          <div className="empty-title">本月还没有记账</div>
          <div className="empty-hint">在 QQ 里给机器人发一句"午饭 28.5"，或点右下角 + 手动记一笔。</div>
        </div>
      )}

      {days.map(([date, list]) => {
        // 净额与「结余」胶囊同约定：收入 − 支出
        const subtotal = list.filter((t) => t.status === 'active').reduce((s, t) => s + (t.direction === 'income' ? t.amount_cents : -t.amount_cents), 0)
        return (
          <section key={date}>
            <div className="day-header">
              <span className="day-title">{dayLabel(date)}</span>
              <span className="num day-subtotal">净 {centsToYuan(subtotal)}</span>
            </div>
            <div className="group">
              {list.map((tx) =>
                tx.status === 'active' ? (
                  <Row key={tx.id} onClick={() => setEditing(tx)}>
                    <span className="tx-cat-dot" aria-hidden="true" />
                    <div className="row-main">
                      <div className="row-title">{tx.note || tx.category_name}</div>
                      <div className="tx-meta">
                        <span>{tx.category_name}</span>
                        {tx.payment_method && <span>· {tx.payment_method}</span>}
                        {tx.txn_time && <span>· {tx.txn_time}</span>}
                        <span className="tx-seq"># {tx.seq}</span>
                      </div>
                    </div>
                    <div className="row-trailing">
                      <div className="row-value">
                        <Amount tx={tx} />
                      </div>
                      <div className="tx-actions">
                        <button
                          onClick={(e) => {
                            e.stopPropagation()
                            setEditing(tx)
                          }}
                        >
                          修改
                        </button>
                        <button
                          className="danger"
                          onClick={(e) => {
                            e.stopPropagation()
                            void handleVoid(tx)
                          }}
                        >
                          撤销
                        </button>
                      </div>
                    </div>
                  </Row>
                ) : (
                  <div className="row" key={tx.id}>
                    <span className="tx-cat-dot" aria-hidden="true" />
                    <div className="row-main">
                      <div className="row-title" style={{ opacity: 0.5 }}>
                        {tx.note || tx.category_name}
                      </div>
                      <div className="tx-meta">
                        <span>{tx.category_name}</span>
                        <span className="tx-seq"># {tx.seq}</span>
                        <span className="tx-void-tag">· 已撤销</span>
                      </div>
                    </div>
                    <div className="row-trailing">
                      <div className="row-value">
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
        <div style={{ textAlign: 'center', marginBottom: 16 }}>
          <button style={{ color: 'var(--blue-text)', fontSize: 15, minHeight: 44 }} onClick={() => void loadMore()}>
            加载更早的流水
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
    </main>
  )
}

/* ---------------- 新增/编辑 Bottom Sheet ---------------- */

function TxSheet({
  open,
  tx,
  month,
  onClose,
  onSaved,
}: {
  open: boolean
  tx: Transaction | null
  month: string
  onClose: () => void
  onSaved: () => void
}) {
  const [direction, setDirection] = useState<'expense' | 'income'>('expense')
  const [amount, setAmount] = useState('')
  const [categoryId, setCategoryId] = useState('')
  const [categories, setCategories] = useState<Category[]>([])
  const [date, setDate] = useState(todayStr())
  const [time, setTime] = useState('')
  const [payment, setPayment] = useState('')
  const [note, setNote] = useState('')
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  // 竞态防护：保存响应迟到时若 Sheet 已被用户关闭（可能已打开另一笔的编辑），
  // 丢弃结果，避免误关新弹层（评审 A2）。
  const openRef = useRef(open)
  useEffect(() => {
    openRef.current = open
  }, [open])

  useEffect(() => {
    if (!open) return
    void api.categories()
      .then((d) => {
        if (!openRef.current) return
        setCategories(d.items.filter((c) => c.enabled))
      })
      .catch(() => {
        /* 分类拉取失败：下拉框为空但可留空提交 */
      })
  }, [open])

  useEffect(() => {
    if (!open) return
    setError('')
    if (tx) {
      setDirection(tx.direction)
      setAmount(centsToYuan(tx.amount_cents))
      setCategoryId(tx.category_id ? String(tx.category_id) : '')
      // 记录编辑前的分类 id：若已停用，把它并入选项避免显示与提交不一致（评审 A3）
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

  const editingCatMissing =
    tx?.category_id != null && !categories.some((c) => c.id === tx.category_id)
  const dirCategories = [
    ...(editingCatMissing && tx?.category_id != null
      ? [{ id: tx.category_id, direction: tx.direction, name: `${tx.category_name}（已停用）`, sort: 0, enabled: false }]
      : []),
    ...categories.filter((c) => c.direction === direction),
  ]

  async function submit() {
    setError('')
    const cents = yuanToCents(amount)
    if (!Number.isFinite(cents) || cents <= 0) {
      setError('请输入大于 0 的金额')
      return
    }
    const input: TxnInput = {
      direction,
      amount_cents: cents,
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
      setError(e instanceof Error ? e.message : String(e))
    } finally {
      setSaving(false)
    }
  }

  return (
    <Sheet open={open} onClose={onClose} title={tx ? `修改 #${tx.seq}` : '记一笔'}>
      <div className="field">
        <div className="field-label" id="tx-dir-label">方向</div>
        <div className="seg" role="group" aria-labelledby="tx-dir-label">
          <button className={direction === 'expense' ? 'active' : ''} onClick={() => setDirection('expense')}>
            支出
          </button>
          <button className={direction === 'income' ? 'active' : ''} onClick={() => setDirection('income')}>
            收入
          </button>
        </div>
      </div>
      <label className="field">
        <div className="field-label">金额（元）</div>
        <Input
          className="input amount-input num"
          inputMode="decimal"
          aria-label="金额"
          placeholder="0.00"
          value={amount}
          onChange={(e) => setAmount(e.target.value)}
        />
      </label>
      <label className="field">
        <div className="field-label">分类</div>
        <Select value={categoryId} onChange={setCategoryId} ariaLabel="分类">
          <option value="">待分类</option>
          {dirCategories.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
            </option>
          ))}
        </Select>
      </label>
      <label className="field">
        <div className="field-label">日期</div>
        <Input type="date" value={date} onChange={(e) => setDate(e.target.value)} aria-label="交易日期" />
      </label>
      <label className="field">
        <div className="field-label">时刻（可选）</div>
        <Input type="time" value={time} onChange={(e) => setTime(e.target.value)} aria-label="交易时刻" />
      </label>
      <label className="field">
        <div className="field-label">支付方式（可选）</div>
        <Input value={payment} onChange={(e) => setPayment(e.target.value)} placeholder="支付宝 / 微信 / 现金…" aria-label="支付方式" />
      </label>
      <label className="field">
        <div className="field-label">备注（可选）</div>
        <Input value={note} onChange={(e) => setNote(e.target.value)} placeholder="午饭、打车…" aria-label="备注" />
      </label>
      {error && <div className="inline-error">{error}</div>}
      <button className="primary-btn" disabled={saving} onClick={() => void submit()}>
        {saving ? '保存中…' : tx ? '保存修改' : '记一笔'}
      </button>
    </Sheet>
  )
}

/* ---------------- 月度概览页 ---------------- */

/* ---------------- 设置页 ---------------- */
