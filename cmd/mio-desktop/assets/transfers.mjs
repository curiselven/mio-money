const statusLabels = {
  pending: "待确认",
  confirmed: "已生效",
  partial: "部分生效",
  undone: "已撤销",
  rejected: "已拒绝",
};

const statusClasses = {
  pending: "efund-tag warn-tag",
  confirmed: "efund-tag ok-tag",
  partial: "efund-tag warn-tag",
  undone: "efund-tag muted-tag",
  rejected: "efund-tag muted-tag",
};

const statusTitles = {
  pending: "两侧快照都待确认；在「待确认」里确认后才计入余额",
  confirmed: "两侧快照都已确认生效；两侧都仍是各自最新已确认快照时可以撤销",
  partial: "两侧快照状态不一致，请到「待确认」或账户历史核对",
  undone: "整笔转账已撤销，两侧快照都已标记为已撤销",
  rejected: "两侧快照都已丢弃，没有产生余额变化",
};

const maxTransferCents = 1_000_000_000_000;
const maxTransferNote = 200;

export function transferStatusLabel(status) {
  return statusLabels[status] || status || "未知";
}

export function transferStatusClass(status) {
  return statusClasses[status] || "efund-tag muted-tag";
}

export function transferStatusTitle(status) {
  return statusTitles[status] || "";
}

// 只有两侧快照都确认、且都还是各自最新已确认快照时后端才允许撤销。
export function canUndoTransfer(status) {
  return status === "confirmed";
}

// 转账账户下拉：未归档的顶层账户和组合，父子写法沿用账户选择器
// 「账户：X / 组合：上级 / 子级」。有组合的上级账户和非 CNY 账户列出来但禁用，
// 让用户看得到为什么不能选，而不是提交后才报错。
export function transferAccountOptions(tree = {}) {
  const allAccounts = new Map((tree.accounts || []).map((account) => [account.id, account]));
  const options = [];
  for (const account of tree.accounts || []) {
    if (account.archived) continue;
    const reasons = [];
    if (account.has_children) reasons.push("有组合，请选组合");
    const currency = String(account.currency || "CNY").trim().toUpperCase() || "CNY";
    if (currency !== "CNY") reasons.push(`仅支持 CNY，当前 ${currency}`);
    options.push({
      id: account.id,
      label: `账户：${account.name}${reasons.length ? `（${reasons.join("；")}）` : ""}`,
      disabled: reasons.length > 0,
    });
  }
  for (const portfolio of tree.portfolios || []) {
    if (portfolio.archived) continue;
    const parent = allAccounts.get(portfolio.parent_id);
    if (parent?.archived) continue;
    const currency = String(portfolio.currency || parent?.currency || "CNY").trim().toUpperCase() || "CNY";
    const disabled = currency !== "CNY";
    options.push({
      id: portfolio.id,
      label: `组合：${parent?.name || "?"} / ${portfolio.name}${disabled ? `（仅支持 CNY，当前 ${currency}）` : ""}`,
      disabled,
    });
  }
  return options;
}

export function transferAmountCents(text) {
  const match = /^(\d+)(?:\.(\d{1,2}))?$/.exec(String(text ?? "").trim());
  if (!match) throw new Error("转账金额须为正数，最多两位小数");
  const cents = Number(match[1] + (match[2] || "").padEnd(2, "0"));
  if (!Number.isSafeInteger(cents)) throw new Error("转账金额过大");
  if (cents <= 0) throw new Error("转账金额须大于 0");
  if (cents > maxTransferCents) throw new Error("转账金额不能超过 100 亿元");
  return cents;
}

// 把弹窗表单值收成 TransferService.Create 的调用参数；金额以元填写、转成整数分。
export function transferFormRequest(values = {}) {
  const from = String(values.from_account_id || "").trim();
  const to = String(values.to_account_id || "").trim();
  if (!from) throw new Error("请选择转出账户");
  if (!to) throw new Error("请选择转入账户");
  if (from === to) throw new Error("转出账户和转入账户不能相同");
  const cents = transferAmountCents(values.amount);
  const asOf = String(values.as_of || "").trim();
  if (!asOf) throw new Error("请选择日期");
  if (!/^\d{4}-\d{2}-\d{2}$/.test(asOf)) throw new Error("日期格式应为 YYYY-MM-DD");
  const note = String(values.note || "").trim();
  if ([...note].length > maxTransferNote) throw new Error(`备注最多 ${maxTransferNote} 字`);
  return { from_account_id: from, to_account_id: to, amount_cents: cents, as_of: asOf, note };
}

// 转账日期不能早于任一侧最新已确认快照，也不能晚于今天（与手动更新金额一致）。
export function transferDateRange(tree = {}, fromID = "", toID = "", today = "") {
  const byID = new Map([...(tree.accounts || []), ...(tree.portfolios || [])].map((item) => [item.id, item]));
  let min = "";
  for (const id of [fromID, toID]) {
    const latest = byID.get(id)?.latest_as_of || "";
    if (latest && (!min || latest > min)) min = latest;
  }
  if (min && today && min > today) min = today;
  return { min, max: today };
}

export function transferRoute(transfer = {}) {
  const from = transfer.from_account_name || transfer.from_account_id || "?";
  const to = transfer.to_account_name || transfer.to_account_id || "?";
  return `${from} → ${to}`;
}

export function transferSuccessMessage(transfer = {}, formatMoney = (cents) => String(cents)) {
  const summary = `${transferRoute(transfer)} ${formatMoney(transfer.amount_cents || 0)}`;
  if (transfer.status === "pending") return `内部转账已提交，待确认：${summary}`;
  if (transfer.status === "confirmed") return `内部转账已记录：${summary}`;
  return `内部转账状态：${transferStatusLabel(transfer.status)} · ${summary}`;
}

export function transferUndoText(transfer = {}, formatMoney = (cents) => String(cents)) {
  const summary = `${transfer.as_of || ""} 的 ${transferRoute(transfer)} ${formatMoney(transfer.amount_cents || 0)}`;
  return `撤销 ${summary}？撤销后两侧快照变为「已撤销」，余额和净资产回到转账前。只有两侧快照都仍是各自最新已确认快照时才能撤销。`;
}
