#!/usr/bin/env node
// UI 规范中可由代码判定的部分：颜色只来自 :root、var(--x) 均有定义、:root 无未使用 token。
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const assets = join(root, "cmd/mio-desktop/assets");
const cssFile = "style.css";
const sourceExtensions = [".css", ".js", ".mjs", ".html"];

const hexPattern = /#(?:[0-9a-fA-F]{3,4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})\b/g;
const rgbPattern = /\brgba?\s*\(/g;
const tokenDefinition = /--([a-z0-9-]+)\s*:/g;
const tokenReference = /var\(\s*--([a-z0-9-]+)\s*\)/g;
const docToken = /`(--[a-z0-9-]+)`/g;

export function lineOf(text, index) {
  return text.slice(0, index).split("\n").length;
}

// 把 :root 块替换成等长空白，保留行号，便于报告其它位置的裸色值。
export function withoutRootBlock(css) {
  return css.replace(/:root\s*\{[^}]*\}/g, (block) => block.replace(/[^\n]/g, " "));
}

export function findColorLiterals(text) {
  const hits = [];
  for (const pattern of [hexPattern, rgbPattern]) {
    pattern.lastIndex = 0;
    for (const match of text.matchAll(pattern)) {
      hits.push({ index: match.index, text: match[0] });
    }
  }
  return hits.sort((a, b) => a.index - b.index);
}

export function tokensIn(text, pattern) {
  const names = new Set();
  pattern.lastIndex = 0;
  for (const match of text.matchAll(pattern)) {
    names.add(match[1]);
  }
  return names;
}

export function uiSources() {
  return readdirSync(assets)
    .filter((name) => sourceExtensions.some((ext) => name.endsWith(ext)))
    .filter((name) => !name.endsWith(".test.mjs"))
    .sort();
}

export function audit({ css, sources, doc }) {
  const defined = tokensIn(css, tokenDefinition);
  const problems = [];

  const rootless = withoutRootBlock(css);
  for (const hit of findColorLiterals(rootless)) {
    problems.push(`cmd/mio-desktop/assets/${cssFile}:${lineOf(rootless, hit.index)} 直接写颜色 ${hit.text}；改用 :root token`);
  }

  const used = new Set();
  const files = [[cssFile, css], ...Object.entries(sources).filter(([name]) => name !== cssFile)];
  for (const [name, text] of files) {
    for (const token of tokensIn(text, tokenReference)) {
      used.add(token);
      if (!defined.has(token)) {
        const at = text.search(new RegExp(`var\\(\\s*--${token}\\s*\\)`));
        problems.push(`cmd/mio-desktop/assets/${name}:${lineOf(text, Math.max(at, 0))} var(--${token}) 未在 :root 定义`);
      }
    }
    if (name === cssFile) continue;
    for (const hit of findColorLiterals(text)) {
      problems.push(`cmd/mio-desktop/assets/${name}:${lineOf(text, hit.index)} 直接写颜色 ${hit.text}；改用 :root token`);
    }
  }

  for (const token of defined) {
    if (!used.has(token)) {
      problems.push(`cmd/mio-desktop/assets/${cssFile} --${token} 已定义但没有任何 var() 使用`);
    }
  }

  const docTokens = tokensIn(doc, docToken);
  for (const token of docTokens) {
    if (!defined.has(token.slice(2))) {
      problems.push(`docs/design-system.md 引用 ${token}，但 :root 未定义`);
    }
  }

  return problems;
}

function main() {
  const css = readFileSync(join(assets, cssFile), "utf8");
  const sources = Object.fromEntries(uiSources().map((name) => [name, readFileSync(join(assets, name), "utf8")]));
  const docPath = join(root, "docs/design-system.md");
  const doc = existsSync(docPath) ? readFileSync(docPath, "utf8") : "";
  const problems = audit({ css, sources, doc });
  if (problems.length > 0) {
    for (const problem of problems) {
      console.error(problem);
    }
    process.exit(1);
  }
  console.log(`ui-tokens: ${Object.keys(sources).length} 个文件通过`);
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main();
}
