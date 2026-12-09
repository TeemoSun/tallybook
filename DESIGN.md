---
name: TallyBook
description: 自托管单人轻账本——Apple 骨架（排版与留白立层级、iOS 分组列表与大标题）× M3 度量（字阶/间距/形状/触控目标全部用 M3 token）
colors:
  primary: "#007aff"
  on-primary: "#ffffff"
  primary-text: "#0062cc"
  surface: "#f2f2f7"
  surface-container: "#ffffff"
  surface-container-high: "#ffffff"
  on-surface: "#1c1c1e"
  on-surface-variant: "#6d6d72"
  on-surface-tertiary: "#aeaeb2"
  outline-variant: "rgba(60, 60, 67, 0.12)"
  error: "#ff3b30"
  error-text: "#d70015"
  income: "#34c759"
  income-text: "#177a33"
  state-hover: "rgba(120, 120, 128, 0.08)"
  state-press: "rgba(120, 120, 128, 0.12)"
  bar-track: "rgba(120, 120, 128, 0.08)"
typography:
  display:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "32px"
    fontWeight: 700
    lineHeight: "40px"
    letterSpacing: "0"
  headline:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "24px"
    fontWeight: 600
    lineHeight: "32px"
  stat:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "22px"
    fontWeight: 600
    lineHeight: "28px"
  title:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "16px"
    fontWeight: 600
    lineHeight: "24px"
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
  caption:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "12px"
    fontWeight: 400
    lineHeight: "16px"
  micro:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "11px"
    fontWeight: 500
    lineHeight: "16px"
rounded:
  focus: "4px"
  chip: "4px"
  control: "8px"
  card: "12px"
  dialog: "28px"
  full: "9999px"
spacing:
  space50: "4px"
  space100: "8px"
  space150: "12px"
  space200: "16px"
  space300: "24px"
  space400: "32px"
  space600: "48px"
---

# Design System: TallyBook

## Overview

**North Star: "一本安静的账"——Apple 的克制 × Material 3 的秩序。**

分工裁决（用户拍板）：**骨架来自 Apple HIG**——层级靠排版与留白立起来，不靠卡片堆叠；每个视图 1–2 个强调操作；用 style 而不是 size 区分主次；iOS 分组列表、大标题、底部三栏标签栏；文案用动词。**度量来自 Material 3**——字阶（含行高）、间距刻度、形状圆角档位、elevation 档位、色彩角色（primary / on-primary / surface / on-surface / error …）、触控目标全部取 M3 token，不发明数值。

两个平台都不出现的：navigation rail、tonal surface（Android 专属组件）；渐变横幅、毛玻璃卡片堆叠、"A · B · C" 中点串、全大写 eyebrow、每区块 fade-in-up、全站一个圆角、"→" 后缀按钮。网页就是网页——参照惯例，不搬控件。（修订：bottom sheet 与"撰写"FAB 有 Apple 本家先例（UISheetPresentationController、Mail/Notes 撰写钮），作为 iOS 制式保留。）

**Key Characteristics:**
- 色彩角色制：surface 托底、surface-container 承载、primary 唯一强调、error 破坏性、income 为账本自定义扩展角色；红绿只落在数字、符号、状态点与数据条
- iOS 分组列表语法 + 大标题 32/40；记账/编辑走**响应式表单动线**：移动端底部表单（sheet，iOS 制式）、桌面端居中对话框——同一内容两种承载
- 确认与提示统一走 **iOS Alert 制式**居中对话框（270px 栏宽、发丝分隔、角色配色）——window.confirm/alert 退役
- 全部数字 tabular-nums；方向永远"符号＋颜色"双编码；撤销行保留在列表里（灰化 + 删除线 + "已撤销"标签）
- 触控目标 ≥44px（M3 48dp 档位用于列表行）；间距只用 4/8/12/16/24/32/48；圆角只用 4/8/12/28/full 五档
- 状态层用 M3 数值：hover 0.08、press 0.12；卡片行列表完全平面（tone 分层，无阴影）；阴影只属于对话框与 FAB（elevation 3）

## Colors

色彩用 **M3 角色命名**（primary/on-*/surface/outline/error + 自定义 income），每个角色一张浅色值、一张暗色值，整体换挡。

### Role 表（浅色 / 暗色）

| 角色 | 浅色 | 暗色 | 用途 |
|---|---|---|---|
| `--primary` | #007aff | #0a84ff | 主按钮底、焦点环、选区、caret、accent-color——"可操作"的唯一强调色 |
| `--on-primary` | #ffffff | #ffffff | 主按钮上的文字 |
| `--primary-text` | #0062cc | #6db1ff | surface 上的小号蓝色文字（行内链接、标签栏激活态），≥4.5:1 |
| `--surface` | #f2f2f7 | #000000 | 页面托底、托底灰（iOS grouped background） |
| `--surface-container` | #ffffff | #1c1c1e | 分组卡片、行、表单容器 |
| `--surface-container-high` | #ffffff | #2c2c2e | 对话框浮层（暗色比容器再亮一档） |
| `--on-surface` | #1c1c1e | #f2f2f7 | 主文字、支出与结余数字（支出不上红色） |
| `--on-surface-variant` | #6d6d72 | #98989e | 副文字：元信息、字段标签、日头、说明 |
| `--on-surface-tertiary` | #aeaeb2 | #7c7c80 | 占位级：时刻/编号辅助行、chevron、撤销行金额 |
| `--outline-variant` | rgba(60,60,67,0.12) | rgba(84,84,88,0.6) | 1px 发丝线（行分隔、标签栏上缘、对话框分隔） |
| `--error` | #ff3b30 | #ff453a | 破坏性 accent、行内错误提示 |
| `--error-text` | #d70015 | #ff7a72 | surface 上的红色文字（撤销/删除按钮文字），≥4.5:1 |
| `--income` | #34c759 | #30d158 | 收入数据条、正常状态点（图形，不上文字） |
| `--income-text` | #177a33 | #5bda7e | 收入数字（文字变体），≥4.5:1 |
| `--state-hover` | rgba(120,120,128,0.08) | rgba(120,120,128,0.24) | M3 hover state-layer |
| `--state-press` | rgba(120,120,128,0.12) | rgba(120,120,128,0.30) | M3 press state-layer、分段控件轨道 |
| `--bar-track` | rgba(120,120,128,0.08) | rgba(120,120,128,0.16) | 占比条轨道 |

### Named Rules

**The One-Accent Rule.** 唯一强调色是 primary（系统蓝）及其文字变体；强调的稀缺就是它的可用性。error 是角色不是第二强调色——它只在破坏性与错误语境出现。

**The Numbers-Wear-Color Rule.** 红/绿语义色只落在数字、方向符号、状态点与数据条上，永不上按钮、背景、标签栏或外观件；方向永远"符号＋颜色"双编码，不依赖色觉；彩色小字必须走 `*-text` 变体。

**The M3-Role Naming Rule.** 颜色一律引用角色变量，CSS 里不许出现裸色值；"蓝=可操作、红=破坏性、绿=收入"由角色承担，换主题不改结构。

## Typography

**Display/Body Font:** 系统字体栈（-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif）；中文回落 PingFang/HarmonyOS/Noto，西文与数字由系统栈承担，无 webfont。数字一律 `tabular-nums`（`.num`）。

### 字阶（M3 typescale，尺寸与行高逐项对应 token）

| 台阶 | 值 | M3 token（size / line-height / weight） | 用途 |
|---|---|---|---|
| display | 700 32/40 | headline-large 32/40（weight 取 Apple 大标题 700） | 页面大标题（流水/月度概览/设置），每页唯一 |
| headline | 600 24/32 | headline-small 24/32 | 表单金额输入（唯一的超大输入，视觉重心） |
| stat | 600 22/28 | title-large 22/28 | 月结统计值 |
| title | 600 16/24 | title-medium 16/24（weight 600 取 Apple 导航标题） | 顶栏标题、空态标题 |
| body | 400 16/24 | body-large 16/24 | 行标题、字段标签、输入、正文基线（16px 防 iOS 聚焦缩放） |
| sub | 500 14/20 | title-small 14/20 medium | 日头、分段控件文字、占比条分类名 |
| body-sub | 400 14/20 | body-medium 14/20 | 空态提示、说明注释（行高 1.5） |
| caption | 400 12/16 | body-small 12/16 | 行副文（分类/支付）、统计标签、字段说明 |
| micro | 500 11/16 | label-small 11/16 medium | 标签栏文字、行辅助行（时刻/编号）——全系统最小字号 |

### Named Rules

**The Tabular Ledger Rule.** 每一个数字——金额、净额、统计值、占比、编号——都挂在 `.num` 下；列对齐是这本账可信的机械来源。

**The System Voice Rule.** 不引入 webfont；字号/字重只允许在上表台阶上取值；行高必须随台阶走（不许 16px 配 1.45 这类随意行高）。

**The Copy-Is-Plain Rule.** 文案用动词、用用户的话（"保存修改"不是"提交"）；副文用中文标点（"，"）自然连接，不用中点串装饰。

## Layout

单列移动优先：内容列 `max-width: 640px` 居中，左右 gutter 16（space200）；≥700px 视口加宽到 680px，结构不重排（手机/桌面交互一致）。底部固定件让位 `env(safe-area-inset-bottom)`。

**垂直节奏（全部 M3 间距刻度）：** 大标题下 8；统计带上下 16/24；卡片组之间 8（space100，iOS 分组密度）；区块标题与卡片间 8/16；行内水平 padding 16；表单行高 44（字段）/48（列表行）。

**固定 chrome：**
- **顶栏（Top App Bar）**：sticky top 0，高 48，透明度混合 surface + `blur(20px)`（滚动后显现标题）；leading = 取消（表单态），trailing = 唯一主操作（Apple：one primary action, trailing side）
- **底部标签栏（Tab Bar）**：固定底部，高 56 + safe-area，`blur(20px)` + surface-container 88% 混合 + 上缘发丝线；三项（流水/概览/设置），图标 24 + 文字 11/16；未激活 on-surface-variant，激活 primary-text
- **撰写 FAB**：右下 52px 正圆、primary 底、白色 +（单字符控制符）、level 3 柔影（`0 4px 12px rgba(0,122,255,0.35)`，暗色转中性）；锚定内容列右缘；仅流水页出现；打开记账表单（Apple Mail/Notes 撰写钮惯例）
- **大标题**：不在顶栏里，是内容的第一个元素（iOS large title）；顶栏标题滚动过它后才显现（IntersectionObserver，瞬时切换无动画）

## Elevation & Depth

tone 分层承担深度：surface 托底、surface-container 卡片，**卡片与行永远平面**（无阴影无描边）。M3 elevation 档位只批准两处：

| 档位 | 用途 |
|---|---|
| level 0 | 页面、卡片、行（tone 分层 + 发丝线） |
| level 3 | 居中对话框与 FAB（对话框 `0 8px 24px rgba(0,0,0,0.24)`；FAB `0 4px 12px rgba(0,122,255,0.35)`，暗色均转中性 `rgba(0,0,0,0.5)`） |

顶栏与标签栏的浮感来自毛玻璃（blur + 半透明混合），不来自阴影。无任何硬偏移阴影。

### Named Rules

**The Flat Ledger Rule.** 卡片与行永不投影、永不描边；阴影只属于对话框。看到卡片投影就是错的。

## Shapes

圆角五档，全部 M3 corner 档位：

| 档位 | 值 | 用途 |
|---|---|---|
| focus / chip | 4 / 4 | 焦点环；"已撤销"等小标签 |
| control | 8 | 分段控件轨道与滑块、独立输入框（移动端表单行内控件无圆角） |
| card | 12 | 分组卡片、月结统计容器（medium 12dp） |
| dialog | 28 | 居中对话框（extra-large 28dp） |
| full | 9999px | 主按钮（M3 filled button 全胶囊）、状态点、图标按钮 |

1px 线只允许：行间发丝线（左缩进 16 的 iOS 内缩式）、标签栏/对话框内分隔线、统计带竖分隔。表单控件无描边，靠填充与底色显形。

## Components

### 分组列表（Grouped List）— 骨架

- **卡片：** surface-container、12 圆角、`overflow: hidden`、组间距 8；无阴影无描边。
- **行（48dp 档）：** min-height 48、padding 12/16；行间发丝线左缩进 16。
- **交易行（两行制）：** 标题 body 16/24（note || category_name）；副文 caption 12/16 on-surface-variant："分类，支付方式"（中文逗号连接，无中点）；trailing 右对齐：金额 16/24 600 `.num`（符号＋颜色双编码），其下辅助行 micro 11/16 on-surface-tertiary："12:15　#6"（空格分隔）。**行内零操作按钮**——点击整行进编辑页；触控目标即整行（≥48）。
- **撤销行：** 标题与金额 on-surface-tertiary + 删除线；副文追加"已撤销"chip（4 圆角、state-press 底）；不可点击。
- **日头：** sub 14/20 on-surface-variant（"今天 / 昨天 / 12月7日"）+ 右侧当日净额 caption `.num`。

### 月结统计带（Stat Band）— 签名组件

无卡片盒子——三列纯排版（Apple Stocks/Health 语法）：标签 caption on-surface-variant + 值 stat 22/28 600 `.num`（支出/结余 on-surface，收入 income-text），竖向发丝线分隔三列，上下 16/24。月份切换即时重算。

### 金额（Amount）— 签名组件

`.num` + 方向符号（＋/−，600）+ 方向类：支出 on-surface、收入 income-text、撤销 on-surface-tertiary + 删除线。符号与颜色双编码。

### 顶栏（Top App Bar）

sticky、48 高；滚动前透明（仅 trailing 操作可见），滚过大标题后混合 surface 88% + blur + 下缘发丝线并显现 title 16/24 600。trailing 唯一主操作：`记一笔`（filled，44 高、full 圆角、body 500）——流水页专属；表单页为 leading `取消`（text）+ trailing `保存`（filled，无效时 disabled）。

### 按钮

- **Filled（primary）：** primary 底、on-primary 文字、full 圆角、高 44（M3 container 40 + 任务书触控 44）、padding 0 20、文字 body 500；disabled 透明度 0.38；press 用 state-layer（on-primary 0.12）而非缩放。
- **Text：** primary-text 或 error-text、min 44×44、padding 0 12；破坏性用 error-text（Apple destructive role）。
- **Icon：** 44×44 命中区、24 图标内联 SVG（stroke 1.8 currentColor 圆帽）；chevron 用于月份切换与行导航。
- **Focus：** 全局 `:focus-visible` 2px primary 环、offset 2px、4 圆角。
- **每视图主操作 ≤2 个**；同权重选项用 style 区分，不用 size。

### 表单（响应式动线：移动 sheet / 桌面对话框）

- **承载：** 同一表单内容，移动端（<700px）底部表单（抓柄 + 28 上缘圆角 + 变暗背景 + 88vh 内滚动），桌面端居中对话框（28 圆角 + level 3 阴影 + 定宽 480）。Esc / 点击背景关闭。
- **容器：** iOS 分组制式——字段是卡片里的**行**（label body 16 左、控件右），行高 44、发丝线分隔；金额行独占（headline 24/32 600 `.num` 右对齐）。
- **头部：** 左"取消"（text），中标题 title，右"保存"（filled；无效时 disabled）——Apple sheet 的取消/保存位置。
- **分段控件：** state-press 轨道 8 圆角 padding 2；滑块 surface-container 8 圆角；文字 sub 14/20；role="radiogroup" 方向键可达。
- **校验：** 错误行内 caption error-text；提交失败滚动并聚焦第一个错误字段；Enter 提交（语义 `<form>`）。
- **离开守卫：** 有未保存修改时，取消/Esc/点背景一律先过确认对话框；保存成功关闭并刷新列表。

### 撰写 FAB

52px 正圆、primary 底、白 +（28px 单字符）、level 3 柔影（亮色带主色柔光、暗色转中性）；`right: 16px; bottom: calc(72px + env(safe-area-inset-bottom))`，≥700px 视口锚定内容列右缘；`:active` state-layer 按压；仅流水页挂载，aria-label="记一笔"。

### 对话框（Dialog）— 签名组件

**iOS Alert 制式**（不是 Android dialog）：居中、栏宽 270、surface-container-high、28 圆角、内边距 20/16/16；title title 16/24 600 居中、message body-sub 14/20 居中；按钮区上缘发丝线、两枚并排（中间发丝竖线）：取消（600）/ 动作（400，破坏性 error-text）。`role="alertdialog"`、焦点移入、Esc=取消、关闭归还焦点。所有确认（撤销、删除、解绑、放弃修改）与错误提示走它——window.confirm/alert 退役。

### 占比条（Share Bars）

行 44：分类名 sub 14/20（定宽 88）+ 8 高条（轨道 bar-track，支出 primary、收入 income）+ 右侧金额 caption `.num`（"883.00，3笔"——逗号连接）。宽度按最大占比归一，最小可见 4%。

### 状态件

状态点 8 正圆（income / on-surface-tertiary）；"已撤销" chip 4 圆角；空态居中排版（title 16/600 + body-sub 14/20 on-surface-variant，无插画）；加载态用占位骨架（bar-track 底、8 圆角、无动画）；错误态 = 文案 + 重试 text 按钮。

## Do's and Don'ts

### Do:

- **Do** 用 M3 token 说话：尺寸、间距、圆角、字阶、state-layer 不透明度全部可溯源；新数值先进 DESIGN.md 再进 CSS。
- **Do** 层级靠排版与留白：大标题、字重、灰阶变体；强调操作每视图 ≤2、用 style 不用 size 区分主次。
- **Do** 每一个数字挂 `.num`；方向符号＋颜色双编码；撤销行保留、灰化、加删除线。
- **Do** 确认/错误一律走 Alert 制式对话框；破坏性按钮用 error-text 文字按钮，主操作永不破坏性。
- **Do** `:focus-visible` 2px primary 环、`env(safe-area-inset-bottom)` 全程让位、`prefers-reduced-motion` 下禁用过渡。

### Don't:

- **Don't** 引入 navigation rail、tonal surface、渐变横幅、毛玻璃卡片堆叠、中点串、全大写 eyebrow、全站统一圆角、"→" 后缀按钮、每区块 fade-in-up。
- **Don't** 卡片堆叠立层级：层级来自排版；卡片只在"分组容器"这个语义出现。
- **Don't** 给卡片或行加阴影描边（The Flat Ledger Rule）；阴影只属于对话框。
- **Don't** 红/绿上外观件、第二强调色、裸色值直写 CSS、原色小字（必须 `*-text` 变体）。
- **Don't** emoji/图标字体做图标：一律 24px 内联 SVG、1.8 描边、currentColor；单字符控制符（＋、‹ ›）除外。
- **Don't** 装饰性动画或全局 transition：状态即时切换，动效预算留给"数据即时重算"。
- **Don't** window.confirm/window.alert：提示与确认走统一对话框组件。

## M3 Token 对照表（每个变量的依据）

| CSS 变量 / 台阶 | 取值 | 依据 |
|---|---|---|
| `--primary` #007aff / #0a84ff | 强调色角色 = M3 `primary`；色值 = Apple systemBlue（HIG） | M3 color roles；Apple HIG 系统色 |
| `--on-primary` #ffffff | M3 `on-primary` | M3 color roles |
| `--primary-text` #0062cc / #6db1ff | surface 上蓝字变体（对比 ≥4.5:1，WCAG 1.4.3） | WCAG 2.2 AA（mobile web MUST） |
| `--surface` #f2f2f7 / #000 | M3 `surface`；色值 = iOS grouped background | M3 color roles；Apple HIG |
| `--surface-container` #fff / #1c1c1e | M3 `surface-container`；= iOS secondarySystemGroupedBackground | 同上 |
| `--surface-container-high` #fff / #2c2c2e | M3 `surface-container-high`（对话框浮层） | M3 elevation/color roles |
| `--on-surface` / `--on-surface-variant` / `--on-surface-tertiary` | M3 on-* 角色；= iOS label 三级 | M3 color roles |
| `--outline-variant` | M3 `outline-variant`（发丝线/分隔） | M3 color roles |
| `--error` / `--error-text` | M3 `error` 角色 + 文字变体（对比 ≥4.5:1） | M3 color roles；WCAG |
| `--income` / `--income-text` | 自定义扩展角色（账本领域语义，M3 无此角色，结构上按扩展角色登记） | M3 design tokens 结构 |
| `--state-hover` 0.08 / `--state-press` 0.12 | M3 state-layer opacity：hover 0.08、press/focus 0.1→press 0.12 | M3 interaction states |
| display 32/40 | `md.sys.typescale.headline-large` size/lh；weight 700 = Apple large title | M3 typescale + Apple HIG |
| headline 24/32 | `md.sys.typescale.headline-small` | M3 typescale |
| stat 22/28 | `md.sys.typescale.title-large` | M3 typescale |
| title 16/24 | `md.sys.typescale.title-medium`（600 = Apple 导航标题字重） | M3 typescale + Apple |
| body 16/24 | `md.sys.typescale.body-large` | M3 typescale |
| sub 14/20 | `md.sys.typescale.title-small`（medium） | M3 typescale |
| body-sub 14/20 | `md.sys.typescale.body-medium` | M3 typescale |
| caption 12/16 | `md.sys.typescale.body-small` | M3 typescale |
| micro 11/16 | `md.sys.typescale.label-small`（medium） | M3 typescale |
| 间距 4/8/12/16/24/32/48 | M3 8dp 刻度（space50–space600 子集，space100=8dp） | M3 spacing scale |
| 卡片 12 / 对话框 28 / 控件 8 / chip 4 | `md.sys.shape.corner` medium 12 / extra-large 28 / small 8 / extra-small 4 | M3 shape |
| 主按钮 full、高 44 | M3 filled-button 全胶囊、container 40dp；触控目标按任务书与 WCAG 2.5.8 提到 44px | M3 buttons + Apple 44pt 惯例 |
| FAB 52px 正圆 | Apple Mail/Notes 撰写钮惯例（收敛尺寸防 Android 观感）；阴影 = M3 elevation 3 的柔化表达 | Apple HIG + M3 elevation |
| 底部表单（sheet）上缘 28 圆角 | M3 bottom sheet container shape extra-large 28dp（顶角）；iOS 制式承载 | M3 sheets + Apple sheet 惯例 |
| 列表行 48 / 表单行 44 | M3 menu/list-item 48dp 档；44 = Apple 触控目标 | M3 lists + Apple |
| 标签栏高 56、图标 24 | Apple tab bar 惯例（49pt 级）+ 图标 24px 网格 | Apple HIG tab bars |
| elevation 3 阴影 | `md.sys.elevation.level3`（6dp 档位的 web 阴影表达） | M3 elevation |
| 断点 700px 加宽 | 借用 size-class 启发式（compact < 768），本项目取 700 内容列宽 | Apple layout（transferred） |

> 平台备注（M3 web 无官方实现）：运行时控件全部为自绘实现，M3 以"设计数据源"身份提供 token 与规格，映射为 CSS 自定义属性；Apple HIG 提供骨架惯例（大标题、分组列表、Alert 制式、取消/保存位置）。web 端对比度一律按 WCAG 2.2 AA 验收。
