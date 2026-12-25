<p align="center">
  <a href="README.md">中文</a> · <a href="README.en.md">English</a>
</p>

<p align="center">
  <img src="docs/images/logo.svg" width="420" alt="Mio Money">
</p>

<h1 align="center">Mio Money</h1>

<p align="center">
  <strong>Money in One</strong>: bring scattered household assets into one place, and let your own AI agent read, write, and analyze them over MCP.
</p>

<p align="center">
  <a href="https://go.dev/"><img alt="Go 1.26" src="https://img.shields.io/badge/Go-1.26-00ADD8?style=flat-square&logo=go&logoColor=white"></a>
  <a href="LICENSE"><img alt="License MIT" src="https://img.shields.io/badge/License-MIT-3DA639?style=flat-square&logo=opensourceinitiative&logoColor=white"></a>
  <a href="docs/mcp-v1.md"><img alt="MCP stdio and HTTP" src="https://img.shields.io/badge/MCP-stdio%20%7C%20HTTP-C8754B?style=flat-square"></a>
  <a href="https://wails.io/"><img alt="Wails v3" src="https://img.shields.io/badge/Wails-v3-C8754B?style=flat-square"></a>
  <img alt="Platform macOS" src="https://img.shields.io/badge/platform-macOS-3D3329?style=flat-square&logo=apple&logoColor=white">
</p>

<p align="center">
  <a href="#highlights">Highlights</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="#mcp">MCP</a> ·
  <a href="#design">Design</a> ·
  <a href="#roadmap">Roadmap</a> ·
  <a href="#license">License</a>
</p>

## Screenshots

<p align="center">
  <img src="docs/images/overview.png" width="900" alt="Mio Money overview: net worth, allocation, history chart and accounts">
</p>

<p align="center"><sub>Overview · net worth, asset allocation, history and accounts</sub></p>

<p align="center">
  <img src="docs/images/loan.png" width="900" alt="Mio Money loan plan: live preview, rate changes, reconciliation and period detail">
</p>

<p align="center"><sub>Loan plan · live preview, rate changes, bank reconciliation and period detail</sub></p>

## Highlights

- **Local-first**: everything lives in one SQLite file. Money is always integer cents; quantities are decimal strings, so floating-point error never enters the ledger.
- **Agent-native**: MCP over stdio or Streamable HTTP. HTTP requires a bearer token and a source CIDR allowlist, listens on loopback by default, and expires idle sessions after 30 minutes.
- **Snapshot confirmation.** Submissions take effect immediately by default. Enable large-change confirmation in Settings for the existing two-step MCP flow and desktop review of flagged changes.
- **Loan replay**: model a loan from an anchor date or replay it from period 1. Interest-only loans accrue interest over actual calendar days using ACT/360 (default) or ACT/365. Interest is split at rate changes and principal is due at maturity. Amortizing loans support prepayments and 30-day split interest, with three principal rules for equal-installment rate changes. For amortizing loans, enter prepayments in the desktop full-history form to see interest saved and the change in the number of payments. `--loan-sync` writes liability snapshots for elapsed payment dates.
- **Bank reconciliation**: copy a few monthly payment, principal and interest figures from the bank app; `reconcile_loan_history` infers the rate-change date and principal rule. Reconciliation is read-only; write only after you confirm.
- **Fund E-account import**: read xlsx or encrypted zip files in the desktop app, map trade accounts to accounts/portfolios, review diffs, and write through the existing snapshot confirmation flow. Targets can be imported one by one; confirmed imports can be undone by snapshot. See [`docs/efund-import.md`](docs/efund-import.md).
- **长赢 units**: mark an existing 且慢 holding account (such as 长赢-150 or 长赢-S) as a 长赢 plan, then record how many 份 you hold beside each fund directly on the holding rows. Link 雪球 and 支付宝 holdings by fund code, each with its own 份; one external holding can be split across several plan funds, and compare target, 且慢, external, total, gap, current holding quantity and market value, plus completion when a base is set. Group by category or switch to the index view to roll funds tracking the same index into one row; both categories and tracked indexes are global by fund code and editable inline. Accounts without a total limit, such as 长赢-S, can leave the base blank. 份 are principal units stored outside snapshots, so the nightly sync never overwrites them; the owner confirms external units and cost or market value is only a suggestion. MCP exposes `get_plan_progress` plus tools to write targets, manual units, links, categories and tracked indexes.
- **Index board**: a 指数 page lists every index tracked by the 长赢 funds with its latest point, daily change, 5-year drawdown, 5-year range position (with a meter), 5-year low and 低点区域 tag, PE(TTM), PB, 3-year PE percentile (with a meter), E-大 plan target 份 (broken down per plan) and your 份 per plan, with seeded index codes beside the names. It defaults to percentile ascending; click any header to sort and click again to toggle ascending/descending, with missing values always last. Indices without valuation, such as bond, 原油 or 黄金, show a muted 「—」, and histories shorter than five years carry a coverage tag. A row with no quote is tagged 暂无行情 under its name and counted after the data date in the page meta; a missing cell on a quoted row says in its title whether the data source did not provide the field or the daily history has not synced yet. Funds with no tracked index stay out of the sortable table and appear in a reconciliation block below it: item count, total target and holdings, per-plan split, and 上表 + 未设指数 = 两页合计 so the totals match the 长赢份数 page. An Agent collects the quotes and daily closes every day at 8:30 and writes them over MCP (`submit_index_quotes` / `get_index_quotes`, `submit_index_history` / `get_index_history`); index codes can be registered with `set_index_code`. Mio only stores, validates and displays them and never fetches quotes itself.
- **Family cash flow**: a 收支 page records a few income and expense entries per member per month and reports income, expense, balance and savings rate for a range, plus a monthly trend, expense/income category breakdown and a newest-first ledger with add, edit, delete, member filter and month range switching. Internal transfers (for example money sent to a child's account) are stored and totalled separately and never count as income, expense or balance. The 导入账单 dialog reads CSV bills exported by WeChat Pay, Alipay or banks (auto-detecting UTF-8 / GBK and common headers), previews importable, excluded, duplicate and unparseable rows, and imports in batches; Alipay orders whose 收/支 is 支出 or 收入 but whose 交易状态 is 交易关闭 or 已关闭 count as excluded rather than expenses, and importing the same bill again adds nothing. Records are stored one per row; MCP exposes `submit_cash_flows`, `list_cash_flows`, `get_cash_flow_summary`, `update_cash_flow`, `delete_cash_flow` and `import_cash_flow_csv` (server-side parsing and deduplication of the same WeChat / Alipay / bank CSV rules for automated imports; `mio --import-bill` is the one-shot CLI equivalent).
- **Internal transfers**: on the Accounts page, 内部转账 opens a dialog with outgoing and incoming accounts (unarchived accounts and portfolios; parents with portfolios and non-CNY accounts are listed but disabled with the reason), amount in yuan, date (today by default) and an optional note. One submission atomically writes two snapshots: the outgoing side drops by the amount with `transfer_cents = -amount`, the incoming side rises by the amount with `transfer_cents = +amount`, and net worth is unchanged. Both sides build from their latest confirmed snapshot on or before the date and follow the confirmation switch (confirmed immediately by default, pending when large-change confirmation is on). Outgoing deducts cash first (insufficient cash is an error; cash never goes negative), otherwise reduces quantity-less holdings by market-value weight (holdings with quantities ask you to update the balance manually first); incoming increases quantity-less holdings by weight with largest-remainder cent balancing so the sum rises by exactly the amount (any cash in the same snapshot stays unchanged), otherwise adds to cash (quantity-bearing holdings without cash ask you to update the balance manually first). Same-day transfers cascade; `get_history` reports the day's combined `transfer_cents` and `explain_change` nets the two sides to zero. Same-day manual snapshots keep the transfer marker without losing or double-counting it. The recent-transfers list shows status, note and Undo; undo is allowed only while both generated snapshots are confirmed and each is still its account's latest confirmed snapshot, and is refused with a reason when either side has a newer snapshot. MCP exposes `create_transfer`, `list_transfers` and `undo_transfer`; the overview account row and pending cards show the transfer source note.
- **Recurring plans**: next to 内部转账 on the Accounts page, 周期计划 configures a monthly rule for a fixed day (1–28) from a start month: a deposit into one account (a single snapshot with `transfer_cents = +amount`) or an internal transfer (reusing `create_transfer`). Name, amount, day, start month, note and enabled state can be edited, and plans can be paused/resumed, deleted, skipped for one month or undone per run. Due months from the start month through the current month are generated oldest first; within a month, plans run by day of month so same-day plans cascade. When an involved account has no confirmed snapshot on or before the due date, or already has a confirmed snapshot dated after it, that month is recorded as skipped with a reason, existing snapshots are never overwritten, and other plans and months continue. A plan/month pair is generated at most once: any existing run blocks it, paused plans generate nothing, resuming catches up only due months that never had a run, and skipped, failed, undone and rejected months are never regenerated automatically. Generated snapshots and transfers follow the large-change confirmation switch; pending runs still occupy the month. Undo follows the transfer or snapshot rule (the linked snapshot must be confirmed and still the account's latest confirmed snapshot). Editing a plan leaves history untouched; deleting a plan keeps runs and generated snapshots/transfers. The desktop app checks on startup and every 30 minutes; `--recurring-sync` runs the check once and prints a JSON summary. MCP exposes `list_recurring_plans`, `create_recurring_plan`, `update_recurring_plan`, `delete_recurring_plan`, `run_due_recurring_plans`, `list_recurring_runs`, `undo_recurring_run` and `skip_recurring_month`.
- **Holding P&L**: the overview shows unrealized profit and loss (market value minus cost) and its return per account and per holding. Cost is optional; a holding without cost shows “未填成本” and is excluded from the account totals.
- **Data freshness**: the overview marks accounts whose latest snapshot is more than 14 days old and counts them next to the account total. The MCP `get_data_health` tool reports each account’s snapshot date, days since, and fresh/stale/missing status so an agent can decide what to collect next.
- **One clear overview**: net worth, assets and liabilities, history chart, asset allocation, and per-loan remaining periods, next payment and paid totals in the desktop app. Mark properties, mortgages and credit cards in the account editor. The overview remembers whether to include real estate. Credit cards only show a plan action if they already have a plan.

## Quick start

You need Go 1.26+. The desktop app is built with Wails v3 and currently targets macOS first.

```sh
git clone https://github.com/curiselven/mio-money.git
cd mio-money

# macOS installer (builds Mio.app and the CLI, backs up the database, archives the old app)
./scripts/install-mac.sh --dry-run
./scripts/install-mac.sh

# Or build manually
go build -o bin/mio ./cmd/mio
go build -o bin/mio-desktop ./cmd/mio-desktop

# Desktop app (temporary demo database; the default database is untouched)
./bin/mio-desktop --db /tmp/mio-demo.db

# Preview the desktop app with fake data in a browser and take screenshots (no app, no database; needs Chrome/Chromium)
./scripts/ui-preview/shoot.sh

# Write liability snapshots for elapsed payment dates, print a JSON summary and exit
./bin/mio --db /tmp/mio-demo.db --loan-sync

# Generate due recurring plan snapshots/transfers, print a JSON summary and exit
./bin/mio --db /tmp/mio-demo.db --recurring-sync

# Import a WeChat/Alipay/bank bill CSV (add --dry-run to preview only), print a JSON summary and exit
./bin/mio --db /tmp/mio-demo.db --import-bill /tmp/wechat-bill.csv --member 我 --dry-run

# Restore from a backup (CLI fallback; the desktop app can also restore and restart from Settings)
./bin/mio restore --from ~/Desktop/mio-backup.db

# Watch one complete MCP stdio round trip (temporary directory and fake data)
go run ./examples/stdio-demo
```

`scripts/install-mac.sh` builds `Mio.app` and the CLI, backs up the database (including wal/shm) with mode 0600, archives the previous app and ad-hoc signs the bundle. A first install also writes a 0600 `mcp-http-token` beside the database; reinstalling keeps the existing token. `--dry-run` prints the steps only; see [`scripts/install-mac.sh`](scripts/install-mac.sh). The UI preview captures `home`, `import`, `import-done`, `accounts` and `pending`; see [`scripts/ui-preview/README.md`](scripts/ui-preview/README.md) for manual preview.

Settings → Data and backup can write a database backup, export the versioned JSON document, and list the backups in the `backups/` directory beside the database (newest first, with restore, delete and one-click cleanup that always keeps the newest 10). An in-app restore validates the file, asks for confirmation, quits Mio and replaces the database on the next launch before the database is opened, writing a safety backup first. The `mio restore` CLI remains available. See [`docs/backup.md`](docs/backup.md) for directory rules, the restore flow, validation, safety copies, permissions and process checks.

The default database is `~/Library/Application Support/MioMoney/mio.db` on macOS (`~/.config/MioMoney/mio.db` on Linux). Pass `--db` to use another file. `mio` runs over stdio by default and is normally started by an MCP client; running it directly waits for stdin.

### Common flags

| Flag | Default | Description |
|---|---|---|
| `--db` | `MioMoney/mio.db` under the user config directory | SQLite file path |
| `--max-change` | `20` | Block confirmation when an account total moves more than this percentage |
| `--http` | `false` | Serve MCP over Streamable HTTP instead of stdio |
| `--read-only` | `false` | With `--http`, expose only queries and read-only reconciliation |
| `--addr` | `127.0.0.1:7420` | HTTP listen address |
| `--allow` | `127.0.0.1/32,::1/128` | Comma-separated CIDRs allowed to connect |
| `--session-idle` | `30m` | Idle HTTP MCP session lifetime; must be greater than 0 |
| `--loan-sync` | `false` | Sync loan snapshots, print a JSON summary and exit |
| `--recurring-sync` | `false` | Run the due recurring-plan check, print a JSON summary and exit |
| `--import-bill <csv>` | — | Parse and import or preview a WeChat/Alipay/bank CSV bill, write only `cash_flows`, print a JSON summary and exit |
| `--member <member>` | — | Required with `--import-bill`; registered family member display name |
| `--source <source>` | auto-detect | Optional with `--import-bill`: `wechat`, `alipay` or `bank` |
| `--dry-run` | `false` | With `--import-bill` only: parse and preview deduplication without writing |

The desktop app also accepts `--db` and `--max-change`, and uses the same database as MCP by default.

### Desktop pages

The Purposes page groups the latest confirmed asset balances by purpose and tracks optional CNY goals. Each row’s “账户（N）” button (分配账户（N） for Unclassified) opens a dialog to reassign that purpose’s accounts and portfolios directly; changing the dropdown submits immediately, and portfolios can follow their parent. Review and confirm a submitted change in Pending. You can also choose a purpose in Accounts → Edit. The account badge shows the confirmed purpose.

The desktop app has Overview, Purposes, 长赢 units, Pending, Import · Fund E-account, Accounts and Loan pages. Accounts are at most two levels deep: portfolios sit under an account, and snapshots can be written to either. A portfolio inherits its parent's type, currency and owner; change the owner on the account only. New account and Edit share a dialog. New portfolio opens an inline form. Cash, other-asset and plan-free liability rows offer “更新金额” (“更新欠款” for liabilities) to write a cash snapshot; investment accounts, accounts with portfolios, loan plans or item snapshots use their own flows. The 内部转账 button in the Accounts header opens a dialog for the outgoing/incoming accounts, amount, date and note; the 最近内部转账 panel below lists status, note and Undo, and the overview account row shows the 转入/转出 tag plus the source note. The 周期计划 button beside it opens a dialog for a new plan (kind, accounts, amount, day of month, start month, note); the 周期计划 panel below lists rules (enable switch, edit, skip this month, delete) and recent runs (status, date, reason, undo), with tables reflowing into labelled cards in narrow windows. Editing can change name, amount, day, start month and note; kind and accounts are fixed after creation. Choose Liability to create a credit card, mortgage or unclassified liability. An optional opening debt records a negative snapshot, effective immediately by default or sent to Pending when confirmation is enabled. Credit cards need no repayment plan. Other liabilities offer “设为贷款…” in the account row. Edit includes classification, purpose and archive controls. The overview groups accounts into Cash, Investments, Other assets and Liabilities, with subtotals following the real estate setting. In manual order, drag the grip on the left of an account row or use Move up and Move down within its group. Select amount order to sort by balance. SQLite remembers the order, mode and collapsed groups. Home-page account details start collapsed, and each account tree shows its share of total assets as "占总资产" (share of total assets). The import done state summarizes applied, pending, ignored and skipped groups, with undo for this import and a shortcut to Pending.

Next to the net worth change, “Why it changed” explains the move between the two most recent dates with data, per account and holding. Cash changes are listed separately; the holding difference is split into an estimated flow valued at the end price and the remaining price effect. The estimate does not separate dividends, splits or intraday timing. The MCP tool `explain_change` returns the same result.

Writing a cash snapshot accepts an optional “转入/转出” (transfer in/out): a positive amount moved into the account since its previous snapshot, a negative amount moved out, blank meaning none recorded. That money is not counted as a gain or loss. The overview headline, chart tooltip, and the “Why it changed” account and holding rows split “转入/转出” from “涨跌（不含转入）” (change excluding transfers); the total-asset curve itself is unchanged. Old snapshots have no recorded transfer and behave exactly as before.

See [`docs/design-system.md`](docs/design-system.md) for tokens and components, and [`docs/efund-import.md`](docs/efund-import.md) for import steps, mapping, pending review and undo.

## MCP

### stdio

Point your agent at the built binary. Add `--db` to `args` to use another database:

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

### Desktop HTTP autostart

The desktop app starts a writable MCP service in the background on `127.0.0.1:7420` by default. It provides the same tools as `mio --http`. The desktop and MCP share the database’s snapshot confirmation setting. Loans sync once at startup and balances reflect scheduled repayments when queried. Recurring plans are checked once at desktop startup and every 30 minutes after that.

HTTP credentials are managed as grants. Under Settings → Access, create one token per agent; the database stores only its hash and each grant can be revoked independently, with the next request refused immediately. On upgrade the service reads an existing `mcp-http-token` beside the database (by default, `~/Library/Application Support/MioMoney/mcp-http-token` on macOS) and registers it as the default grant, so existing connections keep working; when the file is absent it uses `MIO_HTTP_TOKEN` from the process environment. Supply at least 24 visible ASCII characters. Idle sessions expire after 30 minutes. stdio mode is outside grants.

A first `scripts/install-mac.sh` run already creates this file (mode 0600, a newly created data directory at 0700). For a manual install, or to recreate it, run `./bin/mio mcp-token`; it only writes when the file is missing and leaves an existing token untouched.

The desktop can reuse a Mio service already serving the same database. Clients retain the tools of that instance. For access while the desktop is closed, run `mio --http` for the full tool set or `mio --http --read-only` for queries. Hiding the window keeps the service running. Quitting the app stops only its own listener. Settings shows credential and port conflicts.

The Settings switch takes effect on the next launch. For isolated testing, use a temporary database and `--mcp-addr 127.0.0.1:17420` on the desktop. Point the CLI at the same database and port with `--db` and `--addr`.

### CLI HTTP

Add `--http` to the same binary to serve agents on other machines:

```sh
export MIO_HTTP_TOKEN="$(openssl rand -hex 32)"

./bin/mio --http \
  --db /tmp/mio-demo.db \
  --addr 0.0.0.0:7420 \
  --allow 192.0.2.0/24 \
  --session-idle 30m
```

- It listens on `127.0.0.1:7420` by default. For remote access, listen on a non-loopback address and add the client network to `--allow`.
- Every request needs `Authorization: Bearer <token>`. Startup fails when `MIO_HTTP_TOKEN` is empty or shorter than 24 characters. The token is registered as the default grant at startup; manage or revoke grants under Settings → Access.
- The source IP is taken from the TCP peer, never from `X-Forwarded-For`. Logs go to stderr and never include the token.
- When `--session-idle` expires, the client handshakes again on its next request.

Client example (`192.0.2.10` is a documentation address; use your real host):

```json
{
  "mcpServers": {
    "mio": {
      "url": "http://192.0.2.10:7420",
      "headers": {
        "Authorization": "Bearer <a random token of at least 24 characters>"
      }
    }
  }
}
```

See [`docs/mcp-v1.md`](docs/mcp-v1.md) for every tool, field and anomaly rule, and [`docs/adr/0001-tech-stack.md`](docs/adr/0001-tech-stack.md) for the technical choices.

## Design

Mio does three things: **store data, validate it, and calculate**. Screenshots, broker reads and bank-app reads belong to your own agent. Mio does not store a transaction ledger; it stores snapshots of "what this account held / owed on this date", and compares snapshots to derive changes.

Money is `int64` cents, the database is a single SQLite file, and migrations are explicit SQL. Confirmed snapshots remain auditable and undoable. A manual observation overrides the scheduled loan balance through the next payment, prepayment or new anchor.

## Roadmap

- Not planned for V1: transaction ledger, market-data fetching, currency conversion, budgeting and cloud sync.
- The source of truth is [`docs/mcp-v1.md`](docs/mcp-v1.md) and the ADRs.

## License

[MIT](LICENSE)
