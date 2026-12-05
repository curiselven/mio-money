# 项目说明

## 检查

改完跑 `./scripts/check.sh`：gofmt、go vet/test/build、前端语法与 node 测试、UI token 校验。

## MCP 自启

端口复用时先确认监听器是 Mio；识别不了就不发送 Bearer token。退出只关闭本进程创建的监听器。集成测试用临时数据库、虚构凭据和独立端口。其他启动约定见 [MCP 接口说明](docs/mcp-v1.md#桌面自启与-http-模式)。

## 约束

- 只用虚构数据。不要读取、写入或启动真实用户数据：不碰 `~/Library/Application Support/MioMoney`，不启动已安装的 `/Applications/Mio.app`。
- 不 commit、push、merge，除非用户明确要求。
- UI 新页面和改版遵循 `docs/design-system.md`。
- 改业务行为前先确认需求；前端纯逻辑放到 `cmd/mio-desktop/assets/*.mjs` 并加 node 测试。
