import "server-only";
import { cache } from "react";
import type { Feature } from "./geo.ts";
import type { Headline } from "./headline.ts";
import type { Name } from "./i18n.ts";
import type { RegionDoc } from "./legal.ts";

export const BASE = process.env.INDEX_API_URL ?? "http://localhost:8080";

export class ApiError extends Error {
  constructor(readonly status: number, path: string) {
    super(`API ${status}: ${path}`);
  }
}

// Faqat rasmiy (e'lon qilingan) natijalar so'raladi. Javob 5 daqiqa saqlanadi.
/** Ochiq ma'lumot keshi belgisi: rasmiy natija almashsa, hammasi birdan yangilanadi. */
export const PUBLIC = "public";
const get = cache(async <T,>(path: string): Promise<T> => {
  const res = await fetch(`${BASE}/api/v1${path}`, { next: { revalidate: 300, tags: [PUBLIC] }, signal: AbortSignal.timeout(10_000) });
  if (!res.ok) throw new ApiError(res.status, path);
  return res.json() as Promise<T>;
});

/** 404 ni null ga aylantiradi, qolgan xatolar o'z holicha chiqadi. */
export async function optional<T>(p: Promise<T>): Promise<T | null> {
  try {
    return await p;
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) return null;
    throw e;
  }
}

export type Cluster = "K1" | "K2" | "K3" | "K4";
export type ItiLevel = "very_low" | "low" | "medium" | "high" | "critical";

export interface Run { id: number; methodology: string; published_at: string; input_hash: string; first_year: number; last_year: number }
interface Result<T> { run: Run; data: T }

export interface Region { soato: number; slug: string; name: Name; population_thousand: number; sort: number }
export interface Direction {
  code: string; name: Name; pillar: { code: string; name: Name }; indicators: { total: number; active: number };
}
export interface Indicator {
  code: string; direction: string; name: Name; unit: string | null; orientation: "P" | "N" | "U"; optimum: number | null;
  status: "active" | "excluded" | "draft"; exclusion_reason: string | null;
  coverage: { regions: number; observations: number; first_year: number | null; last_year: number | null };
  source?: { name: string; url: string | null; reference: string | null } | null;
}
export interface HithiPoint { year: number; value: number; rank: number; cluster: Cluster }
export interface Overview {
  year: number;
  iti: { value: number; level: ItiLevel; previous: number | null };
  hithi: { mean: number; min: number; max: number };
  regions: { soato: number; value: number; rank: number; cluster: Cluster; change: number | null; trend: string }[];
  clusters: { code: Cluster; min_hithi: number | null; regions: number }[];
}
export interface ItiYear { year: number; value: number; level: ItiLevel; gini: number; theil: number; cv: number; williamson: number }
export interface RegionResult {
  state: { cluster: Cluster; trend: "T+" | "T-"; growth_rate: number; override_reason: string | null };
  hithi: HithiPoint[];
  directions: Record<string, { year: number; score: number; national_mean: number }[]>;
}
export interface Scores { regions: { soato: number; hithi: number; rank: number; cluster: Cluster; scores: Record<string, number> }[] }
export interface Convergence { scope: string; sigma: { trend: number }; beta: { beta: number | null; half_life: number | null } }
export interface IndicatorResult {
  included: boolean; per_capita: boolean; reason: string | null; goalpost: { p5: number | null; p95: number | null }; imputed_share: number;
  regions: { soato: number; series: { year: number; value: number | null; imputed: boolean; score: number | null }[] }[];
}
export interface ClusterProfile {
  soato: number;
  profile: { borderline: boolean; similar: number[]; strengths: Gap[]; weaknesses: Gap[] };
}
interface Gap { direction: string; score: number; gap: number }
export interface Sensitivity { method: string; spearman: number; max_shift: number }
export interface DistrictMetric {
  code: string; direction: string; name: Name; unit: string; orientation: "P" | "N"; siat_datasets: number[]; first_year: number; last_year: number;
}
export interface District { code: number; region: number; name: Name; is_city: boolean; population_thousand: number | null }
export interface DistrictValue extends District { value: number }
export interface DistrictSeries extends District { metrics: Record<string, { year: number; value: number }[]> }
export interface Methodology { version: string; title: string; description: string; per_capita: boolean; is_current: boolean; changes: MethodChange[] }
export interface MethodChange { indicator: string; change: "added" | "removed"; reason: "new" | "duplicate" | "replaced"; other: string | null; name: Name }
export interface Source { code: string; name: Name | string; url: string | null; provides: string; access: "open" | "agreement" | "permission"; in_index: boolean }

export const api = {
  headline: () => get<Headline>("/headline"),
  regions: () => get<Region[]>("/regions"),
  directions: () => get<Direction[]>("/directions"),
  indicators: () => get<Indicator[]>("/indicators"),
  indicator: (code: string) => get<Indicator>(`/indicators/${code}`),
  observations: (code: string) => get<{ region: number; year: number; value: number | null }[]>(`/indicators/${code}/observations`),
  overview: (year?: number) => get<Result<Overview>>(`/results/overview${year ? `?year=${year}` : ""}`),
  hithi: () => get<Result<{ soato: number; series: HithiPoint[] }[]>>("/results/hithi"),
  iti: () => get<Result<ItiYear[]>>("/results/iti"),
  scores: (year: number) => get<Result<Scores>>(`/results/directions?year=${year}`),
  regionDocs: (soato: number) => get<RegionDoc[]>(`/regions/${soato}/documents`),
  executors: () => get<{ code: string; kind: string; region: number | null; name: Name }[]>("/executors"),
  region: (soato: number) => get<Result<RegionResult>>(`/results/regions/${soato}`),
  convergence: () => get<Result<Convergence[]>>("/results/convergence"),
  indicatorResult: (code: string) => get<Result<IndicatorResult>>(`/results/indicators/${code}`),
  clusters: () => get<{ data: ClusterProfile[] }>("/analytics/clusters"),
  sensitivity: () => get<{ data: Sensitivity[] }>("/analytics/sensitivity"),
  geo: () => get<{ features: Feature[] }>("/geo/regions"),
  methodology: () => get<Methodology[]>("/methodology/versions"),
  sources: () => get<Source[]>("/sources"),
  districts: (region?: number) => get<District[]>(`/districts${region ? `?region=${region}` : ""}`),
  districtMetrics: () => get<DistrictMetric[]>("/districts/metrics"),
  districtValues: (metric: string, year: number, region?: number) =>
    get<{ year: number; values: DistrictValue[] }>(`/districts/values?metric=${metric}&year=${year}${region ? `&region=${region}` : ""}`),
  compareDistricts: (codes: number[]) => get<DistrictSeries[]>(`/districts/compare?codes=${codes.join(",")}`),
};
