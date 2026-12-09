// 流水分类：支出/收入两个方向 + 新增分类；每行进入管理面板（停用/启用/删除）。
// 管理页读取 include_disabled=1；记账表单继续取可用分类。
import { Fragment, useCallback, useEffect, useState } from 'react'
import type { Nav } from '../../App'
import { api } from '../../api'
import type { Category, Direction } from '../../types'
import { EmptyState, ErrorBlock, LoadingRow, Seg, useConfirm, type ConfirmFn } from '../../ui'
import { SettingsDetailLayout } from './SettingsIndex'

// 分类名上限：UTF-8 字节 20（与后端一致），中文按 3 字节算约 6 字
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
      // 服务端拒绝删除引用中的分类：给出"停用分类"入口
      setErr(e instanceof Error ? e.message : String(e))
    } finally {
      setBusy(null)
    }
  }

  const inUseRefused = err.includes('引用')

  return (
    <div className="form-card" style={{ margin: '12px 0 24px' }} aria-label={`管理分类：${cat.name}`}>
      <h3 className="form-title">
        {cat.name} <span className="chip">{cat.direction === 'expense' ? '支出' : '收入'}</span>
        <span className={`chip ${cat.enabled ? 'chip--ok' : ''}`} style={{ marginLeft: 8 }}>
          {cat.enabled ? '启用中' : '已停用'}
        </span>
      </h3>
      <div className="form-actions form-actions--start">
        <button type="button" className="btn btn--outline" disabled={busy != null} onClick={() => void toggle()}>
          {busy === 'toggle' ? '处理中…' : cat.enabled ? '停用分类' : '启用分类'}
        </button>
        <button type="button" className="btn btn--outline btn--danger" disabled={busy != null} onClick={() => void remove()}>
          {busy === 'delete' ? '删除中…' : '删除分类'}
        </button>
        <button type="button" className="btn" onClick={onDone}>
          返回列表
        </button>
      </div>
      {err && (
        <div className="callout callout--warn" role="alert" style={{ marginTop: 12 }}>
          {err}
          {inUseRefused && (
            <>
              {'　'}
              <button type="button" className="link-btn" onClick={() => void toggle()}>
                停用分类
              </button>
            </>
          )}
        </div>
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
      if (a.enabled !== b.enabled) return a.enabled ? -1 : 1 // 先启用后停用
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
      <section className="form-card" aria-label="新增分类">
        <h2 className="form-title">新增分类</h2>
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
            ariaLabel="分类方向"
          />
        </div>
        <div className="field">
          <label className="field-label" htmlFor="cat-name">
            分类名（{direction === 'expense' ? '支出' : '收入'}）
          </label>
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
          <p className="help-text" id="cat-name-help">
            最多 20 字节（中文约 6 个字）。
          </p>
          {nameErr && (
            <p className="field-error" id="cat-name-err" role="alert">
              {nameErr}
            </p>
          )}
        </div>
        <div className="form-actions form-actions--start">
          <button type="button" className="btn btn--primary" disabled={adding || !name.trim()} onClick={() => void add()}>
            {adding ? '添加中…' : '新增分类'}
          </button>
          {addedMsg && <span className="form-status form-status--ok">已添加</span>}
        </div>
      </section>

      {managing && (
        <CategoryManager cat={managing} onDone={() => setManageId(null)} reload={reload} confirm={confirm} />
      )}

      <section aria-label={`${direction === 'expense' ? '支出' : '收入'}分类列表`}>
        <h2 className="section-title">{direction === 'expense' ? '支出分类' : '收入分类'}</h2>
        {error && <ErrorBlock message={`分类读取失败：${error}`} onRetry={reload} />}
        {!cats && !error && <LoadingRow label="正在读取…" />}
        {cats && shown.length === 0 && !error && (
          <EmptyState title="这个方向还没有分类" hint="先在上方新增一个分类。" />
        )}
        {cats && shown.length > 0 && (
          <div className="list-rows">
            {shown.map((c, i) => (
              <Fragment key={c.id}>
                {i === enabledCount && (
                  <p className="settings-group-title" style={{ paddingTop: 12 }}>
                    已停用
                  </p>
                )}
                <button
                  type="button"
                  className="list-row list-row--link"
                  onClick={() => setManageId(c.id)}
                  aria-label={`管理分类 ${c.name}，${c.enabled ? '启用中' : '已停用'}`}
                >
                  <span className="row-main">
                    <span className="row-title">{c.name}</span>
                    <span className="row-sub">{c.enabled ? '启用中' : '已停用，点入可恢复'}</span>
                  </span>
                  <span className="entry-arrow" aria-hidden="true">
                    ›
                  </span>
                </button>
              </Fragment>
            ))}
          </div>
        )}
      </section>
      {dialog}
    </SettingsDetailLayout>
  )
}
