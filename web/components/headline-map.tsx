"use client";

import { useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { num, raw } from "@/lib/format";
import type { Shape } from "@/lib/geo";
import { FAR, headlineText, inRegion, lead, NEAR, people, position, rankOf, ruleText, sigma, tone, type Headline, type HeadlineItem } from "@/lib/headline";
import { apostrophes, nm, translator, type Lang } from "@/lib/i18n";
import { day, type RegionDoc } from "@/lib/legal";
import { LineChart } from "./line-chart";
import { L } from "./nav";
import { RegionMap } from "./region-map";
import { Section } from "./ui";

const MAX_RADIUS = 40, LIMIT = 4;

/** Xarita, 10 ko'rsatkich va hudud profili. Tanlov manzilda saqlanadi: havolani ulashsa bo'ladi. */
export function HeadlineMap({ lang, map, years, items, regions, gini, decile, sources }: {
  lang: Lang; map: { shapes: Shape[]; width: number; height: number };
  regions: { id: number; name: string; label: string; slug: string }[];
} & Omit<Headline, "regions">) {
  const t = translator(lang), h = headlineText(lang);
  const search = useSearchParams();
  const [playing, setPlaying] = useState(false);
  const [circles, setCircles] = useState(true);
  const [docs, setDocs] = useState<{ id: number; list: RegionDoc[] } | null>(null);

  const set = (changes: Record<string, string | null>) => {
    const q = new URLSearchParams(window.location.search);
    for (const [k, v] of Object.entries(changes)) if (v != null) q.set(k, v); else q.delete(k);
    window.history.replaceState(null, "", `${window.location.pathname}${q.size ? `?${q}` : ""}`);
  };
  const item = items.find((x) => x.code === search.get("k")) ?? items[0]!;
  const asked = years.indexOf(Number(search.get("year")));
  const at = asked >= 0 ? asked : years.length - 1;
  const year = years[at]!;
  const comparing = search.get("c") != null;
  const chosen = comparing
    ? (search.get("c") ?? "").split(",").map((s) => regions.findIndex((x) => x.slug === s)).filter((i) => i >= 0).slice(0, LIMIT)
    : regions.flatMap((x, i) => (x.slug === search.get("region") ? [i] : []));
  const single = !comparing && chosen.length === 1 ? chosen[0]! : null;

  useEffect(() => {
    if (!playing) return;
    const next = setTimeout(() => {
      if (at >= years.length - 1) setPlaying(false); else set({ year: String(years[at + 1]) });
    }, 900);
    return () => clearTimeout(next);
  }, [playing, at, years]);

  const open = single == null ? null : regions[single]!.id;
  useEffect(() => {
    if (open == null) return;
    const stop = new AbortController();
    fetch(`/api/v1/regions/${open}/documents`, { signal: stop.signal }).then(async (res) => {
      if (res.ok) setDocs({ id: open, list: await res.json() as RegionDoc[] });
    }).catch(() => undefined);
    return () => stop.abort();
  }, [open]);

  // Bitta ko'rsatkichning bitta yildagi ko'rinishi: qiymatlar, respublika va ulardan kelib chiqqan hamma narsa.
  const look = (x: HeadlineItem, y = at) => {
    const row = x.values.map((v) => v[y] ?? null), nat = x.national[y] ?? null, less = x.orientation === "N", s = sigma(row);
    return {
      row, nat, less, s,
      show: (v: number | null | undefined) => num(v, lang, x.digits),
      lead: (i: number) => lead(row[i], nat, s, less),
      place: (i: number) => position(row[i], row, less),
      rank: (i: number) => rankOf(i, row, less),
      gap: (i: number) => diff(row[i], nat, x.digits),
    };
  };
  const diff = (a: number | null | undefined, b: number | null | undefined, digits: number) =>
    a == null || b == null ? "—" : `${a > b ? "+" : a < b ? "−" : ""}${num(Math.abs(a - b), lang, digits)}`;
  const now = look(item);
  const unit = nm(item.unit, lang), title = nm(item.name, lang);
  const count = now.row.filter((v) => v != null).length;
  const covered = years.filter((_, y) => item.values.some((v) => v[y] != null));
  const order = regions.map((_, i) => i).sort((a, b) => (now.rank(a) ?? 99) - (now.rank(b) ?? 99));
  const affected = regions.map((_, i) => item.people[i]![at] ?? null);
  const most = Math.max(0, ...affected.map((v) => v ?? 0));
  const total = affected.some((v) => v != null) ? affected.reduce<number>((a, v) => a + (v ?? 0), 0) : null;
  const before = (i: number) => (at > 0 ? diff(item.values[i]![at], item.values[i]![at - 1], item.digits) : "—");

  const pick = (i: number) => {
    const slug = regions[i]!.slug;
    if (!comparing) return set({ region: i === single ? null : slug });
    const slugs = chosen.map((c) => regions[c]!.slug);
    const next = slugs.includes(slug) ? slugs.filter((s) => s !== slug) : slugs.length < LIMIT ? [...slugs, slug] : slugs;
    set({ c: next.join(",") });
  };
  const bounds = now.nat != null && now.s > 0
    ? [-FAR, -NEAR, NEAR, FAR].map((k) => now.show(now.nat! + k * now.s * (now.less ? -1 : 1))) : null;

  // Har bir ko'rsatkich bo'yicha eng yaxshi va eng yomon hudud. Narx indeksida nisbat ma'nosiz, u solishtirilmaydi.
  const gaps = items.filter((x) => x.code !== "DM-014").flatMap((x) => {
    const v = look(x);
    const known = regions.map((_, i) => i).filter((i) => v.row[i] != null).sort((a, b) => v.rank(a)! - v.rank(b)!);
    const [best, worst] = [known[0], known.at(-1)];
    if (best == null || worst == null || known.length < 2) return [];
    const [lo, hi] = [Math.min(v.row[best]!, v.row[worst]!), Math.max(v.row[best]!, v.row[worst]!)];
    return lo > 0 ? [{ x, v, best, worst, ratio: hi / lo }] : [];
  }).sort((a, b) => b.ratio - a.ratio);
  const top = gaps[0];
  const used = sources.filter((s) => item.datasets.includes(s.dataset));

  const bars = (x: HeadlineItem, i: number) => {
    const v = look(x), p = v.place(i), mark = position(v.nat, v.row, v.less);
    return (
      <span className="place" role="img" aria-label={p == null ? t("noData") : `${num(p, lang, 0)} / 100`}>
        {p != null && <i data-tone={tone(v.lead(i))} style={{ width: `${Math.max(p, 1.5)}%` }} />}{mark != null && <b style={{ left: `${mark}%` }} />}
      </span>
    );
  };
  const weakest = single == null ? [] : items.map((x) => ({ x, v: look(x) })).filter(({ v }) => (v.lead(single) ?? 0) < 0)
    .sort((a, b) => a.v.lead(single)! - b.v.lead(single)!).slice(0, 3);

  return (
    <>
      <div className="explorer headline">
        <div className="picks" role="group" aria-label={h("title")}>
          {items.map((x) => <button key={x.code} type="button" aria-pressed={x === item} onClick={() => set({ k: x === items[0] ? null : x.code })}>{nm(x.name, lang)}</button>)}
        </div>
        <div className="filters">
          <div className="years">
            <button type="button" className="button" aria-pressed={playing} onClick={() => {
              if (!playing && at === years.length - 1) set({ year: String(covered[0] ?? years[0]) });
              setPlaying(!playing);
            }}>{playing ? t("pause") : t("play")}</button>
            <label className="field">{t("year")}: {year}
              <input type="range" min={years[0]} max={years.at(-1)} value={year} onChange={(e) => { setPlaying(false); set({ year: e.target.value }); }} /></label>
          </div>
          <button type="button" className="button" aria-pressed={comparing}
            onClick={() => set(comparing ? { c: null } : { c: chosen.map((i) => regions[i]!.slug).join(","), region: null })}>{comparing ? h("compareOff") : h("compareMode")}</button>
        </div>
        <div className="explorer-body">
          <section className="section">
            <h2>{title}, {year}</h2>
            <p className="note">{h("national")}: <b>{now.show(now.nat)}</b>. {t("unit")}: {unit}. {now.less ? h("less") : h("more")}.{total != null && <> {h("affected")}: <b>{people(total, lang)}</b>.</>}</p>
            {count === 0 && <p className="warn">{t("noData")}. {h("dataFrom")}: {covered[0]}–{covered.at(-1)}.</p>}
            <RegionMap {...map} label={`${title}, ${year}`} picked={chosen.map((i) => regions[i]!.id)} onPick={(id) => pick(regions.findIndex((x) => x.id === id))}
              areas={regions.map((x, i) => ({ id: x.id, name: x.name, label: x.label, text: now.row[i] == null ? "—" : now.show(now.row[i]), tone: tone(now.lead(i)) }))}
              circles={circles && most > 0 ? Object.fromEntries(regions.map((x, i) => [x.id, MAX_RADIUS * Math.sqrt((affected[i] ?? 0) / most)])) : undefined}
              details={(id) => {
                const i = regions.findIndex((x) => x.id === id);
                return (
                  <><b>{regions[i]!.name}</b>, {year}
                    {now.row[i] == null ? <div>{t("noData")}</div> : <>
                      <div><b>{now.show(now.row[i])}</b> {unit}</div><div>{h("away")}: {now.gap(i)}</div><div>{t("rank")}: {now.rank(i)} / {count}</div>
                      <div>{h("affected")}: {people(affected[i], lang)}</div><div>{h("change")}: {before(i)}</div><div>{t("source")}: SIAT {item.datasets.join(", ")}</div></>}
                  </>
                );
              }} />
            <div className="map-key">
              {bounds && (
                <div className="scale diverging" role="img" aria-label={h("colourKey")}>
                  {(["W2", "W1", "M", "B1", "B2"] as const).map((k, i) => <span key={k}><i data-tone={k} />{bounds[i]}</span>)}
                  <span className="ends"><span>{h("worse")}</span><span>{h("better")}</span></span>
                </div>
              )}
              <label className="check"><input type="checkbox" checked={circles} onChange={(e) => setCircles(e.target.checked)} />{h("circles")}</label>
              <p>{h("colourKey")}.{circles && count > 0 && <> {most > 0 ? `${h("circleKey")}: ${people(most, lang)}.` : h("noCircle")}</>}</p>
            </div>
            <details className="as-table"><summary>{t("table")}</summary>
              <div className="scroll"><table>
                <thead><tr><th>{t("region")}</th><th className="n">{t("value")}, {unit}</th><th className="n">{h("away")}</th><th className="n">{t("rank")}</th><th className="n">{h("affected")}</th><th className="n">{h("change")}</th></tr></thead>
                <tbody>{order.map((i) => <tr key={regions[i]!.id}><th scope="row">{regions[i]!.label}</th><td className="n">{now.show(now.row[i])}</td><td className="n">{now.gap(i)}</td><td className="n">{now.rank(i) ?? "—"}</td><td className="n">{num(affected[i], lang, 0)}</td><td className="n">{before(i)}</td></tr>)}</tbody>
              </table></div></details>
            <details className="as-table"><summary>{h("how")}</summary>
              <p>{h("raw")} {item.code === "RI-005" && h("n_internet")}</p>
              <p>{h("affected")}: {h(ruleText(item))}</p>
              <ul className="sources">{used.map((s) => <li key={s.dataset}><a href={s.url} rel="noreferrer">SIAT {s.dataset}</a>: <span lang="uz">{apostrophes(s.name)}</span>, {h("fetched")} {day(s.fetched)}, {h("key")} <span className="mono" title={s.sha256}>{s.sha256.slice(0, 12)}</span></li>)}</ul>
            </details>
          </section>

          {chosen.length === 0 || comparing && chosen.length < 2 ? (
            <section className="section">
              <h2>{t("ranking")}</h2>
              <p className="note">{comparing ? h("compareHint") : t("pickRegion")}</p>
              <ol className="ranks">{order.map((i) => (
                <li key={regions[i]!.id}><button type="button" aria-pressed={chosen.includes(i)} onClick={() => pick(i)}>
                  <span className="n">{now.rank(i) ?? "—"}</span><span>{regions[i]!.label}</span><b className="n">{now.show(now.row[i])}</b>
                  <i aria-hidden="true"><i data-tone={tone(now.lead(i))} style={{ width: `${(Math.abs(now.row[i] ?? 0) / Math.max(...now.row.map((v) => v ?? 0), 1e-9)) * 100}%` }} /></i>
                </button></li>
              ))}</ol>
            </section>
          ) : (
            <section className="section" aria-live="polite">
              <header className="picked"><h2>{single != null ? regions[single]!.name : t("compareTitle")}, {year}</h2>
                <button type="button" className="button" onClick={() => set(single != null ? { region: null } : { c: "" })}>{t("backToRanking")}</button></header>
              <h3>{h("profile")}</h3>
              <ul className="profile">{items.map((x) => {
                const v = look(x);
                return (
                  <li key={x.code}><button type="button" aria-pressed={x === item} onClick={() => set({ k: x.code })}>{nm(x.name, lang)} <small>{nm(x.unit, lang)}</small></button>
                    {chosen.map((i) => <div key={i}>{single == null && <span className="who-is">{regions[i]!.label}</span>}{bars(x, i)}<b className="n">{v.show(v.row[i])}</b></div>)}
                  </li>
                );
              })}</ul>
              <p className="quiet">{h("barKey")}</p>
              {single != null && (
                <>
                  <h3>{h("weakest")}</h3>
                  {weakest.length ? <ol className="brief">{weakest.map(({ x, v }) => <li key={x.code}>{nm(x.name, lang)}: <b>{v.show(v.row[single])}</b> ({h("national").toLowerCase()}: {v.show(v.nat)})</li>)}</ol> : <p>{h("noWeak")}</p>}
                  <h3>{h("documents")}</h3>
                  {docs?.id === open && <ul className="brief">{docs.list.slice(0, 4).map((d) => (
                    <li key={d.id}><a href={`https://lex.uz/uz/docs/${d.lex_id}`} rel="noreferrer">{apostrophes(d.number)}</a>, {day(d.adopted)}: <span lang="uz">{apostrophes(d.title)}</span> <span className="quiet">{d.tasks} {h("tasks")}{d.next_deadline && `, ${h("deadline")} ${day(d.next_deadline)}`}</span></li>
                  ))}</ul>}
                  <p><L href={`/${lang}/regions/${regions[single]!.slug}`}>{t("openRegion")}</L></p>
                </>
              )}
            </section>
          )}
        </div>
      </div>

      <div className="halves">
        <Section title={`${h("biggest")}, ${year}`}>
          {top ? <>
            <p>{nm(top.x.name, lang)}: {inRegion(regions[top.best]!.name, lang)} <b>{top.v.show(top.v.row[top.best])}</b>, {inRegion(regions[top.worst]!.name, lang)} <b>{top.v.show(top.v.row[top.worst])}</b> {nm(top.x.unit, lang)}. {t("gap")}: <b>{num(top.ratio, lang, 1)}</b> {h("times")}.</p>
            <div className="scroll"><table>
              <thead><tr><th>{h("indicator")}</th><th>{h("bestRegion")}</th><th>{h("worstRegion")}</th><th className="n">{h("ratio")}</th></tr></thead>
              <tbody>{gaps.map((g) => <tr key={g.x.code}><th scope="row">{nm(g.x.name, lang)}</th><td>{regions[g.best]!.label}</td><td>{regions[g.worst]!.label}</td><td className="n">{num(g.ratio, lang, 1)}</td></tr>)}</tbody>
            </table></div></> : <p className="empty">{t("noData")}</p>}
        </Section>
        <GiniCard lang={lang} years={years} gini={gini} decile={decile} at={at} />
      </div>
    </>
  );
}

/** Daromadlar tengsizligi: faqat respublika darajasida e'lon qilinadi, shuning uchun xaritada yo'q. */
export function GiniCard({ lang, years, gini, decile, at }: { lang: Lang; at: number } & Pick<Headline, "years" | "gini" | "decile">) {
  const h = headlineText(lang);
  const first = gini.findIndex((v) => v != null);
  if (first < 0) return null;
  const last = gini[at] != null ? at : gini.findLastIndex((v) => v != null);
  return (
    <Section title={`${h("giniTitle")}, ${years[last]}`} note={h("giniNote")}>
      <dl className="stats">
        <div><dt>{h("gini")}</dt><dd>{num(gini[last], lang, 3)}<small>{h("giniHelp")}</small></dd></div>
        <div><dt>{h("decile")}</dt><dd>{raw(decile[last], lang)}<small>{h("times")}</small></dd></div>
      </dl>
      <LineChart lang={lang} title={h("gini")} years={years.slice(first)} digits={3} height={200} mark={years[last]} series={[{ name: h("gini"), slot: 1, values: gini.slice(first) }]} />
    </Section>
  );
}
