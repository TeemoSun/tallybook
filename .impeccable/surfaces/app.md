---
version: 1
slug: "app"
primary_target: "app"
related_targets: []
---

# Surface: TallyBook 管理页（流水 / 月度概览 / 设置，web 移动优先）

## Scope & mode

单一 web 应用，三页；Operate 模式（完成任务优先于表达）。主要视口 390×844（手机），桌面 1280 为加宽而非重排。

## Audience, job, action, constraints

- 用户：产品所有者本人，手机微信记账后到网页核对/修正，或手动补记。
- 任务：3 步内完成新增/修改/撤销；一眼看到本月收支；设置页改运行配置（模型/微信/分类/保留期）。
- 约束：无登录页；暗色跟随系统；触控目标 ≥44px；金额方向不得只靠颜色区分。

## Chosen direction

方向契约（2026-12-09 修订：用户授权以"更好看"推翻任务书中误判的约束——bottom sheet 与撰写 FAB 按 Apple 本家先例保留）：

THESIS: Apple 的克制 × M3 的秩序——层级靠排版与留白（大标题、字阶、灰阶变体），度量全部取 M3 token（字阶/间距/形状/state-layer）；拒绝卡片堆叠立层级与仪表盘装饰。
OWN-WORLD: M3 角色命名 + iOS 色值（surface #f2f2f7 托底、卡片白、唯一 primary 系统蓝、error/income 语义角色只落数字与点条）；iOS 分组列表、大标题 32/40、底部三栏标签栏（56 高毛玻璃）；系统字体栈、tabular-nums；确认一律 iOS Alert 制式对话框；记账表单移动端为底部 sheet（28 上缘圆角+抓柄）、桌面端为居中对话框；流水页右下撰写 FAB（52px、level 3 柔影）。
STORY: 打开即知本月收支与最近每一笔；每笔有编号、可撤销、撤销保留在列表里；表单三步内完成、离开有守卫；设置里模型/微信/分类一目了然。
FIRST VIEWPORT: 大标题"流水" + 月份切换行（‹ 2026年12月 ›）；三列纯排版月结统计带（无卡片盒子、竖发丝分隔）；按日分组流水（两行制：标题+副文"分类，支付方式"，右列金额+时刻编号辅助行，行内零按钮、整行可点）；右下 FAB + 底部标签栏。
FORM: seed: none (pinned) — 用户任务书钉死方向："Apple 的克制与 Google Material 3 的秩序"，分工裁决（骨架 Apple / 度量 M3）+ 明确禁令清单；2026-12-09 用户授权以更好看为准推翻其中误判项。
FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance.

## Memorable moment

月结统计带随月份切换即时重算，账"是活的"；撤销行不消失——灰化、删除线、"已撤销"标签，账本不撒谎。

## Unresolved decisions

- 无（原 M3 占位事项已随里程碑完成失效）。
