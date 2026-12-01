# 项目说明

## 结构

- `cmd/mio/`：CLI。
- `cmd/mio-desktop/`：Wails 桌面端；前端在 `assets/`（`app.js`、`style.css`、`*.mjs`）。
- `internal/domain/`：账户、快照、确认、贷款、对账等领域逻辑。
- `internal/importer/`：基金 E 账户 xlsx/zip 解析与映射。
- `internal/store/`：SQLite 存储与迁移。
- `docs/`：导入说明、ADR、设计规范。

## MCP 自启

桌面自启与可写 CLI 共用 `mcp.NewServer`。把桌面已有的领域服务传给 MCP，沿用快照确认规则和异常阈值。贷款同步由桌面启动入口执行一次。`mio --http --read-only` 使用只读数据库和查询工具集。

端口复用需覆盖可写与只读 Mio，退出时只关闭本进程创建的监听器。凭据只读，识别未知监听器时不要发送 Bearer token。集成测试使用临时数据库、虚构凭据和独立端口。运行约定见 [MCP 接口说明](docs/mcp-v1.md#桌面自启与-http-模式)。

## 检查命令

```sh
gofmt -l .
GOPROXY=off go vet ./...
GOPROXY=off go test ./...
GOPROXY=off go build ./cmd/mio-desktop ./cmd/mio
node --input-type=module --check < cmd/mio-desktop/assets/app.js
node --test cmd/mio-desktop/assets/*.test.mjs
```

## 约束

- 只用虚构数据。不要读取、写入或启动真实用户数据：不碰 `~/Library/Application Support/MioMoney`，不启动已安装的 `/Applications/Mio.app`。
- 不 commit、push、merge，除非用户明确要求。
- UI 新页面和改版必须遵循 `docs/design-system.md`；颜色、间距、字号只用 `style.css` 的 `:root` 变量。
- 改业务行为前先确认需求；前端纯逻辑优先抽到 `cmd/mio-desktop/assets/*.mjs` 并加 node 测试。
