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
- **写入有刹车**：Agent 先 `submit_snapshot` 拿到差异预览，再 `confirm_snapshot` 才生效；总额突变、持仓整条消失、负数、币种不一致会被拦截，并在桌面端「待确认」里等人放行。
- **房贷逐期重算**：既可以从某个锚点开始算，也可以从第 1 期完整重放；支持 30 天拆分计息、调整当期的三种本金算法和提前还款。`--loan-sync` 会按已过扣款日自动补写负债快照。
- **和银行对账**：抄几期银行 App 的月供、本金、利息，`reconcile_loan_history` 会反推利率调整的生效日和当期本金算法；对账只读，确认后再写入。
- **基金E账户导入**：桌面端直接读取 xlsx / 加密 zip，按「账户 → 组合」映射，预览差异后走现有快照确认流程；导入可按目标逐组执行，也可按快照精确撤销。详见 [`docs/efund-import.md`](docs/efund-import.md)。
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

# 看一次完整的 MCP stdio 往返（临时目录 + 假数据，结束后清理）
go run ./examples/stdio-demo
```

`scripts/install-mac.sh` 会构建 `Mio.app` 和 CLI，以 0600 备份数据库（含 wal/shm）、归档旧应用并 ad-hoc 签名；`--dry-run` 只打印步骤。参数见 [`scripts/install-mac.sh`](scripts/install-mac.sh)。UI 预览默认截 `home`/`import`/`import-done`/`accounts`/`pending` 五页，手动预览见 [`scripts/ui-preview/README.md`](scripts/ui-preview/README.md)。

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

桌面端另外支持 `--db` 和 `--max-change`，默认与 MCP 使用同一个数据库。

### 桌面端页面

桌面端有总览、用途、待确认、导入 · 基金E账户、账户管理和贷款页。账户最多两级：组合挂在账户下，快照可以记在账户或组合上；组合继承上级账户的类型、币种和归属，归属只在账户上修改。账户管理页支持新建/改名账户与组合、归档空对象；新建账户、新建组合和编辑三个表单默认收起，没有组合的账户不显示空组合提示。首页账户明细默认折叠，占比按账户树合计显示「占总资产」。导入完成态按已生效 / 待确认 / 已忽略 / 跳过汇总，可撤销本次快照或跳到待确认页。

在「用途」页新建或编辑用途，可填人民币目标金额。「分配账户用途」里选择账户和用途，提交后到「待确认」核对并确认。组合默认跟随上级账户，也可单独分配。每个用途合计来自最新已确认的资产快照，外币按原币单列。删除用途后，原属账户及其余额归入「未分类」。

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

桌面版默认在后台启动可写 MCP，监听 `127.0.0.1:7420`。它与 `mio --http` 提供相同的完整工具集。快照先通过 `submit_snapshot` 进入待确认，再由 `confirm_snapshot` 确认。命中桌面的 `--max-change` 阈值或其他异常规则时，交给用户在桌面审核。贷款在桌面启动时同步一次。

服务从数据库同目录的 `mcp-http-token` 读取已有凭据（macOS 默认为 `~/Library/Application Support/MioMoney/mcp-http-token`），文件缺失时使用环境变量 `MIO_HTTP_TOKEN`。凭据至少需要 24 个可见 ASCII 字符，每个 MCP 请求都要通过 Bearer 鉴权，空闲会话 30 分钟后过期。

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
- 每个请求都要带 `Authorization: Bearer <token>`；`MIO_HTTP_TOKEN` 为空或短于 24 个字符时拒绝启动。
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

金额用 `int64` 分，SQLite 单文件，迁移是显式 SQL。写入默认先 `pending`、确认后才变成 `confirmed`；命中异常规则时，确认会被拒绝，必须由人在桌面端处理。贷款采用同一套快照模型，逐期计划只负责生成余额，不改变快照可撤回、可审计的规则。

## 路线图

- 近期：`launchd` 开机自启、提前还款的桌面录入。
- 暂不做：交易流水、行情抓取、汇率换算、预算记账、云同步。
- 后续方向以 [`docs/mcp-v1.md`](docs/mcp-v1.md) 和 ADR 为准。

## License

[MIT](LICENSE)
