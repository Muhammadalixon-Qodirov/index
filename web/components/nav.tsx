"use client";

import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useRef, useState, useTransition, type ComponentProps } from "react";
import { LANGS, translator, type Lang } from "@/lib/i18n";

/** Ichki havola: tanlangan yil barcha bo'limlarda saqlanadi. */
export function L({ href, ...rest }: Omit<ComponentProps<typeof Link>, "href"> & { href: string }) {
  const year = useSearchParams().get("year");
  const to = year && !/[?&]year=/.test(href) ? `${href}${href.includes("?") ? "&" : "?"}year=${encodeURIComponent(year)}` : href;
  return <Link href={to} {...rest} />;
}

const MAIN = [["home", ""], ["map", "/map"], ["compare", "/compare"], ["inequality", "/inequality"], ["districts", "/districts"]] as const;
const MORE = [["directions", "/directions"], ["indicators", "/indicators"], ["matrix", "/matrix"], ["methodology", "/methodology"], ["sources", "/data"]] as const;

export function Nav({ lang }: { lang: Lang }) {
  const t = translator(lang);
  const path = usePathname();
  const [open, setOpen] = useState(false);
  const more = useRef<HTMLDetailsElement>(null);
  const on = (slug: string) => (slug ? path.startsWith(`/${lang}${slug}`) : path === `/${lang}`);
  const close = () => { setOpen(false); if (more.current) more.current.open = false; };
  const item = ([key, slug]: (typeof MAIN | typeof MORE)[number]) => (
    <li key={key}><L href={`/${lang}${slug}`} aria-current={on(slug) ? "page" : undefined} onClick={close}>{t(key)}</L></li>
  );
  useEffect(() => {
    const away = (e: Event) => {
      const d = more.current;
      if (d?.open && (e instanceof KeyboardEvent ? e.key === "Escape" : !d.contains(e.target as Node))) d.open = false;
    };
    document.addEventListener("pointerdown", away);
    document.addEventListener("keydown", away);
    return () => { document.removeEventListener("pointerdown", away); document.removeEventListener("keydown", away); };
  }, []);
  return (
    <nav className="nav" aria-label={t("menu")}>
      <button type="button" className="nav-toggle" aria-expanded={open} aria-controls="nav-list" onClick={() => setOpen(!open)}>
        {t("menu")}
      </button>
      <ul id="nav-list" data-open={open}>
        {MAIN.map(item)}
        <li className="more">
          <details ref={more}>
            <summary data-on={MORE.some(([, slug]) => on(slug)) || undefined}>{t("navMore")}</summary>
            <ul>{MORE.map(item)}</ul>
          </details>
        </li>
      </ul>
    </nav>
  );
}

/** Kabinet menyusi: joriy bo'lim belgilanadi, kichik ekranda yotiq suriladi. */
export function SideNav({ label, groups }: { label: string; groups: { title: string; items: { href: string; name: string; count?: number }[] }[] }) {
  const path = usePathname();
  return (
    <nav className="side" aria-label={label}>
      {groups.map((g) => g.items.length > 0 && (
        <div key={g.title || "_"}>{g.title && <h2>{g.title}</h2>}
          <ul>{g.items.map((i) => <li key={i.href}><Link href={i.href} aria-current={path === i.href ? "page" : undefined}>{i.name}{i.count ? <span className="count">{i.count}</span> : null}</Link></li>)}</ul></div>
      ))}
    </nav>
  );
}

export function YearSelect({ lang, first, last }: { lang: Lang; first: number; last: number }) {
  const router = useRouter();
  const path = usePathname();
  const search = useSearchParams();
  const [busy, start] = useTransition();
  // Tumanlar xaritasining yillar oralig'i boshqa va o'z surgichi bor.
  if (/^\/[a-z]{2}\/(cabinet|login)/.test(path) || search.get("level") === "districts") return null;
  const asked = Number(search.get("year"));
  const value = asked >= first && asked <= last ? asked : last;
  return (
    <label className="field" data-busy={busy}>
      <span>{translator(lang)("year")}</span>
      <select value={value} onChange={(e) => {
        const q = new URLSearchParams(search);
        q.set("year", e.target.value);
        start(() => router.replace(`${path}?${q}`, { scroll: false }));
      }}>
        {Array.from({ length: last - first + 1 }, (_, i) => last - i).map((y) => <option key={y}>{y}</option>)}
      </select>
    </label>
  );
}

export function LangSwitch({ lang }: { lang: Lang }) {
  const rest = usePathname().replace(/^\/[a-z]{2}(?=\/|$)/, "");
  const q = useSearchParams().toString();
  return (
    <div className="langs" role="group" aria-label={translator(lang)("language")}>
      {LANGS.map((l) => (
        <Link key={l} href={`/${l}${rest}${q ? `?${q}` : ""}`} hrefLang={l} lang={l} aria-current={l === lang ? "true" : undefined}>
          {{ uz: "O‘z", ru: "Рус", en: "Eng" }[l]}
        </Link>
      ))}
    </div>
  );
}

export function PrintButton({ label }: { label: string }) {
  return <button type="button" className="button no-print" onClick={() => window.print()}>{label}</button>;
}
