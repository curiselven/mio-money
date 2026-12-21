import { statuses, boardColumns, boardDropPath, formMappings, markdownBlocks, inlineParts } from "./content.mjs";

const byID = id => document.getElementById(id);

export function bindContent(call, node, errorText, showStatus, go, modulesChanged) {
  const form = byID("vault-form");
  const root = byID("vault-root");
  const note = byID("vault-note");
  const result = byID("content-results");
  const dialog = byID("article-dialog");
  const fields = {};
  let settings = { assets: true, content: false };
  let saving = false;
  let listRequest = 0;
  let previewRequest = 0;
  let validation = 0;
  let view = "";
  let doc, edit, leave, articlePath;
  let dragged, moving = false;
  let editing = false, busy = false, conflict = false;
  const editor = byID("article-text");
  const create = byID("content-create");
  const newLabels = { inbox: "快速记一条", topics: "新建选题", drafts: "新建草稿" };

  for (const [key, label] of Object.entries(statuses)) {
    const field = node("label", "", label);
    const input = node("textarea", "in reason");
    input.rows = 3;
    field.append(input);
    byID("vault-mappings").append(field);
    fields[key] = input;
  }

  function renderModules() {
    for (const key of ["assets", "content"]) {
      const toggle = byID("module-" + key);
      toggle.checked = settings[key];
      toggle.disabled = saving || !settings.mappings || (settings[key] && !(settings.assets && settings.content));
    }
    byID("asset-nav").hidden = !settings.assets;
    byID("content-nav").hidden = !settings.content;
    form.hidden = !settings.content;
    byID("content-pending-nav").hidden = settings.assets || !settings.content;
    byID("content-pending-panel").hidden = !settings.content;
    byID("asset-pending-panel").hidden = !settings.assets;
    if (!settings.content) {
      listRequest++;
      result.replaceChildren();
      if (dialog.open) dialog.close();
      if (create.open) create.close();
      byID("content-changes").replaceChildren();
    }
    for (const input of form.elements) input.disabled = saving;
  }

  function showNote(message, error = false) {
    note.textContent = message;
    note.classList.toggle("neg", error);
  }

  async function checkRoot() {
    const request = ++validation;
    if (!settings.content) return;
    try {
      await call("ContentService.CheckRoot", root.value.trim());
      if (request === validation) showNote("");
    } catch (error) {
      if (request === validation) showNote(errorText(error), true);
    }
  }

  async function loadSettings() {
    settings = await call("ContentService.Settings");
    root.value = settings.root;
    for (const key of Object.keys(fields)) {
      fields[key].value = (settings.mappings || []).filter(m => m.status === key).map(m => m.path).join("\n");
    }
    renderModules();
  }

  async function save(next, vault) {
    if (saving) return;
    saving = true;
    renderModules();
    try {
      if (vault && next.root) await call("ContentService.CheckRoot", next.root);
      await call("ContentService.SaveSettings", next);
      settings = next;
      renderModules();
      modulesChanged(settings);
      if (vault) showStatus("文库设置已保存");
      await checkRoot();
    } catch (error) {
      if (vault) showNote(errorText(error), true);
      else showStatus(errorText(error), "error");
    } finally {
      saving = false;
      renderModules();
    }
  }

  for (const key of ["assets", "content"]) {
    byID("module-" + key).addEventListener("change", event => save({ ...settings, [key]: event.target.checked }, false));
  }
  form.addEventListener("submit", event => {
    event.preventDefault();
    save({ ...settings, root: root.value.trim(), mappings: formMappings(fields) }, true);
  });
  root.addEventListener("input", () => { validation++; showNote(""); });
  byID("choose-vault").addEventListener("click", async () => {
    try {
      const value = await call("ContentService.ChooseRoot");
      if (value) { root.value = value; await checkRoot(); }
    } catch (error) { showNote(errorText(error), true); }
  });

  function renderBody(doc, request) {
    const body = byID("article-body");
    body.replaceChildren();
    let list;
    for (const { tag, text } of markdownBlocks(doc.body)) {
      if (tag !== "li") list = null;
      if (tag === "break") continue;
      const el = node(tag);
      if (tag === "li" && !list) { list = node("ul"); body.append(list); }
      (list || body).append(el);
      if (tag === "pre") { el.textContent = text; continue; }
      for (const part of inlineParts(text)) {
        if (typeof part === "string") { el.append(part); continue; }
        if (part.tag !== "img") { el.append(node(part.tag, "", part.text)); continue; }
        const placeholder = node("span", "muted", part.text);
        el.append(placeholder);
        call("ContentService.Image", doc.path, part.ref).then(src => {
          if (request !== previewRequest) return;
          const img = node("img");
          img.alt = part.text;
          img.src = src;
          placeholder.replaceWith(img);
        }).catch(() => { placeholder.textContent = "图片不可用 · " + part.text; });
      }
    }
  }

  function dirty() { return edit && editor.value !== edit.body; }

  function editorControls(message = "", error = false) {
    byID("article-editor").hidden = !editing;
    byID("article-body").hidden = editing;
    editor.readOnly = busy;
    byID("article-toggle").textContent = editing ? "预览" : "编辑";
    byID("article-toggle").disabled = busy || !doc;
    byID("article-close").disabled = busy;
    byID("article-save").hidden = !edit;
    byID("article-save").disabled = !dirty() || busy || conflict;
    byID("article-copy").hidden = byID("article-reload").hidden = !conflict;
    byID("article-reload").disabled = busy;
    byID("article-note").textContent = message || (conflict ? "文件已在别处被修改，未覆盖" : dirty() ? "有未保存的修改" : "");
    byID("article-note").classList.toggle("error", error || conflict);
  }

  function mayLeave(action) {
    if (busy) return;
    if (!dirty()) { action(); return; }
    leave = action;
    byID("article-discard").hidden = false;
    byID("article-stay").focus();
  }

  function resetEditor() {
    doc = edit = leave = null;
    conflict = busy = editing = false;
    editor.value = "";
    byID("article-discard").hidden = true;
    editorControls();
  }

  async function openArticle(path) {
    const request = ++previewRequest;
    resetEditor();
    articlePath = path;
    byID("article-title").textContent = "文章预览";
    byID("article-path").textContent = path;
    byID("article-body").textContent = "正在读取…";
    if (!dialog.open) dialog.showModal();
    try {
      const data = await call("ContentService.Read", path);
      if (request !== previewRequest) return;
      doc = data;
      byID("article-title").textContent = doc.title;
      byID("article-path").textContent = doc.path + " · " + doc.words + " 字";
      renderBody(doc, request);
      editorControls();
    } catch (error) {
      if (request === previewRequest) byID("article-body").textContent = errorText(error);
    }
  }

  async function loadEditor() {
    const request = ++previewRequest;
    busy = true;
    editorControls("正在读取…");
    try {
      const data = await call("ContentService.OpenEdit", doc.path);
      if (request !== previewRequest) return;
      edit = data;
      editor.value = edit.body;
      conflict = false;
      editing = true;
      busy = false;
      editorControls();
      editor.focus();
    } catch (error) {
      if (request !== previewRequest) return;
      busy = false;
      editorControls(errorText(error), true);
    }
  }
  byID("article-toggle").onclick = () => {
    if (!edit) return loadEditor();
    editing = !editing;
    if (!editing) renderBody({ ...doc, body: editor.value }, ++previewRequest);
    editorControls();
    if (editing) editor.focus();
  };
  editor.oninput = () => editorControls();
  byID("article-reload").onclick = loadEditor;
  byID("article-copy").onclick = async () => {
    editing = true;
    editorControls();
    editor.focus();
    editor.select();
    try {
      await navigator.clipboard.writeText(editor.value);
      editorControls("已复制我的文本");
    } catch { editorControls("文本已选中，可按快捷键复制"); }
  };
  byID("article-save").onclick = async () => {
    busy = true;
    editorControls("正在保存…");
    try {
      const { hash, modified, vault } = edit;
      await call("ContentService.Save", doc.path, editor.value, { hash, modified, vault });
      dialog.close();
      showStatus("文章已保存");
      await list(view);
    } catch (error) {
      const message = errorText(error);
      conflict = message.includes("文件已在别处被修改");
      if (conflict) editing = true;
      busy = false;
      editorControls(message, true);
    }
  };
  byID("article-close").onclick = () => mayLeave(() => dialog.close());
  dialog.addEventListener("cancel", event => { event.preventDefault(); byID("article-close").click(); });
  byID("article-stay").onclick = () => {
    leave = null;
    byID("article-discard").hidden = true;
    (editing ? editor : byID("article-toggle")).focus();
  };
  byID("article-leave").onclick = () => {
    byID("article-discard").hidden = true;
    if (!busy) leave?.();
    leave = null;
  };
  dialog.addEventListener("close", () => {
    previewRequest++;
    articlePath = "";
    resetEditor();
    byID("article-body").replaceChildren();
  });
  window.addEventListener("beforeunload", event => {
    if (dialog.open && dirty()) { event.preventDefault(); event.returnValue = ""; }
  });

  const createForm = byID("create-form");
  const dir = byID("create-dir");
  byID("content-new").onclick = async () => {
    const status = view;
    const quick = status === "inbox";
    createForm.reset();
    dir.replaceChildren();
    byID("create-heading").textContent = newLabels[status];
    byID("create-title-field").hidden = quick;
    byID("create-title").required = !quick;
    byID("create-body-label").textContent = quick ? "随记" : "正文（可选）";
    byID("create-body").required = quick;
    byID("create-submit").disabled = true;
    byID("create-note").textContent = "";
    create.showModal();
    try {
      const dirs = await call("ContentService.Directories", status);
      if (status !== view || !create.open) return;
      for (const value of dirs) dir.add(new Option(value, value));
      byID("create-submit").disabled = false;
      byID(quick ? "create-body" : "create-title").focus();
    } catch (error) { byID("create-note").textContent = errorText(error); }
  };
  byID("create-cancel").onclick = () => create.close();
  create.addEventListener("cancel", event => { if (byID("create-cancel").disabled) event.preventDefault(); });
  createForm.onsubmit = async event => {
    event.preventDefault();
    const body = byID("create-body").value;
    const title = view === "inbox" ? body.trim().split("\n", 1)[0] : byID("create-title").value;
    byID("create-submit").disabled = byID("create-cancel").disabled = true;
    try {
      await call("ContentService.Create", { status: view, dir: dir.value, title, body });
      create.close();
      showStatus("条目已保存");
      await list(view);
    } catch (error) { byID("create-note").textContent = errorText(error); }
    finally { byID("create-submit").disabled = byID("create-cancel").disabled = false; }
  };

  function dragFeedback(card) {
    dragged = card;
    for (const panel of result.querySelectorAll("[data-column]")) {
      const key = panel.dataset.column;
      const hint = panel.querySelector(".drop-hint");
      if (card) {
        const allowed = Boolean(boardDropPath(card, key));
        panel.dataset.drop = allowed ? "allowed" : "blocked";
        hint.textContent = allowed ? "松开移到" + statuses[key]
          : key === card.status ? "当前列" : card.targets[key]?.reason || "不能移到这里";
      } else {
        delete panel.dataset.drop;
        hint.textContent = "";
      }
    }
  }

  async function move(card, key) {
    const dest = boardDropPath(card, key);
    if (!dest || moving || !settings.content) return;
    moving = true;
    try {
      const path = await call("ContentService.Move", card.path, key, dest, card.revision);
      if (dialog.open && articlePath === card.path) {
        if (doc) {
          articlePath = doc.path = path;
          doc.status = key;
          byID("article-path").textContent = path + " · " + doc.words + " 字";
          if (!busy && !editing) renderBody({ ...doc, body: edit ? editor.value : doc.body }, ++previewRequest);
          editorControls("文章已移到" + statuses[key]);
        } else await openArticle(path);
      }
      if (settings.content && !byID("content-view").hidden) {
        await list(view);
        if (!dialog.open) result.querySelector(`[data-path="${CSS.escape(path)}"] .article-link`)?.focus();
        showStatus("已移到" + statuses[key]);
      }
    } catch (error) {
      showStatus(errorText(error), "error");
    } finally {
      moving = false;
    }
  }

  function boardCard(entry, link) {
    const card = node("div", "board-card");
    card.dataset.path = entry.path;
    card.draggable = true;
    card.addEventListener("dragstart", event => {
      if (moving) { event.preventDefault(); return; }
      event.dataTransfer.effectAllowed = "move";
      event.dataTransfer.setData("application/x-mio-article", "1");
      card.classList.add("dragging");
      dragFeedback(entry);
    });
    card.addEventListener("dragend", () => {
      card.classList.remove("dragging");
      dragFeedback(null);
    });
    const actions = node("div", "board-actions");
    for (const key of boardColumns.filter(key => key !== entry.status)) {
      const button = node("button", "btn small text", "移到" + statuses[key]);
      button.type = "button";
      const reason = entry.targets[key]?.reason;
      button.setAttribute("aria-label", `将《${entry.title}》移到${statuses[key]}${reason ? "，" + reason : ""}`);
      if (reason) {
        button.title = reason;
        button.setAttribute("aria-disabled", "true");
      }
      button.onclick = () => reason ? showStatus(reason, "error") : move(entry, key);
      actions.append(button);
    }
    card.append(link, actions);
    return card;
  }

  function section(key, entries) {
    const panel = node("section", "panel");
    const head = node("div", "ph");
    head.append(node("h2", "", statuses[key]), node("span", "", entries.length + " 篇"));
    panel.append(head);
    if (view === "board") {
      panel.dataset.column = key;
      panel.append(node("p", "drop-hint"));
      panel.addEventListener("dragover", event => {
        if (!boardDropPath(dragged, key)) return;
        event.preventDefault();
        event.dataTransfer.dropEffect = "move";
      });
      panel.addEventListener("drop", event => {
        if (!boardDropPath(dragged, key)) return;
        event.preventDefault();
        const card = dragged;
        dragFeedback(null);
        move(card, key);
      });
    }
    if (!entries.length) { panel.append(node("p", "empty", "这个目录下还没有文章")); return panel; }
    const list = node("div", "article-list");
    for (const entry of entries) {
      const link = node("button", "article-link");
      link.type = "button";
      link.append(node("strong", "", entry.title), node("small", "", entry.path + " · " + entry.words + " 字"));
      link.addEventListener("click", () => mayLeave(() => openArticle(entry.path)));
      list.append(view === "board" ? boardCard(entry, link) : link);
    }
    panel.append(list);
    return panel;
  }

  async function list(nextView) {
    dragged = null;
    view = nextView;
    byID("content-new").hidden = !newLabels[view];
    byID("content-new").textContent = newLabels[view] || "";
    const request = ++listRequest;
    const title = byID("content-title");
    const sub = {
      board: "拖动卡片或使用「移到」按钮，文章会移到同一平台的对应目录。", inbox: "来自收集目录的想法、随手记和原文。",
      topics: "已收录、等待动笔的选题。", drafts: "正在写作的文章。"
    }[view] || "";
    title.textContent = statuses[view] || "写作看板";
    if (sub) title.setAttribute("title", sub);
    else title.removeAttribute("title");
    byID("content-rescan").disabled = true;
    result.className = "";
    result.replaceChildren(node("p", "muted", "正在扫描…"));
    try {
      const entries = await call(view === "board" ? "ContentService.Board" : "ContentService.List");
      if (request !== listRequest) return;
      const columns = view === "board" ? boardColumns : [view];
      result.className = view === "board" ? "content-board" : "";
      result.replaceChildren(...columns.map(key => section(key, entries.filter(e => e.status === key))));
    } catch (error) {
      if (request !== listRequest) return;
      const panel = node("section", "panel guide");
      const button = node("button", "btn", "去设置");
      button.addEventListener("click", () => go("settings"));
      panel.append(node("p", "", errorText(error)), button);
      result.replaceChildren(panel);
    } finally {
      if (request === listRequest) byID("content-rescan").disabled = false;
    }
  }
  return { loadSettings, checkRoot, list, get settings() { return settings; }, renderModules };
}
