# 静态 UI 预览

用虚构数据在浏览器里直接打开桌面端页面，不启动 Mio，也不读取数据库。

## 截图

```sh
./scripts/ui-preview/shoot.sh
./scripts/ui-preview/shoot.sh /tmp/mio-ui-shots
CHROME="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" ./scripts/ui-preview/shoot.sh
```

默认输出到当前目录的 `./shots`，尺寸 1280×900；`indexes-narrow`、`plans-narrow` 用 900×900，其余带 `-narrow` 后缀的截图用 960×768 窄窗口。截图覆盖首页、导入前后、账户列表与编辑、内部转账（含弹窗、成功结果、撤销确认和窄窗口弹窗）、待确认、用途（含分配账户弹窗与移走后的刷新）、长赢份数（含按类别、按指数、外部关联展开和窄窗口）、收支（含空态、明细、添加弹窗、输入错误、成员筛选和删除确认）、设置（含备份列表与恢复确认弹窗）、收集箱、选题、草稿、看板和文章预览、贷款计划与逐期对账，以及各主要页面 960×768 窄窗口重排。截图还覆盖周期计划（列表、新建/编辑弹窗、跳过/撤销/删除确认和窄窗口卡片）。`home-green-up.png` 和 `indexes-green-up.png` 展示绿涨红跌，`home.png` 和 `indexes.png` 为默认的红涨绿跌。`home-content-off.png` 和 `settings-content-off.png` 展示关闭内容模块后的首页与设置。Chrome 按 `CHROME`、`google-chrome`、`chromium`、macOS Chrome 路径依次查找。

模拟页面在目标内容渲染后设置 `data-preview-ready`；脚本检查同一次截图的页面标记，标记不符、PNG 缺失或小于 16 KiB 时删除该图。无头 Chrome 的虚拟时间截图偶发在模块加载完成前退出，脚本每页最多尝试八次，全部失败才计入最终错误。

每次调用 Chrome 都由 `timeout`/`gtimeout` 限制在 30 秒内；没有这两个命令时脚本会自己计时并在超时后结束该次调用。超时或失败只记为当前页失败，其余页继续截，最后列出失败页并以非零退出。可用 `SHOT_TIMEOUT` 改超时秒数，用 `EXTRA_CHROME_FLAGS` 追加参数（以空格分隔，如 `--no-sandbox`）：

```sh
SHOT_TIMEOUT=60 EXTRA_CHROME_FLAGS="--no-sandbox" ./scripts/ui-preview/shoot.sh
```

## 手动预览

```sh
site="$(./scripts/ui-preview/build.sh)"
python3 -m http.server 8765 --directory "$site"
```

然后访问 `http://127.0.0.1:8765/?page=import`。可用页面：

- `?page=home`（可切换组内顺序、折叠分组，预览偏好保存在浏览器本地；顶部可切换「全家」与成员；加 `&colors=green_up` 切换为绿涨红跌）
- `?page=home-member`（直接打开成员视图；也可用 `&scope=示例成员B` 或 `&scope=__unowned__` 指定范围）
- `?page=home-hide-zero`（勾选「隐藏 0 元账户」，验证隐藏 0 元账户与账户数提示）
- `?page=home-change`（打开「为什么变了」弹窗，含起止日期选择和区间新账户入账提示）
- `?page=import`
- `?page=import-done`
- `?page=accounts`（分组列表，和首页共用排序、组内顺序与折叠状态）
- `?page=accounts-member`（账户管理按成员查看，默认选中示例成员A；可用 `&scope=示例成员B` 或 `&scope=__unowned__` 指定范围）
- `?page=accounts-add-empty`（账户管理点「＋ 添加成员」，空名称提交后的错误提示）
- `?page=accounts-add-success`（账户管理添加成员「示例成员C」后选中该成员的空账户状态）
- `?page=accounts-transfer`（账户管理点「内部转账」打开弹窗：转出/转入下拉含未归档账户和组合，金额、日期默认今天、备注选填）
- `?page=accounts-transfer-done`（提交「示例现金 → 示例备用账户」¥2,000.00 后的结果提示、最近内部转账列表和账户金额刷新）
- `?page=accounts-transfer-list`（只显示「最近内部转账」面板，查看已生效 / 待确认 / 已撤销三种状态、备注和撤销按钮）
- `?page=accounts-transfer-undo`（对刚记录的转账点「撤销」，展示二次确认弹窗和撤销边界说明）
- `?page=accounts-recurring`（账户管理页的周期计划区块：缴存/内部转账计划、启停开关、跳过/编辑/删除，以及下方已生效、已跳过、已撤销的执行记录）
- `?page=accounts-recurring-new`（点「周期计划」打开新建弹窗，填好公积金缴存：缴存转入、入账账户、金额、每月 22 号、起始月和备注）
- `?page=accounts-recurring-edit`（编辑已有转账计划：类型与账户锁定，改金额、日期、起始月和备注）
- `?page=accounts-recurring-skip`（对本月还没有执行记录的计划点「跳过本月」，展示确认弹窗）
- `?page=accounts-recurring-undo`（对已生效的缴存执行点「撤销」，展示二次确认弹窗和撤销边界说明）
- `?page=accounts-recurring-delete`（删除已暂停计划的二次确认弹窗，说明历史快照和执行记录保留）
- `?page=account-edit`（直接打开两列编辑弹窗，可查看分类与用途，默认保存用途后立即更新标签，在设置开启确认后可预览待确认流程）
- `?page=cash-flows`（收支：区间卡片、每月收支、类别拆分和明细；含一笔给孩子的内部转账，演示它不计入收支和结余）
- `?page=cash-flows-empty`（没有任何收支记录时的空状态与「添加记录」入口）
- `?page=cash-flows-detail`（只保留明细面板，便于查看按月份倒序的记录与编辑/删除按钮）
- `?page=cash-flows-add`（添加记录弹窗，预填类别、金额和备注）
- `?page=cash-flows-add-error`（金额填 0 时就近显示「金额须为正数，最多两位小数」）
- `?page=cash-flows-member`（成员筛选切到示例成员B，卡片、趋势、类别和明细一起刷新）
- `?page=cash-flows-delete`（删除记录的二次确认弹窗）
- `?page=cash-flows-import`（导入账单弹窗：选择微信账单 CSV 后展示来源、可导入/跳过/重复/无法解析统计和前几条明细）
- `?page=cash-flows-import-done`（确认导入后的结果提示与刷新后的页面）
- `?page=indexes`（指数情况：宽窗口按 指数 | 行情 | 估值 | 近5年位置 | 持有 分组的 11 列表格，两行表头吸顶，名称旁显示指数代码；窄/矮窗口自动改成卡片，每行按字段标签展示同样数据，并把排序改成卡片上方的下拉与升/降序按钮；数据覆盖长名称、双计划持有、目标或持有为 0、债券无估值、整行无行情等真实形态；表下带未设指数品种的对账块，整行无行情的指数标「暂无行情」并在页头显示数量；加 `&colors=green_up` 切换为绿涨红跌）
- `?page=indexes-scrolled`（把表格滚到中段：宽窗口滚 `.index-table-wrap` 并确认两行表头吸顶，窄/矮窗口滚整页）
- `?page=indexes-narrow`（配合 900×900 窗口查看窄窗口卡片重排和排序下拉；截图为 `indexes-narrow.png`）
- `?page=indexes-no-history`（有行情但没有任何历史日线时的「—」状态）
- `?page=indexes-empty`（计划里还没有跟踪指数时的空状态）
- `?page=indexes-sort-pe-asc`、`?page=indexes-sort-pe-desc`（点击「PE(TTM)」表头升序 / 降序，降序时无数据行仍在最后）
- `?page=indexes-sort-low-asc`（点击「低点」按距低点涨幅升序，越低越接近低点）
- `?page=indexes-sort-target-desc`（点击「E大目标」降序）
- `?page=pending`
- `?page=purposes`
- `?page=purposes-assign`（用途页点「未分类」行的「分配账户」打开弹窗：列出示例房产、示例借出、示例房贷等负债和继承上级用途的组合，每行可直接改用途）
- `?page=purposes-assign-moved`（在弹窗里把「示例房产」改到「养老」后，用途表合计/数量与未分类弹窗剩余列表一起刷新）
- `?page=plans`（长赢份数：宽窗口按类别分组的紧凑品种表，含长基金名、快照中无的品种、已达标和还差两种差额、多账户外部关联；窄/矮窗口改为六列卡片，类别/指数下拉、份数输入框、外部展开和保存条保持可点可用）
- `?page=plans-index`（同一账户按跟踪指数分组）
- `?page=plans-external`（展开「华宝医疗ETF联接C」的多账户外部关联明细并把该行滚到视口内）
- `?page=plans-index-external`（按指数分组并展开第一行的外部关联）
- `?page=plans-narrow`（配合 900×900 窗口查看窄窗口六列卡片重排；截图为 `plans-narrow.png`）
- `?page=plans-scrolled`（滚到底部：宽窗口滚 `.plan-table-wrap` 并确认表头仍吸顶，窄/矮窗口滚整页到最后一行）
- `?page=plans-savebar`（改一处目标份数和一处类别，确认底部悬浮保存条汇总 2 处未保存改动）
- `?page=plans-saved`（改类别后点底部保存，确认保存条消失并按新类别重新分组）
- `?page=plans-nobase`（不设基准份数的长赢-S 账户，只显示差额、不显示完成度；未记录且慢份数的品种显示 0）
- `?page=plans-link`（关联外部持仓弹窗）
- `?page=loan`（从账户管理打开贷款计划视图，查看默认还款计划与提前还款预览）
- `?page=loan-history`（贷款逐期重算 / 历史对账模式，含 24 期、利率分段与对账结果）
- `?page=inbox`、`?page=topics`、`?page=drafts`、`?page=board`、`?page=article`、`?page=settings`（虚构文库的收集箱、选题、草稿、看板、文章预览与模块设置）
- `?page=settings-backups`（只显示设置里的「数据与备份」面板：备份目录、12 份虚构备份的列表、每行恢复/删除按钮，以及可用的「清理旧备份（保留最近 10 份）」）
- `?page=settings-backups-confirm`（点击第一份备份的「恢复」，展示恢复确认弹窗）
- `?page=board-moved` 演示把「纸桥的跨度」从选题拖到草稿，截图为 `board.png` 和 `board-moved.png`。
- `?page=edit`、`?page=edit-conflict`（已编辑的 Markdown、保存时发现外部修改）
- `?page=quick-note`、`?page=new-topic`（快速记一条和新建选题弹窗）
- `?page=content-pending`（此预览将「内容改动」放在资产待确认区之前，默认 1280×900 窗口可同时展示展开的逐行对比和已过期提议）
- `?page=home&content=off`、`?page=settings&content=off`（关闭内容模块的对照图）

截图默认 1280×900；`indexes-narrow` 和 `plans-narrow` 用 900×900，其余 `*-narrow` 用 960×768（脚本里的 `shot_size`）。所有页面都可以在 `page` 参数后加 `-narrow` 后缀（例如 `?page=home-narrow`、`?page=purposes-assign-narrow`、`?page=loan-history-narrow`），预览脚本会去掉后缀按原场景运行并以 960×768 截图；直接访问时仍按浏览器实际视口排版。

## 窄屏与矮屏检查

所有桌面页面共用 `@media (max-width: 1240px), (max-height: 760px)` 窄窗口/矮窗口规则（覆盖 iPad 副屏 960×768 / 960×700、1024×768、1280×720 等）：

- 整页自然纵向滚动，页面只有一个纵向滚动条，不出现横向滚动或溢出；宽屏 1280×900 / 1440×900 保持原有布局和卡片内滚动。全局顶部的「已确认快照与贷款计划 · CNY」和刷新按钮已移除，数据在切页、窗口重新聚焦/回到前台以及写操作后自动刷新。
- 总览账户表、用途与目标、收支月表与明细、设置「接入」授权表、基金E账户持仓表隐藏表头，按单元格 `data-label` 重排成卡片；空的可选项不显示字段名。账户管理改为两行紧凑网格，待确认改动上下排列，贷款计划表单单列、计划/对账表改为整页滚动，文库看板与文章留白收窄。
- 所有 `dialog.panel` 限制在视口内并居中；长弹窗（改动明细、用途分配）由弹窗自身纵向滚动，不出现弹窗内再套小滚动区或横向溢出。`?page=home-change`、`?page=purposes-assign`、`?page=settings-backups-confirm`、`?page=account-edit`、`?page=accounts-transfer`、`?page=accounts-transfer-undo`、`?page=cash-flows-add`、`?page=loan-history` 等弹窗/交互页需检查。
- 页头长说明挪到 `<h1 title>`，去掉重复副标题，卡片下方和页面底部说明收进默认折叠的 `details.efund-details.page-notes`（摘要「说明」/「口径与说明」）；必要的提示、错误和空状态仍可见。`cmd/mio-desktop/assets/narrow_layout.test.mjs` 对这些结构和样式做静态断言。
- 长赢份数和指数页在窄/矮窗口下取消「占满视口、只让表格内滚」，改为整页滚动、表格重排成卡片（表头隐藏，字段名由 `data-label` 显示）；宽屏 1280×900 / 1440×900 仍是页头固定、卡片内单滚动条和表头吸顶。

无头 Chrome 的 `--window-size` 与真实 `innerWidth/innerHeight` 相差约 87px（macOS 窗口边框）：要得到 960×768 可用 `--window-size=960,855`，要得到真实约 700px 内高可用 `--window-size=960,787`。需要精确逻辑视口时建议用 CDP `Emulation.setDeviceMetricsOverride`，并用 `innerWidth`/`innerHeight` 核对。`shoot.sh` 的 `--window-size` 截图和 CDP 精确视口检查都应覆盖 960×768、960×700、1024×768、1280×720、900×900、1280×900。手动启动静态预览后不带 `--hide-scrollbars` 打开 Chrome，可在以下尺寸检查：

- 窄窗口/矮窗口（960×768、960×700、1024×768、1280×720、900×900）：`document.scrollingElement` 只有整页一个纵向滚动条（`document.documentElement.scrollHeight > innerHeight`），`.plan-table-wrap` 与 `.index-table-wrap` 的 `overflow-y` 为 `visible` 且自身不可滚；长赢页三到四张品种卡片在首屏可见，指数页约三张指数卡片在首屏可见，没有横向滚动。`?page=plans-savebar` 的固定保存条仍悬浮在视口底部且不挡住输入框，`?page=plans-external` 展开的外部明细以卡片内嵌块显示，`?page=indexes-empty` 空状态不撑满整屏。
- 宽窗口（1280×900、1440×900）：`document.documentElement.scrollHeight === innerHeight`、页面外层不滚动，唯一纵向滚动容器是 `.plan-table-wrap` / `.index-table-wrap`；`?page=plans-scrolled` 与 `?page=indexes-scrolled` 滚到底/中段时表头仍吸顶，最后一行和对账块可见。
- 指数页窄窗口的排序：卡片上方的「排序」下拉和「升序 ▲ / 降序 ▼」按钮与宽窗口表头共用同一份排序状态，默认仍是 3年PE百分位升序；没有行情行时排序控件隐藏。
- 两页的页头长说明已挪到 `<h1 title>`，卡片副标题和说明文字去掉，表下说明收进默认折叠的「说明 / 口径与说明」`<details>`。

`build.sh` 把 `cmd/mio-desktop/assets` 复制到临时目录，并在 `app.js` 前注入 `mock.js`。`mock.js` 覆盖 `main.*Service` 的返回值；`import` 页面会模拟选择文件与解析，`import-done` 还会模拟一次全部导入。生产代码不需要预览钩子。
