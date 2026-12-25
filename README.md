<p align="center">
  <a href="README.md">中文</a> · <a href="README.en.md">English</a>
</p>

<p align="center">
  <img src="docs/images/logo.svg" width="420" alt="Mio Money">
</p>

<h1 align="center">Mio Money</h1>

<p align="center">
  <strong>Money in One</strong>：把散落各处的家庭资产汇到一处，让你自己的 AI Agent 通过 MCP 读写和分析。
</p>

<p align="center">
  <a href="https://go.dev/"><img alt="Go 1.26" src="https://img.shields.io/badge/Go-1.26-00ADD8?style=flat-square&logo=go&logoColor=white"></a>
  <a href="LICENSE"><img alt="License MIT" src="https://img.shields.io/badge/License-MIT-3DA639?style=flat-square&logo=opensourceinitiative&logoColor=white"></a>
  <a href="docs/mcp-v1.md"><img alt="MCP stdio and HTTP" src="https://img.shields.io/badge/MCP-stdio%20%7C%20HTTP-C8754B?style=flat-square"></a>
  <a href="https://wails.io/"><img alt="Wails v3" src="https://img.shields.io/badge/Wails-v3-C8754B?style=flat-square"></a>
  <img alt="Platform macOS" src="https://img.shields.io/badge/platform-macOS-3D3329?style=flat-square&logo=apple&logoColor=white">
</p>

<p align="center">
  <a href="#功能亮点">功能亮点</a> ·
  <a href="#快速上手">快速上手</a> ·
  <a href="#mcp-接入">MCP 接入</a> ·
  <a href="#设计理念">设计理念</a> ·
  <a href="#路线图">路线图</a> ·
  <a href="#license">License</a>
</p>

## 界面

<p align="center">
  <img src="docs/images/overview.png" width="900" alt="Mio Money 总览：净资产、资产构成、历史曲线与账户列表">
</p>

<p align="center"><sub>总览 · 净资产、资产构成、历史曲线与账户</sub></p>

<p align="center">
  <img src="docs/images/loan.png" width="900" alt="Mio Money 房贷还款计划：实时预览、利率调整、对账与逐期明细">
</p>

<p align="center"><sub>房贷 · 实时预览、利率调整、银行对账与逐期明细</sub></p>

## 功能亮点

- **本地优先**：数据只落在一个 SQLite 文件里；金额一律用整数「分」，份额用十进制字符串，不把浮点误差带进账本。
- **Agent 原生**：MCP 同时支持 stdio 和 Streamable HTTP；HTTP 需要 Bearer token 和来源 CIDR 白名单，默认只监听回环地址，空闲会话 30 分钟后自动断开。
- **快照确认**。默认写入即生效。在「设置」开启「大额变动需要确认」后，MCP 恢复两步确认，变动超过阈值（默认 20%）或命中其他异常规则的快照须在桌面审核。
- **贷款计划**。支持锚点和完整历史两种模式，可选等额本息、等额本金或先息后本。余额随扣款日更新，按计划估值无需另录快照。先息后本按两次扣款间的实际天数计息，默认 ACT/360，可按合同选择 ACT/365。期内调息时分段计算，暂不接受完整历史中的提前还款。其余两种方式支持在完整计划里录入提前还款，查看节省的利息和期数。
- **和银行对账**：抄几期银行 App 的月供、本金、利息，`reconcile_loan_history` 会反推利率调整的生效日和当期本金算法；对账只读，确认后再写入。
- **基金E账户导入**：桌面端直接读取 xlsx / 加密 zip，按「账户 → 组合」映射，预览差异后走现有快照确认流程；导入可按目标逐组执行，也可按快照精确撤销。详见 [`docs/efund-import.md`](docs/efund-import.md)。
- **长赢份数**：把现有且慢持仓账户（长赢-150、长赢-S 等）标记为长赢计划账户，在每只基金旁登记买了多少份；雪球、支付宝的外部持仓按基金代码关联并各带份数，同一笔外部持仓可以拆份挂到多个计划品种，对比目标、且慢、外部、合计、差额、当前持仓份额和金额（有基准份数时还有完成度）。品种可按 8 个固定类别（现金、A 股、境内债券、海外新兴市场股票、海外债券、海外成熟市场股票、原油、黄金）分组，未分类排最后，也可切到「按指数」查看每个跟踪指数的合计份数、目标、差额、持仓金额和完成度；类别和跟踪指数都按基金代码全局保存、可直接在表里修改，组内按目标份数从大到小、再按合计份数和代码。长赢-S 这类不设上限的账户可以不填基准份数。份数按投入本金口径、存在快照之外，每晚同步不会覆盖；外部份数由主人确认，成本或市值只作建议。MCP 提供 `get_plan_progress` 与写入目标、手填份数、关联持仓、品种类别和跟踪指数的工具。
- **指数情况**：新增「指数」页，把长赢品种跟踪的每个指数和最新行情放在一起：最新点位、日涨跌、近 5 年回撤、近 5 年区间位置（带进度条）、近 5 年低点与「低点区域」标记、PE(TTM)、PB、3 年 PE 历史百分位（带进度条）、E 大计划目标份数（按计划拆分）以及各计划的持有份数，名称旁显示预置指数代码；默认按百分位从低到高排列，点击任一表头可切换升/降序，缺失值始终排最后；表格按 指数 / 行情 / 估值 / 近5年位置 / 持有 分组，两行表头在滚动时吸顶。没有估值的债券、原油、黄金等指数显示「—」，历史不足 5 年时在低点列标注覆盖年数；整行没有行情的指数在名称下方标「暂无行情」，页头数据日期后显示暂无行情的数量，有行情但缺字段的「—」说明是数据源未提供该字段，历史日线还没同步的单独说明等 Agent 同步。未设指数的品种（主动基金、货币基金等）不进排序表，在表下单独对账：列出品种数、E大目标与我的持有合计、按计划拆分，并给出「上表 + 未设指数 = 两页合计」的份数，方便和长赢份数页对上。行情和历史日线由 Agent 每天 8:30 同步后经 MCP 写入（`submit_index_quotes` / `get_index_quotes`、`submit_index_history` / `get_index_history`），指数代码可用 `set_index_code` 补充，Mio 只存、校验和展示，不联网抓取。
- **家庭收支**：新增「收支」页，按成员、按月记录几笔收入和支出，算出区间收入、支出、结余和储蓄率，另有每月趋势、收入/支出类别拆分和按月份倒序的明细，支持添加、编辑、删除、成员筛选和月份区间切换。内部转账（例如给孩子的账户转钱）单独保存和合计，任何汇总都不计入收入、支出和结余。「导入账单」可在弹窗里选择微信支付、支付宝或银行导出的 CSV 账单（自动识别 UTF-8 / GBK 编码和常见表头），预览可导入、不计收支、重复和无解析条数后分批导入（支付宝里「收/支」为支出或收入但「交易状态」是交易关闭/已关闭的订单不算收支，按不计收支跳过），重复导入同一份账单不会重复入库。记录按「一条记录一笔」保存；MCP 提供 `submit_cash_flows`、`list_cash_flows`、`get_cash_flow_summary`、`update_cash_flow`、`delete_cash_flow` 和 `import_cash_flow_csv`（服务端按同一套微信/支付宝/银行 CSV 规则解析和去重，供自动化导入；另有 `mio --import-bill` 一次性 CLI）。
- **内部转账**：账户管理页点「内部转账」，选转出、转入账户（未归档账户和组合，上级有组合或非 CNY 时列出但禁用并说明原因）、金额（元）、日期（默认今天）和可选备注；一次提交原子写入两份快照，转出侧总额减少并记 `transfer_cents = -金额`、转入侧增加并记 `+金额`，净资产不变，两侧都从 `as_of` 及之前最新已确认快照生成并沿用确认开关（默认直接生效，开启大额变动确认后进待确认）。转出优先扣现金（不足报错，不允许负现金），否则按市值比例扣减无份额持仓（带份额的持仓提示先手动更新余额）；转入优先按市值比例增加无份额持仓（尾差按最大余数分配，合计严格等于转入金额，同快照现金保持不变），否则加到现金（带份额且无现金时提示先手动更新余额）。同一天多笔会逐笔级联，`get_history` 当天 `transfer_cents` 为合计，`explain_change` 净资产相抵；同日手动快照不丢标记也不重复计数。最近转账列表显示状态、备注和撤销按钮，只有两侧快照都已确认且仍是各自最新已确认快照时才能整笔撤销，任一侧有更新快照会拒绝并说明。MCP 提供 `create_transfer`、`list_transfers`、`undo_transfer`，总览账户行和待确认卡片展示内部转账来源备注。
- **周期计划**：账户管理页「内部转账」旁新增「周期计划」，可按每月固定日（1–28 号）和起始月配置缴存转入（单账户快照，`transfer_cents = +金额`）或内部转账（复用 `create_transfer`），金额、每月日、起始月、备注和启停可改，支持编辑、暂停/恢复、删除、跳过本月和撤销单期。到期月份从起始月到当前月按从旧到新补生成，同月按日期从小到大逐笔级联；涉及账户在到期日及之前没有已确认快照、或已有更晚日期的已确认快照时，该期记为「已跳过」并写明原因，不覆盖已有快照，其他计划和其他月份不受影响。同一计划同一月份只生成一次（任何已有执行记录都阻止重生成），暂停不生成，恢复只补从未执行过的到期月份，跳过、失败、已撤销和已拒绝的月份不会自动重来；生成的快照和转账沿用大额确认开关，待确认同样占用当月。撤销沿用内部转账或快照规则（关联快照已确认且仍是账户最新已确认快照）；编辑计划不改历史，删除计划保留执行记录和已生成的快照/转账。桌面启动时检查一次、之后每 30 分钟检查一次；CLI 用 `--recurring-sync` 立即执行并输出 JSON 摘要。MCP 提供 `list_recurring_plans`、`create_recurring_plan`、`update_recurring_plan`、`delete_recurring_plan`、`run_due_recurring_plans`、`list_recurring_runs`、`undo_recurring_run` 和 `skip_recurring_month`。
- **持仓盈亏**：总览按账户和持仓显示浮动盈亏（市值 − 成本）与收益率。成本可选，未填成本的持仓显示「未填成本」，不计入账户盈亏汇总。
- **数据新鲜度**：总览在余额日期旁标注超过 14 天未更新的账户，并在账户标题处汇总数量。MCP 的 `get_data_health` 返回各账户的快照日期、距今天数和 fresh/stale/missing 状态，便于 Agent 决定下一步收集什么。
- **一眼看懂**：桌面端提供净资产、资产/负债、历史曲线、资产构成，以及每笔贷款还剩多少期、下期月供和已还合计。

## 快速上手

需要 Go 1.26+。桌面端基于 Wails v3，当前以 macOS 为主要目标。

```sh
git clone https://github.com/curiselven/mio-money.git
cd mio-money

# macOS 安装包（构建 Mio.app、CLI，备份数据库，归档旧应用）
./scripts/install-mac.sh --dry-run   # 只看步骤
./scripts/install-mac.sh             # 安装到 /Applications

# 或者手动构建
go build -o bin/mio ./cmd/mio
go build -o bin/mio-desktop ./cmd/mio-desktop

# 桌面端（用临时库演示，不会碰默认数据库）
./bin/mio-desktop --db /tmp/mio-demo.db

# 用虚构数据在浏览器预览桌面端并截图（不启动 Mio、不读数据库；需要 Chrome/Chromium）
./scripts/ui-preview/shoot.sh

# 补写已过扣款日的贷款负债快照，打印 JSON 摘要后退出
./bin/mio --db /tmp/mio-demo.db --loan-sync

# 生成到期周期计划的快照/转账，打印 JSON 摘要后退出
./bin/mio --db /tmp/mio-demo.db --recurring-sync

# 导入一份微信/支付宝/银行账单 CSV（先加 --dry-run 只预览），打印 JSON 摘要后退出
./bin/mio --db /tmp/mio-demo.db --import-bill /tmp/wechat-bill.csv --member 我 --dry-run

# 从备份恢复（命令行备用；桌面端也可在设置里选择备份并重启恢复）
./bin/mio restore --from ~/Desktop/mio-backup.db

# 看一次完整的 MCP stdio 往返（临时目录 + 假数据，结束后清理）
go run ./examples/stdio-demo
```

`scripts/install-mac.sh` 会构建 `Mio.app` 和 CLI，以 0600 备份数据库（含 wal/shm）、归档旧应用并 ad-hoc 签名；首次安装还会在数据库同目录生成 0600 的 `mcp-http-token`，重复安装保持已有 token 不变。`--dry-run` 只打印步骤。参数见 [`scripts/install-mac.sh`](scripts/install-mac.sh)。UI 预览默认截 `home`/`import`/`import-done`/`accounts`/`pending` 五页，手动预览见 [`scripts/ui-preview/README.md`](scripts/ui-preview/README.md)。

设置页的「数据与备份」可以立即备份、导出版本化 JSON，并列出数据库同目录 `backups/` 里的备份（按修改时间从新到旧，可恢复、删除或一键清理旧备份，始终保留最新 10 份）。应用内恢复会先校验，确认后退出 Mio，重新打开时在打开数据库前完成替换并自动另存安全备份；命令行 `mio restore` 仍保留。备份目录规则、恢复流程、校验规则、安全备份和文件权限见 [`docs/backup.md`](docs/backup.md)。

默认数据库位于 macOS 的 `~/Library/Application Support/MioMoney/mio.db`（Linux 为 `~/.config/MioMoney/mio.db`），用 `--db` 可以指向其他文件。`mio` 默认以 stdio 模式运行，通常由 MCP 客户端启动；直接在终端运行会等待 stdin 输入。

### 常用参数

| 参数 | 默认值 | 说明 |
|---|---|---|
| `--db` | 系统配置目录下的 `MioMoney/mio.db` | SQLite 文件路径 |
| `--max-change` | `20` | 账户总额变化超过该百分比时拦截确认 |
| `--http` | `false` | 用 Streamable HTTP 代替 stdio |
| `--read-only` | `false` | 与 `--http` 一起使用，只开放查询和只读对账工具 |
| `--addr` | `127.0.0.1:7420` | HTTP 监听地址 |
| `--allow` | `127.0.0.1/32,::1/128` | 允许连接的 CIDR，逗号分隔 |
| `--session-idle` | `30m` | HTTP MCP 空闲会话过期时间，必须大于 0 |
| `--loan-sync` | `false` | 同步贷款快照、输出 JSON 摘要并退出 |
| `--recurring-sync` | `false` | 执行一次周期计划到期检查、输出 JSON 摘要并退出 |
| `--import-bill <csv>` | — | 解析并导入或预览一份微信/支付宝/银行 CSV 账单，只写 `cash_flows`，输出 JSON 摘要并退出 |
| `--member <成员>` | — | `--import-bill` 必填，已在桌面登记的家庭成员名 |
| `--source <来源>` | 自动识别 | `--import-bill` 可选：`wechat`、`alipay` 或 `bank` |
| `--dry-run` | `false` | 仅配合 `--import-bill`：只解析和去重预览，不写数据库 |

桌面端另外支持 `--db` 和 `--max-change`，默认与 MCP 使用同一个数据库。

### 桌面端页面

桌面端有总览、用途、长赢份数、待确认、导入 · 基金E账户、账户管理和贷款页。账户最多两级：组合挂在账户下，快照可以记在账户或组合上；组合继承上级账户的类型、币种和归属，归属只在账户上修改。账户管理页的「新建账户」和行内「编辑」共用弹窗，「新建组合」在页内填写。编辑弹窗可修改资料或归档空对象。现金、其他资产和无贷款计划的负债行提供「更新金额」（负债为「更新欠款」），可写入金额快照；投资类、有组合、有贷款计划或有持仓明细的账户改用各自入口。账户管理页右上角的「内部转账」打开弹窗填写转出/转入账户、金额、日期和备注，提交后在下方「最近内部转账」看到状态、备注和撤销入口；总览账户行会显示「转入/转出」标签和来源备注。「内部转账」旁的「周期计划」打开新建弹窗（类型、账户、金额、每月日、起始月、备注），下方「周期计划」面板列出规则（启用开关、编辑、跳过本月、删除）和最近执行记录（状态、日期、原因、撤销），窄窗口下表格按字段重排为卡片；编辑弹窗可改名称、金额、每月日、起始月和备注，类型与账户在创建后锁定。导入完成态按已生效 / 待确认 / 已忽略 / 跳过汇总，可撤销本次快照或跳到待确认页。

首页账户按现金、投资、其他资产和负债分组，组合随上级显示，组头有小计，可点击折叠。组内默认按账户树金额降序，同额按名称。「手动顺序」可拖动账户行左侧手柄调整组内顺序，也可用上移、下移按钮，调整后新增账户追加到组尾。切换「按金额排序」会保留已有的手动顺序。折叠和排序偏好保存在本机数据库。首页账户明细默认折叠，占比按账户树合计显示「占总资产」。

在「账户管理 → 新建账户」选择「负债」，分类可选「信用卡」「房贷（房产）」或「不分类」。可选填当前欠款，按负数记入当天快照，默认直接生效。开启「大额变动需要确认」后进入待确认。信用卡无需贷款计划，房贷和其他负债可从账户行的「设为贷款…」设置还款计划。已有账户可在编辑弹窗修改分类。

首页净资产旁的「包含房产和房贷」默认勾选，取消后资产、负债、走势图及分组小计采用同一口径，账户列表仍显示全部账户。选择会保存在本机数据库中。已有账户需手动标记，信用卡只保留已有计划的编辑入口。

净资产变动旁的「为什么变了」按账户和持仓解释最近两个有数据日期之间的变化：现金变动单列，持仓差额按期末价格估算份额流向，其余记为价格影响。估算不区分分红、拆分或盘中交易时点；MCP 的 `explain_change` 返回同一份结果。

写入金额快照时可另填「转入/转出」：正数表示自上一份快照以来转入本账户，负数表示转出，留空表示没有记录。这部分钱不计入涨跌：总览变动标题、走势图提示、「为什么变了」的账户行和持仓行都拆成「转入/转出」和「涨跌（不含转入）」，总资产曲线本身不变。老快照没有记录，口径与升级前一致。

在「用途」页新建或编辑用途，可填人民币目标金额；点每行的「账户（N）」（未分类行是「分配账户（N）」）可打开弹窗直接改该用途下账户与组合的用途，下拉改动立即提交，组合可选「跟随上级账户」。也可在「账户管理 → 编辑 → 用途」中更改分配。账户资料保存后立即生效。用途变更默认直接生效并更新标签；开启「大额变动需要确认」后，标签在确认后更新。组合默认跟随上级账户，也可单独分配。每个用途合计来自最新已确认的资产快照，外币按原币单列。删除用途后，原属账户及其余额归入「未分类」。

界面 token 与组件规范见 [`docs/design-system.md`](docs/design-system.md)；导入步骤、映射格式、待确认和撤销规则见 [`docs/efund-import.md`](docs/efund-import.md)。

## MCP 接入

### stdio

把构建好的二进制配进 Agent 即可。需要换数据库时在 `args` 里加 `--db`：

```json
{
  "mcpServers": {
    "mio": {
      "command": "/path/to/bin/mio",
      "args": ["--db", "/path/to/mio.db"]
    }
  }
}
```

### 桌面版 HTTP 自启

桌面版默认在后台启动可写 MCP，监听 `127.0.0.1:7420`。它与 `mio --http` 提供相同的完整工具集。它读取同一数据库的快照确认开关。贷款在桌面启动时同步一次；周期计划在桌面启动时检查一次，之后每 30 分钟检查一次到期月份。

HTTP 凭据按「授权」（grant）管理：在「设置 → 接入」里为每个 Agent 新建独立 token，数据库只存哈希，可以单独撤销，撤销后下一次请求立即被拒绝。升级时，服务会从数据库同目录的 `mcp-http-token`（macOS 默认为 `~/Library/Application Support/MioMoney/mcp-http-token`）读取已有凭据并登记为「默认」授权，已有连接继续可用；文件缺失时使用环境变量 `MIO_HTTP_TOKEN`。凭据至少需要 24 个可见 ASCII 字符，空闲会话 30 分钟后过期。stdio 模式不经过授权。

`scripts/install-mac.sh` 首次安装时已生成该文件（权限 0600，新建的数据目录 0700）。手动安装或需要重建时运行 `./bin/mio mcp-token`，它只在文件缺失时写入，已有 token 保持不变。

同一数据库已有独立 Mio 服务时，桌面会复用它，工具权限由已有实例决定。需要全天提供写入时可独立运行 `mio --http`，只需查询时可运行 `mio --http --read-only`。关闭窗口后服务继续运行，退出桌面只关闭它自己启动的实例。遇到其他程序占用端口或凭据配置问题时，「设置」会显示提示。

「设置 → 启动时自动开启 MCP」下次启动生效。用虚构数据并行验证时，对桌面端指定 `--db <临时数据库> --mcp-addr 127.0.0.1:17420`，对 CLI 指定相同的 `--db` 和对应的 `--addr`。

### CLI HTTP

同一个二进制加 `--http`，可以给其他机器上的 Agent 使用：

```sh
export MIO_HTTP_TOKEN="$(openssl rand -hex 32)"

./bin/mio --http \
  --db /tmp/mio-demo.db \
  --addr 0.0.0.0:7420 \
  --allow 192.0.2.0/24 \
  --session-idle 30m
```

- 默认只监听 `127.0.0.1:7420`；要从其他机器访问，需要显式监听非回环地址并把对方网段加入 `--allow`。
- 每个请求都要带 `Authorization: Bearer <token>`；`MIO_HTTP_TOKEN` 为空或短于 24 个字符时拒绝启动。该 token 在启动时登记为「默认」授权，之后可在桌面「设置 → 接入」里撤销或另建授权。
- 来源 IP 只取 TCP 对端地址，不信任 `X-Forwarded-For`。日志写到 stderr，不记录 token。
- `--session-idle` 到期后会话失效，客户端下次请求会重新握手。

客户端配置示例（`192.0.2.10` 是文档保留地址，请换成实际地址）：

```json
{
  "mcpServers": {
    "mio": {
      "url": "http://192.0.2.10:7420",
      "headers": {
        "Authorization": "Bearer <至少 24 个字符的随机 token>"
      }
    }
  }
}
```

完整工具列表、字段和异常规则见 [`docs/mcp-v1.md`](docs/mcp-v1.md)，技术选型见 [`docs/adr/0001-tech-stack.md`](docs/adr/0001-tech-stack.md)。

## 设计理念

Mio 只做三件事：**存数据、校验、计算**。截图、读券商、读银行 App 这类采集工作交给你自己的 Agent；Mio 不存交易流水，只存「某账户在某天持有什么 / 还欠多少」的快照，前后两份快照对比得到变化。

金额用 `int64` 分，SQLite 单文件，迁移是显式 SQL。确认写入保留审计记录，可按账户撤回。

## 路线图

- 暂不做：交易流水、行情抓取、汇率换算、预算记账、云同步。
- 后续方向以 [`docs/mcp-v1.md`](docs/mcp-v1.md) 和 ADR 为准。

## License

[MIT](LICENSE)
