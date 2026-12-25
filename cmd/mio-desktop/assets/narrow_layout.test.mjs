import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const css = readFileSync(new URL("./style.css", import.meta.url), "utf8");
const html = readFileSync(new URL("./index.html", import.meta.url), "utf8");
const app = readFileSync(new URL("./app.js", import.meta.url), "utf8");
const cashFlows = readFileSync(new URL("./cash_flows_view.mjs", import.meta.url), "utf8");
const grants = readFileSync(new URL("./grants_view.mjs", import.meta.url), "utf8");
const content = readFileSync(new URL("./content_view.mjs", import.meta.url), "utf8");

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
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/g, "\\$&").replace(/\s+/g, "\\s+");
  const match = block.match(new RegExp(`(?:^|\\n)\\s*${escaped}\\s*\\{([^}]*)\\}`, "m"));
  assert.ok(match, `找不到规则：${selector}`);
  return match[1];
}

const narrow = mediaBlock(css, "(max-width: 1240px), (max-height: 760px)");

test("shared narrow layout folds page headings, notes and dialog scrolling", () => {
  const head = ruleIn(narrow, ".page-head");
  assert.match(head, /align-items:\s*flex-start;/);
  assert.match(head, /flex-wrap:\s*wrap;/);
  assert.match(head, /margin-bottom:\s*var\(--space-2\);/);
  assert.match(ruleIn(narrow, ".page-head .eyebrow"), /display:\s*none;/);
  assert.match(ruleIn(narrow, ".page-head .page-sub"), /display:\s*none;/);

  const dialog = ruleIn(narrow, "dialog.panel");
  assert.match(dialog, /max-width:\s*calc\(100vw - var\(--space-5\)\);/);
  assert.match(dialog, /max-height:\s*calc\(100dvh - var\(--space-5\)\);/);
  assert.match(dialog, /margin:\s*auto;/);
  assert.match(dialog, /overflow:\s*auto;/);
  // 视图里的 .panel + .panel 会把弹窗顶到顶部，窄屏显式居中。
  assert.match(narrow, /#purposes-view #purpose-accounts-dialog[\s\S]*margin:\s*auto;/);

  // 弹窗内部不再套一层矮滚动区，整个弹窗统一滚动。
  const changeBody = ruleIn(narrow, "#change-dialog .change-body");
  assert.match(changeBody, /max-height:\s*none;/);
  assert.match(changeBody, /overflow:\s*visible;/);
  assert.match(ruleIn(narrow, ".purpose-dialog-body"), /max-height:\s*none;/);
  assert.match(ruleIn(narrow, ".purpose-account-list"), /overflow:\s*visible;/);
});

test("overview accounts and purposes tables become cards with field labels", () => {
  assert.match(ruleIn(narrow, "#overview-view .overview-accounts-table"), /display:\s*block;/);
  assert.match(ruleIn(narrow, "#overview-view .overview-accounts-table thead"), /display:\s*none;/);
  const card = ruleIn(narrow, "#overview-view .overview-accounts-table tr[data-account-row]");
  assert.match(card, /display:\s*grid;/);
  assert.match(card, /"name value"/);
  assert.match(card, /"share date"/);
  assert.match(card, /"action action"/);
  assert.match(ruleIn(narrow, "#overview-view .overview-accounts-table td[data-label]::before"), /content:\s*attr\(data-label\);/);
  assert.match(ruleIn(narrow, "#overview-view .overview-accounts-table tr.sub"), /display:\s*block;/);
  for (const label of ["金额", "占总资产", "余额日期"]) {
    assert.match(app, new RegExp(`dataset\\.label = "${label}"`), `总览账户卡片缺少字段：${label}`);
  }

  assert.match(ruleIn(narrow, ".purposes-table"), /display:\s*block;/);
  assert.match(ruleIn(narrow, ".purposes-table thead"), /display:\s*none;/);
  const purposeRow = ruleIn(narrow, ".purposes-table tbody tr");
  assert.match(purposeRow, /display:\s*grid;/);
  assert.match(purposeRow, /"name total"/);
  assert.match(purposeRow, /"goal progress"/);
  assert.match(purposeRow, /"actions actions"/);
  assert.match(ruleIn(narrow, ".purposes-table td[data-label]::before"), /content:\s*attr\(data-label\);/);
  assert.match(narrow, /\.purposes-table tbody tr:not\(:has\(\.purpose-progress\)\)/);
  for (const label of ["当前合计", "目标金额", "完成进度"]) {
    assert.match(app, new RegExp(`dataset\\.label = "${label}"`), `用途卡片缺少字段：${label}`);
  }
});

test("cash flow tables become compact cards and keep edit/delete controls", () => {
  assert.match(ruleIn(narrow, "#cash-flows-view .cash-flow-month-table,\n  #cash-flows-view .cash-flow-table"), /display:\s*block;/);
  assert.match(ruleIn(narrow, "#cash-flows-view .cash-flow-month-table thead,\n  #cash-flows-view .cash-flow-table thead"), /display:\s*none;/);
  const monthRow = ruleIn(narrow, "#cash-flows-view .cash-flow-month-table tbody tr");
  assert.match(monthRow, /display:\s*grid;/);
  assert.match(monthRow, /"month month entries entries"/);
  assert.match(monthRow, /"income expense net transfer"/);

  const detailRow = ruleIn(narrow, "#cash-flows-view .cash-flow-table tbody tr");
  assert.match(detailRow, /display:\s*grid;/);
  assert.match(detailRow, /"month direction member member amount actions"/);
  assert.match(detailRow, /"category category note note note note"/);
  assert.match(ruleIn(narrow, "#cash-flows-view .cash-flow-table td[data-label]::before"), /content:\s*attr\(data-label\) "：";/);
  assert.match(ruleIn(narrow, "#cash-flows-view .cash-flow-table td.cash-flow-note"), /max-width:\s*none;/);
  assert.match(ruleIn(narrow, "#cash-flows-view .cash-flow-table td.cash-flow-actions"), /display:\s*flex;/);
  for (const label of ["月份", "收入", "支出", "结余", "内部转账", "成员", "方向", "类别", "金额", "备注"]) {
    assert.match(cashFlows, new RegExp(`dataset\\.label = "${label}"`), `收支卡片缺少字段：${label}`);
  }
});

test("accounts, grants, efund holdings, loan schedule and content adapt in narrow windows", () => {
  const manageRow = ruleIn(narrow, "#accounts-view .manage-row");
  assert.match(manageRow, /grid-template-areas:/);
  assert.match(manageRow, /"grip main amount"/);
  assert.match(manageRow, /"\. tags edit"/);
  assert.match(ruleIn(narrow, "#accounts-view .manage-toolbar .hint"), /display:\s*none;/);

  assert.match(narrow, /#accounts-view #transfer-dialog[\s\S]*margin:\s*auto;/);
  assert.match(ruleIn(narrow, "#accounts-view .transfers-table"), /display:\s*block;/);
  assert.match(ruleIn(narrow, "#accounts-view .transfers-table thead"), /display:\s*none;/);
  const transferRow = ruleIn(narrow, "#accounts-view .transfers-table tbody tr");
  assert.match(transferRow, /display:\s*grid;/);
  assert.match(transferRow, /"route route"/);
  assert.match(transferRow, /"date amount"/);
  assert.match(transferRow, /"status action"/);
  assert.match(transferRow, /"note note"/);
  assert.match(ruleIn(narrow, "#accounts-view .transfers-table td[data-label]::before"), /content:\s*attr\(data-label\);/);
  for (const label of ["日期", "转出 → 转入", "金额", "状态", "备注", "操作"]) {
    assert.match(app, new RegExp(`dataset\\.label = "${label}"`), `内部转账卡片缺少字段：${label}`);
  }

  assert.match(ruleIn(narrow, ".grant-table-wrap"), /overflow:\s*visible;/);
  assert.match(ruleIn(narrow, "#settings-view .grant-table"), /display:\s*block;/);
  assert.match(ruleIn(narrow, "#settings-view .grant-table thead"), /display:\s*none;/);
  const grantRow = ruleIn(narrow, "#settings-view .grant-table tr");
  assert.match(grantRow, /display:\s*grid;/);
  assert.match(grantRow, /"name name"/);
  assert.match(grantRow, /"kind status"/);
  assert.match(grantRow, /"created seen"/);
  assert.match(grantRow, /"actions actions"/);
  assert.match(ruleIn(narrow, "#settings-view .grant-table td[data-label]::before"), /content:\s*attr\(data-label\);/);
  for (const label of ["名称", "客户端", "创建时间", "最近连接", "状态"]) {
    assert.match(grants, new RegExp(`dataset\\.label = "${label}"`), `授权卡片缺少字段：${label}`);
  }

  assert.match(ruleIn(narrow, "#efund-view .efund-holdings"), /display:\s*block;/);
  assert.match(ruleIn(narrow, "#efund-view .efund-holdings thead"), /display:\s*none;/);
  const holdingRow = ruleIn(narrow, "#efund-view .efund-holdings tr");
  assert.match(holdingRow, /display:\s*grid;/);
  assert.match(holdingRow, /repeat\(3, minmax\(0, 1fr\)\);/);
  assert.match(ruleIn(narrow, "#efund-view .efund-holdings td:first-child"), /grid-column:\s*1 \/ -1;/);
  assert.match(ruleIn(narrow, "#efund-view .efund-holdings td[data-label]::before"), /content:\s*attr\(data-label\);/);

  assert.match(ruleIn(narrow, "#loan-view .form-grid"), /grid-template-columns:\s*minmax\(0, 1fr\);/);
  assert.match(ruleIn(narrow, "#loan-view .loan-head p"), /display:\s*none;/);
  const schedule = ruleIn(narrow, "#loan-view .schedule-scroll");
  assert.match(schedule, /max-height:\s*none;/);
  assert.match(schedule, /overflow:\s*visible;/);
  assert.match(ruleIn(narrow, "#loan-view .schedule-table th"), /position:\s*static;/);
  assert.match(app, /title="逐期重算与银行对账 · 金额单位：元"/);

  assert.match(ruleIn(narrow, ".content-diff pre"), /max-height:\s*none;/);
  assert.match(ruleIn(narrow, ".content-diff pre"), /overflow:\s*visible;/);
});

test("recurring plans and runs become cards with field labels in narrow windows", () => {
  assert.match(narrow, /#accounts-view #recurring-dialog[\s\S]*margin:\s*auto;/);
  assert.match(narrow, /#accounts-view #recurring-confirm-dialog[\s\S]*margin:\s*auto;/);
  assert.match(ruleIn(narrow, "#accounts-view .recurring-table,\n  #accounts-view .recurring-runs-table"), /display:\s*block;/);
  assert.match(ruleIn(narrow, "#accounts-view .recurring-table thead,\n  #accounts-view .recurring-runs-table thead"), /display:\s*none;/);
  const planRow = ruleIn(narrow, "#accounts-view .recurring-table tbody tr");
  assert.match(planRow, /display:\s*grid;/);
  assert.match(planRow, /"name toggle"/);
  assert.match(planRow, /"route route"/);
  assert.match(planRow, /"type amount"/);
  assert.match(planRow, /"day start"/);
  assert.match(planRow, /"action action"/);
  const runRow = ruleIn(narrow, "#accounts-view .recurring-runs-table tbody tr");
  assert.match(runRow, /display:\s*grid;/);
  assert.match(runRow, /"month status"/);
  assert.match(runRow, /"plan plan"/);
  assert.match(runRow, /"date amount"/);
  assert.match(runRow, /"action action"/);
  assert.match(ruleIn(narrow, "#accounts-view .recurring-table td[data-label]::before,\n  #accounts-view .recurring-runs-table td[data-label]::before"), /content:\s*attr\(data-label\);/);
  for (const label of ["名称", "类型", "转出 → 转入", "金额", "每月", "起始月", "启用", "操作"]) {
    assert.match(app, new RegExp(`recurringCell\\(\"${label}\"`), `周期计划卡片缺少字段：${label}`);
  }
  for (const label of ["月份", "计划", "状态", "日期"]) {
    assert.match(app, new RegExp(`recurringCell\\(\"${label}\"`), `周期执行卡片缺少字段：${label}`);
  }
  assert.match(app, /recurringCell\("操作"/);
  assert.match(app, /recurringCell\("金额"/);
});

test("page explanations fold into h1 titles and collapsed notes", () => {
  for (const title of [
    "按最新已确认快照汇总",
    "按月记录家庭收入和支出",
    "核对待处理的改动，确认后生效。",
    "读取基金E账户导出文件",
    "按资产类型分组。",
    "管理本机的功能模块、文库和 MCP 服务。",
  ]) {
    assert.ok(html.includes(title), `页头说明没有收进标题：${title}`);
  }
  assert.equal((html.match(/<p class="page-sub">/g) || []).length, 0);
  assert.doesNotMatch(html, /id="content-sub"/);
  assert.match(content, /title\.setAttribute\("title", sub\)/);

  for (const removed of [
    "收入、支出、结余与内部转账分开统计",
    "钱花在哪、收入从哪来",
    "按月份倒序，同一月份按日期和录入时间倒序",
    "同屏逐条处理",
  ]) {
    assert.ok(!html.includes(removed), `窄屏精简后不应再直接显示：${removed}`);
  }

  const notes = html.match(/<details class="efund-details page-notes">/g) || [];
  assert.equal(notes.length, 6);
  assert.match(html, /<details class="efund-details page-notes">\s*<summary>说明<\/summary>\s*<p class="hint">点每行的「账户」可直接改所属用途/);
  assert.match(html, /<details class="efund-details page-notes">\s*<summary>说明<\/summary>\s*<p class="hint">金额以整数「分」保存/);
  assert.match(html, /<details class="efund-details page-notes">\s*<summary>说明<\/summary>\s*<p class="hint">备份会写出一份可直接恢复的完整数据库/);
  assert.match(html, /<details class="efund-details page-notes">\s*<summary>说明<\/summary>\s*<p class="hint">每个 Agent 使用一枚独立 token/);
});
