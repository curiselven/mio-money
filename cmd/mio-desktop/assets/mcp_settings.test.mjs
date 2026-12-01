import assert from "node:assert/strict";
import test from "node:test";
import { bindMCPSettings } from "./mcp_settings.mjs";

test("MCP settings reflect startup warnings and roll back a failed save", async () => {
  const toggle = { addEventListener(_, listener) { this.change = listener; } };
  const note = {};
  const warning = {};
  let failSave = false;
  const saves = [];
  const messages = [];
  const load = bindMCPSettings({ toggle, note, warning }, async (method, enabled) => {
    if (method === "MCPService.Get") return { auto_start: true, warning: true, message: "端口已占用" };
    assert.equal(method, "MCPService.SetAutoStart");
    if (failSave) throw Error("fixture");
    saves.push(enabled);
  }, (...args) => messages.push(args));
  await load();
  assert.equal(toggle.checked, true);
  assert.equal(warning.hidden, false);
  assert.equal(note.textContent, "端口已占用");
  toggle.checked = false;
  await toggle.change();
  assert.deepEqual(saves, [false]);
  failSave = true;
  toggle.checked = true;
  await toggle.change();
  assert.equal(toggle.checked, false);
  assert.equal(toggle.disabled, false);
  assert.equal(messages.at(-1)[1], "error");
});
