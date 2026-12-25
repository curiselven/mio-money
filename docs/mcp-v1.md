# Mio Money V1 · MCP 接口

> 状态：V1 已实现，本文描述当前行为。2026-11-18。

## 定位

Mio 只负责存数据、校验和计算；识图、读券商这类采集工作交给用户自己的 Agent（Codex、Claude 等），Agent 通过 MCP 读写 Mio。

## 已定的原则

1. **持仓只存快照**：每次记录「某账户在某天持有什么」，不存交易流水；交易由前后两次快照对比得出。
2. **快照确认开关**。新库及升级后的旧库默认关闭「大额变动需要确认」。`submit_snapshot` 直接生效，返回 `status: "confirmed"`、结果说明和差异。开启后，提交返回 `pending`，用户核对差异后再调用 `confirm_snapshot`。设置按数据库保存，对桌面和可写 MCP 即时生效。关闭后可以继续确认或丢弃原有待确认快照。确认和拒绝是幂等的：对已确认或已拒绝的快照重复调用返回成功，并标注 `already_confirmed` 或 `already_rejected`。
3. **开启确认后的异常拦截**。命中下列任一规则时，`confirm_snapshot` 拒绝执行，必须由用户在 Mio 桌面端确认：
   - 账户总市值相对上一次变化超过 20%（阈值可配置，先用两周再调）；
   - 上一次有的持仓这次整条消失（显式填写 `quantity: "0"` 视为清仓，不算异常）；
   - 份额或市值为负数；
   - 币种与账户设置不一致。
4. **可撤回**：每次确认都写一条操作日志，`undo_snapshot` 可撤回最近一次确认。
5. **金额用整数「分」存储**，份额用字符串十进制存储，避免浮点误差。

## 数据模型（最小）

### account（账户）
| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| id | string | 是 | 系统生成 |
| name | string | 是 | 如「支付宝」「且慢」「华泰证券」 |
| parent_id | string | 否 | 上级账户 id；非空表示这是组合 |
| purpose_id | string | 读取 | 当前生效的用途 ID，未分类为 `unclassified` |
| inherits_purpose | bool | 读取 | 为 true 时，组合用途跟随上级账户 |
| platform | string | 否 | 平台标识，如 alipay / qieman / broker |
| type | enum | 是 | cash / fund / stock / mixed / liability / other |
| currency | string | 是 | 默认 CNY |
| owner | string | 否 | 我 / 家人 / 共同 |
| classification | string | 否 | 顶层账户的显式分类。`real_estate` 为房产或房贷，`credit_card` 为信用卡负债，空字符串清除分类，更新时省略则保留。组合有效分类跟随上级。旧账户默认无标记 |
| archived | bool | 否 | 停用 |

账户最多两级：顶层账户（`parent_id` 为空）下可以挂多个组合，组合不能再有下级。组合（`parent_id` 非空）的 `owner`、`type`、`currency` 始终等于上级账户：新建组合时传入的 `type`/`currency` 会被忽略并强制继承上级；更新组合不单独接受 `owner`、`type`、`currency`。修改上级归属或 `type`/`currency` 会级联到名下组合；若组合已有不同币种的快照，则拒绝这次上级币种修改。同级名称不能重复（忽略大小写和首尾空格，归档对象不参与比较），新建和重命名都会校验；`list_accounts` 返回有效归属。

### snapshot（持仓快照）
| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| id | string | 是 | 系统生成 |
| account_id | string | 是 | |
| as_of | date | 是 | 数据对应的日期（不是录入时间） |
| status | enum | 是 | pending / confirmed / rejected / undone |
| source | enum | 是 | screenshot / mcp / statement / manual |
| source_note | string | 否 | 如「投资账本 MCP」「支付宝基金持有页截图」 |
| cash_cents | int64 | 否 | 账户内现金余额 |
| transfer_cents | int64 | 否 | 自上一份快照以来转入/转出的金额，正数转入、负数转出、0 或省略表示没记录（迁移 0029） |
| items | list | 是 | 见下表；空列表表示清仓 |
| created_at / confirmed_at | datetime | — | 系统记录 |

### snapshot item（单条持仓）
| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| name | string | 是 | 基金/股票名称 |
| code | string | 否 | 有代码就填，用于和上次对齐 |
| quantity | decimal string | 否 | 份额/股数 |
| market_value_cents | int64 | 是 | 当前市值 |
| cost_cents | int64 | 否 | 持仓成本，拿不到可不填 |
| note | string | 否 | |

对齐规则：先按 code 匹配，没有 code 时按 name 匹配。

### transfer（内部转账）
迁移 0030 的 `transfers` 表记录一次内部转账和它生成的两份快照。`status` 不单独落库，读取时由两份快照的状态推导，避免确认、拒绝或撤销某一侧后两边不一致。

| 字段 | 类型 | 说明 |
|---|---|---|
| id | string | 系统生成，`trf_` 开头 |
| as_of | date | 转账日期 |
| from_account_id / to_account_id | string | 转出、转入账户或组合 id |
| from_account_name / to_account_name | string | 账户名，读取时关联账户表 |
| amount_cents | int64 | 正整数分 |
| note | string | 备注，可空，最多 200 字 |
| status | enum | 读取时推导：pending / confirmed / undone / rejected / partial |
| from_snapshot_id / to_snapshot_id | string | 两份生成的快照 id |
| created_at | datetime | 创建时间 |
| undone_at | datetime | `undo_transfer` 撤销时间，未撤销时省略 |

### recurring plan（周期计划）
迁移 0031 的 `recurring_plans` 表保存规则，`recurring_plan_runs` 保存每月执行记录。计划只描述规则，不直接写快照或转账；每次生成的结果单独保存在运行记录和对应的快照/转账里，编辑或删除计划不会改动已经生成的历史。

| 字段 | 类型 | 说明 |
|---|---|---|
| id | string | 系统生成，`rpl_` 开头 |
| name | string | 计划名称，最多 100 字 |
| kind | enum | `transfer`（内部转账）或 `deposit`（单账户缴存转入） |
| from_account_id / from_account_name | string | 转出账户，仅 `transfer` 计划有 |
| to_account_id / to_account_name | string | 转入账户；`deposit` 计划为入账账户 |
| amount_cents | int64 | 每月正整数分 |
| day_of_month | int | 每月执行日，1–28（保证每个月都存在） |
| start_month | string | 起始月 `YYYY-MM`，默认创建时的下一个月 |
| active | bool | 是否启用；暂停不生成未来月份，恢复只补从未执行过的到期月份 |
| note | string | 备注，可空，最多 200 字 |
| created_at / updated_at | datetime | 创建、修改时间 |
| last_run_status / last_run_month / last_run_as_of | string | 最近一条执行记录的推导状态、月份和日期；没有执行记录时省略 |

**执行记录（recurring_plan_runs）**

| 字段 | 类型 | 说明 |
|---|---|---|
| id | string | 系统生成，`rpr_` 开头 |
| plan_id | string | 所属计划 id；不设外键，删除计划后记录仍保留 |
| plan_name / kind / amount_cents | string / enum / int64 | 生成时复制的计划快照，计划改名或改金额后历史不变 |
| month | string | 归属月 `YYYY-MM`；同一计划同一月份唯一 |
| as_of | date | 生成的快照日期，等于当月 `day_of_month` |
| status | enum | 读取时推导：`pending` / `confirmed` / `undone` / `rejected` / `partial`；`skipped` 和 `failed` 保持落库状态 |
| reason | string | `skipped` 或 `failed` 的原因 |
| transfer_id / snapshot_id | string | 关联的内部转账或生成的快照，二者最多一个 |
| created_at | datetime | 记录时间 |

### 长赢计划账户（plan account）
长赢不再另建一套「计划 / 品种」列表：一个现有账户（例如且慢下的长赢-150、长赢-S）就是一个计划。目标、手填份数和外部关联都按「账户 + 基金代码」存，与快照解耦。

| 字段 | 类型 | 说明 |
|---|---|---|
| account_id | string | 现有账户 id |
| name | string | 账户名，计划展示名 |
| base_units | decimal string \| null | 基准份数；`null` 表示不设总份数上限（例如长赢-S），`set_plan_targets` 传空字符串可清空 |
| unit_cents | int64 | 每份金额（分），默认 100000（¥1000） |
| items | array | 每个品种的 `code`、`name`、`target_units`、`my_units`、`external`、`total_units`、`gap_units`、`percent`、`in_snapshot`、`quantity`、`market_value_cents` |

没有 `base_units` 时仍返回目标、合计和差额，但不返回计划级或品种级 `percent`。`quantity` 和 `market_value_cents` 来自该长赢账户最新已确认快照里的同一基金代码；快照里没有这只基金（`in_snapshot: false`）时 `quantity` 省略、`market_value_cents` 为 0，手填份数不受影响。

`my_units` 是按 (长赢账户, 基金代码) 保存的手填「且慢份数」，有记录就是 decimal 字符串，没有则 `null`；再次写入覆盖原值并更新 `my_units_updated_at`。`external` 按外部账户分列，每个条目带 `account_id`、`account_name`、`code`、`units`、`market_value_cents`、`suggested_units` 和 `missing`；外部持仓只读取该账户最新已确认快照，快照中不存在时标记 `missing` 并排除它自己的份数。份数一律是 decimal 字符串，最多两位小数；金额是整数分。

## 桌面自启与 HTTP 模式

| 入口 | 工具与数据库 | 启动时贷款同步 | 周期计划执行 |
|---|---|---|---|
| Mio 桌面自启 | 完整读写工具集，共用桌面的数据库和异常阈值 | 桌面启动入口执行一次 | 桌面启动时执行一次，之后每 30 分钟检查一次；也可调用 `run_due_recurring_plans` 立即执行 |
| `mio`（stdio）或 `mio --http` | 完整读写工具集 | CLI 启动入口执行一次 | 不在启动时自动执行；用 `mio --recurring-sync` 或 MCP 的 `run_due_recurring_plans` 触发 |
| `mio --http --read-only` | SQLite 只读连接，开放资产查询和已启用的文库查询 | 跳过 | 跳过 |
| `mio --import-bill <csv> --member <成员> [--source <来源>] [--dry-run]` | 一次性解析并导入或预览一份账单 CSV，只写 `cash_flows`，打印 JSON 摘要后退出；不启动 MCP 服务 | 跳过 | 跳过 |

桌面默认在后台监听 `127.0.0.1:7420`。设置里的「启动时自动开启 MCP」只影响下次启动：关闭时写入数据库同目录的 `mcp-autostart.disabled`，本次启动的服务继续运行，已建立的授权也不会被撤销；重新开启会在下次启动时删除该标记。桌面自启服务的空闲会话在 30 分钟后过期。

HTTP 请求的凭据是「授权」（grant），不再比对单一共享 token。每个授权有独立 token，数据库只存 SHA-256 哈希，明文只在创建时返回一次。请求逐次按哈希查找未撤销的授权，成功后更新 `last_seen_at`；撤销是同一张表的写入，因此撤销后已建立的会话在下一次请求时就被拒绝，不需要重启 MCP。MCP `initialize` 的 `clientInfo.name` / `version` 在 `notifications/initialized` 时记录到对应授权，用于识别实际连接的 Agent。

`mcp-http-token` 仍由安装流程生成：`scripts/install-mac.sh` 首次安装时调用 `mio mcp-token`，在数据库同目录写入 0600 的文件（目录 0700）。它现在有两个用途：升级时自动登记为「默认」授权，以及进程间探测时作为本地证明。新建的授权不写入任何文件。只读 CLI 在已迁移的库上通过数据库里的授权鉴权，并用一个只读写授权表的小连接更新 `last_seen_at`；数据库尚未迁移时保留旧的单一 token 比较，直到桌面完成迁移。可写 CLI 的 `MIO_HTTP_TOKEN` 没有对应授权时，启动时会登记为「默认」。

同一数据库已有可写或只读 Mio 服务时，桌面复用它并保留原权限。新版通过数据库路径、凭据和一次性挑战验证身份。macOS 上旧版 CLI 缺少挑战接口，桌面通过监听进程的可执行文件和已打开的数据库识别它。探测仅用于识别服务，MCP 请求仍由该实例鉴权。端口冲突会在设置里提示。退出只关闭桌面自己启动的监听器。

## MCP 授权（grant）

设置里的「接入」页管理本机 HTTP MCP 的授权，表 `grants` 的字段如下：

| 字段 | 说明 |
|---|---|
| id | 系统生成，如 `grt_...` |
| label | 用户起的名称，最多 60 字 |
| client_kind | `claude_code` / `codex` / `orca` / `other`，只影响接入提示词和列表展示 |
| token_hash | token 的 SHA-256，十六进制；不存明文 |
| client_name / client_version | `initialize` 时报上的客户端信息，连接后写入 |
| created_at | 创建时间 |
| last_seen_at | 最近一次通过鉴权的 HTTP 请求时间 |
| revoked_at | 撤销时间；非空即失效 |

列表显示名称、客户端类型、创建时间、最近连接和状态：有 `last_seen_at` 为「活跃」，否则「从未连接」，`revoked_at` 非空为「已撤销」。新建授权时选择客户端类型，生成的 token 和接入提示词只在创建后完整显示，可分别复制；离开或点「我已保存」后不再显示明文。提示词包含 Streamable HTTP、URL、`Authorization: Bearer <token>` 头，以及该客户端的具体做法：Claude Code 的 `claude mcp add` 命令、Codex 的 `codex mcp add ... --bearer-token-env-var` 命令与 `config.toml` 片段、Orca 的 MCP 服务器字段。列表里的「复制提示词」无法再取得旧 token，会用占位符提示填入创建时保存的值。撤销需要二次确认。

新建授权立即生效，不需要重启 Mio；鉴权每次请求查库。升级时，现有的 `mcp-http-token` 在首次启动服务时登记为 label「默认」、`client_kind: other` 的授权，已有连接继续可用。该授权一旦撤销，重启也不会重新登记，因为登记按 token 哈希去重并保留撤销状态。迁移 0015 只新增表，不修改已有数据；回退时使用旧版程序，删除 `grants` 表并删除 `schema_version` 中版本 15 的记录，即可恢复升级前的单一 token 行为。

**范围**：不做 OAuth、远程访问和多用户。授权只覆盖桌面自启的 HTTP MCP 与 CLI 的 HTTP 模式；stdio 模式（直接运行 `mio`，不带 `--http`）由进程直接打开数据库，不经过授权，属于用户自己的本机信任边界。「接入」页会写明这一点。

## MCP 工具（V1）

### 写入
| 工具 | 作用 |
|---|---|
| `submit_snapshot(account_id, as_of, source, items, cash_cents?, transfer_cents?)` | 返回 snapshot_id、status、message、差异和异常提示。默认直接生效，仅返回 pending 时需要再确认。`transfer_cents` 为可选有符号整数分：正数表示自上一份快照以来转入本账户，负数表示转出，0 或省略表示没有记录 |
| `create_transfer(from_account_id, to_account_id, amount_cents, as_of?, note?)` | 一次填写两侧，原子写入转出、转入两份快照并返回转账和两份快照。`amount_cents` 为正整数分；`as_of` 默认今天；`note` 最多 200 字。两侧各自从 `as_of` 及之前最新的已确认快照生成新快照，净资产不变 |
| `undo_transfer(transfer_id)` | 仅当两份生成的快照都已确认、且各自仍是账户最新已确认快照时，整笔撤销并返回更新后的转账；任一侧有更新快照、处于待确认/部分生效或已撤销时明确报错 |
| `confirm_snapshot(snapshot_id)` | 确认生效；已确认时返回 `outcome: "already_confirmed"`；命中异常规则时拒绝并提示去桌面端 |
| `reject_snapshot(snapshot_id, reason?)` | 丢弃；已拒绝时返回 `outcome: "already_rejected"` |
| `undo_snapshot(account_id)` | 撤回该账户最近一次确认 |
| `submit_purpose_change(action, purpose_id?, account_id?, name?, target_cents?)` | 返回变更 id、status、message 和前后预览；仅 pending 需确认 |
| `confirm_purpose_change(change_id)` | 用户确认预览后生效。预览依据已变化时，丢弃后重新提交 |
| `reject_purpose_change(change_id, reason?)` | 丢弃待确认的变更，保存原因 |
| `upsert_account(...)` | 新建或修改账户 |
| `set_loan_terms(account_id, anchor_date, anchor_principal_cents, annual_rate, method, payment_day, remaining_periods, day_count?)` | 设置/重设贷款条款；账户必须是 liability。anchor_date 当天没有快照时自动写一条 confirmed 快照 |
| `set_loan_history(account_id, original_principal_cents, disbursement_date?, first_payment_date, total_periods, method, initial_annual_rate, rate_changes?, prepayments?, day_count?)` | 「从头算」：按首期开始完整重放还款计划；会替换该账户的锚点条款 |
| `set_plan_targets(plan_id?, plan_name?, base_units?, unit_cents?, items)` | 为长赢账户按基金代码 upsert 目标份数；账户尚未标记时自动标记；`base_units` 可省略或传空字符串清空上限；不删除未列出的品种 |
| `set_plan_units(plan_id? 或 plan_name + code, units, note?)` | 记录且慢内部的「我的份数」，按账户 + 基金代码覆盖并保留修改时间 |
| `link_plan_holding(plan_id? 或 plan_name + code, account_id, plan_code?, units?, unlink?)` | 关联或解除外部账户持仓；`plan_code` 默认等于 `code`；同一外部持仓可拆份关联到多个计划品种，已关联其他品种时必须填 `units`，重复关联同一品种会被拒绝；首次省略 `units` 时用成本或市值建议值 |
| `set_fund_category(code, category)` | 设置基金代码的全局类别：1 现金、2 A 股、3 境内债券、4 海外新兴市场股票、5 海外债券、6 海外成熟市场股票、7 原油、8 黄金；传 0 清除分类，恢复为未分类。类别由所有计划账户和外部持仓按代码共用 |
| `set_fund_index(code, index_name)` | 设置基金代码的全局跟踪指数（如 沪深300、中证500）；传空字符串清除登记，恢复为无指数（主动基金、货币基金、主动债券等）。指数由所有计划账户按代码共用；`get_plan_progress` 返回每个品种的 `index_name` 和按指数汇总的 `index_groups` |
| `set_index_code(index_name, code)` | 设置指数在桌面「指数」页名称旁显示的代码（如 `{"index_name":"沪深300","code":"000300"}`、`{"index_name":"恒生科技","code":"HSTECH"}`）；传空字符串清除映射，该指数不再显示代码。代码去除首尾空格后最多 32 字且不含空白或控制字符；指数名称为空报错。映射按指数名称全局保存，与行情和历史日线无外键；返回 `index_name` 和 `code`（清除后 `code` 为空字符串） |
| `submit_index_quotes(source, items)` | 写入 Agent 采集的指数行情，`items` 每项为 `{index_name, as_of, close?, change_pct?, pe_ttm?, pb?, pe_percentile_3y?}`；同一 (指数名称, 数据日期) 覆盖原行，重复执行不产生重复数据。返回写入后每个指数的最新行情 |
| `submit_index_history(source, items)` | 写入 Agent 采集的指数历史日线，`items` 每项为 `{index_name, trade_date, close}`；一次可提交多个指数和多天，整批校验通过后才写入，同一 (指数名称, 交易日) 覆盖原行。返回 `{"written": n}` |
| `submit_cash_flows(source, items)` | 写入家庭收入、支出和内部转账，`items` 每项为 `{month, occurred_on?, member, direction, category, amount_cents, note?}`；整批（最多 500 条）校验通过后才写入，任一条不合法则一条都不写。返回 `{"created": [...], "count": n}` |
| `update_cash_flow(id, ...)` | 替换一条收支记录的可编辑字段，校验规则同 `submit_cash_flows`；id 不存在时明确报错 |
| `delete_cash_flow(id)` | 删除一条收支记录；id 不存在时明确报错。返回 `{"id": ..., "deleted": true}` |
| `import_cash_flow_csv(path, member, source?, dry_run?)` | 导入本机微信、支付宝或银行导出的 CSV 账单到收支，规则同桌面「导入账单」：`path` 为绝对路径，`member` 须已登记，`source` 可选 `wechat` / `alipay` / `bank`（省略自动识别），金额元转整数分，UTF-8 失败回退 GBK。`dry_run: true` 只解析去重预览不写库。返回 `source`、`source_label`、`path`、`member`、`dry_run`、`header_line`、`rows_total`、`imported`、`would_import`（仅 dry_run）、`skipped_duplicate`、`skipped_excluded`、`skipped_invalid`、`invalid_examples`、`months` 和 `sample`。支付宝 `收/支` 为 `支出` 或 `收入`、`交易状态` 为 `交易关闭` / `已关闭` 的行按不计收支跳过并计入 `skipped_excluded`。有外部单号按 (单号, 方向, 金额) 判重，无单号按 (日期, 金额, 方向, 成员, 类别, 备注) 判重；重复调用同一文件不重复入库。只在可写服务提供 |
| `create_recurring_plan(name, kind, from_account_id?, to_account_id, amount_cents, day_of_month, start_month?, note?)` | 新建每月固定日执行的周期计划；`kind` 为 `transfer`（需要转出和转入账户）或 `deposit`（只需入账账户）。创建时不写快照，返回计划 |
| `update_recurring_plan(plan_id, name?, amount_cents?, day_of_month?, start_month?, note?, active?)` | 修改规则或启停；省略的字段保持不变，`note` 传空字符串可清除。只影响还没有执行记录的月份，已生成的历史不重算；返回更新后的计划 |
| `delete_recurring_plan(plan_id)` | 只删除规则，保留已生成的执行记录、快照和转账；返回 `{"id": ..., "deleted": true}` |
| `run_due_recurring_plans()` | 立即检查并生成所有到期且从未执行过的月份；返回 `as_of`、`generated`、`confirmed`、`pending`、`skipped`、`failed` 和逐项 `items`。可重复调用，已有任何执行记录的月份不会重生成 |
| `undo_recurring_run(run_id)` | 撤销一期生成结果：转账沿用 `undo_transfer` 规则，缴存沿用快照撤销规则；撤销后该月不会自动重生成。跳过或失败记录没有可撤销对象，会明确报错 |
| `skip_recurring_month(plan_id, month?)` | 手动把某一月标为跳过，不生成快照或转账；`month` 省略取当前月，必须不早于 `start_month` 且当月尚无执行记录。返回跳过的执行记录 |

#### 确认与拒绝的幂等语义

`confirm_snapshot` 和 `reject_snapshot` 只在快照尚未到达目标终态时改变数据。重复调用返回成功，并在原有快照字段之外多带一个 `outcome`。

| 调用 | 当前状态 | 结果 |
|---|---|---|
| `confirm_snapshot` | pending | `outcome: "confirmed"`；写入确认时间并记一条 `confirm` 审计 |
| `confirm_snapshot` | confirmed | `outcome: "already_confirmed"`；不写审计，`confirmed_at` 不变，也不再重新计算异常规则 |
| `confirm_snapshot` | rejected 或 undone | 报错并说明当前状态；提示提交新快照 |
| `reject_snapshot` | pending | `outcome: "rejected"`；记一条 `reject` 审计 |
| `reject_snapshot` | rejected | `outcome: "already_rejected"`；不写审计 |
| `reject_snapshot` | confirmed | 报错并说明已确认；提示用 `undo_snapshot` 撤销 |
| `reject_snapshot` | undone | 报错并说明已撤销；需要记录时提交新快照 |

`pending` 是唯一还能改变的起点。`undone` 是撤销后的终态，不能再确认或拒绝。快照不存在仍然报 `not found`。对 pending 快照，账户已归档仍然拒绝写入，命中异常规则仍然拒绝确认。幂等只覆盖「已经处于目标终态」的重复调用，不改变 `undo_snapshot` 的语义。

返回结构保持兼容：原有 `id`、`account_id`、`as_of`、`status`、`source`、`source_note`、`currency`、`cash_cents`、`items`、`created_at`、`confirmed_at` 仍在顶层，新增 `outcome`。

### 读取
| 工具 | 作用 |
|---|---|
| `list_accounts()` | 账户列表及各自最近快照日期 |
| `get_data_health(stale_after_days?)` | 各活跃账户最新已确认快照日期、距今天数与 fresh/stale/missing 状态，以及待确认快照和用途变更数量。阈值默认 14 天 |
| `get_holdings(account_id?)` | 当前持仓，可按账户过滤。有计划的贷款按下方余额规则估值 |
| `get_net_worth(as_of?, exclude_real_estate?)` | 默认包含房产和房贷。传 true 后，总额及分组排除标记的不动产账户树。MCP 默认口径独立于桌面勾选框 |
| `get_history(account_id?, from?, to?, exclude_real_estate?)` | 净资产或单个账户的余额序列。净资产支持相同的口径选项，单账户查询返回该账户的完整序列。每个点带 `onboarding_cents`（当日首次出现快照的账户带来的金额）、`comparable_change_cents`（剔除新账户后与上一有数据日相比的变化）、`transfer_cents`（当日记录的转入/转出合计，为 0 时省略）和 `market_change_cents`（`comparable_change_cents` 减去 `transfer_cents`） |
| `explain_change(from, to?, exclude_real_estate?)` | 解释两个日期之间的净资产变化，按账户和持仓拆分现金、份额流向和价格影响。`from` 必填。区间内首次出现快照的账户标记 `onboarded`，其金额另计为 `onboarding_cents`，`comparable_change_cents` 已剔除。另返回 `transfer_cents`（区间内记录的转入/转出合计）和 `market_change_cents`（同口径变化减去转入/转出） |
| `list_pending()` | `snapshots` 为待确认快照，`purpose_changes` 为待确认用途变更 |
| `list_transfers(limit?)` | 最近内部转账，按创建时间倒序；每行带 id、as_of、转出/转入账户 id 与名称、amount_cents、note、推导的 status、两份快照 id、created_at 和可选的 undone_at。`limit` 默认 20、最大 100；`transfers` 为数组。只在完成迁移 0030 的库上提供 |
| `list_recurring_plans()` | 全部周期计划，每行带规则字段、账户名称和最近一次执行摘要（`last_run_status` / `last_run_month` / `last_run_as_of`）；返回 `{"plans": [...]}`。只在完成迁移 0031 的库上提供 |
| `list_recurring_runs(plan_id?, limit?)` | 周期计划执行记录，按月份倒序；可按 `plan_id` 过滤，`limit` 默认 20、最大 100。每行带复制下来的计划名称、类型和金额、月份、日期、推导状态、跳过/失败原因和关联的转账或快照 id；返回 `{"runs": [...]}`。只在完成迁移 0031 的库上提供 |
| `get_purpose_progress(purpose_id?)` | 按用途查询合计、目标、完成百分比。省略 ID 返回全部用途，包括余额为零的用途 |
| `get_loan(account_id, schedule?)` | 贷款条款（含 `terms.day_count`）+ 当前剩余本金、剩余期数、下期月供/本金/利息、剩余总利息；`schedule:true` 返回未来全部期次 |
| `get_loan_history(account_id, from?, to?, schedule?)` | 返回 `history.day_count`。完整历史计划的当前状态（含已还本金/利息/合计/提前还款合计）与每期明细；`from`/`to` 按期号（1 起）切片，`schedule:true` 返回全部 |
| `reconcile_loan_history(account_id, samples)` | 只读对账：用银行 App 抄来的几期月供/本金/利息（可选余额）反推利率调整的生效日与当期本金算法，返回每期是否对上、差额和建议后的条款 |
| `get_index_quotes(index_name?)` | 省略 `index_name` 返回每个指数的最新一条行情；给出 `index_name` 返回该指数的全部历史，按 `as_of` 升序 |
| `get_index_history(index_name, from?, to?, limit?)` | 返回指定指数的历史日线，按 `trade_date` 升序；`from`/`to` 过滤交易日，`limit` 默认 500、最大 2000，超出时保留最新行 |
| `list_cash_flows(from_month?, to_month?, member?, direction?, category?)` | 收支明细，按月份倒序（同月按日期和录入时间倒序）；`from_month`/`to_month` 为闭区间 `YYYY-MM`。返回 `items` 和 `totals`：`income_cents`、`expense_cents`、`net_cents`（收入 − 支出）、`transfer_cents`（内部转账，单独合计）和 `entries` |
| `get_cash_flow_summary(from_month?, to_month?, member?, direction?, category?, group_by?)` | 区间收支汇总，`group_by` 为 `month`（默认）、`member` 或 `category`；每组返回 `key` 和与 `list_cash_flows` 相同的合计字段，另有整段区间的 `grand`。月份组按月份升序，成员和类别组按收入加支出从大到小 |
| `get_plan_progress(plan_id?, plan_name?)` | 每个长赢账户的品种对比：类别（`category` / `category_name`）、跟踪指数（`index_name`，空表示无指数）、目标、且慢手填、外部关联（按账户分列）、合计、差额、当前持仓份额和金额；有基准份数时还返回完成度。按类别 1→8 分组、未分类最后，组内按目标份数从大到小、目标相同再按合计份数、再按基金代码；另返回按指数汇总的 `index_groups`，按目标份数从大到小、目标相同再按合计份数、再按指数名称，无指数最后。省略参数返回全部计划账户 |

### 数据新鲜度

`get_data_health` 只列出活跃账户，归档账户和归档账户下的组合除外。账户的有效日期取它自己与其下级组合中最近的一次已确认快照，因为余额按账户树汇总。日期正好等于阈值算 `fresh`；超过阈值算 `stale`；整棵树都没有快照算 `missing`，此时不返回 `days_since`。`stale_after_days` 默认 14，可设为 1-3650。返回中的 `pending_snapshots` 和 `pending_purpose_changes` 是尚未确认的数量。

### 净资产走势与同口径变化

`get_history` 的每个点保留 `as_of` 和 `value_cents`（截至该日的有效净资产，含贷款计划余额），并新增两个字段区分「新账户入账」和真实涨跌：

- `onboarding_cents`：该日首次出现快照的账户带来的金额（首次出现按账户在整条已确认快照历史里第一次出现判断，贷款计划生成的首个余额不计入）。没有新账户时省略。
- `comparable_change_cents`：`value_cents` 减去上一有数据日的 `value_cents`，再减去当日 `onboarding_cents`，即剔除新账户入账后的同口径变化。最早一个历史点没有更早的日期可比，不返回该字段。使用 `from` 过滤时，窗口内第一个点仍与 `from` 之前最近的有数据日比较，且之前已出现过的账户不会再次算作入账。
- `transfer_cents`：当日已确认快照记录的转入/转出合计（正数转入、负数转出），没有记录时省略。首次出现快照的账户整笔计入 `onboarding_cents`，不再重复计入转入。
- `market_change_cents`：`comparable_change_cents` 减去 `transfer_cents`，即不含转入/转出的涨跌。最早一个历史点不返回。

这些字段与 `account_id`、`exclude_real_estate` 口径一致。`explain_change` 同步返回 `onboarding_cents`（区间内没有期初余额、期末才首次出现的账户金额）、`comparable_change_cents`、`transfer_cents` 和 `market_change_cents`，对应账户带 `onboarded: true`。

### 变化解释

`explain_change` 读取与 `get_net_worth` 相同的有效余额：每个账户在指定日期的已确认快照，设有计划的贷款按计划计算。`from` 必填，`to` 省略时取今天，两者都必须是 `YYYY-MM-DD`；`from` 晚于 `to` 返回错误，同一天返回零变化。`exclude_real_estate` 与 `get_net_worth` 同口径，返回的 `from_net_cents`、`to_net_cents` 等于同一日期、同一口径下的净资产。

每个有变动的账户返回期初、期末、变动、现金变动和持仓变动。有变动的持仓按 code 优先、其次 name 对齐：两侧份额都能解析为正数时，`estimated_flow_cents` =（期末份额 − 期初份额）× 期末价格，其中期末价格 = 期末市值 ÷ 期末份额，整笔精确计算后四舍五入到分；`estimated_price_effect_cents` = 变动 − 估算流向。只有一侧存在的持仓分别为 `new`（流向为期末市值）和 `cleared`（流向为期初市值的相反数）；两侧都在但一侧份额显式为 `0` 时，按期末为零记 `cleared`、期初为零记 `new`，流向等于市值差额，价格影响为 0。份额缺失或两侧都为零时状态为 `unpriced`，两项估算省略，只返回市值差额。账户和持仓都按变动绝对值降序；没有变动且没有现金或持仓明细的账户不返回。

估算把份额变化按期末价格折算成净买入/卖出，不区分分红、拆分或盘中交易时点，因此只用于解释方向。

#### 转入/转出

`submit_snapshot` 的可选 `transfer_cents` 记录「自上一份快照以来这个账户自己转进/转出了多少钱」，正数转入、负数转出、0 或省略表示没记。它随快照保存（迁移 0029 的 `snapshots.transfer_cents`），确认、拒绝、撤销和导出都保留；老快照读出为 0，行为与升级前一致。

- 账户级 `transfer_cents`：区间 `(from, to]` 内该账户所有已确认快照的转入合计。区间内首次出现快照的账户整笔计入 `onboarding_cents`，其 `transfer_cents` 为 0，避免同一笔钱既算入账又算转入。
- `market_change_cents`：账户级等于 `change_cents − transfer_cents`。
- 持仓行 `transfer_cents`：按各行的 `change_cents` 比例分摊账户级转入，四舍五入到分后把尾差补给变动最大的行，保证行合计等于账户级转入；各行 `market_change_cents = change_cents − transfer_cents`。持仓行互相抵消（合计为 0）时整笔转入记在变动最大的行；没有持仓行时只在账户级记录，行内不出现转入。
- 现有 `estimated_flow_cents` / `estimated_price_effect_cents` 的含义不变。

例：同一天从招行现金转 5000 元到有知有行。两份快照都记 `transfer_cents`（转出 `-500000`、转入 `500000`），`get_history` 当天 `change_cents` 仍为 0、`transfer_cents` 为 0（一进一出相抵），`explain_change` 两个账户的 `market_change_cents` 都是 0。若只更新转入方，`explain_change` 的 `transfer_cents` 为 500000、`market_change_cents` 为 0。

#### 内部转账（create_transfer / list_transfers / undo_transfer）

桌面「账户管理 → 内部转账」和 MCP 的 `create_transfer` 共用同一个领域服务：一次填写转出、转入两侧，在同一个事务里写入两份快照和一条 `transfers` 记录（迁移 `0030_transfers.sql`），任一侧校验或写入失败时什么都不写。`list_transfers` 查询最近记录，`undo_transfer` 整笔撤销。

**输入**

```json
{
  "from_account_id": "acc_cmb",
  "to_account_id": "acc_yz",
  "amount_cents": 500000,
  "as_of": "2026-12-24",
  "note": "招行转有知有行"
}
```

- `from_account_id`、`to_account_id` 必须不同，且都是未归档、没有下级组合、币种为 CNY、没有贷款计划的账户或组合；顶层账户下有组合时直接选组合。归档账户、非 CNY 账户、有组合的上级账户、贷款账户都会明确报错。
- `amount_cents` 是正整数分，上限 `1000000000000`（100 亿元）；`as_of` 为 `YYYY-MM-DD`，省略取今天；`note` 去掉首尾空白后最多 200 字。
- 两侧在 `as_of` 及之前都必须有已确认快照；`as_of` 不能早于任一侧最新已确认快照的日期，否则新快照永远成不了当前余额，直接拒绝。

**输出**

`create_transfer` 和 `undo_transfer` 返回一份 `Transfer`，`list_transfers` 返回 `{"transfers": [...]}`（按创建时间倒序，`limit` 默认 20、最大 100）。列表行只带 `from_snapshot_id`、`to_snapshot_id`；创建和撤销还会带 `from_snapshot`、`to_snapshot` 两份完整快照：

```json
{
  "id": "trf_...",
  "as_of": "2026-12-24",
  "from_account_id": "acc_cmb",
  "from_account_name": "招行",
  "to_account_id": "acc_yz",
  "to_account_name": "有知有行稳钱",
  "amount_cents": 500000,
  "note": "招行转有知有行",
  "status": "confirmed",
  "from_snapshot_id": "snp_...",
  "to_snapshot_id": "snp_...",
  "from_snapshot": {
    "id": "snp_...",
    "account_id": "acc_cmb",
    "as_of": "2026-12-24",
    "status": "confirmed",
    "source": "manual",
    "source_note": "内部转账：转出至「有知有行稳钱」 · 备注：招行转有知有行",
    "currency": "CNY",
    "cash_cents": 1234500,
    "items": [],
    "transfer_cents": -500000,
    "created_at": "2026-12-24T02:00:00Z",
    "confirmed_at": "2026-12-24T02:00:00Z"
  },
  "to_snapshot": {
    "id": "snp_...",
    "account_id": "acc_yz",
    "as_of": "2026-12-24",
    "status": "confirmed",
    "source": "manual",
    "source_note": "内部转账：来自「招行」 · 备注：招行转有知有行",
    "currency": "CNY",
    "cash_cents": 850000,
    "items": [],
    "transfer_cents": 500000,
    "created_at": "2026-12-24T02:00:00Z",
    "confirmed_at": "2026-12-24T02:00:00Z"
  },
  "created_at": "2026-12-24T02:00:00Z"
}
```

**余额调整规则**

两份快照都以各自账户在 `as_of` 及之前最新的已确认快照为基准，日期记为 `as_of`，`source` 为 `manual`，`source_note` 写明「内部转账：转出至/来自「对方账户」」及备注。原基准快照的 `cash_cents`、持仓明细和成本会被复制或调整，不修改历史快照。

- 转出：总额减去 `amount_cents`，`transfer_cents = -amount_cents`。基准有现金余额（`cash_cents` 非空）时从现金扣减，现金不足直接报错，不允许负现金；没有现金余额但有持仓且所有持仓都没有数量（`quantity` 为空）时，按各持仓市值占比扣减，任一持仓带份额则拒绝并提示「该账户持仓带份额，内部转账前需要先手动更新余额」；没有现金也没有持仓时明确报错。持仓市值合计不足也报错。
- 转入：总额加上 `amount_cents`，`transfer_cents = +amount_cents`。有持仓且所有持仓都没有数量时，按市值占比增加各持仓并保持原有比例（同一快照里的现金余额保持不变）；否则基准有现金余额（包括 0）时加到现金；既带份额又没有现金余额时拒绝并提示「该账户持有带份额的基金/股票，转入需先手动更新余额快照」；没有现金也没有持仓时明确报错。
- 按比例分配采用「先取整、尾差按最大余数分配」：每一项先拿精确份额的向下取整，剩余的分按小数余数从大到小逐项补 1（余数相同保持原顺序）。因此各项之和严格增加/减少 `amount_cents`，转出不会把任何一项扣成负数或超过其原市值，转入不会丢失分。例：三项市值各 1 分转入 2 分，按余数相同取前两项，结果各项增加 1、1、0 分。
- 基准快照在读取后、事务写入前发生变化（例如并发写入了更新快照）时返回冲突错误，请重试；不会用过期基准写入。

**确认与状态**

- 两份快照沿用现有确认开关：默认直接 `confirmed`；开启「大额变动需要确认」后两份都是 `pending`，需要分别 `confirm_snapshot`。命中异常规则时 `confirm_snapshot` 返回 `ErrAnomaly`，需在桌面「待确认」里确认（桌面确认会绕过异常规则）或丢弃；不会悄悄跳过异常检查。
- 转账 `status` 不单独保存，由两份快照状态实时推导：两侧都 `pending` → `pending`；都 `confirmed` → `confirmed`；都 `undone` → `undone`；都 `rejected` → `rejected`；其余不一致组合（如只确认了一侧、一侧确认一侧撤销）→ `partial`。确认、拒绝、撤销任意一侧后 `list_transfers` 立即反映，不会出现两边状态不一致。
- 转账生成的两份快照在桌面总览账户行显示「转入/转出」标签及来源备注（`source_note`），待确认卡片也会展示来源备注。

**同日多笔与同日手动快照**

- 基准按 `as_of DESC, confirmed_at DESC, rowid DESC` 取最新已确认快照，因此同一天从同一账户连续转出三笔会逐笔级联：每笔以上一笔生成的快照为基准，最终余额等于起始余额减三笔合计。`get_history` 把同一天所有已确认快照的 `transfer_cents` 相加，所以当天 `transfer_cents` 是三笔合计（不是最后一笔）；每个子账户各记自己的转入；`explain_change(前一天, 当天)` 顶层 `transfer_cents` 为两侧合计 0、`market_change_cents` 和净资产不变；查询更早区间也不受影响。
- 同一天已有手动快照在前：转账以该手动快照为基准，手动快照自己的 `transfer_cents` 为 0，当天合计仍只包含转账金额。转账之后再写一份同日手动快照：新快照成为最新已确认快照，`get_history` 仍把当天两份快照的 `transfer_cents` 相加（不丢失、不重复），但此后 `undo_transfer` 会因转入/转出侧有更新快照而拒绝。手动快照按转账后余额填写时当天 `market_change_cents` 为 0；若按转账前余额重填，则当天余额回退到重填值，差额体现在 `market_change_cents`（例如从 10 万转出 2 万后又手动写成 10 万，`transfer_cents` 仍是 -2 万，`market_change_cents` 为 +2 万）——这是按最新快照重述余额的结果，不会悄悄吞掉转账标记。

**撤销边界**

`undo_transfer(transfer_id)` 仅当两份生成的快照都是 `confirmed`，且各自仍是所在账户的最新已确认快照（按 `confirmed_at`、`rowid` 判断）时才允许。满足时在同一个事务里把两份快照都改为 `undone`、记录 `transfers.undone_at` 并各记一条 `undo` 审计；之后余额、`get_history`、`explain_change` 都回到转账前，当天 `transfer_cents` 不再包含这笔，也没有孤立的转入/转出标记（两份快照保留为 `undone` 行，不计入余额和走势）。

- 任一侧在这笔转账之后有更新的已确认快照（包括同一天更晚的手动快照或另一笔转账）时拒绝，并指出是转出侧还是转入侧、最新快照日期；需要先撤销更新的快照（或用 `undo_transfer` 撤销更晚的转账）再重试。
- 转账处于 `pending`、`partial`、`rejected` 或已 `undone` 时拒绝撤销；待确认的快照请先在待确认里确认或丢弃。
- 同一天多笔转账按倒序撤销：先撤销最后一笔，再撤销前一笔；顺序正确时每一笔都能完整恢复。

**只读与旧库**

`create_transfer` 和 `undo_transfer` 只在可写服务中提供。`list_transfers` 只在完成迁移 0030 的数据库上暴露（只读服务按 schema 版本控制），迁移 0029 及更早的库仍可查询原有工具，需先启动桌面或可写 CLI 完成迁移。导出格式随迁移 0030 升到 13，详见 [备份、恢复与导出](backup.md#导出数据)。

#### 周期计划（recurring plans）

桌面「账户管理 → 周期计划」、MCP 的 `create_recurring_plan` / `update_recurring_plan` / `run_due_recurring_plans` 等工具共用同一套领域服务。计划在每月 `day_of_month`（1–28）从 `start_month` 起执行一次：

- `kind: "transfer"`：从 `from_account_id` 向 `to_account_id` 转 `amount_cents`，内部复用 `create_transfer`，一次写两份快照和一条转账，净资产不变。账户规则与 `create_transfer` 相同（未归档、CNY、没有下级组合和贷款计划），两侧不能相同。
- `kind: "deposit"`：向 `to_account_id` 记一笔缴存，只写一份快照，`transfer_cents = +amount_cents`，余额按转入规则增加：无份额持仓按市值比例增加并保持原比例（尾差按最大余数分配，合计严格等于金额），否则加到现金；持有带份额的基金/股票又没有现金余额时失败并记录原因。`from_account_id` 必须省略。
- 名称最多 100 字，`note` 最多 200 字；金额为正整数分，上限 `1000000000000`；`start_month` 为 `2000-01` 到 `2100-12`，省略时取创建时的下一个月。创建计划不写任何快照，等到期后由同步生成。

**到期判定与补生成**

`run_due_recurring_plans` 以当前本地日期为 `today`，对每个 `active` 计划检查从 `start_month` 到当前月的每个月：

1. 该月 `day_of_month` 拼出的日期不晚于 `today`（`day_of_month <= 当月天数` 由 1–28 的范围保证）；
2. 该计划在这个月还没有任何执行记录（`UNIQUE(plan_id, month)`）。

满足条件的月份按「月份从旧到新」生成，同一个月内按 `day_of_month` 从小到大、再按计划创建时间、id 排序，所以同一账户同一天的多条计划逐笔级联（后一条以上一条生成的同日快照为基准），较晚月份也建立在较早月份生成的余额之上。`start_month` 可以早于当前月，会按上述顺序补齐所有从未执行过的到期月份；一次检查最多回溯 600 个月。`today` 早于 `start_month` 或没有到期月份时返回空 `items`。

**执行时机**

- 桌面端在启动时执行一次（在打开窗口前），之后每 30 分钟检查一次，跨过午夜后由下一次检查补上当天到期的月份；窗口重新获得焦点或从后台恢复时自动重新加载当前页数据，新建、编辑、撤销等写操作后也会重新加载。
- `mio --recurring-sync` 执行一次并把与 `run_due_recurring_plans` 相同的 JSON 摘要写到标准输出后退出；与 `--read-only` 互斥。`mio` 的 stdio / `--http` 正常启动不自动执行周期计划（与贷款同步不同）。
- MCP 的 `run_due_recurring_plans` 可随时立即检查。

**冲突与跳过规则**

每一期在写入前先检查涉及的每个账户（转出侧和转入侧，缴存只看入账账户）：

- 该账户在到期日 `due` 及之前没有已确认快照 → 本期记为 `skipped`，原因写明「账户「…」在 YYYY-MM-DD 及之前没有已确认快照」；
- 该账户最新的已确认快照日期晚于 `due` → 本期记为 `skipped`，原因写明「账户「…」已有更晚的已确认快照 YYYY-MM-DD（晚于周期日 YYYY-MM-DD）」。

跳过时只写一条 `status: skipped` 的执行记录和原因，不写快照、转账，也不覆盖或强制改写任何已有快照；其他计划、其他月份和同一计划的其他到期月份继续处理，不受影响。到期日当天已有的已确认快照（包括同日更早生成的其他周期计划）视为可用基准并继续级联，只有更晚日期的快照才算冲突。事务内若发现基准快照被并发修改（`ErrTransferConflict`），该期同样记为 `skipped`，原因「基础快照在记录过程中发生变化」。其他写入失败（例如转出侧现金不足、带份额持仓无法转入）记为 `failed` 并保存错误原因，不中断其他月份。

**幂等与状态**

- 同一计划同一月份唯一：`recurring_plan_runs` 的 `UNIQUE(plan_id, month)` 加上「检查是否存在 + 写结果」在同一事务里完成，任何已有执行记录（`confirmed`、`pending`、`skipped`、`failed`、`undone`、`rejected`、`partial`）都会阻止该月再次生成。重复调用 `run_due_recurring_plans` 或 `--recurring-sync` 是空操作，不重复写快照；并发同步只有一方成功，另一方按已存在跳过。
- 执行记录与生成的转账/快照在同一事务写入；转账通过 `InsertTransferWithRun` 写入，缴存通过 `InsertRecurringSnapshot` 写入（同时校验基准快照仍是当前最新已确认快照），不会出现「有记录没快照」或「有快照没记录」。
- 关联了 `transfer_id` 或 `snapshot_id` 的执行记录在读取时按转账或快照当前状态推导：转账沿用 pending / confirmed / undone / rejected / partial，缴存为 pending / confirmed / undone / rejected。因此确认、拒绝或撤销对应快照后，`list_recurring_runs` 和计划的 `last_run_status` 立即反映；`skipped` 和 `failed` 保留落库状态。
- 生成的快照沿用现有确认开关：默认直接 `confirmed`；开启「大额变动需要确认」后，缴存快照为 `pending`，转账两侧都是 `pending`，需要分别 `confirm_snapshot`。待确认的执行记录同样计入 `generated` 并计入 `pending`，且已经占用该月份，不会因再次同步而重新生成。周期生成的转账、缴存快照在桌面总览/待确认里和其他转账/快照一样展示，来源备注为「周期计划：{计划名}」并附带计划备注（截断到 200 字）。

**暂停、恢复与编辑**

- `active: false`（暂停）后不再生成任何新月份，已生成的快照、转账和执行记录不受影响；暂停期间到期的月份不会在暂停时写入任何记录。
- 重新启用（`active: true`）时只补齐「到期且从未有过执行记录」的月份；暂停期间被手动跳过、或曾失败、已撤销、已拒绝的月份都不会自动重生成。
- `update_recurring_plan` 可改名称、金额、每月日、起始月、备注和启停，只影响还没有执行记录的月份；已生成的执行记录保留当时的 `plan_name` / `kind` / `amount_cents`，历史快照和转账不重算。把 `start_month` 改早会补生成此前从未执行过的到期月份；改晚不会删除已有历史。计划的类型（`transfer` / `deposit`）和账户在创建后不可修改，需要换账户请新建计划。
- `delete_recurring_plan` 只删除规则，执行记录（含复制的计划名、类型、金额）、生成的快照和转账全部保留，未来月份不再生成。
- `skip_recurring_month` 把某一月标为 `skipped`（原因「手动跳过本月」）：`month` 省略取当前月，必须不早于 `start_month`、计划处于启用状态且该月尚无执行记录；跳过后的月份不会自动重生成，也不会再生成快照。

**撤销边界**

`undo_recurring_run(run_id)` 只撤销一期已生成的结果，并沿用各自既有规则：

- 转账期：等同 `undo_transfer`，要求生成的两份快照都是 `confirmed` 且各自仍是账户最新已确认快照；同事务把两份快照标为 `undone`、记录 `transfers.undone_at`、把执行记录标为 `undone` 并记审计。任一侧有更晚的已确认快照、处于 `pending` / `partial` / `rejected` / `undone` 时拒绝并说明原因。
- 缴存期：要求生成的快照是 `confirmed` 且仍是该账户最新已确认快照；同事务把快照标为 `undone`、执行记录标为 `undone` 并记 `undo` 审计。待确认（`pending`）需先确认或拒绝，有更新快照需先撤销更新的快照。
- `skipped`、`failed` 记录没有可撤销对象，调用会明确报错；已 `undone` 的记录不能重复撤销。撤销后的月份保留 `undone` 记录，不会自动重新生成；需要再次记录时只能手工转账/提交快照或新建计划。

**输入与输出示例**

创建缴存计划：

```json
{
  "name": "公积金缴存",
  "kind": "deposit",
  "to_account_id": "acc_fund",
  "amount_cents": 425000,
  "day_of_month": 22,
  "start_month": "2026-12",
  "note": "每月缴存"
}
```

返回：

```json
{
  "id": "rpl_...",
  "name": "公积金缴存",
  "kind": "deposit",
  "to_account_id": "acc_fund",
  "to_account_name": "公积金",
  "amount_cents": 425000,
  "day_of_month": 22,
  "start_month": "2026-12",
  "active": true,
  "note": "每月缴存",
  "created_at": "2026-12-25T02:00:00Z",
  "updated_at": "2026-12-25T02:00:00Z"
}
```

创建内部转账计划（`{"name":"招行转秋宝","kind":"transfer","from_account_id":"acc_cmb","to_account_id":"acc_qb","amount_cents":300000,"day_of_month":20,"start_month":"2026-12"}`）后调用 `run_due_recurring_plans`，假设当天是 2026-12-25，两份计划都已到期且账户在到期日及之前都有已确认快照：

```json
{
  "as_of": "2026-12-25",
  "generated": 2,
  "confirmed": 2,
  "pending": 0,
  "skipped": 0,
  "failed": 0,
  "items": [
    {
      "plan_id": "rpl_...",
      "plan_name": "招行转秋宝",
      "kind": "transfer",
      "month": "2026-12",
      "as_of": "2026-12-20",
      "amount_cents": 300000,
      "status": "confirmed",
      "run_id": "rpr_...",
      "transfer_id": "trf_..."
    },
    {
      "plan_id": "rpl_...",
      "plan_name": "公积金缴存",
      "kind": "deposit",
      "month": "2026-12",
      "as_of": "2026-12-22",
      "amount_cents": 425000,
      "status": "confirmed",
      "run_id": "rpr_...",
      "snapshot_id": "snp_..."
    }
  ]
}
```

`list_recurring_runs` 返回（`{"runs": [...]}`，按月份倒序；跳过和撤销行保留原因/关联 id）：

```json
{
  "runs": [
    {
      "id": "rpr_...",
      "plan_id": "rpl_...",
      "plan_name": "公积金缴存",
      "kind": "deposit",
      "month": "2026-12",
      "as_of": "2026-12-22",
      "amount_cents": 425000,
      "status": "confirmed",
      "snapshot_id": "snp_...",
      "created_at": "2026-12-22T02:00:00Z"
    },
    {
      "id": "rpr_...",
      "plan_id": "rpl_...",
      "plan_name": "招行转秋宝",
      "kind": "transfer",
      "month": "2026-11",
      "as_of": "2026-11-20",
      "amount_cents": 300000,
      "status": "skipped",
      "reason": "账户「招行」已有更晚的已确认快照 2026-11-21（晚于周期日 2026-11-20）",
      "created_at": "2026-12-25T02:00:00Z"
    }
  ]
}
```

`undo_recurring_run` 返回更新后的执行记录（`status: "undone"`，保留 `transfer_id` 或 `snapshot_id`）；`skip_recurring_month` 返回新建的 `skipped` 记录；`update_recurring_plan` 返回更新后的计划（含最新 `last_run_status` 等）。

**只读与旧库**

`create_recurring_plan`、`update_recurring_plan`、`delete_recurring_plan`、`run_due_recurring_plans`、`undo_recurring_run` 和 `skip_recurring_month` 只在可写服务中提供。`list_recurring_plans` 和 `list_recurring_runs` 在完成迁移 0031 的数据库上暴露（只读服务按 schema 版本控制）；迁移 0030 及更早的库仍可查询原有工具，需先启动桌面或可写 CLI 完成迁移。导出格式随迁移 0031 升到 14，新增 `recurring_plans` 和 `recurring_plan_runs`，详见 [备份、恢复与导出](backup.md#导出数据)。

### 本地文库与内容待确认

在桌面设置中开启「内容」并指定文库和扫描映射后，桌面、CLI 的 stdio 和 HTTP 模式都可以读取文章。可写服务提供下表七个工具，`--read-only` 提供其中五个查询工具。关闭模块后，全部 `content_*` 工具从列表消失，已有会话的调用也会被拒绝。资产开关控制桌面入口，资产工具沿用原有规则。

| 工具 | 输入 | 返回 |
| --- | --- | --- |
| `content_list` | `{}` | 文章标题、文库相对路径、状态、字数 |
| `content_search` | `{"title":"纸舟"}` | 标题包含指定文字的清单 |
| `content_read` | `{"path":"wechat/topics/boat.md"}` | 单篇文章的信息和原始 Markdown |
| `content_inbox` | `{}` | 状态为 `inbox` 的清单 |
| `content_pending` | `{}` | `changes` 含待处理提议的 id、kind、path、status、reason、created_at |
| `content_propose_create`（可写服务） | `{"status":"topics","title":"纸桥","body":"测量跨度","dir":"wechat/topics"}` | 新建提议。可选 dir、reason |
| `content_propose_update`（可写服务） | `{"path":"wechat/topics/boat.md","body":"# 纸舟\n试航","reason":"补充试航记录"}` | 修改提议。body 是完整的新 Markdown，reason 可选 |

每次查询从映射路径读取文件。重叠映射取最具体的路径，状态取值为 `inbox`、`topics`、`drafts`、`published`。文库内部的符号链接跳过。图片目录不列为文章，桌面预览可按文章或文库相对路径显示已有 PNG、JPEG、GIF 和 WebP。单次正文和单张图片预览上限均为 32 MiB。

**提交与审核。** 两个提议工具只向 Mio 的 SQLite 写入记录。返回值包含 `id`、`status: "pending"`、相对路径、`message` 以及 `before`、`after` 文本，新建时 `before` 为空。单篇编辑和提议正文最多 1 MiB，每条原因最多 4 KiB，50 条上限只计算状态为 `pending` 的提议。过期项仍列在待确认页，可随时拒绝。只运行可写 CLI 时，达到上限需打开桌面端处理已有提议。用户在桌面「待确认 → 内容改动」展开逐行对比后确认写入，或填写可选原因后拒绝。资产 `list_pending` 仍返回快照和用途变更。

**新建。** `status` 可选 `inbox`、`topics` 或 `drafts`。省略 `dir` 使用该状态首个已存在的映射目录。文件名采用本地日期时间和清洗、截短后的标题。收集箱按输入文字保存，选题和草稿以一级标题开篇，接可选正文。收集箱只有单文件映射时，请在设置里先添加目录。目录和文件名在提议时确定，确认不会另选目标。

**更新与冲突。** 桌面编辑保存即生效。Mio 比对编辑开始时的 SHA-256 和修改时间，外部改动后保留编辑框，可复制文本或重新载入。AI 提议按提交时的原始字节哈希核对；哈希变化会终止写入，将提议标记为 `expired`，只能丢弃并基于最新正文重新提议。新建时目标重名会保留已有文件和待处理提议，可以拒绝后换标题提交。确认、拒绝和过期均清除数据库记录中的前后正文。

所有写入再次检查当前开关、目标文库及映射范围。修改只接受清单内的普通 Markdown，保留原 BOM、权限和未改动行的换行。混合换行文件的新增行使用原文件中较多的换行，两者一样多时使用 LF。先在同一目录写隐藏临时文件并同步磁盘，修改在最后核对目标身份后原子替换，新建用独占的硬链接发布。外部程序仍可能在最后一次核对与替换之间修改目标。桌面写入到文件为止，版本提交由文库所有者处理。

桌面写作看板支持拖动卡片或用「移到」按钮换列，按同一平台的目录映射移动 Markdown，保留文件名和子目录。映射缺失或不唯一、文件重名或文章已被修改时会提示原因。

关闭内容模块会隐藏内容待确认分区及其计数，桌面保存、新建和审核也会被拒绝。已存提议保留，重新开启后可继续核对。

### 用途和目标

`create` 提交名称和可选目标。`update` 用完整的新名称和目标替换原设置，省略 `target_cents` 表示清除目标。目标为正整数分。`delete` 删除用途后，原属账户归入「未分类」。系统保留「未分类」的名称，允许为它设目标。

`assign` 指定 `account_id` 和 `purpose_id`，一个账户只采用一个用途。组合默认跟随上级，传入具体用途可覆盖，传 `inherit` 恢复跟随，传 `unclassified` 明确归入未分类。用途变更默认直接生效。开启「大额变动需要确认」后，提交返回 pending，确认前查询仍返回原数据。迁移后的旧账户从未分类开始。

查询对每个活跃资产账户或组合取最新已确认快照，将现金和持仓市值计入一次。`total_cents` 是人民币合计，外币余额按快照币种列在 `other_totals_cents`。设有目标才返回 `target_cents` 和 `percent`，百分比可以超过 100%。

例如，将虚构账户分配到应急金时，先用 `submit_purpose_change` 提交 `{"action":"assign","account_id":"acc_example","purpose_id":"emergency"}`。若返回 `pending`，向用户展示 `before` 和 `after`，同意后将返回的 `id` 作为 `change_id` 交给 `confirm_purpose_change`。用 `get_purpose_progress` 查询 `{"purpose_id":"emergency"}` 即可查看结果。

### 长赢份数与计划账户

长赢账户就是现有且慢账户。桌面端在「长赢份数」页把账户标记为计划账户并设置基准份数和每份金额，也可以在每个品种旁改类别；切换到「按指数」分组后可按每个指数查看合计、目标、差额、持仓金额和完成度，并在品种行内改跟踪指数。份数、类别和跟踪指数的改动都先暂存，由页面底部悬浮保存条统一保存，保存成功后按新类别或指数重新分组。MCP 的 `set_plan_targets`、`set_plan_units`、`link_plan_holding` 在账户尚未标记时也会自动标记（负债账户、有组合的账户、已作为外部持仓的账户除外）。目标是配置，不是快照，不走确认流程。E 大目标不自动从且慢拉取——现有接口没有逐品种目标字段，占位数据会显得权威；由桌面手填或 Agent 调用本工具写入。

份数是投入本金的口径：1 份 = 账户的 `unit_cents`，默认 ¥1000，而不是当前市值。`set_plan_units` 按「长赢账户 + 基金代码」覆盖手填值并保留 `my_units_updated_at`，与快照完全解耦，所以每晚同步不会覆盖或丢失。外部账户的持仓用 `link_plan_holding` 按「外部账户 + 基金代码 → 计划账户 + 品种」关联，每条关联单独保存份数；同一笔外部持仓可以拆份挂到多个计划品种，已关联其他品种时再关联必须明确填写本次份数。首次关联省略 `units` 时，工具用最新已确认快照里的成本（没有成本时用市值）÷ 每份金额给出建议值。建议值只用于预填，合计始终采用已保存的份数，避免市值涨跌把缺口算小。返回的每个外部明细都带 `linked_total_units`，表示这笔外部持仓在所有计划里已关联的份数总和。

`get_plan_progress` 的合计 = 且慢手填 + 外部关联；差额 = 目标 − 合计，正数表示还差，负数表示超出；完成度 = 合计 ÷ 目标，目标为 0 或账户没有基准份数时不返回百分比。品种先按类别 1→8 排列（未分类最后），组内按目标份数从大到小，目标相同再按合计份数从大到小，再按基金代码。每个品种带全局类别 `category`（0 表示未分类）和 `category_name`；类别按基金代码保存，桌面端和 `set_fund_category` 修改后所有计划账户同时生效。每个品种还带 `index_name`（空字符串表示无指数，如主动基金、货币基金、主动债券）；指数按基金代码全局保存，桌面端和 `set_fund_index` 修改后所有计划账户同时生效。每个计划账户的 `index_groups` 把所有跟踪同一指数的品种汇总成一行，字段为 `index_name`、`target_units`、`my_units`、`external_units`、`total_units`、`gap_units`、`market_value_cents` 和 `percent`（口径与品种相同，没有基准份数或目标为 0 时省略）；组值等于组内品种逐项相加，`market_value_cents` 是计划账户自身快照里的持仓金额、不含外部持仓；按目标份数从大到小、目标相同再按合计份数、再按指数名称排序，`index_name` 为空的无指数组始终排在最后（可以为空）。每个品种还带长赢账户最新已确认快照里的当前持仓 `quantity` 和 `market_value_cents`，与手填、外部份数各自的统计口径分开。品类来自长赢账户最新已确认快照、目标、手填份数和外部关联的并集：`in_snapshot: false` 表示当前快照里已没有这只基金，但手填份数仍保留并计入合计。外部持仓只读取对应账户最新已确认快照；快照里找不到该代码时标记 `missing` 并排除它自己的份数，提示主人解除关联或更新快照。同一 (外部账户, 基金代码) 可以有多条关联，每条按 (计划账户, 品种) 唯一；重复关联同一品种会报错，解除也只按这条关联解除，不影响同一持仓挂在别的计划上的份数。

只读 CLI 只在数据库完成迁移 0021（含 `plan_fund_categories`、`plan_fund_indexes`，以及 0019 的可空 `plan_accounts.base_units` 和按四列唯一的 `plan_holding_links`、`plan_targets`、`plan_units` 等表）后暴露 `get_plan_progress`，完成迁移 0023（`index_quotes`）后才暴露 `get_index_quotes`，完成迁移 0025（`index_daily`）后才暴露 `get_index_history`，完成迁移 0027（`cash_flows`）后才暴露 `list_cash_flows` 和 `get_cash_flow_summary`，完成迁移 0030（`transfers`）后才暴露 `list_transfers`，完成迁移 0031（`recurring_plans`、`recurring_plan_runs`）后才暴露 `list_recurring_plans` 和 `list_recurring_runs`；旧库仍可查询原有资产工具，需要先启动桌面完成迁移。只读 CLI 可打开迁移 0012 到 0031 的数据库（0026 新增 `index_codes`，0027 新增 `cash_flows`，0028 给 `cash_flows` 增加导入单号 `external_id`，0029 给 `snapshots` 增加 `transfer_cents`，0030 新增 `transfers`，0031 新增 `recurring_plans` 和 `recurring_plan_runs`；0027 的库仍可读取收支，只是单号为空），`set_index_code`、`submit_cash_flows`、`update_cash_flow`、`delete_cash_flow`、`import_cash_flow_csv`、`create_transfer`、`undo_transfer`、`create_recurring_plan`、`update_recurring_plan`、`delete_recurring_plan`、`run_due_recurring_plans`、`undo_recurring_run` 和 `skip_recurring_month` 只在可写服务中提供。

### 指数行情

指数行情是 Agent 采集、Mio 存储和展示的数据，不由 Mio 联网抓取。表 `index_quotes` 按 (指数名称, 数据日期) 唯一，每个指数每天一行，历史自然累积；重复写入同一天会覆盖该行。`index_name` 必须与 `plan_fund_indexes.index_name` 的字符串一致，但两表之间没有外键：`set_fund_index` 可以随时改跟踪指数，行情是按名称保存的全局数据。

| 字段 | 类型 | 说明 |
|---|---|---|
| index_name | string | 指数名称，去除首尾空格后非空，最多 60 字 |
| as_of | date | 数据日期 `YYYY-MM-DD`，不是抓取时间 |
| close | number \| null | 最新点位，非负；债券、原油、黄金等可以没有 |
| change_pct | number \| null | 日涨跌百分比，如 `-0.17` 表示 -0.17% |
| pe_ttm | number \| null | 市盈率 PE(TTM) |
| pb | number \| null | 市净率 PB |
| pe_percentile_3y | number \| null | 3 年市盈率历史百分位，0–100 |
| source | string | 数据来源，由 `submit_index_quotes` 统一写入，如 `妙想（东方财富）` |
| fetched_at | datetime | Mio 收到这条行情的时间，由服务写入 |

所有指标都可省略或为 `null`。一批 `items` 在第一次写入前整体校验：指数名称、日期、有限数字、`close` 非负、百分位 0–100、同一批不能出现重复的 (名称, 日期)。任一项不合法时整批拒绝，错误信息以 `items[i]` 指出位置。

写入示例：

```json
{"source": "妙想（东方财富）", "items": [
  {"index_name": "沪深300", "as_of": "2026-12-15", "close": 4012.34, "change_pct": -0.17,
   "pe_ttm": 12.6, "pb": 1.35, "pe_percentile_3y": 48.2},
  {"index_name": "中债1-3年国开债", "as_of": "2026-12-15", "close": 101.24, "change_pct": 0.03}
]}
```

`submit_index_quotes` 返回 `{"quotes": [...]}`，是写入后每个指数的最新一条，字段同上表。`get_index_quotes` 使用同样的 `quotes` 结构：省略 `index_name` 时每个指数一条最新行情，给出名称时返回该指数的完整历史。

#### 历史日线

表 `index_daily` 按 (指数名称, 交易日) 唯一，保存每天收盘点位，用于计算指数页的近 5 年回撤、区间位置和低点区域。它同样全局按指数名保存，与 `plan_fund_indexes` 无外键；`index_name` 必须与 `plan_fund_indexes.index_name` 一致。

| 字段 | 类型 | 说明 |
|---|---|---|
| index_name | string | 指数名称，去除首尾空格后非空，最多 60 字 |
| trade_date | date | 交易日 `YYYY-MM-DD` |
| close | number | 收盘点位，必填且非负 |
| source | string | 数据来源，由 `submit_index_history` 统一写入 |
| fetched_at | datetime | Mio 收到这条日线的时间，由服务写入 |

`submit_index_history` 在第一次写入前整体校验：指数名称、日期格式、`close` 必填且有限非负、同一批不能出现重复的 (名称, 交易日)。任一项不合法时整批拒绝，错误信息以 `items[i]` 指出位置。重复写入同一 (指数名称, 交易日) 会覆盖该行，所以回填和重跑采集都是幂等的。

写入示例：

```json
{"source": "妙想（东方财富）", "items": [
  {"index_name": "沪深300", "trade_date": "2026-12-14", "close": 4000.12},
  {"index_name": "沪深300", "trade_date": "2026-12-15", "close": 4012.34},
  {"index_name": "中证医疗", "trade_date": "2026-12-15", "close": 8123.4}
]}
```

`submit_index_history` 返回 `{"written": 3}`。`get_index_history` 返回 `{"rows": [...]}`，每行字段同上表，按 `trade_date` 升序；`index_name` 必填，`from`/`to` 可选，`limit` 省略时默认 500，超过 2000 按 2000 截断，行数超出时保留最新行。

桌面端「指数」页只读：它把长赢计划里正在使用的指数（`index_groups` 中非空的 `index_name`）与最新行情、各计划的 E 大目标份数和持有份数合在一起，默认按 3 年 PE 百分位从低到高排列，没有百分位的指数排在最后再按名称；没有行情的指数照样列出并显示「—」（`title` 为「暂无数据」），名称下方标「暂无行情」（`title` / `aria-label` 说明行情由 Agent 每日同步写入、数据源暂未覆盖的指数会一直为空、不影响目标份数和持有份数），页头 meta 在「数据来源 … · 截至 …」后追加「N 个暂无行情」。有行情但某个格子为空时保持「—」，`title` 区分「暂无数据（数据源未提供该字段）」与「暂无数据（历史日线还没同步）」。点击表头可切换排序，再点同一列表头切换升/降序：最新点位、日涨跌、PE(TTM)、PB、3 年 PE 百分位、近 5 年回撤、近 5 年区间位置、近 5 年低点（按 `from_low_pct`，越低越接近低点）、E 大计划目标（`target_units`）和我的持有（`total_units`，按数值）都可排序，指数名称也可按名称排序。某列没有数据的行无论升序降序都排在最后，同值按后端默认顺序（3 年 PE 百分位升序、再按指数名称）稳定排列；排序只在前端对 `rows` 完成，刷新数据后保持当前列和方向。每行还带 `index_code`（没有登记代码时省略），在指数名称旁显示；`target_units` 是各计划目标份数合计，`holdings[].target_units` 用于按计划拆分。行情还没写入时，页面显示空状态说明 Agent 每天同步后自动出现。

未设指数的品种（`index_groups` 中 `index_name` 为空，如主动基金、货币基金）不进上面的排序表，`IndexBoard` 另返回 `unindexed` 对象，方便和长赢份数页的合计对上；没有任何这类品种时不返回该字段，页面也不显示对账块：

| 字段 | 类型 | 说明 |
|---|---|---|
| item_count | integer | 未设指数的品种数，按各计划 `items` 中 `index_name` 为空的条目统计 |
| target_units / my_units / external_units / total_units | string | 合计份数，口径与 `index_groups` 相同（`total_units` = `my_units` + `external_units`） |
| market_value_cents | integer | 这些品种在各计划当前快照里的持仓金额合计 |
| plans | array | 按计划拆分，按计划名称、账号 ID 排序；每项为 `plan_account_id`、`plan_name`、`item_count` 及同名的汇总字段 |

桌面页面在表格下方显示对账块：`未设指数的品种（N 个）`、E大目标与我的持有合计、按计划拆分（`长赢-150 目标 61 份 / 持有 14 份` 这种），并给出「两页合计」（上表合计 + 未设指数合计），让「指数页合计 + 未设指数的品种 = 长赢份数页合计」直接可见。对账块不在排序表内，不参与排序；页面仍只读，没有编辑入口。

每个指数行还带 `history_stats`，基于该指数 `index_daily` 中的收盘点位计算，窗口从该指数最新交易日往前 5 个日历年（含最新交易日）：

| 字段 | 类型 | 说明 |
|---|---|---|
| history_from / history_to | date | 参与计算的窗口起止交易日 |
| points | integer | 窗口内的日线数量 |
| full_5y | boolean | 已存历史是否覆盖满 5 年窗口 |
| coverage_years | number | 窗口实际覆盖年数（按 365.25 天折算，两位小数） |
| current | number | 最新交易日收盘点位 |
| high_5y / low_5y | number | 窗口内最高/最低收盘点位 |
| drawdown_pct | number | `(current - high_5y) / high_5y × 100`，0 到负数；最高点为 0 时为 0 |
| range_position_pct | number | `(current - low_5y) / (high_5y - low_5y) × 100`，0–100；最高等于最低时约定为 50 |
| from_low_pct | number \| null | 距最低收盘的涨幅百分比；最低为 0 且当前更高时为 `null`，避免除零 |
| near_low | boolean | 当前点位距 `low_5y` 不超过 10%（后端常量）时为 `true`，表示低点区域 |

历史不足 5 年时用全部现有历史计算，`full_5y` 为 `false`。完全没有历史日线的指数不返回 `history_stats`，界面显示「—」，不影响点位、估值和持有份数。`history_stats` 的当前点位取最新日线收盘，与 `index_quotes` 的最新行情相互独立。

#### 指数代码

表 `index_codes` 按指数名称唯一保存桌面端显示代码，与其他指数表一样全局按名称保存、不设外键。迁移 0026 预置 17 个已知映射：沪深300=000300、中证500=000905、上证50=000016、中证A500=000510、中证主要消费=000932、中证红利=000922、中证红利低波动=H30269、中证红利低波动100=930955、中证医疗=399989、中证全指医药卫生=000991、中证养老产业=399812、中证海外中国互联网50=H30533、中证海外中国互联网=H11137、恒生指数=HSI、恒生科技=HSTECH、纳斯达克100=NDX、标普500=SPX。债券、原油、黄金等未登记代码的指数不显示代码（不显示占位符），结构上预留以后用 `set_index_code` 登记。

| 字段 | 类型 | 说明 |
|---|---|---|
| index_name | string | 指数名称，去除首尾空格后非空，最多 60 字 |
| code | string | 指数代码，去除首尾空格后 1–32 字，不含空白或控制字符 |

`set_index_code` 示例：设置 `{"index_name":"原油","code":"CL"}`，清除 `{"index_name":"原油","code":""}`。清除只删除映射，已保存的行情和历史日线不受影响。

### 家庭收支

收支是主人自己记的家庭现金流，和资产快照分开：快照回答「有多少钱」，收支回答「这个月赚了多少、花了多少、钱花在哪」。当前是轻量的月度汇总版，按「一条记录一笔」保存（表 `cash_flows`），`month` 是归属月，`occurred_on` 是实际发生日期；桌面端「导入账单」可从微信、支付宝或银行导出的 CSV 写入逐笔记录。

| 字段 | 类型 | 说明 |
|---|---|---|
| id | string | 系统生成，`cf_` 前缀 |
| month | string | 归属月 `YYYY-MM`，必填；表上同时校验月份为 01–12 |
| occurred_on | date \| null | 实际发生日期 `YYYY-MM-DD`，可空；填了必须属于 `month` |
| member | string | 家庭成员显示名，必须与 `family_members.name` 一致（不区分大小写，保存登记表里的写法） |
| direction | string | `income`、`expense` 或 `transfer` |
| category | string | 类别自由文本，去空格后非空，最多 40 字；界面给常用建议 |
| amount_cents | integer | 金额，正整数分，上限 1,000,000,000,000 分（100 亿元） |
| note | string | 备注，可空，最多 200 字 |
| source | string | 数据来源，由服务写入；手工记录为 `manual`，账单导入为 `微信账单`、`支付宝账单` 或 `银行账单` |
| external_id | string \| null | CSV 账单导入的外部单号（`来源:单号`，例如 `wechat:4200...`），用于重复导入去重；手工记录和 MCP 写入为空 |
| created_at / updated_at | datetime | 服务写入 |

**内部转账的口径。** `direction: "transfer"` 表示家庭内部资金往来（例如给秋宝的账户转 5,000）。它照常保存、照常列在明细里，但**任何汇总都不把它算进收入、支出或结余**，只在 `transfer_cents` 里单独合计。把它记成支出会让家庭支出虚高，记成收入会虚增收入，两种都会让储蓄率失真。MVP 只记转出方 `member`，类别建议填「内部转账」；转入方放在 `note` 里。以后需要时可以加 `counterpart_member`，不用改现有行。

整批写入前先整体校验：`source` 非空、`items` 非空且不超过 500 条、月份格式、`occurred_on` 合法且属于该月、`direction` 枚举、`category` 去空格后非空、`amount_cents` 为正且不超上限、`member` 存在于 `family_members`。任一项不合法时整批拒绝，错误信息以 `items[i]` 指出位置，一条都不会写入。`update_cash_flow` 用同一套校验，`id` 不存在时返回明确错误。

桌面端「导入账单」在浏览器解析 CSV 后按 500 条分批走同一套校验写入，并跳过已有记录：有外部单号的行按 (单号, 方向, 金额) 判重，没有单号的银行行按 (日期, 金额, 方向, 成员, 类别, 备注) 判重。`submit_cash_flows` 不做去重，手工录入和 Agent 写入仍可提交完全相同的两笔。

### MCP 与 CLI 导入账单（2026-12-25）

`import_cash_flow_csv(path, member, source?, dry_run?)` 让自动化（例如 Orca 每月定时把导出的账单 CSV 交给 Mio）直接导入收支。服务端解析与去重规则和桌面「导入账单」一致，使用同一批微信 / 支付宝 / 银行、GBK、引号与错误样例对照 Go 与 `cash_flow_import.mjs` 的输出完全相同。

- `path`：本机 CSV 文件的绝对路径，必填；相对路径、文件不存在、读取失败或空文件都会给出明确的中文错误。
- `member`：家庭成员显示名，必填；必须已在「账户管理」登记（不区分大小写，写入和返回使用登记表里的写法）。
- `source`：可选 `wechat`、`alipay` 或 `bank`；省略（或 `auto`）时按表头自动识别微信、支付宝或银行，识别不了或指定来源缺少必需列时明确报错。
- `dry_run`：默认 `false`；`true` 只解析、校验和去重预览，不写数据库。

解析规则：先严格按 UTF-8 解码，失败回退 GB18030（兼容 GBK，和浏览器 `TextDecoder("gbk")` 一致）；CSV 支持 BOM、`\r\n`、引号字段、转义双引号和字段内换行，跳过空行，遇到「共 N 笔」「收入合计：」等汇总行即停止读取。金额由服务端从元换算为整数分（去掉 `¥`、`￥` 和千分位，支持全角负号/正号）；日期归一化为 `YYYY-MM-DD`；方向按 `收/支`、借贷标志、金额正负或收入/支出金额分列换算为 `income` / `expense`；类别超过 40 字归为「其他」；备注为交易对方加商品/摘要说明，最多 200 字；外部单号写成 `来源:单号`，最多 160 字。`不计收支`、`中性交易` 行跳过并计入 `skipped_excluded`；支付宝账单里 `收/支` 为 `支出` 或 `收入`、`交易状态` 为 `交易关闭` 或 `已关闭` 的订单（例如未支付超时关闭的火车票、打车订单）同样跳过并计入 `skipped_excluded`，其他状态（`交易成功`、`支付成功`、`退款成功` 等）照常导入，微信和银行账单不看这一列；无法解析的行计入 `skipped_invalid`，并在 `invalid_examples` 给出前 5 条的行号与原因。

写入与去重：非 `dry_run` 时每 500 条一批调用与桌面相同的 `ImportCashFlows`，有外部单号的行按 (external_id, direction, amount_cents) 判重，没有单号的银行行按 (occurred_on, amount_cents, direction, member, category, note) 判重，同时比对库里已有记录和同一批内的重复行；同一文件重复调用不会重复入库。只写 `cash_flows`（`source` 为 `微信账单`、`支付宝账单` 或 `银行账单`），不动其他表。`--read-only` 服务不暴露本工具。

返回字段：

| 字段 | 说明 |
|---|---|
| source / source_label | 识别或指定的来源（`wechat` / `alipay` / `bank`）及中文标签（`微信账单` 等） |
| path / member / dry_run | 实际读取的文件绝对路径、登记表里的成员名、是否试运行 |
| header_line | 表头所在行号（从 1 起） |
| rows_total | 表头之后的数据行数（不含空行，遇到汇总行停止） |
| imported | 实际写入条数；`dry_run` 时为 0 |
| would_import | 仅 `dry_run` 返回：按当前库去重后将会写入的条数 |
| skipped_duplicate | 因重复而跳过的条数（含同批重复） |
| skipped_excluded | 不计收支 / 中性交易跳过的条数，以及支付宝 `交易状态` 为 `交易关闭` / `已关闭` 的支出或收入订单 |
| skipped_invalid | 无法解析的行数 |
| invalid_examples | 前 5 条无法解析的行 `{line, reason}` |
| months | 可解析行涉及的月份 `YYYY-MM`，去重升序 |
| sample | 前 5 条实际写入或将会写入的样例（`occurred_on`、`direction`、`category`、`amount_cents`、`note`、`external_id`） |

调用示例（试运行）：

```json
{"path": "/tmp/bills/wechat-2026-01.csv", "member": "我", "dry_run": true}
```

返回示例：

```json
{
  "source": "wechat", "source_label": "微信账单",
  "path": "/tmp/bills/wechat-2026-01.csv", "member": "我", "dry_run": true,
  "header_line": 13, "rows_total": 5, "imported": 0, "would_import": 2,
  "skipped_duplicate": 0, "skipped_excluded": 1, "skipped_invalid": 2,
  "invalid_examples": [
    {"line": 17, "reason": "金额无法解析：12.345"},
    {"line": 18, "reason": "日期无法解析：2026-02-30 12:00:00"}
  ],
  "months": ["2026-01"],
  "sample": [
    {"occurred_on": "2026-01-05", "direction": "expense", "category": "商户消费", "amount_cents": 1250,
     "note": "虚构超市 虚构商品,大包装", "external_id": "wechat:4200000000000000001"}
  ]
}
```

CLI 等价用法：`mio --db <数据库> --import-bill <csv 路径> --member <成员> [--source wechat|alipay|bank] [--dry-run]`，把同一份 JSON 摘要打印到标准输出后退出；`--import-bill` 需要 `--member`，与 `--read-only` 互斥。

写入示例：

```json
{"source": "手动", "items": [
  {"month": "2026-10", "occurred_on": "2026-10-10", "member": "我", "direction": "income",
   "category": "工资", "amount_cents": 2800000, "note": "10 月工资"},
  {"month": "2026-10", "member": "我", "direction": "expense", "category": "生活", "amount_cents": 710000},
  {"month": "2026-10", "member": "我", "direction": "transfer", "category": "内部转账",
   "amount_cents": 500000, "note": "给秋宝的账户"}
]}
```

返回 `{"created": [...], "count": 3}`，`created` 是写入后的完整记录（含 `id`）。汇总示例：

```json
{"from_month": "2026-10", "to_month": "2026-10", "group_by": "category"}
```

返回的每个组都带 `key`（类别名）、`income_cents`、`expense_cents`、`net_cents`、`transfer_cents` 和 `entries`；`grand` 是整段区间的同一组合计。要回答「某月家庭收入多少、支出多少、结余多少、钱花在哪」，一次 `get_cash_flow_summary` 按 `category` 分组即可：`grand.income_cents` 是收入，`grand.expense_cents` 是支出，`grand.net_cents` 是结余，按 `expense_cents` 从大到小的组就是钱花在哪。储蓄率 = `net_cents / income_cents`，收入为 0 时没有意义，由调用方自行判断。桌面「收支」页用同一套口径，并额外提供成员筛选、月份区间切换和储蓄率显示。

## V1 不做

交易流水、行情抓取、汇率换算、预算记账、云同步。

## 贷款/还款计划（2026-11-19）

负债账户可以带一份还款条款（表 `loans`，一个账户一条）：

| 字段 | 说明 |
|---|---|
| anchor_date | 起算日；起算日之后的扣款日按 payment_day 逐月推算 |
| anchor_principal_cents | 起算日剩余本金（整数分，正数） |
| annual_rate | 年利率字符串，如 `"3.10"` 表示 3.10%，范围 0–30 |
| method | `equal_installment`（等额本息）/ `equal_principal`（等额本金）/ `interest_only`（先息后本） |
| day_count | 先息后本的计息基准，允许 `act_360` 或 `act_365`。省略、空字符串及旧库升级时均取 `act_360` |
| payment_day | 每月扣款日，1–31。短月取该月最后一天，次月恢复约定日期 |
| remaining_periods | 起算日之后还剩多少期 |

- 等额本息、等额本金的月利率 = 年利率 / 12 / 100，利息与月供都四舍五入到分；等额本息最后一期结清剩余本金，等额本金尾差放最后一期。
- 先息后本当期利息 = 剩余本金 × 年利率（如 0.031）× 实际天数 ÷ 计息基准天数。首期从锚点日起算，之后从上次实际扣款日起算，不含起日、含扣款日。末期同时结清本金，到期日当天余额为零。以 20 万元、年利率 3.10%、每月 22 日扣息为例，ACT/360 下 30 天为 516.67 元、31 天为 533.89 元、28 天为 482.22 元。
- 改利率或提前还款：用当时的剩余本金重新 `set_loan_terms`，覆盖旧条款。
- `mio --loan-sync` 跑一次并按 JSON 输出摘要；桌面、stdio 和可写 HTTP 的启动行为见上表。它把上次已确认快照之后、到今天的每个已过扣款日写成一条 confirmed 快照（`as_of=扣款日`，`cash_cents=-剩余本金`，`source=loan_schedule`），同一 `as_of` 已有快照则跳过，可重复执行；这类快照不经过 20% 异常规则。
- `set_loan_terms` 写入的起算快照同样走 `loan_schedule`；`submit_snapshot` 不接受这个 source。

### 从头算（完整历史）

一个贷款账户同一时间只有一种模式：保存锚点条款会删除完整历史，反之亦然；已写入的快照都保留。

- 等额本息和等额本金按月利率计算常规期利息，四舍五入到分。
- 等额本息在首期和每个利率生效后的第一期，用当时剩余本金、剩余期数、新月利率重算月供；等额本金同样在这些点重算每期本金。
- 对等额本息和等额本金，利率生效日落在两期之间时，当期按 30 天拆分：新利率天数 = 还款日 − 生效日的实际天数，旧利率天数 = 30 − 新利率天数（新超过 30 取 30、旧取 0）；月供从当期起按新利率重算，当期本金 = 新月供 − 拆分利息。生效日正好是还款日时本期仍全用旧利率，下一期起用新利率。同一期多次调整按时间分段，各段天数合计 30 天。
- 每条利率调整可带 `principal_rule`（只影响等额本息的调整当期）：`new_schedule`（默认，本金 = 新月供 − 新月利率整月利息）、`fixed_payment`（实扣 = 新月供）、`old_schedule`（本金 = 旧月供 − 旧月利率整月利息）。下期起都使用新月供；等额本金和先息后本忽略该字段。旧数据迁移后统一为 `new_schedule`。
- 先息后本与锚点模式共用 `day_count`。首期从放款日起算，省略时取首个扣款日的上月同日，短月取月末。每期遇到调息日就按实际天数分段，各段利息相加后一次舍入到分。扣款日当天调息从下一期起生效。先息后本的完整计划暂不支持提前还款，预览和保存均返回中文错误。
- 等额本息和等额本金的提前还款支持 `shorten_periods`（月供不变、缩短期限）和 `reduce_payment`（期限不变、重算月供）；日期在两期之间时在下一期生效，与还款日同日时在当期月供后扣减。
- 可选 `disbursement_date`（放款日）必须早于首期还款日。对等额本息和等额本金，填了它时第 1 期利息按「实际天数/360」计算（本金 × 年利率 × 天数 / 360，四舍五入到分）；等额本息第 1 期本金仍按整月规则拆分，所以只有第 1 期还款额变化，之后各期与余额不变。不填则与整月口径一致。

### 账户余额与手工覆盖

首页、账户管理和 MCP 的持仓、净资产、历史查询在读取时计算贷款余额，独立于启动补写。锚点模式从起算日开始，完整计划从放款日开始。省略放款日时，从首次建计划日和首期还款日中较早的一天开始展示。余额在扣款日或提前还款日当天更新。显式查询日期可以查看该日的计划值。

已确认的手动快照在其日期覆盖计划余额，持续到下一次扣款、提前还款或新的锚点。同日手动快照优先，待确认快照不参与计算。改计划后，当前计划覆盖范围内已有的自动快照仍保留在库中，余额按新计划计算。要改变后续期次，用银行剩余本金重设锚点。贷款详情显示合同计划；对账建议仍需显式保存。

### 贷款对账

`reconcile_loan_history` 不写库。Agent 可以从银行 App 截图读出利率调整前后的几期数字，传入 `samples`：

```json
{"account_id": "acc_...", "samples": [
  {"date": "2026-01-20", "payment_cents": 400000, "principal_cents": 100000, "interest_cents": 300000}
]}
```

对落在利率调整当期的样本，会在原生效日 ±10 天（限制在该期 `prev < d <= cur`）和三种 `principal_rule` 中搜索，优先不改日期、其次用默认算法；多个样本按时间顺序处理，前一处修正会影响后面的余额。返回的建议通过 `set_loan_history` 由用户确认后写入。
- `--loan-sync` 与可写入口的启动同步会按计划从首期补写已过扣款日的负债快照。
- `mio --recurring-sync` 跑一次周期计划到期检查，按 JSON 输出与 `run_due_recurring_plans` 相同的摘要后退出；与 `--read-only` 互斥。桌面端启动时执行一次、之后每 30 分钟执行一次；`mio` 的 stdio / `--http` 正常启动不自动执行。

## 已定（2026-11-18）

- **负债也走快照**：type=liability 的账户每次只记当时还欠多少（cash_cents 填负数），和资产用同一套流程。有计划的贷款还可直接计算剩余本金。
- **MCP 传输**：同一个程序两种都支持。默认本地 stdio（不开端口、开箱即用）；`--http` 已实现，用 Streamable HTTP 提供本机 HTTP MCP，带 token 和 CIDR 来源限制，供其他机器上的 Agent 使用。`launchd` 开机自启留作后续步骤。
