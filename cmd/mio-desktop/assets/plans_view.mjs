import {
  completion, externalColumns, formatUnits, gapState, planAccountInput,
  planSetupState, sameCodeCandidates, sortPlanItems, suggestedUnits, unitsInput,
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
  const button = node("button", "btn text small", label);
  button.type = "button";
  button.dataset.action = action;
  button.dataset.code = code;
  return button;
}

function inlineForm(kind, value, code, name, ariaLabel) {
  const form = node("form", "plan-inline");
  form.dataset.kind = kind;
  form.dataset.code = code;
  form.dataset.name = name || "";
  const input = node("input", "in");
  input.inputMode = "decimal";
  input.value = value ?? "";
  input.setAttribute("aria-label", ariaLabel);
  const save = node("button", "btn small", "保存");
  save.type = "submit";
  form.append(input, save);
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

  const setupForm = nodes.setupForm;
  const accountForm = nodes.accountForm;
  const linkForm = nodes.linkForm;
  const linkSelect = linkForm.elements.holding;
  const linkUnits = linkForm.elements.units;

  function currentPlan() {
    return plans.find(plan => plan.account_id === selected) ?? null;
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
    const hasManual = (plan.items || []).some(item => item.my_units != null);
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

  function externalDetails(item) {
    const details = node("details", "efund-details plan-external");
    details.append(node("summary", "", `外部 ${item.external.length} 个`));
    const list = node("div", "plan-external-list");
    for (const holding of item.external) {
      const block = node("div", "plan-external-item");
      const info = node("div", "plan-external-info");
      info.append(node("span", "", holding.account_name || holding.account_id));
      info.append(node("span", "num", money(holding.market_value_cents)));
      info.append(node("small", "hint", holding.as_of ? `快照 ${holding.as_of}` : "无已确认快照"));
      if (holding.missing) info.append(node("span", "efund-tag warn-tag", "快照中已无"));
      block.append(info);

      const form = node("form", "plan-link-units");
      form.dataset.account = holding.account_id;
      form.dataset.code = item.code;
      const input = node("input", "in");
      input.inputMode = "decimal";
      input.value = holding.units;
      input.setAttribute("aria-label", `${holding.account_name || holding.account_id} 外部份数`);
      const save = node("button", "btn small", "保存");
      save.type = "submit";
      const unlink = node("button", "btn text small", "解除");
      unlink.type = "button";
      unlink.dataset.unlink = "1";
      unlink.dataset.account = holding.account_id;
      unlink.dataset.code = item.code;
      form.append(input, save, unlink);
      block.append(form);

      const hint = node("small", "hint");
      hint.textContent = holding.suggested_units
        ? `按${holding.suggested_basis === "cost" ? "成本" : "市值"}建议 ${holding.suggested_units} 份`
        : "没有可用的市值建议";
      block.append(hint);
      list.append(block);
    }
    details.append(list);
    return details;
  }

  function nameCell(item) {
    const cell = node("td", "l account-name");
    cell.append(node("strong", "", item.name), node("small", "hint", item.code));
    if (!item.in_snapshot) cell.append(node("span", "efund-tag warn-tag", "当前快照中无"));
    if (item.external?.length) cell.append(externalDetails(item));
    return cell;
  }

  function myCell(item) {
    const cell = node("td", "num");
    cell.append(inlineForm("units", item.my_units ?? "", item.code, item.name,
      `${item.name}且慢份数`));
    if (item.my_units_note) cell.append(node("small", "hint", item.my_units_note));
    const at = formatDateTime(item.my_units_updated_at);
    if (at) cell.append(node("small", "hint", `最近修改 ${at}`));
    return cell;
  }

  function externalCell(item, column) {
    const cell = node("td", "num");
    const holding = (item.external || []).find(entry => entry.account_id === column.account_id);
    if (!holding) {
      cell.append(node("span", "muted", "—"));
      return cell;
    }
    cell.append(node("strong", holding.missing ? "muted" : "", formatUnits(holding.units)));
    if (holding.missing) cell.append(node("small", "hint plan-gap plan-gap-missing", "快照中已无"));
    return cell;
  }

  function completionCell(item) {
    const cell = node("td", "num");
    const done = completion(item.total_units, item.target_units);
    if (!done) {
      cell.append(node("span", "muted", "—"));
      return cell;
    }
    const percent = done.percent.toLocaleString("zh-CN", { maximumFractionDigits: 2 });
    cell.append(node("span", "", `${percent}%`));
    const meter = node("progress", "purpose-progress");
    meter.max = 100;
    meter.value = done.value;
    meter.setAttribute("aria-label", `${item.name}完成度`);
    meter.setAttribute("aria-valuetext", `${percent}%`);
    cell.append(meter);
    return cell;
  }

  function quantityCell(item) {
    const cell = node("td", "num");
    const value = item.in_snapshot && item.quantity ? String(item.quantity) : "";
    cell.textContent = value || "—";
    if (!value) cell.classList.add("muted");
    cell.title = "最新已确认快照里的持仓数量";
    return cell;
  }

  function marketValueCell(item) {
    const cell = node("td", "num");
    cell.textContent = item.in_snapshot ? money(item.market_value_cents) : "—";
    if (!item.in_snapshot) cell.classList.add("muted");
    cell.title = "最新已确认快照里的持仓市值";
    return cell;
  }

  function renderHead(columns, hasBase) {
    const row = node("tr");
    row.append(node("th", "l", "品种"));
    row.append(node("th", "", "持仓份额"));
    row.append(node("th", "", "持仓金额"));
    row.append(node("th", "", "目标份数"));
    row.append(node("th", "", "且慢份数"));
    for (const column of columns) row.append(node("th", "", column.account_name));
    row.append(node("th", "", "合计"));
    row.append(node("th", "", "差额"));
    if (hasBase) row.append(node("th", "", "完成度"));
    row.append(node("th", "", ""));
    nodes.itemHead.replaceChildren(row);
  }

  function renderItems(plan) {
    const columns = externalColumns(plan);
    const hasBase = plan.base_units != null;
    renderHead(columns, hasBase);
    nodes.rows.replaceChildren();
    nodes.itemsEmpty.hidden = (plan.items || []).length > 0;
    for (const item of sortPlanItems(plan.items)) {
      const row = node("tr");
      row.append(nameCell(item));
      row.append(quantityCell(item));
      row.append(marketValueCell(item));
      const targetCell = node("td", "num");
      targetCell.append(inlineForm("target", item.target_units, item.code, item.name,
        `${item.name}目标份数`));
      row.append(targetCell);
      row.append(myCell(item));
      for (const column of columns) row.append(externalCell(item, column));
      row.append(numCell(formatUnits(item.total_units), "strong"));
      const gap = gapState(item.gap_units);
      const gapCell = node("td", "num");
      gapCell.append(node("span", `plan-gap plan-gap-${gap.kind}`, gap.label));
      row.append(gapCell);
      if (hasBase) row.append(completionCell(item));
      const actions = node("td", "plan-actions");
      actions.append(actionButton("关联外部", "link", item.code));
      row.append(actions);
      nodes.rows.append(row);
    }
  }

  function render() {
    renderSetup();
    nodes.tabs.replaceChildren();
    const hasPlans = plans.length > 0;
    nodes.tabs.hidden = !hasPlans;
    nodes.summary.hidden = !hasPlans;
    nodes.itemsPanel.hidden = !hasPlans;
    nodes.accountEdit.hidden = !hasPlans;
    if (!hasPlans) {
      nodes.itemHead.replaceChildren();
      nodes.rows.replaceChildren();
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
    } else {
      for (const candidate of linkPool) {
        const option = node("option", "",
          `${candidate.account_name} · ${candidate.name} · ${money(candidate.market_value_cents)}`);
        option.value = candidate.account_id;
        const linkedHere = candidate.linked_plan_account_id === plan.account_id && candidate.linked_code === item.code;
        if (linkedHere) option.textContent += "（已关联本品种）";
        else if (candidate.linked_plan_account_id) option.textContent += "（已关联其他品种）";
        option.disabled = Boolean(candidate.linked_plan_account_id) && !linkedHere;
        linkSelect.append(option);
      }
      const first = linkPool.find(candidate => !candidate.linked_plan_account_id ||
        (candidate.linked_plan_account_id === plan.account_id && candidate.linked_code === item.code));
      linkSelect.value = first ? first.account_id : "";
      linkUnits.value = first
        ? suggestedUnits(first.market_value_cents, plan.unit_cents, first.cost_cents)
        : "";
    }
    nodes.linkHint.textContent =
      `份数按投入本金填写；成本或市值 ÷ 每份金额（${money(plan.unit_cents)}）只作建议。每个外部持仓只能关联一个品种。`;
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
      selected = "";
      hideDialog(nodes.accountDialog);
      await reload();
      showStatus("已取消计划标记，目标、手填份数和外部关联已清除");
    }, nodes.accountError);
  });

  nodes.rows.addEventListener("click", event => {
    const unlink = event.target.closest("[data-unlink]");
    if (unlink) {
      void run(async () => {
        await call("PlanService.Unlink", unlink.dataset.account, unlink.dataset.code);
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

  nodes.rows.addEventListener("submit", event => {
    const form = event.target.closest("form");
    if (!form) return;
    if (form.classList.contains("plan-link-units")) {
      event.preventDefault();
      void run(async () => {
        await call("PlanService.SetLinkUnits", form.dataset.account, form.dataset.code,
          unitsInput(form.querySelector("input").value));
        await reload();
        showStatus("外部份数已保存");
      });
      return;
    }
    if (!form.classList.contains("plan-inline")) return;
    event.preventDefault();
    void run(async () => {
      const plan = currentPlan();
      if (!plan) return;
      const input = form.querySelector("input");
      if (form.dataset.kind === "target") {
        await call("PlanService.SetTarget", plan.account_id, form.dataset.code, form.dataset.name,
          unitsInput(input.value));
        showStatus("目标份数已保存");
      } else {
        await call("PlanService.SetUnits", plan.account_id, form.dataset.code,
          unitsInput(input.value || "0"), "");
        showStatus("且慢份数已保存");
      }
      await reload();
    });
  });

  linkSelect.addEventListener("change", () => {
    const plan = currentPlan();
    const candidate = linkPool.find(entry => entry.account_id === linkSelect.value);
    linkUnits.value = plan && candidate
      ? suggestedUnits(candidate.market_value_cents, plan.unit_cents, candidate.cost_cents)
      : "";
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
    itemHead: byID("plan-item-head"),
    rows: byID("plan-item-rows"),
    itemsEmpty: byID("plan-items-empty"),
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
