---
version: 2
slug: "app"
primary_target: "app"
related_targets: []
---

# Surface: TallyBook 管理页（流水 / 待处理 / 月度概览 / 设置，web 响应式）

## Scope & mode

单一 web 应用；Operate 模式（核账任务优先于表达）。主要视口 390×844（手机微信内打开）与 1280×900（桌面核对）；320px 与 200% 缩放可读可操作。设置拆为目录 + 五个子页，待处理并入流水工作流。

## Audience, job, action, constraints

- 用户：产品所有者本人，微信 iLink 发一句话记账后到网页按编号核对、修正和查看月结，或手动补记。
- 任务：按编号找到某笔并修正/撤销；看本月结余与真实分类占比；补全草稿与重放失败消息；配置微信/模型/分类/保留期。
- 约束：无登录页（认证在反代）；业务日历 Asia/Shanghai；主题跟随系统；触控 ≥44px；金额方向不得只靠颜色区分。

## Chosen direction

方向契约（2026-12-09 二次修订：改版实施方案《把 TallyBook 做成一本用于核账的数字账册》落地，替换原"Apple 骨架×M3 度量"方向）：

THESIS: 纸白账册——纸白底、墨色排版、低饱和青墨强调；接近账册的特征来自行基线、日期分组、编号和金额的机械对齐；层级靠实底顶栏、稳定的导航下缘与日组分隔线，不靠卡片、阴影与毛玻璃。
OWN-WORLD: tokens.css 语义变量（纸白 surface #f7f5ef / 墨灰文字 / 青墨 #23645c 唯一强调 / income·warning·error 文字变体 / chart-fill 双组同色）；系统字体栈、tabular-nums；金额统一 ¥+千分位+两位小数；实底顶栏三文字链接（无底栏、无 FAB、无滚动替换标题）；原生 dialog 确认框与编辑面板（桌面 560px 居中、手机全屏）。
STORY: 打开流水即见带文字的"记一笔"、月结横带与按日分组的编号账列；每笔可聚焦编辑、撤销保留原编号；待处理跟着流水走；概览突出结余与真实占比；设置首页只负责找入口，五个定向子页各成操作链。
FIRST VIEWPORT: 标题和操作 → 月份 → 月结 → 最近记录；桌面月结入 272px 右列与第一组流水顶端对齐；390×844 正常数据首屏见工具栏及至少三笔常规流水；设置目录五入口首屏可见。
FORM: seed: paper-ledger (pinned) — 用户实施方案钉死视觉世界（§6 视觉规格的角色表为唯一颜色来源）。
FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance.

## Memorable moment

月结横带的结余是页上唯一大数字，月份切换即时重算，账"是活的"；撤销行不消失——灰化、删除线、"已撤销"标签，原编号仍在账列里，账本不撒谎。

## Unresolved decisions

- 无（原 Apple/M3 占位事项随 2026-12-09 改版实施全部失效）。
