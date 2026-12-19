"use client";

import { useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import type { Cluster, IndicatorResult } from "@/lib/api";
import { num, raw, signed } from "@/lib/format";
import type { Shape } from "@/lib/geo";
import { translator, type Lang } from "@/lib/i18n";
import { mean, step } from "@/lib/scale";
import { LineChart } from "./line-chart";
import { L } from "./nav";
import { RegionMap } from "./region-map";
import { Chip, Delta, ScoreLegend, Tier } from "./ui";

/** [hudud][yil] */
type Grid = (number | null)[][];
interface Item { code: string; direction: string; name: string; unit: string | null; orientation: "P" | "N" | "U" }
interface Loaded { code: string; values: Grid; scores: Grid; imputed: boolean[][] }

const key = (v: number | null) => v ?? -Infinity;

/** Xarita, yil surgichi va yonida reyting yoki tanlangan hudud. Tanlov manzilda saqlanadi: havolani ulashsa bo'ladi. */
export function Explorer({ lang, full, years, map, regions, clusters, directions, scores, indicators }: {
  lang: Lang; full: boolean; years: number[]; map: { shapes: Shape[]; width: number; height: number };
  regions: { id: number; name: string; label: string; slug: string }[]; clusters: (Cluster | null)[][];
  directions: { code: string; name: string }[]; scores: Record<string, Grid>; indicators: Item[];
}) {
  const t = translator(lang);
  const search = useSearchParams();
  const [loaded, setLoaded] = useState<Loaded | null>(null);
  const [failed, setFailed] = useState("");
  const [playing, setPlaying] = useState(false);

  const set = (changes: Record<string, string | null>) => {
    const q = new URLSearchParams(window.location.search);
    for (const [k, v] of Object.entries(changes)) if (v) q.set(k, v); else q.delete(k);
    window.history.replaceState(null, "", `${window.location.pathname}${q.size ? `?${q}` : ""}`);
  };
  const item = indicators.find((i) => i.code === search.get("m"));
  const asked = item?.direction ?? search.get("m") ?? "";
  const code = directions.some((d) => d.code === asked) ? asked : "HITHI";
  const at = years.includes(Number(search.get("year"))) ? years.indexOf(Number(search.get("year"))) : years.length - 1;
  const year = years[at]!;
  const r = regions.findIndex((x) => x.slug === search.get("region"));

  const wanted = item?.code;
  useEffect(() => {
    if (!wanted) return;
    const stop = new AbortController();
    setFailed("");
    fetch(`/api/v1/results/indicators/${wanted}`, { signal: stop.signal }).then(async (res) => {
      if (!res.ok) throw new Error(String(res.status));
      const { data } = await res.json() as { data: IndicatorResult };
      const cells = regions.map((x) => years.map((y) => data.regions.find((g) => g.soato === x.id)?.series.find((p) => p.year === y)));
      setLoaded({ code: wanted, values: cells.map((c) => c.map((p) => p?.value ?? null)), scores: cells.map((c) => c.map((p) => p?.score ?? null)), imputed: cells.map((c) => c.map((p) => p?.imputed ?? false)) });
    }).catch(() => { if (!stop.signal.aborted) setFailed(wanted); });
    return () => stop.abort();
    // regions va years sahifa davomida o'zgarmaydi
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [wanted]);

  useEffect(() => {
    if (!playing) return;
    const next = setTimeout(() => {
      if (at >= years.length - 1) setPlaying(false); else set({ year: String(years[at + 1]) });
    }, 900);
    return () => clearTimeout(next);
  }, [playing, at, years]);

  const ready = item ? loaded?.code === item.code ? loaded : null : undefined;
  const blank: Grid = regions.map(() => years.map(() => null));
  const values = item ? ready?.values ?? blank : scores[code]!;
  const tones = item ? ready?.scores ?? blank : scores[code]!;
  const title = item?.name ?? directions.find((d) => d.code === code)?.name ?? t("hithi");
  const unit = item?.unit;
  const show = (i: number, y = at) => (item ? raw(values[i]![y], lang) + (ready?.imputed[i]![y] ? "*" : "") : num(values[i]![y], lang));
  // Tartib: eng yaxshi holat birinchi. Teng qiymatlar bir xil o'rin oladi.
  const merit = regions.map((_, i) => {
    const v = item?.orientation === "U" ? tones[i]![at]! : values[i]![at]!;
    return v == null ? null : item?.orientation === "N" ? -v : v;
  });
  const rank = (i: number) => (merit[i] == null ? null : 1 + merit.filter((m) => m != null && m > merit[i]!).length);
  const order = regions.map((_, i) => i).sort((a, b) => key(merit[b]!) - key(merit[a]!));
  const average = (y: number) => {
    const known = values.map((v) => v[y]!).filter((v): v is number => v != null);
    return known.length ? mean(known) : null;
  };
  const avg = average(at);
  const known = values.filter((v) => v[at] != null).length;
  const top = Math.max(...values.map((v) => Math.abs(v[at] ?? 0)), 1e-9);
  const pick = (i: number) => set({ region: i === r ? null : regions[i]!.slug });
  const away = (i: number) => {
    const v = values[i]![at];
    if (v == null || avg == null) return "—";
    return item ? `${v >= avg ? "+" : "−"}${raw(Math.abs(v - avg), lang)}` : signed(v - avg, lang);
  };

  return (
    <div className="explorer">
      <div className="filters">
        <label className="field">{t("direction")}
          <select value={code} onChange={(e) => set({ m: e.target.value === "HITHI" ? null : e.target.value })}>
            <option value="HITHI">{t("allDirections")}</option>
            {directions.map((d) => <option key={d.code} value={d.code}>{d.name}</option>)}
          </select></label>
        {full && (
          <label className="field grow">{t("what")}
            <select value={item?.code ?? ""} onChange={(e) => set({ m: e.target.value || (code === "HITHI" ? null : code) })}>
              <option value="">{code === "HITHI" ? t("hithi") : t("wholeDirection")}</option>
              {directions.filter((d) => code === "HITHI" || d.code === code).map((d) => (
                <optgroup key={d.code} label={d.name}>{indicators.filter((i) => i.direction === d.code).map((i) => <option key={i.code} value={i.code}>{i.name}</option>)}</optgroup>
              ))}
            </select></label>
        )}
        {full && (
          <div className="years">
            <button type="button" className="button" aria-pressed={playing} onClick={() => {
              if (!playing && at === years.length - 1) set({ year: String(years[0]) });
              setPlaying(!playing);
            }}>{playing ? t("pause") : t("play")}</button>
            <label className="field">{t("year")}: {year}
              <input type="range" min={years[0]} max={years.at(-1)} value={year} onChange={(e) => { setPlaying(false); set({ year: e.target.value }); }} /></label>
          </div>
        )}
      </div>
      <div className="explorer-body">
        <section className="section">
          <h2>{title}, {year}</h2>
          <p className="note">{unit && <>{t("unit")}: {unit}. </>}{item ? `${t(item.orientation)[0]!.toUpperCase()}${t(item.orientation).slice(1)}.` : t("hithiHelp")}</p>
          {failed === wanted && wanted && <p className="warn" role="alert">{t("loadFailed")}</p>}
          {known > 0 && known < regions.length && <p className="warn">{t("partial")}: {known} / {regions.length}</p>}
          <div data-busy={ready === null && failed !== wanted}>
            <RegionMap {...map} label={`${title}, ${year}`} picked={r < 0 ? null : regions[r]!.id}
              onPick={(id) => pick(regions.findIndex((x) => x.id === id))}
              areas={regions.map((x, i) => ({ id: x.id, name: x.name, label: x.label, text: show(i), tone: step(tones[i]![at]) }))}
              details={(id) => {
                const i = regions.findIndex((x) => x.id === id);
                return <><b>{regions[i]!.name}</b><div>{title}: <b>{show(i)}</b> {unit}</div><div>{t("rank")}: {rank(i) ?? "—"} / {known}</div><div>{t("vsMean")}: {away(i)}</div></>;
              }} />
          </div>
          <div className="map-key"><ScoreLegend t={t} lang={lang} /><p>{item ? t("colourRaw") : t("colourScore")}{ready?.imputed.some((x) => x[at]) && <> {t("imputedMark")}.</>}</p></div>
        </section>

        {r < 0 ? (
          <section className="section">
            <h2>{t("ranking")}</h2>
            <p className="note">{t("pickRegion")}</p>
            <ol className="ranks">{order.map((i) => (
              <li key={regions[i]!.id}><button type="button" onClick={() => pick(i)}>
                <span className="n">{rank(i) ?? "—"}</span><span>{regions[i]!.label}</span><b className="n">{show(i)}</b>
                <i aria-hidden="true"><i data-tone={step(tones[i]![at])} style={{ width: `${(Math.abs(values[i]![at] ?? 0) / top) * 100}%` }} /></i>
              </button></li>
            ))}</ol>
          </section>
        ) : (
          <section className="section" aria-live="polite">
            <header className="picked"><h2>{regions[r]!.name}</h2><button type="button" className="button" onClick={() => pick(r)}>{t("backToRanking")}</button></header>
            <dl className="stats">
              <div><dt>{item ? t("value") : t("score")}</dt><dd>{show(r)}<small>{item ? unit : "/ 100"}</small></dd></div>
              <div><dt>{t("rank")}</dt><dd>{rank(r) ?? "—"}<small>/ {known}</small></dd></div>
              <div><dt>{t("vsMean")}</dt><dd>{away(r)}<small>{!item && clusters[r]![at] && <><Tier c={clusters[r]![at]!} t={t} /> {t(clusters[r]![at]!)}</>}</small></dd></div>
            </dl>
            <h3>{title}</h3>
            {values[r]!.some((v) => v != null) && (
              <LineChart lang={lang} title={`${regions[r]!.name}: ${title}`} years={years} mark={year} height={190} digits={item && top < 10 ? 2 : 1}
                series={[{ name: regions[r]!.label, slot: 1, values: values[r]! }, { name: t("nationalMean"), slot: "mute", values: years.map((_, y) => average(y)) }]} />
            )}
            <h3>{t("directionScores")}, {year}</h3>
            <ul className="ranks">{directions.map((d) => {
              const v = scores[d.code]![r]![at];
              return (
                <li key={d.code}><button type="button" aria-pressed={d.code === code} onClick={() => set({ m: d.code })}>
                  <span>{d.name}</span><span className="n">{at > 0 && v != null && scores[d.code]![r]![at - 1] != null && <Delta v={v - scores[d.code]![r]![at - 1]!} lang={lang} />}</span><Chip v={v} lang={lang} />
                </button></li>
              );
            })}</ul>
            <p><L href={`/${lang}/regions/${regions[r]!.slug}`}>{t("openRegion")}</L></p>
          </section>
        )}
      </div>
    </div>
  );
}
