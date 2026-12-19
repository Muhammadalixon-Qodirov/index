"use client";

import { useRouter } from "next/navigation";
import { useEffect, useState, useTransition, type FormEvent, type ReactNode } from "react";
import { cabinetText } from "@/lib/cabinet-text";
import type { Lang } from "@/lib/i18n";
import { refreshPublic } from "@/lib/refresh";
import { send } from "@/lib/send";

interface Props {
  lang: Lang; path: string; method?: "POST" | "PATCH" | "DELETE"; submit: string; children?: ReactNode; done?: string; confirm?: string;
  danger?: boolean;
  /** Faqat data-initial dan farq qilgan maydonlar yuboriladi. */
  onlyChanged?: boolean;
  /** Javobdagi shu maydon bir marta ko'rsatiladi (masalan, API kalit). */
  reveal?: string; revealNote?: string;
  /** Amal ochiq saytdagi natijani almashtiradi. */
  affectsPublic?: boolean;
  className?: string;
}

/** Maydonlar nomi bo'yicha JSON tana: son va belgi katakchalari o'z turida, bo'shlari yuborilmaydi. */
function collect(form: HTMLFormElement, onlyChanged?: boolean): Record<string, unknown> {
  const body: Record<string, unknown> = {};
  for (const el of Array.from(form.elements)) {
    if (!(el instanceof HTMLInputElement || el instanceof HTMLSelectElement || el instanceof HTMLTextAreaElement) || !el.name) continue;
    const value = el.type === "number" || el.dataset.type === "number" ? Number(el.value) : el.value;
    // data-list: shu nomdagi belgilangan qiymatlar massivga yig'iladi.
    if (el.dataset.list !== undefined) {
      const items = (body[el.name] ??= []) as unknown[];
      if (el.value !== "" && (!(el instanceof HTMLInputElement) || el.type !== "checkbox" || el.checked)) items.push(value);
      continue;
    }
    if (el instanceof HTMLInputElement && el.type === "checkbox") {
      if (!onlyChanged || String(el.checked) !== el.dataset.initial) body[el.name] = el.checked;
      continue;
    }
    if (el.value === "" || (onlyChanged && el.value === el.dataset.initial)) continue;
    body[el.name] = value;
  }
  return body;
}

export function ActionForm({ lang, path, method = "POST", submit, children, done, confirm, danger, onlyChanged, reveal, revealNote, affectsPublic, className }: Props) {
  const c = cabinetText(lang);
  const router = useRouter();
  const [busy, setBusy] = useState(false);
  const [, start] = useTransition();
  const [note, setNote] = useState<{ ok: boolean; text: string; secret?: string } | null>(null);

  async function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = e.currentTarget;
    const body = collect(form, onlyChanged);
    if (onlyChanged && !Object.keys(body).length) return setNote({ ok: true, text: c("unchanged") });
    if (confirm && !window.confirm(confirm)) return;
    setBusy(true);
    const res = await send(lang, method, path, method === "DELETE" ? undefined : body);
    // Amal bajarilgan: kesh yangilanmay qolsa ham natija xato deb ko'rsatilmaydi.
    if (res.ok && affectsPublic) await refreshPublic().catch(() => undefined);
    setBusy(false);
    if (!res.ok) return setNote({ ok: false, text: res.message });
    const secret = reveal ? String((res.data as Record<string, unknown> | null)?.[reveal] ?? "") : undefined;
    setNote({ ok: true, text: secret ? revealNote ?? "" : done ?? c("saved"), secret });
    if (!onlyChanged) form.reset();
    start(() => router.refresh());
  }

  return (
    <form className={`action ${className ?? "filters"}`} onSubmit={onSubmit}>
      {children}
      <button className="button" data-danger={danger || undefined} disabled={busy}>{submit}</button>
      <p className="form-note" data-ok={note?.ok} role={note && !note.ok ? "alert" : "status"}>{note?.text}{note?.secret && <code>{note.secret}</code>}</p>
    </form>
  );
}

export function LoginForm({ lang, next }: { lang: Lang; next: string }) {
  const c = cabinetText(lang);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setBusy(true);
    const res = await send(lang, "POST", "/auth/login", collect(e.currentTarget));
    // To'liq o'tish: sahifalar yangi sessiya bilan qaytadan olinadi.
    if (res.ok) return window.location.assign(next);
    setBusy(false);
    setError(res.message);
  }
  return (
    <form className="stack login" method="post" onSubmit={onSubmit}>
      <label className="field">{c("loginName")}<input name="login" autoComplete="username" autoCapitalize="none" required autoFocus /></label>
      <label className="field">{c("password")}<input name="password" type="password" autoComplete="current-password" required /></label>
      <button className="button solid" disabled={busy}>{c("enter")}</button>
      <p className="form-note" data-ok="false" role="alert">{error}</p>
    </form>
  );
}

export function Logout({ lang }: { lang: Lang }) {
  const [busy, setBusy] = useState(false);
  return (
    <button type="button" className="button" disabled={busy} onClick={async () => {
      setBusy(true);
      const res = await send(lang, "POST", "/auth/logout");
      if (res.ok) window.location.assign(`/${lang}`);
      else setBusy(false);
    }}>{cabinetText(lang)("leave")}</button>
  );
}

/** Sikl yoki yuklash tugaguncha sahifani yangilab turadi. */
export function AutoRefresh({ every = 2000 }: { every?: number }) {
  const router = useRouter();
  useEffect(() => {
    const id = setInterval(() => router.refresh(), every);
    return () => clearInterval(id);
  }, [router, every]);
  return null;
}
