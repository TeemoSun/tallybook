// 模型解析：连接配置 → 高级设置（折叠） → 验证解析（测试连接 + 试解析）。
// 保存只提交变更字段；测试与试解析使用服务端已保存配置。
import { useEffect, useRef, useState } from 'react'
import type { Nav } from '../../App'
import { api } from '../../api'
import { useSettingsGroup } from '../../hooks/useSettingsGroup'
import type { ParseDraft, TestLlmResult } from '../../types'
import { Field, useConfirm } from '../../ui'
import { SettingsDetailLayout } from './SettingsIndex'
import { useLeaveGuard } from './guard'

const KEYS = ['llm.base_url', 'llm.api_key', 'llm.model', 'llm.effort', 'llm.timeout_ms'] as const

const EFFORT_OPTIONS = [
  { value: 'off', label: '关闭' },
  { value: 'low', label: '低' },
  { value: 'medium', label: '中' },
  { value: 'high', label: '高' },
]

function effortLabel(v: string): string {
  return EFFORT_OPTIONS.find((o) => o.value === v)?.label ?? v
}

function timeoutLabel(ms: string): string {
  const n = Number(ms)
  if (!Number.isFinite(n) || n <= 0) return '15 秒'
  return n % 1000 === 0 ? `${n / 1000} 秒` : `${n} 毫秒`
}

// 试解析结果的裁决展示：先裁决与证据，JSON 收进"查看技术详情"
function ParseResultView({ d }: { d: ParseDraft }) {
  const kindLabel: Record<string, string> = {
    record: '直接记账',
    query: '查询',
    clarify: '需要追问',
    void: '撤销流水',
    edit: '修改流水',
    confirm_op: '确认操作',
    out_of_scope: '无关消息',
    reply: '直接回复',
  }
  const dirLabel: Record<string, string> = { income: '收入', expense: '支出', unknown: '方向待确认' }
  return (
    <div className="callout callout--info" role="status">
      <p style={{ margin: '0 0 8px', fontWeight: 600 }}>
        裁决：{kindLabel[d.kind] ?? d.kind}
        {d.model_err ? '（模型不可用，本地兜底结果）' : ''}
      </p>
      {(d.kind === 'record' || d.entries?.length) && (
        <ul style={{ margin: 0, paddingLeft: 20 }}>
          {(d.entries ?? []).map((e, i) => (
            <li key={i} style={{ marginBottom: 4 }}>
              {dirLabel[e.direction] ?? e.direction} {e.amount_cents > 0 ? `${(e.amount_cents / 100).toFixed(2)} 元` : '金额待确认'}
              {e.category_hint ? `，分类提示：${e.category_hint}` : ''}
              {e.date ? `，日期：${e.date}` : ''}
              {e.evidence ? `。原文证据：“${e.evidence}”` : '。缺少原文证据'}
            </li>
          ))}
        </ul>
      )}
      {d.pending_op && (
        <p style={{ margin: '8px 0 0' }}>
          <span className="chip chip--warn">需在微信确认</span> {d.pending_op.summary}
          {d.pending_op.seq ? `（目标 #${d.pending_op.seq}）` : ''}
        </p>
      )}
      {d.kind === 'clarify' && d.clarify && <p style={{ margin: '8px 0 0' }}>追问：{d.clarify}</p>}
      {d.kind === 'query' && (
        <p style={{ margin: '8px 0 0' }}>
          {d.reply_text || '（无回复文本）'}
          {d.month ? `（关联月份：${d.month}）` : ''}
        </p>
      )}
      {d.reply_text && d.kind !== 'query' && <p style={{ margin: '8px 0 0' }}>{d.reply_text}</p>}
      <details style={{ marginTop: 8 }}>
        <summary style={{ cursor: 'pointer', fontSize: 12, color: 'var(--on-surface-tertiary)' }}>查看技术详情</summary>
        <pre style={{ fontSize: 12, whiteSpace: 'pre-wrap', overflowWrap: 'anywhere', margin: '8px 0 0' }}>
          {JSON.stringify(d, null, 1)}
        </pre>
      </details>
    </div>
  )
}

export function ModelSettingsPage({ nav }: { nav: Nav }) {
  const { confirm, dialog } = useConfirm()
  const g = useSettingsGroup(KEYS)
  useLeaveGuard(nav, { dirty: g.dirty, reset: g.reset }, confirm)

  const [testing, setTesting] = useState(false)
  const [testResult, setTestResult] = useState<{ ok: boolean; text: string } | null>(null)

  const [tryText, setTryText] = useState('')
  const [trying, setTrying] = useState(false)
  const [tryResult, setTryResult] = useState<{ d?: ParseDraft; error?: string } | null>(null)
  // 旧输入对应的慢响应与旧结果在新输入或保存后失效
  const tryGenRef = useRef(0)
  const savedTickRef = useRef(g.savedTick)

  const baseUrl = g.values['llm.base_url'] ?? ''
  const model = g.values['llm.model'] ?? ''
  const keyMeta = g.meta['llm.api_key']
  const timeoutMs = g.values['llm.timeout_ms'] ?? ''
  const effort = g.values['llm.effort'] ?? 'low'

  // 保存后使旧试解析/测试结果失效
  useEffect(() => {
    if (savedTickRef.current !== g.savedTick) {
      savedTickRef.current = g.savedTick
      setTryResult(null)
      setTestResult(null)
    }
  }, [g.savedTick])

  const missing = [!baseUrl && 'API 地址', !model && '模型名'].filter(Boolean) as string[]

  async function runTest() {
    if (testing) return
    if (g.dirty) {
      setTestResult({ ok: false, text: '保存修改后再测试。' })
      return
    }
    if (missing.length) {
      setTestResult({ ok: false, text: `缺少必填项：${missing.join('、')}` })
      return
    }
    setTesting(true)
    setTestResult(null)
    try {
      const r: TestLlmResult = await api.testLLM()
      setTestResult(
        r.ok
          ? { ok: true, text: `连接正常，耗时 ${r.latency_ms ?? '—'} ms；示例解析 intent=${r.intent}，${r.items ?? 0} 条。` }
          : { ok: false, text: r.error ? `失败：${r.error}` : '失败：未知原因' },
      )
    } catch (e) {
      setTestResult({ ok: false, text: e instanceof Error ? e.message : String(e) })
    } finally {
      setTesting(false)
    }
  }

  async function runTry() {
    if (trying || !tryText.trim()) return
    const gen = ++tryGenRef.current
    setTrying(true)
    setTryResult(null)
    try {
      const d = await api.parseTry(tryText.trim())
      if (tryGenRef.current !== gen) return // 旧输入的慢响应失效
      setTryResult({ d })
    } catch (e) {
      if (tryGenRef.current !== gen) return
      setTryResult({ error: e instanceof Error ? e.message : String(e) })
    } finally {
      if (tryGenRef.current === gen) setTrying(false)
    }
  }

  const firstKey = 'llm.base_url'

  return (
    <SettingsDetailLayout title="模型解析" active="model" nav={nav}>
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
          noValidate
          onSubmit={(e) => {
            e.preventDefault()
            void g.save()
          }}
        >
          {/* 连接配置 */}
          <section className="form-card" aria-label="连接配置">
            <h2 className="form-title">连接配置</h2>
            <Field
              label="API 地址"
              htmlFor={`${firstKey}-url`}
              help="OpenAI 兼容端点，例如 https://api.example.com/v1"
            >
              <input
                id={`${firstKey}-url`}
                className="input"
                type="url"
                autoComplete="off"
                spellCheck={false}
                value={baseUrl}
                onChange={(e) => g.setValue('llm.base_url', e.target.value)}
              />
            </Field>
            <Field label="模型名" htmlFor="llm-model">
              <input
                id="llm-model"
                className="input"
                autoComplete="off"
                spellCheck={false}
                value={model}
                onChange={(e) => g.setValue('llm.model', e.target.value)}
              />
            </Field>
            <Field
              label="API Key"
              htmlFor="llm-key"
              help={keyMeta?.has_value ? '已设置，留空保留' : '未设置'}
            >
              <input
                id="llm-key"
                className="input"
                type="password"
                autoComplete="new-password"
                spellCheck={false}
                value={g.values['llm.api_key'] ?? ''}
                placeholder={keyMeta?.has_value ? '留空保留当前 Key' : ''}
                onChange={(e) => g.setValue('llm.api_key', e.target.value)}
              />
            </Field>
          </section>

          {/* 高级设置：默认折叠并显示当前值 */}
          <details className="collapse" style={{ marginBottom: 24 }}>
            <summary>
              <span>高级设置</span>
              <span className="collapse-current num">
                {effortLabel(effort)}，{timeoutLabel(timeoutMs)}
              </span>
              <span className="collapse-caret" aria-hidden="true">
                ⌄
              </span>
            </summary>
            <div style={{ paddingTop: 16 }}>
              <Field label="思考强度" htmlFor="llm-effort">
                <select
                  id="llm-effort"
                  className="select"
                  value={effort}
                  onChange={(e) => g.setValue('llm.effort', e.target.value)}
                >
                  {EFFORT_OPTIONS.map((o) => (
                    <option key={o.value} value={o.value}>
                      {o.label}
                    </option>
                  ))}
                </select>
              </Field>
              <Field
                label="解析超时（毫秒）"
                htmlFor="llm-timeout"
                help="接受 1000–120000"
              >
                <input
                  id="llm-timeout"
                  className="input num"
                  inputMode="numeric"
                  autoComplete="off"
                  value={timeoutMs}
                  aria-invalid={timeoutMs !== '' && !/^\d+$/.test(timeoutMs) ? true : undefined}
                  onChange={(e) => g.setValue('llm.timeout_ms', e.target.value)}
                />
              </Field>
            </div>
          </details>

          {/* 共同页脚：保存修改 */}
          <div className="form-actions form-actions--start" style={{ marginBottom: 24 }}>
            <button type="submit" className="btn btn--primary" disabled={!g.dirty || g.saving}>
              {g.saving ? '保存中…' : '保存修改'}
            </button>
            <button type="button" className="btn" disabled={!g.dirty || g.saving} onClick={g.reset}>
              还原
            </button>
            {g.savedTick > 0 && !g.dirty && (
              <span className="form-status form-status--ok" role="status">
                已保存
              </span>
            )}
            {g.savingError && (
              <span className="form-status form-status--error" role="alert">
                {g.savingError}
              </span>
            )}
          </div>
        </form>
      )}

      {/* 验证解析 */}
      <section className="form-card" aria-label="验证解析">
        <h2 className="form-title">验证解析</h2>
        <p className="form-status" style={{ marginBottom: 12 }}>
          测试和试解析使用服务端已保存的配置{g.dirty ? '；当前有未保存修改，测试前请先保存。' : '。'}
        </p>
        <div className="form-actions form-actions--start" style={{ marginBottom: 16 }}>
          <button type="button" className="btn btn--outline" disabled={testing} onClick={() => void runTest()}>
            {testing ? '测试中…' : '测试连接'}
          </button>
          {testResult && (
            <span className={`form-status ${testResult.ok ? 'form-status--ok' : 'form-status--error'}`} role="status">
              {testResult.text}
            </span>
          )}
        </div>
        <hr className="divider" style={{ margin: '16px 0' }} />
        <Field label="试解析一条消息" htmlFor="try-text" help="试解析只生成预览，不入账。">
          <textarea
            id="try-text"
            className="textarea"
            value={tryText}
            placeholder="昨天午饭 28.50 元，微信支付"
            onChange={(e) => setTryText(e.target.value)}
          />
        </Field>
        <div className="form-actions form-actions--start">
          <button
            type="button"
            className="btn btn--outline"
            disabled={trying || !tryText.trim()}
            onClick={() => void runTry()}
          >
            {trying ? '解析中…' : '试解析'}
          </button>
        </div>
        {tryResult?.error && (
          <div className="error-block" role="alert" style={{ marginTop: 12 }}>
            试解析失败：{tryResult.error}
          </div>
        )}
        {tryResult?.d && (
          <div style={{ marginTop: 12 }}>
            <ParseResultView d={tryResult.d} />
          </div>
        )}
      </section>
      {dialog}
    </SettingsDetailLayout>
  )
}
