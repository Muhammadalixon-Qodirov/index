import assert from "node:assert/strict";
import test from "node:test";
import { lead, people, position, rankOf, sigma, tone } from "./headline.ts";

test("rang respublikadan farqni yo'nalganlikka qarab ko'rsatadi", () => {
  const row = [2, 4, 6, 8, null], s = sigma(row);
  assert.equal(s, Math.sqrt(5));
  assert.equal(tone(lead(8, 5, s, false)), "B2");
  assert.equal(tone(lead(8, 5, s, true)), "W2");
  assert.equal(tone(lead(6, 5, s, true)), "W1");
  assert.equal(tone(lead(5.1, 5, s, false)), "M");
  assert.equal(tone(lead(null, 5, s, false)), 0);
  assert.equal(tone(lead(5, null, s, false)), 0);
});

test("kam bo'lgani yaxshi ko'rsatkichda eng past qiymat birinchi o'rin va 100 ball", () => {
  const row = [5, 3, 3, 9, null];
  assert.deepEqual(row.map((_, i) => rankOf(i, row, true)), [3, 1, 1, 4, null]);
  assert.equal(position(3, row, true), 100);
  assert.equal(position(9, row, true), 0);
  assert.equal(position(null, row, true), null);
});

test("kishi soni qisqa yoziladi", () => {
  assert.equal(people(812, "uz"), "812");
  assert.equal(people(45_600, "uz"), "46 ming");
  assert.equal(people(999_600, "uz"), "1,0 mln");
  assert.equal(people(null, "uz"), "—");
});
