import {
  DEFAULT_INDEX_SORT, INDEX_MISSING_TEXT, INDEX_NO_QUOTE_LABEL, INDEX_NO_QUOTE_TITLE, formatIndexNumber,
  indexBoardEmpty, indexBoardMeta, indexBoardUnindexed, indexChange, indexDrawdown, indexFromLow,
  indexHistoryCoverage, indexHistoryCoverageTag, indexHoldingTotal, indexLowZone, indexMissingTitle,
  indexNumberMissing, indexPercentile, indexPlanBreakdown, indexRowHasQuote, indexSortHeaders,
  indexTargetTotal, indexTotalIsZero, nextIndexSort, normalizeIndexSort, sortIndexRows,
} from "./index_board.mjs";

const node = (tag, className = "", textContent = undefined) => {
  const element = document.createElement(tag);
  if (className) element.className = className;
  if (textContent !== undefined) element.textContent = textContent;
  return element;
};

// 缺数据的单元格统一用「—」：视觉克制，title 和 aria-label 保留完整说明。
function missingCell(className = "", title = "暂无数据") {
  const cell = node("td", `num muted ${className}`.trim(), INDEX_MISSING_TEXT);
  cell.setAttribute("title", title);
  cell.setAttribute("aria-label", title);
  return cell;
}

function numCell(value, extra = "") {
  const cell = node("td", `num ${extra}`.trim());
  cell.textContent = value;
  return cell;
}

// 百分位进度条：宽度就是百分位本身，颜色沿用 .shbar 的金色。
function percentileCell(value, missingTitle) {
  const percentile = indexPercentile(value);
  if (percentile.value == null) return missingCell("index-percentile-cell", missingTitle);
  const cell = node("td", "num index-percentile-cell");
  cell.append(node("span", "index-percentile-label", percentile.label));
  const bar = node("span", "index-percentile-bar");
  const fill = node("i");
  fill.style.width = `${percentile.width}%`;
  bar.append(fill);
  cell.append(bar);
  return cell;
}

// 低点单元格两行：最低点位 +「低点区域」标签；距低点涨幅与覆盖年数。
function lowPointCell(stats, missingTitle) {
  if (!stats || stats.low_5y == null) return missingCell("index-low-cell", missingTitle);
  const cell = node("td", "num index-low-cell");
  const head = node("div", "index-low-head");
  head.append(node("span", "index-low-value", formatIndexNumber(stats.low_5y)));
  const zone = indexLowZone(stats);
  if (zone) head.append(node("span", "index-low-tag", zone));
  const coverageTag = indexHistoryCoverageTag(stats);
  if (coverageTag) {
    const tag = node("span", "index-coverage-tag", coverageTag);
    tag.setAttribute("title", indexHistoryCoverage(stats));
    head.append(tag);
  }
  cell.append(head);
  cell.append(node("span", "hint", indexFromLow(stats.from_low_pct)));
  return cell;
}

function quoteCells(row) {
  const quote = row.quote || null;
  const missingTitle = indexMissingTitle(row, "quote");
  const close = indexNumberMissing(quote?.close)
    ? missingCell("index-close-cell", missingTitle)
    : numCell(formatIndexNumber(quote.close), "index-close-cell");
  const change = indexChange(quote?.change_pct);
  const changeCell = change.kind === "none"
    ? missingCell("index-change", missingTitle)
    : node("td", `num index-change ${change.className}`.trim(), change.text);
  return [close, changeCell];
}

function valuationCells(row) {
  const quote = row.quote || null;
  const missingTitle = indexMissingTitle(row, "quote");
  return [
    indexNumberMissing(quote?.pe_ttm)
      ? missingCell("index-pe-cell", missingTitle)
      : numCell(formatIndexNumber(quote.pe_ttm), "index-pe-cell"),
    indexNumberMissing(quote?.pb)
      ? missingCell("index-pb-cell", missingTitle)
      : numCell(formatIndexNumber(quote.pb), "index-pb-cell"),
    percentileCell(quote?.pe_percentile_3y, missingTitle),
  ];
}

function historyCells(row) {
  const stats = row.history_stats || null;
  const missingTitle = indexMissingTitle(row, "history");
  const drawdown = indexDrawdown(stats?.drawdown_pct);
  const drawdownCell = drawdown.value == null
    ? missingCell("index-drawdown-cell", missingTitle)
    : numCell(drawdown.text, "index-drawdown-cell");
  return [drawdownCell, percentileCell(stats?.range_position_pct, missingTitle), lowPointCell(stats, missingTitle)];
}

// 合计份数粗体放在第一行；明细每个非 0 计划一行、不换行。合计为 0 时只留灰色「0 份」。
function planCell(row, total, field, className) {
  const cell = node("td", `num ${className}`.trim());
  const zero = indexTotalIsZero(total);
  cell.append(node("strong", zero ? "index-plan-total is-zero" : "index-plan-total", total));
  if (!zero) {
    const breakdown = indexPlanBreakdown(row, field);
    if (breakdown.length) {
      const list = node("span", "index-plan-list");
      for (const item of breakdown) {
        const line = node("span", "index-plan-line");
        line.setAttribute("title", `${item.name} ${item.units} 份`);
        line.append(node("span", "index-plan-name", item.name));
        line.append(node("span", "index-plan-units", `${item.units} 份`));
        list.append(line);
      }
      cell.append(list);
    }
  }
  return cell;
}

function nameCell(row) {
  const cell = node("td", "l index-name-cell");
  const nameLine = node("div", "index-name-line");
  const nameText = node("strong", "index-name-text", row.index_name);
  nameText.setAttribute("title", row.index_name);
  nameLine.append(nameText);
  cell.append(nameLine);
  const meta = node("div", "index-name-meta");
  if (!indexRowHasQuote(row)) {
    const tag = node("span", "index-no-quote-tag", INDEX_NO_QUOTE_LABEL);
    tag.setAttribute("title", INDEX_NO_QUOTE_TITLE);
    tag.setAttribute("aria-label", INDEX_NO_QUOTE_TITLE);
    meta.append(tag);
  }
  if (row.index_code) meta.append(node("span", "index-code", row.index_code));
  const tracked = (row.holdings || []).length;
  meta.append(node("span", "index-tracked", tracked ? `${tracked} 个计划在跟踪` : "计划里暂无持有"));
  cell.append(meta);
  return cell;
}

// 未设指数的品种不进排序表，只在表下单独对账；没有这些品种时整块收起。
function renderUnindexed(nodes, board) {
  const container = nodes.unindexed;
  if (!container) return;
  const block = indexBoardUnindexed(board);
  if (!block) {
    container.hidden = true;
    if (nodes.unindexedTitle) nodes.unindexedTitle.textContent = "";
    if (nodes.unindexedTotals) nodes.unindexedTotals.textContent = "";
    if (nodes.unindexedPlans) nodes.unindexedPlans.replaceChildren();
    if (nodes.unindexedCompare) nodes.unindexedCompare.textContent = "";
    return;
  }
  container.hidden = false;
  if (nodes.unindexedTitle) nodes.unindexedTitle.textContent = block.title;
  if (nodes.unindexedTotals) nodes.unindexedTotals.textContent = block.totals;
  if (nodes.unindexedPlans) {
    nodes.unindexedPlans.replaceChildren(...block.plans.map(plan => {
      const item = node("span", "index-unindexed-plan", plan.text);
      item.setAttribute("title", plan.title);
      return item;
    }));
  }
  if (nodes.unindexedCompare) nodes.unindexedCompare.textContent = block.compare;
}

function renderSortHeaders(nodes, sort) {
  const headers = indexSortHeaders(sort);
  for (const header of nodes.sortHeaders || []) {
    const state = headers[header.key];
    if (!state) continue;
    if (header.th) header.th.setAttribute("aria-sort", state.ariaSort);
    if (header.button) {
      header.button.setAttribute("aria-label", state.ariaLabel);
      header.button.setAttribute("title", state.title);
      header.button.classList.toggle("is-active", state.active);
    }
    if (header.label) header.label.textContent = state.short;
    if (header.mark) header.mark.textContent = state.indicator;
  }
}

export function renderIndexBoard(board, nodes, sort = DEFAULT_INDEX_SORT) {
  const current = normalizeIndexSort(sort);
  const allRows = board?.rows || [];
  const rows = sortIndexRows(allRows, current);
  renderSortHeaders(nodes, current);
  nodes.meta.textContent = indexBoardMeta(board);
  nodes.empty.hidden = allRows.length > 0;
  nodes.body.hidden = allRows.length === 0;
  const empty = indexBoardEmpty(board);
  if (empty) {
    nodes.emptyTitle.textContent = empty.title;
    nodes.emptyHint.textContent = empty.hint;
  }
  renderUnindexed(nodes, board);
  nodes.rows.replaceChildren();
  for (const row of rows) {
    // 整行没有行情时弱化，但仍然保留这一行。
    const tr = node("tr", indexRowHasQuote(row) ? "" : "index-row-no-quote");
    tr.append(
      nameCell(row),
      ...quoteCells(row),
      ...valuationCells(row),
      ...historyCells(row),
      planCell(row, indexTargetTotal(row), "target_units", "index-target-cell"),
      planCell(row, indexHoldingTotal(row), "total_units", "index-holding-cell"),
    );
    nodes.rows.append(tr);
  }
}

export function indexNodeIDs() {
  const byID = id => document.getElementById(id);
  return {
    meta: byID("index-meta"),
    empty: byID("index-empty"),
    emptyTitle: byID("index-empty-title"),
    emptyHint: byID("index-empty-hint"),
    body: byID("index-body"),
    rows: byID("index-rows"),
    unindexed: byID("index-unindexed"),
    unindexedTitle: byID("index-unindexed-title"),
    unindexedTotals: byID("index-unindexed-totals"),
    unindexedPlans: byID("index-unindexed-plans"),
    unindexedCompare: byID("index-unindexed-compare"),
    sortHeaders: [...document.querySelectorAll("#indexes-view th[data-sort-header]")].map(th => ({
      key: th.dataset.sortHeader,
      th,
      button: th.querySelector(".index-sort-button"),
      label: th.querySelector(".index-sort-label"),
      mark: th.querySelector(".index-sort-mark"),
    })),
  };
}

// 页面是只读的，刷新就是重新拉一次看板；当前排序方式在多次刷新之间保留。
export function bindIndexBoard(nodes, call, showStatus, errorText) {
  let board = null;
  let sort = DEFAULT_INDEX_SORT;
  const render = () => renderIndexBoard(board, nodes, sort);
  for (const header of nodes.sortHeaders || []) {
    if (!header.button) continue;
    header.button.addEventListener("click", () => {
      sort = nextIndexSort(sort, header.key);
      if (board) render();
    });
  }
  return async () => {
    try {
      board = await call("PlanService.IndexBoard");
      render();
    } catch (error) {
      showStatus(errorText(error), "error");
    }
  };
}
