// 消息保留：到期清理微信消息原文与回执记录，账本流水继续保留。
// 接受 1–365 整数；缩短期限时在保存按钮上方即时说明。
import { useMemo, useState } from 'react'
import type { Nav } from '../../App'
import { useSettingsGroup } from '../../hooks/useSettingsGroup'
import { Field, useConfirm } from '../../ui'
import { SettingsDetailLayout } from './SettingsIndex'
import { useLeaveGuard } from './guard'

const KEYS = ['retention.raw_days', 'retention.reply_days'] as const

function dayFieldError(v: string): string {
  if (!/^\d+$/.test(v.trim())) return '请输入整数天数'
  const n = Number(v.trim())
  if (n < 1 || n > 365) return '接受 1–365 的整数'
  return ''
}

export function RetentionSettingsPage({ nav }: { nav: Nav }) {
  const { confirm, dialog } = useConfirm()
  const g = useSettingsGroup(KEYS)
  useLeaveGuard(nav, { dirty: g.dirty, reset: g.reset }, confirm)

  const raw = g.values['retention.raw_days'] ?? ''
  const reply = g.values['retention.reply_days'] ?? ''
  const rawErr = useMemo(() => (raw === '' ? '' : dayFieldError(raw)), [raw])
  const replyErr = useMemo(() => (reply === '' ? '' : dayFieldError(reply)), [reply])

  const [shrinkingNote, setShrinkingNote] = useState(false)

  function onField(key: string, v: string, oldBaseline: string) {
    g.setValue(key, v)
    const nOld = Number(oldBaseline)
    const nNew = Number(v)
    if (/^\d+$/.test(v.trim()) && Number.isFinite(nOld) && nOld > 0 && nNew < nOld) setShrinkingNote(true)
    else setShrinkingNote(false)
  }

  async function save() {
    if (rawErr || replyErr) return
    const ok = await g.save()
    if (ok) setShrinkingNote(false)
  }

  return (
    <SettingsDetailLayout title="消息保留" active="retention" nav={nav}>
      <p className="callout callout--info">
        到期会清理微信消息原文与回执记录，账本流水继续保留。
      </p>
      {!g.loaded && !g.loadError && <p className="form-status">正在读取…</p>}
      {g.loadError && (
        <div className="error-block" role="alert">
          设置读取失败：{g.loadError}
          <button type="button" className="link-btn" onClick={g.reload}>
            重试
          </button>
        </div>
      )}
      {g.loaded && (
        <form
          className="form-card"
          noValidate
          onSubmit={(e) => {
            e.preventDefault()
            void save()
          }}
          aria-label="保留天数"
        >
          <Field label="微信消息原文" htmlFor="retention-raw" error={rawErr} help="按天保留，到期自动清理">
            <input
              id="retention-raw"
              className="input num"
              inputMode="numeric"
              autoComplete="off"
              value={raw}
              aria-invalid={rawErr ? true : undefined}
              onChange={(e) => onField('retention.raw_days', e.target.value, g.values['retention.raw_days'] ?? '')}
              style={{ maxWidth: 160 }}
            />
            <span className="key-hint">天</span>
          </Field>
          <Field label="回执记录" htmlFor="retention-reply" error={replyErr} help="按天保留，到期自动清理">
            <input
              id="retention-reply"
              className="input num"
              inputMode="numeric"
              autoComplete="off"
              value={reply}
              aria-invalid={replyErr ? true : undefined}
              onChange={(e) => onField('retention.reply_days', e.target.value, g.values['retention.reply_days'] ?? '')}
              style={{ maxWidth: 160 }}
            />
            <span className="key-hint">天</span>
          </Field>
          {shrinkingNote && (
            <p className="callout callout--warn" role="status" style={{ marginTop: 12 }}>
              缩短保留期后，超出的旧记录可能在后续清理时被移除。
            </p>
          )}
          {g.savingError && (
            <p className="form-status form-status--error" role="alert">
              {g.savingError}
            </p>
          )}
          <div className="form-actions form-actions--start" style={{ marginTop: 16 }}>
            <button type="submit" className="btn btn--primary" disabled={g.saving || !g.dirty}>
              {g.saving ? '保存中…' : '保存修改'}
            </button>
            <button type="button" className="btn" disabled={g.saving || !g.dirty} onClick={g.reset}>
              还原
            </button>
            {g.savedTick > 0 && !g.dirty && (
              <span className="form-status form-status--ok" role="status">
                已保存
              </span>
            )}
          </div>
        </form>
      )}
      {dialog}
    </SettingsDetailLayout>
  )
}
