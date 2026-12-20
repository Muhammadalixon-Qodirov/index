import assert from "node:assert/strict";
import test from "node:test";
import { fromStore, HISTORY, lastQuery, numeric, sourceHref, toStore, type Answer, type Turn } from "./ask.ts";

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

test("tarixda oxirgi 10 savol, yopiq bo'lim javobisiz", () => {
  const turn = (i: number, a?: Answer): Turn => ({ id: `${i}`, chat: "a", at: i, question: `savol ${i}`, answer: a });
  const many = Array.from({ length: 14 }, (_, i) => turn(i, answer("value")));
  assert.deepEqual(toStore(many).map((x) => x.at), [4, 5, 6, 7, 8, 9, 10, 11, 12, 13]);
  assert.equal(toStore([turn(1), turn(2, answer("forecast")), turn(3, { ...answer("region"), tools: ["risk_zones"] })]).length, 0);
  assert.equal(fromStore(JSON.stringify(many)).length, HISTORY);
  for (const bad of [null, "{", "{}", '[{"id":1}]', '[null]', '[{"id":"1","chat":"a","at":1,"question":"x","answer":{"text":"x"}}]']) assert.deepEqual(fromStore(bad), []);
});
