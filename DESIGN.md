---
name: TallyBook
description: 自托管单人轻账本——iOS 类别标准的干净流水：灰阶分组列表、唯一系统蓝、语义色只落在数字上
colors:
  bg: "#f2f2f7"
  bg-elevated: "#ffffff"
  sheet-bg: "#f2f2f7"
  label: "#1c1c1e"
  label-secondary: "#6d6d72"
  label-tertiary: "#aeaeb2"
  separator: "rgba(60, 60, 67, 0.12)"
  fill: "rgba(120, 120, 128, 0.12)"
  fill-2: "rgba(120, 120, 128, 0.08)"
  blue: "#007aff"
  blue-text: "#0062cc"
  green: "#34c759"
  green-text: "#177a33"
  red: "#ff3b30"
  red-text: "#d70015"
typography:
  display:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "32px"
    fontWeight: 700
    lineHeight: 1.45
    letterSpacing: "0.02em"
  headline:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "17px"
    fontWeight: 600
    lineHeight: 1.45
  body:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "16px"
    fontWeight: 400
    lineHeight: 1.45
  subtitle:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "15px"
    fontWeight: 400
    lineHeight: 1.45
  label:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "13px"
    fontWeight: 400
    lineHeight: 1.45
  caption:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "12px"
    fontWeight: 400
    lineHeight: 1.45
  micro:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "11px"
    fontWeight: 400
    lineHeight: 1.45
rounded:
  focus: "4px"
  badge: "6px"
  control: "8px"
  field: "10px"
  card: "12px"
  sheet: "16px 16px 0 0"
  pill: "9999px"
spacing:
  xs: "4px"
  sm: "8px"
  md: "12px"
  lg: "16px"
  xl: "18px"
components:
  group-card:
    backgroundColor: "{colors.bg-elevated}"
    rounded: "{rounded.card}"
  capsule:
    backgroundColor: "{colors.bg-elevated}"
    rounded: "{rounded.card}"
    padding: "10px 12px"
  button-primary:
    backgroundColor: "{colors.blue}"
    textColor: "#ffffff"
    typography: "{typography.headline}"
    rounded: "{rounded.card}"
    height: "48px"
    width: "100%"
  button-primary-active:
    backgroundColor: "{colors.blue}"
    textColor: "#ffffff"
    rounded: "{rounded.card}"
    height: "48px"
    width: "100%"
  input:
    backgroundColor: "{colors.bg-elevated}"
    rounded: "{rounded.field}"
    height: "44px"
    padding: "10px 12px"
  input-in-group:
    backgroundColor: "{colors.fill-2}"
    rounded: "{rounded.field}"
    height: "44px"
    padding: "10px 12px"
  segmented-control:
    backgroundColor: "{colors.fill}"
    rounded: "{rounded.field}"
    padding: "2px"
  bottom-sheet:
    backgroundColor: "{colors.sheet-bg}"
    rounded: "{rounded.sheet}"
    padding: "12px 16px calc(20px + env(safe-area-inset-bottom))"
    width: "100%"
  fab:
    backgroundColor: "{colors.blue}"
    textColor: "#ffffff"
    rounded: "{rounded.pill}"
    height: "56px"
    width: "56px"
  tab-item-active:
    textColor: "{colors.blue-text}"
---

# Design System: TallyBook

## Overview

**Creative North Star: "一本安静的账（The Quiet Ledger）"**

TallyBook 的视觉系统是一口 iOS 系统应用的账本声口：中性灰阶托底，白色分组卡片承载内容，唯一一枚系统蓝负责"可操作"。它把"流水列表 + 月结 + 分类占比"这个记账品类最朴素的骨架执行到极致的干净与可信——这是用户拍板的**类别标准**（工艺基准：随手记/钱迹的品类成熟度 × iOS 系统应用的克制），明确拒绝主题化装饰与仪表盘堆砌。

可信来自机制而非风格：所有数字以 tabular-nums 对齐成列；收/支方向永远"符号＋颜色"双编码（＋/− 前缀搭配绿/红），撤销的行不被删除——灰化、加删除线、保留"# 编号"，账本不撒谎；小号彩色文字一律用加深的 `*-text` 变体保住白底 ≥4.5:1。深度是配给的：卡片与行完全平面，阴影只属于覆盖层（Bottom Sheet 的上行弥散影、FAB 的柔光）与标签栏的毛玻璃。

密度是工具的密度：52px 最小行高、按日分组、日头带当日净额；三页（流水/月度概览/设置）单列 640px，桌面只是加宽、不是重排。动效几乎为零——状态即时切换，`prefers-reduced-motion` 下其余动画一刀切。"这本账是活的"指数据即时重算，不是界面表演。

**Key Characteristics:**
- 中性灰阶 + 唯一系统蓝（#007aff，小字用加深变体 #0062cc）；支出红、收入绿只落在数字、符号、状态点与数据条上
- iOS 分组列表语法：#f2f2f7 底 + 白色 12px 圆角卡片 + 左缩进 1px 发丝分隔线，无阴影、无描边
- 系统字体栈就是身份本身（iOS 品类基准的 deliberate 选择）；一切数字 tabular-nums
- 深度配给制：仅 Bottom Sheet 上行弥散影、FAB 柔光（暗色转中性）、标签栏 20px 毛玻璃三处
- 半径词汇 4/6/8/10/12/16 + 正圆（FAB、状态点）；触控目标 ≥44px，`env(safe-area-inset-bottom)` 全程让位
- 暗色跟随系统（`prefers-color-scheme` + `html[data-theme='dark']` 镜像，`?theme=dark` 强制），全部 token 整体换挡为暗色值

## Colors

一套 iOS 系统灰阶加一枚系统蓝做强调，红绿只作为数字的语义色——冷、平、可信，没有任何装饰性颜色。

### Primary

- **System Blue**（#007aff）：全系统唯一的强调色。落在 FAB、主按钮、支出占比条、`:focus-visible` 外环、`::selection`、`caret-color`、`accent-color`。它标记"可操作"，从不染文字以外的表面。暗色换挡为更亮的系统蓝。
- **Accessible Blue**（#0062cc，加深变体）：小号彩色文字专用——列表行内文字按钮、标签栏激活态、"回本月"、导出 CSV 链接。白底对比 ≥4.5:1，这是 tokens.css 注释里写明的意图。

### Semantic（方向语义色）

- **System Green**（#34c759）：收入的数据条填充（月度概览收入分类占比）与状态点（QQ 连接正常、分类启用）。
- **Accessible Green**（#177a33，加深变体）：一切收入数字与"收入"胶囊值。白底对比 5.4:1。暗色换亮变体。
- **System Red**（#ff3b30）：仅用于行内错误提示文字（`.inline-error`）。暗色换亮变体。
- **Accessible Red**（#d70015，加深变体）：破坏性操作文字——"撤销""删除"按钮。暗色换亮变体。

### Neutral

- **Grouped Background**（#f2f2f7）：页面底色与 Bottom Sheet 底色——iOS 分组列表的"托底灰"。
- **Card White**（#ffffff）：分组卡片、胶囊、行、独立输入框的表面色。
- **Primary Label**（#1c1c1e）：大标题、行标题、支出与结余数字——注意支出数字用主 label 色，不染红。
- **Secondary Label**（#6d6d72）：副标题、日头、分类/备注元信息、字段标签、胶囊单位"元"、徽章文字。
- **Tertiary Label**（#aeaeb2）：占位级信息——chevron、撤销行金额、未激活状态点、抓握手柄。
- **Hairline Separator**（rgba(60,60,67,0.12)）：行间 1px 发丝线（左侧缩进 16px）与标签栏上缘。
- **Fill 12%**（rgba(120,120,128,0.12)）：分段控件轨道、徽章底、分类圆点、滚动条拇指。
- **Fill 8%**（rgba(120,120,128,0.08)）：白卡内嵌输入框底（iOS 内嵌文本框惯例）、占比条轨道。

> 暗色：以上每个 token 在 `@media (prefers-color-scheme: dark)` 与 `html[data-theme='dark']` 中整体换挡（底变纯黑、卡变 #1c1c1e、蓝/红/绿升为亮变体、分隔线与填充提高不透明度）；精确值见 `.impeccable/design.json` 的 `colorMeta.*.dark`。

### Named Rules

**The One-Blue Rule.** 整个系统只有一枚强调色：系统蓝及其文字变体。强调的稀缺就是它的可用性。

**The Numbers-Wear-Color Rule.** 红/绿语义色只落在数字、方向符号、状态点与数据条上，永不上按钮、背景、标签栏或任何外观件；方向永远符号＋颜色双编码，不依赖色觉。

**The Text-Gets-Text-Variants Rule.** 彩色文字一律用加深/提亮的 `*-text` 变体（#0062cc / #177a33 / #d70015），不用原生色直排小字——原色只属于图形（按钮底、条、点、焦点环）。

## Typography

**Display Font:** 系统字体栈（-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif）
**Body Font:** 同一根系统栈；`lang="zh-CN"`，中文回落 PingFang SC / HarmonyOS Sans SC / Noto Sans SC
**Label/Mono Font:** 无独立字体；数字用 `font-variant-numeric: tabular-nums`（`.num`）承担"等宽"职责

**Character:** 系统字体栈在这里不是省事，而是身份——iOS 品类基准的 deliberate 选择（用户确认的参照系），无 webfont、无展示字体。页面只信任一个声口，层级全靠字号与字重。

### Hierarchy

- **Display**（700，32px / ≥700px 视口 36px，行高 1.45，字距 0.02em）：大标题"流水 / 月度概览 / 设置"，每页唯一。
- **Headline**（600，17px）：一切"值的声口"——金额、胶囊数值、Sheet 标题、区块标题（h2）、主按钮文字。金额在此之上叠加 `.num` 与语义色。
- **Body**（400，16px）：行标题、行值、输入框、正文基线（`:root` 16px/1.45）。输入固定 16px 防 iOS 聚焦缩放。
- **Subtitle**（400，15px）：月份行、分段控件文字、占比条分类名。
- **Label**（400–600，13px）：元信息行（分类 · 支付方式 · # 编号）、字段标签、日净额、行副文、说明注释（行高 1.5）；日头"今天/昨天"用 14px/600；行内操作文字 13px/500。
- **Caption**（400，12px）：胶囊标签、币种后缀"元"、徽章。
- **Micro**（400，11px）：标签栏文字。全系统唯一 11px。
- **金额输入**（600，26px，`.num`）：Sheet 里唯一的超大输入，是表单的视觉重心。

### Named Rules

**The Tabular Ledger Rule.** 每一个数字——金额、小计、结余、占比、编号——都必须挂在 `.num`（tabular-nums）下；列对齐是这本账可信的机械来源。

**The System Voice Rule.** 不引入 webfont、不引入展示字体；层级只允许在既有字号/字重台阶上取值，不发明新台阶。

## Layout

单列移动优先：内容列 `max-width: 640px` 居中，左右 16px 阴沟（`.page`），底部固定件让位 `padding-bottom: calc(76px + env(safe-area-inset-bottom))`。≥700px 视口"放大而非重排"：列宽 720px、大标题 32→36px，结构不重排（用户原则：手机优先，桌面是放大）。`viewport-fit=cover` + `env(safe-area-inset-bottom)` 贯穿页面底部、标签栏、FAB、Sheet。

空间节奏：分组卡片间距 18px；胶囊三等分栅格（gap 8px，下距 16px）；表单字段下距 14px；行内间距 8/12px（行 padding 8px 16px，元素 gap 12px）；日头 `16px 4px 6px`。固定 chrome：底部标签栏（flex 三等分，按钮 min-height 48px）+ FAB（right 20px，bottom 72px + safe-area）。

密度：流水行最小高 52px、交易行 `10px 16px`；列表按日分组，日头左侧"今天/昨天/M/D"、右侧当日净额（"净 X"）。触控目标基线 ≥44px（输入 44、标签栏 48、主按钮 48、Sheet 取消 44）；已知的低于基线的例外见 Components 中如实标注，不作为规则。

## Elevation & Depth

默认全平面。深度由三层"托底灰 vs 卡片白"的色调分层加 1px 发丝线承担，卡片与行**从不**投影、**从不**描边。系统只有三处被批准的深度装置：① Bottom Sheet 的上行弥散影 `0 -8px 40px rgba(0,0,0,0.18)`（暗色 0.55），方向朝上、告诉用户"这是覆盖层"；② FAB 柔光 `0 4px 16px rgba(0,122,255,0.4)`——全系统唯一带色阴影，暗色下按规则收敛为中性黑 `0 4px 16px rgba(0,0,0,0.55)`（不用蓝色光晕）；③ 标签栏毛玻璃：`backdrop-filter: blur(20px)` + `color-mix(in srgb, var(--bg-elevated) 88%, transparent)` + 上缘发丝线，用透透明度而非阴影表达"浮在流水之上"。无任何硬偏移阴影。

### Shadow Vocabulary

- **sheet-lift**（`0 -8px 40px rgba(0,0,0,0.18)`；暗色 `rgba(0,0,0,0.55)`）：Bottom Sheet 专用上行弥散影，覆盖层身份标记。
- **fab-glow**（`0 4px 16px rgba(0,122,255,0.4)`；暗色强制中性 `rgba(0,0,0,0.55)`）：仅 FAB；亮色是蓝柔光，暗色一律中性深度。

### Named Rules

**The Flat Ledger Rule.** 卡片与行永远平面——无阴影、无描边；阴影只发给覆盖层（Sheet、FAB）与毛玻璃标签栏。看到卡片投影就是错的。

## Shapes

圆角词汇表：焦点环 4px → 徽章 6px → 分段控件内钮 8px → 输入框/分段轨道 10px → 卡片/胶囊/主按钮 12px → Sheet 上缘 16px（下缘 0）→ 正圆（FAB 56px、状态点/分类点 8px、抓握手柄 36×5px r3）。卡片语言是无边框的实心填充：白卡靠与托底灰的色差立形，永不加 border；1px 线只允许出现在行间发丝线（左侧缩进 16px 的 iOS 内缩式）与标签栏上缘。表单控件无描边，靠填充色（白卡外白色、白卡内 8% 灰）显形。

## Components

### 分组列表（Grouped List）— 系统的骨架

- **卡片：** `--bg-elevated` 白底、12px 圆角、`overflow: hidden`、下距 18px、无阴影无描边。
- **行：** min-height 52px、padding 8px 16px、gap 12px；行间发丝线 `::before` 高 1px、左缩进 16px、右到边。
- **行内结构：** 左分类圆点（10px 实心圆，`--fill` 中性灰——分类不用彩色点）、主区（标题 16px + 副文 13px 次级色省略号）、右值区（16px，`.num` 金额）。可点击行是真实 `<button>`（整行宽、左对齐文字）。
- **交易行：** padding 10px 16px，金额 17px/600；元信息行 13px 次级色："分类 · 支付方式 · 时刻 · # 编号"（编号透明度 0.85）。行内"修改/撤销"文字按钮 13px（蓝文字变体/红文字变体），min-height 28px——**低于 44px 基线的已知偏差，如实保留、不升格为规则**。
- **撤销行：** 标题透明度 0.5、金额三等灰加删除线、元信息追加"· 已撤销"文字——行保留在列表里。

### 月结胶囊（Capsule）— 签名组件

三等分栅格（gap 8px），白卡 12px 圆角、padding 10px 12px；标签 12px 次级色，值 17px/600 `.num`，右缀 12px/400 次级"元"。支出与结余用主 label 色，收入用绿文字变体——红/绿不落在胶囊底色上。月份切换时即时重算。

### 金额（Amount）— 签名组件

`.num`（tabular-nums）+ `.dir-sign`（＋/−，600）+ 方向类：支出 = 主 label 色，收入 = 绿文字变体，撤销 = 三等灰 + 删除线。符号与颜色双编码，色觉不可依赖。

### 按钮

- **Shape:** 主按钮 12px 圆角、全宽、min-height 48px；文字按钮无底、无框。
- **Primary:** `--blue` 底、白字 17px/600；`disabled` 不透明度 0.4、`:active` 0.85——用透明度而非变色表达按压。
- **Text 按钮:** 蓝文字变体 13–15px（破坏性动作用红文字变体）；44px 级别的（Sheet 取消、分类行操作）显式给 min-height 44px。
- **Focus:** 全局 `:focus-visible` 2px `--blue` 外环、offset 2px、4px 圆角。

### 输入与分段控件

- **字段:** 标签 13px 次级色（下距 6px）+ 输入框 min-height 44px、10px 圆角、无边框；白底页上白卡色、白卡内 8% 灰。字号恒 16px。金额输入 26px/600 `.num`。
- **分段控件（Seg）:** 轨道 `--fill` 10px 圆角 padding 2px，内钮 8px 圆角 min-height 40px 15px 次级色；激活钮白卡色 + 主 label + 600。用于收/支方向与分类方向切换。
- **错误:** 行内错误 13px 红字（`.inline-error`）。

### Bottom Sheet — 签名组件

- **Backdrop:** rgba(0,0,0,0.4) 全屏；**Sheet:** `--sheet-bg`、上缘 16px 圆角、`--shadow-sheet`、max-height 88vh 内滚动、padding `12px 16px calc(20px + env(safe-area-inset-bottom))`。
- **抓握手柄:** 36×5px、3px 圆角、三等灰、水平居中。
- **头部:** 左"取消"（蓝文字变体 16px，min-height 44px）、中标题 17px/600（右侧 44px 占位保持居中）。
- **行为:** Esc 关闭、点背景关闭、打开时锁 body 滚动；`role="dialog"` + `aria-modal`。

### 底部标签栏（Tab Bar）

固定底部、三等分；`blur(20px)` + 88% 卡白混合 + 上缘发丝线；每项纵向图标 24px + 文字 11px，min-height 48px，`padding-bottom: env(safe-area-inset-bottom)`。未激活三等灰，激活蓝文字变体。图标一律内联 SVG（fill none、stroke currentColor、1.8 描边、圆帽圆角）：列表=三横线、概览=三立柱、设置=齿轮。导航切换只换 hash 不重载。

### FAB（浮动新增按钮）

56px 正圆、`--blue` 底、白"+"（28px）；蓝柔光阴影（暗色转中性）；`right: 20px; bottom: calc(72px + env(safe-area-inset-bottom))`；`:active` 缩放 0.96。打开记账 Bottom Sheet。

### 占比条（Share Bars）

行 min-height 44px：分类名（15px，定宽 72px）+ 8px 高圆角条（轨道 8% 灰，支出填蓝、收入填绿）+ 右对齐金额（14px `.num`，"X（N笔）"）。宽度按最大占比归一，最小可见 4%。

### 状态件

状态点 8px 正圆（正常绿/未接入三等灰）；徽章 12px 文字 + `--fill` 底 6px 圆角；说明注释 13px/1.5 次级色；空状态居中（标题 17px/600 主色 + 提示 14px 次级色，padding 48px 24px）。

## Do's and Don'ts

### Do:

- **Do** 把系统字体栈当作身份：`-apple-system, BlinkMacSystemFont, 'PingFang SC', 'HarmonyOS Sans SC', 'Noto Sans SC', 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif`——这是 iOS 品类基准的 deliberate 选择。
- **Do** 给每一个数字挂 `.num`（tabular-nums）：金额、小计、净额、结余、占比、编号，无一例外。
- **Do** 方向语义双编码：`.dir-sign` ＋/− 符号 + 绿/红文字变体；撤销行叠加删除线与"已撤销"文字，不依赖色觉。
- **Do** 小号彩色文字一律用文字变体：蓝 #0062cc、绿 #177a33、红 #d70015（暗色用对应亮变体）。
- **Do** 主题化浏览器原生面：`::selection` rgba(0,122,255,0.25)、`caret-color`/`accent-color` 蓝系、6px 细滚动条（thumb `--fill`）。
- **Do** 保持 `:focus-visible` 2px 蓝环（offset 2px、4px 圆角）与 `prefers-reduced-motion` 全禁开关；`env(safe-area-inset-bottom)` 在页底/标签栏/FAB/Sheet 四处都让位。
- **Do** 触控目标 ≥44px（标签栏 48、输入 44、主按钮 48、Sheet 取消 44）。

### Don't:

- **Don't** 主题化装饰：无季节皮肤、无插画、无渐变、无装饰图形、无品牌染色面——账本是工具。
- **Don't** 仪表盘堆砌：图表只允许 8px 分类占比条这一种形态；不新增卡片网格、仪表盘组件或第二图表。
- **Don't** 给卡片或行加阴影、描边（The Flat Ledger Rule）；阴影只属于 Sheet、FAB、毛玻璃标签栏三处。
- **Don't** 让红/绿落在外观件上：不上按钮、不上背景、不上标签栏、不上胶囊底色；只上数字、符号、状态点、数据条。
- **Don't** 引入第二强调色；也**Don't** 用原生红/绿/蓝直排小字——文字必须走 `*-text` 变体。
- **Don't** 用 emoji 或图标字体做图标：chrome 图标一律 24px 内联 SVG、1.8 描边、currentColor；唯一例外是单字符控制符（FAB 的"+"、月份行的"‹ ›"、保存成功的"已保存 ✓"后缀），它们是字符不是图标。
- **Don't** 使用硬偏移阴影（hard offset drop shadows）；仅有的两枚阴影是 sheet-lift 与 fab-glow。
- **Don't** 加装饰性动画或全局 transition：状态即时切换，动效预算保留给"数据即时重算"。
