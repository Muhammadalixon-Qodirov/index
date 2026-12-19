import "@fontsource-variable/golos-text";
import "../globals.css";
import type { Metadata } from "next";
import { cookies } from "next/headers";
import Link from "next/link";
import { notFound } from "next/navigation";
import { Suspense, type ReactNode } from "react";
import { Motion, ThemeToggle } from "@/components/motion";
import { L, LangSwitch, Nav, YearSelect } from "@/components/nav";
import { api } from "@/lib/api";
import { cabinetText } from "@/lib/cabinet-text";
import { isLang, LANGS, translator } from "@/lib/i18n";

interface Props { children: ReactNode; params: Promise<{ lang: string }> }

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { lang } = await params;
  if (!isLang(lang)) return {};
  const full = translator(lang)("full");
  return {
    title: { default: `INDEX — ${full}`, template: "%s — INDEX" }, description: full,
    alternates: { languages: Object.fromEntries(LANGS.map((l) => [l, `/${l}`])) },
  };
}

export default async function Layout({ children, params }: Props) {
  const { lang } = await params;
  if (!isLang(lang)) notFound();
  const t = translator(lang);
  const chosen = (await cookies()).get("theme")?.value;
  const theme = chosen === "light" || chosen === "dark" ? chosen : undefined;
  // API ishlamasa ham qobiq ochiladi, xatoni sahifaning o'zi ko'rsatadi.
  const run = await api.overview().then((r) => r.run, () => null);
  return (
    <html lang={lang} data-theme={theme}>
      <body>
        <a className="skip" href="#main">{t("skip")}</a>
        <header className="top">
          <Suspense>
            <div className="wrap bar">
              <L className="brand" href={`/${lang}`}>
                <svg viewBox="0 0 34 34" aria-hidden="true">
                  <rect width="34" height="34" rx="9" fill="#0e3d7e" /><path d="M6 17h22" stroke="#6aabf1" strokeWidth="2" />
                  {[8, 17, 22, 27].map((x) => <circle key={x} cx={x} cy="17" r="3" fill="#fff" />)}
                </svg>
                <b>INDEX</b><span>{t("full")}</span>
              </L>
              <form className="quick" role="search" action={`/${lang}/search`}>
                <input type="search" name="q" aria-label={t("searchHint")} placeholder={t("search")} />
              </form>
              {run && <YearSelect lang={lang} first={run.first_year} last={run.last_year} />}
              <LangSwitch lang={lang} />
              <ThemeToggle lang={lang} theme={theme} />
              <Link className="cabinet-link" href={`/${lang}/cabinet`} prefetch={false}>{cabinetText(lang)("cabinet")}</Link>
            </div>
            <div className="wrap nav-row"><Nav lang={lang} /></div>
          </Suspense>
        </header>
        <main id="main" className="wrap">{children}</main>
        <footer className="wrap foot">
          {run && <p>{t("official")}: {t("methodologyV")} {run.methodology}, {t("run")} №{run.id}, <span className="mono">{run.input_hash.slice(0, 12)}</span></p>}
          <p>{t("license")} {t("boundaries")}</p>
        </footer>
        <Motion />
      </body>
    </html>
  );
}
