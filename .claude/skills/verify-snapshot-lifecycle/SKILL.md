---
name: verify-snapshot-lifecycle
description: 用 TLA+ 模型检查快照的确认/拒绝/撤销顺序：每个 pending 快照最多离开 pending 一次、最多确认一次、撤销只移除当前已确认快照。改 internal/domain/service.go 或 internal/store/snapshots.go 的确认/撤销路径前先跑。
---

# 快照确认生命周期验证

## 何时用

改动以下任一函数，或改动 MCP / 桌面端并发调用确认、拒绝、撤销的路径时：

- `internal/domain/service.go`：`Confirm`、`ApproveAnomalous`、`confirm`、`Reject`、`Undo`、`UndoSnapshot`
- `internal/store/snapshots.go`：`GetSnapshot`、`TransitionSnapshot`、`UndoSnapshotIfCurrent`、`LastConfirmed`、`LastConfirmedBefore`

## 验证的承诺

1. **一个 pending 快照最多离开 pending 一次。** 它不会既被拒绝又被确认，confirm/reject 也不会应用两次。
2. **一个快照最多被确认一次。**
3. **每次成功撤销移除的都是账户当前的已确认快照。**

危害：本应被拒绝的观测变成已确认，净值历史重复计入，撤销错的快照，审计日志出现重复条目。

## 运行

```sh
.claude/skills/verify-snapshot-lifecycle/run.sh
```

- 返回 0：当前模型下三条承诺都成立。
- 返回 12（TLC 的 invariant violation）：找到反例。看 `Error: Invariant ... is violated` 和随后的 `State 1..N` 轨迹。
- 首次运行会下载并校验 Temurin JRE 21.0.13.1+2 与 tla2tools 1.7.4 到 `~/.cache/mio-money-verify`。有本地 JDK 时设 `JAVA_HOME` 复用；用 `MIO_VERIFY_CACHE` 改缓存目录。
- 检查本身还能失败吗：把 `snapshot_lifecycle-current.cfg` 的 `AtomicCAS` 改成 `FALSE` 跑一次，TLC 必须报 `NoDoubleTransition` 或 `UndoOnlyCurrent`。改回 `TRUE`。

## 当前结果（同步提交 7e1af26）

当前代码满足三条承诺，`run.sh` 返回 0。确认和拒绝用 `TransitionSnapshot`（`UPDATE ... WHERE status = 'pending'`）。撤销用 `UndoSnapshotIfCurrent`（同一条语句选中并更新账户当前的已确认快照）。

修复前的 `791981a` 上，模型返回 12：`NoDoubleTransition` 和 `UndoOnlyCurrent` 各有一个反例。反例保留在本文件的 git 历史里。

修复前的根因：`Confirm` / `Reject` 先 `GetSnapshot` 判断 `Status != pending`，再调用无条件的 `UpdateSnapshotStatus`；`Undo` / `UndoSnapshot` 先 `LastConfirmed` 选中快照，再无条件写 `undone`。`db.SetMaxOpenConns(1)` 只串行化单条语句，不串行化"读-判断-写"。

并发复现固定在 `internal/domain/snapshot_race_test.go`，随时可以重跑。

## 读反例

用 `/pstack:statechart` 把 TLC 轨迹读成状态图和最短路径；不要复制它的命令，按它的说明操作。轨迹里的 `ResolveRead` / `ResolveWrite` / `UndoRead` / `UndoWrite` 与 `.tla` 注释中的 `service.go` / `snapshots.go` 行号一一对应。

## 覆盖记录

- 覆盖：`internal/domain/service.go` 的 `Confirm`、`ApproveAnomalous`、`confirm`、`Reject`、`Undo`、`UndoSnapshot`；`internal/store/snapshots.go` 的 `GetSnapshot`、`TransitionSnapshot`、`UndoSnapshotIfCurrent`、`LastConfirmed`、`LastConfirmedBefore`。
- 同步提交：`7e1af26`。只有确认模型仍描述这些函数后，才把它往前移。
- 模型边界：2 个快照（1 个已确认 + 1 个待确认）、2 个客户端、按语句边界交错；客户端完成后可重新发起调用。2 个参与者足以暴露上述竞态；模型不证明更大配置，但同样的两参与者交错可嵌入任何更大的执行。
- 不覆盖：`Submit`（单事务插入新行）、异常阈值与放行、`writableAccount` / 归档检查、用途变更、贷款计划、SQLite 锁 / WAL / 崩溃恢复、跨进程文件锁、同一 `as_of` 的重复提交。异常和归档检查只减少执行，不会掩盖违规。

## 维护

1. 改完覆盖范围内的代码，先跑 `run.sh`。
2. 反例出现时，对照 `.tla` 注释里的行号看代码：代码仍是无条件写 → 是真 bug；代码已改成原子守卫 → 模型过期，更新 `ResolveWrite` / `UndoWrite` 的 `applies`，再把同步提交往前移。
3. 把 `snapshot_lifecycle-current.cfg` 的 `AtomicCAS` 改成 `FALSE` 跑一次，TLC 必须报违规；再改回 `TRUE`。这不通过说明模型本身有错。
4. 当前模型通过时，先确认竞态是真修好了，还是模型已不描述代码；确认后再移同步提交。
5. 大改后需要把验证重新对齐，用 `/pstack:maintain-formal-verification-skill`。
