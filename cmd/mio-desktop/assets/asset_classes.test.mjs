import assert from "node:assert/strict";
import test from "node:test";

import {
  assetClassPercent,
  assetClassSlices,
  donutSlicePath,
  selectedAssetClass,
  selectedAssetClassData,
} from "./asset_classes.mjs";

const classes = [
  { category: 1, name: "现金", amount_cents: 500, items: [] },
  { category: 2, name: "A 股", amount_cents: 300, items: [] },
  { category: 6, name: "海外成熟市场股票", amount_cents: 200, items: [] },
  { category: 7, name: "原油", amount_cents: 0, items: [] },
];

test("assetClassPercent uses the overall total", () => {
  assert.equal(assetClassPercent(1000, 250), 25);
  assert.equal(assetClassPercent(0, 250), 0);
  assert.equal(assetClassPercent(1000, 0), 0);
});

test("assetClassSlices keeps order, drops empty classes and sets angles from twelve o'clock", () => {
  const slices = assetClassSlices(classes);
  assert.deepEqual(slices.map((slice) => slice.category), [1, 2, 6]);
  assert.equal(slices[0].startAngle, -Math.PI / 2);
  assert.ok(Math.abs(slices[0].endAngle - Math.PI / 2) < 1e-9);
  assert.ok(Math.abs(slices[0].percent - 50) < 1e-9);
  assert.ok(Math.abs(slices[1].percent - 30) < 1e-9);
  assert.ok(Math.abs(slices[2].percent - 20) < 1e-9);
  assert.ok(Math.abs(slices[2].endAngle - (-Math.PI / 2 + Math.PI * 2)) < 1e-9);
});

test("assetClassSlices tolerates an empty breakdown", () => {
  assert.deepEqual(assetClassSlices([]), []);
  assert.deepEqual(assetClassSlices(undefined), []);
});

test("selectedAssetClass toggles the same category", () => {
  assert.equal(selectedAssetClass(null, 2), 2);
  assert.equal(selectedAssetClass(2, 6), 6);
  assert.equal(selectedAssetClass(2, 2), null);
});

test("selectedAssetClassData ignores missing and empty categories", () => {
  assert.equal(selectedAssetClassData(classes, 2).name, "A 股");
  assert.equal(selectedAssetClassData(classes, 7), null);
  assert.equal(selectedAssetClassData(classes, 8), null);
  assert.equal(selectedAssetClassData(classes, null), null);
});

test("donutSlicePath draws a sector between outer and inner arcs", () => {
  const path = donutSlicePath(100, 100, 90, 60, 0, Math.PI / 2);
  assert.match(path, /^M 190 100 A 90 90 0 0 1 100 190 L 100 160 A 60 60 0 0 0 160 100 Z$/);
});

test("donutSlicePath draws a full ring without a zero-length arc", () => {
  const path = donutSlicePath(100, 100, 90, 60, 0, Math.PI * 2);
  assert.equal((path.match(/ A /g) || []).length, 4);
  assert.match(path, /Z$/);
  assert.ok(!path.includes("M 190 100 A 90 90 0 0 1 190 100"));
});
