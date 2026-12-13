import assert from "node:assert/strict";
import test from "node:test";
import { connectionPrompt, formatGrantTime, grantKindLabel, grantStatus, grantStatusLabel, grantTokenPlaceholder } from "./grants.mjs";

const url = "http://127.0.0.1:7420";
const token = "FICTIONAL-TOKEN-0123456789";

test("grant status prefers revocation over the last connection", () => {
  assert.equal(grantStatus({ revoked_at: null, last_seen_at: null }), "never");
  assert.equal(grantStatus({ revoked_at: null, last_seen_at: "2026-12-01T10:00:00Z" }), "active");
  assert.equal(grantStatus({ revoked_at: "2026-12-02T10:00:00Z", last_seen_at: "2026-12-01T10:00:00Z" }), "revoked");
  assert.equal(grantStatusLabel("active"), "活跃");
  assert.equal(grantStatusLabel("never"), "从未连接");
  assert.equal(grantStatusLabel("revoked"), "已撤销");
});

test("grant times render in local time and hide missing values", () => {
  assert.equal(formatGrantTime(null), "—");
  assert.equal(formatGrantTime("not-a-date"), "—");
  assert.equal(formatGrantTime(new Date(2026, 0, 2, 3, 4).toISOString()), "2026-01-02 03:04");
});

test("each client prompt carries the transport, URL, header and its own setup", () => {
  const claude = connectionPrompt({ kind: "claude_code", url, token });
  assert.match(claude, /Streamable HTTP/);
  assert.ok(claude.includes(`地址：${url}`));
  assert.ok(claude.includes(`Authorization: Bearer ${token}`));
  assert.ok(claude.includes(`claude mcp add --transport http mio ${url}`));
  assert.ok(!claude.includes("codex mcp add"));

  const codex = connectionPrompt({ kind: "codex", url, token });
  assert.ok(codex.includes(`codex mcp add mio --url ${url} --bearer-token-env-var MIO_MCP_TOKEN`));
  assert.ok(codex.includes(`export MIO_MCP_TOKEN='${token}'`));
  assert.ok(codex.includes(`[mcp_servers.mio]\nurl = "${url}"\nbearer_token_env_var = "MIO_MCP_TOKEN"`));

  const orca = connectionPrompt({ kind: "orca", url, token });
  assert.ok(orca.includes("MCP 服务器"));
  assert.ok(orca.includes(`Authorization: Bearer ${token}`));

  const other = connectionPrompt({ kind: "something-new", url, token: grantTokenPlaceholder });
  assert.ok(other.includes(grantTokenPlaceholder));
  assert.ok(other.includes("任意支持 Streamable HTTP"));
});

test("kind labels cover every selectable client", () => {
  assert.equal(grantKindLabel("claude_code"), "Claude Code");
  assert.equal(grantKindLabel("codex"), "Codex");
  assert.equal(grantKindLabel("orca"), "Orca");
  assert.equal(grantKindLabel("other"), "其他");
  assert.equal(grantKindLabel("unknown"), "其他");
});
