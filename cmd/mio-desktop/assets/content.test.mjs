import test from "node:test";
import assert from "node:assert/strict";
import { boardDropPath, availableView, formMappings, markdownBlocks, inlineParts, diffLines } from "./content.mjs";

// 防止关闭资产后仍跳回资产页，或模块关闭后失去设置入口。
test("隐藏模块的入口回到已开启的页面，设置始终可用", () => {
  const writing = { assets: false, content: true };
  for (const view of ["overview", "accounts", "loan", "pending"]) assert.equal(availableView(view, writing), "board");
  assert.equal(availableView("drafts", writing), "drafts");
  assert.equal(availableView("inbox", { assets: true, content: false }), "overview");
  assert.equal(availableView("overview", { assets: false, content: false }), "settings");
  assert.equal(availableView("settings", writing), "settings");
});

// 防止删空映射后恢复默认目录或把每行相对路径分配给错误的状态。
test("映射支持多行、单文件和空分组", () => {
  const fields = Object.fromEntries(Object.entries({
    inbox: " collection/raw \r\n\nideas.md", topics: "", drafts: "writing/drafts", published: ""
  }).map(([key, value]) => [key, { value }]));
  assert.deepEqual(formMappings(fields), [
    { status: "inbox", path: "collection/raw" }, { status: "inbox", path: "ideas.md" },
    { status: "drafts", path: "writing/drafts" },
  ]);
});

// 防止把文库原始 HTML 或代码段当成活动页面，或把本地图片引用当成外部网页加载。
test("标题、代码、正文和图片引用有独立的渲染路径", () => {
  const blocks = markdownBlocks("---\nstatus: published\n---\n# 标题\n~~~js\n![例](assets/other.png)\n~~~\n- 一行");
  assert.deepEqual(blocks, [
    { tag: "h1", text: "标题" }, { tag: "pre", text: "![例](assets/other.png)" }, { tag: "li", text: "一行" },
  ]);
  assert.deepEqual(inlineParts('<img src="outside">'), ['<img src="outside">']);
  assert.deepEqual(inlineParts("![色块](assets/a%20b.png) 和 ![[tile.png]]").filter(p => p.tag), [
    { tag: "img", ref: "assets/a b.png", text: "色块" }, { tag: "img", ref: "tile.png", text: "tile.png" }
  ]);
});

// 防止插入一行后误标其余正文或吞掉空行，文库 HTML 必须作为原文参与对比。
test("逐行对比保留共同段落及末尾换行", () => {
  const a = "开头\n纸舟\n\n保持\n末尾";
  const b = "开头\n<纸桥>\n\n保持\n末尾\n";
  const rows = diffLines(a, b);
  assert.equal(rows.filter(r => r.type !== "added").map(r => r.text).join(""), a + "\n");
  assert.equal(rows.filter(r => r.type !== "removed").map(r => r.text).join(""), b + "\n");
  assert.deepEqual(rows.filter(r => r.type === "removed").map(r => r.text), ["纸舟\n"]);
  assert.deepEqual(diffLines("", "新建"), [{ type: "added", text: "新建\n" }]);
});

// 防止原列、收集箱、外部拖入和缺少同平台映射的列触发移动。
test("看板只接受当前卡片有目标目录的其他列", () => {
  const card = { status: "topics", targets: {
    drafts: { path: "纸艺/初稿/折纸/风车.md" }, published: { reason: "还没配置已发目录" }
  } };
  assert.equal(boardDropPath(card, "drafts"), card.targets.drafts.path);
  for (const key of ["topics", "inbox", "published", "board", undefined]) assert.equal(boardDropPath(card, key), "");
  assert.equal(boardDropPath(null, "drafts"), "");
  assert.equal(boardDropPath({ ...card, status: "inbox" }, "drafts"), "");
});
