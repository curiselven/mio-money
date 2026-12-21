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

function mediaBlock(text, query) {
  const marker = `@media ${query} {`;
  const start = text.indexOf(marker);
  assert.ok(start >= 0, `找不到媒体查询：${query}`);
  let depth = 0;
  for (let i = start + marker.length - 1; i < text.length; i += 1) {
    if (text[i] === "{") depth += 1;
    else if (text[i] === "}") {
      depth -= 1;
      if (depth === 0) return text.slice(start, i + 1);
    }
  }
  assert.fail(`媒体查询没有闭合：${query}`);
}

function ruleIn(block, selector) {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const match = block.match(new RegExp(`${escaped}\\s*\\{([^}]*)\\}`));
  assert.ok(match, `找不到规则：${selector}`);
  return match[1];
}

test("narrow or short windows drop viewport-fit and lay out plans and indexes as cards", () => {
  const narrow = mediaBlock(css, "(max-width: 1240px), (max-height: 760px)");
  assert.ok(narrow.includes("max-width: 1240px") && narrow.includes("max-height: 760px"));
  assert.ok(!narrow.includes("1280px"), "1280×900 宽屏仍走单滚动条模式");

  const body = ruleIn(narrow,
    "body:has(#plans-view:not([hidden])),\n  body:has(#indexes-view:not([hidden]))");
  assert.match(body, /height:\s*auto;/);
  assert.match(body, /min-height:\s*100vh;/);
  assert.match(body, /overflow:\s*visible;/);
  const workspace = ruleIn(narrow,
    "body:has(#plans-view:not([hidden])) .workspace,\n  body:has(#indexes-view:not([hidden])) .workspace");
  assert.match(workspace, /height:\s*auto;/);
  assert.match(workspace, /display:\s*block;/);
  const page = ruleIn(narrow,
    "body:has(#plans-view:not([hidden])) .wrap,\n  body:has(#indexes-view:not([hidden])) .wrap");
  assert.match(page, /display:\s*block;/);
  assert.match(ruleIn(narrow, "#plans-view,\n  #indexes-view"), /display:\s*block;/);
  assert.match(ruleIn(narrow, "#plans-view > #plan-items-panel,\n  #indexes-view > .panel"), /display:\s*block;/);
  const wraps = ruleIn(narrow, ".plan-table-wrap,\n  .index-table-wrap");
  assert.match(wraps, /overflow:\s*visible;/);
  assert.match(wraps, /flex:\s*none;/);

  // 长赢份数：表头隐藏，每个品种行改成六列卡片，控件和差额仍可点。
  const planTable = ruleIn(narrow, ".plan-table");
  assert.match(planTable, /display:\s*block;/);
  assert.match(planTable, /min-width:\s*0;/);
  assert.match(narrow, /\.plan-table thead\s*\{\s*display:\s*none;\s*\}/);
  const planRow = ruleIn(narrow, ".plan-item-row");
  assert.match(planRow, /display:\s*grid;/);
  assert.match(planRow, /grid-template-areas:/);
  assert.match(planRow, /"name name name name name name"/);
  assert.match(planRow, /"holding target my external total gap"/);
  const planLabel = ruleIn(narrow, ".plan-item-row td[data-label]::before");
  assert.match(planLabel, /content:\s*attr\(data-label\);/);
  assert.match(ruleIn(narrow, ".plan-meta-line"), /flex-wrap:\s*wrap;/);
  const planStats = ruleIn(narrow, ".plan-stats");
  assert.match(planStats, /grid-template-columns:\s*repeat\(6, minmax\(0, 1fr\)\);/);
  assert.match(ruleIn(narrow, "#plan-summary > .hint"), /display:\s*none;/);
  assert.match(ruleIn(narrow, ".plan-external-row"), /display:\s*block;/);
  assert.match(ruleIn(narrow, ".plan-category-row"), /display:\s*block;/);
  assert.match(ruleIn(narrow, "#plan-tabs"), /margin-bottom:/);
  assert.match(ruleIn(css, ".plan-savebar"), /position:\s*fixed;/);

  // 指数：两行表头隐藏，行改成三行卡片，保留进度条与低点标签。
  const indexTable = ruleIn(narrow, ".index-table");
  assert.match(indexTable, /display:\s*block;/);
  assert.match(indexTable, /min-width:\s*0;/);
  assert.match(narrow, /\.index-table thead\s*\{\s*display:\s*none;\s*\}/);
  const indexRow = ruleIn(narrow, ".index-table tbody tr");
  assert.match(indexRow, /display:\s*grid;/);
  assert.match(indexRow, /"name name name name close change"/);
  assert.match(indexRow, /"pe pb pe-pct pe-pct drawdown range"/);
  assert.match(indexRow, /"low low target target holding holding"/);
  const indexLabel = ruleIn(narrow, ".index-table tbody td[data-label]::before");
  assert.match(indexLabel, /content:\s*attr\(data-label\);/);
  const narrowSort = ruleIn(narrow, ".index-narrow-sort");
  assert.match(narrowSort, /display:\s*flex;/);
  assert.match(ruleIn(css, ".index-narrow-sort"), /display:\s*none;/);
  assert.match(narrow, /#indexes-view:has\(#index-body\[hidden\]\) \.index-narrow-sort\s*\{\s*display:\s*none;\s*\}/);
  assert.match(ruleIn(narrow, ".index-name-text"), /white-space:\s*normal;/);
  assert.match(ruleIn(narrow, ".index-table .index-pe-percentile"), /grid-area:\s*pe-pct;/);
  assert.match(ruleIn(narrow, ".index-table .index-range-percentile"), /grid-area:\s*range;/);

  // 更窄时卡片降为三列，避免列被压成不可读。
  const fallback = mediaBlock(css, "(max-width: 780px)");
  assert.match(ruleIn(fallback, ".plan-item-row"), /repeat\(3, minmax\(0, 1fr\)\)/);
  assert.match(ruleIn(fallback, ".index-table tbody tr"), /repeat\(3, minmax\(0, 1fr\)\)/);
});

test("removes the global refresh bar and trims explanation copy on plans and indexes", () => {
  const html = readFileSync(new URL("./index.html", import.meta.url), "utf8");
  const app = readFileSync(new URL("./app.js", import.meta.url), "utf8");
  const plansView = readFileSync(new URL("./plans_view.mjs", import.meta.url), "utf8");

  assert.doesNotMatch(html, /id="workspace-tools"/);
  assert.doesNotMatch(html, /id="refresh"/);
  assert.doesNotMatch(html, /已确认快照与贷款计划/);
  assert.doesNotMatch(app, /getElementById\("refresh"\)/);
  assert.doesNotMatch(app, /getElementById\("workspace-tools"\)/);
  assert.doesNotMatch(app, /asset-note/);

  // 去掉按钮后由切页、窗口重新聚焦/回到前台和写操作后重新加载接力刷新。
  assert.match(app, /autoRefreshCurrentView/);
  assert.match(app, /addEventListener\("visibilitychange"/);
  assert.match(app, /addEventListener\("focus"/);
  assert.match(app, /showView\(currentView\)/);
  // 长赢份数有未保存改动（保存条可见）时跳过自动刷新，避免冲掉内存里的改动。
  const autoRefresh = app.match(/function autoRefreshCurrentView\(\) \{([\s\S]*?)\n\}/)?.[1] || "";
  assert.match(autoRefresh, /getElementById\("plan-savebar"\)/);
  assert.match(autoRefresh, /saveBar && !saveBar\.hidden/);

  assert.doesNotMatch(html, /<p class="page-sub">在现有且慢持仓上/);
  assert.doesNotMatch(html, /<p class="page-sub">列出长赢品种跟踪/);
  assert.match(html, /<h1 title="在现有且慢持仓上/);
  assert.match(html, /<h1 title="列出长赢品种跟踪/);
  assert.doesNotMatch(html, /id="plan-items-sub"/);
  assert.doesNotMatch(html, /点位、涨跌、近5年历史位置/);
  // 长赢份数、指数、用途、收支和设置里的说明都统一收进默认折叠的 page-notes。
  assert.equal((html.match(/<details class="efund-details page-notes">/g) || []).length, 6);
  assert.match(html, /id="index-narrow-sort-key"/);
  assert.match(html, /id="index-narrow-sort-dir"/);

  for (const label of ["当前持仓", "目标份数", "且慢份数", "外部", "合计", "差额"]) {
    assert.match(plansView, new RegExp(`dataset\\.label = "${label}"`), `缺少字段标签：${label}`);
  }
  assert.match(ruleIn(css, ".page-notes"), /margin-top:/);
});
