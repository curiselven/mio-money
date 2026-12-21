import {
  cashFlowCards, cashFlowCategories, cashFlowFormErrors, cashFlowFormInput, cashFlowMemberOptions,
  cashFlowRange, cashFlowRangeLabel, cashFlowRangePresets, cashFlowRow, categoryBreakdown,
  centsToYuanText, currentMonth, directionLabel, formatMoney, monthSummaryRows,
} from "./cash_flows.mjs";
import {
  cashFlowImportBatches, decodeCsvBytes, defaultImportMember, parseCashFlowCsv,
  previewCashFlowImport,
} from "./cash_flow_import.mjs";

const maxImportFileBytes = 32 * 1024 * 1024;

const node = (tag, className = "", textContent = undefined) => {
  const element = document.createElement(tag);
  if (className) element.className = className;
  if (textContent !== undefined) element.textContent = textContent;
  return element;
};

// 方向色只做文字层级：收入用最深的正文色，支出用常规正文色，内部转账用弱化色，
// 结余为负时才用 .neg。刻意不用 .rise/.fall，免得收支和涨跌混在一起。
const directionClass = { income: "cash-flow-income", expense: "cash-flow-expense", transfer: "cash-flow-transfer" };

function cardToneClass(tone) {
  return {
    income: "cash-flow-income",
    expense: "cash-flow-expense",
    net: "cash-flow-net",
    negative: "cash-flow-net neg",
    transfer: "cash-flow-transfer",
  }[tone] || "";
}

function monthCell(text) {
  const cell = node("td", "l cash-flow-month");
  cell.textContent = text;
  return cell;
}

export function cashFlowNodeIDs() {
  const byID = id => document.getElementById(id);
  return {
    view: byID("cash-flows-view"),
    scope: byID("cash-flow-scope"),
    presets: byID("cash-flow-presets"),
    from: byID("cash-flow-from"),
    to: byID("cash-flow-to"),
    rangeLabel: byID("cash-flow-range-label"),
    cards: byID("cash-flow-cards"),
    monthRows: byID("cash-flow-month-rows"),
    monthWrap: byID("cash-flow-months-wrap"),
    monthEmpty: byID("cash-flow-months-empty"),
    expenseCategories: byID("cash-flow-expense-categories"),
    expenseEmpty: byID("cash-flow-expense-empty"),
    incomeCategories: byID("cash-flow-income-categories"),
    incomeEmpty: byID("cash-flow-income-empty"),
    rows: byID("cash-flow-rows"),
    listWrap: byID("cash-flow-list-wrap"),
    listEmpty: byID("cash-flow-list-empty"),
    emptyAdd: byID("cash-flow-empty-add"),
    add: byID("cash-flow-add"),
    dialog: byID("cash-flow-dialog"),
    dialogTitle: byID("cash-flow-dialog-title"),
    form: byID("cash-flow-form"),
    formError: byID("cash-flow-form-error"),
    submit: byID("cash-flow-submit"),
    categoryList: byID("cash-flow-categories"),
    importButton: byID("cash-flow-import"),
    importDialog: byID("cash-flow-import-dialog"),
    importForm: byID("cash-flow-import-form"),
    importFile: byID("cash-flow-import-file"),
    importFileName: byID("cash-flow-import-file-name"),
    importMember: byID("cash-flow-import-member"),
    importSource: byID("cash-flow-import-source"),
    importError: byID("cash-flow-import-error"),
    importResult: byID("cash-flow-import-result"),
    importSummary: byID("cash-flow-import-summary"),
    importErrors: byID("cash-flow-import-errors"),
    importPreview: byID("cash-flow-import-preview"),
    importPreviewRows: byID("cash-flow-import-preview-rows"),
    importSubmit: byID("cash-flow-import-submit"),
    deleteDialog: byID("cash-flow-delete-dialog"),
    deleteText: byID("cash-flow-delete-text"),
    deleteError: byID("cash-flow-delete-error"),
    deleteConfirm: byID("cash-flow-delete-confirm"),
    deleteCancel: byID("cash-flow-delete-cancel"),
  };
}

export function bindCashFlows(nodes, call, showStatus, errorText) {
  let filter = { ...cashFlowRange("year"), member: "" };
  let page = null;
  let preset = "year";
  let editing = null;
  let deleting = null;
  let busy = false;
  let importText = "";
  let importParsed = null;
  let importPreview = null;
  let importExisting = [];
  let importExistingError = "";
  let importExistingPromise = Promise.resolve();
  let importBusy = false;
  let importFileSeq = 0;

  const form = nodes.form;

  function clearError() {
    nodes.formError.textContent = "";
    nodes.formError.hidden = true;
  }

  function showError(message) {
    nodes.formError.textContent = message;
    nodes.formError.hidden = false;
  }

  function renderPresets() {
    nodes.presets.replaceChildren();
    for (const entry of cashFlowRangePresets) {
      const button = node("button", entry.value === preset ? "on" : "", entry.label);
      button.type = "button";
      button.dataset.preset = entry.value;
      button.setAttribute("aria-pressed", String(entry.value === preset));
      nodes.presets.append(button);
    }
  }

  function renderScope() {
    const options = cashFlowMemberOptions(page?.members || []);
    nodes.scope.replaceChildren();
    for (const option of options) {
      const button = node("button", `scope-tab${option.value === filter.member ? " on" : ""}`, option.label);
      button.type = "button";
      button.dataset.scope = option.value;
      button.setAttribute("aria-pressed", String(option.value === filter.member));
      nodes.scope.append(button);
    }
    nodes.scope.hidden = options.length === 0;
  }

  function renderCards() {
    const totals = page?.list?.totals || {};
    nodes.cards.replaceChildren();
    for (const card of cashFlowCards(totals)) {
      const box = node("section", "panel kpi cash-flow-kpi");
      box.dataset.kind = card.key;
      box.append(node("div", "lab", card.label));
      box.append(node("div", `kv cash-flow-kpi-value ${cardToneClass(card.tone)}`.trim(), formatMoney(card.cents)));
      if (card.note) box.append(node("div", "cash-flow-kpi-note", card.note));
      nodes.cards.append(box);
    }
  }

  function renderMonths() {
    const rows = monthSummaryRows(page?.summary?.groups || []);
    nodes.monthRows.replaceChildren();
    nodes.monthWrap.hidden = rows.length === 0;
    nodes.monthEmpty.hidden = rows.length !== 0;
    for (const row of rows) {
      const tr = node("tr");
      const month = monthCell(row.label);
      month.dataset.label = "月份";
      tr.append(month);
      const income = node("td", "num cash-flow-income", formatMoney(row.income_cents));
      income.dataset.label = "收入";
      const expense = node("td", "num cash-flow-expense", formatMoney(row.expense_cents));
      expense.dataset.label = "支出";
      const net = node("td", `num cash-flow-net${row.net_cents < 0 ? " neg" : ""}`, formatMoney(row.net_cents));
      net.dataset.label = "结余";
      const transfer = node("td", "num cash-flow-transfer", row.transfer_cents ? formatMoney(row.transfer_cents) : "—");
      transfer.dataset.label = "内部转账";
      const entries = node("td", "num faint", String(row.entries));
      entries.dataset.label = "记录";
      tr.append(income, expense, net, transfer, entries);
      nodes.monthRows.append(tr);
    }
  }

  function renderCategoryList(host, empty, items, direction) {
    const rows = categoryBreakdown(items, direction);
    host.replaceChildren();
    empty.hidden = rows.length !== 0;
    for (const row of rows) {
      const line = node("div", "cash-flow-category");
      const head = node("div", "cash-flow-category-head");
      head.append(node("strong", "", row.category));
      head.append(node("span", "num", `${formatMoney(row.cents)} · ${row.percent.toFixed(1)}%`));
      const bar = node("div", "cash-flow-bar");
      const fill = node("i");
      fill.style.width = `${row.width}%`;
      bar.append(fill);
      line.append(head, bar);
      host.append(line);
    }
  }

  function renderList() {
    const items = page?.list?.items || [];
    nodes.rows.replaceChildren();
    nodes.listWrap.hidden = items.length === 0;
    nodes.listEmpty.hidden = items.length !== 0;
    for (const raw of items) {
      const row = cashFlowRow(raw);
      const tr = node("tr");
      const month = monthCell(row.month_label);
      month.dataset.label = "月份";
      if (row.occurred_on) month.append(node("span", "cash-flow-date", row.occurred_on));
      const member = node("td", "l", row.member);
      member.dataset.label = "成员";
      const direction = node("td", "l", "");
      direction.dataset.label = "方向";
      direction.append(node("span", `cash-flow-tag ${directionClass[row.direction] || ""}`.trim(), row.direction_label));
      const category = node("td", "l", row.category);
      category.dataset.label = "类别";
      const amount = node("td", "num cash-flow-amount", row.amount_text);
      amount.dataset.label = "金额";
      const note = node("td", "l cash-flow-note", row.note || "—");
      note.dataset.label = "备注";
      const actions = node("td", "l cash-flow-actions");
      const edit = node("button", "btn text small", "编辑");
      edit.type = "button";
      edit.setAttribute("aria-label", `编辑 ${row.month_label} ${row.category} 记录`);
      edit.addEventListener("click", () => openForm(raw));
      const remove = node("button", "btn text small danger-text", "删除");
      remove.type = "button";
      remove.setAttribute("aria-label", `删除 ${row.month_label} ${row.category} 记录`);
      remove.addEventListener("click", () => askDelete(raw));
      actions.append(edit, remove);
      tr.append(month, member, direction, category, amount, note, actions);
      nodes.rows.append(tr);
    }
  }

  function render() {
    renderScope();
    renderPresets();
    nodes.from.value = filter.from_month || "";
    nodes.to.value = filter.to_month || "";
    nodes.rangeLabel.textContent = cashFlowRangeLabel(filter.from_month, filter.to_month);
    renderCards();
    renderMonths();
    const items = page?.list?.items || [];
    renderCategoryList(nodes.expenseCategories, nodes.expenseEmpty, items, "expense");
    renderCategoryList(nodes.incomeCategories, nodes.incomeEmpty, items, "income");
    renderList();
  }

  function fillCategories(direction) {
    const values = cashFlowCategories[direction] || [];
    nodes.categoryList.replaceChildren();
    for (const value of values) {
      const option = node("option");
      option.value = value;
      nodes.categoryList.append(option);
    }
  }

  function fillMembers(selected) {
    const select = form.elements.member;
    select.replaceChildren();
    for (const member of page?.members || []) {
      const option = node("option", "", member.name);
      option.value = member.name;
      if (member.name === selected) option.selected = true;
      select.append(option);
    }
    if (!select.options.length) {
      const option = node("option", "", "请先在账户管理里添加成员");
      option.value = "";
      select.append(option);
    }
  }

  function openForm(record = null) {
    editing = record;
    clearError();
    nodes.dialogTitle.textContent = record ? "编辑记录" : "添加记录";
    nodes.submit.textContent = record ? "保存修改" : "保存";
    form.elements.month.value = record?.month || filter.to_month || currentMonth();
    form.elements.occurred_on.value = record?.occurred_on || "";
    form.elements.direction.value = record?.direction || "expense";
    form.elements.category.value = record?.category || "";
    form.elements.amount.value = record ? centsToYuanText(record.amount_cents) : "";
    form.elements.note.value = record?.note || "";
    fillCategories(record?.direction || "expense");
    fillMembers(record?.member || filter.member || page?.members?.[0]?.name || "");
    if (!nodes.dialog.open) nodes.dialog.showModal();
    form.elements.month.focus();
  }

  function closeForm() {
    if (nodes.dialog.open) nodes.dialog.close();
    editing = null;
  }

  function askDelete(record) {
    deleting = record;
    nodes.deleteError.hidden = true;
    nodes.deleteError.textContent = "";
    nodes.deleteText.textContent = `${record.month} · ${record.member} · ${directionLabel(record.direction)} · ${record.category} ${formatMoney(record.amount_cents)}。删除后不能恢复。`;
    if (!nodes.deleteDialog.open) nodes.deleteDialog.showModal();
  }

  function closeDelete() {
    if (nodes.deleteDialog.open) nodes.deleteDialog.close();
    deleting = null;
  }

  async function reload() {
    page = await call("CashFlowService.Get", filter);
    render();
  }

  async function run(task, errorBox = null) {
    if (busy) return;
    busy = true;
    try {
      await task();
    } catch (error) {
      if (errorBox) {
        errorBox.textContent = errorText(error);
        errorBox.hidden = false;
      } else showStatus(errorText(error), "error");
    } finally {
      busy = false;
    }
  }

  function clearImportError() {
    nodes.importError.textContent = "";
    nodes.importError.hidden = true;
  }

  function showImportError(message) {
    nodes.importError.textContent = message;
    nodes.importError.hidden = false;
  }

  function fillImportMembers(selected) {
    nodes.importMember.replaceChildren();
    for (const member of page?.members || []) {
      const option = node("option", "", member.name);
      option.value = member.name;
      if (member.name === selected) option.selected = true;
      nodes.importMember.append(option);
    }
    if (!nodes.importMember.options.length) {
      const option = node("option", "", "请先在账户管理里添加成员");
      option.value = "";
      nodes.importMember.append(option);
    }
  }

  function clearImportPreview() {
    importPreview = null;
    nodes.importResult.hidden = true;
    nodes.importSummary.replaceChildren();
    nodes.importErrors.replaceChildren();
    nodes.importErrors.hidden = true;
    nodes.importPreviewRows.replaceChildren();
    nodes.importPreview.hidden = true;
    nodes.importSubmit.disabled = true;
    nodes.importSubmit.textContent = "确认导入";
  }

  function resetImport() {
    importFileSeq += 1;
    importText = "";
    importParsed = null;
    importExistingError = "";
    importBusy = false;
    clearImportError();
    clearImportPreview();
    nodes.importFile.value = "";
    nodes.importFileName.textContent = "未选择文件";
    nodes.importSource.value = "auto";
  }

  function loadImportExisting() {
    importExisting = [];
    importExistingError = "";
    importExistingPromise = call("CashFlowService.Get", {})
      .then(result => {
        importExisting = result?.list?.items || [];
        if (importParsed) renderImportPreview();
      })
      .catch(error => {
        importExistingError = errorText(error);
        if (importParsed) renderImportPreview();
      });
  }

  function renderImportResult(preview) {
    nodes.importResult.hidden = false;
    nodes.importSummary.replaceChildren();
    const sourceLine = node("span", "cash-flow-import-source",
      `来源：${preview.source_label} · 共 ${preview.total} 条，可导入 ${preview.importable_count} 条`
      + `（收入 ${preview.income_count} 条共 ${formatMoney(preview.income_cents)}，`
      + `支出 ${preview.expense_count} 条共 ${formatMoney(preview.expense_cents)}）`);
    const skippedLine = node("span", "cash-flow-import-skipped",
      `跳过 ${preview.skipped_total} 条（不计收支 ${preview.not_included} 条、`
      + `重复跳过 ${preview.duplicates} 条、无法解析 ${preview.invalid.length} 条）`);
    nodes.importSummary.append(sourceLine, skippedLine);

    nodes.importErrors.replaceChildren();
    const examples = preview.invalid.slice(0, 5);
    for (const item of examples) {
      nodes.importErrors.append(node("li", "", `第 ${item.line} 行：${item.reason}`));
    }
    const rest = preview.invalid.length - examples.length;
    if (rest > 0) nodes.importErrors.append(node("li", "faint", `另有 ${rest} 行无法解析`));
    nodes.importErrors.hidden = examples.length === 0;

    nodes.importPreviewRows.replaceChildren();
    for (const row of preview.preview_rows) {
      const tr = node("tr");
      tr.append(
        node("td", "l num", row.occurred_on),
        node("td", "l", directionLabel(row.direction)),
        node("td", "l", row.category),
        node("td", "num", formatMoney(row.amount_cents)),
        node("td", "l cash-flow-import-note", row.note || "—"),
      );
      nodes.importPreviewRows.append(tr);
    }
    nodes.importPreview.hidden = preview.preview_rows.length === 0;
    nodes.importSubmit.disabled = importBusy || preview.importable_count === 0 || !nodes.importMember.value;
    nodes.importSubmit.textContent = "确认导入";
  }

  function renderImportPreview() {
    if (!importParsed) {
      clearImportPreview();
      return;
    }
    if (importExistingError) {
      clearImportPreview();
      showImportError(`读取已有记录失败：${importExistingError}`);
      return;
    }
    clearImportError();
    importPreview = previewCashFlowImport(importParsed, {
      member: nodes.importMember.value,
      existing: importExisting,
    });
    renderImportResult(importPreview);
  }

  function parseImportText() {
    clearImportError();
    if (!importText) {
      importParsed = null;
      clearImportPreview();
      return;
    }
    try {
      importParsed = parseCashFlowCsv(importText, { source: nodes.importSource.value });
      renderImportPreview();
    } catch (error) {
      importParsed = null;
      clearImportPreview();
      showImportError(errorText(error));
    }
  }

  function openImport() {
    resetImport();
    fillImportMembers(defaultImportMember(page?.members || [], filter.member));
    if (!nodes.importDialog.open) nodes.importDialog.showModal();
    loadImportExisting();
  }

  function closeImport() {
    if (importBusy) return;
    if (nodes.importDialog.open) nodes.importDialog.close();
  }

  async function confirmImport() {
    if (importBusy || !importPreview || importPreview.importable_count === 0) return;
    if (importExistingError) {
      showImportError(`读取已有记录失败：${importExistingError}`);
      return;
    }
    const preview = importPreview;
    importBusy = true;
    nodes.importSubmit.disabled = true;
    nodes.importSubmit.textContent = "正在导入…";
    let imported = 0;
    try {
      for (const batch of cashFlowImportBatches(preview.importable, 500)) {
        const items = batch.map(row => {
          const item = {
            month: row.month,
            occurred_on: row.occurred_on,
            member: row.member,
            direction: row.direction,
            category: row.category,
            amount_cents: row.amount_cents,
          };
          if (row.note) item.note = row.note;
          if (row.external_id) item.external_id = row.external_id;
          return item;
        });
        const result = await call("CashFlowService.Import", { source: preview.source_label, items });
        imported += Number(result?.imported) || 0;
      }
    } catch (error) {
      importBusy = false;
      nodes.importSubmit.disabled = false;
      nodes.importSubmit.textContent = "确认导入";
      const prefix = imported > 0 ? `已导入 ${imported} 条，` : "";
      showImportError(`${prefix}${errorText(error)}`);
      return;
    }
    importBusy = false;
    closeImport();
    const skipped = Math.max(0, preview.total - imported);
    try {
      await reload();
    } catch (error) {
      showStatus(`已导入 ${imported} 条，跳过 ${skipped} 条；刷新失败：${errorText(error)}`, "error");
      return;
    }
    showStatus(`已导入 ${imported} 条，跳过 ${skipped} 条`);
  }

  function applyPreset(value) {
    preset = value;
    filter = { ...filter, ...cashFlowRange(value) };
  }

  nodes.presets.addEventListener("click", event => {
    const button = event.target.closest("button[data-preset]");
    if (!button) return;
    applyPreset(button.dataset.preset);
    run(reload);
  });

  for (const input of [nodes.from, nodes.to]) {
    input.addEventListener("change", () => {
      const next = { ...filter, from_month: nodes.from.value, to_month: nodes.to.value };
      if (next.from_month && next.to_month && next.from_month > next.to_month) {
        showStatus("起始月不能晚于结束月", "error");
        nodes.from.value = filter.from_month || "";
        nodes.to.value = filter.to_month || "";
        return;
      }
      preset = "";
      filter = next;
      run(reload);
    });
  }

  nodes.scope.addEventListener("click", event => {
    const button = event.target.closest("button[data-scope]");
    if (!button) return;
    filter = { ...filter, member: button.dataset.scope || "" };
    run(reload);
  });

  nodes.add.addEventListener("click", () => openForm(null));
  nodes.emptyAdd.addEventListener("click", () => openForm(null));
  for (const button of nodes.view.querySelectorAll(".cash-flow-cancel")) {
    button.addEventListener("click", closeForm);
  }
  nodes.deleteCancel.addEventListener("click", closeDelete);

  nodes.importButton.addEventListener("click", openImport);
  nodes.importSubmit.addEventListener("click", confirmImport);
  nodes.importForm.addEventListener("submit", event => {
    event.preventDefault();
    confirmImport();
  });
  nodes.importMember.addEventListener("change", () => {
    if (importParsed) renderImportPreview();
  });
  nodes.importSource.addEventListener("change", () => {
    if (importText) parseImportText();
  });
  for (const button of nodes.importDialog.querySelectorAll(".cash-flow-import-cancel")) {
    button.addEventListener("click", closeImport);
  }
  nodes.importDialog.addEventListener("close", resetImport);
  nodes.importDialog.addEventListener("cancel", event => {
    if (importBusy) event.preventDefault();
  });
  nodes.importFile.addEventListener("change", async () => {
    const file = nodes.importFile.files?.[0];
    if (!file) return;
    const seq = ++importFileSeq;
    clearImportError();
    importParsed = null;
    importText = "";
    clearImportPreview();
    nodes.importFileName.textContent = file.name;
    if (file.size > maxImportFileBytes) {
      showImportError("文件过大：超过 32 MB 上限");
      return;
    }
    try {
      const buffer = await file.arrayBuffer();
      if (seq !== importFileSeq) return;
      importText = decodeCsvBytes(buffer);
      await importExistingPromise;
      if (seq !== importFileSeq) return;
      parseImportText();
    } catch (error) {
      if (seq !== importFileSeq) return;
      importParsed = null;
      clearImportPreview();
      showImportError(errorText(error));
    }
  });

  form.elements.direction.addEventListener("change", () => {
    fillCategories(form.elements.direction.value);
    if (form.elements.direction.value === "transfer" && !form.elements.category.value.trim()) {
      form.elements.category.value = "内部转账";
    }
  });

  form.addEventListener("submit", event => {
    event.preventDefault();
    clearError();
    const values = {
      month: form.elements.month.value,
      occurred_on: form.elements.occurred_on.value,
      member: form.elements.member.value,
      direction: form.elements.direction.value,
      category: form.elements.category.value,
      amount: form.elements.amount.value,
      note: form.elements.note.value,
    };
    const errors = cashFlowFormErrors(values);
    const first = Object.keys(errors)[0];
    if (first) {
      showError(errors[first]);
      return;
    }
    let input;
    try {
      input = cashFlowFormInput(values, editing?.id || "");
    } catch (error) {
      showError(errorText(error));
      return;
    }
    run(async () => {
      nodes.submit.disabled = true;
      nodes.submit.textContent = "保存中…";
      try {
        await call("CashFlowService.Save", input);
      } finally {
        nodes.submit.disabled = false;
        nodes.submit.textContent = editing?.id ? "保存修改" : "保存";
      }
      closeForm();
      await reload();
      showStatus(input.id ? "记录已更新" : "记录已添加");
    }, nodes.formError);
  });

  nodes.deleteConfirm.addEventListener("click", () => {
    if (!deleting) return;
    run(async () => {
      nodes.deleteConfirm.disabled = true;
      nodes.deleteConfirm.textContent = "删除中…";
      try {
        await call("CashFlowService.Delete", deleting.id);
      } finally {
        nodes.deleteConfirm.disabled = false;
        nodes.deleteConfirm.textContent = "删除";
      }
      closeDelete();
      await reload();
      showStatus("记录已删除");
    }, nodes.deleteError);
  });

  return { load: reload };
}
