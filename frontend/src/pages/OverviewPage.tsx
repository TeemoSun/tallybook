import { useEffect, useState } from 'react'
import { api, centsToYuan, todayStr } from '../api'
import type { MonthStats } from '../types'
import { monthLabel, monthOf, shiftMonth } from '../lib/date'

export function OverviewPage() {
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
    <main className="page">
      <h1 className="large-title">月度概览</h1>
      <div className="subtitle-row">
        <button className="row-chevron" aria-label="上一月" onClick={() => setMonth(shiftMonth(month, -1))}>
          ‹
        </button>
        <span className="subtitle">{monthLabel(month)}</span>
        <button className="row-chevron" aria-label="下一月" onClick={() => setMonth(shiftMonth(month, 1))}>
          ›
        </button>
        <a
          style={{ fontSize: 14, marginLeft: 'auto' }}
          href={api.exportCsvUrl(month)}
          download={`tallybook-${month}.csv`}
        >
          导出 CSV
        </a>
      </div>

      {loading && !stats && <div className="empty">加载中…</div>}
      {error && (
        <div className="empty">
          <div className="inline-error">{error}</div>
          <button style={{ color: 'var(--blue-text)', fontSize: 15, minHeight: 44 }} onClick={() => setTick((t) => t + 1)}>
            重试
          </button>
        </div>
      )}
      {!loading && !stats && !error && <div className="empty">本月暂无数据</div>}
      {stats && (
        <>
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

          <h2 style={{ fontSize: 17, fontWeight: 600, margin: '6px 2px 10px' }}>支出分类</h2>
          <div className="group" style={{ padding: '6px 16px' }}>
            {stats.expense_breakdown?.length ? (
              stats.expense_breakdown.map((b) => (
                <div className="share-row" key={b.category_id ?? 'none'}>
                  <span className="share-name">{b.category_name}</span>
                  <div className="share-bar">
                    <div style={{ width: `${Math.max(4, (b.amount_cents / (maxShare || b.amount_cents)) * 100)}%` }} />
                  </div>
                  <span className="num share-amount">
                    {centsToYuan(b.amount_cents)}（{b.count}笔）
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
              <h2 style={{ fontSize: 17, fontWeight: 600, margin: '6px 2px 10px' }}>收入分类</h2>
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
                            background: 'var(--green)',
                          }}
                        />
                      </div>
                      <span className="num share-amount">{centsToYuan(b.amount_cents)}（{b.count}笔）</span>
                    </div>
                  ))
                })()}
              </div>
            </>
          ) : null}
        </>
      )}
    </main>
  )
}

