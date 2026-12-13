export const grantKinds = [
  ["claude_code", "Claude Code"],
  ["codex", "Codex"],
  ["orca", "Orca"],
  ["other", "其他"],
];

// 已经无法取回明文 token 时，提示词里用这个占位符。
export const grantTokenPlaceholder = "<创建授权时显示的 token>";

export function grantKindLabel(kind) {
  return grantKinds.find(([value]) => value === kind)?.[1] ?? "其他";
}

export function grantStatus(grant) {
  if (grant.revoked_at) return "revoked";
  if (grant.last_seen_at) return "active";
  return "never";
}

export function grantStatusLabel(status) {
  return { active: "活跃", never: "从未连接", revoked: "已撤销" }[status] ?? status;
}

export function formatGrantTime(value) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  const pad = number => String(number).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

// 接入提示词是直接发给 Agent 的话，必须带上传输方式、URL、鉴权头和该
// 客户端的具体做法；token 只在创建时嵌入明文。
export function connectionPrompt({ kind, url, token }) {
  const intro = `你在本机通过 Streamable HTTP 连接 Mio Money 的 MCP 服务。

传输方式：Streamable HTTP
地址：${url}
请求头：Authorization: Bearer ${token}

先打开 Mio，确认「设置 → MCP 服务」已开启。连接后先调用 list_accounts 确认能读到数据。

`;
  const steps = {
    claude_code: `Claude Code：
在终端运行：
claude mcp add --transport http mio ${url} --header "Authorization: Bearer ${token}"
`,
    codex: `Codex：
在终端运行：
export MIO_MCP_TOKEN='${token}'
codex mcp add mio --url ${url} --bearer-token-env-var MIO_MCP_TOKEN

或写入 ~/.codex/config.toml：
[mcp_servers.mio]
url = "${url}"
bearer_token_env_var = "MIO_MCP_TOKEN"
`,
    orca: `Orca：
在 Orca 设置 → MCP 服务器 中新增一个 Streamable HTTP 服务器。
名称：mio
URL：${url}
请求头：Authorization: Bearer ${token}
`,
    other: `其他：
在任意支持 Streamable HTTP 的 MCP 客户端中填写上面的 URL 和请求头。
`,
  };
  return intro + (steps[kind] ?? steps.other);
}
