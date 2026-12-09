// 记账表单：新增与编辑共用（手机全屏模态居中标题+左上×；桌面居中卡片）。
// 首屏顺序：支出/收入 → 金额 → 日期 → 分类；备注在主字段之后；支付方式与时刻进"更多信息"。
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { api } from '../api'
import { centsToEditable, fmtCents, yuanFieldError, yuanToCents } from '../lib/money'
import { monthOf, todayStr } from '../lib/date'
import type { Category, Direction, Transaction, TxnInput } from '../types'
import { EditPanel, Field, Seg } from '../ui'
import { IconCalendar, IconChevronDown, IconPencil } from '../icons'

export function TxForm({
  open,
  tx,
  month,
  onCloseAttempt,
  onClosed,
  onSaved,
  onViewMonth,
  onVoidRequested,
  onDirtyChange,
}: {
  open: boolean
  tx: Transaction | null
  month: string
  /** Esc / 点背景 / 取消按钮：未保存修改时由调用方先弹确认阻止关闭 */
  onCloseAttempt: () => void
  onClosed: () => void
  /** 保存成功后回调（tx 为保存结果） */
  onSaved: (tx: Transaction) => void
  /** 交易日期跨月时跳到目标月份 */
  onViewMonth: (m: string) => void
  onVoidRequested: () => void
  /** 脏状态上报（供页面级导航守卫使用） */
  onDirtyChange?: (dirty: boolean) => void
}) {
  const [direction, setDirection] = useState<Direction>('expense')
  const [amount, setAmount] = useState('')
  const [categoryId, setCategoryId] = useState('')
  const [date, setDate] = useState(todayStr())
  const [time, setTime] = useState('')
  const [payment, setPayment] = useState('')
  const [note, setNote] = useState('')
  const [moreOpen, setMoreOpen] = useState(false)

  const [cats, setCats] = useState<Category[]>([])
  const [catsState, setCatsState] = useState<'loading' | 'ok' | 'error'>('loading')
  const [fieldErrors, setFieldErrors] = useState<{ amount?: string; date?: string }>({})
  const [blockError, setBlockError] = useState('')
  const [saving, setSaving] = useState(false)
  const [savedOk, setSavedOk] = useState<{ created: boolean; seq: number; month: string } | null>(null)
  const amountRef = useRef<HTMLInputElement>(null)
  const dateRef = useRef<HTMLInputElement>(null)

  const dirtyRef = useRef(false)
  const markDirty = () => {
    if (!dirtyRef.current) {
      dirtyRef.current = true
      onDirtyChange?.(true)
    }
  }
  const isDirty = useCallback(() => dirtyRef.current, [])

  const openRef = useRef(open)
  openRef.current = open

  // 打开时初始化；编辑已停用分类时保留原分类并提示重选
  useEffect(() => {
    if (!open) return
    dirtyRef.current = false
    onDirtyChange?.(false)
    setFieldErrors({})
    setBlockError('')
    setSavedOk(null)
    setSaving(false)
    if (tx) {
      setDirection(tx.direction)
      setAmount(centsToEditable(tx.amount_cents)) // 纯数编辑串（无千分位），原分值可原样提交
      setCategoryId(tx.category_id ? String(tx.category_id) : '')
      setDate(tx.txn_date)
      setTime(tx.txn_time ?? '')
      setPayment(tx.payment_method ?? '')
      setNote(tx.note ?? '')
      setMoreOpen(Boolean(tx.payment_method || tx.txn_time))
    } else {
      setDirection('expense')
      setAmount('')
      setCategoryId('')
      // 历史月份新增默认该月 1 日，日期字段可见
      setDate(month === monthOf(todayStr()) ? todayStr() : `${month}-01`)
      setTime('')
      setPayment('')
      setNote('')
      setMoreOpen(false)
    }
  }, [open, tx, month])

  // 分类只在打开时拉取（表单会话代次防护）
  useEffect(() => {
    if (!open) return
    setCatsState('loading')
    api
      .categories()
      .then((d) => {
        if (!openRef.current) return
        setCats(d.filter((c) => c.enabled))
        setCatsState('ok')
      })
      .catch(() => {
        if (!openRef.current) return
        setCats([])
        setCatsState('error')
      })
  }, [open])

  // 方向改变时清空方向不匹配的分类
  useEffect(() => {
    if (!open || !categoryId) return
    const c = cats.find((x) => String(x.id) === categoryId)
    if (c && c.direction !== direction) setCategoryId('')
  }, [direction, categoryId, cats, open])

  const origCat = tx?.category_id != null ? { id: tx.category_id, name: tx.category_name } : null
  const origCatMissing = origCat != null && catsState === 'ok' && !cats.some((c) => c.id === origCat.id)
  const dirCategories = useMemo(() => cats.filter((c) => c.direction === direction), [cats, direction])

  function focusFirstError(errs: { amount?: string; date?: string }) {
    if (errs.amount) amountRef.current?.focus()
    else if (errs.date) dateRef.current?.focus()
  }

  async function submit(): Promise<void> {
    setBlockError('')
    const errs: { amount?: string; date?: string } = {}
    const amountErr = yuanFieldError(amount)
    if (amountErr) errs.amount = amountErr
    if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) errs.date = '日期格式不正确'
    setFieldErrors(errs)
    if (errs.amount || errs.date) {
      requestAnimationFrame(() => focusFirstError(errs))
      return
    }
    if (saving) return // 防连击
    setSaving(true)
    const input: TxnInput = {
      direction,
      amount_cents: yuanToCents(amount),
      category_id: categoryId ? Number(categoryId) : null,
      txn_date: date,
      txn_time: time || undefined,
      payment_method: payment || undefined,
      note: note || undefined,
    }
    try {
      const saved = tx ? await api.updateTx(tx.id, input) : await api.createTx(input)
      if (!openRef.current) return
      dirtyRef.current = false
      setSavedOk({ created: !tx, seq: saved.seq, month: monthOf(saved.txn_date) })
      onSaved(saved)
    } catch (err) {
      if (!openRef.current) return
      setBlockError(err instanceof Error ? err.message : String(err))
    } finally {
      setSaving(false)
    }
  }

  function requestClose(): void {
    if (dirtyRef.current) {
      onCloseAttempt() // 未保存修改：调用方弹确认
      return
    }
    onClosed()
  }

  const footer = (
    <>
      {savedOk && (
        <p className="form-status form-status--ok" role="status">
          {savedOk.created ? `已记一笔，编号 #${savedOk.seq}。` : `#${savedOk.seq} 已更新。`}
        </p>
      )}
      {blockError && (
        <p className="form-status form-status--error" role="alert">
          {blockError}
        </p>
      )}
      <div className="form-actions form-actions--column">
        <button type="button" className="btn btn--primary" disabled={saving || savedOk != null} onClick={() => void submit()}>
          {saving ? '保存中…' : savedOk ? '已保存' : tx ? '保存修改' : '保存'}
        </button>
        <button type="button" className="link-btn" style={{ justifyContent: 'center' }} onClick={requestClose}>
          取消
        </button>
        {savedOk && savedOk.month !== month && (
          <button type="button" className="link-btn" style={{ justifyContent: 'center' }} onClick={() => onViewMonth(savedOk.month)}>
            查看该月
          </button>
        )}
        {savedOk && (
          <button type="button" className="link-btn" style={{ justifyContent: 'center' }} onClick={onClosed}>
            完成
          </button>
        )}
      </div>
    </>
  )

  /* 日期显示：native input[type=date] 视觉统一由控件样式承担 */
  const dateDisplay = date ? date.replaceAll('-', '/') : ''

  return (
    <EditPanel
      open={open}
      title={tx ? `编辑 #${tx.seq}` : '记一笔'}
      onCloseAttempt={onCloseAttempt}
      dirty={isDirty}
      footer={footer}
      closeLabel="关闭"
    >
      <form
        noValidate
        onSubmit={(e) => {
          e.preventDefault()
          void submit()
        }}
      >
        <Field label="方向" htmlFor="tx-direction">
          <div id="tx-direction">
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
              ariaLabel="收支方向"
            />
          </div>
        </Field>

        <Field
          label="金额（元）"
          htmlFor="tx-amount"
          error={fieldErrors.amount}
          help={amount && !fieldErrors.amount ? `将保存为 ${fmtCents(yuanToCents(amount))}` : undefined}
        >
          <input
            id="tx-amount"
            ref={amountRef}
            className="input num"
            inputMode="decimal"
            autoComplete="off"
            placeholder="0.00"
            value={amount}
            aria-invalid={fieldErrors.amount ? true : undefined}
            aria-describedby={fieldErrors.amount || (amount && !fieldErrors.amount) ? 'tx-amount-desc' : undefined}
            onChange={(e) => {
              setAmount(e.target.value)
              markDirty()
            }}
          />
        </Field>

        <Field label="日期" htmlFor="tx-date" error={fieldErrors.date}>
          <div className="input-iconwrap">
            <span className="input-icon" aria-hidden="true">
              <IconCalendar size={16} />
            </span>
            <input
              id="tx-date"
              ref={dateRef}
              className="input input--with-icon"
              type="date"
              value={date}
              aria-invalid={fieldErrors.date ? true : undefined}
              onChange={(e) => {
                setDate(e.target.value)
                markDirty()
              }}
            />
            {/* 视觉层：效果图式 2026/12/09（真实输入框透明覆盖，交互不变） */}
            <span className="input-date-veil num" aria-hidden="true">
              {dateDisplay}
              <span className="input-date-caret" style={{ right: 14 }} />
            </span>
          </div>
        </Field>

        <Field
          label="分类"
          htmlFor="tx-category"
          help={
            catsState === 'error'
              ? '分类加载失败，可选择"待分类"或稍后重试。'
              : origCatMissing
                ? `原分类「${origCat?.name}」已停用，请重选有效分类或选"待分类"。`
                : undefined
          }
        >
          <select
            id="tx-category"
            className="select"
            value={categoryId}
            aria-invalid={origCatMissing ? true : undefined}
            onChange={(e) => {
              setCategoryId(e.target.value)
              markDirty()
            }}
          >
            <option value="">待分类</option>
            {dirCategories.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
            {origCatMissing && origCat && <option value={String(origCat.id)}>{origCat.name}（已停用）</option>}
          </select>
        </Field>

        <Field label="备注" htmlFor="tx-note">
          <div className="input-iconwrap">
            <span className="input-icon" aria-hidden="true">
              <IconPencil size={16} />
            </span>
            <input
              id="tx-note"
              className="input input--with-icon"
              autoComplete="off"
              placeholder="午饭、打车…"
              value={note}
              onChange={(e) => {
                setNote(e.target.value)
                markDirty()
              }}
            />
          </div>
        </Field>

        <details className="collapse" open={moreOpen} onToggle={(e) => setMoreOpen((e.target as HTMLDetailsElement).open)}>
          <summary>
            <span>更多信息</span>
            <span className="collapse-caret" aria-hidden="true">
              <IconChevronDown size={16} />
            </span>
          </summary>
          <div style={{ paddingTop: 12 }}>
            <Field label="支付方式" htmlFor="tx-payment">
              <input
                id="tx-payment"
                className="input"
                autoComplete="off"
                placeholder="微信 / 支付宝 / 银行…"
                value={payment}
                onChange={(e) => {
                  setPayment(e.target.value)
                  markDirty()
                }}
              />
            </Field>
            <Field label="时刻" htmlFor="tx-time" help="可选，如 20:30">
              <input
                id="tx-time"
                className="input"
                type="time"
                value={time}
                onChange={(e) => {
                  setTime(e.target.value)
                  markDirty()
                }}
              />
            </Field>
          </div>
        </details>

        {tx && (
          <>
            <hr className="form-divider" />
            <button type="button" className="link-btn link-btn--danger" onClick={onVoidRequested}>
              撤销这笔流水
            </button>
          </>
        )}
      </form>
    </EditPanel>
  )
}
