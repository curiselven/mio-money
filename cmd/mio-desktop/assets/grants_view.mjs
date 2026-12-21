import { connectionPrompt, formatGrantTime, grantKindLabel, grantStatus, grantStatusLabel, grantTokenPlaceholder } from "./grants.mjs";

const byID = id => document.getElementById(id);

export function bindGrants({ open, refresh, form, label, kind, cancel, created, token, tokenCopy, prompt, promptCopy, done, rows, empty }, call, showStatus, errorText) {
  let grants = [];
  let endpoint = "";
  let createdGrant = null;
  let armed = "";
  let busy = false;

  const node = (tag, className = "", textContent = undefined) => {
    const element = document.createElement(tag);
    if (className) element.className = className;
    if (textContent !== undefined) element.textContent = textContent;
    return element;
  };

  function render() {
    rows.replaceChildren();
    empty.hidden = grants.length > 0;
    for (const grant of grants) {
      const row = node("tr");

      const name = node("td", "l");
      name.dataset.label = "名称";
      name.append(node("strong", "", grant.label));
      const actual = [grant.client_name, grant.client_version].filter(Boolean).join(" ");
      if (actual) name.append(node("small", "hint", `实际：${actual}`));
      row.append(name);

      const kindCell = node("td", "l", grantKindLabel(grant.client_kind));
      kindCell.dataset.label = "客户端";
      const createdCell = node("td", "num", formatGrantTime(grant.created_at));
      createdCell.dataset.label = "创建时间";
      const seenCell = node("td", "num", formatGrantTime(grant.last_seen_at));
      seenCell.dataset.label = "最近连接";
      row.append(kindCell, createdCell, seenCell);
      const status = grantStatus(grant);
      const statusCell = node("td");
      statusCell.dataset.label = "状态";
      statusCell.append(node("span", `efund-tag ${status === "active" ? "ok-tag" : "muted-tag"}`, grantStatusLabel(status)));
      row.append(statusCell);

      const actions = node("td");
      const buttons = node("div", "grant-actions");
      if (grant.revoked_at) {
        buttons.append(node("span", "muted", "—"));
      } else {
        const copy = node("button", "btn text small", "复制提示词");
        copy.type = "button";
        copy.addEventListener("click", () => copyPrompt(grant));
        buttons.append(copy);
        if (armed === grant.id) {
          const confirm = node("button", "btn danger small", "确认撤销");
          confirm.type = "button";
          confirm.addEventListener("click", () => revoke(grant));
          const dismiss = node("button", "btn small", "取消");
          dismiss.type = "button";
          dismiss.addEventListener("click", () => {
            armed = "";
            render();
          });
          buttons.append(confirm, dismiss);
        } else {
          const revokeButton = node("button", "btn warn small", "撤销");
          revokeButton.type = "button";
          revokeButton.addEventListener("click", () => {
            armed = grant.id;
            render();
          });
          buttons.append(revokeButton);
        }
      }
      actions.append(buttons);
      row.append(actions);
      rows.append(row);
    }
  }

  async function copy(text, message) {
    try {
      await navigator.clipboard.writeText(text);
      showStatus(message);
    } catch {
      showStatus("复制失败，请手动选中文本复制", "error");
    }
  }

  function copyPrompt(grant) {
    const fresh = createdGrant?.grant.id === grant.id;
    const value = fresh ? createdGrant.token : grantTokenPlaceholder;
    void copy(
      connectionPrompt({ kind: grant.client_kind, url: endpoint, token: value }),
      fresh ? "接入提示词已复制" : "接入提示词已复制，请把占位符换成创建时保存的 token",
    );
  }

  function showCreated(result) {
    createdGrant = result;
    token.textContent = result.token;
    prompt.value = connectionPrompt({ kind: result.grant.client_kind, url: endpoint, token: result.token });
    created.hidden = false;
    form.hidden = true;
    form.reset();
  }

  function clearCreated() {
    createdGrant = null;
    token.textContent = "";
    prompt.value = "";
    created.hidden = true;
  }

  async function reload() {
    grants = await call("GrantService.List");
    render();
  }

  open.addEventListener("click", () => {
    form.hidden = false;
    label.focus();
  });

  refresh.addEventListener("click", () => {
    load().catch(error => showStatus(errorText(error), "error"));
  });

  cancel.addEventListener("click", () => {
    form.hidden = true;
    form.reset();
  });

  form.addEventListener("submit", async event => {
    event.preventDefault();
    if (busy) return;
    busy = true;
    const submit = form.querySelector('button[type="submit"]');
    submit.disabled = true;
    try {
      const result = await call("GrantService.Create", label.value, kind.value);
      if (!endpoint) endpoint = await call("GrantService.Endpoint");
      showCreated(result);
      await reload();
      showStatus("授权已创建。token 只显示这一次，请复制并保存。");
    } catch (error) {
      showStatus(errorText(error), "error");
    } finally {
      busy = false;
      submit.disabled = false;
    }
  });

  tokenCopy.addEventListener("click", () => {
    if (createdGrant) void copy(createdGrant.token, "token 已复制");
  });

  promptCopy.addEventListener("click", () => {
    if (createdGrant) void copy(prompt.value, "接入提示词已复制");
  });

  done.addEventListener("click", () => {
    clearCreated();
    showStatus("已收起 token，之后只能看到授权列表。");
  });

  async function revoke(grant) {
    if (busy) return;
    busy = true;
    try {
      await call("GrantService.Revoke", grant.id);
      armed = "";
      if (createdGrant?.grant.id === grant.id) clearCreated();
      await reload();
      showStatus("授权已撤销，该 token 立即失效。");
    } catch (error) {
      showStatus(errorText(error), "error");
    } finally {
      busy = false;
    }
  }

  async function load() {
    if (!endpoint) endpoint = await call("GrantService.Endpoint");
    await reload();
  }

  return load;
}

export function grantNodeIDs() {
  return {
    open: byID("grant-create-open"),
    refresh: byID("grant-refresh"),
    form: byID("grant-create"),
    label: byID("grant-label"),
    kind: byID("grant-kind"),
    cancel: byID("grant-create-cancel"),
    created: byID("grant-created"),
    token: byID("grant-token"),
    tokenCopy: byID("grant-token-copy"),
    prompt: byID("grant-prompt"),
    promptCopy: byID("grant-prompt-copy"),
    done: byID("grant-created-done"),
    rows: byID("grant-rows"),
    empty: byID("grant-empty"),
  };
}
