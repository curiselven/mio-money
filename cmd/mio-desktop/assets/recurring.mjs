const kindLabels = {
  transfer: "内部转账",
  deposit: "缴存转入",
};

const runStatusLabels = {
  pending: "待确认",
  confirmed: "已生效",
  skipped: "已跳过",
  failed: "失败",
  undone: "已撤销",
  rejected: "已拒绝",
  partial: "部分生效",
};

const runStatusClasses = {
  pending: "efund-tag warn-tag",
  confirmed: "efund-tag ok-tag",
  skipped: "efund-tag muted-tag",
  failed: "efund-tag warn-tag",
  undone: "efund-tag muted-tag",
  rejected: "efund-tag muted-tag",
  partial: "efund-tag warn-tag",
};

const runStatusTitles = {
  pending: "生成的快照或转账待确认；确认后才计入余额",
  confirmed: "已生效；仍是账户最新已确认快照时可以撤销",
  skipped: "这一期没有生成快照：可能是 due date 已有更新快照、缺少基础快照或手动跳过",
  failed: "这一期生成失败，原因见执行记录；失败月份不会自动重试",
  undone: "这一期已撤销，不会自动重生成",
  rejected: "生成的快照或转账已拒绝，这一期不会自动重生成",
  partial: "转账两侧状态不一致，请到「待确认」或账户历史核对",
};

const maxRecurringCents = 1_000_000_000_000;
const maxRecurringName = 100;
const maxRecurringNote = 200;
const monthPattern = /^\d{4}-(0[1-9]|1[0-2])$/;

export function recurringKindLabel(kind) {
  return kindLabels[kind] || kind || "未知";
}

export function recurringRunStatusLabel(status) {
  return runStatusLabels[status] || status || "未知";
}

export function recurringRunStatusClass(status) {
  return runStatusClasses[status] || "efund-tag muted-tag";
}

export function recurringRunStatusTitle(status) {
  return runStatusTitles[status] || "";
}

// 只有已生效且关联了转账或快照的执行记录才有可撤销对象；后端仍会检查是否最新。
export function canUndoRecurringRun(run = {}) {
  return run.status === "confirmed" && Boolean(run.transfer_id || run.snapshot_id);
}

export function recurringPlanRoute(plan = {}) {
  if (plan.kind === "deposit") {
    return `入账 ${plan.to_account_name || plan.to_account_id || "?"}`;
  }
  const from = plan.from_account_name || plan.from_account_id || "?";
  const to = plan.to_account_name || plan.to_account_id || "?";
  return `${from} → ${to}`;
}

export function recurringSchedule(plan = {}) {
  return `每月 ${plan.day_of_month || "?"} 号`;
}

export function centsToYuan(cents) {
  const value = Number(cents || 0);
  return (value / 100).toFixed(2);
}

function recurringAmountCents(text) {
  const match = /^(\d+)(?:\.(\d{1,2}))?$/.exec(String(text ?? "").trim());
  if (!match) throw new Error("金额须为正数，最多两位小数");
  const cents = Number(match[1] + (match[2] || "").padEnd(2, "0"));
  if (!Number.isSafeInteger(cents)) throw new Error("金额过大");
  if (cents <= 0) throw new Error("金额须大于 0");
  if (cents > maxRecurringCents) throw new Error("金额不能超过 100 亿元");
  return cents;
}

export function validMonth(value) {
  const text = String(value ?? "").trim();
  return monthPattern.test(text) && text >= "2000-01" && text <= "2100-12";
}

// 当前日期之后的下一个月，格式 YYYY-MM；解析失败时返回空串。
export function nextMonth(today = "") {
  const match = /^(\d{4})-(\d{2})/.exec(String(today));
  if (!match) return "";
  let year = Number(match[1]);
  let month = Number(match[2]);
  if (month < 1 || month > 12) return "";
  month += 1;
  if (month > 12) {
    month = 1;
    year += 1;
  }
  return `${String(year).padStart(4, "0")}-${String(month).padStart(2, "0")}`;
}

export function currentMonth(today = "") {
  return String(today).slice(0, 7);
}

// 把弹窗表单值收成 RecurringService.Save 的调用参数；金额以元填写、转成整数分。
export function recurringFormRequest(values = {}) {
  const name = String(values.name || "").trim();
  if (!name) throw new Error("请填写名称");
  if ([...name].length > maxRecurringName) throw new Error(`名称最多 ${maxRecurringName} 字`);
  const kind = String(values.kind || "").trim();
  if (kind !== "transfer" && kind !== "deposit") throw new Error("请选择类型");
  const to = String(values.to_account_id || "").trim();
  if (!to) throw new Error(kind === "transfer" ? "请选择转入账户" : "请选择入账账户");
  let from = "";
  if (kind === "transfer") {
    from = String(values.from_account_id || "").trim();
    if (!from) throw new Error("请选择转出账户");
    if (from === to) throw new Error("转出账户和转入账户不能相同");
  }
  const cents = recurringAmountCents(values.amount);
  const dayText = String(values.day_of_month ?? "").trim();
  if (!/^\d+$/.test(dayText)) throw new Error("每月日须为 1–28 的整数");
  const day = Number(dayText);
  if (day < 1 || day > 28) throw new Error("每月日须为 1–28 的整数");
  const startMonth = String(values.start_month || "").trim();
  if (!validMonth(startMonth)) throw new Error("起始月格式应为 YYYY-MM（2000-01 到 2100-12）");
  const note = String(values.note || "").trim();
  if ([...note].length > maxRecurringNote) throw new Error(`备注最多 ${maxRecurringNote} 字`);
  return {
    name,
    kind,
    from_account_id: from,
    to_account_id: to,
    amount_cents: cents,
    day_of_month: day,
    start_month: startMonth,
    note,
  };
}

export function recurringFormValues(plan = {}, today = "") {
  return {
    id: plan.id || "",
    name: plan.name || "",
    kind: plan.kind || "transfer",
    from_account_id: plan.from_account_id || "",
    to_account_id: plan.to_account_id || "",
    amount: plan.amount_cents == null ? "" : centsToYuan(plan.amount_cents),
    day_of_month: plan.day_of_month || 1,
    start_month: plan.start_month || nextMonth(today),
    note: plan.note || "",
  };
}

export function canSkipRecurringMonth(plan = {}, runs = [], today = "") {
  if (!plan.active) return false;
  const month = currentMonth(today);
  if (!plan.start_month || plan.start_month > month) return false;
  return !runs.some((run) => run.plan_id === plan.id && run.month === month);
}

export function recurringSkipText(plan = {}, month = "") {
  return `跳过「${plan.name || "?"}」${month || "本月"}这一期？跳过当月后不会再自动生成这一期，下个月照常。`;
}

export function recurringDeleteText(plan = {}) {
  return `删除周期计划「${plan.name || "?"}」？已生成的快照、转账和执行记录会保留，之后不再生成新月份。`;
}

export function recurringUndoText(run = {}, formatMoney = (cents) => String(cents)) {
  const summary = `${run.month || ""}「${run.plan_name || run.plan_id || "?"}」${formatMoney(run.amount_cents || 0)}`;
  if (run.transfer_id) {
    return `撤销 ${summary}？两侧快照都会变为「已撤销」，余额和净资产回到转账前。只有两侧快照都仍是各自最新已确认快照时才能撤销，撤销后这一期不会自动重生成。`;
  }
  return `撤销 ${summary}？该期快照会变为「已撤销」，余额回到入账前。只有它仍是该账户最新已确认快照时才能撤销，撤销后这一期不会自动重生成。`;
}
