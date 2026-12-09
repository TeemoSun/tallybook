// 流水分类：卡片顶栏放"流水分类"与"新增分类"，下方收支分段选择，分类行带 hue 图标。
// 管理页读取 include_disabled=1；新增编辑与危险操作在具体详情语境。
import { Fragment, useCallback, useEffect, useState } from 'react'
import type { Nav } from '../../App'
import { api } from '../../api'
import type { Category, Direction } from '../../types'
import { EmptyState, ErrorBlock, Field, LoadingRow, Seg, useConfirm, type ConfirmFn, CategoryIcon } from '../../ui'
import { SettingsDetailLayout, SettingsPanel } from './SettingsIndex'
import { IconChevronRight } from '../../icons'

const NAME_MAX_BYTES = 20

function byteLength(s: string): number {
  return new TextEncoder().encode(s).length
}

function nameError(name: string): string {
  const s = name.trim()
  if (!s) return '请输入分类名'
  if (byteLength(s) > NAME_MAX_BYTES) return '分类名过长（UTF-8 不超过 20 字节，中文约 6 个字），请缩短名称'
  return ''
}

function CategoryManager({
  cat,
  onDone,
  reload,
  confirm,
}: {
  cat: Category
  onDone: () => void
  reload: () => void
  confirm: ConfirmFn
}) {
  const [busy, setBusy] = useState<'toggle' | 'delete' | null>(null)
  const [err, setErr] = useState('')

  async function toggle() {
    setBusy('toggle')
    setErr('')
    try {
      await api.updateCategory(cat.id, { enabled: !cat.enabled })
      reload()
      onDone()
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e))
    } finally {
      setBusy(null)
    }
  }

  async function remove() {
    const ok = await confirm({
      title: `删除「${cat.name}」？`,
      message: '只有未被流水引用的分类可以删除；被引用时请改用停用。',
      confirmLabel: '删除',
      danger: true,
    })
    if (!ok) return
    setBusy('delete')
    setErr('')
    try {
      await api.deleteCategory(cat.id)
      reload()
      onDone()
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e))
    } finally {
      setBusy(null)
    }
  }

  const inUseRefused = err.includes('引用')

  return (
    <div className="callout callout--warn" role={err ? 'alert' : undefined}>
      <strong>
        {cat.name}（{cat.direction === 'expense' ? '支出' : '收入'}，{cat.enabled ? '启用中' : '已停用'}）
      </strong>
      <div className="form-actions form-actions--start" style={{ marginTop: 8, marginBottom: 0 }}>
        <button type="button" className="btn btn--outline" style={{ minWidth: 0 }} disabled={busy != null} onClick={() => void toggle()}>
          {busy === 'toggle' ? '处理中…' : cat.enabled ? '停用分类' : '启用分类'}
        </button>
        <button type="button" className="btn btn--danger-solid" style={{ minWidth: 0 }} disabled={busy != null} onClick={() => void remove()}>
          {busy === 'delete' ? '删除中…' : '删除分类'}
        </button>
        <button type="button" className="btn" style={{ minWidth: 0 }} onClick={onDone}>
          返回列表
        </button>
      </div>
      {err && (
        <p className="field-error" style={{ marginTop: 8, marginBottom: 0 }}>
          {err}
          {inUseRefused && (
            <>
              {'　'}
              <button type="button" className="link-btn" onClick={() => void toggle()}>
                停用分类
              </button>
            </>
          )}
        </p>
      )}
    </div>
  )
}

export function CategoriesSettingsPage({ nav }: { nav: Nav }) {
  const { confirm, dialog } = useConfirm()
  const [cats, setCats] = useState<Category[] | null>(null)
  const [error, setError] = useState('')
  const [tick, setTick] = useState(0)
  const [direction, setDirection] = useState<Direction>('expense')
  const [name, setName] = useState('')
  const [nameErr, setNameErr] = useState('')
  const [adding, setAdding] = useState(false)
  const [manageId, setManageId] = useState<number | null>(null)
  const [addedMsg, setAddedMsg] = useState(false)

  const reload = useCallback(() => setTick((t) => t + 1), [])

  useEffect(() => {
    let stale = false
    setError('')
    api
      .categories({ includeDisabled: true })
      .then((d) => {
        if (!stale) setCats(d)
      })
      .catch((e) => {
        if (!stale) {
          setCats([])
          setError(e instanceof Error ? e.message : String(e))
        }
      })
    return () => {
      stale = true
    }
  }, [tick])

  const list = cats ?? []
  const shown = list
    .filter((c) => c.direction === direction)
    .sort((a, b) => {
      if (a.enabled !== b.enabled) return a.enabled ? -1 : 1
      return a.sort - b.sort || a.id - b.id
    })
  const enabledCount = shown.filter((c) => c.enabled).length
  const managing = manageId != null ? list.find((c) => c.id === manageId) : null

  async function add() {
    const err = nameError(name)
    if (err) {
      setNameErr(err)
      return
    }
    setAdding(true)
    setNameErr('')
    try {
      await api.createCategory(direction, name.trim())
      setName('')
      setAddedMsg(true)
      window.setTimeout(() => setAddedMsg(false), 2000)
      reload()
    } catch (e) {
      setNameErr(e instanceof Error ? e.message : String(e))
    } finally {
      setAdding(false)
    }
  }

  return (
    <SettingsDetailLayout title="流水分类" active="categories" nav={nav}>
      {/* 列表卡片：顶栏 = 标题 + 新增分类入口（图1 屏5） */}
      <SettingsPanel
        title="流水分类"
        side={
          <div className="form-actions" style={{ gap: 8, marginBottom: 0 }}>
            {addedMsg && (
              <span className="form-status form-status--ok" role="status">
                已添加
              </span>
            )}
            <button
              type="button"
              className="btn btn--soft btn--head"
              style={{ minWidth: 0 }}
              onClick={() => {
                document.getElementById('cat-name')?.focus()
                document.querySelector<HTMLElement>('.cat-add-form')?.scrollIntoView({ block: 'center' })
              }}
            >
              新增分类
            </button>
          </div>
        }
      >
        {managing && (
          <div style={{ marginBottom: 16 }}>
            <CategoryManager cat={managing} onDone={() => setManageId(null)} reload={reload} confirm={confirm} />
          </div>
        )}

        {/* 收支选择 */}
        <div className="field">
          <span className="field-label">方向</span>
          <Seg
            value={direction}
            onChange={(v) => {
              setDirection(v)
              setNameErr('')
            }}
            options={[
              { value: 'expense', label: '支出' },
              { value: 'income', label: '收入' },
            ]}
            ariaLabel="分类方向"
          />
        </div>

        {error && <ErrorBlock message={`分类读取失败：${error}`} onRetry={reload} flat />}
        {!cats && !error && <LoadingRow label="正在读取…" />}
        {cats && shown.length === 0 && !error && <EmptyState title="这个方向还没有分类" hint="先在下方新增一个分类。" />}
        {cats && shown.length > 0 && (
          <div
            className="list-rows"
            style={{ margin: '8px calc(-1 * var(--panel-pad)) -4px', borderTop: '1px solid var(--row-divider)' }}
          >
            {shown.map((c, i) => (
              <Fragment key={c.id}>
                {i === enabledCount && (
                  <p className="subband settings-group-title" style={{ padding: '8px var(--panel-pad)', margin: 0 }}>
                    已停用
                  </p>
                )}
                <button
                  type="button"
                  className="list-row list-row--link"
                  style={{ padding: '12px var(--panel-pad)' }}
                  onClick={() => setManageId(c.id)}
                  aria-label={`管理分类 ${c.name}，${c.enabled ? '启用中' : '已停用'}`}
                >
                  <CategoryIcon name={c.name} square />
                  <span className="row-main">
                    <span className="row-title">{c.name}</span>
                  </span>
                  <span className="row-sub" style={{ whiteSpace: 'nowrap' }}>
                    {c.enabled ? '启用中' : '已停用'}
                  </span>
                  <span className="entry-arrow" aria-hidden="true">
                    <IconChevronRight size={16} />
                  </span>
                </button>
              </Fragment>
            ))}
          </div>
        )}
      </SettingsPanel>

      {/* 新增分类表单 */}
      <SettingsPanel title="新增分类">
        <form
          className="cat-add-form"
          noValidate
          onSubmit={(e) => {
            e.preventDefault()
            void add()
          }}
        >
          <div className="field">
            <span className="field-label">方向（新增的分类继承当前方向）</span>
            <Seg
              value={direction}
              onChange={(v) => {
                setDirection(v)
                setNameErr('')
              }}
              options={[
                { value: 'expense', label: '支出' },
                { value: 'income', label: '收入' },
              ]}
              ariaLabel="新增分类方向"
            />
          </div>
          <Field
            label={`分类名（${direction === 'expense' ? '支出' : '收入'}）`}
            htmlFor="cat-name"
            error={nameErr}
            help="最多 20 字节（中文约 6 个字）。"
          >
            <input
              id="cat-name"
              className="input"
              autoComplete="off"
              value={name}
              aria-invalid={nameErr ? true : undefined}
              aria-describedby={nameErr ? 'cat-name-err' : 'cat-name-help'}
              onChange={(e) => {
                setName(e.target.value)
                setNameErr('')
              }}
            />
          </Field>
          <div className="form-actions form-actions--start" style={{ marginBottom: 0 }}>
            <button type="submit" className="btn btn--primary" disabled={adding || !name.trim()} style={{ minWidth: 0 }}>
              {adding ? '添加中…' : '新增分类'}
            </button>
          </div>
        </form>
      </SettingsPanel>
      {dialog}
    </SettingsDetailLayout>
  )
}
