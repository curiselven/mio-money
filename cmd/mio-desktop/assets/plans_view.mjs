import {
  commitPlanChanges, completion, formatUnits, gapState, groupPlanItems, groupPlanItemsByIndex,
  linkedPlanLabel, planAccountInput, planCategoryOptions, planChangeKey, planChangeSummary,
  planChangeWrite, planIndexLabel, planIndexOptions, planInputChanged, planLinkFor, planMyUnitsInput,
  planMyUnitsRecorded, planSetupState, prunePlanChanges, remainingUnits, sameCodeCandidates,
  suggestedUnits, unitsInput,
} from "./plans.mjs";

const node = (tag, className = "", textContent = undefined) => {
  const element = document.createElement(tag);
  if (className) element.className = className;
  if (textContent !== undefined) element.textContent = textContent;
  return element;
};

const pad = value => String(value).padStart(2, "0");

function formatDateTime(value) {
  if (!value) return "";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

function stat(label, value, className = "") {
  const box = node("div", "plan-stat");
  box.append(node("span", "", label), node("strong", className, value));
  return box;
}

function numCell(value, extra = "") {
  const cell = node("td", `num ${extra}`.trim());
  cell.textContent = value;
  return cell;
}

function actionButton(label, action, code) {
  const button = node("button", "btn text small plan-link-btn", label);
  button.type = "button";
  button.dataset.action = action;
  button.dataset.code = code;
  return button;
}

// 输入框只暂存改动，保存由页面底部的悬浮条统一提交。说明文字放进 title，
// 不占行高；aria-label 仍是完整字段名。
function inlineForm(kind, value, original, code, name, ariaLabel, planID, hint = "") {
  const form = node("form", "plan-inline");
  form.dataset.kind = kind;
  form.dataset.plan = planID;
  form.dataset.code = code;
  form.dataset.name = name || "";
  form.dataset.original = String(original ?? "");
  const input = node("input", "in");
  input.inputMode = "decimal";
  input.value = value ?? "";
  input.setAttribute("aria-label", ariaLabel);
  if (hint) input.title = hint;
  const error = node("small", "plan-inline-error");
  error.setAttribute("role", "alert");
  error.hidden = true;
  form.append(input, error);
  return form;
}

export function bindPlans(nodes, call, showStatus, errorText, money) {
  let plans = [];
  let candidates = [];
  let accounts = { accounts: [], portfolios: [] };
  let selected = "";
  let busy = false;
  let linkPool = [];
  let unmarkArmed = false;
  let setupOpen = false;
  let viewMode = "category";
  // 外部关联明细按品种代码记住展开状态，保存后重新渲染不收起。
  const openExternal = new Set();
  // 未保存的编辑按「计划账户 + 字段 + 品种代码 + 外部账户」暂存；类别和跟踪指数按
  // 基金代码全局暂存，同一代码在不同计划账户显示同一暂存值。切换页签后仍保留。
  const dirty = new Map();
  // 校验或写入失败的就近提示，按同一改动键记录；重新渲染后仍按暂存状态显示。
  const fieldErrors = new Map();
  const controls = new WeakMap();

  const setupForm = nodes.setupForm;
  const accountForm = nodes.accountForm;
  const linkForm = nodes.linkForm;
  const linkSelect = linkForm.elements.holding;
  const linkUnits = linkForm.elements.units;

  function currentPlan() {
    return plans.find(plan => plan.account_id === selected) ?? null;
  }

  function changeKey(planID, kind, code, planCode = "", account = "") {
    return planChangeKey(planID, kind, code, planCode, account);
  }

  function stagedValue(planID, kind, code, planCode, account, fallback) {
    return dirty.get(changeKey(planID, kind, code, planCode, account))?.raw ?? fallback;
  }

  function refreshControl(element) {
    const info = controls.get(element);
    if (!info) return;
    const message = fieldErrors.get(info.key) || "";
    if (info.input) info.input.setAttribute("aria-invalid", message ? "true" : "false");
    if (info.error) {
      info.error.textContent = message;
      info.error.hidden = !message;
    }
  }

  function bindControl(element, key, input, error) {
    controls.set(element, { key, input, error });
    refreshControl(element);
  }

  function syncFieldErrors() {
    for (const element of nodes.rows.querySelectorAll("form, select")) refreshControl(element);
  }

  function renderSaveBar() {
    const summary = planChangeSummary(dirty.values());
    nodes.saveBar.hidden = !summary;
    nodes.saveText.textContent = summary;
    nodes.saveButton.disabled = busy || !dirty.size;
    nodes.saveButton.textContent = busy && dirty.size ? "保存中…" : "保存";
  }

  function recordChange(form) {
    const input = form.querySelector("input");
    const kind = form.dataset.kind;
    if (!input || !kind) return;
    const planID = form.dataset.plan || "";
    const code = form.dataset.code || "";
    const planCode = form.dataset.planCode || "";
    const account = form.dataset.account || "";
    const key = changeKey(planID, kind, code, planCode, account);
    fieldErrors.delete(key);
    if (!planInputChanged(input.value, form.dataset.original)) {
      dirty.delete(key);
    } else {
      dirty.set(key, {
        key, plan_id: planID, kind, code, plan_code: planCode, account,
        name: form.dataset.name || "", raw: input.value,
      });
    }
    refreshControl(form);
    renderSaveBar();
  }

  function recordSelectChange(select) {
    const kind = select.dataset.category ? "category" : "index";
    const planID = select.dataset.plan || "";
    const code = select.dataset.code || "";
    const key = changeKey(planID, kind, code);
    fieldErrors.delete(key);
    if (!planInputChanged(select.value, select.dataset.original)) {
      dirty.delete(key);
    } else {
      dirty.set(key, {
        key, plan_id: planID, kind, code, plan_code: "", account: "",
        name: select.dataset.name || "", raw: select.value,
      });
    }
    refreshControl(select);
    renderSaveBar();
  }

  function pruneDirty() {
    const kept = new Set(prunePlanChanges([...dirty.values()], plans).map(change => change.key));
    for (const key of [...dirty.keys()]) {
      if (kept.has(key)) continue;
      dirty.delete(key);
      fieldErrors.delete(key);
    }
  }

  async function saveChanges() {
    if (!dirty.size) return;
    await run(async () => {
      renderSaveBar();
      const snapshot = [...dirty.values()];
      const result = await commitPlanChanges(snapshot, change => planChangeWrite(change, call));
      for (const saved of result.saved) {
        if (dirty.get(saved.key) === saved) dirty.delete(saved.key);
        fieldErrors.delete(saved.key);
      }
      for (const invalid of result.errors) fieldErrors.set(invalid.key, invalid.message);
      if (result.failed) fieldErrors.set(result.failed.key, errorText(result.failure));
      syncFieldErrors();
      if (result.errors.length) {
        showStatus(`有改动未保存：${result.errors[0].message}`, "error");
        return;
      }
      let refreshError = null;
      try {
        await reload();
      } catch (error) {
        refreshError = error;
      }
      let message;
      if (result.failure) {
        message = result.saved.length
          ? `已保存 ${result.saved.length} 处改动，其余未保存：${errorText(result.failure)}`
          : `保存失败，改动仍保留：${errorText(result.failure)}`;
      } else {
        message = `已保存 ${result.saved.length} 处改动`;
      }
      showStatus(refreshError ? `${message}。刷新失败：${errorText(refreshError)}` : message,
        result.failure || refreshError ? "error" : "ok");
    });
  }

  function showDialog(dialog) {
    if (!dialog.open) dialog.showModal();
  }

  function hideDialog(dialog) {
    if (dialog.open) dialog.close();
  }

  function clearError(box) {
    box.textContent = "";
    box.hidden = true;
  }

  function showError(box, message) {
    box.textContent = message;
    box.hidden = false;
  }

  async function run(task, errorBox = null) {
    if (busy) return;
    busy = true;
    try {
      await task();
    } catch (error) {
      if (errorBox) showError(errorBox, errorText(error));
      else showStatus(errorText(error), "error");
    } finally {
      busy = false;
      renderSaveBar();
    }
  }

  async function reload() {
    const [list, holdings, tree] = await Promise.all([
      call("PlanService.Plans"), call("PlanService.Candidates"), call("AccountService.List"),
    ]);
    plans = list || [];
    candidates = holdings || [];
    accounts = tree || { accounts: [], portfolios: [] };
    if (!plans.some(plan => plan.account_id === selected)) selected = plans[0]?.account_id ?? "";
    pruneDirty();
    render();
  }

  function renderSetup() {
    const state = planSetupState(plans, accounts, setupOpen);
    nodes.setup.hidden = !state.visible;
    nodes.accountAdd.hidden = !state.showAddButton;
    nodes.accountAdd.textContent = setupOpen ? "收起添加" : "添加计划账户";
    nodes.accountAdd.setAttribute("aria-expanded", setupOpen ? "true" : "false");
    if (!state.visible) return;
    nodes.setupAccount.replaceChildren();
    for (const account of state.options) {
      nodes.setupAccount.append(new Option(account.name, account.id));
    }
    const submit = setupForm.querySelector('[type="submit"]');
    submit.disabled = !state.canSubmit;
    nodes.setupHint.textContent = state.canSubmit
      ? "选择且慢下的长赢账户。基准份数可留空，留空表示没有总份数上限；标记后就能在持仓行和这里填份数。"
      : "没有可选账户：请先在账户管理里新建一个没有组合的投资账户，并写入快照。";
  }

  function renderStats(plan) {
    nodes.stats.replaceChildren();
    const hasManual = (plan.items || []).some(item => planMyUnitsRecorded(item));
    const hasExternal = (plan.items || []).some(item => (item.external || []).length);
    nodes.stats.append(stat("E 大目标", `${formatUnits(plan.target_units)} 份`));
    nodes.stats.append(stat("且慢份数", hasManual ? `${formatUnits(plan.my_units)} 份` : "未填写"));
    nodes.stats.append(stat("外部份数", hasExternal ? `${formatUnits(plan.external_units)} 份` : "—"));
    nodes.stats.append(stat("合计", `${formatUnits(plan.total_units)} 份`));
    const gap = gapState(plan.gap_units);
    nodes.stats.append(stat("差额", gap.label.replace(" 份", ""), `plan-gap plan-gap-${gap.kind}`));
    if (plan.base_units != null) {
      const percent = Number.isFinite(plan.percent)
        ? `${plan.percent.toLocaleString("zh-CN", { maximumFractionDigits: 2 })}%`
        : "—";
      nodes.stats.append(stat("完成度", percent));
    }
  }

  function externalList(item, planID) {
    const list = node("div", "plan-external-list");
    for (const holding of item.external) {
      const block = node("div", "plan-external-item");
      const info = node("div", "plan-external-info");
      const planCode = holding.plan_code || item.code;
      info.append(node("span", "plan-external-account", holding.account_name || holding.account_id));
      info.append(node("span", "num", money(holding.market_value_cents)));
      if (planCode !== holding.code) info.append(node("small", "hint", `计划代码 ${planCode}`));
      info.append(node("small", "hint", holding.as_of ? `快照 ${holding.as_of}` : "无已确认快照"));
      if (holding.missing) info.append(node("span", "efund-tag warn-tag", "快照中已无"));
      block.append(info);

      const form = node("form", "plan-link-units");
      form.dataset.kind = "link";
      form.dataset.plan = planID;
      form.dataset.planCode = planCode;
      form.dataset.account = holding.account_id;
      form.dataset.code = holding.code;
      form.dataset.original = holding.units;
      const input = node("input", "in");
      input.inputMode = "decimal";
      input.value = stagedValue(planID, "link", holding.code, planCode, holding.account_id,
        holding.units);
      input.setAttribute("aria-label", `${holding.account_name || holding.account_id} 外部份数`);
      const unlink = node("button", "btn text small", "解除");
      unlink.type = "button";
      unlink.dataset.unlink = "1";
      unlink.dataset.plan = planID;
      unlink.dataset.planCode = planCode;
      unlink.dataset.account = holding.account_id;
      unlink.dataset.code = holding.code;
      const error = node("small", "plan-inline-error");
      error.setAttribute("role", "alert");
      error.hidden = true;
      form.append(input, unlink, error);
      bindControl(form, changeKey(planID, "link", holding.code, planCode, holding.account_id), input, error);
      block.append(form);

      if (holding.linked_total_units && holding.linked_total_units !== holding.units) {
        block.append(node("small", "hint",
          `这只持仓总关联 ${formatUnits(holding.linked_total_units)} 份`));
      }
      const hint = node("small", "hint");
      hint.textContent = holding.suggested_units
        ? `按${holding.suggested_basis === "cost" ? "成本" : "市值"}建议 ${holding.suggested_units} 份`
        : "没有可用的市值建议";
      block.append(hint);
      list.append(block);
    }
    return list;
  }

  function categorySelect(item, planID) {
    const select = node("select", "plan-category-select");
    const original = String(item.category ?? 0);
    select.dataset.category = "1";
    select.dataset.plan = planID;
    select.dataset.code = item.code;
    select.dataset.name = item.name || "";
    select.dataset.original = original;
    select.setAttribute("aria-label", `${item.name}类别`);
    for (const option of planCategoryOptions()) {
      select.append(new Option(option.label, String(option.value)));
    }
    select.value = String(stagedValue(planID, "category", item.code, "", "", original));
    bindControl(select, changeKey(planID, "category", item.code), select, null);
    return select;
  }

  function indexSelect(item, options, planID) {
    const select = node("select", "plan-category-select plan-index-select");
    const original = String(item.index_name ?? "").trim();
    const staged = String(stagedValue(planID, "index", item.code, "", "", original));
    select.dataset.index = "1";
    select.dataset.plan = planID;
    select.dataset.code = item.code;
    select.dataset.name = item.name || "";
    select.dataset.original = original;
    select.setAttribute("aria-label", `${item.name}跟踪指数`);
    const choices = [...options];
    for (const value of [original, staged]) {
      if (!choices.some(option => option.value === value)) {
        choices.push({ value, label: value || "无指数" });
      }
    }
    for (const option of choices) {
      select.append(new Option(option.label, option.value));
    }
    select.value = staged;
    bindControl(select, changeKey(planID, "index", item.code), select, null);
    return select;
  }

  function nameCell(item, planID, indexOptions = null) {
    const cell = node("td", "l plan-name-cell");
    const title = node("div", "plan-name-line");
    title.append(node("strong", "plan-name", item.name));
    title.append(node("span", "plan-code", item.code));
    if (!item.in_snapshot) title.append(node("span", "efund-tag warn-tag plan-flag", "快照中无"));
    cell.append(title);
    const meta = node("div", "plan-meta-line");
    meta.append(categorySelect(item, planID));
    if (indexOptions) meta.append(indexSelect(item, indexOptions, planID));
    meta.append(actionButton("关联外部", "link", item.code));
    cell.append(meta);
    return cell;
  }

  function holdingCell(item) {
    const cell = node("td", "num plan-holding plan-holding-cell");
    cell.dataset.label = "当前持仓";
    const quantity = item.in_snapshot && item.quantity ? String(item.quantity) : "";
    const value = node("span", quantity ? "plan-holding-qty" : "plan-holding-qty muted", quantity || "—");
    value.title = "最新已确认快照里的持仓数量";
    cell.append(value);
    if (item.in_snapshot) {
      const amount = node("small", "hint", money(item.market_value_cents));
      amount.title = "最新已确认快照里的持仓市值";
      cell.append(amount);
    }
    return cell;
  }

  function myCell(item, planID) {
    const cell = node("td", "num plan-input-cell plan-my-cell");
    cell.dataset.label = "且慢份数";
    const original = planMyUnitsInput(item);
    const notes = [];
    if (planMyUnitsRecorded(item)) {
      if (item.my_units_note) notes.push(item.my_units_note);
      const at = formatDateTime(item.my_units_updated_at);
      if (at) notes.push(`最近修改 ${at}`);
    }
    const form = inlineForm("units",
      stagedValue(planID, "units", item.code, "", "", original), original, item.code, item.name,
      `${item.name}且慢份数`, planID, notes.join(" · "));
    bindControl(form, changeKey(planID, "units", item.code), form.querySelector("input"),
      form.querySelector(".plan-inline-error"));
    cell.append(form);
    return cell;
  }

  function externalCell(item, rowID) {
    const cell = node("td", "num plan-external-cell");
    cell.dataset.label = "外部";
    if (!item.external?.length) {
      cell.append(node("span", "muted", "—"));
      return cell;
    }
    const toggle = node("button", "plan-external-toggle");
    toggle.type = "button";
    toggle.dataset.externalToggle = rowID;
    const open = openExternal.has(rowID);
    toggle.setAttribute("aria-expanded", open ? "true" : "false");
    toggle.setAttribute("aria-controls", `${rowID}-details`);
    toggle.title = open ? "收起外部关联明细" : "展开外部关联明细";
    toggle.classList.toggle("on", open);
    toggle.append(node("span", "plan-external-caret", "▶"));
    toggle.append(node("span", "plan-external-sum",
      `${formatUnits(item.external_units)} 份 · ${item.external.length} 个`));
    cell.append(toggle);
    return cell;
  }

  function externalRow(item, planID, rowID) {
    const row = node("tr", "plan-external-row");
    row.id = `${rowID}-details`;
    row.hidden = !openExternal.has(rowID);
    const cell = node("td");
    cell.colSpan = 7;
    cell.append(externalList(item, planID));
    row.append(cell);
    return row;
  }

  function gapCell(item, hasBase) {
    const cell = node("td", "num plan-gap-cell");
    cell.dataset.label = "差额";
    const gap = gapState(item.gap_units);
    cell.append(node("span", `plan-gap plan-gap-${gap.kind}`, gap.label));
    if (hasBase) {
      const done = completion(item.total_units, item.target_units);
      if (done) {
        const percent = done.percent.toLocaleString("zh-CN", { maximumFractionDigits: 2 });
        cell.append(node("small", "hint", `完成度 ${percent}%`));
      }
    }
    return cell;
  }

  function renderHead() {
    const row = node("tr");
    row.append(node("th", "l plan-col-name", "品种"));
    row.append(node("th", "plan-col-holding", "当前持仓"));
    row.append(node("th", "plan-col-target", "目标份数"));
    row.append(node("th", "plan-col-my", "且慢份数"));
    row.append(node("th", "plan-col-external", "外部"));
    row.append(node("th", "plan-col-total", "合计"));
    row.append(node("th", "plan-col-gap", "差额"));
    nodes.itemHead.replaceChildren(row);
  }

  function itemRows(plan, item, hasBase, rowID, indexOptions = null) {
    const row = node("tr", "plan-item-row");
    row.append(nameCell(item, plan.account_id, indexOptions));
    row.append(holdingCell(item));
    const targetCell = node("td", "num plan-input-cell plan-target-cell");
    targetCell.dataset.label = "目标份数";
    const targetOriginal = item.target_units ?? "";
    const targetForm = inlineForm("target",
      stagedValue(plan.account_id, "target", item.code, "", "", targetOriginal), targetOriginal,
      item.code, item.name, `${item.name}目标份数`, plan.account_id);
    bindControl(targetForm, changeKey(plan.account_id, "target", item.code),
      targetForm.querySelector("input"), targetForm.querySelector(".plan-inline-error"));
    targetCell.append(targetForm);
    row.append(targetCell);
    row.append(myCell(item, plan.account_id));
    row.append(externalCell(item, rowID));
    const totalCell = numCell(formatUnits(item.total_units), "strong plan-total-cell");
    totalCell.dataset.label = "合计";
    row.append(totalCell);
    row.append(gapCell(item, hasBase));
    const rows = [row];
    if (item.external?.length) rows.push(externalRow(item, plan.account_id, rowID));
    return rows;
  }

  function renderIndexHeader(group) {
    const header = node("tr", "plan-category-row plan-index-row");
    const cell = node("td");
    cell.colSpan = 7;
    cell.append(node("span", "plan-category-name", group.label || planIndexLabel(group.index_name)));
    cell.append(node("span", "plan-category-sum",
      `合计 ${formatUnits(group.total_units)} 份 · 目标 ${formatUnits(group.target_units)} 份`));
    const gap = gapState(group.gap_units);
    cell.append(node("span", `plan-category-sum plan-gap plan-gap-${gap.kind}`, `差额 ${gap.label}`));
    cell.append(node("span", "plan-category-sum", `持仓 ${money(group.market_value_cents)}`));
    if (Number.isFinite(group.percent)) {
      const percent = group.percent.toLocaleString("zh-CN", { maximumFractionDigits: 2 });
      cell.append(node("span", "plan-category-sum", `完成度 ${percent}%`));
    }
    header.append(cell);
    return header;
  }

  function renderItems(plan) {
    const hasBase = plan.base_units != null;
    const rowID = code => `plan-ext-${plan.account_id}-${code}`.replace(/[^\w-]/g, "_");
    renderHead();
    nodes.rows.replaceChildren();
    if (viewMode === "index") {
      const groups = groupPlanItemsByIndex(plan.items, plan.index_groups);
      nodes.itemsEmpty.hidden = groups.length > 0;
      const options = planIndexOptions(plans, plan);
      for (const group of groups) {
        nodes.rows.append(renderIndexHeader(group));
        for (const item of group.items) {
          nodes.rows.append(...itemRows(plan, item, hasBase, rowID(item.code), options));
        }
      }
      return;
    }
    const groups = groupPlanItems(plan.items);
    nodes.itemsEmpty.hidden = groups.length > 0;
    for (const group of groups) {
      const header = node("tr", "plan-category-row");
      const cell = node("td");
      cell.colSpan = 7;
      const label = group.category ? `${group.category} ${group.name}` : group.name;
      cell.append(node("span", "plan-category-name", label));
      cell.append(node("span", "plan-category-sum",
        `合计 ${group.total_units} 份 · 目标 ${group.target_units} 份`));
      header.append(cell);
      nodes.rows.append(header);
      for (const item of group.items) {
        nodes.rows.append(...itemRows(plan, item, hasBase, rowID(item.code)));
      }
    }
  }

  function renderViewToggle() {
    for (const button of nodes.viewToggle.querySelectorAll("[data-view-mode]")) {
      const on = button.dataset.viewMode === viewMode;
      button.classList.toggle("on", on);
      button.setAttribute("aria-pressed", on ? "true" : "false");
    }
    if (nodes.itemsSub) {
      nodes.itemsSub.textContent = viewMode === "index"
        ? "按跟踪指数分组，组内目标份数从大到小"
        : "按类别分组，组内目标份数从大到小";
    }
  }

  function render() {
    renderSetup();
    renderViewToggle();
    nodes.tabs.replaceChildren();
    const hasPlans = plans.length > 0;
    nodes.tabs.hidden = !hasPlans;
    nodes.summary.hidden = !hasPlans;
    nodes.itemsPanel.hidden = !hasPlans;
    nodes.accountEdit.hidden = !hasPlans;
    if (!hasPlans) {
      nodes.itemHead.replaceChildren();
      nodes.rows.replaceChildren();
      nodes.saveBar.hidden = true;
      return;
    }
    for (const plan of plans) {
      const tab = node("button", "", plan.name);
      tab.type = "button";
      tab.dataset.plan = plan.account_id;
      tab.classList.toggle("on", plan.account_id === selected);
      tab.setAttribute("aria-pressed", plan.account_id === selected ? "true" : "false");
      tab.addEventListener("click", () => {
        selected = plan.account_id;
        render();
      });
      nodes.tabs.append(tab);
    }
    const plan = currentPlan();
    if (!plan) return;
    nodes.title.textContent = plan.name;
    const base = plan.base_units == null ? "不设基准份数" : `基准 ${formatUnits(plan.base_units)} 份`;
    nodes.meta.textContent = `${base} · 每份 ${money(plan.unit_cents)}`;
    renderStats(plan);
    renderItems(plan);
    renderSaveBar();
  }

  function openAccountSettings() {
    const plan = currentPlan();
    if (!plan) return;
    clearError(nodes.accountError);
    accountForm.reset();
    unmarkArmed = false;
    nodes.accountUnmark.textContent = "取消计划标记";
    nodes.accountUnmark.classList.remove("danger");
    const base = plan.base_units == null ? "不设基准份数" : `基准 ${formatUnits(plan.base_units)} 份`;
    nodes.accountMeta.textContent = `${plan.name} · ${base} · ${plan.items.length} 个品种`;
    accountForm.elements.base_units.value = plan.base_units ?? "";
    accountForm.elements.unit_yuan.value = (plan.unit_cents / 100).toFixed(2);
    showDialog(nodes.accountDialog);
    accountForm.elements.base_units.focus();
  }

  function candidateLinkedText(candidate) {
    if (!candidate.links?.length) return "";
    return `已关联 ${formatUnits(candidate.linked_units)} 份：${candidate.links.map(linkedPlanLabel).join("，")}`;
  }

  function candidateLinkUnits(candidate, plan, item) {
    const current = planLinkFor(candidate.links, plan.account_id, item.code);
    if (current) return current.units;
    const suggested = suggestedUnits(candidate.market_value_cents, plan.unit_cents, candidate.cost_cents);
    return remainingUnits(suggested, candidate.linked_units);
  }

  function updateLinkState(plan, item) {
    const candidate = linkPool.find(entry => entry.account_id === linkSelect.value);
    const current = candidate ? planLinkFor(candidate.links, plan.account_id, item.code) : null;
    linkUnits.value = candidate ? candidateLinkUnits(candidate, plan, item) : "";
    let hint = `份数按投入本金填写；成本或市值 ÷ 每份金额（${money(plan.unit_cents)}）只作建议。` +
      "同一外部持仓可以拆份关联到多个计划品种。";
    if (candidate?.links?.length) hint += ` ${candidateLinkedText(candidate)}。`;
    if (current) hint += " 本品种已有关联，重复关联会被拒绝；修改份数请用下方外部明细。";
    nodes.linkHint.textContent = hint;
    const submit = linkForm.querySelector('[type="submit"]');
    submit.disabled = Boolean(current);
  }

  function openLink(plan, item) {
    clearError(nodes.linkError);
    linkForm.reset();
    linkForm.dataset.code = item.code;
    nodes.linkTitle.textContent = `关联外部持仓 · ${item.name}`;
    linkPool = sameCodeCandidates(candidates, item.code);
    linkSelect.replaceChildren();
    if (!linkPool.length) {
      const option = node("option", "", `外部账户暂无代码 ${item.code} 的持仓`);
      option.value = "";
      linkSelect.append(option);
      linkUnits.value = "";
      nodes.linkHint.textContent = `外部账户暂无代码 ${item.code} 的持仓。`;
      linkForm.querySelector('[type="submit"]').disabled = false;
    } else {
      for (const candidate of linkPool) {
        const option = node("option", "",
          `${candidate.account_name} · ${candidate.name} · ${money(candidate.market_value_cents)}`);
        option.value = candidate.account_id;
        const linked = candidateLinkedText(candidate);
        if (linked) option.textContent += `（${linked}）`;
        linkSelect.append(option);
      }
      const first = linkPool.find(candidate => planLinkFor(candidate.links, plan.account_id, item.code)) ||
        linkPool.find(candidate => !candidate.links?.length) || linkPool[0];
      linkSelect.value = first.account_id;
      updateLinkState(plan, item);
    }
    showDialog(nodes.linkDialog);
  }

  setupForm.addEventListener("submit", event => {
    event.preventDefault();
    void run(async () => {
      const accountID = nodes.setupAccount.value;
      if (!accountID) throw new Error("请选择一个长赢账户");
      const input = planAccountInput(setupForm.elements.base_units.value, setupForm.elements.unit_yuan.value);
      await call("PlanService.SetAccount", accountID, true, input.base_units, input.unit_cents);
      selected = accountID;
      setupOpen = false;
      await reload();
      showStatus("已标记为长赢计划账户");
    }, nodes.setupError);
  });

  nodes.accountAdd.addEventListener("click", () => {
    setupOpen = !setupOpen;
    clearError(nodes.setupError);
    renderSetup();
    if (setupOpen) {
      nodes.setup.scrollIntoView({ behavior: "smooth", block: "nearest" });
      nodes.setupAccount.focus();
    }
  });

  nodes.accountEdit.addEventListener("click", openAccountSettings);

  accountForm.addEventListener("submit", event => {
    event.preventDefault();
    void run(async () => {
      const plan = currentPlan();
      if (!plan) throw new Error("请先选择长赢账户");
      const input = planAccountInput(accountForm.elements.base_units.value, accountForm.elements.unit_yuan.value);
      await call("PlanService.SetAccount", plan.account_id, true, input.base_units, input.unit_cents);
      hideDialog(nodes.accountDialog);
      await reload();
      showStatus("长赢账户设置已保存");
    }, nodes.accountError);
  });

  nodes.accountUnmark.addEventListener("click", () => {
    const plan = currentPlan();
    if (!plan) return;
    if (!unmarkArmed) {
      unmarkArmed = true;
      nodes.accountUnmark.textContent = "确认取消计划标记";
      nodes.accountUnmark.classList.add("danger");
      return;
    }
    void run(async () => {
      await call("PlanService.SetAccount", plan.account_id, false, "", 0);
      for (const [key, change] of dirty) {
        if (change.plan_id !== plan.account_id) continue;
        dirty.delete(key);
        fieldErrors.delete(key);
      }
      selected = "";
      hideDialog(nodes.accountDialog);
      await reload();
      showStatus("已取消计划标记，目标、手填份数和外部关联已清除");
    }, nodes.accountError);
  });

  nodes.rows.addEventListener("click", event => {
    const toggle = event.target.closest("[data-external-toggle]");
    if (toggle) {
      const row = nodes.rows.querySelector(`#${CSS.escape(toggle.dataset.externalToggle)}-details`);
      if (!row) return;
      const open = row.hidden;
      row.hidden = !open;
      if (open) openExternal.add(toggle.dataset.externalToggle);
      else openExternal.delete(toggle.dataset.externalToggle);
      toggle.setAttribute("aria-expanded", open ? "true" : "false");
      toggle.title = open ? "收起外部关联明细" : "展开外部关联明细";
      toggle.classList.toggle("on", open);
      return;
    }
    const unlink = event.target.closest("[data-unlink]");
    if (unlink) {
      void run(async () => {
        await call("PlanService.Unlink", unlink.dataset.plan, unlink.dataset.planCode,
          unlink.dataset.account, unlink.dataset.code);
        const linkKey = changeKey(unlink.dataset.plan, "link", unlink.dataset.code,
          unlink.dataset.planCode, unlink.dataset.account);
        dirty.delete(linkKey);
        fieldErrors.delete(linkKey);
        await reload();
        showStatus("已解除外部持仓关联");
      });
      return;
    }
    const button = event.target.closest("[data-action]");
    if (!button) return;
    const plan = currentPlan();
    const item = plan?.items.find(candidate => candidate.code === button.dataset.code);
    if (item) openLink(plan, item);
  });

  nodes.viewToggle.addEventListener("click", event => {
    const button = event.target.closest("[data-view-mode]");
    if (!button) return;
    viewMode = button.dataset.viewMode === "index" ? "index" : "category";
    render();
  });

  nodes.rows.addEventListener("change", event => {
    const select = event.target.closest("[data-category], [data-index]");
    if (!select) return;
    recordSelectChange(select);
  });

  nodes.rows.addEventListener("input", event => {
    const form = event.target.closest("form");
    if (form) recordChange(form);
  });

  nodes.rows.addEventListener("submit", event => {
    const form = event.target.closest("form");
    if (!form) return;
    event.preventDefault();
    void saveChanges();
  });

  nodes.saveButton.addEventListener("click", () => {
    void saveChanges();
  });

  linkSelect.addEventListener("change", () => {
    const plan = currentPlan();
    const item = plan?.items.find(entry => entry.code === linkForm.dataset.code);
    if (plan && item) updateLinkState(plan, item);
  });

  linkForm.addEventListener("submit", event => {
    event.preventDefault();
    void run(async () => {
      const plan = currentPlan();
      const accountID = linkSelect.value;
      if (!plan) throw new Error("请先选择长赢账户");
      if (!accountID) throw new Error("请选择一个外部持仓");
      const raw = linkUnits.value.trim();
      const units = raw ? unitsInput(raw) : "";
      await call("PlanService.Link", plan.account_id, linkForm.dataset.code, accountID,
        linkForm.dataset.code, units);
      hideDialog(nodes.linkDialog);
      await reload();
      showStatus("外部持仓已关联");
    }, nodes.linkError);
  });

  for (const button of nodes.accountDialog.querySelectorAll(".plan-account-cancel")) {
    button.addEventListener("click", () => hideDialog(nodes.accountDialog));
  }
  for (const button of nodes.linkDialog.querySelectorAll(".plan-link-cancel")) {
    button.addEventListener("click", () => hideDialog(nodes.linkDialog));
  }
  for (const dialog of [nodes.accountDialog, nodes.linkDialog]) {
    dialog.addEventListener("click", event => {
      if (event.target === dialog) hideDialog(dialog);
    });
  }

  return () => reload();
}

export function planNodeIDs() {
  const byID = id => document.getElementById(id);
  return {
    setup: byID("plan-setup"),
    setupForm: byID("plan-setup-form"),
    setupAccount: byID("plan-setup-form").elements.account,
    setupHint: byID("plan-setup-hint"),
    setupError: byID("plan-setup-error"),
    tabs: byID("plan-tabs"),
    summary: byID("plan-summary"),
    title: byID("plan-title"),
    meta: byID("plan-meta"),
    stats: byID("plan-stats"),
    accountAdd: byID("plan-account-add"),
    accountEdit: byID("plan-account-edit"),
    itemsPanel: byID("plan-items-panel"),
    viewToggle: byID("plan-view-toggle"),
    itemsSub: byID("plan-items-sub"),
    itemHead: byID("plan-item-head"),
    rows: byID("plan-item-rows"),
    itemsEmpty: byID("plan-items-empty"),
    saveBar: byID("plan-savebar"),
    saveText: byID("plan-savebar-text"),
    saveButton: byID("plan-save"),
    accountDialog: byID("plan-account-dialog"),
    accountForm: byID("plan-account-form"),
    accountMeta: byID("plan-account-meta"),
    accountError: byID("plan-account-error"),
    accountUnmark: byID("plan-account-unmark"),
    linkDialog: byID("plan-link-dialog"),
    linkForm: byID("plan-link-form"),
    linkTitle: byID("plan-link-dialog-title"),
    linkHint: byID("plan-link-hint"),
    linkError: byID("plan-link-error"),
  };
}
