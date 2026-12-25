if (window.location.protocol === "wails:" || window.location.hostname === "wails.localhost") {
  await import("/wails/runtime.js");
}
import { accountDetailChanges, accountEditValues, amountCents, defaultAccountType, defaultAccountOwner, accountOwnerNote, accountPortfolioView } from "./account_form.mjs";
import { canUndoTransfer, transferAccountOptions, transferDateRange, transferFormRequest, transferRoute, transferStatusClass, transferStatusLabel, transferStatusTitle, transferSuccessMessage, transferUndoText } from "./transfers.mjs";
import { canSkipRecurringMonth, canUndoRecurringRun, currentMonth, recurringDeleteText, recurringFormRequest, recurringFormValues, recurringKindLabel, recurringPlanRoute, recurringRunStatusClass, recurringRunStatusLabel, recurringRunStatusTitle, recurringSchedule, recurringSkipText, recurringUndoText } from "./recurring.mjs";
import { overviewEmptyText, overviewScopeTabs, memberBreakdownRows, memberBreakdownVisible, resolveOverviewScope } from "./overview_scope.mjs";
import { accountScopeEmptyText, accountScopeTabs, filterAccountTree, filterOverviewAccounts, resolveAccountScope } from "./account_scope.mjs";
import { showLoanAction, accountGroupID, accountGroups, accountRows, allocationTotals, movedAccountOrder, hiddenZeroAccounts } from "./account_tree.mjs";
import { ASSET_CLASS_COLORS, assetClassPercent, assetClassSlices, donutSlicePath, selectedAssetClass, selectedAssetClassData } from "./asset_classes.mjs";
import { groupState, importSummary, mergeResults, portfolioChoices, priorImportUndo, targetState } from "./efund_flow.mjs";
import { accountPnl, itemPnl, quantityLabel } from "./holdings_pnl.mjs";
import { daysBetween, staleAccounts, DEFAULT_STALE_AFTER_DAYS } from "./stale.mjs";
import { changeAccountRows, periodText, topMovers, netChangeSummary, historyDates, defaultChangeRange, normalizeChangeRange, onboardingExplanation, onboardingPoints, transferPoints, explanationTotals, transferCents, transferDirection } from "./change_explain.mjs";
import { applyUpDownColors, directionClass, normalizeUpDownColors } from "./direction.mjs";

import { PURPOSE_ACCOUNTS_EMPTY, accountPurposeValue, purposeAccounts, purposeAssignBody, purposeAssignButtonLabel, purposeAssignOptions, purposeAssignedText, purposeAssignment, purposeChangeText, purposeDefinition, purposeDialogTitle, purposeProgressBar, yuanToCents } from "./purposes.mjs";
import { availableView, contentViews } from "./content.mjs";
import { renderContentPending } from "./content_pending.mjs";
import { bindContent } from "./content_view.mjs";
import { bindDataBackup } from "./data_backup.mjs";
import { bindMCPSettings } from "./mcp_settings.mjs";
import { bindGrants, grantNodeIDs } from "./grants_view.mjs";
import { bindPlans, planNodeIDs } from "./plans_view.mjs";
import { bindIndexBoard, indexNodeIDs } from "./index_view.mjs";
import { bindCashFlows, cashFlowNodeIDs } from "./cash_flows_view.mjs";
import { unitsInput } from "./plans.mjs";
import { centsToYuan, prepaymentError, prepaymentFields, readPrepayments } from "./loan_form.mjs";

const settingsView = document.getElementById("settings-view");
const overviewView = document.getElementById("overview-view");
const pendingView = document.getElementById("pending-view");
const loanView = document.getElementById("loan-view");
const efundView = document.getElementById("efund-view");
const accountsView = document.getElementById("accounts-view");
const plansView = document.getElementById("plans-view");
const indexesView = document.getElementById("indexes-view");
const cashFlowsView = document.getElementById("cash-flows-view");
const navLoan = document.getElementById("nav-loan");
const navItems = [...document.querySelectorAll(".nav-item")];
const statusBox = document.getElementById("status");
const overviewEmpty = document.getElementById("overview-empty");
const overviewEmptyTitle = document.getElementById("overview-empty-title");
const overviewEmptyBody = document.getElementById("overview-empty-body");
const overviewScopeHost = document.getElementById("overview-scope");
const overviewBody = document.getElementById("overview-body");
const memberBreakdown = document.getElementById("member-breakdown");
const memberBreakdownBody = document.getElementById("member-breakdown-body");
const manageSort = document.getElementById("manage-sort");
const manageHint = document.getElementById("manage-hint");
const accountSort = document.getElementById("account-sort");
const accountHideZero = document.getElementById("account-hide-zero");
const accountsBody = document.getElementById("accounts");
const chartBox = document.getElementById("chart");
const chartNote = document.getElementById("chart-note");
const allocationBox = document.getElementById("allocation");
const assetClassesBox = document.getElementById("asset-classes");
const accountCount = document.getElementById("account-count");
const staleCount = document.getElementById("stale-count");
const netWorth = document.getElementById("net-worth");
const netAsOf = document.getElementById("net-asof");
const netChange = document.getElementById("net-change");
const changeButton = document.getElementById("change-explain");
const changeClose = document.getElementById("change-close");
const changeDialog = document.getElementById("change-dialog");
const changePeriod = document.getElementById("change-period");
const changeFrom = document.getElementById("change-from");
const changeTo = document.getElementById("change-to");
const changeTotal = document.getElementById("change-total");
const changeTransfer = document.getElementById("change-transfer");
const changeOnboarding = document.getElementById("change-onboarding");
const changeMovers = document.getElementById("change-movers");
const changeAccounts = document.getElementById("change-accounts");
const changeNote = document.getElementById("change-note");
const changeError = document.getElementById("change-error");
const assets = document.getElementById("assets");
const liabilities = document.getElementById("liabilities");
const assetCount = document.getElementById("asset-count");
const liabilityCount = document.getElementById("liability-count");
const nextLoan = document.getElementById("next-loan");
const nextLoanMeta = document.getElementById("next-loan-meta");
const pendingCount = document.getElementById("pending-count");
const list = document.getElementById("list");
const empty = document.getElementById("empty");
const cardTemplate = document.getElementById("card");
const loanHost = document.getElementById("loan-form-host");
const efundFileInput = document.getElementById("efund-file");
const efundFileName = document.getElementById("efund-file-name");
const efundPasswordWrap = document.getElementById("efund-password-wrap");
const efundPassword = document.getElementById("efund-password");
const efundParse = document.getElementById("efund-parse");
const efundResultRoot = document.getElementById("efund-result");
const efundUpload = document.getElementById("efund-upload");
const efundSteps = [...document.querySelectorAll("#efund-steps [data-step]")];
const accountsTree = document.getElementById("accounts-tree");
const transferOpen = document.getElementById("transfer-open");
const transfersTableWrap = document.getElementById("transfers-table-wrap");
const transferRows = document.getElementById("transfer-rows");
const transfersEmpty = document.getElementById("transfers-empty");
const transferDialog = document.getElementById("transfer-dialog");
const transferForm = document.getElementById("transfer-form");
const transferError = document.getElementById("transfer-error");
const transferUndoDialog = document.getElementById("transfer-undo-dialog");
const transferUndoTextEl = document.getElementById("transfer-undo-text");
const transferUndoError = document.getElementById("transfer-undo-error");
const transferUndoOk = document.getElementById("transfer-undo-ok");
const transferUndoCancel = document.getElementById("transfer-undo-cancel");
const recurringOpen = document.getElementById("recurring-open");
const recurringPlanRows = document.getElementById("recurring-plan-rows");
const recurringPlansWrap = document.getElementById("recurring-plans-wrap");
const recurringPlansEmpty = document.getElementById("recurring-plans-empty");
const recurringRunRows = document.getElementById("recurring-run-rows");
const recurringRunsWrap = document.getElementById("recurring-runs-wrap");
const recurringRunsEmpty = document.getElementById("recurring-runs-empty");
const recurringDialog = document.getElementById("recurring-dialog");
const recurringForm = document.getElementById("recurring-form");
const recurringDialogTitle = document.getElementById("recurring-dialog-title");
const recurringDialogSub = document.getElementById("recurring-dialog-sub");
const recurringFromField = document.getElementById("recurring-from-field");
const recurringToLabel = document.getElementById("recurring-to-label");
const recurringError = document.getElementById("recurring-error");
const recurringConfirmDialog = document.getElementById("recurring-confirm-dialog");
const recurringConfirmTitle = document.getElementById("recurring-confirm-title");
const recurringConfirmText = document.getElementById("recurring-confirm-text");
const recurringConfirmError = document.getElementById("recurring-confirm-error");
const recurringConfirmOk = document.getElementById("recurring-confirm-ok");
const recurringConfirmCancel = document.getElementById("recurring-confirm-cancel");
const portfolioCreatePanel = document.getElementById("portfolio-create-panel");
const accountEditPanel = document.getElementById("account-edit-panel");
const accountCreateOpen = document.getElementById("account-create-open");
const portfolioCreateOpen = document.getElementById("portfolio-create-open");
const portfolioCreateForm = document.getElementById("portfolio-create");
const accountEditForm = document.getElementById("account-edit");
const accountEditSelect = document.getElementById("account-edit-select");
const editError = document.getElementById("account-edit-error");
const accountsScopeHost = document.getElementById("accounts-scope");
const familyMembersHost = document.getElementById("family-members");
const familyMembersNote = document.getElementById("family-members-note");
const familyMemberAddForm = document.getElementById("family-member-add");
const familyMemberAddPanel = document.getElementById("family-member-add-panel");
const familyMemberAddError = document.getElementById("family-member-add-error");
const familyMemberError = document.getElementById("family-member-error");
const familyMemberPanel = document.getElementById("family-member-panel");
const familyMemberRenameForm = document.getElementById("family-member-rename");
const familyMemberRenameError = document.getElementById("family-member-rename-error");
const upDownColorsControl = document.getElementById("up-down-colors");

const sourceLabels = { mcp: "Agent 提交", screenshot: "截图", statement: "对账单", manual: "手动", efund_import: "基金E账户" };
const typeLabels = { cash: "现金", fund: "基金", stock: "股票", mixed: "混合", liability: "负债", other: "其他" };
const efundMaxFileBytes = 32 * 1024 * 1024; // Keep in sync with efund.MaxInputBytes.
const principalRuleLabels = { new_schedule: "新月供本金", fixed_payment: "月供不变", old_schedule: "旧月供本金" };
const warningSeverityLabels = { info: "提示", warning: "注意", blocks_write: "将阻止写入" };
const moneyFormat = new Intl.NumberFormat("zh-CN", {
  style: "currency",
  currency: "CNY",
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
});

let currentView = "overview";
let overviewScope = "";
let accountScope = "";
let busy = false;
const expandedAccounts = new Set();
let accountList = [];
let accountLayout;
let lastAssetClasses = { total_cents: 0, classes: [] };
let selectedAssetClassCategory = null;
let savingLayout = false;
let accountDrag = null;
let staleAfterDays = DEFAULT_STALE_AFTER_DAYS;
let loanAccount = null;
let previewSeq = 0;
let previewTimer = 0;
let reconcileValues = new Map();
let reconcileSuggestions = [];
let efundFile = null;
let efundPreview = null;
let efundImportResult = null;
let efundOutcomes = new Map();
let efundBusy = false;
let efundRefreshError = "";
let efundSaveTimer = 0;
let accountTree = null;
let transfers = [];
let recurringPlans = [];
let recurringRuns = [];
let recurringEditing = null;
let recurringResult = null;
let savingRecurring = false;
let recurringToggleBusy = false;
let recurringConfirm = null;
let recurringConfirmResult = null;
let recurringConfirmBusy = false;
let recurringConfirmTriggerID = "";
let archiveArmed = false;
let editTriggerID = "";
let createdAccountID = "";
let openingAmountSubmitted = false;
let purposeSubmitted = false;
let savingEdit = false;
let completedEdit = "";
let statusTimer = 0;
let lastHistory = [];
let upDownColors = "red_up";

async function call(method, ...args) {
  if (!globalThis.wails?.Call?.ByName) {
    throw new Error("Wails 运行时未就绪");
  }
  return globalThis.wails.Call.ByName(`main.${method}`, ...args);
}

function money(cents) {
  return moneyFormat.format(cents / 100);
}

function signedMoney(cents) {
  if (cents === 0) return money(0);
  return `${cents > 0 ? "+" : "-"}${money(Math.abs(cents))}`;
}

function signedPercent(percent) {
  return `${percent > 0 ? "+" : ""}${percent.toFixed(2)}%`;
}

function errorText(error) {
  return error?.message || error?.cause?.message || String(error);
}

function showStatus(text, kind = "ok") {
  clearTimeout(statusTimer);
  statusBox.textContent = text;
  statusBox.className = `status ${kind}`;
  statusBox.hidden = false;
  if (kind !== "error" && kind !== "loading") {
    statusTimer = setTimeout(hideStatus, 4000);
  }
}

function hideStatus() {
  clearTimeout(statusTimer);
  statusTimer = 0;
  statusBox.textContent = "";
  statusBox.hidden = true;
}

let assetPending = 0, contentPending = 0;
function setPendingCount(assetCount = assetPending) {
  assetPending = assetCount;
  const count = (content.settings.assets ? assetCount : 0) + (content.settings.content ? contentPending : 0);
  const contentBadge = document.querySelector("#content-pending-nav .count");
  contentBadge.textContent = String(count);
  contentBadge.hidden = count === 0;
  contentBadge.parentElement.setAttribute("aria-label", count ? `待确认，共 ${count} 项` : "待确认");
  pendingCount.textContent = String(count);
  pendingCount.hidden = count === 0;
  pendingCount.closest("button").setAttribute("aria-label", count ? `待确认，共 ${count} 项` : "待确认");
}

function text(selector, value, root = document) {
  const element = root.querySelector(selector);
  if (element) element.textContent = value;
}

function localToday() {
  const now = new Date();
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}-${String(now.getDate()).padStart(2, "0")}`;
}

/* ---------- overview ---------- */

function renderScopeTabs(overview) {
  const active = overview.scope || "";
  overviewScopeHost.replaceChildren(...overviewScopeTabs(overview.members || []).map((tab) => {
    const button = document.createElement("button");
    button.type = "button";
    button.className = `scope-tab${tab.scope === active ? " on" : ""}`;
    button.dataset.scope = tab.scope;
    button.textContent = tab.label;
    button.setAttribute("aria-pressed", String(tab.scope === active));
    button.addEventListener("click", () => {
      if (overviewScope === tab.scope) return;
      overviewScope = tab.scope;
      selectedAssetClassCategory = null;
      reloadOverview().catch((error) => showStatus(errorText(error), "error"));
    });
    return button;
  }));
}

function renderMemberBreakdown(overview) {
  const visible = (overview.scope || "") === "" && memberBreakdownVisible(overview.members || []);
  memberBreakdown.hidden = !visible;
  memberBreakdownBody.replaceChildren();
  if (!visible) return;
  const head = document.createElement("div");
  head.className = "member-breakdown-head";
  for (const label of ["成员", "净资产", "资产", "负债", "账户"]) {
    const span = document.createElement("span");
    span.textContent = label;
    head.append(span);
  }
  memberBreakdownBody.append(head);
  for (const row of memberBreakdownRows(overview.members || [])) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "member-asset-row";
    button.dataset.scope = row.scope;
    button.setAttribute("aria-label", `查看${row.label}的资产`);
    const name = document.createElement("strong");
    name.textContent = row.label;
    const net = document.createElement("span");
    net.className = "num";
    net.textContent = money(row.net_cents);
    const assetsCell = document.createElement("span");
    assetsCell.className = "num";
    assetsCell.textContent = money(row.assets_cents);
    const liabilitiesCell = document.createElement("span");
    liabilitiesCell.className = `num${row.liabilities_cents > 0 ? " neg" : ""}`;
    liabilitiesCell.textContent = money(row.liabilities_cents);
    const count = document.createElement("span");
    count.className = "num member-account-count";
    count.textContent = String(row.account_count);
    button.append(name, net, assetsCell, liabilitiesCell, count);
    button.addEventListener("click", () => {
      overviewScope = row.scope;
      selectedAssetClassCategory = null;
      reloadOverview().catch((error) => showStatus(errorText(error), "error"));
    });
    memberBreakdownBody.append(button);
  }
}

function renderOverview(overview) {
  overviewScope = overview.scope || "";
  setPendingCount(overview.pending_count);
  renderScopeTabs(overview);
  const emptyText = overviewEmptyText(overviewScope, overview.members || []);
  overviewEmptyTitle.textContent = emptyText.title;
  overviewEmptyBody.textContent = emptyText.body;
  overviewEmpty.hidden = !overview.empty;
  overviewBody.hidden = overview.empty;
  if (overview.empty) {
    staleCount.hidden = true;
    renderMemberBreakdown(overview);
    return;
  }
  renderMemberBreakdown(overview);
  staleAfterDays = overview.stale_after_days || DEFAULT_STALE_AFTER_DAYS;

  includeRealEstate.checked = overview.include_real_estate;
  includeRealEstate.disabled = false;
  netWorth.textContent = money(overview.net_cents);
  netAsOf.textContent = overview.as_of ? `· 截至 ${overview.as_of}` : "";
  assets.textContent = money(overview.assets_cents);
  liabilities.textContent = money(overview.liabilities_cents);
  const assetAccounts = overview.accounts.filter((a) => !a.excluded && a.type !== "liability");
  const liabilityAccounts = overview.accounts.filter((a) => !a.excluded && a.type === "liability");
  assetCount.textContent = `${assetAccounts.length} 个账户`;
  liabilityCount.textContent = `${liabilityAccounts.length} 个账户`;

  const summary = netChangeSummary(overview);
  if (summary == null) {
    netChange.hidden = true;
  } else {
    const percent = summary.percent == null ? "" : `（${signedPercent(summary.percent)}）`;
    const basis = summary.basis === "market" ? "涨跌（不含转入）" : summary.basis === "comparable" ? "同口径" : "";
    let text = `${summary.cents >= 0 ? "▲" : "▼"} ${signedMoney(summary.cents)}${percent}`;
    if (basis) text += ` · ${basis}`;
    text += " · 较上一有数据日期";
    if (summary.transferCents !== 0) {
      text += `；${transferDirection(summary.transferCents)} ${signedMoney(summary.transferCents)}`;
    }
    if (summary.onboardingCents !== 0) {
      text += `；新账户入账 ${signedMoney(summary.onboardingCents)}`;
    }
    netChange.textContent = text;
    netChange.className = `delta num ${directionClass(summary.cents)}`.trim();
    const hints = [];
    if (summary.basis === "market") hints.push("涨跌已剔除转入/转出");
    if (summary.basis === "comparable" || summary.onboardingCents !== 0) hints.push("同口径已剔除当日首次出现快照的新账户入账");
    netChange.title = hints.join("；");
    netChange.hidden = false;
  }
  lastHistory = overview.history || [];
  changeButton.hidden = lastHistory.length < 2;

  const activeLoans = overview.accounts.filter((a) => a.loan?.next_date);
  activeLoans.sort((a, b) => a.loan.next_date.localeCompare(b.loan.next_date));
  if (activeLoans.length > 0) {
    const loan = activeLoans[0].loan;
    nextLoan.textContent = money(loan.next_payment_cents);
    nextLoanMeta.textContent = `${loan.next_date} · 还剩 ${loan.remaining_periods} 期`;
  } else if (overview.accounts.some((a) => a.loan)) {
    nextLoan.textContent = "已还清";
    nextLoanMeta.textContent = "无在还贷款";
  } else {
    nextLoan.textContent = "—";
    nextLoanMeta.textContent = "暂无贷款计划";
  }

  renderAccounts(overview.accounts);
  renderAllocation(overview);
  lastAssetClasses = overview.asset_classes || { total_cents: 0, classes: [] };
  renderAssetClasses();
  renderChart(overview.history);
}

function changeItemLine(item) {
  const row = document.createElement("li");
  row.className = "change-item";
  const head = document.createElement("div");
  head.className = "change-item-head";
  const name = document.createElement("span");
  name.className = "change-item-name";
  name.textContent = item.code ? `${item.name}（${item.code}）` : item.name;
  const amount = document.createElement("span");
  amount.className = `num ${item.changeClass || directionClass(item.changeCents)}`.trim();
  amount.textContent = signedMoney(item.changeCents);
  head.append(name, amount);
  const meta = document.createElement("p");
  meta.className = "change-item-meta";
  const parts = [];
  if (item.quantity !== "—") parts.push(`份额 ${item.quantity}`);
  parts.push(item.statusLabel);
  if (item.flowCents != null) parts.push(`流向 ${signedMoney(item.flowCents)}`);
  if (item.priceEffectCents != null) parts.push(`价格 ${signedMoney(item.priceEffectCents)}`);
  if (item.transferCents !== 0) parts.push(`${transferDirection(item.transferCents)} ${signedMoney(item.transferCents)}`);
  meta.textContent = parts.join(" · ");
  row.append(head, meta);
  return row;
}

function changeAccountBlock(account) {
  const box = document.createElement("section");
  box.className = "change-account";
  const head = document.createElement("div");
  head.className = "change-account-head";
  const name = document.createElement("h3");
  name.textContent = account.name;
  if (account.onboarded) {
    const tag = document.createElement("span");
    tag.className = "tag change-onboarded-tag";
    tag.textContent = "新账户入账";
    tag.title = "该账户在区间内首次出现快照，整笔金额计入新账户入账，不是涨跌";
    name.append(tag);
  }
  const amount = document.createElement("span");
  amount.className = `num ${account.changeClass || directionClass(account.changeCents)}`.trim();
  amount.textContent = signedMoney(account.changeCents);
  head.append(name, amount);
  const split = document.createElement("p");
  split.className = "change-account-split";
  split.textContent = `现金 ${signedMoney(account.cashChangeCents)} · 持仓 ${signedMoney(account.holdingsChangeCents)}`;
  box.append(head, split);
  if (account.transferCents !== 0) {
    const transfer = document.createElement("p");
    transfer.className = "change-account-split";
    transfer.textContent = `${transferDirection(account.transferCents)} ${signedMoney(account.transferCents)} · 涨跌（不含转入）${signedMoney(account.marketChangeCents)}`;
    box.append(transfer);
  }
  if (account.items.length > 0) {
    const items = document.createElement("ul");
    items.className = "change-items";
    for (const item of account.items) items.append(changeItemLine(item));
    box.append(items);
  }
  return box;
}

function renderChangeDialog(explanation) {
  changePeriod.textContent = periodText(explanation);
  const total = explanation.change_cents ?? 0;
  const direction = total > 0 ? "增加" : total < 0 ? "减少" : "不变";
  changeTotal.textContent = `${signedMoney(total)} · ${direction}`;
  changeTotal.className = `change-total num ${directionClass(total)}`.trim();
  const totals = explanationTotals(explanation);
  if (totals.transferCents !== 0) {
    changeTransfer.textContent = `${transferDirection(totals.transferCents)} ${signedMoney(totals.transferCents)} · 涨跌（不含转入）${signedMoney(totals.marketChangeCents)}`;
    changeTransfer.hidden = false;
  } else {
    changeTransfer.textContent = "";
    changeTransfer.hidden = true;
  }
  const onboarding = onboardingExplanation(explanation);
  if (onboarding) {
    changeOnboarding.textContent = `区间内含新账户首次入账 ${signedMoney(onboarding.cents)}，不是涨跌；剔除后同口径变化 ${signedMoney(onboarding.comparableCents)}`;
    changeOnboarding.hidden = false;
  } else {
    changeOnboarding.textContent = "";
    changeOnboarding.hidden = true;
  }
  const movers = topMovers(explanation);
  changeMovers.textContent = movers.length > 0
    ? `主要变动：${movers.map((mover) => `${mover.name} ${signedMoney(mover.changeCents)}`).join("、")}`
    : "没有账户发生变动";
  changeAccounts.replaceChildren(...changeAccountRows(explanation).map(changeAccountBlock));
  changeNote.textContent = explanation.note || "";
  changeError.hidden = true;
}

function fillChangeRange() {
  const dates = historyDates(lastHistory);
  for (const select of [changeFrom, changeTo]) {
    select.replaceChildren(...dates.map((date) => {
      const option = document.createElement("option");
      option.value = date;
      option.textContent = date;
      return option;
    }));
  }
  const range = defaultChangeRange(lastHistory);
  if (!range) return null;
  changeFrom.value = range.from;
  changeTo.value = range.to;
  return range;
}

let changeRequest = 0;
async function explainChangeRange(from, to) {
  const seq = ++changeRequest;
  changePeriod.textContent = "正在计算…";
  changeTotal.textContent = "";
  changeTotal.className = "change-total num";
  changeOnboarding.hidden = true;
  changeOnboarding.textContent = "";
  changeMovers.textContent = "";
  changeAccounts.replaceChildren();
  changeNote.textContent = "";
  changeError.hidden = true;
  try {
    const explanation = await call("ChangeService.Explain", from, to, includeRealEstate.checked, overviewScope);
    if (seq === changeRequest) renderChangeDialog(explanation);
  } catch (error) {
    if (seq !== changeRequest) return;
    changeError.textContent = errorText(error);
    changeError.hidden = false;
  }
}

async function openChangeDialog() {
  if (lastHistory.length < 2) return;
  const range = fillChangeRange();
  if (!range) return;
  changeDialog.showModal();
  changeButton.disabled = true;
  try {
    await explainChangeRange(range.from, range.to);
  } finally {
    changeButton.disabled = false;
  }
}

function onRangeChange() {
  const range = normalizeChangeRange(historyDates(lastHistory), changeFrom.value, changeTo.value);
  if (!range) return;
  changeFrom.value = range.from;
  changeTo.value = range.to;
  explainChangeRange(range.from, range.to);
}

changeFrom.addEventListener("change", onRangeChange);
changeTo.addEventListener("change", onRangeChange);
changeButton.addEventListener("click", openChangeDialog);
changeClose.addEventListener("click", () => changeDialog.close());
changeDialog.addEventListener("click", (event) => {
  if (event.target === changeDialog) changeDialog.close();
});

function cell(row, value, className = "") {
  const td = document.createElement("td");
  if (className) td.className = className;
  if (value instanceof Node) td.append(value);
  else td.textContent = value;
  return td;
}

function loanGroup(label, value, strong = true) {
  const span = document.createElement("span");
  span.append(document.createTextNode(`${label} `));
  const em = document.createElement(strong ? "em" : "span");
  em.textContent = value;
  if (strong) em.className = "num";
  span.append(em);
  return span;
}

function syncAccountSort() {
  accountSort.value = accountLayout.mode;
  accountSort.disabled = savingLayout;
  accountHideZero.checked = Boolean(accountLayout.hide_zero);
  accountHideZero.disabled = savingLayout;
  for (const button of manageSort.querySelectorAll("button")) {
    const selected = button.dataset.seg === accountLayout.mode;
    button.classList.toggle("on", selected);
    button.setAttribute("aria-pressed", String(selected));
    button.disabled = savingLayout;
  }
}

async function updateAccountLayout(changes, focusSelector) {
  if (savingLayout) return;
  const origin = currentView;
  savingLayout = true;
  syncAccountSort();
  try {
    accountLayout = await call("PreferencesService.UpdateAccountLayout", changes);
    if (currentView === "accounts" && accountTree) renderAccountTree(scopedAccountTree(accountTree));
    if (currentView === "overview") renderAccounts(accountList);
    const root = origin === "accounts" ? accountsView : overviewView;
    const control = currentView === origin && focusSelector ? root.querySelector(focusSelector) : null;
    if (control?.disabled) control.parentElement.querySelector("[data-move]:enabled")?.focus();
    else control?.focus();
  } catch (error) {
    showStatus(`账户显示设置未保存：${errorText(error)}`, "error");
  } finally {
    savingLayout = false;
    syncAccountSort();
    if (changes.mode && currentView === origin) {
      if (origin === "accounts") manageSort.querySelector('[aria-pressed="true"]').focus();
      else accountSort.focus();
    }
  }
}

accountSort.addEventListener("change", () => updateAccountLayout({ mode: accountSort.value }));
accountHideZero.addEventListener("change", () => updateAccountLayout({ hide_zero: accountHideZero.checked }));
manageSort.addEventListener("click", event => {
  const mode = event.target.closest("button")?.dataset.seg;
  if (mode && mode !== accountLayout.mode) updateAccountLayout({ mode });
});

function accountGroupToggle(group, collapsed) {
  const toggle = efundNode("button", "account-toggle");
  toggle.type = "button";
  toggle.dataset.group = group.id;
  toggle.setAttribute("aria-expanded", String(!collapsed));
  const caret = efundNode("span", "", collapsed ? "▸" : "▾");
  caret.setAttribute("aria-hidden", "true");
  toggle.append(caret, efundNode("span", "group-name", group.name));
  toggle.addEventListener("click", () =>
    updateAccountLayout({ collapsed: { [group.id]: !collapsed } }, `[data-group="${group.id}"]`));
  return toggle;
}

function appendGroupHeader(group, collapsed) {
  const row = accountsBody.insertRow();
  row.className = "account-group";
  const toggle = accountGroupToggle(group, collapsed);
  row.append(cell(row, toggle, "l"), cell(row, money(group.subtotal), group.subtotal < 0 ? "num neg" : "num"));
  row.insertCell().colSpan = 3;
}

function moveAccount(group, sourceID, targetID, focusSelector) {
  const order = movedAccountOrder(group.accounts, sourceID, targetID);
  if (order) updateAccountLayout({ order: { [group.id]: order } }, focusSelector);
}

function addAccountDrag(row, name, group, index) {
  const id = group.accounts[index].account_id;
  const grip = efundNode("span", "account-grip");
  grip.title = "拖动以调整组内顺序";
  grip.setAttribute("aria-hidden", "true");
  name.prepend(grip);
  row.draggable = true;
  row.addEventListener("dragstart", event => {
    if (savingLayout) {
      event.preventDefault();
      return;
    }
    event.dataTransfer.effectAllowed = "move";
    event.dataTransfer.setData("application/x-mio-account", id);
    accountDrag = { group, index };
  });
  const acceptsDrop = () => !savingLayout && accountDrag?.group === group && accountDrag.index !== index;
  row.addEventListener("dragover", event => {
    if (!acceptsDrop()) return;
    event.preventDefault();
    event.dataTransfer.dropEffect = "move";
    row.dataset.dropEdge = accountDrag.index < index ? "after" : "before";
  });
  row.addEventListener("dragleave", event => {
    if (!row.contains(event.relatedTarget)) delete row.dataset.dropEdge;
  });
  row.addEventListener("drop", event => {
    if (!acceptsDrop()) return;
    event.preventDefault();
    delete row.dataset.dropEdge;
    moveAccount(group, group.accounts[accountDrag.index].account_id, id);
    accountDrag = null;
  });
  row.addEventListener("dragend", () => {
    accountDrag = null;
    row.closest(".view")?.querySelector("[data-drop-edge]")?.removeAttribute("data-drop-edge");
  });
}

function appendMoveButtons(action, group, index) {
  if (accountLayout.mode !== "manual" || group.accounts.length < 2) return;
  const account = group.accounts[index];
  for (const [offset, label] of [[-1, "上移"], [1, "下移"]]) {
    const next = index + offset;
    const button = efundNode("button", "btn small", label);
    button.type = "button";
    button.dataset.move = label;
    button.setAttribute("aria-label", `${label}${account.name}`);
    button.disabled = next < 0 || next >= group.accounts.length;
    button.addEventListener("click", () => {
      moveAccount(group, account.account_id, group.accounts[next].account_id,
        `[data-account-row="${CSS.escape(account.account_id)}"] [data-move="${label}"]`);
    });
    action.append(button);
  }
}

function renderAccounts(accounts) {
  accountDrag = null;
  accountList = accounts;
  syncAccountSort();
  accountsBody.replaceChildren();
  staleCount.hidden = true;
  const rows = accountRows(accounts, expandedAccounts);
  const hidden = accountLayout.hide_zero ? hiddenZeroAccounts(accounts, rows) : new Set();
  accountCount.textContent = hidden.size > 0
    ? `${accounts.length} 个账户（隐藏 ${hidden.size} 个 0 元账户）`
    : `${accounts.length} 个账户`;
  if (accounts.length === 0) {
    const row = document.createElement("tr");
    const td = cell(row, "还没有账户", "l muted");
    td.colSpan = 5;
    row.append(td);
    accountsBody.append(row);
    return;
  }
  const shown = hidden.size > 0 ? accounts.filter((account) => !hidden.has(account.account_id)) : accounts;
  if (shown.length === 0) {
    const row = document.createElement("tr");
    const td = cell(row, `已隐藏 ${hidden.size} 个 0 元账户`, "l muted");
    td.colSpan = 5;
    row.append(td);
    accountsBody.append(row);
    return;
  }
  const stale = staleAccounts(shown, rows, localToday(), staleAfterDays);
  staleCount.hidden = stale.count === 0;
  staleCount.textContent = stale.count === 0 ? "" : `${stale.count} 个账户超过 ${staleAfterDays} 天未更新`;
  for (const group of accountGroups(accounts, rows, accountLayout)) {
    if (!group.accounts.some((account) => !hidden.has(account.account_id))) continue;
    const collapsed = Boolean(accountLayout.collapsed?.[group.id]);
    appendGroupHeader(group, collapsed);
    if (collapsed) continue;
    for (const [index, account] of group.accounts.entries()) {
      if (hidden.has(account.account_id)) continue;
      const info = rows.get(account.account_id);
      appendOverviewAccount(account, info, group, index, stale.statuses);
      for (const child of info.children) {
        if (hidden.has(child.account_id)) continue;
        appendOverviewAccount(child, rows.get(child.account_id), undefined, undefined, stale.statuses);
      }
    }
  }
  refreshAccountRows(rows);
}

function appendOverviewAccount(account, info, group, index, statuses = new Map()) {
  const row = document.createElement("tr");
  row.dataset.accountRow = account.account_id;
  if (!info.root) {
    row.dataset.parent = account.parent_id;
    row.className = "account-row-child";
  }
  if (info.expandable) row.classList.add("account-expandable");
  const name = document.createElement("span");
  name.className = "account-name";
  if (info.expandable) {
    const toggle = document.createElement("button");
    toggle.type = "button";
    toggle.className = "account-toggle";
    toggle.setAttribute("aria-expanded", String(info.detailVisible));
    toggle.dataset.accountToggle = account.account_id;
    const caret = document.createElement("span");
    caret.className = "acc-caret";
    caret.textContent = info.detailVisible ? "▾" : "▸";
    toggle.append(caret, document.createTextNode(account.name));
    name.append(toggle);
  } else {
    name.textContent = account.name;
  }
  if (group && accountLayout.mode === "manual") addAccountDrag(row, name, group, index);
  const tag = document.createElement("span");
  tag.className = "tag";
  tag.textContent = typeLabels[account.type] || account.type;
  name.append(tag);
  const rowTransfer = account.transfer_cents ?? 0;
  if (rowTransfer !== 0) {
    const transferTag = document.createElement("span");
    transferTag.className = "tag transfer-tag";
    transferTag.textContent = transferDirection(rowTransfer);
    const sourceNote = (account.source_note || "").trim();
    transferTag.title = sourceNote
      ? `${sourceNote}（${signedMoney(rowTransfer)}，不计入涨跌）`
      : `最新快照记录了${transferDirection(rowTransfer)} ${signedMoney(rowTransfer)}，这部分不计入涨跌`;
    name.append(transferTag);
    if (sourceNote) {
      const note = document.createElement("span");
      note.className = "transfer-source-note";
      note.textContent = sourceNote;
      note.title = sourceNote;
      name.append(note);
    }
  }
  row.append(cell(row, name, "l"));
  const value = cell(row, money(info.totalCents), `num ${account.type === "liability" ? "neg" : ""}`);
  value.dataset.label = "金额";
  row.append(value);

  const share = document.createElement("span");
  if (info.root && !account.excluded) {
    share.className = "num";
    share.textContent = `${info.totalShare.toFixed(1)}%`;
    const bar = document.createElement("span");
    bar.className = "shbar";
    const fillBar = document.createElement("i");
    if (account.type === "liability") fillBar.className = "n";
    fillBar.style.width = `${Math.max(1, Math.min(60, Math.abs(info.totalShare) * 0.6))}px`;
    bar.append(fillBar);
    share.append(bar);
  } else {
    share.className = "num faint";
    share.textContent = "—";
  }
  const shareCell = cell(row, share, "num");
  shareCell.dataset.label = "占总资产";
  row.append(shareCell);
  const asOf = (info.root ? info.totalAsOf : account.as_of) || "";
  const dateCell = document.createElement("td");
  dateCell.className = "num faint";
  dateCell.dataset.label = "余额日期";
  dateCell.textContent = asOf || "—";
  if (statuses.get(account.account_id) === "stale") {
    const days = daysBetween(asOf, localToday());
    if (days != null) {
      const badge = document.createElement("span");
      badge.className = "stale-badge";
      badge.textContent = `· ${days} 天未更新`;
      badge.title = `超过 ${staleAfterDays} 天未更新`;
      dateCell.append(badge);
    }
  }
  row.append(dateCell);
  const action = document.createElement("td");
  action.className = "account-action";
  if (showLoanAction(account)) action.append(loanActionButton(account));
  if (group) appendMoveButtons(action, group, index);
  row.append(action);
  accountsBody.append(row);
  if (info.expandable) {
    row.addEventListener("click", (event) => {
      if (event.target.closest(".account-action, .account-grip")) return;
      if (expandedAccounts.has(account.account_id)) expandedAccounts.delete(account.account_id);
      else expandedAccounts.add(account.account_id);
      refreshAccountRows();
    });
  }

  const items = account.items || [];
  const total = accountPnl(items);
  if (total.counted > 0 || total.missing > 0) {
    const sub = document.createElement("tr");
    sub.className = "sub pnl-summary";
    sub.dataset.detailFor = account.account_id;
    if (!info.root) sub.dataset.parent = account.parent_id;
    const td = document.createElement("td");
    td.className = "l";
    td.colSpan = 5;
    if (total.counted > 0) {
      td.append(`持仓成本 ${money(total.costCents)} · 浮动盈亏 `);
      const change = document.createElement("span");
      change.className = `num ${directionClass(total.pnlCents)}`.trim();
      change.textContent = signedMoney(total.pnlCents)
        + (total.percent == null ? "" : `（${signedPercent(total.percent)}）`);
      td.append(change);
      if (total.missing > 0) td.append(` · ${total.missing} 条未填成本`);
    } else {
      td.textContent = `${total.missing} 条持仓未填成本`;
    }
    sub.append(td);
    accountsBody.append(sub);
  }
  for (const item of items) {
    const sub = document.createElement("tr");
    sub.className = "sub";
    sub.dataset.detailFor = account.account_id;
    if (!info.root) sub.dataset.parent = account.parent_id;
    const itemName = document.createElement("span");
    itemName.textContent = item.name;
    if (item.code) {
      const code = document.createElement("span");
      code.className = "num faint";
      code.textContent = ` ${item.code}`;
      itemName.append(code);
    }
    if (item.quantity) {
      const quantity = document.createElement("span");
      quantity.className = "num faint";
      quantity.textContent = ` ${quantityLabel(item.quantity)}`;
      itemName.append(quantity);
    }
    sub.append(cell(sub, itemName, "l"));
    sub.append(cell(sub, money(item.market_value_cents), "num"));
    const pnl = itemPnl(item);
    let pnlCell;
    if (!pnl.hasCost) {
      pnlCell = cell(sub, "未填成本", "num muted");
    } else {
      const change = document.createElement("span");
      change.className = `num delta ${directionClass(pnl.pnlCents)}`.trim();
      change.textContent = signedMoney(pnl.pnlCents)
        + (pnl.percent == null ? "" : `（${signedPercent(pnl.percent)}）`);
      pnlCell = cell(sub, change, "num");
    }
    pnlCell.title = "浮动盈亏 = 市值 − 成本";
    sub.append(pnlCell);
    const costCell = cell(sub, item.cost_cents == null ? "—" : money(item.cost_cents), "num faint");
    costCell.title = "持仓成本";
    sub.append(costCell);
    if (account.plan && item.code) {
      const planCell = cell(sub, "", "num plan-holding-cell");
      const form = document.createElement("form");
      form.className = "plan-inline";
      form.dataset.account = account.account_id;
      form.dataset.code = item.code;
      const input = document.createElement("input");
      input.className = "in";
      input.inputMode = "decimal";
      input.value = account.plan.units?.[item.code] ?? "";
      input.placeholder = "份数";
      input.setAttribute("aria-label", `${item.name}且慢份数`);
      const save = document.createElement("button");
      save.type = "submit";
      save.className = "btn text small";
      save.textContent = "保存份数";
      form.append(input, save);
      planCell.append(form);
      const target = account.plan.targets?.[item.code];
      if (target != null) {
        const hint = document.createElement("small");
        hint.className = "hint";
        hint.textContent = `目标 ${target} 份`;
        planCell.append(hint);
      }
      sub.append(planCell);
    } else {
      sub.append(cell(sub, ""));
    }
    accountsBody.append(sub);
  }
  if (account.cash_cents != null) {
    const sub = document.createElement("tr");
    sub.className = "sub";
    sub.dataset.detailFor = account.account_id;
    if (!info.root) sub.dataset.parent = account.parent_id;
    sub.append(cell(sub, account.loan ? "贷款余额" : "现金", "l"));
    sub.append(cell(sub, money(account.cash_cents), "num"));
    sub.append(cell(sub, ""), cell(sub, ""), cell(sub, ""));
    accountsBody.append(sub);
  }

  if (account.loan) {
    const sub = document.createElement("tr");
    sub.className = "sub loan-sub";
    sub.dataset.detailFor = account.account_id;
    if (!info.root) sub.dataset.parent = account.parent_id;
    const td = document.createElement("td");
    td.className = "l";
    td.colSpan = 5;
    const lines = document.createElement("div");
    lines.className = "loan-lines";
    const current = document.createElement("div");
    current.className = "m";
    current.append(
      loanGroup("还剩", `${account.loan.remaining_periods} 期`),
      loanGroup("下期", account.loan.next_date || "已还清"),
      loanGroup("月供", account.loan.next_date ? money(account.loan.next_payment_cents) : "—"),
      loanGroup("剩余利息", money(account.loan.remaining_interest_cents)),
    );
    const paid = document.createElement("div");
    paid.className = "m";
    paid.append(
      loanGroup("已还", `${account.loan.paid_periods || 0} 期`),
      loanGroup("本金", money(account.loan.paid_principal_cents || 0)),
      loanGroup("利息", money(account.loan.paid_interest_cents || 0)),
      loanGroup("合计", money(account.loan.paid_total_cents || 0)),
    );
    lines.append(current, paid);
    td.append(lines);
    sub.append(td);
    accountsBody.append(sub);
  }
}

function refreshAccountRows(rows = accountRows(accountList, expandedAccounts)) {
  for (const row of accountsBody.querySelectorAll("tr[data-account-row]")) {
    const info = rows.get(row.dataset.accountRow);
    row.hidden = !info || !info.visible;
  }
  for (const row of accountsBody.querySelectorAll("tr[data-detail-for]")) {
    const info = rows.get(row.dataset.detailFor);
    row.hidden = !info || !info.detailVisible;
  }
  for (const toggle of accountsBody.querySelectorAll("[data-account-toggle]")) {
    const info = rows.get(toggle.dataset.accountToggle);
    const expanded = Boolean(info?.detailVisible);
    toggle.setAttribute("aria-expanded", String(expanded));
    const caret = toggle.querySelector(".acc-caret");
    if (caret) caret.textContent = expanded ? "▾" : "▸";
  }
}

function renderAllocation(overview) {
  allocationBox.replaceChildren();
  const totals = allocationTotals(overview.accounts);
  const total = [...totals.values()].reduce((sum, value) => sum + value, 0);
  if (total === 0) {
    const note = document.createElement("p");
    note.className = "muted";
    note.textContent = "暂无资产";
    allocationBox.append(note);
    return;
  }
  for (const type of ["stock", "fund", "cash", "mixed", "other"]) {
    const amount = totals.get(type) || 0;
    if (amount === 0) continue;
    const percent = (amount / total) * 100;
    const row = document.createElement("div");
    row.className = "al";
    const name = document.createElement("span");
    name.className = "name";
    name.textContent = typeLabels[type] || type;
    const bar = document.createElement("div");
    bar.className = "bar";
    const fill = document.createElement("i");
    fill.style.width = `${percent}%`;
    fill.className = `type-${type}`;
    bar.append(fill);
    const pct = document.createElement("span");
    pct.className = "pct num";
    pct.textContent = `${percent.toFixed(1)}%`;
    row.append(name, bar, pct);
    allocationBox.append(row);
  }
  const foot = document.createElement("div");
  foot.className = "alloc-foot";
  foot.append(document.createTextNode("资产负债率 "));
  const strong = document.createElement("strong");
  strong.className = "num";
  strong.textContent = overview.assets_cents > 0
    ? `${((overview.liabilities_cents / overview.assets_cents) * 100).toFixed(1)}%`
    : "—";
  foot.append(strong);
  allocationBox.append(foot);
}

/* ---------- asset classes ---------- */

function chooseAssetClass(category) {
  selectedAssetClassCategory = selectedAssetClass(selectedAssetClassCategory, category);
  renderAssetClasses();
}

function renderAssetClasses() {
  assetClassesBox.replaceChildren();
  const classes = lastAssetClasses.classes || [];
  const total = lastAssetClasses.total_cents || 0;
  if (selectedAssetClassCategory != null && !selectedAssetClassData(classes, selectedAssetClassCategory)) {
    selectedAssetClassCategory = null;
  }
  if (total <= 0 || classes.length === 0) {
    const note = document.createElement("p");
    note.className = "muted asset-class-empty";
    note.textContent = "暂无资产";
    assetClassesBox.append(note);
    return;
  }

  const slices = assetClassSlices(classes);
  const selected = selectedAssetClassData(classes, selectedAssetClassCategory);
  const chartWrap = document.createElement("div");
  chartWrap.className = "asset-class-chart-wrap";
  const size = 220;
  const center = size / 2;
  const svg = svgEl("svg", {
    viewBox: `0 0 ${size} ${size}`,
    class: "asset-class-svg",
    role: "group",
    "aria-label": "资产类别分布",
  });
  for (const slice of slices) {
    const active = selected != null && selected.category === slice.category;
    const dimmed = selected != null && !active;
    const path = svgEl("path", {
      d: donutSlicePath(center, center, 96, 62, slice.startAngle, slice.endAngle),
      fill: ASSET_CLASS_COLORS[slice.category] || "var(--muted)",
      class: `asset-class-slice${active ? " on" : ""}${dimmed ? " dim" : ""}`,
      role: "button",
      tabindex: "0",
      "aria-label": `${slice.name} ${money(slice.amount_cents)} ${slice.percent.toFixed(1)}%`,
    });
    const title = svgEl("title", {});
    title.textContent = `${slice.name} ${money(slice.amount_cents)}（${slice.percent.toFixed(1)}%）`;
    path.append(title);
    path.addEventListener("click", () => chooseAssetClass(slice.category));
    path.addEventListener("keydown", (event) => {
      if (event.key !== "Enter" && event.key !== " ") return;
      event.preventDefault();
      chooseAssetClass(slice.category);
    });
    svg.append(path);
  }
  const centerLabel = svgEl("text", {
    x: center, y: center - 6, class: "asset-class-center-label", "text-anchor": "middle",
  });
  centerLabel.textContent = selected == null ? "合计" : `${assetClassPercent(total, selected.amount_cents).toFixed(1)}%`;
  const centerValue = svgEl("text", {
    x: center, y: center + 16, class: "asset-class-center-value", "text-anchor": "middle",
  });
  centerValue.textContent = money(selected == null ? total : selected.amount_cents);
  svg.append(centerLabel, centerValue);
  chartWrap.append(svg);

  const legend = document.createElement("div");
  legend.className = "asset-class-legend";
  for (const slice of slices) {
    const active = selected != null && selected.category === slice.category;
    const button = document.createElement("button");
    button.type = "button";
    button.className = `asset-class-legend-item${active ? " on" : ""}`;
    button.setAttribute("aria-pressed", String(active));
    const dot = document.createElement("span");
    dot.className = "asset-class-dot";
    dot.style.background = ASSET_CLASS_COLORS[slice.category] || "var(--muted)";
    const name = document.createElement("span");
    name.className = "asset-class-legend-name";
    name.textContent = slice.name;
    const amount = document.createElement("span");
    amount.className = "asset-class-legend-amount num";
    amount.textContent = money(slice.amount_cents);
    const percent = document.createElement("span");
    percent.className = "asset-class-legend-pct num";
    percent.textContent = `${slice.percent.toFixed(1)}%`;
    button.append(dot, name, amount, percent);
    button.addEventListener("click", () => chooseAssetClass(slice.category));
    legend.append(button);
  }

  assetClassesBox.append(chartWrap, legend);
  assetClassesBox.append(renderAssetClassDetail(total, selected));
}

function renderAssetClassDetail(total, selected) {
  const detail = document.createElement("div");
  detail.className = "asset-class-detail";
  if (selected == null) {
    const hint = document.createElement("p");
    hint.className = "asset-class-hint muted";
    hint.textContent = "点击扇区或图例查看明细";
    detail.append(hint);
    return detail;
  }
  const head = document.createElement("div");
  head.className = "asset-class-detail-head";
  const title = document.createElement("h3");
  title.append(document.createTextNode(selected.name + " "));
  const amount = document.createElement("span");
  amount.className = "num";
  amount.textContent = `${money(selected.amount_cents)} · ${assetClassPercent(total, selected.amount_cents).toFixed(1)}%`;
  title.append(amount);
  const close = document.createElement("button");
  close.type = "button";
  close.className = "btn text asset-class-close";
  close.textContent = "关闭";
  close.addEventListener("click", () => chooseAssetClass(selected.category));
  head.append(title, close);

  const table = document.createElement("table");
  table.className = "asset-class-table";
  const colgroup = document.createElement("colgroup");
  for (const width of ["22%", "34%", "24%", "20%"]) {
    const col = document.createElement("col");
    col.style.width = width;
    colgroup.append(col);
  }
  const thead = document.createElement("thead");
  const headRow = document.createElement("tr");
  for (const [label, className] of [["账户", "l"], ["名称或代码", "l"], ["金额", ""], ["占比", ""]]) {
    const th = document.createElement("th");
    if (className) th.className = className;
    th.textContent = label;
    headRow.append(th);
  }
  thead.append(headRow);
  const tbody = document.createElement("tbody");
  for (const item of selected.items || []) {
    const row = document.createElement("tr");
    const account = document.createElement("td");
    account.className = "l";
    account.textContent = item.account_name;
    const label = document.createElement("td");
    label.className = "l";
    const name = document.createElement("span");
    name.textContent = item.name || item.code || "—";
    label.append(name);
    if (item.code && item.name && item.code !== item.name) {
      const code = document.createElement("span");
      code.className = "asset-class-code num";
      code.textContent = item.code;
      label.append(code);
    }
    const value = document.createElement("td");
    value.className = "num";
    value.textContent = money(item.amount_cents);
    const share = document.createElement("td");
    share.className = "num";
    share.textContent = `${assetClassPercent(total, item.amount_cents).toFixed(1)}%`;
    row.append(account, label, value, share);
    tbody.append(row);
  }
  table.append(colgroup, thead, tbody);
  detail.append(head, table);
  return detail;
}

/* ---------- charts ---------- */

const svgNS = "http://www.w3.org/2000/svg";

function svgEl(name, attributes) {
  const element = document.createElementNS(svgNS, name);
  for (const [key, value] of Object.entries(attributes)) {
    element.setAttribute(key, String(value));
  }
  return element;
}

function renderChart(points) {
  chartBox.replaceChildren();
  const onboarding = onboardingPoints(points);
  const transfers = transferPoints(points);
  chartNote.textContent = points.length > 0
    ? "近 " + points.length + " 个日期"
      + (onboarding.length > 0 ? ` · ${onboarding.length} 个点含新账户入账` : "")
      + (transfers.length > 0 ? ` · ${transfers.length} 个点含转入/转出` : "")
    : "";
  if (points.length === 0) {
    const note = document.createElement("p");
    note.className = "muted";
    note.textContent = "还没有已确认的快照";
    chartBox.append(note);
    return;
  }
  const width = 780;
  const height = 220;
  const pad = { top: 16, right: 16, bottom: 30, left: 98 };
  const innerWidth = width - pad.left - pad.right;
  const innerHeight = height - pad.top - pad.bottom;
  const values = points.map((point) => point.value_cents);
  let min = Math.min(...values);
  let max = Math.max(...values);
  if (min === max) {
    const bump = Math.max(Math.abs(min) * 0.05, 100);
    min -= bump;
    max += bump;
  }
  const x = (index) => points.length === 1
    ? pad.left + innerWidth / 2
    : pad.left + (index * innerWidth) / (points.length - 1);
  const y = (value) => pad.top + ((max - value) / (max - min)) * innerHeight;

  const svg = svgEl("svg", { viewBox: `0 0 ${width} ${height}`, class: "chart-svg", role: "img", "aria-label": "净资产历史曲线" });
  const defs = svgEl("defs", {});
  const gradient = svgEl("linearGradient", { id: "chartFill", x1: 0, y1: 0, x2: 0, y2: 1 });
  gradient.append(
    svgEl("stop", { offset: "0", class: "chart-fill-start" }),
    svgEl("stop", { offset: "1", class: "chart-fill-end" }),
  );
  defs.append(gradient);
  svg.append(defs);

  for (let i = 0; i < 3; i += 1) {
    const value = max - ((max - min) * i) / 2;
    svg.append(svgEl("line", {
      x1: pad.left, x2: width - pad.right, y1: y(value), y2: y(value), class: "grid-line",
    }));
    const label = svgEl("text", { x: pad.left - 10, y: y(value) + 4, class: "axis-label", "text-anchor": "end" });
    label.textContent = money(Math.round(value));
    svg.append(label);
  }

  const coords = points.map((point, index) => [x(index), y(point.value_cents)]);
  if (points.length > 1) {
    const baseline = pad.top + innerHeight;
    const area = [`M ${coords[0][0]},${baseline}`, ...coords.map(([cx, cy]) => `L ${cx},${cy}`),
      `L ${coords[coords.length - 1][0]},${baseline}`, "Z"].join(" ");
    svg.append(svgEl("path", { d: area, class: "chart-area" }));
    svg.append(svgEl("polyline", {
      points: coords.map(([cx, cy]) => `${cx},${cy}`).join(" "), class: "chart-line",
    }));
  }
  points.forEach((point, index) => {
    const [cx, cy] = coords[index];
    const hasOnboarding = (point.onboarding_cents ?? 0) !== 0;
    const dot = svgEl("circle", {
      cx, cy, r: hasOnboarding ? 4.6 : 3.2,
      class: hasOnboarding ? "chart-dot chart-dot-onboarding" : "chart-dot",
    });
    const transfer = point.transfer_cents ?? 0;
    const tip = svgEl("title", {});
    tip.textContent = `${point.as_of} · ${money(point.value_cents)}`
      + (transfer !== 0 ? ` · ${transferDirection(transfer)} ${signedMoney(transfer)}` : "")
      + (point.market_change_cents != null ? ` · 涨跌（不含转入）${signedMoney(point.market_change_cents)}` : "")
      + (hasOnboarding ? ` · 新账户入账 ${signedMoney(point.onboarding_cents)}` : "");
    dot.append(tip);
    svg.append(dot);
  });
  const labelIndexes = points.length === 1 ? [0] : [0, Math.floor((points.length - 1) / 2), points.length - 1];
  for (const index of labelIndexes) {
    const label = svgEl("text", {
      x: x(index),
      y: height - 8,
      class: "axis-label",
      "text-anchor": points.length === 1 ? "middle" : index === 0 ? "start" : index === points.length - 1 ? "end" : "middle",
    });
    label.textContent = points[index].as_of;
    svg.append(label);
  }
  chartBox.append(svg);
}

/* ---------- pending ---------- */

function addLine(element, label, value) {
  const item = document.createElement("li");
  const tag = document.createElement("span");
  tag.className = "tag-line";
  tag.textContent = label;
  const body = document.createElement("span");
  body.textContent = value;
  item.append(tag, body);
  element.append(item);
}

function renderDiff(element, diff) {
  for (const item of diff.added) addLine(element, "新增", `${item.name} ${item.quantity || "—"} 份 · ${money(item.market_value_cents)}`);
  for (const item of diff.removed) addLine(element, "消失", `${item.name}（原 ${money(item.market_value_cents)}）`);
  for (const item of diff.quantity_changed) addLine(element, "份额", `${item.name} ${item.old_quantity || "—"} → ${item.new_quantity || "—"}`);
  for (const item of diff.value_changed) addLine(element, "市值", `${item.name} ${money(item.old_value_cents)} → ${money(item.new_value_cents)}（${signedMoney(item.delta_value_cents)}）`);
  for (const item of diff.cleared) addLine(element, "清仓", `${item.name} ${item.old_quantity || "—"} → ${item.new_quantity || "0"}`);
  addLine(element, "总额", `${money(diff.total_before_cents)} → ${money(diff.total_after_cents)}（${signedMoney(diff.total_delta_cents)}）`);
}

function closePanels() {
  for (const card of list.children) {
    card.querySelector(".actions").hidden = false;
    card.querySelector(".confirm-panel").hidden = true;
    card.querySelector(".reason").value = "";
  }
}

async function runPending(action) {
  if (busy) return;
  busy = true;
  try {
    await action();
  } catch (error) {
    showStatus(errorText(error), "error");
  } finally {
    busy = false;
  }
}

function openPanel(card, review, mode) {
  closePanels();
  const panel = card.querySelector(".confirm-panel");
  const reasonField = panel.querySelector(".reason-field");
  const submit = panel.querySelector(".confirm-submit");
  const isReject = mode === "reject";
  const purpose = Boolean(review.action);
  card.querySelector(".actions").hidden = true;
  panel.hidden = false;
  panel.dataset.mode = mode;
  panel.querySelector(".confirm-text").textContent = purpose
    ? purposeChangeText(review, money)
    : isReject
    ? "确认丢弃这份快照？它不会写入正式数据。"
    : "确认将这份快照写入正式数据？命中的异常规则会记入日志，之后可撤回。";
  reasonField.hidden = !isReject;
  submit.textContent = isReject ? "确认丢弃" : "确认";
  submit.classList.toggle("danger", isReject);
  submit.onclick = () => {
    const reason = panel.querySelector(".reason").value.trim();
    runPending(async () => {
      if (isReject) {
        await call(purpose ? "PurposeService.Reject" : "PendingService.Reject", purpose ? review.id : review.snapshot_id, reason);
        showStatus("已丢弃");
      } else {
        await call(purpose ? "PurposeService.Confirm" : "PendingService.Approve", purpose ? review.id : review.snapshot_id);
        showStatus("已确认生效");
      }
      await reloadPending();
    });
  };
  (isReject ? panel.querySelector(".reason") : submit).focus();
}

function renderPending(reviews) {
  list.replaceChildren();
  empty.hidden = reviews.length !== 0;
  setPendingCount(reviews.length);
  for (const review of reviews) {
    const card = cardTemplate.content.firstElementChild.cloneNode(true);
    if (review.action) {
      card.querySelector(".account").textContent = "用途变更";
      card.querySelector(".meta").textContent = purposeChangeText(review, money);
      card.querySelector(".anomalies").closest("section").hidden = true;
      card.querySelector(".diff").closest("section").hidden = true;
    } else {
      card.querySelector(".account").textContent = review.account_name;
      const pendingTransfer = review.transfer_cents ?? 0;
      const pendingNote = (review.source_note || "").trim();
      card.querySelector(".meta").textContent = `${review.as_of} · 来源：${sourceLabels[review.source] || review.source}`
        + (pendingTransfer !== 0 ? ` · ${transferDirection(pendingTransfer)} ${signedMoney(pendingTransfer)}` : "")
        + (pendingNote ? ` · ${pendingNote}` : "");
      const anomalies = card.querySelector(".anomalies");
      anomalies.closest("section").hidden = review.anomalies.length === 0;
      for (const anomaly of review.anomalies) {
        const item = document.createElement("li");
        item.textContent = anomaly.message;
        anomalies.append(item);
      }
      renderDiff(card.querySelector(".diff"), review.diff);
    }
    card.querySelector(".approve").addEventListener("click", () => openPanel(card, review, "approve"));
    card.querySelector(".reject").addEventListener("click", () => openPanel(card, review, "reject"));
    card.querySelector(".confirm-cancel").addEventListener("click", () => closePanels());
    list.append(card);
  }
}

let pendingRequest = 0;
async function refreshContentPending(render = false) {
  const request = ++pendingRequest;
  const changes = content.settings.content ? await call("ContentService.Pending") : [];
  if (request !== pendingRequest || !content.settings.content) {
    if (!content.settings.content) { contentPending = 0; setPendingCount(); }
    return;
  }
  contentPending = changes.length;
  setPendingCount();
  if (render) renderContentPending(changes, call, efundNode, errorText, reloadPending, showStatus);
}

async function reloadPending() {
  const assets = content.settings.assets;
  const [snapshots, changes] = await Promise.all([
    assets ? call("PendingService.List") : [],
    assets ? call("PurposeService.Pending") : [],
    refreshContentPending(true).catch(error => showStatus(errorText(error), "error")),
  ]);
  renderPending([...changes, ...snapshots]);
}

/* ---------- loan form ---------- */

function loanField(label, input, className = "") {
  const wrapper = document.createElement("div");
  wrapper.className = `loan-field ${className}`.trim();
  const span = document.createElement("span");
  span.textContent = label;
  wrapper.append(span, input);
  return wrapper;
}

function inputElement(className, attributes) {
  const input = document.createElement("input");
  input.className = className;
  for (const [key, value] of Object.entries(attributes)) {
    input.setAttribute(key, String(value));
  }
  return input;
}

function segControl(name, values, current) {
  const seg = document.createElement("div");
  seg.className = `seg ${name}`;
  seg.dataset.value = current;
  for (const [value, label] of values) {
    const button = document.createElement("button");
    button.type = "button";
    button.dataset.seg = value;
    button.textContent = label;
    if (value === current) button.classList.add("on");
    seg.append(button);
  }
  return seg;
}

function segValue(form, name) {
  return form.querySelector(`.seg.${name.replace(/^\./, "")}`).dataset.value;
}

function setSeg(seg, value) {
  seg.dataset.value = value;
  for (const button of seg.querySelectorAll("button")) {
    button.classList.toggle("on", button.dataset.seg === value);
  }
}

function readAnchorForm(form) {
  const principal = yuanToCents(form.querySelector(".loan-principal").value);
  if (principal == null) return { error: "本金请用元填写，最多两位小数" };
  const values = {
    account_id: form.dataset.accountId,
    anchor_date: form.querySelector(".loan-anchor").value.trim(),
    anchor_principal_cents: principal,
    annual_rate: form.querySelector(".loan-rate").value.trim(),
    method: segValue(form, "loan-method"),
    day_count: form.querySelector(".loan-day-count").value,
    payment_day: Number(form.querySelector(".loan-day").value),
    remaining_periods: Number(form.querySelector(".loan-periods").value),
  };
  if (!values.anchor_date || !values.annual_rate || !values.payment_day || !values.remaining_periods) return {};
  return { values };
}

function readHistoryForm(form) {
  const principal = yuanToCents(form.querySelector(".loan-principal-history").value);
  if (principal == null) return { error: "原始本金请用元填写，最多两位小数" };
  const changes = [];
  for (const row of form.querySelectorAll(".rate-change-row")) {
    const date = row.querySelector(".rate-change-date").value.trim();
    const rate = row.querySelector(".rate-change-rate").value.trim();
    if (!date && !rate) continue;
    if (!date || !rate) return { error: "利率调整的生效日期和利率都要填写" };
    changes.push({
      date,
      annual_rate: rate,
      principal_rule: row.querySelector(".rate-change-principal").value,
    });
  }
  if (form.querySelector(".prepayment-date:invalid")) return { error: "请填写有效的提前还款日期" };
  const prepayments = readPrepayments(Array.from(form.querySelectorAll(".prepayment-row"), row => ({
    date: row.querySelector(".prepayment-date").value,
    amount: row.querySelector(".prepayment-amount").value,
    mode: row.querySelector(".prepayment-mode").value,
  })));
  if (prepayments.error) return prepayments;
  const values = {
    account_id: form.dataset.accountId,
    original_principal_cents: principal,
    disbursement_date: form.querySelector(".loan-disbursement").value.trim(),
    first_payment_date: form.querySelector(".loan-first-date").value.trim(),
    total_periods: Number(form.querySelector(".loan-total-periods").value),
    method: segValue(form, "loan-method"),
    day_count: form.querySelector(".loan-day-count").value,
    initial_annual_rate: form.querySelector(".loan-initial-rate").value.trim(),
    rate_changes: changes,
    prepayments: prepayments.values,
  };
  if (!values.first_payment_date || !values.initial_annual_rate || !values.total_periods) return {};
  return { values };
}

function showLoanError(form, message) {
  const error = form.querySelector(".loan-error");
  error.textContent = prepaymentError(message);
  error.hidden = !message;
}

function clearKpis(form) {
  for (const selector of [".pv-payment", ".pv-balance", ".pv-interest", ".pv-paid-periods", ".pv-paid-principal", ".pv-paid-interest", ".pv-paid-total"]) {
    text(selector, "—", form);
  }
  for (const selector of [".pv-payment-note", ".pv-balance-note", ".pv-interest-note"]) {
    text(selector, "", form);
  }
  form.querySelector(".schedule-panel").hidden = true;
  form.querySelector(".paid").hidden = true;
  form.querySelector(".prepayment-comparison").hidden = true;
}

function applyHistoryPreview(form, result) {
  const next = result.next_payment;
  text(".pv-payment", next ? money(next.payment_cents) : "已还清", form);
  text(".pv-payment-note", next ? `第 ${next.period} 期 · 下期 ${next.date}` : "已无后续还款", form);
  text(".pv-balance", money(result.balance_cents), form);
  text(".pv-balance-note", `还剩 ${result.remaining_periods} 期`, form);
  text(".pv-interest", money(result.remaining_interest_cents), form);
  const comparison = form.querySelector(".prepayment-comparison");
  comparison.hidden = !result.history.prepayments?.length;
  if (!comparison.hidden) {
    comparison.textContent = `相比不提前还款：少付利息 ${money(result.interest_saved_cents)}，少还 ${result.periods_saved} 期`;
  }
  const last = result.periods?.[result.periods.length - 1];
  text(".pv-interest-note", last ? `至 ${last.date}` : "", form);
  const paid = form.querySelector(".paid");
  paid.hidden = false;
  text(".pv-paid-periods", `${result.paid_periods} 期`, form);
  text(".pv-paid-principal", money(result.paid_principal_cents), form);
  text(".pv-paid-interest", money(result.paid_interest_cents), form);
  text(".pv-paid-total", money(result.paid_total_cents), form);
  renderSchedule(form, result.periods || []);
  renderRateChart(form);
  renderReconcileRows(form, result);
}

function applyAnchorPreview(form, result, values) {
  form.querySelector(".paid").hidden = true;
  form.querySelector(".schedule-panel").hidden = true;
  text(".pv-payment", money(result.payment_cents), form);
  text(".pv-payment-note", values.method !== "equal_installment"
    ? `首期 · 末期 ${money(result.last_payment_cents)}`
    : `下期 ${result.next_date}`, form);
  text(".pv-balance", "—", form);
  text(".pv-balance-note", "锚点模式按起算日计", form);
  text(".pv-interest", money(result.remaining_interest_cents), form);
  text(".pv-interest-note", `至 ${result.last_date}`, form);
}

function renderSchedule(form, periods) {
  const panel = form.querySelector(".schedule-panel");
  const body = form.querySelector(".schedule-body");
  body.replaceChildren();
  if (!periods.length) {
    panel.hidden = true;
    return;
  }
  panel.hidden = false;
  text(".schedule-note", `${periods.length} 期 · 黄色为利率调整当期`, form);
  const initialRate = form.querySelector(".loan-initial-rate").value.trim() || periods[0]?.annual_rate || "";
  const adjustments = adjustmentIndexes(periods, initialRate);
  periods.forEach((period, index) => {
    const tr = document.createElement("tr");
    if (adjustments.has(index)) tr.className = "adj";
    let rate = `${period.annual_rate}%`;
    if (period.rate_split) rate += " · 拆分计息";
    if (period.principal_rule) rate += ` · ${principalRuleLabels[period.principal_rule] || period.principal_rule}`;
    for (const value of [
      period.period,
      period.date,
      rate,
      money(period.payment_cents),
      money(period.principal_cents),
      money(period.interest_cents),
      money(period.balance_cents),
    ]) {
      const td = document.createElement("td");
      td.textContent = value;
      tr.append(td);
    }
    if (period.rate_split || period.principal_rule) tr.children[2].className = "adj-note";
    body.append(tr);
  });
}

function adjustmentIndexes(periods, initialRate) {
  const indexes = new Set();
  periods.forEach((period, index) => {
    const previous = index === 0 ? initialRate : periods[index - 1].annual_rate;
    if (period.principal_rule || (previous && period.annual_rate !== previous)) {
      indexes.add(index);
    }
  });
  return indexes;
}

function rateRows(form) {
  return [...form.querySelectorAll(".rate-change-row")];
}

function appendPrepaymentRow(form, payment) {
  const row = form.querySelector(".prepayment-template").content.firstElementChild.cloneNode(true);
  const fields = prepaymentFields(payment);
  const date = row.querySelector(".prepayment-date");
  date.value = fields.date;
  row.querySelector(".prepayment-amount").value = fields.amount;
  row.querySelector(".prepayment-mode").value = fields.mode;
  row.querySelector("button").addEventListener("click", () => {
    row.remove();
    schedulePreview();
  });
  form.querySelector(".prepayment-list").append(row);
  if (!payment) date.focus();
}

function renumberRates(form) {
  rateRows(form).forEach((row, index) => {
    row.querySelector(".rate-ix").textContent = String(index + 1);
  });
}

function appendRateRow(form, change = {}) {
  const row = document.createElement("div");
  row.className = "rate-change-row";
  const ix = document.createElement("span");
  ix.className = "rate-ix num";
  const date = inputElement("rate-change-date", { type: "date", "aria-label": "利率生效日期" });
  date.value = change.date || "";
  const rate = inputElement("rate-change-rate", { type: "text", inputmode: "decimal", placeholder: "3.20", "aria-label": "新年利率" });
  rate.value = change.annual_rate || "";
  const rule = document.createElement("select");
  rule.className = "rate-change-principal";
  rule.setAttribute("aria-label", "当期本金算法");
  for (const [value, label] of [
    ["new_schedule", "新月供"],
    ["fixed_payment", "月供不变"],
    ["old_schedule", "旧月供"],
  ]) {
    const option = document.createElement("option");
    option.value = value;
    option.textContent = label;
    rule.append(option);
  }
  rule.value = change.principal_rule || "new_schedule";
  const remove = document.createElement("button");
  remove.type = "button";
  remove.className = "x";
  remove.textContent = "删除";
  remove.addEventListener("click", () => {
    row.remove();
    renumberRates(form);
    schedulePreview();
  });
  row.append(ix, date, rate, rule, remove);
  form.querySelector(".rate-change-list").append(row);
  renumberRates(form);
}

function renderRateChart(form) {
  const box = form.querySelector(".rate-chart");
  if (!box) return;
  box.replaceChildren();
  if (segValue(form, ".loan-mode") !== "history") return;
  const initial = Number(form.querySelector(".loan-initial-rate").value);
  const firstDate = form.querySelector(".loan-first-date").value;
  const changes = rateRows(form)
    .map((row) => ({ date: row.querySelector(".rate-change-date").value, rate: Number(row.querySelector(".rate-change-rate").value) }))
    .filter((change) => change.date && Number.isFinite(change.rate))
    .sort((a, b) => a.date.localeCompare(b.date));
  if (!firstDate || !Number.isFinite(initial)) {
    const note = document.createElement("p");
    note.className = "muted";
    note.textContent = "填写初始年利率和首期还款日后显示利率走势";
    box.append(note);
    return;
  }
  const points = [{ date: firstDate, rate: initial }, ...changes].sort((a, b) => a.date.localeCompare(b.date));
  const first = new Date(points[0].date).getTime();
  const last = new Date(points[points.length - 1].date).getTime();
  const span = Math.max(last - first, 86400000 * 30);
  const rates = points.map((point) => point.rate);
  let min = Math.min(...rates) - 0.2;
  let max = Math.max(...rates) + 0.2;
  if (max - min < 0.4) max = min + 0.4;
  const width = 420;
  const height = 150;
  const pad = { top: 12, right: 10, bottom: 22, left: 10 };
  const innerWidth = width - pad.left - pad.right;
  const innerHeight = height - pad.top - pad.bottom;
  const x = (date) => pad.left + ((new Date(date).getTime() - first) / span) * innerWidth;
  const y = (rate) => pad.top + ((max - rate) / (max - min)) * innerHeight;

  const svg = svgEl("svg", { viewBox: `0 0 ${width} ${height}`, role: "img", "aria-label": "利率走势" });
  for (let i = 0; i < 3; i += 1) {
    const yy = pad.top + (innerHeight * i) / 2;
    svg.append(svgEl("line", { x1: pad.left, x2: width - pad.right, y1: yy, y2: yy, class: "rate-grid" }));
  }
  let path = `M ${x(points[0].date)},${y(points[0].rate)}`;
  for (let i = 1; i < points.length; i += 1) {
    path += ` L ${x(points[i].date)},${y(points[i - 1].rate)} L ${x(points[i].date)},${y(points[i].rate)}`;
  }
  path += ` L ${width - pad.right},${y(points[points.length - 1].rate)}`;
  svg.append(svgEl("path", { d: path, class: "rate-plot" }));
  points.forEach((point, index) => {
    const label = svgEl("text", {
      x: x(point.date) + (index === 0 ? 3 : -2),
      y: y(point.rate) - 5,
      class: "rate-value",
      "text-anchor": index === 0 ? "start" : "end",
    });
    label.textContent = point.rate.toFixed(2);
    svg.append(label);
  });
  const firstLabel = svgEl("text", { x: pad.left, y: height - 6, class: "rate-label", "text-anchor": "start" });
  firstLabel.textContent = points[0].date.slice(0, 7);
  const lastLabel = svgEl("text", { x: width - pad.right, y: height - 6, class: "rate-label", "text-anchor": "end" });
  lastLabel.textContent = points[points.length - 1].date.slice(0, 7);
  svg.append(firstLabel, lastLabel);
  box.append(svg);
}

function renderReconcileRows(form, preview) {
  const listBox = form.querySelector(".reconcile-list");
  const periods = preview.periods || [];
  const initialRate = preview.history?.initial_annual_rate || form.querySelector(".loan-initial-rate").value.trim();
  const adjustments = [...adjustmentIndexes(periods, initialRate)].map((index) => periods[index]);
  const key = adjustments.map((period) => period.date).join(",");
  if (listBox.dataset.key === key) return;
  listBox.dataset.key = key;
  listBox.replaceChildren();
  if (adjustments.length === 0) {
    const note = document.createElement("p");
    note.className = "muted";
    note.textContent = "当前计划没有利率调整当期；可先添加利率调整。";
    listBox.append(note);
    return;
  }
  const today = localToday();
  for (const period of adjustments) {
    const saved = reconcileValues.get(period.date) || {};
    const row = document.createElement("div");
    row.className = "reconcile-row";
    row.dataset.date = period.date;
    const date = document.createElement("span");
    date.className = "r-date";
    date.textContent = `第 ${period.period} 期`;
    row.append(date);
    const fields = [
      ["月供（元）", "rc-payment", saved.payment ?? centsToYuan(period.payment_cents)],
      ["本金（元）", "rc-principal", saved.principal ?? centsToYuan(period.principal_cents)],
      ["利息（元）", "rc-interest", saved.interest ?? centsToYuan(period.interest_cents)],
      ["余额（可选）", "rc-balance", saved.balance ?? centsToYuan(period.balance_cents)],
    ];
    for (const [label, className, value] of fields) {
      const wrap = document.createElement("div");
      const lab = document.createElement("span");
      lab.className = "r-lab";
      lab.textContent = label;
      const input = inputElement(className, { type: "text", inputmode: "decimal", "aria-label": `${period.date} ${label}` });
      input.value = value;
      wrap.append(lab, input);
      row.append(wrap);
    }
    listBox.append(row);
  }
}

function readReconcileRow(row) {
  return {
    payment: row.querySelector(".rc-payment").value,
    principal: row.querySelector(".rc-principal").value,
    interest: row.querySelector(".rc-interest").value,
    balance: row.querySelector(".rc-balance").value,
  };
}

function reconcileSamples(form) {
  const rows = [...form.querySelectorAll(".reconcile-row")];
  if (rows.length === 0) return { error: "没有可对账的利率调整当期" };
  const samples = [];
  for (const row of rows) {
    const values = readReconcileRow(row);
    const payment = yuanToCents(values.payment);
    const principal = yuanToCents(values.principal);
    const interest = yuanToCents(values.interest);
    if (payment == null || principal == null || interest == null) {
      return { error: `${row.dataset.date} 的月供、本金、利息请用元填写完整` };
    }
    const sample = {
      date: row.dataset.date,
      payment_cents: payment,
      principal_cents: principal,
      interest_cents: interest,
    };
    if (String(values.balance).trim() !== "") {
      const balance = yuanToCents(values.balance);
      if (balance == null) return { error: `${row.dataset.date} 的余额请用元填写，最多两位小数` };
      sample.balance_cents = balance;
    }
    samples.push(sample);
  }
  return { samples };
}

function renderReconcileResult(form, result) {
  const box = form.querySelector(".reconcile-result");
  box.replaceChildren();
  const showPrincipalRule = segValue(form, "loan-method") === "equal_installment";
  const table = document.createElement("table");
  table.className = "reconcile-table";
  const head = document.createElement("tr");
  for (const label of ["日期", "结果", "月供差", "本金差", "利息差", "余额差", "算法"]) {
    const th = document.createElement("th");
    th.textContent = label;
    head.append(th);
  }
  table.append(head);
  for (const sample of result.samples || []) {
    const row = document.createElement("tr");
    row.className = sample.matched ? "good" : "bad";
    for (const value of [
      sample.date,
      sample.matched ? "对上" : "未对上",
      signedMoney(sample.payment_diff_cents || 0),
      signedMoney(sample.principal_diff_cents || 0),
      signedMoney(sample.interest_diff_cents || 0),
      sample.balance_diff_cents == null ? "—" : signedMoney(sample.balance_diff_cents),
      !showPrincipalRule ? "—" : sample.principal_rule ? principalRuleLabels[sample.principal_rule] : "—",
    ]) {
      const td = document.createElement("td");
      td.textContent = value;
      row.append(td);
    }
    table.append(row);
  }
  box.append(table);
  const note = form.querySelector(".reconcile-note");
  note.textContent = `差额 = Mio − 银行 · 已对上 ${result.matched_count || 0}/${(result.samples || []).length}`;
  reconcileSuggestions = result.recommendations || [];
  const apply = form.querySelector(".reconcile-apply");
  apply.hidden = reconcileSuggestions.length === 0;
  if (reconcileSuggestions.length > 0) {
    const listEl = document.createElement("ul");
    listEl.className = "reconcile-suggestions";
    for (const rec of reconcileSuggestions) {
      const item = document.createElement("li");
      item.textContent = !showPrincipalRule
        ? `${rec.change_date} → ${rec.suggested_date}（调整日期）`
        : `${rec.change_date} → ${rec.suggested_date} · ${principalRuleLabels[rec.principal_rule] || rec.principal_rule}`;
      listEl.append(item);
    }
    box.append(listEl);
  }
}

async function runReconcile(form) {
  if (segValue(form, ".loan-mode") !== "history") {
    showLoanError(form, "仅「从头算」模式可以按银行明细对账");
    return;
  }
  const read = readHistoryForm(form);
  if (read.error || !read.values) {
    showLoanError(form, read.error || "请先填写完整的贷款参数");
    return;
  }
  const samples = reconcileSamples(form);
  if (samples.error) {
    showLoanError(form, samples.error);
    return;
  }
  const button = form.querySelector(".reconcile-run");
  button.disabled = true;
  showLoanError(form, "");
  try {
    const result = await call("LoanService.Reconcile", { plan: read.values, samples: samples.samples });
    renderReconcileResult(form, result);
  } catch (error) {
    showLoanError(form, errorText(error));
  } finally {
    button.disabled = false;
  }
}

function applyReconcile(form) {
  let changed = 0;
  for (const rec of reconcileSuggestions) {
    const row = rateRows(form).find((candidate) => candidate.querySelector(".rate-change-date").value === rec.change_date);
    if (!row) continue;
    row.querySelector(".rate-change-date").value = rec.suggested_date;
    row.querySelector(".rate-change-principal").value = rec.principal_rule;
    changed += 1;
  }
  form.querySelector(".reconcile-apply").hidden = true;
  reconcileSuggestions = [];
  if (changed > 0) {
    showStatus("已把对账建议填回表单，请确认后保存");
    schedulePreview();
  } else {
    showLoanError(form, "没有找到对应的利率调整行，请检查当前日期");
  }
}

function schedulePreview() {
  previewSeq++;
  clearTimeout(previewTimer);
  previewTimer = setTimeout(() => previewLoanForm(), 220);
}

async function previewLoanForm() {
  const form = document.querySelector(".loan-form");
  if (!form || !loanAccount) return;
  const mode = segValue(form, ".loan-mode");
  const read = mode === "history" ? readHistoryForm(form) : readAnchorForm(form);
  const save = form.querySelector(".loan-save");
  save.disabled = true;
  showLoanError(form, "");
  if (read.error) {
    clearKpis(form);
    showLoanError(form, read.error);
    return;
  }
  if (!read.values) {
    clearKpis(form);
    return;
  }
  const seq = ++previewSeq;
  try {
    if (mode === "history") {
      const result = await call("LoanService.PreviewHistory", read.values);
      if (seq !== previewSeq || segValue(form, ".loan-mode") !== mode) return;
      applyHistoryPreview(form, result);
    } else {
      const result = await call("LoanService.Preview", read.values);
      if (seq !== previewSeq || segValue(form, ".loan-mode") !== mode) return;
      applyAnchorPreview(form, result, read.values);
    }
    save.disabled = false;
  } catch (error) {
    if (seq !== previewSeq) return;
    clearKpis(form);
    showLoanError(form, errorText(error));
  }
}

function syncLoanMode(form) {
  const history = segValue(form, ".loan-mode") === "history";
  form.querySelector(".loan-anchor-fields").hidden = history;
  form.querySelector(".loan-history-fields").hidden = !history;
  form.querySelector(".loan-history-side").hidden = !history;
  if (!history) form.querySelector(".prepayment-comparison").hidden = true;
  form.querySelector(".reconcile-panel").hidden = !history;
  form.querySelector(".paid").hidden = !history;
  form.classList.toggle("anchor-mode", !history);
  if (!history) form.querySelector(".schedule-panel").hidden = true;
  text(".loan-mode-note", history ? "从头算" : "锚点模式", form);
  const hint = form.querySelector(".loan-hint");
  hint.textContent = history
    ? "保存后从首期开始按此计划重算，并按已过扣款日补齐负债快照。"
    : (loanAccount?.loan ? "从今天起按新条款重算，之前的期次不变。" : "");
  if (history) renderRateChart(form);
}

function buildLoanForm(account) {
  const shell = document.createElement("div");
  shell.innerHTML = `
    <div class="loan-head">
      <div><h1 title="逐期重算与银行对账 · 金额单位：元">房贷还款计划 · <span class="loan-account-name"></span></h1><p>逐期重算与银行对账 · 金额单位：元</p></div>
      <span class="faint">CNY</span>
    </div>
    <form class="loan-form" novalidate>
      <section class="panel preview-panel">
        <div class="ph"><h2>实时预览 · <span class="loan-preview-name"></span></h2><span>随输入实时更新</span></div>
        <div class="pv-grid">
          <div><div class="lab">当前月供</div><div class="kv hero num pv-payment">—</div><div class="pv-note pv-payment-note"></div></div>
          <div><div class="lab">剩余本金</div><div class="kv num pv-balance">—</div><div class="pv-note pv-balance-note"></div></div>
          <div><div class="lab">剩余利息</div><div class="kv num pv-interest">—</div><div class="pv-note pv-interest-note"></div></div>
        </div>
        <p class="prepayment-comparison" role="status" hidden></p>
        <div class="paid">
          <div><div class="lab">截至今天已还</div><b class="num pv-paid-periods">—</b></div>
          <div><div class="lab">已还本金</div><b class="num pv-paid-principal">—</b></div>
          <div><div class="lab">已还利息</div><b class="num pv-paid-interest">—</b></div>
          <div><div class="lab">合计</div><b class="num pv-paid-total">—</b></div>
        </div>
      </section>
      <div class="form-grid">
        <section class="panel form-panel">
          <div class="form-panel-head"><h2>还款计划参数</h2><span class="loan-mode-note">锚点模式</span></div>
          <div class="loan-fields">
            <div class="loan-field"><span>模式</span><div class="loan-mode-slot"></div></div>
            <div class="loan-field"><span>还款方式</span><div class="loan-method-slot"></div></div>
            <label class="loan-field loan-day-count-field" hidden><span>计息基准</span>
              <select class="in loan-day-count">
                <option value="act_360">ACT/360（默认）</option>
                <option value="act_365">ACT/365</option>
              </select>
            </label>
            <div class="loan-anchor-fields"></div>
            <div class="loan-history-fields"></div>
          </div>
          <p class="loan-hint"></p>
          <p class="loan-error" hidden></p>
        </section>
        <section class="panel form-panel loan-history-side">
          <div class="form-panel-head"><h2>利率调整</h2><span>调整当期按实际天数拆分计息</span></div>
          <div class="rate-head"><span>#</span><span>生效日期</span><span>新年利率</span><span>当期本金</span><span></span></div>
          <div class="rate-change-list"></div>
          <button type="button" class="add-rate">+ 添加利率调整</button>
          <div class="rate-chart"></div>
          <h2 class="prepayment-heading">提前还款</h2>
          <div class="prepayment-list"></div>
          <template class="prepayment-template">
            <div class="prepayment-row">
              <label>日期<input class="in prepayment-date" type="date"></label>
              <label>金额（元）<input class="in prepayment-amount" type="text" inputmode="decimal" placeholder="0.00"></label>
              <label>方式<select class="in prepayment-mode">
                <option value="">请选择</option>
                <option value="shorten_periods">缩短期限</option>
                <option value="reduce_payment">减少月供</option>
              </select></label>
              <button type="button" class="btn small" aria-label="删除这笔提前还款">删除</button>
            </div>
          </template>
          <button type="button" class="add-prepayment">+ 添加提前还款</button>
        </section>
      </div>
      <section class="panel reconcile-panel">
        <div class="ph"><h2>贷款对账</h2><span>用银行 App 的几期数字反推调整日期和当期本金算法</span></div>
        <div class="reconcile-body">
          <p class="reconcile-intro">列出所有利率调整当期。已预填 Mio 当前值，请改成银行 App 的月供、本金、利息（可选余额），Mio 会判断是否一致，并给出日期 / 当期本金的建议。</p>
          <div class="reconcile-list"></div>
          <div class="reconcile-actions">
            <button type="button" class="btn pri reconcile-run">开始对账</button>
            <button type="button" class="btn reconcile-apply" hidden>采用建议</button>
            <span class="reconcile-note faint"></span>
          </div>
          <div class="reconcile-result"></div>
        </div>
      </section>
      <section class="panel schedule-panel">
        <div class="ph"><h2>每期明细</h2><span class="schedule-note"></span></div>
        <div class="schedule-scroll">
          <table class="schedule-table">
            <thead><tr><th class="l">期数</th><th>日期</th><th>利率</th><th>月供</th><th>本金</th><th>利息</th><th>余额</th></tr></thead>
            <tbody class="schedule-body"></tbody>
          </table>
        </div>
      </section>
      <div class="form-foot">
        <p>保存后从首期开始按此计划重算，并按已过扣款日补齐负债快照。</p>
        <div class="buttons">
          <button type="button" class="btn loan-cancel">取消</button>
          <button type="button" class="btn pri loan-save" disabled>确认保存</button>
        </div>
      </div>
    </form>
  `;
  shell.querySelector(".loan-account-name").textContent = account.name;
  shell.querySelector(".loan-preview-name").textContent = account.name;
  const form = shell.querySelector(".loan-form");
  form.dataset.accountId = account.account_id;

  const existingHistory = account.loan?.history;
  const terms = account.loan?.terms;
  const today = localToday();
  const defaultPrincipal = account.cash_cents != null ? centsToYuan(account.cash_cents) : "";
  const mode = existingHistory ? "history" : "anchor";
  const method = terms?.method || existingHistory?.method || "equal_installment";
  form.querySelector(".loan-mode-slot").append(segControl("loan-mode", [["anchor", "锚点模式"], ["history", "从头算"]], mode));
  form.querySelector(".loan-method-slot").append(segControl("loan-method", [["equal_installment", "等额本息"], ["equal_principal", "等额本金"], ["interest_only", "先息后本"]], method));

  const dayCountField = form.querySelector(".loan-day-count-field");
  dayCountField.hidden = method !== "interest_only";
  form.querySelector(".loan-day-count").value = existingHistory?.day_count || terms?.day_count || "act_360";

  const anchor = inputElement("loan-anchor", { type: "date" });
  anchor.value = today;
  const principal = inputElement("loan-principal", { type: "text", inputmode: "decimal", placeholder: "1000000.00" });
  principal.value = terms ? centsToYuan(account.loan.balance_cents) : defaultPrincipal;
  const rate = inputElement("loan-rate", { type: "text", inputmode: "decimal", placeholder: "3.10" });
  rate.value = terms?.annual_rate || "";
  const day = inputElement("loan-day", { type: "number", min: 1, max: 31 });
  day.value = String(terms?.payment_day || 1);
  const periods = inputElement("loan-periods", { type: "number", min: 1 });
  periods.value = terms ? String(account.loan.remaining_periods) : "";
  form.querySelector(".loan-anchor-fields").append(
    loanField("起算日", anchor),
    loanField("起算日剩余本金（元）", principal),
    loanField("年利率（%）", rate),
    loanField("每月扣款日（1–31）", day),
    loanField("剩余期数", periods),
  );

  const originalPrincipal = inputElement("loan-principal-history", { type: "text", inputmode: "decimal", placeholder: "1000000.00" });
  originalPrincipal.value = existingHistory ? centsToYuan(existingHistory.original_principal_cents) : "";
  const disbursement = inputElement("loan-disbursement", { type: "date" });
  disbursement.value = existingHistory?.disbursement_date || "";
  const firstDate = inputElement("loan-first-date", { type: "date" });
  firstDate.value = existingHistory?.first_payment_date || today;
  const totalPeriods = inputElement("loan-total-periods", { type: "number", min: 1 });
  totalPeriods.value = existingHistory ? String(existingHistory.total_periods) : "";
  const initialRate = inputElement("loan-initial-rate", { type: "text", inputmode: "decimal", placeholder: "4.90" });
  initialRate.value = existingHistory?.initial_annual_rate || "";
  form.querySelector(".loan-history-fields").append(
    loanField("原始本金（元）", originalPrincipal),
    loanField("放款日（可选）", disbursement),
    loanField("首期还款日", firstDate),
    loanField("总期数", totalPeriods),
    loanField("初始年利率（%）", initialRate),
  );

  for (const change of existingHistory?.rate_changes || []) appendRateRow(form, change);
  for (const payment of existingHistory?.prepayments || []) appendPrepaymentRow(form, payment);
  if (!existingHistory?.rate_changes?.length) renumberRates(form);

  form.addEventListener("click", (event) => {
    const segButton = event.target.closest(".seg button");
    if (segButton) {
      const seg = segButton.closest(".seg");
      setSeg(seg, segButton.dataset.seg);
      if (seg.classList.contains("loan-method")) dayCountField.hidden = seg.dataset.value !== "interest_only";
      if (seg.classList.contains("loan-mode")) syncLoanMode(form);
      schedulePreview();
    }
  });
  form.addEventListener("input", (event) => {
    if (event.target.closest(".reconcile-panel")) {
      const row = event.target.closest(".reconcile-row");
      if (row) reconcileValues.set(row.dataset.date, readReconcileRow(row));
      return;
    }
    if (event.target.closest(".rate-change-row")) renderRateChart(form);
    schedulePreview();
  });
  form.addEventListener("change", (event) => {
    if (event.target.closest(".reconcile-panel")) return;
    schedulePreview();
  });
  form.querySelector(".add-rate").addEventListener("click", () => {
    appendRateRow(form, {});
    const last = form.querySelector(".rate-change-row:last-child .rate-change-date");
    last?.focus();
    schedulePreview();
  });
  form.querySelector(".add-prepayment").addEventListener("click", () => {
    appendPrepaymentRow(form);
    schedulePreview();
  });
  form.querySelector(".loan-cancel").addEventListener("click", () => {
    closeLoanView();
    showView("overview");
  });
  form.querySelector(".loan-save").addEventListener("click", () => saveLoan(form));
  form.querySelector(".reconcile-run").addEventListener("click", () => runReconcile(form));
  form.querySelector(".reconcile-apply").addEventListener("click", () => applyReconcile(form));

  syncLoanMode(form);
  return shell;
}

async function saveLoan(form) {
  const mode = segValue(form, ".loan-mode");
  const read = mode === "history" ? readHistoryForm(form) : readAnchorForm(form);
  if (read.error) {
    showLoanError(form, read.error);
    return;
  }
  if (!read.values) {
    showLoanError(form, "请先填写完整的贷款参数");
    return;
  }
  const save = form.querySelector(".loan-save");
  save.disabled = true;
  showLoanError(form, "");
  try {
    await call(mode === "history" ? "LoanService.SaveHistory" : "LoanService.Save", read.values);
    closeLoanView();
    await showView("overview");
    showStatus("还款计划已保存，已同步该账户负债快照");
  } catch (error) {
    showLoanError(form, errorText(error));
    save.disabled = false;
  }
}

function loanActionButton(account, className) {
  const button = efundNode("button", className || (account.loan ? "btn small" : "btn small warn loan-setup"),
    account.loan ? "修改还款计划" : "设为贷款…");
  button.type = "button";
  button.addEventListener("click", () => openLoanView(account));
  return button;
}

function openLoanView(account) {
  loanAccount = account;
  reconcileValues = new Map();
  reconcileSuggestions = [];
  loanHost.replaceChildren(buildLoanForm(account));
  navLoan.hidden = false;
  showView("loan");
  previewLoanForm();
  window.scrollTo(0, 0);
}

function closeLoanView() {
  loanAccount = null;
  reconcileValues = new Map();
  reconcileSuggestions = [];
  loanHost.replaceChildren();
  navLoan.hidden = true;
}

/* ---------- efund import ---------- */

function efundNode(tag, className, value) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (value != null) node.textContent = value;
  return node;
}

function efundMetaItem(label, value, bad = false) {
  const span = efundNode("span", "meta-item");
  span.append(efundNode("span", "meta-label", label));
  span.append(efundNode("strong", bad ? "bad" : "", value));
  return span;
}

function efundSummaryItem(label, value, note, mono = false) {
  const item = efundNode("div", "summary-item");
  item.append(
    efundNode("span", "summary-label", label),
    efundNode("strong", "summary-value", value),
    efundNode("span", `summary-note${mono ? " num" : ""}`, note),
  );
  return item;
}

function setEfundStep(step) {
  const order = ["select", "preview", "done"];
  const current = Math.max(0, order.indexOf(step));
  for (const [index, item] of efundSteps.entries()) {
    const done = index < current || (step === "done" && index === current);
    item.classList.toggle("done", done);
    item.classList.toggle("on", index === current && step !== "done");
    if (index === current) item.setAttribute("aria-current", "step");
    else item.removeAttribute("aria-current");
  }
}

async function efundToBase64(file) {
  const bytes = new Uint8Array(await file.arrayBuffer());
  let binary = "";
  const chunk = 0x8000;
  for (let i = 0; i < bytes.length; i += chunk) {
    binary += String.fromCharCode(...bytes.subarray(i, Math.min(i + chunk, bytes.length)));
  }
  return btoa(binary);
}

function markEfundDirty() {
  showStatus("映射有改动，点击「保存映射」或直接导入即可保存");
}

function resetEfundSession() {
  const token = efundPreview?.token;
  clearTimeout(efundSaveTimer);
  efundFile = null;
  efundPreview = null;
  efundImportResult = null;
  efundOutcomes = new Map();
  efundBusy = false;
  efundRefreshError = "";
  efundFileInput.value = "";
  efundFileName.textContent = "未选择文件";
  efundPasswordWrap.hidden = true;
  efundPassword.value = "";
  efundParse.disabled = true;
  efundResultRoot.replaceChildren();
  efundUpload.hidden = false;
  setEfundStep("select");
  if (token) void call("EfundService.ClearSession", token).catch(() => {});
}

async function parseEfundFile() {
  if (!efundFile) return;
  const file = efundFile;
  if (file.size > efundMaxFileBytes) {
    showStatus("文件过大：超过 32 MB 上限", "error");
    return;
  }
  efundParse.disabled = true;
  efundPreview = null;
  efundImportResult = null;
  efundOutcomes = new Map();
  efundRefreshError = "";
  efundResultRoot.replaceChildren();
  efundUpload.hidden = false;
  setEfundStep("select");
  showStatus("正在解析文件…", "loading");
  let password = efundPassword.value;
  efundPassword.value = "";
  try {
    const encoded = await efundToBase64(file);
    const preview = await call("EfundService.Preview", encoded, password, file.name);
    password = "";
    if (efundFile !== file) return;
    efundPreview = preview;
    efundImportResult = null;
    renderEfund(efundPreview);
    showStatus("解析完成");
  } catch (error) {
    showStatus(errorText(error), "error");
  } finally {
    password = "";
    efundParse.disabled = !efundFile;
  }
}

function efundSelections() {
  return [...efundResultRoot.querySelectorAll(".efund-map-row")].map((row) => {
    const accountSelect = row.querySelector(".efund-account-select");
    const portfolioSelect = row.querySelector(".efund-portfolio-select");
    const selection = {
      sales_org: row.dataset.sales,
      trade_account: row.dataset.trade,
      mode: "unmapped",
    };
    if (accountSelect.value === "ignore") {
      selection.mode = "ignore";
      return selection;
    }
    if (accountSelect.value === "new") {
      selection.mode = "map";
      selection.account_name = row.querySelector(".efund-account-name").value.trim();
    } else if (accountSelect.value.startsWith("account:")) {
      selection.mode = "map";
      selection.account_id = accountSelect.value.slice("account:".length);
    } else {
      return selection;
    }
    const portfolio = portfolioSelect?.value || "none";
    if (portfolio === "direct") selection.direct = true;
    else if (portfolio === "new") selection.portfolio_name = row.querySelector(".efund-portfolio-name").value.trim();
    else if (portfolio.startsWith("portfolio:")) selection.portfolio_id = portfolio.slice("portfolio:".length);
    return selection;
  });
}

async function saveEfundMapping(silent = false) {
  if (!efundPreview || efundBusy) return false;
  const token = efundPreview.token;
  const selections = efundSelections();
  if (selections.some((selection) => selection.mode === "map" && !selection.account_id && !selection.account_name)) {
    showStatus("请填写新账户名称", "error");
    return false;
  }
  if (selections.some(efundSelectionIncomplete)) {
    showStatus("请选择组合或直接记在账户上", "error");
    return false;
  }
  try {
    const preview = await call("EfundService.Remap", token, selections);
    if (!efundPreview || efundPreview.token !== token) return false;
    efundPreview = preview;
    renderEfund(efundPreview);
    if (!silent) {
      showStatus(efundPreview.mapping_error ? `映射未保存：${efundPreview.mapping_error}` : "映射已保存");
    }
    return true;
  } catch (error) {
    showStatus(errorText(error), "error");
    return false;
  }
}

function scheduleEfundSave() {
  if (efundBusy) return;
  clearTimeout(efundSaveTimer);
  efundSaveTimer = setTimeout(async () => {
    const selections = efundSelections();
    const incomplete = selections.some(efundSelectionIncomplete);
    if (!incomplete) await saveEfundMapping(true);
  }, 350);
}

function efundSelectionIncomplete(selection) {
  if (selection.mode !== "map") return false;
  if (!selection.account_id && !selection.account_name) return true;
  return !selection.direct && !selection.portfolio_id && !selection.portfolio_name;
}

function efundModeBadge(group) {
  if (group.mode === "ignore") return efundNode("span", "efund-tag muted-tag", "已忽略");
  if (group.mode === "new") return efundNode("span", "efund-tag warn-tag", "新建账户");
  if (group.mode === "existing") return efundNode("span", "efund-tag", "已关联");
  return efundNode("span", "efund-tag warn-tag", "未映射");
}

function efundStateBadge(state) {
  if (state === "applied") return efundNode("span", "efund-tag ok-tag", "✓ 已导入");
  if (state === "skipped") return efundNode("span", "efund-tag muted-tag", "之前已导入");
  if (state === "pending") return efundNode("span", "efund-tag warn-tag", "待确认");
  if (state === "failed") return efundNode("span", "efund-tag warn-tag", "导入失败");
  return null;
}

function efundGroupBadge(group, preview) {
  const { state } = groupState(group, preview.targets, efundOutcomes);
  return efundStateBadge(state) || efundModeBadge(group);
}

function renderEfundGroup(group, preview) {
  const card = efundNode("article", "efund-group");
  const head = efundNode("div", "efund-group-head");
  const left = efundNode("div");
  left.append(
    efundNode("h3", "", `${group.sales_org} · ${group.trade_account}`),
    efundNode("p", "efund-sub", `${group.name} · ${group.fund_count} 只 · ${money(group.market_value_cents)}`),
  );
  if (group.top_funds.length) {
    left.append(efundNode("p", "efund-sub", `前几只：${group.top_funds.join("、")}`));
  }
  head.append(left, efundGroupBadge(group, preview));
  card.append(head);

  const row = efundNode("div", "efund-map-row");
  row.dataset.sales = group.sales_org;
  row.dataset.trade = group.trade_account;
  row.append(efundNode("label", "", "账户"));
  const accountSelect = efundNode("select", "efund-select efund-account-select");
  const topAccounts = preview.accounts.filter((account) => !account.parent_id);
  const options = [
    ["unmapped", "未选择"],
    ["ignore", "本次忽略"],
    ["new", "新建账户"],
  ];
  for (const [value, label] of options) {
    const option = document.createElement("option");
    option.value = value;
    option.textContent = label;
    accountSelect.append(option);
  }
  for (const account of topAccounts) {
    const option = document.createElement("option");
    option.value = `account:${account.id}`;
    option.textContent = account.name;
    accountSelect.append(option);
  }
  if (group.mode === "ignore") accountSelect.value = "ignore";
  else if (group.mode === "existing") accountSelect.value = `account:${group.top_account_id}`;
  else accountSelect.value = "unmapped";
  row.append(accountSelect);

  const nameInput = document.createElement("input");
  nameInput.type = "text";
  nameInput.className = "efund-account-name";
  nameInput.placeholder = "新账户名称";
  nameInput.hidden = accountSelect.value !== "new";
  row.append(nameInput);

  const portfolioSelect = efundNode("select", "efund-select efund-portfolio-select");
  const portfolioName = document.createElement("input");
  portfolioName.type = "text";
  portfolioName.className = "efund-portfolio-name";
  portfolioName.placeholder = "新组合名称";
  const portfolioNote = efundNode("span", "efund-hint");
  row.append(efundNode("label", "", "组合"), portfolioSelect, portfolioName, portfolioNote);

  function currentTop() {
    if (accountSelect.value.startsWith("account:")) {
      return preview.accounts.find((account) => account.id === accountSelect.value.slice("account:".length)) || null;
    }
    return null;
  }

  function fillPortfolioOptions(initialValue) {
    const top = currentTop();
    const choices = portfolioChoices(top);
    portfolioSelect.replaceChildren();
    const none = document.createElement("option");
    none.value = "none";
    none.textContent = "请选择组合";
    portfolioSelect.append(none);
    if (accountSelect.value === "new" || choices.allowDirect) {
      const direct = document.createElement("option");
      direct.value = "direct";
      direct.textContent = "直接记在账户上";
      portfolioSelect.append(direct);
    }
    if (accountSelect.value === "new" || choices.allowNew) {
      const create = document.createElement("option");
      create.value = "new";
      create.textContent = "新建组合";
      portfolioSelect.append(create);
    }
    portfolioNote.textContent = choices.note;
    portfolioNote.hidden = !choices.note;
    if (top) {
      for (const portfolio of preview.accounts.filter((account) => account.parent_id === top.id)) {
        const option = document.createElement("option");
        option.value = `portfolio:${portfolio.id}`;
        option.textContent = portfolio.name;
        portfolioSelect.append(option);
      }
    }
    if (initialValue && [...portfolioSelect.options].some((option) => option.value === initialValue)) {
      portfolioSelect.value = initialValue;
    } else if (accountSelect.value === "new") {
      portfolioSelect.value = "direct";
    } else if (portfolioSelect.value === "direct" && top?.has_children) {
      portfolioSelect.value = "none";
    }
    updatePortfolioInputs();
  }

  function updatePortfolioInputs() {
    const mappingVisible = accountSelect.value.startsWith("account:") || accountSelect.value === "new";
    portfolioSelect.hidden = !mappingVisible;
    portfolioName.hidden = !mappingVisible || portfolioSelect.value !== "new";
    if (!portfolioName.hidden) portfolioName.focus();
  }

  const initialPortfolio = group.direct
    ? "direct"
    : group.portfolio_id
      ? `portfolio:${group.portfolio_id}`
      : "none";
  fillPortfolioOptions(initialPortfolio);
  if (group.issue) row.append(efundNode("span", "efund-issue", group.issue));
  card.append(row);

  accountSelect.addEventListener("change", () => {
    nameInput.hidden = accountSelect.value !== "new";
    if (!nameInput.hidden) nameInput.focus();
    fillPortfolioOptions("");
    markEfundDirty();
    scheduleEfundSave();
  });
  nameInput.addEventListener("change", () => {
    markEfundDirty();
    scheduleEfundSave();
  });
  portfolioSelect.addEventListener("change", () => {
    updatePortfolioInputs();
    markEfundDirty();
    scheduleEfundSave();
  });
  portfolioName.addEventListener("change", () => {
    markEfundDirty();
    scheduleEfundSave();
  });

  if (group.holdings.length) {
    const details = efundNode("details", "efund-details");
    details.append(efundNode("summary", "", `持仓明细（${group.holdings.length} 条）`));
    const table = efundNode("table", "efund-holdings");
    const thead = document.createElement("thead");
    const headRow = document.createElement("tr");
    for (const label of ["基金", "代码", "份额", "净值", "市值", "净值日期"]) {
      headRow.append(efundNode("th", "", label));
    }
    thead.append(headRow);
    const tbody = document.createElement("tbody");
    for (const holding of group.holdings) {
      const tr = document.createElement("tr");
      for (const [value, className, label] of [
        [holding.fund_name, "", ""],
        [holding.fund_code, "num", "代码"],
        [holding.quantity, "num", "份额"],
        [holding.nav, "num", "净值"],
        [money(holding.market_value_cents), "num", "市值"],
        [holding.nav_date, "num", "净值日期"],
      ]) {
        const td = efundNode("td", className, value);
        if (label) td.dataset.label = label;
        tr.append(td);
      }
      tbody.append(tr);
    }
    table.append(thead, tbody);
    details.append(table);
    card.append(details);
  }
  return card;
}

function renderEfundTarget(target, preview) {
  const outcome = efundOutcomes.get(target.account_id) || null;
  const state = targetState(target, outcome);
  const card = efundNode("article", "efund-target");
  const head = efundNode("div", "efund-target-head");
  const left = efundNode("div");
  const title = efundNode("h3", "", target.account_name);
  if (target.group_count > 1) title.append(efundNode("span", "efund-tag muted-tag", `合并 ${target.group_count} 个交易账户`));
  const badge = efundStateBadge(state);
  if (badge) title.append(badge);
  if (state === "skipped" && target.imported_status) {
    title.append(efundNode("span", "efund-tag muted-tag", target.imported_status));
  }
  left.append(title);
  left.append(efundNode("p", "efund-sub",
    `${target.fund_count} 只基金 · ${money(target.market_value_cents)}${target.previous_as_of ? ` · 对比 ${target.previous_as_of}` : " · 无历史快照"}`));
  if (target.cash_cents != null) {
    left.append(efundNode("p", "efund-sub", `现金沿用上次：${money(target.cash_cents)}`));
  }
  head.append(left);
  card.append(head);

  const diff = efundNode("ul", "diff");
  renderDiff(diff, target.diff);
  card.append(diff);

  if (target.holdings.length) {
    const details = efundNode("details", "efund-details");
    details.append(efundNode("summary", "", `账户持仓（合并后 ${target.holdings.length} 条）`));
    const table = efundNode("table", "efund-holdings");
    const thead = document.createElement("thead");
    const headRow = document.createElement("tr");
    for (const label of ["基金", "代码", "份额", "市值", "备注"]) {
      headRow.append(efundNode("th", "", label));
    }
    thead.append(headRow);
    const tbody = document.createElement("tbody");
    for (const item of target.holdings) {
      const tr = document.createElement("tr");
      for (const [value, className, label] of [
        [item.name, "", ""],
        [item.code || "", "num", "代码"],
        [item.quantity || "", "num", "份额"],
        [money(item.market_value_cents), "num", "市值"],
        [item.note || "", "", "备注"],
      ]) {
        const td = efundNode("td", className, value);
        if (label) td.dataset.label = label;
        tr.append(td);
      }
      tbody.append(tr);
    }
    table.append(thead, tbody);
    details.append(table);
    card.append(details);
  }

  if (target.anomalies.length) {
    const warning = efundNode("div", "efund-warning");
    warning.append(efundNode("strong", "", "导入后会进入待确认："));
    for (const anomaly of target.anomalies) {
      warning.append(efundNode("div", "", `· ${anomaly.message}`));
    }
    card.append(warning);
  }
  const actions = efundNode("div", "efund-actions");
  if (target.group_count > 1) {
    actions.append(efundNode("span", "efund-hint", `该目标合并 ${target.group_count} 个交易账户，会一并导入`));
  }
  if (state === "applied" && outcome?.snapshot_id) {
    const undo = efundNode("button", "btn efund-undo-run", "撤销本次导入");
    undo.type = "button";
    undo.disabled = efundBusy;
    undo.addEventListener("click", () => undoEfund(outcome));
    actions.append(undo);
  } else if (state === "pending") {
    const go = efundNode("button", "btn text", "去待确认");
    go.type = "button";
    go.addEventListener("click", () => showView("pending"));
    actions.append(go);
    const done = efundNode("button", "btn", "已进入待确认");
    done.type = "button";
    done.disabled = true;
    actions.append(done);
  } else if (state === "skipped") {
    const done = efundNode("button", "btn efund-import-run", "之前已导入");
    done.type = "button";
    done.disabled = true;
    if (target.imported_status) done.title = `已在 ${target.imported_status} 中`;
    actions.append(done);
  } else if (state === "applied") {
    const done = efundNode("button", "btn efund-import-run", "已导入");
    done.type = "button";
    done.disabled = true;
    actions.append(done);
  } else {
    const button = efundNode("button", `btn ${state === "failed" ? "" : "pri "}efund-import-run`.trim(), state === "failed" ? "重试导入这一组" : "导入并确认这一组");
    button.type = "button";
    button.disabled = preview.blocked_by_data || efundBusy;
    if (preview.blocked_by_data) button.title = preview.block_reason;
    button.addEventListener("click", () => importEfundTarget(target));
    actions.append(button);
  }
  card.append(actions);
  return card;
}

function renderEfundResults() {
  if (!efundOutcomes.size) return null;
  const results = [...efundOutcomes.values()];
  const panel = efundNode("section", "panel efund-results");
  const count = (status) => results.filter((result) => result.status === status).length;
  const head = efundNode("div", "ph");
  head.append(
    efundNode("h2", "", "本次会话导入结果"),
    efundNode("span", "", `${results.length} 个目标已处理`),
  );
  panel.append(head);
  const body = efundNode("div", "efund-results-body");
  body.append(efundNode("p", "efund-result-message",
    `已生效 ${count("applied")} · 待确认 ${count("pending")} · 之前已导入 ${count("skipped")} · 失败 ${count("failed")} · 已撤销 ${count("undone")}`));
  if (efundRefreshError) {
    body.append(efundNode("p", "efund-warning", efundRefreshError));
  }
  for (const result of results) {
    const row = efundNode("div", "efund-result-row");
    const head = efundNode("div", "efund-result-head");
    const left = efundNode("div");
    const title = efundNode("h3", "", result.account_name);
    const labels = {
      applied: ["已生效", "efund-tag"],
      pending: ["待确认", "efund-tag warn-tag"],
      skipped: ["之前已导入", "efund-tag muted-tag"],
      failed: ["失败", "efund-tag warn-tag"],
      undone: ["已撤销", "efund-tag muted-tag"],
    };
    const label = labels[result.status] || [result.status, "efund-tag muted-tag"];
    title.append(efundNode("span", label[1], label[0]));
    left.append(title);
    if (result.message) left.append(efundNode("p", "efund-result-message", result.message));
    for (const anomaly of result.anomalies || []) {
      left.append(efundNode("p", "efund-result-message", `· ${anomaly}`));
    }
    head.append(left);

    const actions = efundNode("div", "efund-actions");
    if (result.status === "applied") {
      const undo = efundNode("button", "btn", "撤销本次快照");
      undo.type = "button";
      undo.disabled = efundBusy;
      undo.addEventListener("click", () => undoEfund(result));
      actions.append(undo);
    } else if (result.status === "pending") {
      const go = efundNode("button", "btn text", "去待确认");
      go.type = "button";
      go.addEventListener("click", () => showView("pending"));
      actions.append(go);
    }
    row.append(head, actions);
    body.append(row);
  }
  for (const warning of efundImportResult?.warnings || []) {
    body.append(efundNode("p", "efund-result-message", warning));
  }
  panel.append(body);
  return panel;
}

async function importEfund() {
  if (efundBusy) return;
  const saved = await saveEfundMapping(true);
  if (!saved) return;
  if (!efundPreview?.can_import) {
    showStatus(efundPreview?.block_reason || "当前不能导入", "error");
    return;
  }
  await runEfundImport(async () => call("EfundService.Import", efundPreview.token));
}

async function importEfundTarget(target) {
  if (efundBusy) return;
  const key = target.key;
  const saved = await saveEfundMapping(true);
  if (!saved) return;
  if (efundPreview?.blocked_by_data) {
    showStatus(efundPreview.block_reason || "文件校验未通过", "error");
    return;
  }
  if (!efundPreview?.targets.some((item) => item.key === key)) {
    showStatus("目标已变化，请保存映射后重试", "error");
    return;
  }
  await runEfundImport(async () => call("EfundService.ImportTarget", efundPreview.token, key));
}

async function runEfundImport(action) {
  const token = efundPreview?.token;
  if (!token) return;
  efundBusy = true;
  efundRefreshError = "";
  efundResultRoot.querySelectorAll("button, select, input").forEach((element) => {
    element.disabled = true;
  });
  showStatus("正在导入…", "loading");
  try {
    const result = await action();
    if (!efundPreview || efundPreview.token !== token) return;
    efundImportResult = result;
    mergeResults(efundOutcomes, efundImportResult?.results);
    try {
      const preview = await call("EfundService.Refresh", token);
      if (!efundPreview || efundPreview.token !== token) return;
      efundPreview = preview;
    } catch (error) {
      efundRefreshError = `预览刷新失败：${errorText(error)}`;
    }
    try {
      await reloadOverview();
    } catch (error) {
      efundRefreshError = `${efundRefreshError}${efundRefreshError ? "；" : ""}总览刷新失败：${errorText(error)}`;
    }
    try {
      await reloadPending();
    } catch (error) {
      efundRefreshError = `${efundRefreshError}${efundRefreshError ? "；" : ""}待确认刷新失败：${errorText(error)}`;
    }
    const summary = efundPreview
      ? importSummary(efundPreview.groups, efundPreview.targets, efundOutcomes)
      : null;
    if (summary?.done) hideStatus();
    else showStatus(efundImportResult.summary || "导入完成");
  } catch (error) {
    showStatus(errorText(error), "error");
  } finally {
    efundBusy = false;
    if (efundPreview?.token === token) renderEfund(efundPreview);
  }
}

async function undoEfundSnapshot(snapshotID, message, onSuccess) {
  if (efundBusy) return;
  const token = efundPreview?.token;
  if (!token || !snapshotID) return;
  efundBusy = true;
  efundRefreshError = "";
  try {
    await call("EfundService.UndoSnapshot", snapshotID);
    onSuccess?.();
    if (!efundPreview || efundPreview.token !== token) return;
    if (efundPreview) {
      try {
        const preview = await call("EfundService.Refresh", token);
        if (!efundPreview || efundPreview.token !== token) return;
        efundPreview = preview;
      } catch (error) {
        efundRefreshError = `预览刷新失败：${errorText(error)}`;
      }
    }
    try {
      await reloadOverview();
    } catch (error) {
      efundRefreshError = `${efundRefreshError}${efundRefreshError ? "；" : ""}总览刷新失败：${errorText(error)}`;
    }
    try {
      await reloadPending();
    } catch (error) {
      efundRefreshError = `${efundRefreshError}${efundRefreshError ? "；" : ""}待确认刷新失败：${errorText(error)}`;
    }
    showStatus(message);
  } catch (error) {
    showStatus(errorText(error), "error");
  } finally {
    efundBusy = false;
    if (efundPreview?.token === token) renderEfund(efundPreview);
  }
}

function undoEfund(result) {
  return undoEfundSnapshot(result.snapshot_id, "已撤销本次快照", () => {
    result.status = "undone";
    result.message = "已撤销该次导入快照";
  });
}

function undoPreviousEfund(entry) {
  const { snapshotID, canUndo } = priorImportUndo(entry);
  if (!canUndo) return;
  const accountID = entry.outcome?.account_id || entry.target?.account_id;
  return undoEfundSnapshot(snapshotID, "已撤销之前那次的导入，可重新导入该组", () => {
    if (accountID) efundOutcomes.delete(accountID);
  });
}

function efundGroupedRows(rows, state) {
  const grouped = new Map();
  for (const row of rows) {
    if (row.state !== state) continue;
    const key = row.outcome?.account_id || row.target?.account_id || `${row.group.sales_org}·${row.group.trade_account}`;
    const entry = grouped.get(key) || {
      name: row.target?.account_name || row.outcome?.account_name || row.group.name,
      outcome: row.outcome,
      target: row.target,
      groups: 0,
      cents: 0,
      message: row.outcome?.message || "",
    };
    entry.groups += 1;
    entry.cents += row.group.market_value_cents || 0;
    grouped.set(key, entry);
  }
  return [...grouped.values()];
}

function renderEfundComplete(preview, summary) {
  const { counts } = summary;
  const panel = efundNode("section", "panel efund-complete");
  const head = efundNode("div", "ph");
  head.append(efundNode("h2", "", "导入完成"), efundNode("span", "", preview.file_name));
  panel.append(head);

  const totals = efundNode("div", "import-summary");
  totals.append(
    efundSummaryItem("已生效", `${counts.applied} 组`, money(counts.appliedCents), true),
    efundSummaryItem("待确认", `${counts.pending} 组`, "需要逐条确认"),
    efundSummaryItem("已忽略", `${counts.ignored} 组`, "未写入数据"),
    efundSummaryItem("之前已导入 / 失败", `${counts.skipped + counts.failed} 组`, "未改变现有快照"),
  );
  panel.append(totals);
  if (efundRefreshError) panel.append(efundNode("p", "efund-warning", efundRefreshError));
  if (preview.mapping_error) {
    panel.append(efundNode("p", "efund-warning warning", `映射未保存：${preview.mapping_error}`));
  }

  const applied = efundGroupedRows(summary.rows, "applied");
  if (applied.length) {
    panel.append(efundNode("h3", "complete-group-title", `已生效 · ${applied.length} 个目标`));
  }
  for (const entry of applied) {
    const row = efundNode("div", "efund-result-row");
    const headRow = efundNode("div", "efund-result-head");
    const left = efundNode("div");
    const title = efundNode("h3", "", entry.name);
    title.append(efundNode("span", "efund-tag ok-tag", "✓ 已导入"));
    left.append(title, efundNode("p", "efund-result-message", `${entry.groups} 组 · ${money(entry.cents)}`));
    headRow.append(left);
    const actions = efundNode("div", "efund-actions");
    if (entry.outcome?.snapshot_id) {
      const undo = efundNode("button", "btn", "撤销");
      undo.type = "button";
      undo.disabled = efundBusy;
      undo.addEventListener("click", () => undoEfund(entry.outcome));
      actions.append(undo);
    }
    row.append(headRow, actions);
    panel.append(row);
  }

  const pending = efundGroupedRows(summary.rows, "pending");
  if (pending.length) {
    panel.append(efundNode("h3", "complete-group-title", `待确认 · ${pending.length} 个目标`));
  }
  for (const entry of pending) {
    const row = efundNode("div", "efund-result-row");
    const headRow = efundNode("div", "efund-result-head");
    const left = efundNode("div");
    const title = efundNode("h3", "", entry.name);
    title.append(efundNode("span", "efund-tag warn-tag", "待确认"));
    left.append(title);
    const message = entry.outcome?.status === "skipped"
      ? "这次导入还在待确认里"
      : entry.message || entry.target?.imported_status;
    if (message) left.append(efundNode("p", "efund-result-message", message));
    headRow.append(left);
    const actions = efundNode("div", "efund-actions");
    const go = efundNode("button", "btn text", "去待确认");
    go.type = "button";
    go.addEventListener("click", () => showView("pending"));
    actions.append(go);
    row.append(headRow, actions);
    panel.append(row);
  }

  const skipped = efundGroupedRows(summary.rows, "skipped");
  if (skipped.length) {
    panel.append(efundNode("h3", "complete-group-title", `之前已导入 · ${skipped.length} 个目标`));
  }
  for (const entry of skipped) {
    const row = efundNode("div", "efund-result-row");
    const headRow = efundNode("div", "efund-result-head");
    const left = efundNode("div");
    const title = efundNode("h3", "", entry.name);
    title.append(efundNode("span", "efund-tag muted-tag", "之前已导入"));
    left.append(title);
    const message = entry.message || entry.target?.imported_status || "之前已导入：该账户已有同日期快照";
    left.append(efundNode("p", "efund-result-message", message));
    const prior = priorImportUndo(entry);
    if (prior.pending) {
      left.append(efundNode("p", "efund-result-message", "这次导入还在待确认里"));
    } else if (prior.source && !prior.canUndo) {
      left.append(efundNode("p", "efund-result-message", "该日快照来自其他来源，不在这里撤销"));
    }
    headRow.append(left);
    const actions = efundNode("div", "efund-actions");
    if (prior.pending) {
      const go = efundNode("button", "btn text", "去待确认");
      go.type = "button";
      go.addEventListener("click", () => showView("pending"));
      actions.append(go);
    } else if (prior.canUndo) {
      const undo = efundNode("button", "btn", "撤销之前导入");
      undo.type = "button";
      undo.disabled = efundBusy;
      undo.addEventListener("click", () => undoPreviousEfund(entry));
      actions.append(undo);
    }
    row.append(headRow, actions);
    panel.append(row);
  }

  const actions = efundNode("div", "efund-actions");
  const home = efundNode("button", "btn", "回首页");
  home.type = "button";
  home.addEventListener("click", () => showView("overview"));
  actions.append(home);
  if (counts.pending > 0) {
    const go = efundNode("button", "btn pri", "去待确认");
    go.type = "button";
    go.addEventListener("click", () => showView("pending"));
    actions.append(go);
  }
  const again = efundNode("button", "btn", "再导入一个文件");
  again.type = "button";
  again.addEventListener("click", () => {
    resetEfundSession();
    efundFileInput.click();
  });
  actions.append(again);
  panel.append(actions);
  return panel;
}

function renderEfund(preview) {
  efundResultRoot.replaceChildren();
  if (!preview) return;
  const summary = importSummary(preview.groups, preview.targets, efundOutcomes);
  efundUpload.hidden = summary.done;
  setEfundStep(summary.done ? "done" : "preview");
  if (summary.done) {
    efundResultRoot.append(renderEfundComplete(preview, summary));
    return;
  }

  const metaPanel = efundNode("section", "panel efund-meta-panel");
  const metaHead = efundNode("div", "ph");
  metaHead.append(efundNode("h2", "", "文件信息"), efundNode("span", "", preview.file_name));
  metaPanel.append(metaHead);
  const meta = efundNode("div", "efund-meta efund-file-meta");
  meta.append(
    efundMetaItem("份额日期", preview.meta.share_date || "—"),
    efundMetaItem("打印时间", preview.meta.print_time || "—"),
  );
  if (preview.meta.total_records == null) {
    meta.append(efundMetaItem("记录数", `未提供，实际 ${preview.meta.actual_rows} 行`, true));
  } else {
    const bad = !preview.meta.records_match;
    const mark = bad ? "✗" : "✓";
    meta.append(efundMetaItem("记录数", `${preview.meta.total_records} / ${preview.meta.actual_rows} ${mark}`, bad));
  }
  if (preview.meta.nav_date_mismatch_funds > 0) {
    meta.append(efundMetaItem("净值日期不一致", `${preview.meta.nav_date_mismatch_funds} 只`, false));
  }
  metaPanel.append(meta);
  const totals = efundNode("div", "efund-meta efund-totals");
  totals.append(
    efundMetaItem("文件总计", money(preview.file_total_cents)),
    efundMetaItem("已映射小计", money(preview.total_market_value_cents)),
    efundMetaItem("已忽略", money(preview.ignored_total_cents)),
    efundMetaItem("未映射", money(preview.unmapped_total_cents)),
  );
  metaPanel.append(totals);

  if (preview.warnings.length) {
    const warnings = efundNode("ul", "efund-warnings");
    for (const warning of preview.warnings) {
      const item = efundNode("li", `efund-warning ${warning.severity}`);
      item.append(
        efundNode("span", "efund-warning-label", warningSeverityLabels[warning.severity] || "提示"),
        document.createTextNode(warning.message),
      );
      warnings.append(item);
    }
    metaPanel.append(warnings);
  }
  efundResultRoot.append(metaPanel);

  const groupsPanel = efundNode("section", "panel efund-groups-panel");
  const groupsHead = efundNode("div", "ph");
  groupsHead.append(efundNode("h2", "", "交易账户"), efundNode("span", "", `${preview.groups.length} 个`));
  groupsPanel.append(groupsHead);
  const unresolved = preview.groups.filter((group) => group.mode === "unmapped");
  const resolved = preview.groups.filter((group) => group.mode !== "unmapped");
  for (const group of unresolved) groupsPanel.append(renderEfundGroup(group, preview));
  if (resolved.length) {
    const details = efundNode("details", "efund-details efund-resolved");
    details.append(efundNode("summary", "", `已映射 / 已忽略（${resolved.length} 个，点击展开）`));
    for (const group of resolved) details.append(renderEfundGroup(group, preview));
    groupsPanel.append(details);
  }
  efundResultRoot.append(groupsPanel);

  if (preview.targets.length) {
    const targetsPanel = efundNode("section", "panel efund-targets-panel");
    const targetsHead = efundNode("div", "ph");
    targetsHead.append(
      efundNode("h2", "", "按账户汇总"),
      efundNode("span", "", `${money(preview.total_market_value_cents)} · ${preview.total_holding_count} 条持仓`),
    );
    targetsPanel.append(targetsHead);
    const targets = efundNode("div", "efund-targets");
    for (const target of preview.targets) targets.append(renderEfundTarget(target, preview));
    targetsPanel.append(targets);
    efundResultRoot.append(targetsPanel);
  }

  const actions = efundNode("section", "panel efund-write-panel");
  const actionsHead = efundNode("div", "ph");
  actionsHead.append(efundNode("h2", "", "写入"), efundNode("span", "", "走现有快照确认流程"));
  actions.append(actionsHead);
  if (!preview.can_import) {
    actions.append(efundNode("p", "efund-block", preview.block_reason || "当前不能导入"));
  } else {
    actions.append(efundNode("p", "efund-hint", "默认直接生效。开启大额变动确认后，异常快照会进入「待确认」。"));
  }
  const buttons = efundNode("div", "efund-actions");
  const save = efundNode("button", "btn efund-save-map", "保存映射");
  save.type = "button";
  save.disabled = efundBusy;
  save.addEventListener("click", () => saveEfundMapping(false));
  const run = efundNode("button", "btn pri efund-import-run", "全部导入并确认");
  run.type = "button";
  run.disabled = !preview.can_import || efundBusy || !preview.targets.some((target) => !target.already_imported);
  if (preview.block_reason) run.title = preview.block_reason;
  run.addEventListener("click", importEfund);
  buttons.append(save, run);
  actions.append(buttons);
  efundResultRoot.append(actions);

  const results = renderEfundResults();
  if (results) efundResultRoot.append(results);
}

efundFileInput.addEventListener("change", () => {
  clearTimeout(efundSaveTimer);
  efundFile = efundFileInput.files?.[0] || null;
  efundFileInput.value = "";
  efundPreview = null;
  efundImportResult = null;
  efundOutcomes = new Map();
  efundRefreshError = "";
  efundResultRoot.replaceChildren();
  efundUpload.hidden = false;
  setEfundStep("select");
  efundFileName.textContent = efundFile ? efundFile.name : "未选择文件";
  efundPasswordWrap.hidden = !(efundFile && efundFile.name.toLowerCase().endsWith(".zip"));
  efundPassword.value = "";
  efundParse.disabled = !efundFile;
  if (efundFile) showStatus("文件已选择，点击「解析」");
});

efundParse.addEventListener("click", parseEfundFile);

/* ---------- account management ---------- */

let renamingMemberID = "";
let deletingMemberID = "";
let familyBusy = false;

function showFamilyError(element, message) {
  element.textContent = message;
  element.hidden = false;
}

function hideFamilyError(element) {
  element.textContent = "";
  element.hidden = true;
}

function currentAccountScopeTabs(tree = accountTree) {
  return accountScopeTabs(tree?.members || [], tree?.accounts || [], tree?.portfolios || []);
}

function scopedAccountTree(tree) {
  const filtered = filterAccountTree(tree.accounts, tree.portfolios, accountScope);
  return {
    ...tree,
    accounts: filtered.accounts,
    portfolios: filtered.portfolios,
    overviewAccounts: filterOverviewAccounts(tree.overviewAccounts || [], filtered.accounts, filtered.portfolios),
  };
}

function renderAccountScopeView() {
  if (!accountTree) return;
  renderAccountScopeTabs(accountTree);
  renderAccountTree(scopedAccountTree(accountTree));
  fillAccountOptions(accountTree);
}

function renderAccountScopeTabs(tree) {
  const tabs = currentAccountScopeTabs(tree);
  manageHint.textContent = accountScope
    ? "按成员查看时暂停调整顺序，切回「全部」后可拖动 ⋮⋮ 调整"
    : "手动顺序下可拖动 ⋮⋮ 调整，只在同组内移动";
  const buttons = tabs.map((tab) => {
    const button = document.createElement("button");
    button.type = "button";
    button.className = `scope-tab${tab.scope === accountScope ? " on" : ""}`;
    button.dataset.scope = tab.scope;
    button.textContent = tab.label;
    button.setAttribute("aria-pressed", String(tab.scope === accountScope));
    button.addEventListener("click", () => {
      if (accountScope === tab.scope) return;
      accountScope = tab.scope;
      renderAccountScopeView();
      accountsScopeHost.querySelector(`[data-scope="${CSS.escape(tab.scope)}"]`)?.focus();
    });
    return button;
  });
  const add = document.createElement("button");
  add.type = "button";
  add.id = "account-member-add-open";
  add.className = "scope-tab scope-add";
  add.textContent = "＋ 添加成员";
  add.setAttribute("aria-label", "添加家庭成员");
  add.setAttribute("aria-haspopup", "dialog");
  add.setAttribute("aria-controls", "family-member-add-panel");
  add.addEventListener("click", openMemberAdd);
  accountsScopeHost.replaceChildren(...buttons, add);
}

function openMemberAdd() {
  if (familyBusy) return;
  familyMemberAddForm.reset();
  hideFamilyError(familyMemberAddError);
  familyMemberAddPanel.showModal();
  familyMemberAddForm.elements.name.focus();
}

function renderFamilyMembers(tree) {
  const members = tree?.members || [];
  familyMembersHost.replaceChildren();
  familyMembersNote.textContent = `${members.length} 位成员`;
  for (const member of members) {
    const row = efundNode("div", "family-member-row");
    row.dataset.memberId = member.id;
    const name = efundNode("strong", "family-member-name", member.name);
    const count = member.account_count || 0;
    const meta = efundNode("span", "family-member-meta", count > 0 ? `${count} 个账户 · 先改归属` : "未使用");
    const actions = efundNode("div", "family-member-actions");
    const rename = efundNode("button", "btn small", "重命名");
    rename.type = "button";
    rename.dataset.renameMember = member.id;
    rename.setAttribute("aria-label", `重命名${member.name}`);
    rename.addEventListener("click", () => openMemberRename(member));
    const remove = efundNode("button", `btn small${deletingMemberID === member.id ? " danger" : ""}`,
      deletingMemberID === member.id ? "再点一次确认删除" : "删除");
    remove.type = "button";
    remove.dataset.deleteMember = member.id;
    remove.setAttribute("aria-label", `删除${member.name}`);
    remove.disabled = count > 0;
    remove.title = count > 0 ? `该成员名下还有 ${count} 个账户，请先改归属` : "";
    remove.addEventListener("click", () => deleteMember(member));
    actions.append(rename, remove);
    row.append(name, meta, actions);
    familyMembersHost.append(row);
  }
}

function openMemberRename(member) {
  if (familyBusy) return;
  renamingMemberID = member.id;
  deletingMemberID = "";
  familyMemberRenameForm.reset();
  familyMemberRenameForm.elements.name.value = member.name;
  hideFamilyError(familyMemberRenameError);
  familyMemberPanel.showModal();
  familyMemberRenameForm.elements.name.focus();
  familyMemberRenameForm.elements.name.select();
}

async function deleteMember(member) {
  if (familyBusy || member.account_count > 0) return;
  if (deletingMemberID !== member.id) {
    deletingMemberID = member.id;
    renderFamilyMembers(accountTree);
    return;
  }
  familyBusy = true;
  hideFamilyError(familyMemberError);
  try {
    await call("AccountService.DeleteFamilyMember", member.id);
    if (overviewScope === member.name) overviewScope = "";
    if (accountScope === member.name) accountScope = "";
    deletingMemberID = "";
    await reloadAccounts();
    showStatus(`已删除成员 ${member.name}`);
  } catch (error) {
    deletingMemberID = "";
    renderFamilyMembers(accountTree);
    showFamilyError(familyMemberError, errorText(error));
  } finally {
    familyBusy = false;
  }
}

familyMemberAddForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  if (familyBusy) return;
  const input = familyMemberAddForm.elements.name;
  const name = input.value.trim();
  if (!name) {
    showFamilyError(familyMemberAddError, "成员名称不能为空");
    return;
  }
  familyBusy = true;
  deletingMemberID = "";
  hideFamilyError(familyMemberAddError);
  try {
    const member = await call("AccountService.AddFamilyMember", name);
    input.value = "";
    await reloadAccounts();
    familyMemberAddPanel.close();
    showStatus(`已添加成员 ${member?.name || name}`);
  } catch (error) {
    showFamilyError(familyMemberAddError, errorText(error));
  } finally {
    familyBusy = false;
  }
});

familyMemberAddForm.querySelector(".edit-close").addEventListener("click", () => familyMemberAddPanel.close());
familyMemberAddForm.querySelector(".family-member-cancel").addEventListener("click", () => familyMemberAddPanel.close());
familyMemberAddPanel.addEventListener("cancel", (event) => {
  if (familyBusy) event.preventDefault();
});
familyMemberAddPanel.addEventListener("click", (event) => {
  if (event.target === familyMemberAddPanel && !familyBusy) familyMemberAddPanel.close();
});
familyMemberAddPanel.addEventListener("close", () => {
  document.getElementById("account-member-add-open")?.focus();
});

familyMemberRenameForm.querySelector(".edit-close").addEventListener("click", () => familyMemberPanel.close());
familyMemberRenameForm.querySelector(".family-member-cancel").addEventListener("click", () => familyMemberPanel.close());
familyMemberPanel.addEventListener("cancel", (event) => {
  if (familyBusy) event.preventDefault();
});
familyMemberPanel.addEventListener("click", (event) => {
  if (event.target === familyMemberPanel && !familyBusy) familyMemberPanel.close();
});
familyMemberPanel.addEventListener("close", () => {
  const trigger = renamingMemberID && familyMembersHost.querySelector(`[data-rename-member="${CSS.escape(renamingMemberID)}"]`);
  renamingMemberID = "";
  (trigger || document.getElementById("account-create-open"))?.focus();
});

familyMemberRenameForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  if (familyBusy) return;
  const member = (accountTree?.members || []).find((item) => item.id === renamingMemberID);
  const name = familyMemberRenameForm.elements.name.value.trim();
  if (!member) {
    familyMemberPanel.close();
    return;
  }
  if (!name) {
    showFamilyError(familyMemberRenameError, "成员名称不能为空");
    return;
  }
  if (name === member.name) {
    familyMemberPanel.close();
    return;
  }
  familyBusy = true;
  hideFamilyError(familyMemberRenameError);
  try {
    await call("AccountService.RenameFamilyMember", member.id, name);
    if (overviewScope === member.name) overviewScope = name;
    if (accountScope === member.name) accountScope = name;
    await reloadAccounts();
    familyMemberPanel.close();
    showStatus("成员已重命名");
  } catch (error) {
    showFamilyError(familyMemberRenameError, errorText(error));
  } finally {
    familyBusy = false;
  }
});

function accountItem(id) {
  if (!accountTree) return null;
  return [...accountTree.accounts, ...accountTree.portfolios].find((item) => item.id === id) || null;
}

function accountLabel(item) {
  if (!item) return "";
  if (!item.parent_id) return `账户：${item.name}`;
  const parent = accountItem(item.parent_id);
  return `组合：${parent?.name || "?"} / ${item.name}`;
}

function openPortfolioCreate(parentId) {
  const select = portfolioCreateForm.elements.parent_id;
  if (parentId && [...select.options].some((option) => option.value === parentId)) {
    select.value = parentId;
  }
  portfolioCreatePanel.hidden = false;
  portfolioCreatePanel.scrollIntoView({ behavior: "smooth", block: "center" });
  portfolioCreateForm.elements.name.focus({ preventScroll: true });
}

function renderAccountTree(tree) {
  syncAccountSort();
  accountsTree.replaceChildren();
  if (!tree.accounts.length) {
    const emptyState = efundNode("div", "empty compact");
    const emptyText = accountScopeEmptyText(accountScope, tree.members || []);
    emptyState.append(
      efundNode("strong", "", emptyText.title),
      efundNode("span", "", emptyText.body),
    );
    accountsTree.append(emptyState);
    return;
  }
  const purposeNames = new Map(tree.purposes.map(p => [p.id, p.name]));
  const tops = new Map(tree.accounts.map(item => [item.id, item]));
  const balances = accountRows(tree.overviewAccounts, new Set());
  const archived = tree.accounts.filter(item => item.archived);
  const groups = accountGroups(tree.overviewAccounts, balances, accountLayout, archived);
  function managedRow(item, group, index, childCount = 0) {
    const row = efundNode("div", item.parent_id ? "manage-row child" : "manage-row");
    row.dataset.accountRow = item.id;
    const slot = efundNode("div", "manage-grip");
    const main = efundNode("div", "manage-main");
    const name = efundNode("strong", "", item.name);
    const sub = efundNode("div", "manage-sub");
    const meta = [typeLabels[item.type], item.owner || "未归属"];
    if (childCount) meta.push(`${childCount} 个组合`);
    name.title = meta.join(" · ");
    if (item.archived) name.append(efundNode("span", "tag", "已归档"));
    if (item.has_snapshots && item.latest_value_cents == null) name.append(efundNode("span", "tag", "有快照"));
    const shortcuts = efundNode("span", "manage-shortcuts");
    if (index != null && accountLayout.mode === "manual" && !accountScope) {
      addAccountDrag(row, slot, group, index);
      appendMoveButtons(shortcuts, group, index);
    }
    if (!item.parent_id && !item.archived && !item.has_snapshots && item.type !== "liability") {
      const add = efundNode("button", "btn text", "新建组合");
      add.type = "button";
      add.addEventListener("click", () => openPortfolioCreate(item.id));
      shortcuts.append(add);
    }
    const overviewAccount = group?.accounts[index];
    const offerLoan = Boolean(overviewAccount && showLoanAction(overviewAccount));
    sub.append(shortcuts);
    if (offerLoan && item.can_update_amount) {
      sub.append(loanActionButton(overviewAccount, "btn text manage-loan-shortcut"));
    }
    main.append(name, sub);

    const tags = efundNode("div", "manage-tags");
    const purpose = efundNode("span", "purpose-pill", purposeNames.get(item.purpose_id) || "未分类");
    purpose.dataset.purpose = item.purpose_id || "unclassified";
    purpose.title = `${item.inherits_purpose ? "用途跟随上级账户" : "当前用途"} · ${purpose.textContent}`;
    tags.append(purpose);
    if (item.classification) {
      const label = item.classification === "real_estate" ? (item.type === "liability" ? "房贷" : "房产") : "信用卡";
      tags.append(efundNode("span", "classification-pill", label));
    }

    const balance = balances.get(item.id);
    const value = balance?.totalAsOf ? balance.totalCents : item.latest_value_cents;
    const amount = efundNode("div", `manage-amount num${item.type === "liability" ? " neg" : ""}`);
    amount.append(efundNode("strong", "", value == null ? "—" : money(value)),
      efundNode("small", "account-date", balance?.totalAsOf || item.latest_as_of || "—"));
    const actions = efundNode("div", "manage-actions");
    if (offerLoan && !item.can_update_amount) {
      actions.append(loanActionButton(overviewAccount));
    } else if (item.can_update_amount) {
      const term = item.type === "liability" ? "更新欠款" : "更新金额";
      const update = efundNode("button", "btn small manage-update-amount", term);
      update.type = "button";
      update.dataset.amountId = item.id;
      update.setAttribute("aria-label", `${term}${item.name}`);
      update.addEventListener("click", () => openAmountEditor(item, value));
      actions.append(update);
    }
    const edit = efundNode("button", "btn small manage-edit", "编辑");
    edit.type = "button";
    edit.dataset.editId = item.id;
    edit.setAttribute("aria-label", `编辑${item.name}`);
    edit.addEventListener("click", () => openAccountEditor(item.id));
    actions.append(edit);
    row.append(slot, main, tags, amount, actions);
    return row;
  }

  for (const group of groups) {
    const block = efundNode("section", "manage-group");
    block.setAttribute("aria-label", group.name);
    const collapsed = Boolean(accountLayout.collapsed?.[group.id]);
    const header = accountGroupToggle(group, collapsed);
    const count = group.accounts.length + group.archived.length;
    header.append(efundNode("span", "group-count", `${count} 个账户`),
      efundNode("span", `group-sum num${group.subtotal < 0 ? " neg" : ""}`, money(group.subtotal)));
    block.append(header);
    accountsTree.append(block);
    if (collapsed) continue;

    function appendBranch(top, index) {
      const portfolios = accountPortfolioView(top, tree.portfolios);
      block.append(managedRow(top, group, index, portfolios.count));
      for (const child of portfolios.items) block.append(managedRow(child));
    }

    for (const [index, entry] of group.accounts.entries()) {
      const top = tops.get(entry.account_id);
      if (top && !top.archived) appendBranch(top, index);
    }
    for (const item of group.archived) appendBranch(item);
  }
}

function fillOwnerSelect(selected = "") {
  const select = accountEditForm.elements.owner;
  const names = (accountTree?.members || []).map((member) => member.name);
  const options = [new Option("未归属", "")];
  for (const name of names) options.push(new Option(name, name));
  if (selected && !names.includes(selected)) options.push(new Option(selected, selected));
  select.replaceChildren(...options);
  select.value = selected || "";
}

function fillAccountOptions(tree) {
  const parent = portfolioCreateForm.elements.parent_id;
  parent.replaceChildren();
  const scoped = scopedAccountTree(tree);
  for (const top of scoped.accounts.filter((item) => item.type !== "liability" && !item.archived && !item.has_snapshots)) {
    const option = document.createElement("option");
    option.value = top.id;
    option.textContent = top.name;
    parent.append(option);
  }
  portfolioCreateOpen.disabled = parent.options.length === 0;
  portfolioCreateOpen.title = portfolioCreateOpen.disabled ? "先新建一个没有快照的账户" : "";
  const selected = accountEditSelect.value;
  accountEditSelect.replaceChildren();
  for (const item of [...tree.accounts, ...tree.portfolios]) {
    const option = document.createElement("option");
    option.value = item.id;
    option.textContent = accountLabel(item);
    accountEditSelect.append(option);
  }
  accountEditSelect.value = selected;
  if (accountEditPanel.open) fillOwnerSelect(accountEditForm.elements.owner.value);
}

function syncAccountTypeFields() {
  const { type, classification } = accountEditForm.elements;
  const liability = type.value === "liability";
  classification.querySelector('[value="real_estate"]').textContent = liability ? "房贷（房产）" : "房产";
  const card = classification.querySelector('[value="credit_card"]');
  card.disabled = !liability;
  card.hidden = !liability;
  if (!liability && classification.value === "credit_card") classification.value = "";
  document.getElementById("opening-amount-field").hidden = !!editTriggerID;
  document.getElementById("opening-amount-label").textContent = liability ? "当前欠款（选填）" : "当前金额（选填）";
}

function syncAccountEdit() {
  archiveArmed = false;
  editError.hidden = true;
  const item = accountItem(accountEditSelect.value);
  try {
    const values = accountEditValues(item);
    accountEditSelect.value = item.id;
    accountEditForm.classList.toggle("portfolio-mode", values.isPortfolio);
    text("#account-edit-title", values.isPortfolio ? "编辑组合" : "编辑账户");
    const purpose = accountEditForm.elements.purpose;
    const options = accountTree.purposes.map(p => new Option(p.name, p.id));
    if (values.isPortfolio) options.unshift(new Option("跟随上级账户", "inherit"));
    purpose.replaceChildren(...options);
    purpose.value = accountPurposeValue(item);
    purpose.disabled = item.archived || Boolean(accountItem(item.parent_id)?.archived);
    const ownerNote = document.getElementById("account-owner-note");
    ownerNote.hidden = !values.isPortfolio;
    ownerNote.textContent = accountOwnerNote(item, accountTree?.accounts || []);
    accountEditForm.elements.name.value = values.name;
    document.getElementById("edit-currency").hidden = values.isPortfolio;
    const typeSelect = accountEditForm.elements.type;
    if (![...typeSelect.options].some((option) => option.value === values.type)) {
      throw new Error(`编辑表单缺少账户类型选项：${values.type}`);
    }
    typeSelect.value = values.type;
    typeSelect.disabled = values.isPortfolio || values.type === "liability";
    const classification = accountEditForm.elements.classification;
    syncAccountTypeFields();
    classification.value = values.classification;
    classification.disabled = values.isPortfolio;
    accountEditForm.elements.currency.value = values.currency;
    fillOwnerSelect(values.owner);
    const archive = accountEditForm.querySelector(".account-archive");
    archive.textContent = "归档";
    archive.classList.remove("danger");
    archive.disabled = item.archived || item.has_snapshots || (!values.isPortfolio && item.has_children);
    archive.title = archive.disabled ? "有快照或有组合的对象不能归档" : "";
  } catch (error) {
    showEditError(`账户编辑表单加载失败：${errorText(error)}`);
    accountEditForm.querySelector('[type="submit"]').disabled = true;
  }
}

function openAccountEditor(id = "") {
  editTriggerID = id;
  createdAccountID = "";
  openingAmountSubmitted = false;
  purposeSubmitted = false;
  completedEdit = "";
  accountEditForm.reset();
  for (const control of accountEditForm.elements) control.disabled = false;
  accountEditForm.classList.toggle("create-mode", !id);
  accountEditForm.classList.remove("portfolio-mode");
  accountEditForm.elements.type.querySelector('[value="liability"]').disabled = Boolean(id);
  accountEditForm.querySelector('[type="submit"]').textContent = id ? "保存" : "新建账户";
  const currency = document.getElementById("edit-currency");
  currency.open = false;
  currency.hidden = false;
  portfolioCreatePanel.hidden = true;
  editError.hidden = true;
  if (id) {
    accountEditSelect.value = id;
    syncAccountEdit();
  } else {
    text("#account-edit-title", "新建账户");
    document.getElementById("account-owner-note").hidden = true;
    accountEditForm.elements.type.value = defaultAccountType;
    fillOwnerSelect(defaultAccountOwner(accountTree?.members || [], accountScope));
    const purpose = accountEditForm.elements.purpose;
    purpose.replaceChildren(...(accountTree?.purposes || []).map(p => new Option(p.name, p.id)));
    purpose.value = "unclassified";
    purpose.disabled = false;
    syncAccountTypeFields();
  }
  accountEditPanel.showModal();
  accountEditForm.elements.name.focus();
}

accountEditForm.elements.type.addEventListener("change", syncAccountTypeFields);
accountEditForm.querySelector(".edit-close").addEventListener("click", () => accountEditPanel.close());
accountEditPanel.addEventListener("cancel", event => {
  if (savingEdit) event.preventDefault();
});
accountEditPanel.addEventListener("click", event => {
  if (event.target === accountEditPanel && !savingEdit) accountEditPanel.close();
});
accountEditPanel.addEventListener("close", () => {
  if (!editTriggerID) {
    accountCreateOpen.focus();
    if (createdAccountID && !completedEdit) reloadAccounts().catch(error => showStatus(errorText(error), "error"));
    return;
  }
  const trigger = accountsTree.querySelector(`[data-edit-id="${CSS.escape(editTriggerID)}"]`);
  const group = accountGroupID(accountItem(editTriggerID)?.type);
  (trigger || accountsTree.querySelector(`[data-group="${group}"]`) || accountCreateOpen).focus();
});

function showEditError(message) {
  editError.textContent = message;
  editError.hidden = false;
}

async function reloadAccounts() {
  const [tree, overview, prefs, , recentTransfers, planList, runList] = await Promise.all([
    call("AccountService.List"), call("OverviewService.Get", ""), call("PreferencesService.Get"), loadAccountLayout(),
    call("TransferService.List", 20),
    call("RecurringService.List"), call("RecurringService.Runs", "", 30),
  ]);
  text("#purpose-help", prefs.confirm_large_changes ? "用途变更需在「待确认」中确认后生效。" : "保存后，用途变更直接生效。");
  setPendingCount(overview.pending_count);
  accountTree = { ...tree, overviewAccounts: overview.accounts };
  accountScope = resolveAccountScope(accountScope, currentAccountScopeTabs(accountTree));
  renderFamilyMembers(accountTree);
  renderAccountScopeTabs(accountTree);
  renderAccountTree(scopedAccountTree(accountTree));
  fillAccountOptions(accountTree);
  transfers = recentTransfers || [];
  renderTransfers();
  recurringPlans = planList || [];
  recurringRuns = runList || [];
  renderRecurring();
  if (efundPreview && !efundBusy) {
    const token = efundPreview.token;
    try {
      const preview = await call("EfundService.Refresh", token);
      if (efundPreview?.token === token) efundPreview = preview;
    } catch (_) {
      // The import preview can be re-parsed if the session expired.
    }
  }
}

accountCreateOpen.addEventListener("click", () => openAccountEditor());
portfolioCreateOpen.addEventListener("click", () => openPortfolioCreate());

portfolioCreateForm.querySelector(".account-form-cancel").addEventListener("click", () => {
  portfolioCreateForm.elements.name.value = "";
  portfolioCreatePanel.hidden = true;
});
accountEditForm.querySelector(".account-form-cancel").addEventListener("click", () => {
  accountEditPanel.close();
});

portfolioCreateForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  const elements = portfolioCreateForm.elements;
  try {
    await call("AccountService.SavePortfolio", {
      parent_id: elements.parent_id.value,
      name: elements.name.value.trim(),
    });
    elements.name.value = "";
    await reloadAccounts();
    portfolioCreatePanel.hidden = true;
    showStatus("组合已创建");
  } catch (error) {
    showStatus(errorText(error), "error");
  }
});

accountEditSelect.addEventListener("change", syncAccountEdit);

async function finishAccountEdit(action) {
  if (savingEdit) return;
  savingEdit = true;
  accountEditForm.inert = true;
  editError.hidden = true;
  try {
    if (!completedEdit) completedEdit = await action();
    await reloadAccounts();
    accountEditPanel.close();
    showStatus(completedEdit);
  } catch (error) {
    if (completedEdit) {
      for (const control of accountEditForm.querySelectorAll("input, select, .account-archive")) control.disabled = true;
      accountEditForm.querySelector('[type="submit"]').textContent = "重试刷新";
      showEditError(`${completedEdit}。账户列表刷新失败：${errorText(error)}`);
    } else {
      showEditError(errorText(error));
    }
  } finally {
    savingEdit = false;
    accountEditForm.inert = false;
  }
}

accountEditForm.addEventListener("submit", event => {
  event.preventDefault();
  finishAccountEdit(async () => {
    const elements = accountEditForm.elements;
    const values = {
      name: elements.name.value.trim(), type: elements.type.value, classification: elements.classification.value,
      currency: elements.currency.value.trim() || "CNY", owner: elements.owner.value.trim(),
    };
    if (!editTriggerID) {
      if (!values.name) throw new Error("名称不能为空");
      const amount = amountCents(elements.opening_amount.value);
      const amountTerm = values.type === "liability" ? "当前欠款" : "当前金额";
      if (!createdAccountID) createdAccountID = (await call("AccountService.SaveAccount", values)).id;
      const notes = ["账户已创建"];
      if (!openingAmountSubmitted && amount != null) {
        try {
          const snapshot = await call("AccountService.SubmitOpeningBalance", createdAccountID, amount);
          openingAmountSubmitted = true;
          notes.push(snapshot.status === "pending" ? `${amountTerm}待确认` : `${amountTerm}已生效`);
        } catch (error) {
          for (const control of accountEditForm.querySelectorAll("input, select")) control.disabled = true;
          accountEditForm.querySelector('[type="submit"]').textContent = `重试${amountTerm}`;
          throw new Error(`账户已创建，提交${amountTerm}失败：${errorText(error)}`);
        }
      }
      const purposeValue = elements.purpose.value;
      if (!purposeSubmitted && purposeValue && purposeValue !== "unclassified") {
        try {
          const change = await call("PurposeService.Submit", {
            action: "assign", account_id: createdAccountID, purpose_id: purposeValue,
          });
          purposeSubmitted = true;
          notes.push(change.status === "pending" ? "用途待确认" : "用途已生效");
        } catch (error) {
          for (const control of accountEditForm.querySelectorAll("input, select")) control.disabled = true;
          accountEditForm.querySelector('[type="submit"]').textContent = "重试用途";
          throw new Error(`账户已创建，提交用途失败：${errorText(error)}`);
        }
      }
      return notes.join("，");
    }
    const item = accountItem(accountEditSelect.value);
    const details = accountDetailChanges(item, values);
    const assignment = elements.purpose.disabled ? null : purposeAssignment(item, elements.purpose.value);
    if (details) {
      await call(item.parent_id ? "AccountService.SavePortfolio" : "AccountService.SaveAccount", details);
    }
    if (assignment) {
      try {
        const change = await call("PurposeService.Submit", assignment);
        if (change.status === "pending") setPendingCount(assetPending + 1);
        return change.message;
      } catch (error) {
        if (details) {
          try {
            await reloadAccounts();
          } catch (refreshError) {
            throw new Error(`账户资料已保存。用途未提交：${errorText(error)}。刷新失败：${errorText(refreshError)}`);
          }
        }
        throw new Error(`${details ? "账户资料已保存。" : ""}用途未提交：${errorText(error)}`);
      }
    }
    return "修改已保存";
  });
});

accountEditForm.querySelector(".account-archive").addEventListener("click", () => {
  const item = accountItem(accountEditSelect.value);
  if (!item || savingEdit) return;
  const button = accountEditForm.querySelector(".account-archive");
  if (!archiveArmed) {
    archiveArmed = true;
    button.textContent = "再点一次确认归档";
    button.classList.add("danger");
    return;
  }
  finishAccountEdit(async () => {
    await call(item.parent_id ? "AccountService.SavePortfolio" : "AccountService.SaveAccount", { id: item.id, archived: true });
    return "已归档";
  });
});

accountsBody.addEventListener("submit", event => {
  const form = event.target.closest(".plan-inline");
  if (!form) return;
  event.preventDefault();
  void (async () => {
    try {
      const units = unitsInput(form.querySelector("input").value || "0");
      await call("PlanService.SetUnits", form.dataset.account, form.dataset.code, units, "");
      await reloadOverview();
      showStatus("且慢份数已保存");
    } catch (error) {
      showStatus(errorText(error), "error");
    }
  })();
});

/* ---------- account amount update ---------- */

const amountPanel = document.getElementById("amount-panel");
const amountForm = document.getElementById("amount-form");
const amountError = document.getElementById("amount-error");

let amountItem = null;
let amountTriggerID = "";
let amountResult = null;
let savingAmount = false;

function showAmountError(message) {
  amountError.textContent = message;
  amountError.hidden = false;
}

function openAmountEditor(item, value) {
  amountItem = item;
  amountTriggerID = item.id;
  amountResult = null;
  const liability = item.type === "liability";
  const term = liability ? "更新欠款" : "更新金额";
  const today = localToday();
  amountForm.reset();
  amountForm.inert = false;
  for (const control of amountForm.elements) control.disabled = false;
  amountForm.querySelector('[type="submit"]').textContent = term;
  text("#amount-title", term);
  text("#amount-subtitle", accountLabel(item));
  text("#amount-field-label", liability ? "当前欠款（元）" : "当前金额（元）");
  amountForm.elements.amount.value = value == null ? "" : centsToYuan(Math.abs(value));
  amountForm.elements.as_of.value = today;
  amountForm.elements.as_of.max = today;
  if (item.latest_as_of) {
    amountForm.elements.as_of.min = item.latest_as_of;
    text("#amount-help", `最早可选 ${item.latest_as_of}，最晚可选今天 ${today}。`);
  } else {
    amountForm.elements.as_of.removeAttribute("min");
    text("#amount-help", `最晚可选今天 ${today}。`);
  }
  amountError.hidden = true;
  amountPanel.showModal();
  amountForm.elements.amount.focus();
}

amountForm.querySelector(".edit-close").addEventListener("click", () => amountPanel.close());
amountForm.querySelector(".amount-form-cancel").addEventListener("click", () => amountPanel.close());
amountPanel.addEventListener("cancel", event => {
  if (savingAmount) event.preventDefault();
});
amountPanel.addEventListener("click", event => {
  if (event.target === amountPanel && !savingAmount) amountPanel.close();
});
amountPanel.addEventListener("close", () => {
  const trigger = amountTriggerID && accountsTree.querySelector(`[data-amount-id="${CSS.escape(amountTriggerID)}"]`);
  (trigger || accountCreateOpen).focus();
});

amountForm.addEventListener("submit", async event => {
  event.preventDefault();
  if (savingAmount || !amountItem) return;
  amountError.hidden = true;
  const submit = amountForm.querySelector('[type="submit"]');
  const term = amountItem.type === "liability" ? "更新欠款" : "更新金额";
  if (!amountResult) {
    let cents, transfer, asOf;
    try {
      cents = amountCents(amountForm.elements.amount.value);
      if (cents == null) throw new Error("请填写金额");
      transfer = transferCents(amountForm.elements.transfer.value) ?? 0;
      asOf = amountForm.elements.as_of.value;
      if (!asOf) throw new Error("请选择日期");
    } catch (error) {
      showAmountError(errorText(error));
      return;
    }
    savingAmount = true;
    amountForm.inert = true;
    submit.textContent = "正在更新…";
    try {
      amountResult = await call("AccountService.UpdateBalance", amountItem.id, cents, transfer, asOf);
    } catch (error) {
      savingAmount = false;
      amountForm.inert = false;
      submit.textContent = term;
      showAmountError(errorText(error));
      return;
    }
  } else {
    savingAmount = true;
    amountForm.inert = true;
    submit.textContent = "正在更新…";
  }
  try {
    await reloadAccounts();
  } catch (error) {
    savingAmount = false;
    amountForm.inert = false;
    for (const control of amountForm.querySelectorAll("input")) control.disabled = true;
    submit.textContent = "重试刷新";
    showAmountError(`金额已提交，但列表刷新失败：${errorText(error)}`);
    return;
  }
  savingAmount = false;
  amountForm.inert = false;
  const message = amountResult.status === "pending" ? "金额变更待确认" : "金额已更新";
  amountPanel.close();
  showStatus(message);
});

/* ---------- internal transfers ---------- */

let transferResult = null;
let savingTransfer = false;
let undoTransfer = null;
let undoResult = null;
let undoingTransfer = false;
let undoTriggerID = "";

function showTransferError(message) {
  transferError.textContent = message;
  transferError.hidden = false;
}

function showUndoError(message) {
  transferUndoError.textContent = message;
  transferUndoError.hidden = false;
}

function renderTransfers() {
  transferRows.replaceChildren();
  const hasRows = transfers.length > 0;
  transfersTableWrap.hidden = !hasRows;
  transfersEmpty.hidden = hasRows;
  for (const transfer of transfers) {
    const row = document.createElement("tr");
    row.dataset.transferId = transfer.id;
    const date = document.createElement("td");
    date.className = "l num";
    date.dataset.label = "日期";
    date.textContent = transfer.as_of;
    const route = document.createElement("td");
    route.className = "l";
    route.dataset.label = "转出 → 转入";
    const routeText = document.createElement("span");
    routeText.className = "transfer-route";
    routeText.textContent = transferRoute(transfer);
    route.append(routeText);
    const amount = document.createElement("td");
    amount.className = "num";
    amount.dataset.label = "金额";
    amount.textContent = money(transfer.amount_cents);
    const status = document.createElement("td");
    status.dataset.label = "状态";
    const badge = document.createElement("span");
    badge.className = transferStatusClass(transfer.status);
    badge.textContent = transferStatusLabel(transfer.status);
    badge.title = transferStatusTitle(transfer.status);
    status.append(badge);
    const note = document.createElement("td");
    note.className = "l transfer-note";
    note.dataset.label = "备注";
    note.textContent = transfer.note || "—";
    if (transfer.note) note.title = transfer.note;
    const action = document.createElement("td");
    action.className = "transfer-actions";
    action.dataset.label = "操作";
    if (canUndoTransfer(transfer.status)) {
      const undo = document.createElement("button");
      undo.type = "button";
      undo.className = "btn small";
      undo.textContent = "撤销";
      undo.dataset.undoTransfer = transfer.id;
      undo.setAttribute("aria-label", `撤销 ${transfer.as_of} 的 ${transferRoute(transfer)}`);
      undo.addEventListener("click", () => openUndoTransfer(transfer));
      action.append(undo);
    } else {
      const hint = document.createElement("span");
      hint.className = "faint";
      hint.textContent = "—";
      action.append(hint);
    }
    row.append(date, route, amount, status, note, action);
    transferRows.append(row);
  }
}

function fillTransferSelect(select, options) {
  select.replaceChildren(...options.map((option) => {
    const item = new Option(option.label, option.id);
    item.disabled = option.disabled;
    return item;
  }));
}

function syncTransferDateRange() {
  const range = transferDateRange(
    accountTree,
    transferForm.elements.from_account_id.value,
    transferForm.elements.to_account_id.value,
    localToday(),
  );
  const asOf = transferForm.elements.as_of;
  if (range.min) {
    asOf.min = range.min;
    if (!asOf.value || asOf.value < range.min) asOf.value = range.min;
  } else {
    asOf.removeAttribute("min");
  }
  asOf.max = range.max;
  if (!asOf.value || asOf.value > range.max) asOf.value = range.max;
}

function syncTransferPair(changed) {
  const { from_account_id: from, to_account_id: to } = transferForm.elements;
  if (from.value === to.value) {
    const other = [...to.options].find((option) => !option.disabled && option.value !== from.value);
    if (other) {
      if (changed === "from") to.value = other.value;
      else from.value = other.value;
    }
  }
  syncTransferDateRange();
}

function openTransferDialog() {
  if (!accountTree) return;
  transferResult = null;
  savingTransfer = false;
  transferForm.reset();
  transferForm.inert = false;
  for (const control of transferForm.elements) control.disabled = false;
  const submit = transferForm.querySelector('[type="submit"]');
  submit.textContent = "记录转账";
  transferError.hidden = true;
  const options = transferAccountOptions(accountTree);
  fillTransferSelect(transferForm.elements.from_account_id, options);
  fillTransferSelect(transferForm.elements.to_account_id, options);
  const enabled = options.filter((option) => !option.disabled);
  if (enabled.length >= 1) transferForm.elements.from_account_id.value = enabled[0].id;
  if (enabled.length >= 2) transferForm.elements.to_account_id.value = enabled[1].id;
  transferForm.elements.as_of.value = localToday();
  syncTransferDateRange();
  if (enabled.length < 2) {
    submit.disabled = true;
    showTransferError("至少需要两个未归档的人民币账户（或组合）才能内部转账");
  }
  transferDialog.showModal();
  (enabled.length >= 2 ? transferForm.elements.amount : submit).focus();
}

function openUndoTransfer(transfer) {
  undoTransfer = transfer;
  undoResult = null;
  undoingTransfer = false;
  undoTriggerID = transfer.id;
  transferUndoError.hidden = true;
  transferUndoTextEl.textContent = transferUndoText(transfer, money);
  transferUndoOk.disabled = false;
  transferUndoCancel.disabled = false;
  transferUndoOk.textContent = "确认撤销";
  transferUndoDialog.showModal();
  transferUndoCancel.focus();
}

transferOpen.addEventListener("click", openTransferDialog);
transferForm.querySelector(".edit-close").addEventListener("click", () => transferDialog.close());
transferForm.querySelector(".transfer-cancel").addEventListener("click", () => transferDialog.close());
transferDialog.addEventListener("cancel", (event) => {
  if (savingTransfer) event.preventDefault();
});
transferDialog.addEventListener("click", (event) => {
  if (event.target === transferDialog && !savingTransfer) transferDialog.close();
});
transferDialog.addEventListener("close", () => {
  transferResult = null;
  savingTransfer = false;
  transferOpen.focus();
});
transferForm.elements.from_account_id.addEventListener("change", () => syncTransferPair("from"));
transferForm.elements.to_account_id.addEventListener("change", () => syncTransferPair("to"));

transferForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  if (savingTransfer) return;
  transferError.hidden = true;
  const submit = transferForm.querySelector('[type="submit"]');
  if (!transferResult) {
    let request;
    try {
      request = transferFormRequest({
        from_account_id: transferForm.elements.from_account_id.value,
        to_account_id: transferForm.elements.to_account_id.value,
        amount: transferForm.elements.amount.value,
        as_of: transferForm.elements.as_of.value,
        note: transferForm.elements.note.value,
      });
    } catch (error) {
      showTransferError(errorText(error));
      return;
    }
    savingTransfer = true;
    transferForm.inert = true;
    submit.textContent = "正在记录…";
    try {
      transferResult = await call(
        "TransferService.Create",
        request.from_account_id,
        request.to_account_id,
        request.amount_cents,
        request.as_of,
        request.note,
      );
    } catch (error) {
      savingTransfer = false;
      transferForm.inert = false;
      submit.textContent = "记录转账";
      showTransferError(errorText(error));
      return;
    }
  } else {
    savingTransfer = true;
    transferForm.inert = true;
    submit.textContent = "正在刷新…";
  }
  try {
    await reloadAccounts();
  } catch (error) {
    savingTransfer = false;
    transferForm.inert = false;
    for (const control of transferForm.querySelectorAll("input, select, textarea")) control.disabled = true;
    submit.textContent = "重试刷新";
    showTransferError(`转账已提交，但账户列表刷新失败：${errorText(error)}`);
    return;
  }
  const result = transferResult;
  transferResult = null;
  savingTransfer = false;
  transferForm.inert = false;
  transferDialog.close();
  showStatus(transferSuccessMessage(result, money));
});

transferUndoCancel.addEventListener("click", () => {
  if (!undoingTransfer) transferUndoDialog.close();
});
transferUndoDialog.addEventListener("cancel", (event) => {
  if (undoingTransfer) event.preventDefault();
});
transferUndoDialog.addEventListener("click", (event) => {
  if (event.target === transferUndoDialog && !undoingTransfer) transferUndoDialog.close();
});
transferUndoDialog.addEventListener("close", () => {
  undoingTransfer = false;
  undoTransfer = null;
  undoResult = null;
  const trigger = undoTriggerID && transferRows.querySelector(`[data-undo-transfer="${CSS.escape(undoTriggerID)}"]`);
  (trigger || transferOpen).focus();
});
transferUndoOk.addEventListener("click", async () => {
  if (undoingTransfer || !undoTransfer) return;
  transferUndoError.hidden = true;
  if (!undoResult) {
    undoingTransfer = true;
    transferUndoOk.disabled = true;
    transferUndoCancel.disabled = true;
    transferUndoOk.textContent = "正在撤销…";
    try {
      undoResult = await call("TransferService.Undo", undoTransfer.id);
    } catch (error) {
      undoingTransfer = false;
      transferUndoOk.disabled = false;
      transferUndoCancel.disabled = false;
      transferUndoOk.textContent = "确认撤销";
      showUndoError(errorText(error));
      return;
    }
  } else {
    undoingTransfer = true;
    transferUndoOk.disabled = true;
    transferUndoCancel.disabled = true;
    transferUndoOk.textContent = "正在刷新…";
  }
  try {
    await reloadAccounts();
  } catch (error) {
    undoingTransfer = false;
    transferUndoOk.disabled = false;
    transferUndoCancel.disabled = false;
    transferUndoOk.textContent = "重试刷新";
    showUndoError(`转账已撤销，但账户列表刷新失败：${errorText(error)}`);
    return;
  }
  undoingTransfer = false;
  undoTransfer = null;
  undoResult = null;
  transferUndoDialog.close();
  showStatus("已撤销内部转账，两侧快照已标记为已撤销");
});

/* ---------- recurring plans ---------- */

function showRecurringError(message) {
  recurringError.textContent = message;
  recurringError.hidden = false;
}

function showRecurringConfirmError(message) {
  recurringConfirmError.textContent = message;
  recurringConfirmError.hidden = false;
}

function recurringCell(label, className = "") {
  const cell = document.createElement("td");
  if (className) cell.className = className;
  cell.dataset.label = label;
  return cell;
}

function renderRecurring() {
  recurringPlanRows.replaceChildren();
  const hasPlans = recurringPlans.length > 0;
  recurringPlansWrap.hidden = !hasPlans;
  recurringPlansEmpty.hidden = hasPlans;
  for (const plan of recurringPlans) {
    const row = document.createElement("tr");
    row.dataset.recurringPlanId = plan.id;
    const name = recurringCell("名称", "l");
    const nameText = efundNode("span", "recurring-name", plan.name);
    name.append(nameText);
    if (plan.note) {
      const note = efundNode("div", "account-date recurring-plan-note", plan.note);
      note.title = plan.note;
      name.append(note);
    }
    const kind = recurringCell("类型", "l");
    kind.append(efundNode("span", "efund-tag muted-tag", recurringKindLabel(plan.kind)));
    const route = recurringCell("转出 → 转入", "l");
    route.append(efundNode("span", "transfer-route", recurringPlanRoute(plan)));
    const amount = recurringCell("金额", "num");
    amount.textContent = money(plan.amount_cents);
    const day = recurringCell("每月", "l num");
    day.textContent = recurringSchedule(plan);
    const start = recurringCell("起始月", "l num");
    start.textContent = plan.start_month;
    const toggle = recurringCell("启用", "recurring-toggle-cell");
    const toggleButton = efundNode("button", `btn small recurring-switch${plan.active ? " on" : ""}`, plan.active ? "启用" : "已暂停");
    toggleButton.type = "button";
    toggleButton.setAttribute("role", "switch");
    toggleButton.setAttribute("aria-checked", String(plan.active));
    toggleButton.dataset.toggleRecurring = plan.id;
    toggleButton.setAttribute("aria-label", `${plan.active ? "暂停" : "启用"}周期计划「${plan.name}」`);
    toggleButton.title = plan.active ? "点击暂停：不再生成新月份，历史不变" : "点击启用：只补到期且从未执行过的月份";
    toggleButton.addEventListener("click", () => toggleRecurringPlan(plan, toggleButton));
    toggle.append(toggleButton);
    const action = recurringCell("操作", "recurring-actions");
    const edit = efundNode("button", "btn small", "编辑");
    edit.type = "button";
    edit.dataset.editRecurring = plan.id;
    edit.setAttribute("aria-label", `编辑周期计划「${plan.name}」`);
    edit.addEventListener("click", () => openRecurringDialog(plan));
    const skip = efundNode("button", "btn small", "跳过本月");
    skip.type = "button";
    skip.dataset.skipRecurring = plan.id;
    const canSkip = canSkipRecurringMonth(plan, recurringRuns, localToday());
    skip.disabled = !canSkip;
    skip.title = canSkip ? "把本月标为已跳过，不再自动生成这一期" : "已暂停、起始月未到或本月已有执行记录";
    skip.setAttribute("aria-label", `跳过「${plan.name}」本月`);
    skip.addEventListener("click", () => openRecurringConfirm("skip", { plan, month: currentMonth(localToday()) }));
    const del = efundNode("button", "btn small", "删除");
    del.type = "button";
    del.dataset.deleteRecurring = plan.id;
    del.setAttribute("aria-label", `删除周期计划「${plan.name}」`);
    del.addEventListener("click", () => openRecurringConfirm("delete", plan));
    action.append(edit, skip, del);
    row.append(name, kind, route, amount, day, start, toggle, action);
    recurringPlanRows.append(row);
  }

  recurringRunRows.replaceChildren();
  const hasRuns = recurringRuns.length > 0;
  recurringRunsWrap.hidden = !hasRuns;
  recurringRunsEmpty.hidden = hasRuns;
  for (const run of recurringRuns) {
    const row = document.createElement("tr");
    row.dataset.recurringRunId = run.id;
    const month = recurringCell("月份", "l num");
    month.textContent = run.month;
    const plan = recurringCell("计划", "l");
    plan.append(efundNode("span", "recurring-name", run.plan_name || run.plan_id));
    const status = recurringCell("状态");
    const badge = efundNode("span", recurringRunStatusClass(run.status), recurringRunStatusLabel(run.status));
    badge.title = recurringRunStatusTitle(run.status);
    status.append(badge);
    if (run.reason) {
      const reason = efundNode("div", "account-date recurring-reason", run.reason);
      reason.title = run.reason;
      status.append(reason);
    }
    const asOf = recurringCell("日期", "l num");
    asOf.textContent = run.as_of;
    const amount = recurringCell("金额", "num");
    amount.textContent = money(run.amount_cents);
    const action = recurringCell("操作", "recurring-actions");
    if (canUndoRecurringRun(run)) {
      const undo = efundNode("button", "btn small", "撤销");
      undo.type = "button";
      undo.dataset.undoRecurring = run.id;
      undo.setAttribute("aria-label", `撤销 ${run.month}「${run.plan_name || run.plan_id}」`);
      undo.addEventListener("click", () => openRecurringConfirm("undo", run));
      action.append(undo);
    } else {
      action.append(efundNode("span", "faint", "—"));
    }
    row.append(month, plan, status, asOf, amount, action);
    recurringRunRows.append(row);
  }
}

function fillRecurringSelect(select, options, selectedID, selectedName) {
  fillTransferSelect(select, options);
  if (selectedID && ![...select.options].some((option) => option.value === selectedID)) {
    select.append(new Option(`账户：${selectedName || selectedID}（当前）`, selectedID));
  }
  if (selectedID) select.value = selectedID;
}

function syncRecurringForm() {
  const elements = recurringForm.elements;
  const editing = Boolean(recurringEditing);
  const transfer = elements.kind.value === "transfer";
  recurringFromField.hidden = !transfer;
  elements.from_account_id.disabled = !transfer || editing;
  recurringToLabel.textContent = transfer ? "转入账户" : "入账账户";
  elements.kind.disabled = editing;
  elements.to_account_id.disabled = editing;
  if (!editing) {
    if (transfer && elements.from_account_id.value === elements.to_account_id.value) {
      const other = [...elements.to_account_id.options].find((option) => !option.disabled && option.value !== elements.from_account_id.value);
      if (other) elements.to_account_id.value = other.value;
      else {
        const otherFrom = [...elements.from_account_id.options].find((option) => !option.disabled && option.value !== elements.to_account_id.value);
        if (otherFrom) elements.from_account_id.value = otherFrom.value;
      }
    }
    if (!transfer && elements.to_account_id.selectedOptions[0]?.disabled) {
      const enabled = [...elements.to_account_id.options].find((option) => !option.disabled);
      if (enabled) elements.to_account_id.value = enabled.value;
    }
    const enabledCount = [...elements.to_account_id.options].filter((option) => !option.disabled && option.value).length;
    const ready = transfer ? enabledCount >= 2 : enabledCount >= 1;
    recurringForm.querySelector('[type="submit"]').disabled = !ready;
    if (!ready) {
      showRecurringError(transfer ? "至少需要两个未归档的人民币账户（或组合）才能内部转账" : "至少需要一个未归档的人民币账户（或组合）才能缴存");
    } else if (recurringError.textContent.startsWith("至少需要")) {
      recurringError.hidden = true;
    }
  }
}

function openRecurringDialog(plan = null) {
  if (!accountTree) return;
  recurringEditing = plan;
  recurringResult = null;
  savingRecurring = false;
  recurringForm.reset();
  recurringForm.inert = false;
  for (const control of recurringForm.elements) control.disabled = false;
  const submit = recurringForm.querySelector('[type="submit"]');
  submit.disabled = false;
  submit.textContent = plan ? "保存修改" : "保存计划";
  recurringError.hidden = true;
  recurringDialogTitle.textContent = plan ? "编辑周期计划" : "新建周期计划";
  recurringDialogSub.textContent = plan
    ? "类型和账户创建后不可修改；改金额、日期或起始月只影响之后未执行的月份。"
    : "每月固定日自动生成一份缴存快照或内部转账；同一计划同一月份只生成一次。";
  const options = transferAccountOptions(accountTree);
  const enabled = options.filter((option) => !option.disabled);
  const values = recurringFormValues(plan || {}, localToday());
  if (!plan) {
    values.day_of_month = Math.min(28, Math.max(1, Number(localToday().slice(8, 10)) || 1));
    values.from_account_id = enabled[0]?.id || "";
    values.to_account_id = (enabled[1] || enabled[0])?.id || "";
  }
  fillRecurringSelect(recurringForm.elements.from_account_id, options, values.from_account_id, plan?.from_account_name);
  fillRecurringSelect(recurringForm.elements.to_account_id, options, values.to_account_id, plan?.to_account_name);
  recurringForm.elements.name.value = values.name;
  recurringForm.elements.kind.value = values.kind;
  recurringForm.elements.amount.value = values.amount;
  recurringForm.elements.day_of_month.value = values.day_of_month;
  recurringForm.elements.start_month.value = values.start_month;
  recurringForm.elements.note.value = values.note;
  syncRecurringForm();
  recurringDialog.showModal();
  (plan ? recurringForm.elements.amount : recurringForm.elements.name).focus();
}

recurringOpen.addEventListener("click", () => openRecurringDialog());
recurringForm.elements.kind.addEventListener("change", syncRecurringForm);
recurringForm.querySelector(".edit-close").addEventListener("click", () => recurringDialog.close());
recurringForm.querySelector(".recurring-cancel").addEventListener("click", () => recurringDialog.close());
recurringDialog.addEventListener("cancel", (event) => {
  if (savingRecurring) event.preventDefault();
});
recurringDialog.addEventListener("click", (event) => {
  if (event.target === recurringDialog && !savingRecurring) recurringDialog.close();
});
recurringDialog.addEventListener("close", () => {
  const triggerID = recurringEditing?.id || "";
  recurringEditing = null;
  recurringResult = null;
  savingRecurring = false;
  const trigger = triggerID && recurringPlanRows.querySelector(`[data-edit-recurring="${CSS.escape(triggerID)}"]`);
  (trigger || recurringOpen).focus();
});

recurringForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  if (savingRecurring) return;
  recurringError.hidden = true;
  const submit = recurringForm.querySelector('[type="submit"]');
  const elements = recurringForm.elements;
  const editing = Boolean(recurringEditing);
  if (!recurringResult) {
    let request;
    try {
      request = recurringFormRequest({
        name: elements.name.value,
        kind: elements.kind.value,
        from_account_id: elements.from_account_id.value,
        to_account_id: elements.to_account_id.value,
        amount: elements.amount.value,
        day_of_month: elements.day_of_month.value,
        start_month: elements.start_month.value,
        note: elements.note.value,
      });
    } catch (error) {
      showRecurringError(errorText(error));
      return;
    }
    if (editing) request.id = recurringEditing.id;
    savingRecurring = true;
    recurringForm.inert = true;
    submit.textContent = "正在保存…";
    try {
      recurringResult = await call("RecurringService.Save", request);
    } catch (error) {
      savingRecurring = false;
      recurringForm.inert = false;
      submit.textContent = editing ? "保存修改" : "保存计划";
      showRecurringError(errorText(error));
      return;
    }
  } else {
    savingRecurring = true;
    recurringForm.inert = true;
    submit.textContent = "正在刷新…";
  }
  try {
    await reloadAccounts();
  } catch (error) {
    savingRecurring = false;
    recurringForm.inert = false;
    for (const control of recurringForm.querySelectorAll("input, select, textarea")) control.disabled = true;
    submit.textContent = "重试刷新";
    showRecurringError(`计划已保存，但账户列表刷新失败：${errorText(error)}`);
    return;
  }
  const result = recurringResult;
  recurringResult = null;
  savingRecurring = false;
  recurringForm.inert = false;
  recurringDialog.close();
  showStatus(editing ? `周期计划已更新：${result.name}` : `周期计划已创建：${result.name}`);
});

async function toggleRecurringPlan(plan, button) {
  if (recurringToggleBusy) return;
  recurringToggleBusy = true;
  button.disabled = true;
  try {
    await call("RecurringService.SetActive", plan.id, !plan.active);
    await reloadAccounts();
    showStatus(plan.active ? `已暂停「${plan.name}」，不再生成新月份` : `已启用「${plan.name}」，会补生成到期且从未执行过的月份`);
  } catch (error) {
    button.disabled = false;
    showStatus(errorText(error), "error");
  } finally {
    recurringToggleBusy = false;
  }
}

function openRecurringConfirm(kind, target) {
  recurringConfirm = { kind, target };
  recurringConfirmResult = null;
  recurringConfirmBusy = false;
  recurringConfirmTriggerID = kind === "undo" ? target.id : kind === "skip" ? target.plan.id : target.id;
  recurringConfirmError.hidden = true;
  recurringConfirmOk.disabled = false;
  recurringConfirmCancel.disabled = false;
  if (kind === "delete") {
    recurringConfirmTitle.textContent = "删除周期计划";
    recurringConfirmText.textContent = recurringDeleteText(target);
    recurringConfirmOk.textContent = "确认删除";
  } else if (kind === "skip") {
    recurringConfirmTitle.textContent = "跳过本月";
    recurringConfirmText.textContent = recurringSkipText(target.plan, target.month);
    recurringConfirmOk.textContent = "确认跳过";
  } else {
    recurringConfirmTitle.textContent = "撤销周期执行";
    recurringConfirmText.textContent = recurringUndoText(target, money);
    recurringConfirmOk.textContent = "确认撤销";
  }
  recurringConfirmDialog.showModal();
  recurringConfirmCancel.focus();
}

function recurringConfirmActionText(kind, busy) {
  if (kind === "delete") return busy ? "正在删除…" : "确认删除";
  if (kind === "skip") return busy ? "正在跳过…" : "确认跳过";
  return busy ? "正在撤销…" : "确认撤销";
}

recurringConfirmCancel.addEventListener("click", () => {
  if (!recurringConfirmBusy) recurringConfirmDialog.close();
});
recurringConfirmDialog.addEventListener("cancel", (event) => {
  if (recurringConfirmBusy) event.preventDefault();
});
recurringConfirmDialog.addEventListener("click", (event) => {
  if (event.target === recurringConfirmDialog && !recurringConfirmBusy) recurringConfirmDialog.close();
});
recurringConfirmDialog.addEventListener("close", () => {
  const triggerID = recurringConfirmTriggerID;
  const kind = recurringConfirm?.kind || "";
  recurringConfirmBusy = false;
  recurringConfirm = null;
  recurringConfirmResult = null;
  const selector = kind === "undo" ? `[data-undo-recurring="${CSS.escape(triggerID)}"]`
    : kind === "skip" ? `[data-skip-recurring="${CSS.escape(triggerID)}"]`
      : `[data-delete-recurring="${CSS.escape(triggerID)}"]`;
  const panel = recurringPlanRows.closest("#recurring-panel") || document;
  const trigger = triggerID && panel.querySelector(selector);
  (trigger || recurringOpen).focus();
});
recurringConfirmOk.addEventListener("click", async () => {
  if (recurringConfirmBusy || !recurringConfirm) return;
  recurringConfirmError.hidden = true;
  const { kind, target } = recurringConfirm;
  const actionLabel = kind === "delete" ? "删除" : kind === "skip" ? "跳过" : "撤销";
  if (!recurringConfirmResult) {
    recurringConfirmBusy = true;
    recurringConfirmOk.disabled = true;
    recurringConfirmCancel.disabled = true;
    recurringConfirmOk.textContent = recurringConfirmActionText(kind, true);
    try {
      if (kind === "delete") {
        await call("RecurringService.Delete", target.id);
        recurringConfirmResult = { ok: true };
      } else if (kind === "skip") {
        recurringConfirmResult = (await call("RecurringService.SkipMonth", target.plan.id, target.month)) || { ok: true };
      } else {
        recurringConfirmResult = (await call("RecurringService.UndoRun", target.id)) || { ok: true };
      }
    } catch (error) {
      recurringConfirmBusy = false;
      recurringConfirmOk.disabled = false;
      recurringConfirmCancel.disabled = false;
      recurringConfirmOk.textContent = recurringConfirmActionText(kind, false);
      showRecurringConfirmError(errorText(error));
      return;
    }
  } else {
    recurringConfirmBusy = true;
    recurringConfirmOk.disabled = true;
    recurringConfirmCancel.disabled = true;
    recurringConfirmOk.textContent = "正在刷新…";
  }
  try {
    await reloadAccounts();
  } catch (error) {
    recurringConfirmBusy = false;
    recurringConfirmOk.disabled = false;
    recurringConfirmCancel.disabled = false;
    recurringConfirmOk.textContent = "重试刷新";
    showRecurringConfirmError(`${actionLabel}已提交，但列表刷新失败：${errorText(error)}`);
    return;
  }
  recurringConfirmBusy = false;
  recurringConfirmResult = null;
  recurringConfirm = null;
  recurringConfirmDialog.close();
  showStatus(kind === "delete" ? "周期计划已删除，历史快照和执行记录已保留"
    : kind === "skip" ? "已跳过本期，不再自动生成这一期" : "已撤销周期执行，这一期不会自动重生成");
});

/* ---------- purposes ---------- */

const purposesView = document.getElementById("purposes-view");
const purposeRows = document.getElementById("purpose-rows");
const purposeEditor = document.getElementById("purpose-editor");
const purposeForm = document.getElementById("purpose-form");
const deletePurpose = document.getElementById("purpose-delete");
const purposeAccountsDialog = document.getElementById("purpose-accounts-dialog");
const purposeDialogTitleEl = document.getElementById("purpose-dialog-title");
const purposeDialogSub = document.getElementById("purpose-dialog-sub");
const purposeDialogError = document.getElementById("purpose-dialog-error");
const purposeAccountList = document.getElementById("purpose-account-list");
const purposeAccountEmpty = document.getElementById("purpose-account-empty");
const purposeDialogClose = document.getElementById("purpose-dialog-close");
const purposeDialogDone = document.getElementById("purpose-dialog-done");

let purposeData = { purposes: [], accounts: [] };
let purposeDialogPurpose = { id: "", name: "" };
let purposeReloading = false;
let purposeAssigning = false;

function editPurpose(p) {
  purposeForm.dataset.id = p?.id || "";
  text("#purpose-editor-title", p ? `编辑用途 · ${p.name}` : "新建用途");
  purposeForm.elements.purposeName.value = p?.name || "";
  purposeForm.elements.purposeName.readOnly = p?.id === "unclassified";
  purposeForm.elements.target.value = p?.target_cents == null ? "" : centsToYuan(p.target_cents);
  deletePurpose.hidden = !p || p.id === "unclassified";
  purposeEditor.hidden = false;
  (purposeForm.elements.purposeName.readOnly ? purposeForm.elements.target : purposeForm.elements.purposeName).focus();
}

function syncPurposeControls() {
  const busy = purposeReloading || purposeAssigning;
  for (const button of purposeRows.querySelectorAll("button")) button.disabled = busy;
  for (const select of purposeAccountList.querySelectorAll("select")) select.disabled = busy;
  purposeDialogClose.disabled = busy;
  purposeDialogDone.disabled = busy;
}

function purposeAccountMeta(row) {
  const parts = [];
  if (row.parent_context) parts.push(row.parent_context);
  if (!row.is_portfolio && row.platform) parts.push(row.platform);
  if (typeLabels[row.type]) parts.push(typeLabels[row.type]);
  return parts.join(" · ");
}

function renderPurposeRows() {
  purposeRows.replaceChildren();
  for (const p of purposeData.purposes) {
    const row = purposeRows.insertRow();
    const name = row.insertCell();
    name.className = "l account-name";
    name.textContent = p.name;
    const total = row.insertCell();
    total.className = "num";
    total.dataset.label = "当前合计";
    total.textContent = money(p.total_cents);
    for (const [currency, cents] of Object.entries(p.other_totals_cents || {})) {
      total.append(efundNode("div", "account-date", `${currency} ${(cents / 100).toLocaleString("zh-CN", { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`));
    }
    const goal = row.insertCell();
    const progress = row.insertCell();
    goal.className = progress.className = "num";
    const bar = purposeProgressBar(p);
    if (bar) {
      goal.dataset.label = "目标金额";
      progress.dataset.label = "完成进度";
      goal.textContent = money(p.target_cents);
      const meter = efundNode("progress", "purpose-progress");
      meter.max = 100;
      meter.value = bar.value;
      meter.setAttribute("aria-label", `${p.name}完成进度`);
      meter.setAttribute("aria-valuetext", bar.label);
      progress.append(bar.label, meter);
    }
    const actions = row.insertCell();
    const group = efundNode("span", "purpose-row-actions");
    const accounts = efundNode("button", "btn text purpose-assign-btn", purposeAssignButtonLabel(p, purposeAccounts(purposeData.accounts, p.id).length));
    accounts.type = "button";
    accounts.dataset.purposeAssign = p.id;
    accounts.setAttribute("aria-label", p.id === "unclassified" ? "分配未分类账户的用途" : `查看「${p.name}」下的账户`);
    accounts.addEventListener("click", () => openPurposeAccounts(p));
    const edit = efundNode("button", "btn text", "编辑");
    edit.type = "button";
    edit.setAttribute("aria-label", `编辑${p.name}`);
    edit.addEventListener("click", () => editPurpose(p));
    group.append(accounts, edit);
    actions.append(group);
  }
  syncPurposeControls();
}

async function fetchPurposeData() {
  const data = await call("PurposeService.Get");
  purposeData = {
    purposes: Array.isArray(data?.purposes) ? data.purposes : [],
    accounts: Array.isArray(data?.accounts) ? data.accounts : [],
  };
  return purposeData;
}

async function reloadPurposes() {
  purposeReloading = true;
  syncPurposeControls();
  try {
    const [, prefs] = await Promise.all([fetchPurposeData(), call("PreferencesService.Get")]);
    text('[type="submit"]', prefs.confirm_large_changes ? "提交待确认" : "保存", purposeForm);
    deletePurpose.textContent = prefs.confirm_large_changes ? "提交删除" : "删除用途";
    purposeEditor.hidden = true;
    renderPurposeRows();
    if (purposeAccountsDialog.open) renderPurposeAccountsDialog();
  } finally {
    purposeReloading = false;
    syncPurposeControls();
  }
}

function currentPurposeForDialog() {
  const found = purposeData.purposes.find(p => p.id === purposeDialogPurpose.id);
  if (found) return found;
  if (purposeDialogPurpose.id === "unclassified") return { id: "unclassified", name: purposeDialogPurpose.name || "未分类" };
  return purposeDialogPurpose;
}

function renderPurposeAccountsDialog() {
  const purpose = currentPurposeForDialog();
  const rows = purposeAccounts(purposeData.accounts, purposeDialogPurpose.id);
  purposeDialogTitleEl.textContent = purposeDialogTitle(purpose);
  const total = typeof purpose.total_cents === "number" ? `当前合计 ${money(purpose.total_cents)} · ` : "";
  purposeDialogSub.textContent = `${total}改下拉即提交；组合可选择跟随上级账户。`;
  purposeAccountEmpty.textContent = PURPOSE_ACCOUNTS_EMPTY;
  purposeAccountEmpty.hidden = rows.length > 0;
  purposeAccountList.hidden = rows.length === 0;
  purposeAccountList.replaceChildren();
  for (const row of rows) {
    const item = efundNode("div", "purpose-account-row");
    item.dataset.purposeAccount = row.id;
    const main = efundNode("div", "purpose-account-main");
    const nameLine = efundNode("div", "purpose-account-name-line");
    nameLine.append(efundNode("strong", "purpose-account-name", row.name));
    if (row.liability_note) nameLine.append(efundNode("span", "purpose-account-note", row.liability_note));
    main.append(nameLine);
    const metaText = purposeAccountMeta(row);
    if (metaText) {
      const meta = efundNode("div", "purpose-account-meta", metaText);
      meta.title = metaText;
      main.append(meta);
    }
    const { options, value } = purposeAssignOptions(purposeData.purposes, row);
    const select = efundNode("select", "purpose-account-select");
    select.setAttribute("aria-label", `「${row.name}」的用途`);
    select.replaceChildren(...options.map(option => new Option(option.label, option.value)));
    select.value = value;
    select.addEventListener("change", () => assignPurposeAccount(row, select, value));
    item.append(main, select);
    purposeAccountList.append(item);
  }
  syncPurposeControls();
}

async function openPurposeAccounts(purpose) {
  if (purposeReloading || purposeAssigning) return;
  purposeDialogPurpose = { id: purpose.id, name: purpose.name };
  purposeReloading = true;
  purposeDialogError.hidden = true;
  syncPurposeControls();
  try {
    await fetchPurposeData();
    renderPurposeRows();
  } catch (error) {
    purposeReloading = false;
    syncPurposeControls();
    showStatus(errorText(error), "error");
    return;
  }
  purposeReloading = false;
  renderPurposeAccountsDialog();
  syncPurposeControls();
  if (!purposeAccountsDialog.open) purposeAccountsDialog.showModal();
  (purposeAccountList.querySelector("select") || purposeDialogDone).focus();
}

async function assignPurposeAccount(row, select, originalValue) {
  if (purposeAssigning || purposeReloading) return;
  const selected = select.value;
  const body = purposeAssignBody(row, selected);
  if (!body) return;
  purposeAssigning = true;
  purposeDialogError.hidden = true;
  syncPurposeControls();
  try {
    let change;
    try {
      change = await call("PurposeService.Submit", body);
    } catch (error) {
      select.value = originalValue;
      purposeDialogError.textContent = errorText(error);
      purposeDialogError.hidden = false;
      return;
    }
    if (change?.status === "pending") {
      purposeAssigning = false;
      purposeAccountsDialog.close();
      await showView("pending", change.message || "用途变更已提交，待确认");
      return;
    }
    const message = purposeAssignedText(row, selected, purposeData.purposes) || change?.message || "用途变更已直接生效";
    try {
      await fetchPurposeData();
    } catch (error) {
      select.value = selected;
      const refreshError = `用途变更已提交，但列表刷新失败：${errorText(error)}`;
      purposeDialogError.textContent = refreshError;
      purposeDialogError.hidden = false;
      showStatus(refreshError, "error");
      return;
    }
    purposeDialogError.hidden = true;
    renderPurposeRows();
    renderPurposeAccountsDialog();
    showStatus(message);
  } finally {
    if (purposeAssigning) {
      purposeAssigning = false;
      syncPurposeControls();
    }
  }
}

purposeDialogClose.addEventListener("click", () => {
  if (!purposeAssigning && !purposeReloading) purposeAccountsDialog.close();
});
purposeDialogDone.addEventListener("click", () => {
  if (!purposeAssigning && !purposeReloading) purposeAccountsDialog.close();
});
purposeAccountsDialog.addEventListener("cancel", event => {
  if (purposeAssigning || purposeReloading) event.preventDefault();
});
purposeAccountsDialog.addEventListener("click", event => {
  if (event.target === purposeAccountsDialog && !purposeAssigning && !purposeReloading) purposeAccountsDialog.close();
});
purposeAccountsDialog.addEventListener("close", () => {
  const id = purposeDialogPurpose.id;
  purposeDialogPurpose = { id: "", name: "" };
  if (purposesView.hidden) return;
  const trigger = id && purposeRows.querySelector(`[data-purpose-assign="${CSS.escape(id)}"]`);
  (trigger || document.getElementById("purpose-new"))?.focus();
});

async function submitPurpose(input) {
  const change = await call("PurposeService.Submit", input);
  purposeEditor.hidden = true;
  await showView(change.status === "pending" ? "pending" : "purposes", change.message);
}

document.getElementById("purpose-new").addEventListener("click", () => editPurpose(null));
document.getElementById("purpose-cancel").addEventListener("click", () => { purposeEditor.hidden = true; });
purposeForm.addEventListener("submit", event => {
  event.preventDefault();
  runPending(() => submitPurpose(purposeDefinition(purposeForm.dataset.id, purposeForm.elements.purposeName.value, purposeForm.elements.target.value)));
});
deletePurpose.addEventListener("click", () => runPending(() => submitPurpose({ action: "delete", purpose_id: purposeForm.dataset.id })));

/* ---------- navigation ---------- */

const includeRealEstate = document.getElementById("include-real-estate");
const confirmLargeChanges = document.getElementById("confirm-large-changes");

function setUpDownColors(value) {
  upDownColors = normalizeUpDownColors(value);
  applyUpDownColors(document.documentElement, upDownColors);
  for (const button of upDownColorsControl.querySelectorAll("button")) {
    const selected = button.dataset.upDownColors === upDownColors;
    button.classList.toggle("on", selected);
    button.setAttribute("aria-pressed", String(selected));
  }
}

async function loadUpDownColors() {
  const prefs = await call("PreferencesService.Get");
  setUpDownColors(prefs.up_down_colors);
  return prefs;
}

upDownColorsControl.addEventListener("click", async (event) => {
  const button = event.target.closest("button[data-up-down-colors]");
  if (!button) return;
  const value = normalizeUpDownColors(button.dataset.upDownColors);
  if (value === upDownColors) return;
  const previous = upDownColors;
  const buttons = [...upDownColorsControl.querySelectorAll("button")];
  for (const item of buttons) item.disabled = true;
  try {
    await call("PreferencesService.SetUpDownColors", value);
    setUpDownColors(value);
  } catch (error) {
    setUpDownColors(previous);
    showStatus(errorText(error), "error");
  } finally {
    for (const item of buttons) item.disabled = false;
  }
});

includeRealEstate.addEventListener("change", async () => {
  const enabled = includeRealEstate.checked;
  includeRealEstate.disabled = true;
  try {
    await call("PreferencesService.SetIncludeRealEstate", enabled);
  } catch (error) {
    includeRealEstate.checked = !enabled;
    showStatus(errorText(error), "error");
    includeRealEstate.disabled = false;
    return;
  }
  if (currentView === "overview") await showView("overview");
});

confirmLargeChanges.addEventListener("change", async () => {
  const enabled = confirmLargeChanges.checked;
  confirmLargeChanges.disabled = true;
  try {
    await call("PreferencesService.SetConfirmLargeChanges", enabled);
  } catch (error) {
    confirmLargeChanges.checked = !enabled;
    showStatus(errorText(error), "error");
  } finally {
    confirmLargeChanges.disabled = false;
  }
});

async function loadAccountLayout() {
  if (!accountLayout) {
    const initial = await call("PreferencesService.AccountLayout");
    accountLayout ??= initial;
  }
}

async function reloadOverview() {
  await loadAccountLayout();
  let overview;
  try {
    overview = await call("OverviewService.Get", overviewScope);
  } catch (error) {
    if (!overviewScope) throw error;
    overviewScope = "";
    overview = await call("OverviewService.Get", "");
  }
  const nextScope = resolveOverviewScope(overviewScope, overview.members || []);
  if (nextScope !== overviewScope) {
    overviewScope = nextScope;
    overview = await call("OverviewService.Get", overviewScope);
  }
  renderOverview(overview);
}

const content = bindContent(call, efundNode, errorText, showStatus, showView, modules => {
  const next = availableView(currentView, modules);
  if (next !== currentView) showView(next);
  else refreshContentPending().catch(error => showStatus(errorText(error), "error"));
});
document.getElementById("content-rescan").addEventListener("click", () => showView(currentView));

// 去掉手动刷新按钮后，回到窗口或从后台恢复时自动重新拉取当前页数据；切页本身仍由 showView 加载。
const autoRefreshViews = new Set([
  "overview", "pending", "accounts", "purposes", "plans", "indexes", "cash-flows", "settings",
]);
let lastAutoRefresh = performance.now();
function autoRefreshCurrentView() {
  if (document.hidden || !autoRefreshViews.has(currentView)) return;
  if (document.querySelector("dialog[open]")) return;
  // 长赢份数的编辑只暂存在内存（保存条可见即还有未保存改动），自动刷新会重渲染整表，先跳过。
  const saveBar = document.getElementById("plan-savebar");
  if (saveBar && !saveBar.hidden) return;
  const active = document.activeElement;
  if (active && typeof active.matches === "function"
    && active.matches("input, select, textarea, [contenteditable='true']")) return;
  const now = performance.now();
  if (now - lastAutoRefresh < 3000) return;
  lastAutoRefresh = now;
  showView(currentView);
}
window.addEventListener("focus", () => {
  if (pendingView.hidden && content.settings.content) refreshContentPending().catch(error => showStatus(errorText(error), "error"));
  autoRefreshCurrentView();
});
document.addEventListener("visibilitychange", () => {
  if (!document.hidden) autoRefreshCurrentView();
});

async function showView(view, successMessage = "") {
  view = availableView(view, content.settings);
  if (view === "loan" && !loanAccount) view = "overview";
  if (currentView === "efund" && view !== "efund") resetEfundSession();
  currentView = view;
  for (const item of navItems) {
    const active = item.dataset.view === view;
    item.classList.toggle("active", active);
    if (active) item.setAttribute("aria-current", "page");
    else item.removeAttribute("aria-current");
  }
  const isContent = contentViews.includes(view);
  document.getElementById("content-view").hidden = !isContent;
  settingsView.hidden = view !== "settings";
  overviewView.hidden = view !== "overview";
  const isPending = view === "pending" || view === "content-pending";
  pendingView.hidden = !isPending;
  loanView.hidden = view !== "loan";
  efundView.hidden = view !== "efund";
  accountsView.hidden = view !== "accounts";
  purposesView.hidden = view !== "purposes";
  plansView.hidden = view !== "plans";
  indexesView.hidden = view !== "indexes";
  cashFlowsView.hidden = view !== "cash-flows";
  hideStatus();
  try {
    if (!isPending) refreshContentPending().catch(error => showStatus(errorText(error), "error"));
    if (isContent) await content.list(view);
    else if (view === "overview") await reloadOverview();
    else if (isPending) await reloadPending();
    else if (view === "settings") {
      content.checkRoot();
      confirmLargeChanges.disabled = true;
      const prefs = await call("PreferencesService.Get");
      confirmLargeChanges.checked = prefs.confirm_large_changes;
      confirmLargeChanges.disabled = false;
      setUpDownColors(prefs.up_down_colors);
      await Promise.all([loadMCPSettings(), loadGrants()]);
      await loadDataBackup();
    } else if (view === "accounts") await reloadAccounts();
    else if (view === "purposes") await reloadPurposes();
    else if (view === "plans") await loadPlans();
    else if (view === "indexes") await loadIndexes();
    else if (view === "cash-flows") await loadCashFlows();
    else if (view === "efund" && efundPreview) renderEfund(efundPreview);
    if (successMessage && currentView === view) showStatus(successMessage);
  } catch (error) {
    showStatus(successMessage ? `${successMessage}。刷新失败：${errorText(error)}` : errorText(error), "error");
  }
}

for (const item of navItems) {
  item.addEventListener("click", () => showView(item.dataset.view));
}

const loadDataBackup = bindDataBackup({
  backup: document.getElementById("data-backup"),
  choose: document.getElementById("data-choose"),
  exportButton: document.getElementById("data-export"),
  hint: document.getElementById("data-restore-hint"),
  command: document.getElementById("data-restore-command"),
  selectedText: document.getElementById("data-restore-selected-text"),
  restoreSelected: document.getElementById("data-restore-selected"),
  directory: document.getElementById("data-backup-dir"),
  count: document.getElementById("data-backup-count"),
  rows: document.getElementById("data-backup-rows"),
  empty: document.getElementById("data-backup-empty"),
  table: document.getElementById("data-backup-table"),
  refresh: document.getElementById("data-backup-refresh"),
  prune: document.getElementById("data-backup-prune"),
  confirmDialog: document.getElementById("data-confirm-dialog"),
  confirmTitle: document.getElementById("data-confirm-title"),
  confirmText: document.getElementById("data-confirm-text"),
  confirmCancel: document.getElementById("data-confirm-cancel"),
  confirmOk: document.getElementById("data-confirm-ok"),
}, call, showStatus, errorText);

const loadMCPSettings = bindMCPSettings({
  toggle: document.getElementById("mcp-autostart"),
  note: document.getElementById("mcp-state"),
  warning: document.getElementById("mcp-warning"),
  connection: document.getElementById("mcp-connection"),
}, call, showStatus);

const loadGrants = bindGrants(grantNodeIDs(), call, showStatus, errorText);
const loadPlans = bindPlans(planNodeIDs(), call, showStatus, errorText, money);
const loadIndexes = bindIndexBoard(indexNodeIDs(), call, showStatus, errorText);
const loadCashFlows = bindCashFlows(cashFlowNodeIDs(), call, showStatus, errorText).load;

function refreshOverviewAtMidnight() {
  const midnight = new Date();
  midnight.setHours(24, 0, 0, 0);
  setTimeout(() => {
    refreshOverviewAtMidnight();
    if (currentView === "overview") showView("overview");
  }, midnight.getTime() - Date.now());
}

setUpDownColors("red_up");
try {
  await loadUpDownColors();
} catch (_) {
  setUpDownColors("red_up");
}
try {
  await content.loadSettings();
  await showView("overview");
} catch (error) {
  content.renderModules();
  await showView("overview");
  showStatus("无法读取模块设置，请重新打开应用。" + errorText(error), "error");
}
refreshOverviewAtMidnight();
loadMCPSettings();
