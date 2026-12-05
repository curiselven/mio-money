import assert from "node:assert/strict";
import { test } from "node:test";

import { audit, findColorLiterals, tokensIn, withoutRootBlock } from "./lint-ui-tokens.mjs";

test("finds hex and rgb literals", () => {
  const hits = findColorLiterals("a{color:#fff;background:rgba(0,0,0,.5)}");
  assert.deepEqual(hits.map((hit) => hit.text), ["#fff", "rgba("]);
});

test("ignores var() references", () => {
  assert.equal(findColorLiterals("a{color:var(--ink)}").length, 0);
});

test("withoutRootBlock keeps line numbers", () => {
  const css = ":root {\n--ink: #000;\n}\na { color: #111; }";
  const rest = withoutRootBlock(css);
  assert.equal(rest.split("\n").length, css.split("\n").length);
  assert.deepEqual(findColorLiterals(rest).map((hit) => hit.text), ["#111"]);
});

test("collects token names", () => {
  assert.deepEqual([...tokensIn("--a: #000; --b: 1px;", /--([a-z0-9-]+)\s*:/g)], ["a", "b"]);
});

test("audit accepts a clean stylesheet", () => {
  const problems = audit({
    css: ":root { --ink: #111; }\na { color: var(--ink); }",
    sources: { "app.js": "el.style.color = 'var(--ink)';" },
    doc: "用 `--ink` 写正文。",
  });
  assert.deepEqual(problems, []);
});

test("audit reports raw colors outside :root", () => {
  const problems = audit({
    css: ":root { --ink: #111; }\na { color: #222; }\nb { color: var(--ink); }",
    sources: {},
    doc: "",
  });
  assert.equal(problems.length, 1);
  assert.match(problems[0], /直接写颜色 #222/);
});

test("audit reports undefined and unused tokens", () => {
  const problems = audit({
    css: ":root { --ink: #111; --gone: #222; }\na { color: var(--ink); background: var(--missing); }",
    sources: {},
    doc: "",
  });
  assert.equal(problems.some((problem) => problem.includes("--missing") && problem.includes("未在 :root 定义")), true);
  assert.equal(problems.some((problem) => problem.includes("--gone") && problem.includes("没有任何 var() 使用")), true);
});

test("audit reports an undefined token in style.css once", () => {
  const css = ":root { --ink: #111; }\na { color: var(--missing); }";
  const problems = audit({ css, sources: { "style.css": css }, doc: "" });
  assert.equal(problems.filter((problem) => problem.includes("--missing")).length, 1);
});

test("audit reports doc tokens missing from :root", () => {
  const problems = audit({
    css: ":root { --ink: #111; }\na { color: var(--ink); }",
    sources: {},
    doc: "`--typo` 不存在。",
  });
  assert.equal(problems.some((problem) => problem.includes("--typo")), true);
});
