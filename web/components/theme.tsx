"use client";

import { useState } from "react";
import { translator, type Lang } from "@/lib/i18n";

/** Tanlov cookie da turadi: server sahifani darrov kerakli rangda beradi. */
export function ThemeToggle({ lang, theme }: { lang: Lang; theme: "light" | "dark" }) {
  const t = translator(lang);
  const [dark, setDark] = useState(theme === "dark");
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
