# Surface: TallyBook 管理页（流水 / 月度概览 / 设置，web 移动优先）

## Scope & mode

单一 web 应用，三页；Operate 模式（完成任务优先于表达）。主要视口 390×844（手机），桌面为加宽而非重排。

## Audience, job, action, constraints

- 用户：产品所有者本人，手机 QQ 记账后到网页核对/修正，或手动补记。
- 任务：3 步内完成新增/修改/撤销；一眼看到本月收支；设置页改运行配置（模型/QQ/分类/保留期）。
- 约束：无登录页；暗色跟随系统；触控目标 ≥44px；金额方向不得只靠颜色区分。

## Chosen direction

类别标准（canon，用户选定安全门）。方向契约：

THESIS: 把"流水列表 + 月结 + 分类占比"这个品类最朴素的骨架做到极致的干净与可信；拒绝主题化装饰与仪表盘堆砌。
OWN-WORLD: 中性灰阶 + 单一系统蓝强调；支出红/收入绿语义色只落在数字与符号上；iOS 分组列表、大标题、底部三栏标签栏；系统字体栈、等宽数字（tabular-nums）。
STORY: 打开即知本月花销与最近每一笔；每笔有编号、可撤销；设置里模型/QQ/分类一目了然。
FIRST VIEWPORT: 大标题"流水"+ 月份切换行；收/支/结余三枚胶囊；按日分组的流水列表（分类·备注左、等宽金额右、行次 #编号）；右下"+"浮动按钮进新增表单（Bottom Sheet）；底部标签栏三栏。
FORM: seed: none (pinned) — 「类别标准（安全门）」，用户原话选定；工艺基准：随手记/钱迹 × iOS HIG。
FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance.

## Memorable moment

月结胶囊随月份切换即时重算，列表分组头部显示当日小计——"这本账是活的"。

## Unresolved decisions

- QQ 连接状态区在 M3 前显示"未接入"占位；模型/QQ 测试按钮在对应里程碑前返回友好提示。
