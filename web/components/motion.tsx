"use client";

import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { num } from "@/lib/format";
import { translator, type Lang } from "@/lib/i18n";

const calm = () => matchMedia("(prefers-reduced-motion: reduce)").matches;

/** Ekranga kirgan bo'lim va grafik data-in oladi; harakatning o'zi globals.css da, "harakat" bo'limida. */
export function Motion() {
  useEffect(() => {
    if (calm()) return;
    document.documentElement.dataset.motion = "";
    const watch = (margin: string) => new IntersectionObserver((all, self) => {
      for (const e of all) if (e.isIntersecting) { e.target.setAttribute("data-in", ""); self.unobserve(e.target); }
    }, { rootMargin: `0px 0px ${margin} 0px` });
    // Panel ko'rinishi bilan, grafik esa yaxshi ko'ringanda boshlanadi.
    const [panels, figures] = [watch("-6%"), watch("-22%")];
    const scan = () => {
      document.querySelectorAll("main :is(.section, .stage, .scroll, .directions > li):not([data-in])").forEach((e) => panels.observe(e));
      document.querySelectorAll("main :is(.ruler, .chart, .map):not([data-in])").forEach((e) => figures.observe(e));
    };
    scan();
    const added = new MutationObserver(scan);
    added.observe(document.body, { childList: true, subtree: true });
    return () => { panels.disconnect(); figures.disconnect(); added.disconnect(); };
  }, []);
  return null;
}

/** Asosiy son: noldan, yil almashganda esa eski qiymatdan yangisiga sanaydi. */
export function Count({ v, lang, digits = 1 }: { v: number; lang: Lang; digits?: number }) {
  const el = useRef<HTMLSpanElement>(null);
  const shown = useRef(0);
  useLayoutEffect(() => {
    const node = el.current!;
    const text = node.firstChild as Text;
    const from = shown.current;
    shown.current = v;
    node.dataset.on = "";
    if (from === v || calm()) return;
    const start = performance.now();
    let frame = 0;
    const tick = (now: number) => {
      const p = Math.min(1, Math.max(0, (now - start) / 1200));
      text.nodeValue = num(from + (v - from) * (1 - (1 - p) ** 4), lang, digits);
      if (p < 1) frame = requestAnimationFrame(tick);
    };
    tick(start);
    return () => { cancelAnimationFrame(frame); text.nodeValue = num(v, lang, digits); };
  }, [v, lang, digits]);
  return <span className="count-up" ref={el}>{num(v, lang, digits)}</span>;
}

/** Tanlov cookie da turadi: server sahifani darrov kerakli rangda beradi. Tanlanmagan bo'lsa, qurilma sozlamasi. */
export function ThemeToggle({ lang, theme }: { lang: Lang; theme?: "light" | "dark" }) {
  const t = translator(lang);
  const [dark, setDark] = useState(theme === "dark");
  useEffect(() => {
    if (!theme) setDark(matchMedia("(prefers-color-scheme: dark)").matches);
  }, [theme]);
  return (
    <button type="button" className="theme" aria-label={t("darkTheme")} title={t("darkTheme")} aria-pressed={dark} onClick={() => {
      const next = dark ? "light" : "dark";
      document.documentElement.dataset.theme = next;
      document.cookie = `theme=${next}; path=/; max-age=31536000; samesite=lax`;
      setDark(!dark);
    }}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="8.5" /><path d="M12 3.5a8.5 8.5 0 0 1 0 17z" /></svg>
    </button>
  );
}
