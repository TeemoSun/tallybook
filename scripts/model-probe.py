#!/usr/bin/env python3
"""TallyBook 模型 API 探测脚本（M2 选型用）。

用法：
  TALLY_BASE_URL=... TALLY_API_KEY=... TALLY_MODEL=glm-5.3-flash python3 scripts/model-probe.py

只读探测：对一组记账解析用例跑 chat/completions，报告 JSON 有效率、
围栏情况、思考 token、延迟。不写任何业务数据，密钥不落盘。
"""
import json
import os
import re
import sys
import time
import urllib.request
import urllib.error

BASE = os.environ["TALLY_BASE_URL"].rstrip("/")
KEY = os.environ["TALLY_API_KEY"]
MODEL = os.environ.get("TALLY_MODEL", "glm-5.3-flash")
NOW = os.environ.get("TALLY_NOW", "2026-12-06 09:40 Asia/Shanghai")

SYS = f"""你是记账解析器。将用户消息解析为 JSON，只输出 JSON 本身，禁止 markdown 围栏。结构：
{{"intent":"record|plan|refund_or_transfer|out_of_scope","items":[{{"amount_evidence":"原文金额子串","direction_hint":"expense|income|unknown","category_hint":"简短中文分类","payment_hint":"","time_expression":"","note":""}}],"total_group":{{"evidence":"","item_notes":[]}} 或 null,"clarify":"歧义时要问的问题，无歧义为 null","scope_note":"转账/还款/退款等超范围提示，无则为 null"}}
规则：
1. amount_evidence 必须是用户原文的连续子串，后端会重新解析，不要自行计算金额。
2. 金额歧义（如"两瓶水3元"可能是总价也可能是单价）时 items 置空并在 clarify 提问。
3. 未来计划/预算 → intent=plan；退款/转账/还款 → intent=refund_or_transfer 并在 scope_note 说明。
4. 当前时间：{NOW}。"""

CASES = [
    ("明确单笔",   "午饭 28.5，支付宝"),
    ("相对日期",   "昨天买了双鞋 329"),
    ("收入",       "收到工资 6500"),
    ("多笔",       "咖啡 18，打车 22"),
    ("合计",       "午饭加咖啡一共 35"),
    ("总价歧义",   "买了两瓶水，3元"),
    ("缺金额",     "中午吃了饭"),
    ("计划",       "明天打算买键盘，预算 299"),
    ("退款",       "昨天那单退款 39"),
    ("转账范围",   "转给张三 500"),
    ("中文数字",   "午饭三十四块五毛"),
    ("复杂日期",   "12月3号打车 20"),
]


def call(text, extra=None, timeout=45):
    body = {
        "model": MODEL,
        "response_format": {"type": "json_object"},
        "messages": [
            {"role": "system", "content": SYS},
            {"role": "user", "content": text},
        ],
    }
    if extra:
        body.update(extra)
    req = urllib.request.Request(
        BASE + "/chat/completions",
        data=json.dumps(body).encode(),
        headers={"Authorization": f"Bearer {KEY}", "Content-Type": "application/json"},
    )
    t0 = time.monotonic()
    try:
        with urllib.request.urlopen(req, timeout=timeout) as r:
            latency = time.monotonic() - t0
            obj = json.loads(r.read())
    except urllib.error.HTTPError as e:
        return {"error": f"HTTP {e.code}: {e.read().decode(errors='replace')[:160]}", "latency": time.monotonic() - t0}
    except Exception as e:  # noqa: BLE001
        return {"error": f"{type(e).__name__}: {e}", "latency": time.monotonic() - t0}

    msg = obj["choices"][0]["message"]
    content = msg.get("content") or ""
    usage = obj.get("usage", {})
    reason = usage.get("completion_tokens_details", {}).get("reasoning_tokens")
    stripped = content.strip()
    fenced = stripped.startswith("```")
    if fenced:
        stripped = re.sub(r"^```(?:json)?\s*|\s*```$", "", stripped)
    try:
        parsed = json.loads(stripped)
        ok = True
    except Exception as e:  # noqa: BLE001
        parsed = None
        ok = False
        stripped = f"INVALID: {e}: {content[:120]!r}"
    return {
        "latency": latency,
        "ok": ok,
        "fenced": fenced,
        "prompt_tokens": usage.get("prompt_tokens"),
        "completion_tokens": usage.get("completion_tokens"),
        "reasoning_tokens": reason,
        "parsed": parsed,
        "content": stripped if not ok else None,
    }


VARIANTS = [
    ("default", None),
    ("thinking-disabled", {"thinking": {"type": "disabled"}}),
    ("effort-low-thinking", {"thinking": {"type": "enabled", "effort": "low"}}),
    ("reasoning_effort-low", {"reasoning_effort": "low"}),
]

ONLY = sys.argv[1:] if len(sys.argv) > 1 else None
for vname, extra in VARIANTS:
    print(f"\n===== 变体: {vname} (extra={extra}) =====")
    for label, text in CASES:
        if ONLY and label not in ONLY:
            continue
        r = call(text, extra)
        if "error" in r:
            print(f"  {label:6s} ✗ {r['error']}  ({r['latency']:.1f}s)")
            continue
        head = ""
        if r["ok"]:
            p = r["parsed"]
            items = p.get("items") or []
            ev = [i.get("amount_evidence") for i in items if isinstance(i, dict)]
            head = f"intent={p.get('intent')} evidence={ev} clarify={str(p.get('clarify'))[:24]}"
        else:
            head = r["content"]
        print(
            f"  {label:6s} {'✓' if r['ok'] else '✗BADJSON'} fence={int(r['fenced'])} "
            f"{r['latency']:4.1f}s tok={r['prompt_tokens']}+{r['completion_tokens']}(rs={r['reasoning_tokens']}) | {head}"
        )
