import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

import {
  UP_DOWN_COLORS, applyUpDownColors, changeDirectionClass, directionClass, normalizeUpDownColors,
} from "./direction.mjs";

test("unknown or missing color preference falls back to red_up", () => {
  assert.equal(normalizeUpDownColors(), UP_DOWN_COLORS.redUp);
  assert.equal(normalizeUpDownColors(""), UP_DOWN_COLORS.redUp);
  assert.equal(normalizeUpDownColors("blue_up"), UP_DOWN_COLORS.redUp);
  assert.equal(normalizeUpDownColors("red_up"), UP_DOWN_COLORS.redUp);
  assert.equal(normalizeUpDownColors("green_up"), UP_DOWN_COLORS.greenUp);
});

test("direction classes separate rise and fall from zero", () => {
  assert.equal(directionClass(120), "rise");
  assert.equal(directionClass(-5), "fall");
  assert.equal(directionClass(0), "");
  assert.equal(directionClass(null), "");
  assert.equal(changeDirectionClass("up"), "rise");
  assert.equal(changeDirectionClass("down"), "fall");
  assert.equal(changeDirectionClass("even"), "");
  assert.equal(changeDirectionClass("none"), "");
});

test("root attribute is written with the normalized preference", () => {
  const root = { dataset: {} };
  applyUpDownColors(root, "green_up");
  assert.equal(root.dataset.upDownColors, "green_up");
  applyUpDownColors(root, "unexpected");
  assert.equal(root.dataset.upDownColors, "red_up");
});

test("style tokens map rise and fall to red/green for both conventions", () => {
  const css = readFileSync(new URL("./style.css", import.meta.url), "utf8");
  assert.match(css, /--rise:\s*var\(--red\);/);
  assert.match(css, /--fall:\s*var\(--green\);/);
  assert.match(css, /:root\[data-up-down-colors="green_up"\]\s*\{[^}]*--rise:\s*var\(--green\);[^}]*--fall:\s*var\(--red\);/);
  assert.match(css, /\.rise\s*\{\s*color:\s*var\(--rise\);\s*\}/);
  assert.match(css, /\.fall\s*\{\s*color:\s*var\(--fall\);\s*\}/);
  assert.match(css, /\.neg\s*\{\s*color:\s*var\(--red\);\s*\}/);
});
