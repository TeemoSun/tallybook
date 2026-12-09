---
name: TallyBook
description: 自托管单人轻账本——纸白账册：纸白底、墨色排版、低饱和青墨强调，横线与金额列承担层级，一部用于核账的数字账册
colors:
  primary: "#23645c"
  on-primary: "#fffdfa"
  surface: "#f7f5ef"
  surface-container: "#fffdfa"
  surface-muted: "#eeeae1"
  on-surface: "#232a27"
  on-surface-variant: "#4d5751"
  on-surface-tertiary: "#626b63"
  outline-variant: "#d9d4c9"
  control-border: "#827d71"
  surface-selected: "#e2eee8"
  chart-fill: "#486e64"
  income-text: "#326448"
  warning-text: "#865317"
  error-text: "#9d4037"
typography:
  display:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "32px"
    fontWeight: 700
    lineHeight: "40px"
    letterSpacing: "0.01em"
  section:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "18px"
    fontWeight: 600
    lineHeight: "26px"
  balance:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "44px"
    fontWeight: 700
    lineHeight: "52px"
  body:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "16px"
    fontWeight: 400
    lineHeight: "24px"
  sub:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "14px"
    fontWeight: 500
    lineHeight: "20px"
  micro:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "12px"
    fontWeight: 400
    lineHeight: "18px"
rounded:
  chip: "4px"
  control: "8px"
  dialog: "14px"
  band: "10px"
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

**North Star: 一本用于核账的数字账册——纸白底、墨色排版、低饱和青墨。**

接近账册的特征来自行基线、日期分组、编号和金额的机械对齐，不来自卡片与阴影。层级靠排版与横线：实底顶栏、稳定的导航下缘、日组分隔线；交互重点由青墨（`--primary`）集中表达。月结用一条有细线边界的浅色带，分类明细用短条和数字，其余大面积保持近纸白或墨炭色。

**Key Characteristics:**
- 色彩角色制：CSS 一律引用语义变量，禁止裸色值；收入/待处理/错误各走文字变体（`--income-text` / `--warning-text` / `--error-text`）
- 每一个数字——金额、净额、统计值、占比、编号——挂在 `.num`（tabular-nums）下；金额统一 `¥` 符号 + 千分位 + 两位小数；方向永远"符号＋颜色"双编码
- 账页行：桌面表头为 **编号 / 事项 / 时刻 / 金额**，手机两列紧凑排布；撤销行保留原位与编号（灰化 + 删除线 + "已撤销"标签）
- 触控目标 ≥44px；输入与按钮圆角 8px，对话框 14px，状态小标签 4px；阴影只属于覆盖层（对话框、编辑面板）
- 动效只用于切换与面板反馈（约 120–180ms），遵循减少动态效果设置；状态默认即时切换
- `?theme=light|dark` 验收开关；默认跟随系统，主题切换同时更新 `color-scheme`

## Colors

### Role 表（浅色 / 暗色）

| 角色 | 浅色 | 暗色 | 用途 |
|---|---|---|---|
| `--surface` | #f7f5ef | #191e1c | 页面底色 |
| `--surface-container` | #fffdfa | #222724 | 输入、对话框、扫码与编辑面板 |
| `--surface-muted` | #eeeae1 | #2d3530 | 月结区、悬停、图表轨道 |
| `--on-surface` | #232a27 | #eaece5 | 主文字、支出、结余 |
| `--on-surface-variant` | #4d5751 | #c1c9bf | 说明、标签 |
| `--on-surface-tertiary` | #626b63 | #a4afa6 | 编号、时间、次要信息 |
| `--outline-variant` | #d9d4c9 | #444d47 | 分隔线 |
| `--control-border` | #827d71 | #818d84 | 控件识别所需的边线 |
| `--primary` | #23645c | #8dcdc0 | 主按钮、链接、焦点、选中下划线 |
| `--on-primary` | #fffdfa | #172921 | 主按钮文字 |
| `--surface-selected` | #e2eee8 | #2b3d37 | 选中与按下背景 |
| `--income-text` | #326448 | #96c9a8 | 收入数字、正常状态 |
| `--warning-text` | #865317 | #e4bd7d | 待处理、需要重新扫码 |
| `--error-text` | #9d4037 | #f3a6a0 | 错误与破坏性操作 |
| `--chart-fill` | #486e64 | #82af9f | 两组分类条填充（以标题区分收支） |

### Named Rules

**The One-Accent Rule.** 唯一强调色是青墨 `--primary`；强调的稀缺就是它的可用性。`--error-text` 是角色不是第二强调色——只在破坏性与错误语境出现。

**The Numbers-Wear-Color Rule.** 语义色只落在数字、方向符号、状态标签与数据条上，永不上按钮底色或大面积外观件；方向永远"符号＋颜色"双编码；彩色小字必须走 `*-text` 变体（≥4.5:1）。

**The Semantic-Variable Rule.** 颜色一律引用角色变量，CSS 里不许出现裸色值；换主题不改结构。

## Typography

**Font:** 系统无衬线栈 + 中文系统回退（-apple-system, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', …），无 webfont。金额与编号一律等宽数字特性（`.num`：tabular-nums）。

### 字阶

| 台阶 | 手机 | 桌面 | 字重 | 用途 |
|---|---|---|---|---|
| 页面标题 | 26/34 | 32/40 | 700 | 每页唯一主标题 |
| 结余大数字 | 32/40 | 44/52 | 700 | 概览与月结横带（唯一大数字） |
| 区块标题 | 18/26 | 同 | 600 | 表单区块、分类组 |
| 正文/输入 | 16/24 | 同 | 400–650 | 行标题、输入、按钮 |
| 标签/次要 | 14/20 | 同 | 500 | 字段标签、说明、日组标题 |
| 时间/编号 | 12/18 | 同 | 400 | 编号、时刻、最浅元信息 |

超长月总额按 44 → 36 → 28 → 20px 降档，宽度不足时允许在千分位组间换行。

### Named Rules

**The Tabular Ledger Rule.** 每一个数字都挂在 `.num` 下；列对齐是这本账可信的机械来源。

**The Copy-Is-Plain Rule.** 文案用动词、用用户的话；错误说清问题与恢复路径；副文用中文标点自然连接。

## Layout

| 视口 | 页边距与顶栏 | 内容编排 |
|---|---|---|
| 320–599px | 16px，顶栏约 52px，触控 ≥44px | 单列；编辑占满视口 |
| 600–1023px | 24px，顶栏 56px | 主内容居中，读取列最多 760px |
| ≥1024px | 32px+，顶栏 56px | 全站内容对齐 1120px 网格；流水=主账列+272px 月结列（列距 32）；概览并列收支明细；设置目录两列，子页 192px 目录+正文（表单正文最多 640px） |

**固定 chrome：** 实底顶栏（surface 底 + 下缘分隔线）：左侧 TallyBook 字标，右侧三个文字链接；当前入口用字重 + 青墨下划线标出（`aria-current="page"`）。无底部标签栏、无悬浮按钮、无滚动替换标题。

**流水首屏信息顺序：** 标题和操作 → 月份 → 月结 → 最近记录；桌面月结在右列与第一组流水顶端对齐。

## Elevation & Depth

实底页面与横线承担分区；阴影只属于覆盖层：

| 档位 | 用途 |
|---|---|
| 平面 | 页面、横带、行、输入（边线与底色显形） |
| 覆盖层 | 对话框与编辑面板：`0 12px 32px` 柔影 + 14px 圆角 |

月结横带：`--surface-muted` 底 + `--outline-variant` 细线边界 + 10px 圆角——"账册上的浅色带"，不是卡片堆叠。

## Shapes

| 档位 | 值 | 用途 |
|---|---|---|
| chip | 4px | 状态小标签（已撤销、已连接、需重扫） |
| control | 8px | 输入、按钮、选择器 |
| band | 10px | 月结横带、表单区块 |
| dialog | 14px | 对话框、编辑面板 |
| full | 9999px | 进度条轨道与填充 |

## Components

### 应用壳与导航

顶栏三链接（流水/概览/设置）；子页保持所属一级入口高亮，页内提供"返回设置/返回流水"。hash 路由，有效站内路径可复制/刷新/前进/后退；未知路径给"回到流水"；"跳到主内容"链接阻止 hash 误切换；切页后聚焦页面标题（程序化聚焦不画焦点框）。

### 月结横带（Balance Band）— 签名组件

一条浅色带：**本月结余**是唯一大数字（符号＋`¥`＋千分位），右侧收入/支出两个对齐的支持数字；负结余带减号并用 `--error-text`。手机先结余后并排收支；桌面横带可入流水右列。

### 账页行（Txn Row）— 签名组件

桌面四列：编号 12/18（tertiary）/ 事项两行制（标题 body 650：备注||分类；副文 sub tertiary：分类，支付方式·时刻）/ 时刻 / 金额右对齐（符号＋`¥`＋两位小数，收入绿、支出墨）。手机两列：左事项右金额+编号。撤销行：灰化+删除线+"已撤销" chip，保留原位与编号，不可聚焦。日组标题：**今天/昨天·M月D日** + 右侧当日净额（有游标时写"已加载小计"）。

### 编辑面板（Edit Panel）

原生 `dialog.showModal()`：桌面 560px 居中卡片，手机全屏；标题即焦点落点（"记一笔" / "编辑 #106"）。表单顺序：方向 → 金额 → 日期 → 分类 → 备注 → 更多信息（支付方式/时刻，有值默认展开）。页脚"取消/保存"；编辑态底部独立"撤销这笔流水"。保存成功显示返回编号；跨月给出"查看该月"。Esc/点背景/取消统一经未保存守卫（继续编辑/放弃修改，破坏性确认默认聚焦取消）。

### 表单字段（Field）

标签置顶（`label` 关联）、输入左对齐长文本；错误与帮助经 `aria-describedby` 就近显示；校验用实际契约（金额 0.01–99,999.99 两位小数；分类名 UTF-8 20 字节；保留期 1–365；超时 1000–120000ms）。密钥用密码框，"已设置，留空保留"只作说明——掩码永不进输入框。

### 设置目录与详情

目录行 = 名称 + 一行摘要 + 指向符号，整行链接；手机单列分组（微信记账/账本管理/系统），桌面两列。子页 192px 目录 + 正文；表单区块 10px 圆角细线框。设置表单走基线/草稿模型：只提交变更字段，保存成功以 PUT 返回值刷新基线并清空密钥输入；返回、一级导航与浏览器后退共享未保存守卫（继续编辑/放弃修改）。

### 分类占比条（Bar List）

分类名+金额（上行）、轨道+填充（中行）、笔数+占比（下行，右对齐）；分母为同方向总额，宽度即真实占比；极小占比显示 `<0.1%`；分母为零省略条。PC 行内并排，手机条独占一行。`--chart-fill` 双组同色，以标题区分收支。

### 确认框（Confirm）

原生 `dialog.showModal()`、14px 圆角、文案左对齐；破坏性确认默认聚焦取消；Esc=取消；叠层时最上层处理 Esc。统一处理放弃修改/撤销/删除/解绑确认。

### 状态件

chip 状态标签（4px 圆角，语义色文字）；骨架占位保留关键高度；空态明确对象与下一步（空月份首选操作是"记一笔"）；失败就地重试；轮询静默刷新不抢焦点，只有有意义的状态转移播报。

## Do's and Don'ts

### Do:

- **Do** 用语义变量说话；新数值先进 DESIGN.md 再进 CSS。
- **Do** 层级靠排版与横线：日组分隔线、竖直金额基线、字重阶梯。
- **Do** 每一个数字挂 `.num`；金额带 `¥` 与千分位；方向符号＋颜色双编码。
- **Do** 为每项请求安排加载/成功/空/失败/重试；旧数据保留时标明时间或归属。
- **Do** `:focus-visible` 2px 青墨环；`env(safe-area-inset-bottom)` 全程让位；`prefers-reduced-motion` 下禁用动效。

### Don't:

- **Don't** 卡片堆叠立层级、毛玻璃、渐变横幅、中点串、全大写 eyebrow、每区块 fade-in-up。
- **Don't** 给平面内容加阴影（The Flat Rule）；阴影只属于对话框与编辑面板。
- **Don't** 悬浮加号按钮、底部标签栏、滚动替换标题——入口在页头与顶栏。
- **Don't** 红/绿上外观件、第二强调色、裸色值直写 CSS、原色小字（必须 `*-text` 变体）。
- **Don't** 把掩码值或清除哨兵写进输入框/URL/诊断输出。
- **Don't** 装饰性动画或全局 transition；状态即时切换。
- **Don't** window.confirm/window.alert：确认走统一对话框组件。

## 断点与验收基准

| 检查 | 基准 |
|---|---|
| 视口 | 320×640 / 390×844 / 768×1024 / 1280×900 亮暗两色无横向溢出 |
| 对比度 | 文字 ≥4.5:1；焦点与控件边界 ≥3:1；主按钮文字约 6.78:1 / 8.45:1 |
| 触控 | ≥44px；手机常规流水行约 64px |
| 主题 | 跟随系统 + `?theme=light|dark` 开关，切换更新 `color-scheme` |
