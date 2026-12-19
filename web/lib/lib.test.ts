import assert from "node:assert/strict";
import test from "node:test";
import { matches, unit } from "./content.ts";
import { num, raw, signed } from "./format.ts";
import { apostrophes, nm } from "./i18n.ts";
import { decimals, median, spread, step, ticks } from "./scale.ts";

test("sonlar tilga mos yoziladi", () => {
  assert.equal(num(69.84, "uz", 2), "69,84");
  assert.equal(num(69.84, "en", 2), "69.84");
  assert.equal(num(null, "uz"), "—");
  assert.equal(signed(-1.26, "uz"), "−1,3");
  assert.equal(signed(0.01, "uz"), "0,0");
  assert.equal(raw(0.1234, "en"), "0.123");
  assert.equal(raw(17859, "en"), "17,859");
});

test("rang pog'onasi chegaralari", () => {
  assert.deepEqual([null, 0, 19.9, 20, 45, 70, 100].map(step), [0, 1, 1, 2, 4, 7, 7]);
  assert.deepEqual([[62.5, 65], [0, 10], [0.005, 0.01]].map(decimals), [1, 0, 3]);
});

test("o'q belgilari qiymatlarni to'liq qamraydi", () => {
  for (const [a, b] of [[34.2, 61], [0, 0.31], [-3, 8], [5, 5], [1200, 98000]] as const) {
    const t = ticks(a, b);
    assert.ok(t[0]! <= a && t.at(-1)! >= b && t.length >= 3 && t.length <= 8, `${a}–${b}: ${t}`);
  }
});

test("belgilar oralig'i va chegarasi", () => {
  const out = spread([50, 50.2, 50.1, 99, 99.5], 5, 0, 100);
  const s = [...out].sort((a, b) => a - b);
  s.slice(1).forEach((x, i) => assert.ok(x - s[i]! >= 5 - 1e-9));
  assert.ok(Math.max(...out) <= 100);
  assert.ok(out[0]! < out[2]! && out[2]! < out[1]!);
});

test("nomlar", () => {
  assert.equal(apostrophes("Qoraqalpog'iston ma'lumoti"), "Qoraqalpog‘iston ma’lumoti");
  assert.equal(nm({ uz: "Buxoro", ru: null, en: "Bukhara" }, "ru"), "Buxoro");
  assert.equal(median([3, 1, 2, 10]), 2.5);
});

test("birlik va qidiruv", () => {
  assert.equal(unit("📍 NUQTALI", "uz"), null);
  assert.equal(unit("ming so‘m", "ru"), "тыс. сумов");
  assert.equal(unit("ming so'm", "uz"), "ming so‘m");
  assert.ok(matches("goza tuman", "G‘oʻzaʼ tumani"));
  assert.ok(!matches("buxoro", "Navoiy viloyati"));
});
