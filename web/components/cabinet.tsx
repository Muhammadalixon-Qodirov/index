import type { ReactNode } from "react";
import type { C } from "@/lib/cabinet-text";
import type { Instrument, Mix, Severity } from "@/lib/closed";
import { num, percent } from "@/lib/format";
import type { Lang } from "@/lib/i18n";

export const INSTRUMENTS: Instrument[] = ["D", "B", "N", "I"];
const SLOT: Record<Instrument, number> = { D: 1, B: 2, N: 3, I: 4 };

/** Holat belgisi: rang doim matn bilan birga. */
export const Badge = ({ level, children }: { level: "bad" | "mid" | "calm" | "good"; children: ReactNode }) =>
  <span className="badge" data-level={level}><i />{children}</span>;

export const severityLevel: Record<Severity, "bad" | "mid" | "calm"> = { critical: "bad", error: "bad", warning: "mid", info: "calm" };
export const riskLevel = { high: "bad", medium: "mid", watch: "calm" } as const;

export function MixBar({ mix, c, lang }: { mix: Mix; c: C; lang: Lang }) {
  const text = INSTRUMENTS.map((k) => `${c(k)} ${percent(mix[k], lang)}`).join(", ");
  return <span className="mix" role="img" aria-label={text} title={text}>{INSTRUMENTS.map((k) => <i key={k} data-slot={SLOT[k]} style={{ flexGrow: mix[k] }} />)}</span>;
}

export const MixLegend = ({ c }: { c: C }) => (
  <ul className="legend mix-legend">{INSTRUMENTS.map((k) => <li key={k} data-slot={SLOT[k]}><i /><b>{c(k)}</b>: {c(`${k.toLowerCase()}Help` as "dHelp")}</li>)}</ul>
);

export const MixCells = ({ mix, lang, digits = 0 }: { mix: Mix; lang: Lang; digits?: number }) =>
  <>{INSTRUMENTS.map((k) => <td key={k} className="n">{num(mix[k] * 100, lang, digits)}</td>)}</>;

export const MixHead = ({ c }: { c: C }) => <>{INSTRUMENTS.map((k) => <th key={k} className="n">{c(k)}, %</th>)}</>;
