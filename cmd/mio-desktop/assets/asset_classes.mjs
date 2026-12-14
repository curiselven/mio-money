// 资产类别饼图的纯逻辑：颜色、扇区角度、SVG 路径与选中切换。
export const ASSET_CLASS_COLORS = {
  1: "var(--class-1)",
  2: "var(--class-2)",
  3: "var(--class-3)",
  4: "var(--class-4)",
  5: "var(--class-5)",
  6: "var(--class-6)",
  7: "var(--class-7)",
  8: "var(--class-8)",
};

export function assetClassPercent(totalCents, amountCents) {
  if (!(totalCents > 0) || !(amountCents > 0)) return 0;
  return (amountCents / totalCents) * 100;
}

// 只画金额大于 0 的类别，角度从 12 点方向顺时针累加。
export function assetClassSlices(classes) {
  const visible = (classes || []).filter((item) => item.amount_cents > 0);
  const total = visible.reduce((sum, item) => sum + item.amount_cents, 0);
  let angle = -Math.PI / 2;
  return visible.map((item) => {
    const sweep = total > 0 ? (item.amount_cents / total) * Math.PI * 2 : 0;
    const slice = { ...item, percent: assetClassPercent(total, item.amount_cents), startAngle: angle, endAngle: angle + sweep };
    angle += sweep;
    return slice;
  });
}

export function selectedAssetClass(current, category) {
  return current === category ? null : category;
}

export function selectedAssetClassData(classes, category) {
  if (category == null) return null;
  return (classes || []).find((item) => item.category === category && item.amount_cents > 0) || null;
}

function point(cx, cy, radius, angle) {
  return [cx + radius * Math.cos(angle), cy + radius * Math.sin(angle)];
}

function pathPoint(value) {
  return Number(value.toFixed(3));
}

// 环形扇区：外弧顺时针，内弧逆时针；整圆用两段半圆，避免起点终点重合。
export function donutSlicePath(cx, cy, outerRadius, innerRadius, startAngle, endAngle) {
  const sweep = Math.max(0, endAngle - startAngle);
  const formatter = (values) => values.map(pathPoint).join(" ");
  if (sweep >= Math.PI * 2 - 1e-9) {
    const middle = startAngle + Math.PI;
    const outerStart = formatter(point(cx, cy, outerRadius, startAngle));
    const outerMiddle = formatter(point(cx, cy, outerRadius, middle));
    const innerStart = formatter(point(cx, cy, innerRadius, startAngle));
    const innerMiddle = formatter(point(cx, cy, innerRadius, middle));
    return `M ${outerStart} A ${outerRadius} ${outerRadius} 0 1 1 ${outerMiddle} A ${outerRadius} ${outerRadius} 0 1 1 ${outerStart} L ${innerStart} A ${innerRadius} ${innerRadius} 0 1 0 ${innerMiddle} A ${innerRadius} ${innerRadius} 0 1 0 ${innerStart} Z`;
  }
  const largeArc = sweep > Math.PI ? 1 : 0;
  const outerStart = formatter(point(cx, cy, outerRadius, startAngle));
  const outerEnd = formatter(point(cx, cy, outerRadius, endAngle));
  const innerStart = formatter(point(cx, cy, innerRadius, startAngle));
  const innerEnd = formatter(point(cx, cy, innerRadius, endAngle));
  return `M ${outerStart} A ${outerRadius} ${outerRadius} 0 ${largeArc} 1 ${outerEnd} L ${innerEnd} A ${innerRadius} ${innerRadius} 0 ${largeArc} 0 ${innerStart} Z`;
}
