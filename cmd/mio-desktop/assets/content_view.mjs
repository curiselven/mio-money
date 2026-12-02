import { statuses, formMappings, markdownBlocks, inlineParts } from "./content.mjs";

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
    if (!settings.content) {
      listRequest++;
      result.replaceChildren();
      if (dialog.open) dialog.close();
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

  async function openArticle(path) {
    const request = ++previewRequest;
    byID("article-title").textContent = "文章预览";
    byID("article-path").textContent = path;
    byID("article-body").textContent = "正在读取…";
    dialog.showModal();
    try {
      const doc = await call("ContentService.Read", path);
      if (request !== previewRequest) return;
      byID("article-title").textContent = doc.title;
      byID("article-path").textContent = doc.path + " · " + doc.words + " 字";
      renderBody(doc, request);
    } catch (error) {
      if (request === previewRequest) byID("article-body").textContent = errorText(error);
    }
  }
  dialog.addEventListener("close", () => { previewRequest++; byID("article-body").replaceChildren(); });

  function section(key, entries) {
    const panel = node("section", "panel");
    const head = node("div", "ph");
    head.append(node("h2", "", statuses[key]), node("span", "", entries.length + " 篇"));
    panel.append(head);
    if (!entries.length) { panel.append(node("p", "empty", "这个目录下还没有文章")); return panel; }
    const list = node("div", "article-list");
    for (const entry of entries) {
      const link = node("button", "article-link");
      link.type = "button";
      link.append(node("strong", "", entry.title), node("small", "", entry.path + " · " + entry.words + " 字"));
      link.addEventListener("click", () => openArticle(entry.path));
      list.append(link);
    }
    panel.append(list);
    return panel;
  }

  async function list(view) {
    const request = ++listRequest;
    byID("content-title").textContent = statuses[view] || "写作看板";
    byID("content-sub").textContent = {
      board: "按目录查看选题、草稿和已发文章。", inbox: "来自收集目录的想法、随手记和原文。",
      topics: "已收录、等待动笔的选题。", drafts: "正在写作的文章。"
    }[view];
    byID("content-rescan").disabled = true;
    result.className = "";
    result.replaceChildren(node("p", "muted", "正在扫描…"));
    try {
      const entries = await call("ContentService.List");
      if (request !== listRequest) return;
      const columns = view === "board" ? ["topics", "drafts", "published"] : [view];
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
