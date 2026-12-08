import { useEffect, useState } from 'react'
import { api } from '../api'

export function useSettingsGroup(keys: readonly string[]) {
  const [values, setValues] = useState<Record<string, string>>({})
  const [meta, setMeta] = useState<Record<string, { secret: boolean; has_value: boolean; required: boolean }>>({})
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [saved, setSaved] = useState(false)

  useEffect(() => {
    void api.settings().then((d) => {
      const v: Record<string, string> = {}
      const m: typeof meta = {}
      for (const it of d.items) {
        if (!keys.includes(it.key)) continue
        v[it.key] = it.secret ? '' : it.value
        m[it.key] = { secret: it.secret, has_value: it.has_value, required: it.required }
      }
      setValues(v)
      setMeta(m)
    })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  function setValue(key: string, v: string) {
    setValues((prev) => ({ ...prev, [key]: v }))
  }

  async function save() {
    setSaving(true)
    setError('')
    setSaved(false)
    try {
      await api.updateSettings(values)
      setSaved(true)
      window.setTimeout(() => setSaved(false), 2000)
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    } finally {
      setSaving(false)
    }
  }

  return { values, meta, setValue, save, saving, error, saved }
}

