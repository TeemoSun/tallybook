// 月度概览：页头（导出 CSV）→ 月结面板（复用流水同款）→ 支出/收入分类面板。
// 分类条以同方向总额为分母的真实占比；1280px 双列并排，390px 纵排。
import { useEffect, useState } from 'react'
import { api } from '../api'
import { monthOf, todayStr } from '../lib/date'
import { fmtCents } from '../lib/money'
import type { Breakdown, MonthStats } from '../types'
import { BalanceBand, EmptyState, ErrorBlock, HeaderDownloadLink, PageHeader, SkeletonLine } from '../ui'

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
              <span className="bar-figure num">{fmtCents(b.amount_cents)}</span>
            </div>
            <div
              className="bar-track"
              role="img"
              aria-label={`${b.category_name} ${fmtCents(b.amount_cents)}，占 ${pctText(b.amount_cents, total) || '0%'}`}
            >
              {ratio > 0 && <div className="bar-fill" style={{ width: `${ratio * 100}%` }} />}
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

function BreakdownPanel({
  title,
  items,
  emptyText,
  loading,
}: {
  title: string
  items: Breakdown[] | null
  emptyText: string
  loading: boolean
}) {
  return (
    <section className="panel" aria-label={title}>
      <div className="panel-head">
        <h2 className="panel-title">{title}</h2>
      </div>
      {loading ? (
        <div style={{ padding: 'var(--panel-pad)' }} aria-hidden="true">
          <SkeletonLine w={180} h={18} />
          <div style={{ height: 12 }} />
          <SkeletonLine w={140} h={18} />
        </div>
      ) : items ? (
        <BarList items={items} emptyText={emptyText} />
      ) : null}
    </section>
  )
}

export function OverviewPage({ month, onMonth }: { month: string; onMonth: (m: string) => void }) {
  const [stats, setStats] = useState<MonthStats | null>(null)
  const [statsMonth, setStatsMonth] = useState<string | null>(null)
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
        if (!staleReq) setError(e instanceof Error ? e.message : String(e))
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
      <PageHeader
        title="月度概览"
        action={<HeaderDownloadLink label="导出 CSV" href={api.exportCsvUrl(month)} title={`下载 ${month} 流水 CSV`} />}
      />

      <BalanceBand
        month={month}
        onMonth={onMonth}
        currentMonth={currentMonth}
        income={shown ? shown.income_cents : null}
        expense={shown ? shown.expense_cents : null}
        balance={shown ? shown.balance_cents : null}
        loading={loading || (error !== '' && shown != null)}
        stale={error !== '' && shown != null}
        tint
      />

      {error && shown && (
        <div className="panel panel-gap">
          <ErrorBlock message={`更新失败，显示上次结果（${statsMonth}）。`} onRetry={() => setTick((t) => t + 1)} flat />
        </div>
      )}

      {/* 支出/收入分类面板：1280px 等宽并排（列距 28），手机与中屏纵排 */}
      <div className="breakdown-grid panel-gap">
        <BreakdownPanel
          title="支出分类"
          items={shown ? (shown.expense_breakdown ?? []) : null}
          emptyText="本月暂无支出"
          loading={!shown}
        />
        <BreakdownPanel
          title="收入分类"
          items={shown ? (shown.income_breakdown ?? []) : null}
          emptyText="本月暂无收入"
          loading={!shown}
        />
      </div>
    </div>
  )
}
