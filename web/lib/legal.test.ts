import assert from "node:assert/strict";
import { test } from "node:test";
import { day, lexUrl, summary, timing, today, type Doc, type Task } from "./legal.ts";

const doc: Doc = { id: 1, lex_id: -8263817, kind: "decree", number: "PF-1", title: "t", adopted: "2026-11-02", effective: null, revision: 1 };
const task = (x: Partial<Task>): Task => ({
  id: 1, clause: "3", paragraph_lex_id: -9, context: "", text: "", details: [], deadline: null, deadline_text: null, deadline_kind: null,
  funding: null, direction: null, all_regions: false, regions: [], executors: [], ...x,
});
const names = { direction: (c: string) => `dir ${c}`, region: (s: number) => `reg ${s}` };

test("muddat holati", () => {
  assert.equal(timing(null, "2026-12-19"), "none");
  assert.equal(timing("2026-12-18", "2026-12-19"), "past");
  assert.equal(timing("2026-12-19", "2026-12-19"), "soon");
  assert.equal(timing("2027-01-18", "2026-12-19"), "soon");
  assert.equal(timing("2027-01-19", "2026-12-19"), "later");
});

test("sana Toshkent vaqti bo'yicha", () => {
  assert.equal(today(new Date("2026-12-18T20:00:00Z")), "2026-12-19");
  assert.equal(day("2026-12-09T10:00:00Z"), "09.12.2026");
  assert.equal(day(null), "—");
});

test("band havolasi", () => assert.equal(lexUrl(-5, -9), "https://lex.uz/uz/docs/-5#-9"));

test("qisqacha mazmun faqat ajratilgan ma'lumotdan yig'iladi", () => {
  const tasks = [
    task({ own: true, deadline: "2026-12-01", executors: [{ code: "a", lead: true, name: { uz: "A vazirligi", ru: "Минист А", en: null } as never }] }),
    task({ clause: "7", deadline: "2027-03-01", direction: "MB", regions: [1733], funding: "Davlat budjeti" }),
  ];
  const own = summary("uz", { doc, total: 5, tasks, personal: true, now: "2026-12-19", names });
  assert.ok(own.some((l) => l.includes("5 ta topshiriq") && l.includes("2 ta") && l.includes("1 ta")));
  assert.ok(own.some((l) => l.includes("01.03.2027") && l.includes("7-band")));
  assert.ok(!own.some((l) => l.includes("reg 1733")));
  const ru = summary("ru", { doc, total: 5, tasks, personal: false, now: "2026-12-19", names });
  assert.ok(ru.some((l) => l.includes("Минист А")) && ru.some((l) => l.includes("reg 1733")) && ru.some((l) => l.includes("dir MB")));
  const bare = summary("en", { doc, total: 0, tasks: [], personal: false, now: "2026-12-19", names });
  assert.equal(bare.length, 2);
});
