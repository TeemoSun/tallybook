// 设置表单的基线/草稿模型：集中实现只提交变更、回填、错误与离开守卫。
// 服务端语义：secret 键 GET 打码、PUT 空串=保持不变、未知键会被拒绝 →
// 基线里 secret 一律存空串（打码值永不进输入框），保存时只发送本会话修改过的键。
import { useCallback, useEffect, useRef, useState } from 'react'
import { api } from '../api'
import type { SettingsItem } from '../types'

export interface SettingMeta {
  secret: boolean
  has_value: boolean
  required: boolean
}

export interface SettingsGroup {
  /** 当前草稿值（secret 键永远只有本会话键入的内容） */
  values: Record<string, string>
  meta: Record<string, SettingMeta>
  loaded: boolean
  loadError: string
  dirty: boolean
  saving: boolean
  savingError: string
  /** 保存成功后的短状态（就地反馈） */
  savedTick: number
  setValue: (key: string, v: string) => void
  /** 只包含相对基线已修改字段的补丁 */
  patch: () => Record<string, string>
  save: () => Promise<boolean>
  /** 放弃修改：回到服务端基线 */
  reset: () => void
  /** 导航守卫：有未保存修改时返回 false */
  guardLeave: () => boolean
  reload: () => void
}

function toBaseline(items: SettingsItem[], keys: readonly string[]) {
  const v: Record<string, string> = {}
  const m: Record<string, SettingMeta> = {}
  for (const it of items) {
    if (!keys.includes(it.key)) continue
    v[it.key] = it.secret ? '' : it.value
    m[it.key] = { secret: it.secret, has_value: it.has_value, required: it.required }
  }
  return { v, m }
}

export function useSettingsGroup(keys: readonly string[]): SettingsGroup {
  const [values, setValues] = useState<Record<string, string>>({})
  const [baseline, setBaseline] = useState<Record<string, string>>({})
  const [meta, setMeta] = useState<Record<string, SettingMeta>>({})
  const [loaded, setLoaded] = useState(false)
  const [loadError, setLoadError] = useState('')
  const [saving, setSaving] = useState(false)
  const [savingError, setSavingError] = useState('')
  const [savedTick, setSavedTick] = useState(0)
  const [tick, setTick] = useState(0)

  // dirty 快照供同步守卫读取
  const dirtyRef = useRef(false)

  // 读取代次防护：慢响应不覆盖已切换的会话
  const genRef = useRef(0)
  useEffect(() => {
    const gen = ++genRef.current
    setLoaded(false)
    setLoadError('')
    api
      .settings()
      .then((items) => {
        if (genRef.current !== gen) return
        const { v, m } = toBaseline(items, keys)
        setBaseline(v)
        setValues({ ...v })
        setMeta(m)
        setLoaded(true)
      })
      .catch((e) => {
        if (genRef.current !== gen) return
        setLoadError(e instanceof Error ? e.message : String(e))
      })
  }, [keys, tick])

  const setValue = useCallback((key: string, v: string) => {
    setValues((prev) => ({ ...prev, [key]: v }))
  }, [])

  const dirty = Object.keys(values).some((k) => values[k] !== baseline[k])
  dirtyRef.current = dirty

  const patch = useCallback(() => {
    const out: Record<string, string> = {}
    for (const k of Object.keys(values)) {
      if (values[k] !== baseline[k]) out[k] = values[k]
    }
    return out
  }, [values, baseline])

  const save = useCallback(async (): Promise<boolean> => {
    const p = patch()
    if (Object.keys(p).length === 0) return true
    setSaving(true)
    setSavingError('')
    try {
      const items = await api.updateSettings(p)
      const { v, m } = toBaseline(items, keys)
      setBaseline(v)
      setValues((prev) => {
        // 保存成功：以返回配置为新基线；密钥输入清空（服务端已保存）
        const next = { ...prev }
        for (const k of Object.keys(v)) next[k] = v[k]
        return next
      })
      setMeta(m)
      setSavedTick((t) => t + 1)
      return true
    } catch (e) {
      setSavingError(e instanceof Error ? e.message : String(e))
      return false
    } finally {
      setSaving(false)
    }
  }, [patch, keys])

  const reset = useCallback(() => {
    setValues({ ...baseline })
    setSavingError('')
  }, [baseline])

  const guardLeave = useCallback(() => {
    // 同步守卫读取最新 dirty 快照
    return !dirtyRef.current
  }, [])

  return {
    values,
    meta,
    loaded,
    loadError,
    dirty,
    saving,
    savingError,
    savedTick,
    setValue,
    patch,
    save,
    reset,
    guardLeave,
    reload: () => setTick((t) => t + 1),
  }
}
