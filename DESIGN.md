---
name: TallyBook
description: 自托管单人轻账本——iOS 质感的蓝紫单强调账本：白卡浅灰蓝画布、彩色分类图标块、金额一律墨色，底部标签栏与卡片化分区
colors:
  primary: "#6366f1"
  primary-text: "#4f46e5"
  on-primary: "#ffffff"
  surface: "#f6f7fa"
  surface-container: "#ffffff"
  surface-raised: "#f3f4fb"
  surface-statement: "#edefff"
  on-surface: "#111827"
  on-surface-variant: "#5c6773"
  on-surface-tertiary: "#5f6b7a"
  outline-variant: "#e5e7eb"
  control-border: "#d4d7e0"
  primary-light: "#eef0ff"
  on-primary-light: "#4348c2"
  warning-text: "#92580a"
  warning-surface: "#fdf1dd"
  error-text: "#c22f3c"
  error-surface: "#fbe7ea"
  chart-fill: "#6366f1"
typography:
  display:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "22px"
    fontWeight: 700
    lineHeight: "28px"
    letterSpacing: "0.01em"
  section:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "17px"
    fontWeight: 600
    lineHeight: "24px"
  balance:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "28px"
    fontWeight: 700
    lineHeight: "36px"
  body:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "15px"
    fontWeight: 400
    lineHeight: "22px"
  sub:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "14px"
    fontWeight: 500
    lineHeight: "20px"
  micro:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "11px"
    fontWeight: 400
    lineHeight: "16px"
rounded:
  chip: "9999px"
  control: "12px"
  panel: "16px"
  icon: "10px"
  full: "9999px"
spacing:
  space1: "4px"
  space2: "8px"
  space3: "12px"
  space4: "16px"
  space6: "24px"
  space8: "32px"
  space12: "48px"
---

# Design System: TallyBook

## Overview

**North Star: 一部 iOS 质感的蓝紫单强调账本——白卡浮在浅灰蓝画布上，彩色分类图标块承担辨识，金额一律墨色。**

接近原生记账 App 的特征来自：8pt 网格上的白卡（16px 圆角、轻阴影、1px 描边）、淡紫蓝月结卡、hue 只落在 24–32px 分类图标块上、底部标签栏（手机）。层级靠卡片分区与字重阶梯，交互强调由蓝紫（`--primary` 一族）集中表达。

**Key Characteristics:**
- 色彩角色制：CSS 一律引用语义变量，禁止裸色值；分类色相走 `.cat-hue--*` 块（浅色=浅底深线条，深色=统一蓝紫族）
- 每一个数字挂在 `.num`（tabular-nums）下；金额统一 `¥` + 千分位 + 两位小数、`−`(U+2212)；**金额一律墨色，方向靠符号**（+/−）
- 手机 <600px 底部标签栏（流水/概览/设置，毛玻璃+安全区）；≥600px 顶栏导航
- 触控 ≥44px；按钮/输入 12px 圆角、卡片 16px；卡片轻阴影，覆盖层重阴影
- 图标全部内联 SVG（`icons.tsx`，24 网格 stroke 1.7），无 emoji、无图标库
- `?theme=light|dark` 验收开关；默认跟随系统，主题切换同时更新 `color-scheme`

## Colors

### Role 表（浅色 / 暗色）

| 角色 | 浅色 | 暗色 | 用途 |
|---|---|---|---|
| `--surface` | #f6f7fa | #0b0f17 | 页面画布 |
| `--surface-container` | #ffffff | #141a24 | 卡片、顶栏、对话框 |
| `--surface-raised` | #f3f4fb | #1d2533 | 分区带、图标浅底、次要按钮 |
| `--surface-statement` | #edefff | #1a2138 | 月结淡紫蓝卡 |
| `--on-surface` | #111827 | #eceff7 | 标题、金额、正文 |
| `--on-surface-variant` | #5c6773 | #a7afc2 | 说明、标签（≥4.5:1） |
| `--on-surface-tertiary` | #5f6b7a | #99a2b6 | 时间、编号、净额 |
| `--outline-variant` | #e5e7eb | #2a3444 | 卡片描边、分隔线、进度轨道 |
| `--control-border` | #d4d7e0 | #3a4557 | 输入/分段控件边线 |
| `--primary` | #6366f1 | #a6b4ff | 主按钮、donut 主段、进度条、焦点 |
| `--primary-text` | #4f46e5 | #b7c1ff | 白底上的链接、当前 tab 文字（≥4.5:1） |
| `--primary-light` | #eef0ff | #2a3558 | 次要按钮底、分段选中底 |
| `--on-primary-light` | #4348c2 | #c6d0ff | 浅蓝底上的文字与图标 |
| `--warning-text / --warning-surface` | #92580a / #fdf1dd | #f5b544 / rgba | 待处理、需要重新扫码 |
| `--error-text / --error-surface` | #c22f3c / #fbe7ea | #f4727f / rgba | 错误文案、危险按钮（浅红底红字） |
| `--chart-fill` | #6366f1 | #a6b4ff | 分类进度条填充 |

### 分类色相（hue 只落在图标块上）

浅色：餐饮橙 #ea7a1e · 交通蓝 #3b6fe0 · 购物/待分类蓝紫 #5759d6 · 居住绿 #199a67 · 娱乐紫 #9636cf · 医疗红 #d24a4a · 日用/工资琥珀 #b17a12 · 通讯青 #1991ab · 转账/还款/退款石板 #5f6c85 · 其他灰 #5d6675（底为各自 10% 浅色）。
深色统一为蓝紫族（评审板"单一蓝紫强调"）：底 rgba(166,180,255,.14–.16)，线条 #a6b4ff 一族。

### Named Rules

**The One-Accent Rule.** 交互强调唯一来自蓝紫一族（primary / primary-light / surface-icon）；彩色只出现在分类图标块，不参与交互语义。

**The Ink-Money Rule.** 金额一律墨色，方向靠 +/− 符号表达；红/绿不再编码收支。

**The Semantic-Variable Rule.** 颜色一律引用角色变量；分类 hue 经 `.cat-hue--*` 块映射，CSS 不写裸色值。

## Typography

**Font:** 系统无衬线栈 + 中文系统回退，无 webfont。金额、编号、统计一律 `.num`（tabular-nums）。

### 字阶（8pt 体系 · H1 28 / H2 22 / H3 17 / Body 15 / Caption 13）

| 台阶 | 手机 | 桌面 | 字重 | 用途 |
|---|---|---|---|---|
| 结余大数字 (H1) | 28/36 | 34/42 | 700 | 月结卡主数字 |
| 页面标题 (H2) | 22/28 | 26/34 | 700 | 每页唯一主标题 |
| 卡片标题 (H3) | 17/24 | 同 | 600 | 卡片标题、分组标题 |
| 正文 | 15/22 | 同 | 400–650 | 行标题、输入、按钮 |
| Caption | 13/18 | 同 | 400–600 | 标签、时间、编号、净额 |
| Micro | 11/16 | 同 | 400–600 | 金额下编号、tab 文字 |

### Named Rules

**The Tabular Ledger Rule.** 每一个数字都挂在 `.num` 下；列对齐是这本账可信的机械来源。

**The Copy-Is-Plain Rule.** 文案用动词、用用户的话；错误说清问题与恢复路径；加载态以 … 收尾。

## Layout

| 视口 | 页边距 | 内容编排 |
|---|---|---|
| 320–599px | 16px，底栏 56px+安全区 | 单列卡片流；底部标签栏；编辑占满视口 |
| 600–1023px | 24px | 主内容居中，顶栏导航 |
| ≥1024px | 32px | 1120px 网格；概览收支双列；设置子页 192px 目录+正文（表单 ≤640px） |

**固定 chrome：** 顶栏（毛玻璃白底+发丝线）：左书本图标+TallyBook，右侧搜索/加号圆钮与（≥600px）三个胶囊导航链接；当前入口=浅蓝底胶囊。手机底部标签栏：三项（图标+文字），当前=蓝紫。

**流水首屏信息顺序：** 标题和操作 → 月份条（独立白卡）→ 月结卡 → 流水明细卡。

## Elevation & Depth

| 档位 | 用途 |
|---|---|
| 卡片 | 白底 + 1px 描边 + 16px 圆角 + `0 1px 2px rgba(17,24,39,.05), 0 4px 16px rgba(17,24,39,.04)` |
| 覆盖层 | 对话框与编辑面板：`0 16px 48px rgba(17,24,39,.24)` + 16px 圆角 |
| 深色 | 卡片阴影近无（`0 1px 2px rgba(0,0,0,.4)`），靠描边与抬升底色分层 |

## Shapes

| 档位 | 值 | 用途 |
|---|---|---|
| panel | 16px | 卡片、月份条、月结卡 |
| control | 12px | 按钮、输入、分段、下拉 |
| icon | 10px | 32px 分类管理图标块 |
| full | 9999px | 流水行图标块、tab、chip、进度条 |

## Components

### 应用壳与导航

手机底部标签栏 + 桌面顶栏胶囊链接；子页保持所属一级入口高亮，页内提供"返回设置/返回流水"。hash 路由可复制/刷新/前进/后退；未知路径给"回到流水"；"跳到主内容"链接；切页后聚焦页面标题。

### 月结卡（Balance Band）— 签名组件

淡紫蓝底（`--surface-statement`）圆角卡：**月度结余**是唯一大数字（H1），细内线下收入/支出两列（桌面三段横排，段间细线，数字底部同线）。金额一律墨色。

### 账页行（Txn Row）— 签名组件

行 = 28px 分类图标块（hue 圆形）+ 事项两行制（标题 body 550；副文 caption tertiary：支付方式）+ 右侧金额（+/−¥ 千分位）+ 金额下编号 #N（micro tertiary）。桌面六列：图标/编号/事项/分类/时刻/金额，配列头。撤销行：删除线+全灰+灰度图标+"已撤销" chip，保留原位与编号。日组带（浅灰底）：今天/昨天·M月D日 + 当日净额。

### 概览 donut（签名组件）

支出分类卡：128px SVG 环形图（`--primary` 由深到浅按占比分段，段间 2.5px 缝，轨道 `--outline-variant`），中心 ¥总额/总支出；右侧单列图例（色点+名称+占比）。支出/收入明细卡：行 = 32px 方角图标块 + 名称+N笔 + 金额 + 4px 进度条（轨道 outline，填充 chart-fill）+ 占比右对齐。

### 编辑面板（Edit Panel）

原生 `dialog.showModal()`：桌面 560px 居中卡片（左对齐标题头），手机全屏（居中标题+左上 ×，`sheet-head`）。表单顺序：方向（分段：支出↗/收入↙，选中=浅蓝底）→ 金额 → 日期（日历图标+2026/12/09 视觉层）→ 分类 → 备注（铅笔图标）→ 更多信息折叠。页脚主按钮全宽+取消文字按钮（手机）；编辑态独立"撤销这笔流水"。保存成功返回编号；跨月"查看该月"。Esc/点背景/取消统一未保存守卫。

### 确认框（Confirm）

原生 dialog、16px 圆角、标题与文案居中、右下主/次按钮；手机双列等宽；破坏性=浅红底红字按钮、默认聚焦取消；Esc=取消。

### 设置目录与详情

组标签在卡片外上方（caption 灰）；行 = 32px 方角 hue 图标块 + 名称 + 摘要/状态 + ›。子页 192px 目录（胶囊高亮）+ 正文；表单契约不变（金额 0.01–99,999.99、分类名 20 字节、保留期 1–365、超时 1000–120000ms）。

### 分类管理

顶栏"新增分类"浅蓝钮；方向分段；行 = 32px hue 图标块 + 名称 + "启用中/已停用" + ›；已停用组以浅灰小标题隔开；管理动作（停用/删除/返回）在行内 callout 展开区。

### 状态件

chip 状态标签（胶囊）；骨架占位保留关键高度；空态明确对象与下一步；失败就地重试；轮询静默刷新不抢焦点。

## Do's and Don'ts

### Do:

- **Do** 用语义变量说话；新数值先进 DESIGN.md 再进 CSS。
- **Do** hue 只落在分类图标块；深色模式统一蓝紫族。
- **Do** 每一个数字挂 `.num`；金额带 ¥ 与千分位；方向符号编码。
- **Do** 卡片分区 + 8pt 间距（4/8/12/16/24/32）；触控 ≥44px；`env(safe-area-inset-bottom)` 全程让位。
- **Do** `:focus-visible` 2px 蓝紫环；`prefers-reduced-motion` 下禁用动效。

### Don't:

- **Don't** 红绿编码收支金额；第二交互强调色；裸色值直写 CSS。
- **Don't** 卡片套卡片（嵌套描边卡）；平面内容重阴影；渐变横幅；全大写 eyebrow。
- **Don't** 悬浮加号按钮（入口在顶栏圆钮与页头按钮）；滚动替换标题。
- **Don't** emoji 或外链图标库代替内联 SVG；装饰性动画或全局 transition。
- **Don't** window.confirm/window.alert：确认走统一对话框组件。
- **Don't** 把掩码值或清除哨兵写进输入框/URL/诊断输出。

## 断点与验收基准

| 检查 | 基准 |
|---|---|
| 视口 | 320×640 / 390×844 / 768×1024 / 1280×900 亮暗两色无横向溢出 |
| 对比度 | 文字 ≥4.5:1（variant 5.05–5.76 / tertiary 4.75–4.95 / primary-text 6.29，暗色全部 ≥6.8）；impeccable detect 0 findings |
| 触控 | ≥44px；手机流水行 ≥64px |
| 主题 | 跟随系统 + `?theme=light|dark` 开关，切换更新 `color-scheme` |
| 图标 | 全部内联 SVG（icons.tsx），分类 hue 块 28/32px |
