import { apostrophes, type Lang } from "./i18n.ts";
import { cabinetText } from "./cabinet-text.ts";

export type Sent = { ok: true; data: unknown; left?: number } | { ok: false; status: number; message: string };

/** Brauzerdan API ga yozuvchi so'rov. Xato matni serverdan olinadi. */
export async function send(lang: Lang, method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<Sent> {
  try {
    const res = await fetch(`/api/v1${path}`, {
      method, signal, credentials: "same-origin",
      ...(body === undefined ? {} : { headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) }),
    });
    const data: unknown = await res.json().catch(() => null);
    const left = res.headers.get("X-Questions-Remaining");
    if (res.ok) return { ok: true, data, ...(left === null ? {} : { left: Number(left) }) };
    const p = data as { title?: string; detail?: string; errors?: { detail: string }[] } | null;
    const extra = (p?.errors ?? []).map((e) => e.detail).filter((d) => d && !p?.detail?.includes(d));
    const text = [p?.detail ?? p?.title, ...extra].filter(Boolean).join(": ");
    return { ok: false, status: res.status, message: text ? apostrophes(text) : cabinetText(lang)("offline") };
  } catch (e) {
    if (e instanceof DOMException && e.name === "AbortError") throw e;
    return { ok: false, status: 0, message: cabinetText(lang)("offline") };
  }
}
