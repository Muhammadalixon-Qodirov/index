"use client";

import dynamic from "next/dynamic";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { translator, type Lang } from "@/lib/i18n";

// Suhbat kodi faqat oyna birinchi marta ochilganda yuklanadi.
const Chat = dynamic(() => import("./chat").then((m) => m.Chat), { ssr: false });

const CLOUD = "M25 50C13.4 50 5 42.6 5 32.8c0-8.6 6.4-15.4 14.8-16.7C23.2 8.6 31 4 40 4c10.6 0 19.4 6.3 22.4 15.3C71.6 19.8 79 26.5 79 35c0 8.6-7.2 15-16.6 15Z";

const Cloud = () => (
  <svg viewBox="0 0 84 58" aria-hidden="true">
    <path d={CLOUD} /><circle cx="29" cy="32" r="3.6" /><circle cx="42" cy="32" r="3.6" /><circle cx="55" cy="32" r="3.6" />
  </svg>
);

/** Har bir sahifaning pastki burchagida suzib turadigan yordamchi. To'liq sahifasida ko'rinmaydi. */
export function Assistant({ lang, years }: { lang: Lang; years: [number, number] }) {
  const t = translator(lang);
  const path = usePathname();
  const [open, setOpen] = useState(false);
  const opener = useRef<HTMLButtonElement>(null);
  const close = () => { setOpen(false); opener.current?.focus(); };

  useEffect(() => {
    if (!open) return;
    const key = (e: KeyboardEvent) => { if (e.key === "Escape") close(); };
    document.addEventListener("keydown", key);
    return () => document.removeEventListener("keydown", key);
  }, [open]);

  if (path.startsWith(`/${lang}/ask`)) return null;
  return (
    <div className="assistant" data-open={open || undefined}>
      {open && (
        <div className="panel" role="dialog" aria-label={t("ask")} id="assistant">
          <header>
            <Cloud /><b>{t("ask")}</b>
            <Link href={`/${lang}/ask`} onClick={() => setOpen(false)}>{t("askExpand")}</Link>
            <button type="button" onClick={close} aria-label={t("askClose")} title={t("askClose")}>×</button>
          </header>
          <Chat lang={lang} years={years} compact />
        </div>
      )}
      <button ref={opener} type="button" className="cloud" aria-expanded={open} aria-controls="assistant" aria-label={t(open ? "askClose" : "askOpen")} onClick={() => (open ? close() : setOpen(true))}>
        <span className="hint" aria-hidden="true">{t("askOpen")}</span><Cloud />
      </button>
    </div>
  );
}
