// 月度概览：首屏回答"这个月结余多少、收支各多少、占比最大的分类是什么"。
// 分类条以同方向总额为分母（真实占比）；月结横带与流水共用视觉。
import { useEffect, useState } from 'react'
import { api } from '../api'
import { monthOf, todayStr } from '../lib/date'
import { centsToYuan } from '../lib/money'
import type { Breakdown, MonthStats } from '../types'
import { BalanceBand, EmptyState, ErrorBlock, MonthNav, SkeletonLine } from '../ui'

function pctText(amount: number, total: number): string {
  if (total <= 0) return ''
  const pct = (amount / total) * 100
  if (pct < 0.1) return '<0.1%'
  return `${pct.toFixed(1)}%`
}

function BarList({ items, emptyText }: { items: Breakdown[]; emptyText: string }) {
  const total = items.reduce((s, b) => s + b.amount_cents, 0)
  if (items.length === 0) return <EmptyState title={emptyText} />
  return (
    <ul className="bar-list">
      {items.map((b) => {
        const ratio = total > 0 ? b.amount_cents / total : 0
        return (
          <li className="bar-row" key={b.category_id ?? 'none'}>
            <div className="bar-line-1">
              <span className="bar-name">{b.category_name}</span>
              <span className="bar-figure num">{centsToYuan(b.amount_cents)}</span>
            </div>
            <div
              className="bar-track"
              role="img"
              aria-label={`${b.category_name} ${centsToYuan(b.amount_cents)} 元，占 ${pctText(b.amount_cents, total)}`}
            >
              {ratio > 0 && <div className="bar-fill" style={{ width: `${Math.max(2, ratio * 100)}%` }} />}
            </div>
            <div className="bar-line-2">
              <span>{b.count} 笔</span>
              <span className="num">{pctText(b.amount_cents, total)}</span>
            </div>
          </li>
        )
      })}
    </ul>
  )
}

export function OverviewPage({ month, onMonth }: { month: string; onMonth: (m: string) => void }) {
  const [stats, setStats] = useState<MonthStats | null>(null)
  const [statsMonth, setStatsMonth] = useState<string | null>(null) // 旧数字的归属月
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const [tick, setTick] = useState(0)

  const currentMonth = monthOf(todayStr())

  useEffect(() => {
    let staleReq = false
    setError('')
    setLoading(true)
    api
      .stats(month)
      .then((s) => {
        if (staleReq) return
        setStats(s)
        setStatsMonth(month)
      })
      .catch((e) => {
        if (!staleReq) setError(e instanceof Error ? e.message : String(e)) // 同月刷新失败：显示错误并保留旧数字
      })
      .finally(() => {
        if (!staleReq) setLoading(false)
      })
    return () => {
      staleReq = true
    }
  }, [month, tick])

  const sameMonth = statsMonth === month
  const shown = sameMonth ? stats : null

  return (
    <div className="page">
      <div className="page-head">
        <h1 className="page-title" tabIndex={-1}>
          月度概览
        </h1>
        <a
          className="btn btn--outline"
          href={api.exportCsvUrl(month)}
          download={`tallybook-${month}.csv`}
          aria-label={`导出 ${month.replace('-', ' 年 ')} 的 CSV`}
        >
          导出 CSV
        </a>
      </div>

      <MonthNav month={month} onMonth={onMonth} currentMonth={currentMonth} />

      {loading && !shown && (
        <div aria-hidden="true">
          <div className="balance-band">
            <SkeletonLine w={140} h={36} />
            <SkeletonLine w={90} h={20} />
            <SkeletonLine w={90} h={20} />
          </div>
          <SkeletonLine w={220} h={18} />
          <div style={{ height: 24 }} />
          <SkeletonLine w={180} h={18} />
        </div>
      )}

      {error && shown && (
        <div className="error-block" role="alert">
          <span>更新失败，显示上次结果（{statsMonth}）。</span>
          <button type="button" className="link-btn" onClick={() => setTick((t) => t + 1)}>
            重试
          </button>
        </div>
      )}
      {error && !shown && <ErrorBlock message={`概览读取失败：${error}`} onRetry={() => setTick((t) => t + 1)} />}

      {loading && shown && (
        <p className="load-note" role="status">
          正在刷新 {month.replace('-', ' 年 ')} 的数字…
        </p>
      )}

      {shown && (
        <>
          <BalanceBand income={shown.income_cents} expense={shown.expense_cents} balance={shown.balance_cents} />

          <div className="breakdown-grid">
            <section aria-labelledby="ov-expense">
              <h2 className="section-title" id="ov-expense">
                支出分类
              </h2>
              <BarList items={shown.expense_breakdown ?? []} emptyText="本月暂无支出" />
            </section>
            <section aria-labelledby="ov-income">
              <h2 className="section-title" id="ov-income">
                收入分类
              </h2>
              <BarList items={shown.income_breakdown ?? []} emptyText="本月暂无收入" />
            </section>
          </div>
        </>
      )}
    </div>
  )
}
