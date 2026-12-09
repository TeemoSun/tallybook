import { useEffect, useRef, useState } from 'react'
import { api, centsToYuan, todayStr } from '../api'
import type { MonthStats } from '../types'
import { monthLabel, monthOf, shiftMonth } from '../lib/date'
import { TopBar, useScrolledPast } from '../ui'

export function OverviewPage() {
  const titleRef = useRef<HTMLHeadingElement>(null)
  const solid = useScrolledPast(titleRef)
  const [month, setMonth] = useState(monthOf(todayStr()))
  const [stats, setStats] = useState<MonthStats | null>(null)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const [tick, setTick] = useState(0)

  useEffect(() => {
    let stale = false
    setError('')
    setLoading(true)
    api
      .stats(month)
      .then((s) => {
        if (!stale) setStats(s)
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
  }, [month, tick])

  const maxShare = stats?.expense_breakdown?.[0]?.amount_cents ?? 0

  return (
    <div className="app">
      <TopBar title="月度概览" solid={solid} />
      <main className="page" id="main-content">
        <h1 className="large-title" ref={titleRef}>
          月度概览
        </h1>
        <div className="month-row">
          <button className="month-nav" aria-label="上一月" onClick={() => setMonth(shiftMonth(month, -1))}>
            ‹
          </button>
          <span className="month-label num">{monthLabel(month)}</span>
          <button className="month-nav" aria-label="下一月" onClick={() => setMonth(shiftMonth(month, 1))}>
            ›
          </button>
          <a className="btn-link" style={{ marginLeft: 'auto' }} href={api.exportCsvUrl(month)} download={`tallybook-${month}.csv`}>
            导出 CSV
          </a>
        </div>

        {loading && !stats && <div className="empty">加载中…</div>}
        {error && (
          <div className="empty">
            <div className="inline-error" role="alert">
              {error}
            </div>
            <button className="btn-link" onClick={() => setTick((t) => t + 1)}>
              重试
            </button>
          </div>
        )}
        {stats && (
          <>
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

            <h2 className="section-title">支出分类</h2>
            <div className="group" style={{ padding: '6px 16px' }}>
              {stats.expense_breakdown?.length ? (
                stats.expense_breakdown.map((b) => (
                  <div className="share-row" key={b.category_id ?? 'none'}>
                    <span className="share-name">{b.category_name}</span>
                    <div className="share-bar">
                      <div style={{ width: `${Math.max(4, (b.amount_cents / (maxShare || b.amount_cents)) * 100)}%` }} />
                    </div>
                    <span className="num share-amount">
                      {centsToYuan(b.amount_cents)}，{b.count}笔
                    </span>
                  </div>
                ))
              ) : (
                <div className="row-sub" style={{ padding: '12px 0' }}>
                  本月暂无支出
                </div>
              )}
            </div>

            {stats.income_breakdown?.length ? (
              <>
                <h2 className="section-title">收入分类</h2>
                <div className="group" style={{ padding: '6px 16px' }}>
                  {(() => {
                    const maxIncome = Math.max(...stats.income_breakdown.map((b) => b.amount_cents))
                    return stats.income_breakdown.map((b) => (
                      <div className="share-row" key={b.category_id ?? 'none'}>
                        <span className="share-name">{b.category_name}</span>
                        <div className="share-bar">
                          <div
                            style={{
                              width: `${Math.max(4, (b.amount_cents / maxIncome) * 100)}%`,
                              background: 'var(--income)',
                            }}
                          />
                        </div>
                        <span className="num share-amount">
                          {centsToYuan(b.amount_cents)}，{b.count}笔
                        </span>
                      </div>
                    ))
                  })()}
                </div>
              </>
            ) : null}
          </>
        )}
      </main>
    </div>
  )
}

