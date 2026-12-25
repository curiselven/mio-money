# 备份、恢复与导出

> 状态：已实现，本文描述当前行为。2026-12-25。

## 定位

Mio 的数据都在一个 SQLite 文件里。设置页的「数据与备份」提供两条离开数据的路径：写一份可直接恢复的数据库备份，或导出一份带版本号的 JSON。应用内可以直接从备份恢复：设置页登记恢复后退出 Mio，重新打开时在打开数据库之前完成替换。命令行 `mio restore` 仍然保留。

## 立即备份

设置 →「数据与备份」→「立即备份」打开保存对话框，默认文件名为 `mio-backup-YYYYMMDD-HHMMSS.db`，筛选 `*.db`。

备份用 SQLite `VACUUM INTO` 生成一致的单文件副本：

1. 在目标目录生成唯一的临时文件名；
2. 通过独立的短连接执行 `VACUUM INTO`，桌面和 HTTP MCP 可以继续运行，不会停止；
3. 以只读方式打开副本并运行 `PRAGMA integrity_check`，必须返回 `ok`；
4. 把副本权限设为 0600，再原子重命名为你选择的目标路径。

任何一步失败都会删除临时文件，不留下不完整的备份。`VACUUM INTO` 只读取当前数据库、只写目标文件；数据库正忙时最多等待 5 秒，然后返回错误，不会降级成原始文件复制。

成功后在状态栏显示完整路径和文件大小。

## 备份目录与清理

备份目录默认在数据库同目录的 `backups/` 下（macOS 为 `~/Library/Application Support/MioMoney/backups`）。目录里只有匹配 `mio-*.db` 和 `mio-backup-*.db` 的普通文件会被当作备份：`.before-restore-*` 安全备份、`-wal` / `-shm` 兄弟文件、隐藏临时文件、目录和符号链接都会跳过；目录不存在时列表为空。列表按修改时间从新到旧排列。

- 自动清理：Mio 每次启动时，在处理完待恢复标记之后清理备份目录，只保留最新 10 份（常量 `KeepBackups = 10`），并在日志里记录删除数量和释放字节数。先处理恢复是为了不把待恢复源提前删掉；如果本次启动的待恢复失败（包括被运行中的 Mio 拦住），本次启动会跳过自动清理并保留恢复源，成功或没有待恢复记录时照常清理。
- 手动清理：设置 →「数据与备份」→「备份文件」显示备份目录、份数、总大小和每份的修改时间与大小；「清理旧备份（保留最近 10 份）」会先确认将删除多少份、释放多少空间，不足 10 份时按钮禁用。
- 删除单个备份会同时删除同名 `-wal` / `-shm` 兄弟文件，只允许删除备份目录里的备份文件；目录外路径、当前数据库、其他文件和目录都会被拒绝。

## 应用内恢复（重启到恢复）

桌面端不会在数据库仍被打开时热替换数据库。恢复分两步：先在设置页登记，退出后在下次启动时执行。

1. 设置 →「数据与备份」→「备份文件」中点某份备份的「恢复」，或用「选择备份文件…」选择外部备份后点「恢复此文件」。先调用 `InspectBackup` 校验文件。
2. 确认框会说明：用该备份替换当前数据库；恢复前自动把当前数据库另存为 `mio.db.before-restore-<时间>`；确认后 Mio 退出，重新打开即完成恢复；备份版本较旧时会在重新打开后迁移。取消不改任何东西。
3. 确认后 `RequestRestore` 再次校验，并在数据库同目录原子写入 `0600` 的 `<数据库路径>.pending-restore.json`（包含恢复源绝对路径和登记时间）。此时当前数据库不变。界面提示「已安排恢复，正在退出…重新打开 Mio 生效」，随后 `QuitForRestore` 在约 300ms 后调用 Wails `Quit()` 退出，留出时间渲染提示。
4. 下次启动时，应用在 `store.Open` 之前检查待恢复标记：读取恢复源，调用与 CLI 共用的 `backup.Restore`（传入进程探测；当前进程会被排除，仍能拦住其他 Mio 进程）。成功后当前库就是恢复后的数据库；失败时当前库保持不变。无论成功失败都删除标记，并把结果写入 `<数据库路径>.restore-result.json`（`ok`、`source`、`safety_backup`、`will_migrate`、`error`、`at`），因此失败不会导致应用起不来或反复重试。
5. 设置页加载时调用 `TakeRestoreResult` 读取一次上次恢复结果并删除 result 文件：成功显示「已从 … 恢复，安全备份：…」，失败显示「恢复失败，数据库未改动：…」。

启动顺序固定为：处理待恢复并写结果、删除标记 → 自动清理旧备份（待恢复失败时跳过）→ `store.Open`。

## 命令行恢复

命令行恢复行为不变，适合在终端或脚本里使用：

```sh
./bin/mio restore --from <backup.db> [--db <path>]
```

`--db` 省略时使用默认数据库路径。步骤：

1. 尽力检测名为 `Mio`、`mio` 或 `mio-desktop` 的进程（排除当前进程）。检测到就拒绝恢复；平台不支持进程列表时，依赖「先退出 Mio」的约定。
2. 拒绝 `--from` 与当前数据库是同一个文件。
3. 把所选文件复制到数据库目录内的唯一临时文件（0600），再按下面的规则校验副本。
4. 为当前数据库创建安全备份，见下一节。
5. 只有安全备份成功后，才移除旧的 `-wal`、`-shm`、`-journal`，并把校验过的副本原子重命名到数据库路径。

第 4 步之前任何失败都不会改动当前数据库。恢复完成后打印恢复源、安全备份路径，以及下次打开是否会执行迁移。

### 校验规则

恢复副本必须同时满足：

| 检查 | 要求 |
|---|---|
| 可打开 | 只读打开成功 |
| 完整性 | `PRAGMA integrity_check` 返回 `ok` |
| 是 Mio 数据库 | 同时存在 `schema_version` 和 `accounts` 表，且版本大于 0 |
| 版本不超前 | `schema_version` 不高于当前二进制内嵌的最新迁移版本 |

恢复文件来自更新版本的 Mio 时会被拒绝，避免旧程序打开新结构。

## 安全备份

恢复前在数据库同目录写入 `<数据库名>.before-restore-<时间>`（同名时追加序号，不覆盖已有文件）：

- 优先用 `VACUUM INTO` 生成单文件安全备份；
- 当前数据库无法 vacuum 时，回退为原始复制数据库以及存在的 `-wal`、`-shm`，文件名保持 `<数据库名>.before-restore-<时间>-wal` 等后缀；
- 回退复制中途失败会删除已写入的部分，然后中止恢复。

安全备份权限同样是 0600。确认新数据无误后可以手动删除。

## 文件权限

备份、安全备份、恢复临时文件和导出的 JSON 都以 0600 写入；数据库目录不存在时恢复会创建为 0700。备份和导出文件包含财务数据，不要分享或上传。

## 导出数据

设置 →「数据与备份」→「导出数据」打开保存对话框，默认文件名 `mio-export-<日期时间>.json`，筛选 `*.json`。

导出是单个 JSON 文档，临时文件加原子重命名写入，权限 0600：

```json
{
  "format": "mio-money-export",
  "format_version": 14,
  "exported_at": "RFC3339",
  "schema_version": 31,
  "accounts": [],
  "family_members": [],
  "purposes": [],
  "snapshots": [],
  "transfers": [],
  "recurring_plans": [],
  "recurring_plan_runs": [],
  "loans": [],
  "loan_histories": [],
  "plan_accounts": [],
  "plan_targets": [],
  "plan_units": [],
  "plan_holding_links": [],
  "plan_fund_categories": [],
  "plan_fund_indexes": [],
  "index_quotes": [],
  "index_codes": [],
  "cash_flows": []
}
```

- 包含全部账户（含已归档）和全部快照（含 pending / confirmed / rejected / undone）及其持仓明细。
- `cash_flows` 保存家庭收支记录（id、归属月、可空的实际日期、成员显示名、方向、类别、金额分、备注、来源、可选的导入单号 `external_id` 和时间戳）。`direction` 为 `income`、`expense` 或 `transfer`；`transfer` 是家庭内部转账，导出时照常保留，但任何汇总都不计入收入、支出和结余。
- `family_members` 按成员顺序保存家庭成员登记（id、显示名、顺序与时间戳）；账户的 `owner` 仍保存成员显示名。
- 包含长赢计划账户标记、每个品种的目标份数、且慢手填份数和外部持仓关联；份数是十进制字符串。计划账户的 `base_units` 可以为 `null`，表示不设总份数上限。`plan_holding_links` 按 (外部账户, 基金代码, 计划账户, 品种代码) 唯一，同一笔外部持仓可以有多条拆份关联。`plan_fund_categories` 按基金代码保存全局类别（1 现金、2 A 股、3 境内债券、4 海外新兴市场股票、5 海外债券、6 海外成熟市场股票、7 原油、8 黄金），同一个代码在所有计划账户和外部持仓里共用；没有记录的代码显示为未分类。`plan_fund_indexes` 按基金代码保存全局跟踪指数，同一个代码在所有计划账户里共用；没有记录的代码表示无指数（主动基金、货币基金、主动债券等）。`index_quotes` 按 (指数名称, 数据日期) 保存 Agent 采集的指数行情：点位、日涨跌、PE(TTM)、PB、3 年 PE 百分位和数据来源，指标可以为 `null`（债券、原油、黄金等没有估值），历史每天一行。
- `index_codes` 按指数名称保存桌面端显示代码（`index_name`、`code`），没有记录的指数不显示代码。快照的 `transfer_cents`（显式转入/转出，有符号整数分，默认 0）让导出格式升到 12，`schema_version` 为 29。
- `transfers` 保存内部转账记录（id、`as_of`、转出/转入账户 id 与名称、正整数分 `amount_cents`、`note`、由两份快照推导的 `status`、`from_snapshot_id`/`to_snapshot_id`、`created_at` 和可选的 `undone_at`）。迁移 0030 新增 `transfers` 表，导出格式升到 13、`schema_version` 为 30；两份生成的快照仍在 `snapshots` 里，带各自的 `transfer_cents`（转出负数、转入正数）和 `source_note`，`status` 不单独保存，确认、拒绝或撤销某一侧后与快照状态保持一致。旧备份没有 `transfers` 数组，按空列表处理。
- `recurring_plans` 保存周期计划规则（id、`name`、`kind` 为 `transfer` 或 `deposit`、可选的 `from_account_id`/`from_account_name`、`to_account_id`/`to_account_name`、正整数分 `amount_cents`、`day_of_month`、`start_month`、`active`、`note`、`created_at`/`updated_at`，以及读取时关联的 `last_run_status`/`last_run_month`/`last_run_as_of`）。`recurring_plan_runs` 保存每月执行记录（id、`plan_id`、生成时复制的 `plan_name`/`kind`/`amount_cents`、`month`、`as_of`、推导的 `status`、跳过/失败 `reason`、可选的 `transfer_id` 或 `snapshot_id`、`created_at`）。迁移 0031 新增这两张表，导出格式升到 14、`schema_version` 为 31；计划删除后执行记录仍保留，生成的快照和转账仍在 `snapshots`/`transfers` 里。旧备份没有这两个数组，按空列表处理；在迁移 0031 之前的库上导出也会给出空数组。
- `snapshots` 里的每份快照都带 `transfer_cents`：正数是转入、负数是转出、0 表示没有记录。旧备份里的快照没有该字段，恢复后按 0 处理，行为不变。
- 金额是整数分，份额是十进制字符串，日期是 ISO 格式。
- `index_daily` 历史日线暂不包含在 JSON 导出中；数据库备份文件会完整保留该表。
- 所有表在同一个只读事务里读取，文档内部是一致的。
- 不包含内容模块、`content_changes`、`module_settings`、偏好、`purpose_changes`、MCP 凭据和 `audit_log`。

导出是单程离开数据的格式，没有导入命令。

## 限制

- 桌面端不会热恢复正在使用的数据库；应用内恢复总是先登记、退出，再在下次启动时执行。
- 启动时如果检测到其他 Mio 进程（例如桌面端和同时运行的 CLI 之外的同名进程），恢复会被拒绝并记录失败结果，当前数据库保持不变。
- 备份不包含 `mcp-http-token`、`window-state.json`、基金E账户映射文件或文库内容。备份的数据库文件包含 `grants` 表（只有 token 哈希和连接元数据），不含任何 token 明文。
