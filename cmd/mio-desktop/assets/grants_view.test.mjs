import assert from "node:assert/strict";
import test from "node:test";
import { bindGrants } from "./grants_view.mjs";

const url = "http://127.0.0.1:7420";
const token = "FICTIONAL-TOKEN-0123456789";

function element(tag = "div") {
  return {
    tag,
    children: [],
    listeners: {},
    dataset: {},
    className: "",
    textContent: "",
    value: "",
    hidden: false,
    disabled: false,
    type: "",
    append(...nodes) {
      this.children.push(...nodes);
    },
    replaceChildren(...nodes) {
      this.children = nodes;
    },
    addEventListener(type, listener) {
      this.listeners[type] = listener;
    },
    focus() {},
    reset() {},
    querySelector() {
      return this.submit;
    },
    classList: { toggle() {} },
  };
}

globalThis.document = { createElement: tag => element(tag) };

function find(node, predicate) {
  if (predicate(node)) return node;
  for (const child of node.children ?? []) {
    const hit = find(child, predicate);
    if (hit) return hit;
  }
  return null;
}

function textOf(node) {
  return [node.textContent ?? "", ...(node.children ?? []).map(textOf)].join(" ");
}

function setup(initial) {
  let grants = initial;
  const refs = Object.fromEntries(
    ["open", "refresh", "form", "label", "kind", "cancel", "created", "token", "tokenCopy", "prompt", "promptCopy", "done", "rows", "empty"]
      .map(key => [key, element(key)]),
  );
  refs.form.submit = element("button");
  refs.form.submit.type = "submit";
  const calls = [];
  const statuses = [];
  const copied = [];
  const call = async (method, ...args) => {
    calls.push([method, ...args]);
    if (method === "GrantService.Endpoint") return url;
    if (method === "GrantService.List") return grants.map(grant => ({ ...grant }));
    if (method === "GrantService.Create") {
      const grant = {
        id: "grt_new", label: args[0], client_kind: args[1], client_name: "", client_version: "",
        created_at: "2026-12-03T10:00:00Z", last_seen_at: null, revoked_at: null,
      };
      grants = [grant, ...grants];
      return { grant, token };
    }
    if (method === "GrantService.Revoke") {
      grants = grants.map(grant => grant.id === args[0] ? { ...grant, revoked_at: new Date().toISOString() } : grant);
      return null;
    }
    throw new Error(`unexpected call ${method}`);
  };
  Object.defineProperty(globalThis.navigator, "clipboard", {
    configurable: true,
    value: { writeText: async value => { copied.push(value); } },
  });
  const load = bindGrants(refs, call, (...args) => statuses.push(args), error => error?.message ?? String(error));
  return { refs, calls, statuses, copied, load };
}

const activeGrant = {
  id: "grt_1", label: "示例 Claude", client_kind: "claude_code",
  client_name: "claude-code", client_version: "2.1.0",
  created_at: "2026-12-01T10:00:00Z", last_seen_at: "2026-12-02T10:00:00Z", revoked_at: null,
};

test("the list shows status, actual client and an empty state", async () => {
  const view = setup([activeGrant]);
  await view.load();
  assert.equal(view.refs.empty.hidden, true);
  assert.equal(view.refs.rows.children.length, 1);
  const text = textOf(view.refs.rows);
  for (const expected of ["示例 Claude", "Claude Code", "实际：claude-code 2.1.0", "活跃"]) {
    assert.ok(text.includes(expected), `missing ${expected} in ${text}`);
  }

  const empty = setup([]);
  await empty.load();
  assert.equal(empty.refs.empty.hidden, false);
  assert.equal(empty.refs.rows.children.length, 0);
});

test("creating a grant shows the token and prompt once, then copies them", async () => {
  const view = setup([]);
  await view.load();
  view.refs.open.listeners.click();
  assert.equal(view.refs.form.hidden, false);
  view.refs.label.value = "示例 Codex";
  view.refs.kind.value = "codex";
  await view.refs.form.listeners.submit({ preventDefault() {} });

  assert.equal(view.refs.created.hidden, false);
  assert.equal(view.refs.form.hidden, true);
  assert.equal(view.refs.token.textContent, token);
  assert.ok(view.refs.prompt.value.includes(`Authorization: Bearer ${token}`));
  assert.ok(view.refs.prompt.value.includes("codex mcp add mio"));
  assert.ok(textOf(view.refs.rows).includes("示例 Codex"));

  view.refs.tokenCopy.listeners.click();
  view.refs.promptCopy.listeners.click();
  await new Promise(resolve => setTimeout(resolve, 0));
  assert.deepEqual(view.copied, [token, view.refs.prompt.value]);

  view.refs.done.listeners.click();
  assert.equal(view.refs.created.hidden, true);
  assert.equal(view.refs.token.textContent, "");
});

test("revoking needs a second confirmation and removes the token", async () => {
  const view = setup([activeGrant]);
  await view.load();

  find(view.refs.rows, node => node.tag === "button" && node.textContent === "撤销").listeners.click();
  assert.ok(!view.calls.some(([method]) => method === "GrantService.Revoke"));
  const confirm = find(view.refs.rows, node => node.tag === "button" && node.textContent === "确认撤销");
  assert.ok(confirm, "second confirmation button is missing");

  await confirm.listeners.click();
  assert.ok(view.calls.some(([method, id]) => method === "GrantService.Revoke" && id === "grt_1"));
  assert.ok(textOf(view.refs.rows).includes("已撤销"));
  assert.equal(find(view.refs.rows, node => node.tag === "button" && node.textContent === "撤销"), null);
});
