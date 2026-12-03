export const statuses = { inbox: "收集箱", topics: "选题", drafts: "草稿", published: "已发" };
export const contentViews = ["inbox", "topics", "drafts", "board"];

export const boardColumns = ["topics", "drafts", "published"];

export function boardDropPath(card, column) {
  if (!boardColumns.includes(card?.status) || !boardColumns.includes(column) || card.status === column) return "";
  return card.targets?.[column]?.path || "";
}

export function availableView(view, modules) {
  if (view === "content-pending") return modules.content ? view : modules.assets ? "pending" : "settings";
  if (view === "settings") return view;
  if (contentViews.includes(view) ? modules.content : modules.assets) return view;
  return modules.assets ? "overview" : modules.content ? "board" : "settings";
}

export function formMappings(fields) {
  return Object.keys(statuses).flatMap(status =>
    fields[status].value.split(/\r?\n/).map(line => line.trim()).filter(Boolean).map(path => ({ status, path }))
  );
}

// Text stays in text nodes. Only local image references become resource requests.
export function markdownBlocks(source) {
  const lines = source.replace(/^\uFEFF/, "").split(/\r?\n/);
  const blocks = [];
  let fence = "";
  let code = [];
  const frontmatter = lines[0]?.trim() === "---"
    ? lines.findIndex((line, i) => i > 0 && /^(---|\.\.\.)$/.test(line.trim())) : -1;
  for (const line of lines.slice(frontmatter + 1)) {
    const marker = line.match(/^ {0,3}(`{3,}|~{3,})(.*)$/);
    if (fence) {
      if (marker && marker[1][0] === fence[0] && marker[1].length >= fence.length && !marker[2].trim()) {
        blocks.push({ tag: "pre", text: code.join("\n") });
        fence = "";
        code = [];
      } else code.push(line);
      continue;
    }
    if (marker) { fence = marker[1]; continue; }
    const heading = line.match(/^ {0,3}(#{1,6})\s+(.+)/);
    const last = blocks.at(-1);
    if (heading) blocks.push({ tag: "h" + heading[1].length, text: heading[2] });
    else if (last?.tag === "p" && /^(=+|-+)\s*$/.test(line)) last.tag = line[0] === "=" ? "h1" : "h2";
    else if (/^\s*[-*+]\s+/.test(line)) blocks.push({ tag: "li", text: line.replace(/^\s*[-*+]\s+/, "") });
    else if (/^>\s?/.test(line)) blocks.push({ tag: "blockquote", text: line.replace(/^>\s?/, "") });
    else if (line.trim()) blocks.push({ tag: "p", text: line });
    else blocks.push({ tag: "break" });
  }
  if (fence) blocks.push({ tag: "pre", text: code.join("\n") });
  return blocks;
}

export function inlineParts(text) {
  const parts = [];
  let offset = 0;
  // Standard Markdown images and Obsidian embeds. Raw HTML and URLs stay inert.
  const pattern = /`([^`]+)`|!\[\[([^\]|]+)(?:\|([^\]]*))?\]\]|!\[([^\]]*)\]\(\s*(?:<([^>]+)>|([^()]+?))\s*\)|\*\*([^*]+)\*\*/g;
  for (const m of text.matchAll(pattern)) {
    parts.push(text.slice(offset, m.index));
    if (m[1]) parts.push({ tag: "code", text: m[1] });
    else if (m[7]) parts.push({ tag: "strong", text: m[7] });
    else {
      let ref = (m[2] || m[5] || m[6]).trim();
      try { ref = decodeURIComponent(ref); } catch { /* Keep literal filenames. */ }
      parts.push({ tag: "img", ref, text: m[3] || m[4] || ref });
    }
    offset = m.index + m[0].length;
  }
  parts.push(text.slice(offset));
  return parts;
}

// Preserve ordered common lines without a quadratic comparison table for large articles.
export function diffLines(before, after) {
  const lines = text => text ? text.replaceAll("\r\n", "\n").split("\n") : [];
  const a = lines(before), b = lines(after);
  let start = 0, endA = a.length, endB = b.length;
  while (start < endA && start < endB && a[start] === b[start]) start++;
  while (endA > start && endB > start && a[endA - 1] === b[endB - 1]) { endA--; endB--; }
  const result = [];
  function add(type, rows) {
    if (!rows.length) return;
    const text = rows.join("\n") + "\n";
    if (result.at(-1)?.type === type) result.at(-1).text += text;
    else result.push({ type, text });
  }
  add("same", a.slice(0, start));
  if (start !== endA && start !== endB) {
    const occurrences = new Map();
    for (let j = start; j < endB; j++) {
      if (!occurrences.has(b[j])) occurrences.set(b[j], { rows: [], cursor: 0 });
      occurrences.get(b[j]).rows.push(j);
    }
    let pendingA = start, pendingB = start;
    for (let i = start; i < endA; i++) {
      const match = occurrences.get(a[i]);
      if (!match) continue;
      while (match.rows[match.cursor] < pendingB) match.cursor++;
      const j = match.rows[match.cursor++];
      if (j === undefined) continue;
      add("removed", a.slice(pendingA, i));
      add("added", b.slice(pendingB, j));
      add("same", [a[i]]);
      pendingA = i + 1;
      pendingB = j + 1;
    }
    add("removed", a.slice(pendingA, endA));
    add("added", b.slice(pendingB, endB));
  } else {
    add("removed", a.slice(start, endA));
    add("added", b.slice(start, endB));
  }
  add("same", a.slice(endA));
  return result;
}
