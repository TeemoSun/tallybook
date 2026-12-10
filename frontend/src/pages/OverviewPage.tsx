// 月度概览：大标题（导出 CSV）→ 月份条 → 月结卡 → 支出/收入分类卡（donut + 条目）。
// 分类条以同方向总额为分母的真实占比；桌面双列并排，390px 纵排。
import { useEffect, useState } from 'react'
import { api } from '../api'
import { fmtCents } from '../lib/money'
import { monthOf, todayStr } from '../lib/date'
import type { Breakdown, Insights, PeriodKind, RangeStats } from '../types'
import { BalanceBand, CategoryIcon, EmptyState, ErrorBlock, HeaderDownloadLink, MonthStrip, PageHeader, Seg, SkeletonLine } from '../ui'

function pctText(amount: number, total: number): string {
  if (total <= 0) return ''
  const pct = (amount / total) * 100
  if (pct < 0.1) return '<0.1%'
  return `${pct.toFixed(1)}%`
}

/* donut 段色：primary 由深到浅按占比分配，首段最饱和 */
const DONUT_STROKES = ['var(--primary)', 'var(--primary-light)', 'var(--primary-soft)', 'color-mix(in srgb, var(--primary) 38%, var(--surface-statement))']

function strokeOf(i: number): string {
  return DONUT_STROKES[Math.min(i, DONUT_STROKES.length - 1)]
}

function Donut({ items, total }: { items: Breakdown[]; total: number }) {
  const R = 54
  const C = 2 * Math.PI * R
  // 段间留 2% 缝隙视觉更干净；全月只有一段时画整环
  let acc = 0
  const segs = items
    .filter((b) => b.amount_cents > 0)
    .map((b, i) => {
      const ratio = total > 0 ? b.amount_cents / total : 0
      const seg = { i, ratio, offset: acc }
      acc += ratio
      return seg
    })
  return (
    <div className="donut-box">
      <svg viewBox="0 0 128 128" width="128" height="128" role="img" aria-label={`支出 ${fmtCents(total)} 环形图`}>
        {/* 轨道 */}
        <circle cx="64" cy="64" r={R} fill="none" stroke="var(--outline-variant)" strokeWidth="14" />
        {segs.map((s) => (
          <circle
            key={s.i}
            cx="64"
            cy="64"
            r={R}
            fill="none"
            stroke={strokeOf(s.i)}
            strokeWidth="14"
            strokeDasharray={`${Math.max(s.ratio * C - (segs.length > 1 ? 2.5 : 0), 0.8)} ${C}`}
            strokeDashoffset={-s.offset * C - (segs.length > 1 ? 1.25 : 0)}
            transform="rotate(-90 64 64)"
            strokeLinecap={s.ratio > 0.985 ? 'butt' : 'round'}
          />
        ))}
      </svg>
      <div className="donut-center">
        <span className="donut-center-figure num">{fmtCents(total)}</span>
        <span className="donut-center-label">总支出</span>
      </div>
    </div>
  )
}

function ExpenseDonutPanel({ items, loading }: { items: Breakdown[] | null; loading: boolean }) {
  const total = (items ?? []).reduce((s, b) => s + b.amount_cents, 0)
  const top = (items ?? []).filter((b) => b.amount_cents > 0).slice(0, 4)
  return (
    <section className="panel" aria-label="支出分类">
      <div className="panel-head">
        <h2 className="panel-title">支出分类</h2>
      </div>
      {loading ? (
        <div style={{ padding: 'var(--panel-pad)' }} aria-hidden="true">
          <SkeletonLine w={180} h={18} />
          <div style={{ height: 12 }} />
          <SkeletonLine w={140} h={18} />
        </div>
      ) : items && top.length > 0 ? (
        <div className="donut-wrap">
          <Donut items={top} total={total} />
          <div className="donut-legend">
            {top.map((b, i) => (
              <span className="legend-item" key={b.category_id ?? 'none'}>
                <span className="legend-dot" style={{ background: strokeOf(i) }} aria-hidden="true" />
                {b.category_name}
                <span className="legend-pct num">{pctText(b.amount_cents, total)}</span>
              </span>
            ))}
          </div>
        </div>
      ) : (
        <EmptyState title="本月暂无支出" />
      )}
    </section>
  )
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
              <CategoryIcon name={b.category_name} square />
              <span className="bar-name">
                {b.category_name}
                <span className="bar-count num">{b.count} 笔</span>
              </span>
              <span className="bar-figure num">{fmtCents(b.amount_cents)}</span>
            </div>
            <div
              className="bar-track"
              role="img"
              aria-label={`${b.category_name} ${fmtCents(b.amount_cents)}，占 ${pctText(b.amount_cents, total) || '0%'}`}
            >
              {ratio > 0 && <div className="bar-fill" style={{ width: `${ratio * 100}%` }} />}
            </div>
            <div className="bar-line-2" style={{ justifyContent: 'flex-end' }}>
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

// 期间切换：月（跟随月份条）/季/年（由所选月份推导）/全部
type OverviewPeriod = Extract<PeriodKind, 'month' | 'quarter' | 'year' | 'all'>

const PERIOD_TABS: { value: OverviewPeriod; label: string }[] = [
  { value: 'month', label: '月' },
  { value: 'quarter', label: '季' },
  { value: 'year', label: '年' },
  { value: 'all', label: '全部' },
]

// 由月份推导该口径的 value：月=YYYY-MM；季=YYYY-Qn；年=YYYY
function periodValueOf(period: OverviewPeriod, month: string): string | undefined {
  if (period === 'month') return month
  if (period === 'year') return month.slice(0, 4)
  if (period === 'quarter') {
    const q = Math.floor((Number(month.slice(5, 7)) - 1) / 3) + 1
    return `${month.slice(0, 4)}-Q${q}`
  }
  return undefined
}

// 口径标题（all 有专用文案，其余沿用月份条推导）
function periodTitle(period: OverviewPeriod, value?: string): string {
  switch (period) {
    case 'month':
      return `${value} 月结`
    case 'quarter':
      return `${value} 季度`
    case 'year':
      return `${value} 年度`
    case 'all':
      return '全部账单'
  }
}

/* ---------------- 洞察卡：均值/大额/趋势/事项/星期 ---------------- */

function InsightsPanel({ insights, period }: { insights: Insights | null; period: OverviewPeriod }) {
  return (
    <section className="panel section-gap" aria-label="洞察">
      <div className="panel-head">
        <h2 className="panel-title">洞察</h2>
      </div>
      {!insights ? (
        <div style={{ padding: 'var(--panel-pad)' }} aria-hidden="true">
          <SkeletonLine w={200} h={16} />
          <div style={{ height: 10 }} />
          <SkeletonLine w={160} h={16} />
        </div>
      ) : (
        <div className="insight-body">
          <div className="insight-metrics">
            <span className="insight-metric">
              支出均值 <b className="num">{fmtCents(insights.avg_expense_cents)}</b>
            </span>
            <span className="insight-metric">
              收入均值 <b className="num">{fmtCents(insights.avg_income_cents)}</b>
            </span>
          </div>
          {insights.big && insights.big.count > 0 && (
            <div className="insight-big">
              大额（≥{insights.big.min_text}）{insights.big.count} 笔，合计{' '}
              <b className="num">{fmtCents(insights.big.total_cents)}</b>
              <span className="insight-pct num">（占 {insights.big.share_pct.toFixed(0)}%）</span>
            </div>
          )}
          {insights.daily && insights.daily.peak_day && (
            <div className="insight-line">
              单日峰值 {insights.daily.peak_day} <b className="num">{fmtCents(insights.daily.peak_cents)}</b>；日均{' '}
              <b className="num">{fmtCents(insights.daily.avg_per_day_cents)}</b>
            </div>
          )}
          {insights.trend && insights.trend.months.length >= 2 && (
            <div className="insight-trend">
              {insights.trend.months.map((m) => (
                <span key={m.month} className="insight-trend-item num">
                  {m.month.slice(5)}月 {fmtCents(m.expense_cents)}
                </span>
              ))}
            </div>
          )}
          {insights.notes && insights.notes.length > 0 && (
            <div className="insight-line">
              最常花钱：
              {insights.notes.slice(0, 3).map((n, i) => (
                <span key={n.note}>
                  {i > 0 && '、'}
                  {n.note}×{n.count}
                </span>
              ))}
            </div>
          )}
          {insights.weekdays && insights.weekdays.length > 0 && (
            <div className="insight-line">
              {insights.weekdays[0].weekday}花得最多（{insights.weekdays[0].pct.toFixed(0)}%）
            </div>
          )}
          {period === 'all' && <div className="insight-line insight-muted">全部口径不提供趋势对比</div>}
        </div>
      )}
    </section>
  )
}

export function OverviewPage({ month, onMonth }: { month: string; onMonth: (m: string) => void }) {
  const [period, setPeriod] = useState<OverviewPeriod>('month')
  const [stats, setStats] = useState<RangeStats | null>(null)
  const [insights, setInsights] = useState<Insights | null>(null)
  // 请求指纹（口径+月份）：回包校验，慢响应不得覆盖新口径
  const [statsKey, setStatsKey] = useState<string | null>(null)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const [tick, setTick] = useState(0)

  const currentMonth = monthOf(todayStr())
  const value = periodValueOf(period, month)
  const reqKey = `${period}|${value ?? ''}`

  useEffect(() => {
    let staleReq = false
    setError('')
    setLoading(true)
    Promise.all([api.stats(period, { value }), api.insights(period, { value })])
      .then(([s, i]) => {
        if (staleReq) return
        setStats(s)
        setInsights(i)
        setStatsKey(reqKey)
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
  }, [reqKey, tick])

  const sameReq = statsKey === reqKey
  const shown = sameReq ? stats : null

  return (
    <div className="page">
      <PageHeader
        title="概览"
        action={<HeaderDownloadLink label="导出 CSV" href={api.exportCsvUrl(month)} title={`下载 ${month} 流水 CSV`} />}
      />

      <MonthStrip month={month} onMonth={onMonth} currentMonth={currentMonth} />

      {/* 期间切换（月/季/年跟随月份条推导；全部=记账以来） */}
      <div className="period-strip">
        <Seg
          value={period}
          options={PERIOD_TABS}
          onChange={setPeriod}
          ariaLabel="统计期间"
        />
        <span className="period-strip-title" aria-live="polite">
          {periodTitle(period, value)}
        </span>
      </div>

      <BalanceBand
        income={shown ? shown.income_cents : null}
        expense={shown ? shown.expense_cents : null}
        balance={shown ? shown.balance_cents : null}
        loading={loading || (error !== '' && shown != null)}
        stale={error !== '' && shown != null}
      />

      {error && shown && (
        <div className="panel panel-gap">
          <ErrorBlock
            message={`更新失败，显示上次结果（${periodTitle(period, value)}）。`}
            onRetry={() => setTick((t) => t + 1)}
            flat
          />
        </div>
      )}

      {/* 洞察卡：均值/大额/趋势/事项/星期（与统计同口径联动） */}
      <InsightsPanel insights={sameReq ? insights : null} period={period} />

      {/* 支出 donut + 支出/收入分类明细：桌面等宽并排，手机纵排 */}
      <div className="section-gap">
        <ExpenseDonutPanel items={shown ? (shown.expense_breakdown ?? []) : null} loading={!shown} />
      </div>
      <div className="breakdown-grid section-gap">
        <BreakdownPanel
          title="支出明细"
          items={shown ? (shown.expense_breakdown ?? []) : null}
          emptyText={period === 'all' ? '还没有支出' : '本期暂无支出'}
          loading={!shown}
        />
        <BreakdownPanel
          title="收入明细"
          items={shown ? (shown.income_breakdown ?? []) : null}
          emptyText={period === 'all' ? '还没有收入' : '本期暂无收入'}
          loading={!shown}
        />
      </div>
    </div>
  )
}
