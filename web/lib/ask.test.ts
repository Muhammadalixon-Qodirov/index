import assert from "node:assert/strict";
import test from "node:test";
import { lastQuery, numeric, sourceHref, type Answer } from "./ask.ts";

const answer = (topic: string): Answer => ({ status: "answered", text: [], sources: [], query: { topic }, by: "rules" });

test("davomiy savol oxirgi tushunilgan savolga bog'lanadi", () => {
  assert.equal(lastQuery([]), undefined);
  assert.equal(lastQuery([answer("weak"), answer("none"), undefined])?.topic, "weak");
  assert.equal(lastQuery([answer("weak"), answer("value")])?.topic, "value");
});

test("manba havolasi", () => {
  assert.deepEqual(sourceHref("ru", "/regions/xorazm"), { href: "/ru/regions/xorazm", external: false });
  assert.deepEqual(sourceHref("uz", "/"), { href: "/uz", external: false });
  assert.equal(sourceHref("uz", "https://lex.uz/uz/docs/-1")?.external, true);
  for (const bad of [undefined, "javascript:alert(1)", "//evil.uz", "http://lex.uz"]) assert.equal(sourceHref("uz", bad), null);
});

test("sonli ustun", () => {
  const rows = [["1", "Navoiy", "+3,1"], ["2", "Buxoro", "−0,4"]];
  assert.deepEqual([0, 1, 2].map((i) => numeric(rows, i)), [true, false, true]);
});
