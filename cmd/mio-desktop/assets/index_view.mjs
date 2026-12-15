import {
  DEFAULT_INDEX_SORT, formatIndexNumber, indexBoardEmpty, indexBoardMeta, indexChange,
  indexDrawdown, indexFromLow, indexHistoryCoverage, indexHoldingTotal, indexHoldingsLabel,
  indexLowZone, indexPercentile, indexSortHeaders, indexTargetLabel, indexTargetTotal,
  nextIndexSort, normalizeIndexSort, sortIndexRows,
} from "./index_board.mjs";

const node = (tag, className = "", textContent = undefined) => {
  const element = document.createElement(tag);
  if (className) element.className = className;
  if (textContent !== undefined) element.textContent = textContent;
  return element;
};

function numCell(value, extra = "") {
  const cell = node("td", `num ${extra}`.trim());
  cell.textContent = value;
  return cell;
}

// 百分位进度条：宽度就是百分位本身，颜色沿用 .shbar 的金色。
function percentileCell(value) {
  const cell = node("td", "num index-percentile-cell");
  const percentile = indexPercentile(value);
  if (percentile.value == null) {
    cell.textContent = percentile.label;
    return cell;
  }
  const label = node("span", "index-percentile-label", percentile.label);
  const bar = node("span", "index-percentile-bar");
  const fill = node("i");
  fill.style.width = `${percentile.width}%`;
  bar.append(fill);
  cell.append(label, bar);
  return cell;
}

function lowPointCell(stats) {
  const cell = node("td", "num index-low-cell");
  if (!stats || stats.low_5y == null) {
    cell.classList.add("muted");
    cell.textContent = "暂无数据";
    return cell;
  }
  cell.append(node("span", "index-low-value", formatIndexNumber(stats.low_5y)));
  cell.append(node("span", "hint", indexFromLow(stats.from_low_pct)));
  const coverage = indexHistoryCoverage(stats);
  if (coverage) cell.append(node("span", "hint", coverage));
  const zone = indexLowZone(stats);
  if (zone) cell.append(node("span", "index-low-tag", zone));
  return cell;
}

function historyCells(row) {
  const stats = row.history_stats || null;
  const drawdown = indexDrawdown(stats?.drawdown_pct);
  const drawdownCell = numCell(drawdown.text, drawdown.value == null ? "muted" : "");
  return [
    drawdownCell,
    percentileCell(stats?.range_position_pct),
    lowPointCell(stats),
  ];
}

function quoteCells(row) {
  const quote = row.quote || null;
  const change = indexChange(quote?.change_pct);
  const changeCell = node("td", `num index-change ${change.className || "muted"}`.trim());
  changeCell.textContent = change.text;
  return [
    numCell(quote ? formatIndexNumber(quote.close) : "暂无数据", quote?.close == null ? "muted" : ""),
    changeCell,
    ...historyCells(row),
    numCell(quote ? formatIndexNumber(quote.pe_ttm) : "暂无数据", quote?.pe_ttm == null ? "muted" : ""),
    numCell(quote ? formatIndexNumber(quote.pb) : "暂无数据", quote?.pb == null ? "muted" : ""),
    percentileCell(quote?.pe_percentile_3y),
  ];
}

function targetCell(row) {
  const cell = node("td", "index-target-cell");
  cell.append(node("strong", "num", indexTargetTotal(row)));
  const detail = indexTargetLabel(row);
  if (detail) cell.append(node("span", "hint", detail));
  return cell;
}

function holdingCell(row) {
  const cell = node("td", "index-holding-cell");
  cell.append(node("strong", "num", indexHoldingTotal(row)));
  const detail = indexHoldingsLabel(row);
  if (detail && detail !== "未持有") cell.append(node("span", "hint", detail));
  return cell;
}

function renderSortHeaders(nodes, sort) {
  const headers = indexSortHeaders(sort);
  for (const header of nodes.sortHeaders || []) {
    const state = headers[header.key];
    if (!state) continue;
    if (header.th) header.th.setAttribute("aria-sort", state.ariaSort);
    if (header.button) {
      header.button.setAttribute("aria-label", state.ariaLabel);
      header.button.classList.toggle("is-active", state.active);
    }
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
  nodes.rows.replaceChildren();
  for (const row of rows) {
    const tr = node("tr");
    const nameCell = node("td", "l index-name-cell");
    const nameLine = node("div", "index-name-line");
    nameLine.append(node("strong", "", row.index_name));
    if (row.index_code) nameLine.append(node("span", "index-code", row.index_code));
    nameCell.append(nameLine);
    const tracked = (row.holdings || []).length;
    nameCell.append(node("span", "hint", tracked ? `${tracked} 个计划在跟踪` : "计划里暂无持有"));
    tr.append(nameCell, ...quoteCells(row), targetCell(row), holdingCell(row));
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
    sortHeaders: [...document.querySelectorAll("#indexes-view th[data-sort-header]")].map(th => ({
      key: th.dataset.sortHeader,
      th,
      button: th.querySelector(".index-sort-button"),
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
