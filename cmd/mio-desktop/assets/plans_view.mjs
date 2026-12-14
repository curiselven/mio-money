import {
  completion, formatUnits, gapState, itemInput, planInput,
  sameCodeCandidates, sortPlanItems, suggestedUnits, unitsInput,
} from "./plans.mjs";

const node = (tag, className = "", textContent = undefined) => {
  const element = document.createElement(tag);
  if (className) element.className = className;
  if (textContent !== undefined) element.textContent = textContent;
  return element;
};

const pad = value => String(value).padStart(2, "0");

function formatRecordedAt(value) {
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

function actionButton(label, action, itemID) {
  const button = node("button", "btn text small", label);
  button.type = "button";
  button.dataset.action = action;
  button.dataset.item = itemID;
  return button;
}

export function bindPlans(nodes, call, showStatus, errorText, money) {
  let plans = [];
  let candidates = [];
  let selected = "";
  let busy = false;
  let linkPool = [];

  const planForm = nodes.planForm;
  const itemForm = nodes.itemForm;
  const unitsForm = nodes.unitsForm;
  const linkForm = nodes.linkForm;
  const linkSelect = linkForm.elements.holding;
  const linkUnits = linkForm.elements.units;

  function currentPlan() {
    return plans.find(plan => plan.id === selected) ?? null;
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
    const [list, holdings] = await Promise.all([call("PlanService.Plans"), call("PlanService.Candidates")]);
    plans = list || [];
    candidates = holdings || [];
    if (!plans.some(plan => plan.id === selected)) selected = plans[0]?.id ?? "";
    render();
  }

  function renderStats(plan) {
    nodes.stats.replaceChildren();
    const hasManual = (plan.items || []).some(item => item.my_units != null);
    const hasExternal = (plan.items || []).some(item => item.external?.length);
    nodes.stats.append(stat("E 大目标", `${formatUnits(plan.target_units)} 份`));
    nodes.stats.append(stat("我手填", hasManual ? `${formatUnits(plan.my_units)} 份` : "未填写"));
    nodes.stats.append(stat("外部关联", hasExternal ? `${formatUnits(plan.external_units)} 份` : "—"));
    nodes.stats.append(stat("合计", `${formatUnits(plan.total_units)} 份`));
    const gap = gapState(plan.gap_units);
    nodes.stats.append(stat("差额", gap.label.replace(" 份", ""), `plan-gap plan-gap-${gap.kind}`));
    const percent = Number.isFinite(plan.percent)
      ? `${plan.percent.toLocaleString("zh-CN", { maximumFractionDigits: 2 })}%`
      : "—";
    nodes.stats.append(stat("完成度", percent));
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
      form.dataset.item = item.id;
      form.dataset.account = holding.account_id;
      const input = node("input", "in");
      input.inputMode = "decimal";
      input.value = holding.units;
      input.setAttribute("aria-label", `${holding.account_name || holding.account_id} 外部份数`);
      const save = node("button", "btn small", "保存");
      save.type = "submit";
      const unlink = node("button", "btn text small", "解除");
      unlink.type = "button";
      unlink.dataset.unlink = "1";
      unlink.dataset.item = item.id;
      unlink.dataset.account = holding.account_id;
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

  function myCell(item) {
    const cell = node("td", "num");
    if (item.my_units == null) {
      cell.append(node("span", "muted", "未填写"));
      return cell;
    }
    cell.append(node("strong", "", formatUnits(item.my_units)));
    if (item.my_units_note) cell.append(node("small", "hint", item.my_units_note));
    const at = formatRecordedAt(item.my_units_recorded_at);
    if (at) cell.append(node("small", "hint", at));
    return cell;
  }

  function externalCell(item) {
    const cell = node("td", "num");
    const list = item.external || [];
    if (!list.length) {
      cell.append(node("span", "muted", "—"));
      return cell;
    }
    const live = list.filter(holding => !holding.missing);
    cell.append(node("strong", live.length ? "" : "muted", formatUnits(item.external_units)));
    cell.append(node("small", "hint", `${list.length} 个关联`));
    if (live.length < list.length) {
      cell.append(node("small", "hint plan-gap plan-gap-missing", "有持仓已不在快照"));
    }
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

  function renderItems(plan) {
    nodes.rows.replaceChildren();
    nodes.itemsEmpty.hidden = (plan.items || []).length > 0;
    for (const item of sortPlanItems(plan.items)) {
      const row = node("tr");
      const name = node("td", "l account-name");
      name.append(node("strong", "", item.name), node("small", "hint", item.code));
      if (item.external?.length) name.append(externalDetails(item));
      row.append(name);

      row.append(numCell(formatUnits(item.target_units)));
      row.append(myCell(item));
      row.append(externalCell(item));
      row.append(numCell(formatUnits(item.total_units), "strong"));
      const gap = gapState(item.gap_units);
      const gapCell = node("td", "num");
      gapCell.append(node("span", `plan-gap plan-gap-${gap.kind}`, gap.label));
      row.append(gapCell);
      row.append(completionCell(item));

      const actions = node("td", "plan-actions");
      actions.append(actionButton("填份数", "units", item.id));
      actions.append(actionButton("关联", "link", item.id));
      actions.append(actionButton("编辑", "edit", item.id));
      row.append(actions);
      nodes.rows.append(row);
    }
  }

  function render() {
    nodes.tabs.replaceChildren();
    const hasPlans = plans.length > 0;
    nodes.tabs.hidden = !hasPlans;
    nodes.summary.hidden = !hasPlans;
    nodes.itemsPanel.hidden = !hasPlans;
    nodes.empty.hidden = hasPlans;
    nodes.itemNew.disabled = !hasPlans;
    if (!hasPlans) {
      nodes.rows.replaceChildren();
      return;
    }
    for (const plan of plans) {
      const tab = node("button", "", plan.name);
      tab.type = "button";
      tab.dataset.plan = plan.id;
      tab.classList.toggle("on", plan.id === selected);
      tab.setAttribute("aria-pressed", plan.id === selected ? "true" : "false");
      tab.addEventListener("click", () => {
        selected = plan.id;
        render();
      });
      nodes.tabs.append(tab);
    }
    const plan = currentPlan();
    if (!plan) return;
    nodes.title.textContent = plan.name;
    nodes.meta.textContent = `基准 ${formatUnits(plan.base_units)} 份 · 每份 ${money(plan.unit_cents)}`;
    renderStats(plan);
    renderItems(plan);
  }

  function openPlan(plan) {
    clearError(nodes.planError);
    planForm.reset();
    planForm.dataset.id = plan?.id ?? "";
    nodes.planTitle.textContent = plan ? "编辑计划" : "新建计划";
    planForm.elements.name.value = plan?.name ?? "";
    planForm.elements.base_units.value = plan ? formatUnits(plan.base_units) : "150";
    planForm.elements.unit_yuan.value = plan ? (plan.unit_cents / 100).toFixed(2) : "1000.00";
    nodes.planDelete.hidden = !plan;
    nodes.planDelete.dataset.armed = "";
    nodes.planDelete.classList.remove("danger");
    nodes.planDelete.textContent = "删除计划";
    showDialog(nodes.planDialog);
    planForm.elements.name.focus();
  }

  function openItem(plan, item) {
    clearError(nodes.itemError);
    itemForm.reset();
    itemForm.dataset.plan = plan.id;
    itemForm.dataset.id = item?.id ?? "";
    nodes.itemTitle.textContent = item ? "编辑品种" : "添加品种";
    const codeField = itemForm.elements.code;
    codeField.value = item?.code ?? "";
    codeField.disabled = Boolean(item);
    itemForm.elements.name.value = item?.name ?? "";
    itemForm.elements.target_units.value = item ? formatUnits(item.target_units) : "";
    nodes.itemDelete.hidden = !item;
    nodes.itemDelete.dataset.armed = "";
    nodes.itemDelete.classList.remove("danger");
    nodes.itemDelete.textContent = "删除品种";
    showDialog(nodes.itemDialog);
    (item ? itemForm.elements.name : codeField).focus();
  }

  function openUnits(item) {
    clearError(nodes.unitsError);
    unitsForm.reset();
    unitsForm.dataset.item = item.id;
    nodes.unitsTitle.textContent = `填写我的份数 · ${item.name}`;
    const parts = [
      `目标 ${formatUnits(item.target_units)} 份`,
      `当前 ${item.my_units == null ? "未填写" : `${formatUnits(item.my_units)} 份`}`,
    ];
    const at = formatRecordedAt(item.my_units_recorded_at);
    if (at) parts.push(`最近修改 ${at}`);
    nodes.unitsMeta.textContent = parts.join(" · ");
    unitsForm.elements.units.value = item.my_units ?? "";
    unitsForm.elements.note.value = item.my_units_note ?? "";
    showDialog(nodes.unitsDialog);
    unitsForm.elements.units.focus();
  }

  function openLink(plan, item) {
    clearError(nodes.linkError);
    linkForm.reset();
    linkForm.dataset.item = item.id;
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
        if (candidate.linked_item_id === item.id) option.textContent += "（已关联本品种）";
        else if (candidate.linked_item_id) option.textContent += "（已关联其他品种）";
        option.disabled = Boolean(candidate.linked_item_id);
        linkSelect.append(option);
      }
      const first = linkPool.find(candidate => !candidate.linked_item_id);
      linkSelect.value = first ? first.account_id : "";
      linkUnits.value = first ? suggestedUnits(first.market_value_cents, plan.unit_cents) : "";
    }
    nodes.linkHint.textContent =
      `份数按投入本金填写；市值 ÷ 每份金额（${money(plan.unit_cents)}）只作建议。只关联且慢以外的账户，避免与「我的份数」重复。`;
    showDialog(nodes.linkDialog);
  }

  nodes.newPlan.addEventListener("click", () => openPlan(null));

  nodes.itemNew.addEventListener("click", () => {
    const plan = currentPlan();
    if (plan) openItem(plan, null);
  });

  nodes.rows.addEventListener("click", event => {
    const unlink = event.target.closest("[data-unlink]");
    if (unlink) {
      void run(async () => {
        await call("PlanService.Unlink", unlink.dataset.item, unlink.dataset.account);
        await reload();
        showStatus("已解除外部持仓关联");
      });
      return;
    }
    const button = event.target.closest("[data-action]");
    if (!button) return;
    const plan = currentPlan();
    const item = plan?.items.find(candidate => candidate.id === button.dataset.item);
    if (!item) return;
    if (button.dataset.action === "units") openUnits(item);
    else if (button.dataset.action === "link") openLink(plan, item);
    else if (button.dataset.action === "edit") openItem(plan, item);
  });

  nodes.rows.addEventListener("submit", event => {
    const form = event.target.closest(".plan-link-units");
    if (!form) return;
    event.preventDefault();
    void run(async () => {
      const units = unitsInput(form.querySelector("input").value);
      await call("PlanService.SetLinkUnits", form.dataset.item, form.dataset.account, units);
      await reload();
      showStatus("外部份数已保存");
    });
  });

  planForm.addEventListener("submit", event => {
    event.preventDefault();
    void run(async () => {
      const input = planInput(
        planForm.elements.name.value,
        planForm.elements.base_units.value,
        planForm.elements.unit_yuan.value,
      );
      const id = planForm.dataset.id;
      const progress = id
        ? await call("PlanService.Update", id, input.name, input.base_units, input.unit_cents)
        : await call("PlanService.Create", input.name, input.base_units, input.unit_cents);
      selected = progress.id;
      hideDialog(nodes.planDialog);
      await reload();
      showStatus(id ? "计划已保存" : "计划已新建");
    }, nodes.planError);
  });

  nodes.planDelete.addEventListener("click", () => {
    const id = planForm.dataset.id;
    if (!id) return;
    if (nodes.planDelete.dataset.armed !== "1") {
      nodes.planDelete.dataset.armed = "1";
      nodes.planDelete.textContent = "确认删除计划";
      nodes.planDelete.classList.add("danger");
      return;
    }
    void run(async () => {
      await call("PlanService.Delete", id);
      selected = "";
      hideDialog(nodes.planDialog);
      await reload();
      showStatus("计划已删除");
    }, nodes.planError);
  });

  itemForm.addEventListener("submit", event => {
    event.preventDefault();
    void run(async () => {
      const input = itemInput(
        itemForm.elements.code.value,
        itemForm.elements.name.value,
        itemForm.elements.target_units.value,
      );
      const itemID = itemForm.dataset.id;
      await call("PlanService.SaveItem", itemForm.dataset.plan, itemID, input.code, input.name, input.target_units);
      hideDialog(nodes.itemDialog);
      await reload();
      showStatus(itemID ? "品种已保存" : "品种已添加");
    }, nodes.itemError);
  });

  nodes.itemDelete.addEventListener("click", () => {
    const id = itemForm.dataset.id;
    if (!id) return;
    if (nodes.itemDelete.dataset.armed !== "1") {
      nodes.itemDelete.dataset.armed = "1";
      nodes.itemDelete.textContent = "确认删除品种";
      nodes.itemDelete.classList.add("danger");
      return;
    }
    void run(async () => {
      await call("PlanService.DeleteItem", id);
      hideDialog(nodes.itemDialog);
      await reload();
      showStatus("品种已删除，相关手填历史和外部关联一并移除");
    }, nodes.itemError);
  });

  unitsForm.addEventListener("submit", event => {
    event.preventDefault();
    void run(async () => {
      const units = unitsInput(unitsForm.elements.units.value);
      const note = unitsForm.elements.note.value.trim();
      await call("PlanService.SetUnits", unitsForm.dataset.item, units, note);
      hideDialog(nodes.unitsDialog);
      await reload();
      showStatus("我的份数已保存，并保留修改记录");
    }, nodes.unitsError);
  });

  linkSelect.addEventListener("change", () => {
    const plan = currentPlan();
    const candidate = linkPool.find(entry => entry.account_id === linkSelect.value);
    linkUnits.value = plan && candidate ? suggestedUnits(candidate.market_value_cents, plan.unit_cents) : "";
  });

  linkForm.addEventListener("submit", event => {
    event.preventDefault();
    void run(async () => {
      const accountID = linkSelect.value;
      if (!accountID) throw new Error("请选择一个外部持仓");
      const units = unitsInput(linkUnits.value);
      await call("PlanService.Link", linkForm.dataset.item, accountID, units);
      hideDialog(nodes.linkDialog);
      await reload();
      showStatus("外部持仓已关联");
    }, nodes.linkError);
  });

  for (const button of nodes.planDialog.querySelectorAll(".plan-form-cancel")) {
    button.addEventListener("click", () => hideDialog(nodes.planDialog));
  }
  for (const button of nodes.itemDialog.querySelectorAll(".plan-item-cancel")) {
    button.addEventListener("click", () => hideDialog(nodes.itemDialog));
  }
  for (const button of nodes.unitsDialog.querySelectorAll(".plan-units-cancel")) {
    button.addEventListener("click", () => hideDialog(nodes.unitsDialog));
  }
  for (const button of nodes.linkDialog.querySelectorAll(".plan-link-cancel")) {
    button.addEventListener("click", () => hideDialog(nodes.linkDialog));
  }
  for (const dialog of [nodes.planDialog, nodes.itemDialog, nodes.unitsDialog, nodes.linkDialog]) {
    dialog.addEventListener("click", event => {
      if (event.target === dialog) hideDialog(dialog);
    });
  }

  return () => reload();
}

export function planNodeIDs() {
  const byID = id => document.getElementById(id);
  return {
    tabs: byID("plan-tabs"),
    summary: byID("plan-summary"),
    title: byID("plan-title"),
    meta: byID("plan-meta"),
    stats: byID("plan-stats"),
    itemsPanel: byID("plan-items-panel"),
    rows: byID("plan-item-rows"),
    itemsEmpty: byID("plan-items-empty"),
    empty: byID("plan-empty"),
    itemNew: byID("plan-item-new"),
    newPlan: byID("plan-new"),
    planDialog: byID("plan-dialog"),
    planForm: byID("plan-form"),
    planTitle: byID("plan-dialog-title"),
    planError: byID("plan-form-error"),
    planDelete: byID("plan-delete"),
    itemDialog: byID("plan-item-dialog"),
    itemForm: byID("plan-item-form"),
    itemTitle: byID("plan-item-dialog-title"),
    itemError: byID("plan-item-error"),
    itemDelete: byID("plan-item-delete"),
    unitsDialog: byID("plan-units-dialog"),
    unitsForm: byID("plan-units-form"),
    unitsTitle: byID("plan-units-dialog-title"),
    unitsMeta: byID("plan-units-meta"),
    unitsError: byID("plan-units-error"),
    linkDialog: byID("plan-link-dialog"),
    linkForm: byID("plan-link-form"),
    linkTitle: byID("plan-link-dialog-title"),
    linkHint: byID("plan-link-hint"),
    linkError: byID("plan-link-error"),
  };
}
