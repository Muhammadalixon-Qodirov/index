import "server-only";
import type { Metadata } from "next";
import { cookies } from "next/headers";
import { notFound, redirect } from "next/navigation";
import { cache } from "react";
import { api, ApiError, BASE, optional, type Run } from "./api.ts";
import { cabinetText, type C, type CKey } from "./cabinet-text.ts";
import { isLang, translator, type Lang, type Name, type T } from "./i18n.ts";
import type { Doc, DocStatus, Position, Task } from "./legal.ts";
import type { Props } from "./page.ts";

export type Role = "researcher" | "agency" | "regional" | "operator" | "methodologist" | "admin";
export const ROLES: Role[] = ["researcher", "agency", "regional", "operator", "methodologist", "admin"];
export type Perm = "api_keys" | "runs.internal" | "runs.create" | "runs.publish" | "users.manage" | "audit.read" | "data.enter"
  | "quality.read" | "analytics.read" | "goalposts.propose" | "goalposts.approve"
  | "assignments.ack" | "assignments.manage";
export interface Me { id: number; login: string; full_name: string; role: Role; region?: number; permissions: Perm[] }

/** Yopiq so'rov: faqat sessiya cookie'si uzatiladi, javob hech qayerda saqlanmaydi. */
export const closed = cache(async <T,>(path: string): Promise<T> => {
  const token = (await cookies()).get("index_session")?.value;
  const res = await fetch(`${BASE}/api/v1${path}`, {
    cache: "no-store", signal: AbortSignal.timeout(15_000), headers: token ? { Cookie: `index_session=${token}` } : {},
  });
  if (!res.ok) throw new ApiError(res.status, path);
  return res.json() as Promise<T>;
});

export const me = cache(async (): Promise<Me | null> => {
  if (!(await cookies()).has("index_session")) return null;
  try {
    return await closed<Me>("/auth/me");
  } catch (e) {
    if (e instanceof ApiError && e.status === 401) return null;
    throw e;
  }
});

export interface Member { lang: Lang; t: T; c: C; user: Me; run: Run | null; q: (key: string) => string; can: (p: Perm) => boolean }

/**
 * Yopiq sahifa eshigi. Asosiy himoya — API: u har bir so'rovda huquqni o'zi tekshiradi.
 * Rasmiy natija bo'lmasa ham kabinet ochiladi, aks holda uni e'lon qilib bo'lmasdi.
 */
export async function member(props: Props, path: string, perm?: Perm): Promise<Member> {
  const [{ lang }, search, user] = await Promise.all([props.params, props.searchParams, me()]);
  if (!isLang(lang)) notFound();
  if (!user) redirect(`/${lang}/login?next=${encodeURIComponent(`/cabinet${path}`)}`);
  const can = (p: Perm) => user.permissions.includes(p);
  if (perm && !can(perm)) redirect(`/${lang}/cabinet?denied=1`);
  const run = await optional(api.overview());
  const q = (key: string) => {
    const v = search[key];
    return (Array.isArray(v) ? v[0] : v)?.trim().slice(0, 200) ?? "";
  };
  return { lang, t: translator(lang), c: cabinetText(lang), user, run: run?.run ?? null, q, can };
}

export const titledC = (key: CKey) => async ({ params }: Props): Promise<Metadata> => {
  const { lang } = await params;
  return isLang(lang) ? { title: cabinetText(lang)(key) } : {};
};

export type Instrument = "D" | "B" | "N" | "I";
export type Mix = Record<Instrument, number>;
export interface ForecastPoint { year: number; value: number; lo80: number; hi80: number; lo95: number; hi95: number }
export interface Forecast {
  series: { target: string; soato: number | null; model: string; points: ForecastPoint[] }[];
  quality: { target: string; model: string; horizon: number; period: string; n: number; mae: number; cover80: number | null; selected: boolean }[];
}
export interface RiskZone {
  soato: number; direction: string | null; level: "high" | "medium" | "watch"; score: number; trend: number | null;
  reasons: ("low" | "falling" | "dispersed")[]; leading_instrument: Instrument | null;
  evidence: { direction?: string; indicator?: string; name?: string; score: number }[];
}
export interface Strategy { soato: number; cluster: string; trend: string; mix: Record<string, Mix>; expert_mix: Mix | null }
export interface Compass { version: string; source: string; base: Record<string, Mix>; kappa: Record<string, Mix>; tau: Record<string, Mix>; cluster_mins: Record<string, number> }
export interface DistrictGap {
  code: number; region: number; name: string; year: number; value: number; benchmark: number; shortage: number | null;
  status: "behind" | "typical" | "ahead"; reliable: boolean;
}
export interface DistrictProfile {
  peers: { code: number; name: string; region: number }[];
  metrics: { metric: string; year: number; value: number; benchmark: number; shortage: number | null; status: DistrictGap["status"] }[];
}
export type Severity = "info" | "warning" | "error" | "critical";
export interface QualitySummary {
  blocked: boolean; open: Record<Severity, number>; last_ingest_at: string | null;
  directions: { code: string; indicators: number; completeness: number; incomplete_indicators: number; manual: number }[];
}
export interface Issue {
  id: number; rule: string; severity: Severity; indicator: string | null; region: number | null; year: number | null; message: string;
  quarantined: unknown; detected_at: string;
}
export interface Anomaly { indicator: string; soato: number | null; year: number; kind: "spike" | "shift" | "break"; value: number; expected: number }
export interface Ingest { id: number; source: string; status: string; indicator: string | null; rows_read: number | null; rows_written: number | null; message: string | null; user: string | null; started_at: string }
export type RunStatus = "queued" | "running" | "succeeded" | "failed" | "published" | "withdrawn";
export interface RunRow {
  id: number; methodology: string; status: RunStatus; input_hash: string | null; error: string | null; created_at: string; published_at: string | null;
  signature_id: number | null; summary: { iti?: { value: number }; indicators?: { total: number; included: number } } | null;
  stages?: { stage: number; name: string; status: string; message: string | null }[] | null;
}
export interface Goalpost {
  id: number; methodology: string; indicator: string; name: { uz: string | null; ru: string | null; en: string | null }; p5: number; p95: number;
  status: "proposed" | "approved" | "rejected" | "superseded"; rationale: string | null; current: { p5: number; p95: number } | null;
  proposed_by: number | null; proposer: string | null; proposed_at: string; decider: string | null; decided_at: string | null; decision_note: string | null;
}
export interface User { id: number; login: string; full_name: string; role: Role; region: number | null; org_id: number | null; active: boolean; locked: boolean; last_login_at: string | null }
export interface Org { id: number; name: string; kind: string; region: number | null; executor: string | null; users: number }
export interface AuditEvent { id: number; at: string; actor: { login: string | null; role: string | null } | null; action: string; object_type: string; object_id: string | null; ip: string | null; details: unknown }

export interface Assignment extends Task { own: boolean; document: Doc & { sent_at: string }; acked_at: string | null }
export interface AssignmentDoc extends Doc { sent_at: string; opened_at: string | null; acked_at: string | null; signed: boolean; total_tasks: number; positions: Position[]; tasks: Task[] }
export interface Notices { unread: number; items: { id: number; kind: "new" | "changed" | "unread" | "due"; document: number; number: string; title: string; clause: string | null; deadline: string | null; created_at: string; read: boolean }[] }
export interface DocRow extends Doc { status: DocStatus; note: string | null; decided_at: string | null; tasks: number; directions: string[]; recipients: number; acked: number }
export interface ReviewDoc extends Doc {
  status: DocStatus; note: string | null; checked_at: string; sent_at: string | null; decider: string | null; total_tasks: number; positions: Position[]; tasks: Task[];
  control: { user: string; role: Role; org: string | null; region: number | null; tasks: number; own: number; opened_at: string | null; acked_at: string | null; signed: boolean }[];
}
export interface DocState { running: boolean; last: { finished_at: string; announced: number; added: number; changed: number; waiting: number; failed: number; error?: string } | null }
export interface ExecutorRow { code: string; kind: string; region: number | null; name: Name }
