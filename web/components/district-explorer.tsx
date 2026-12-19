"use client";

import { useSearchParams } from "next/navigation";
import { useEffect, useMemo, useState } from "react";
import type { DistrictSeries } from "@/lib/api";
import { raw } from "@/lib/format";
import { shapes, type Feature } from "@/lib/geo";
import { translator, type Lang } from "@/lib/i18n";
import { median, sevenths } from "@/lib/scale";
import { DistrictMap, PLANE } from "./district-map";
import { LineChart } from "./line-chart";
import { L } from "./nav";

interface Metric { code: string; name: string; unit: string | null; less: boolean; first: number; last: number }
interface Boundaries { features: Feature[]; regions: Feature[]; points: { id: number; geometry: { coordinates: number[] } }[] }
/** Tuman kodi → qiymat */
type Values = Record<number, number>;

const load = async <T,>(path: string, signal: AbortSignal): Promise<T> => {
  const res = await fetch(path, { signal });
  if (!res.ok) throw new Error(`${res.status} ${path}`);
  return res.json() as Promise<T>;
};
/** "Asaka tumani" → "Asaka": xarita yorlig'i uchun; shahar shaharligicha qoladi. */
const brief = (name: string) => name.replace(/ (tumani|район|district)$/i, "").replace(/ (shahri|city)$/i, (m) => (m.trim() === "shahri" ? " sh." : " city")).replace(/^Город /, "г. ");

/** Tumanlar xaritasi: respublika → viloyat → tuman. Tanlov manzilda saqlanadi, havolani ulashsa bo'ladi. */
export function DistrictExplorer({ lang, metrics, regions, districts }: {
  lang: Lang; metrics: Metric[]; regions: { id: number; name: string; label: string; slug: string }[];
  districts: { id: number; region: number; name: string }[];
}) {
  const t = translator(lang);
  const search = useSearchParams();
  const [geo, setGeo] = useState<Boundaries | null>(null);
  const [cache, setCache] = useState<Record<string, Values>>({});
  const [detail, setDetail] = useState<DistrictSeries | null>(null);
  const [failed, setFailed] = useState<"map" | "values" | null>(null);
  const [playing, setPlaying] = useState(false);

  const set = (changes: Record<string, string | null>) => {
    const q = new URLSearchParams(window.location.search);
    for (const [k, v] of Object.entries(changes)) if (v) q.set(k, v); else q.delete(k);
    window.history.replaceState(null, "", `${window.location.pathname}?${q}`);
  };
  const metric = metrics.find((m) => m.code === search.get("metric")) ?? metrics[0]!;
  const asked = Number(search.get("year"));
  const year = asked ? Math.min(metric.last, Math.max(metric.first, asked)) : metric.last;
  const region = regions.find((r) => r.slug === search.get("region"));
  const district = region && districts.find((d) => d.id === Number(search.get("district")) && d.region === region.id);
  const years = Array.from({ length: metric.last - metric.first + 1 }, (_, i) => metric.first + i);

  useEffect(() => {
    const stop = new AbortController();
    load<Boundaries>("/geo/districts.json", stop.signal).then(setGeo).catch(() => { if (!stop.signal.aborted) setFailed("map"); });
    return () => stop.abort();
  }, []);

  // Avval ko'rinib turgan yil, keyin qolganlari: surgich va "yillar bo'ylab" kutmasdan ishlaydi.
  const key = `${metric.code}:${year}`;
  const missing = cache[key] ? years.map((y) => `${metric.code}:${y}`).find((k) => !cache[k]) : key;
  useEffect(() => {
    if (!missing) return;
    const stop = new AbortController();
    const [code, y] = missing.split(":");
    load<{ values: { code: number; value: number }[] }>(`/api/v1/districts/values?metric=${code}&year=${y}`, stop.signal)
      .then(({ values }) => { setFailed((f) => (f === "values" ? null : f)); setCache((c) => ({ ...c, [missing]: Object.fromEntries(values.map((v) => [v.code, v.value])) })); })
      .catch(() => { if (!stop.signal.aborted) setFailed("values"); });
    return () => stop.abort();
  }, [missing]);

  const chosen = district?.id;
  useEffect(() => {
    if (!chosen) return;
    const stop = new AbortController();
    load<DistrictSeries>(`/api/v1/districts/${chosen}`, stop.signal).then(setDetail).catch(() => {});
    return () => stop.abort();
  }, [chosen]);

  useEffect(() => {
    if (!playing || !cache[key]) return;
    const next = setTimeout(() => { if (year >= metric.last) setPlaying(false); else set({ year: String(year + 1) }); }, 900);
    return () => clearTimeout(next);
  }, [playing, year, metric, cache, key]);

  const drawn = useMemo(() => {
    if (!geo) return null;
    // Bitta proyeksiya: viloyat chiziqlari tumanlar bilan ustma-ust tushadi.
    const points = geo.points.map((p): Feature => ({ id: p.id, geometry: { type: "Polygon", coordinates: [[p.geometry.coordinates]] } }));
    const all = shapes([...geo.regions, ...geo.features, ...points], PLANE);
    return { height: all.height, outlines: all.shapes.slice(0, geo.regions.length), shapes: all.shapes.slice(geo.regions.length) };
  }, [geo]);

  const values = cache[key];
  const places = useMemo(() => {
    const tones = sevenths(districts.map((d) => values?.[d.id]), metric.less);
    return districts.map((d, i) => ({ ...d, label: brief(d.name), text: raw(values?.[d.id], lang), tone: tones[i]! }));
  }, [districts, values, metric.less, lang]);

  type Row = (typeof places)[number];
  const ranked = (rows: Row[]) => {
    const known = rows.filter((d) => values?.[d.id] != null);
    const merit = (d: Row) => (metric.less ? -1 : 1) * values![d.id]!;
    known.sort((a, b) => merit(b) - merit(a) || a.name.localeCompare(b.name));
    const at = new Map<number, number>();
    known.forEach((d, i) => at.set(d.id, i && merit(known[i - 1]!) === merit(d) ? at.get(known[i - 1]!.id)! : i + 1));
    return { rows: [...known, ...rows.filter((d) => values?.[d.id] == null)], at, known: known.length };
  };
  const country = ranked(places);
  const local = region ? ranked(places.filter((d) => d.region === region.id)) : country;
  const top = Math.max(1e-9, ...local.rows.map((d) => values?.[d.id] ?? 0));
  const mid = (y: number) => { const v = Object.values(cache[`${metric.code}:${y}`] ?? {}); return v.length ? median(v) : null; };
  const regionOf = (id: number) => regions.find((r) => r.id === id)!;
  const title = `${metric.name}, ${year}`;
  const own = detail?.code === chosen ? detail : null;
  const open = (d: Row) => set({ region: regionOf(d.region).slug, district: d.id === chosen ? null : String(d.id) });

  return (
    <div className="explorer">
      <div className="filters">
        <label className="field grow">{t("what")}
          <select value={metric.code} onChange={(e) => set({ metric: e.target.value })}>{metrics.map((m) => <option key={m.code} value={m.code}>{m.name}</option>)}</select></label>
        <label className="field">{t("region")}
          <select value={region?.slug ?? ""} onChange={(e) => set({ region: e.target.value || null, district: null })}>
            <option value="">{t("allRegions")}</option>{regions.map((r) => <option key={r.slug} value={r.slug}>{r.name}</option>)}
          </select></label>
        <div className="years">
          <button type="button" className="button" aria-pressed={playing} onClick={() => {
            if (!playing && year === metric.last) set({ year: String(metric.first) });
            setPlaying(!playing);
          }}>{playing ? t("pause") : t("play")}</button>
          <label className="field">{t("year")}: {year}
            <input type="range" min={metric.first} max={metric.last} value={year} onChange={(e) => { setPlaying(false); set({ year: e.target.value }); }} /></label>
        </div>
      </div>
      <div className="explorer-body">
        <section className="section">
          <header className="picked"><h2>{region ? `${region.name}: ${title}` : title}</h2>
            {region && <button type="button" className="button" onClick={() => set({ region: null, district: null })}>{t("allRegions")}</button>}</header>
          <p className="note">{metric.unit && <>{t("unit")}: {metric.unit}. </>}{t(metric.less ? "less" : "more")}. {t("districtMapNote")}</p>
          {failed && <p className="warn" role="alert">{t(failed === "map" ? "mapFailed" : "loadFailed")}</p>}
          <div className="district-stage" data-busy={!failed && (!drawn || !values)}>
            {drawn && <DistrictMap {...drawn} label={title} places={places} regionNames={Object.fromEntries(regions.map((r) => [r.id, r.label]))}
              region={region?.id ?? null} picked={chosen ?? null}
              onRegion={(id) => set({ region: regionOf(id).slug, district: null })} onPick={(id) => open(places.find((d) => d.id === id)!)}
              details={(id) => {
                const d = places.find((x) => x.id === id)!;
                return <><b>{d.name}</b>{!region && <div>{regionOf(d.region).name}</div>}<div>{metric.name}: <b>{d.text}</b> {metric.unit}</div><div>{t("rankInCountry")}: {country.at.get(id) ?? "—"} / {country.known}</div></>;
              }} />}
          </div>
          <div className="map-key">
            <div className="scale sevenths" role="img" aria-label={`${t("worstGroup")} – ${t("bestGroup")}`}>
              {[1, 2, 3, 4, 5, 6, 7].map((n) => <span key={n}><i data-tone={n} />{n === 1 ? t("worstGroup") : n === 7 ? t("bestGroup") : ""}</span>)}
            </div>
            <p>{t("colourSeventh")}</p>
          </div>
        </section>

        {district ? (
          <section className="section" aria-live="polite">
            <header className="picked"><h2>{district.name}</h2><button type="button" className="button" onClick={() => set({ district: null })}>{t("backToRanking")}</button></header>
            <dl className="stats">
              <div><dt>{t("value")}</dt><dd>{raw(values?.[district.id], lang)}<small>{metric.unit}</small></dd></div>
              <div><dt>{t("rankInRegion")}</dt><dd>{local.at.get(district.id) ?? "—"}<small>/ {local.known}</small></dd></div>
              <div><dt>{t("rankInCountry")}</dt><dd>{country.at.get(district.id) ?? "—"}<small>/ {country.known}</small></dd></div>
            </dl>
            <h3>{metric.name}</h3>
            {own && <LineChart lang={lang} title={`${district.name}: ${metric.name}`} years={years} mark={year} height={190}
              series={[{ name: brief(district.name), slot: 1, values: years.map((y) => own.metrics[metric.code]?.find((p) => p.year === y)?.value ?? null) }, { name: t("districtMedian"), slot: "mute", values: years.map(mid) }]} />}
            <h3>{t("otherMeasures")}</h3>
            {own && <ul className="ranks">{metrics.map((m) => {
              const at = own.metrics[m.code]?.findLast((p) => p.year <= Math.max(year, m.first));
              return <li key={m.code}><button type="button" aria-pressed={m.code === metric.code} onClick={() => set({ metric: m.code })}>
                <span>{m.name}<small>{m.unit}{at && `, ${at.year}`}</small></span><b className="n">{raw(at?.value, lang)}</b></button></li>;
            })}</ul>}
            <p><L href={`/${lang}/districts?metric=${metric.code}&year=${year}&region=${region.slug}&a=${district.id}`}>{t("openDistricts")}</L></p>
          </section>
        ) : (
          <section className="section">
            <h2>{region ? region.label : t("districtsTitle")}</h2>
            <p className="note">{t("pickDistrict")}</p>
            <ol className="ranks long" data-all={!region || undefined}>{local.rows.map((d) => (
              <li key={d.id}><button type="button" onClick={() => open(d)}>
                <span className="n">{local.at.get(d.id) ?? "—"}</span><span>{d.name}{!region && <small>{regionOf(d.region).label}</small>}</span><b className="n">{d.text}</b>
                <i aria-hidden="true"><i data-tone={d.tone} style={{ width: `${(Math.max(0, values?.[d.id] ?? 0) / top) * 100}%` }} /></i>
              </button></li>
            ))}</ol>
          </section>
        )}
      </div>
    </div>
  );
}
