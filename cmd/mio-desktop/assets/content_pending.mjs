import { diffLines } from "./content.mjs";

export function renderContentPending(changes, call, node, errorText, reload, showStatus) {
  const list = document.getElementById("content-changes");
  list.replaceChildren();
  if (!changes.length) list.append(node("p", "empty", "没有待确认的内容改动"));
  for (const change of changes) {
    const card = node("article", "card");
    const expired = change.status === "expired";
    const head = node("div", "card-head");
    head.append(node("strong", "", change.path), node("span", "efund-tag" + (expired ? " warn-tag" : ""),
      (change.kind === "create" ? "新建" : "修改") + (expired ? " · 已过期" : "")));
    card.append(head, node("p", "meta", change.reason || "未填写原因"),
      node("small", "muted", new Date(change.created_at).toLocaleString("zh-CN")));
    if (expired) card.append(node("p", "efund-warning", "文件在提议之后又被改过，请让 AI 基于最新内容重新提交"));

    const confirm = node("button", "btn pri", "确认写入");
    if (!expired) {
      const detail = node("details", "efund-details");
      detail.append(node("summary", "", "改动前后对比"));
      const diff = node("div", "content-diff");
      detail.append(diff);
      let loaded = false;
      detail.ontoggle = async () => {
        if (!detail.open || loaded) return;
        loaded = true;
        try {
          const { before, after } = await call("ContentService.Diff", change.id);
          const rows = diffLines(before, after);
          diff.replaceChildren();
          for (const [label, skip] of [["改动前", "added"], ["改动后", "removed"]]) {
            const col = node("div"), pre = node("pre");
            for (const row of rows) {
              if (row.type !== skip) pre.append(node("span", "content-" + row.type, row.text));
            }
            col.append(node("h3", "", label), pre);
            diff.append(col);
          }
          confirm.disabled = false;
        } catch (error) {
          diff.textContent = errorText(error);
          diff.setAttribute("role", "alert");
          loaded = false;
        }
      };
      detail.open = list.children.length === 0;
      card.append(detail);
    }

    const label = node("label", "reason-field", "拒绝原因（可选）");
    const reason = node("input", "in");
    label.append(reason);
    const actions = node("div", "actions");
    const reject = node("button", "btn", "拒绝");
    confirm.disabled = true;
    if (!expired) actions.append(confirm);
    actions.append(reject);
    card.append(label, actions);
    const review = async accept => {
      confirm.disabled = reject.disabled = true;
      try {
        if (accept) await call("ContentService.Confirm", change.id);
        else await call("ContentService.Reject", change.id, reason.value);
        showStatus(accept ? "内容改动已写入" : "内容提议已拒绝");
      } catch (error) { showStatus(errorText(error), "error"); }
      try { await reload(); } catch (error) {
        reject.disabled = false;
        showStatus("刷新待确认失败：" + errorText(error), "error");
      }
    };
    confirm.onclick = () => review(true);
    reject.onclick = () => review(false);
    list.append(card);
  }
}
