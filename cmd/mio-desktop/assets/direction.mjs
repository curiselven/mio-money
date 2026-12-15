// 涨跌/盈亏颜色约定由根节点的 data-up-down-colors 驱动，CSS 通过 --rise/--fall
// 切换红绿。这里只做纯逻辑归一化和方向类名，供各页面与测试共用。
export const UP_DOWN_COLORS = Object.freeze({
  redUp: "red_up",
  greenUp: "green_up",
});

export function normalizeUpDownColors(value) {
  return value === UP_DOWN_COLORS.greenUp ? UP_DOWN_COLORS.greenUp : UP_DOWN_COLORS.redUp;
}

// 正数用 rise，负数用 fall，零或缺失不加方向类。
export function directionClass(value) {
  if (value == null || value === 0) return "";
  return value > 0 ? "rise" : "fall";
}

export function changeDirectionClass(kind) {
  if (kind === "up") return "rise";
  if (kind === "down") return "fall";
  return "";
}

export function applyUpDownColors(root, value) {
  root.dataset.upDownColors = normalizeUpDownColors(value);
}
