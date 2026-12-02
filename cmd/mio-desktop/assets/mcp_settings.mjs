// Loading MCP state is independent of rendering the overview.
export function bindMCPSettings({ toggle, note, warning, connection }, call, showStatus) {
  let busy = false;
  toggle.addEventListener("change", async () => {
    const enabled = toggle.checked;
    busy = true;
    toggle.disabled = true;
    try {
      await call("MCPService.SetAutoStart", enabled);
      showStatus("设置已保存，下次启动生效");
    } catch {
      toggle.checked = !enabled;
      showStatus("MCP 设置未保存，请检查数据目录权限", "error");
    } finally {
      busy = false;
      toggle.disabled = false;
    }
  });
  return async function load() {
    if (busy) return;
    busy = true;
    toggle.disabled = true;
    try {
      const settings = await call("MCPService.Get");
      connection.textContent = settings.connected ? "MCP 已连接" : "MCP 未连接";
      connection.classList.toggle("connected", Boolean(settings.connected));
      toggle.checked = settings.auto_start;
      note.textContent = settings.message;
      warning.hidden = !settings.warning;
      toggle.disabled = false;
    } catch {
      connection.textContent = "MCP 状态未知";
      connection.classList.remove("connected");
      note.textContent = "无法读取 MCP 设置，请刷新重试。";
      warning.hidden = false;
    } finally {
      busy = false;
    }
  };
}
