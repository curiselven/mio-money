import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const css = readFileSync(new URL("./style.css", import.meta.url), "utf8");

function ruleBody(selector) {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const match = css.match(new RegExp(`${escaped}\\s*\\{([^}]*)\\}`));
  assert.ok(match, `找不到样式规则：${selector}`);
  return match[1];
}

test("index view keeps a single vertical scrollbar inside the table card", () => {
  const body = ruleBody("body:has(#indexes-view:not([hidden]))");
  assert.match(body, /height:\s*100vh;/);
  assert.match(body, /overflow:\s*hidden;/);

  const view = ruleBody("#indexes-view");
  assert.match(view, /flex:\s*1;/);
  assert.match(view, /min-height:\s*0;/);
  assert.match(view, /flex-direction:\s*column;/);

  const panel = ruleBody("#indexes-view > .panel");
  assert.match(panel, /flex:\s*1 1 auto;/);
  assert.match(panel, /min-height:\s*0;/);
  assert.match(panel, /flex-direction:\s*column;/);

  const wrap = ruleBody(".index-table-wrap");
  assert.doesNotMatch(wrap, /max-height/);
  assert.match(wrap, /flex:\s*1 1 auto;/);
  assert.match(wrap, /min-height:\s*0;/);
  assert.match(wrap, /overflow:\s*auto;/);
});
