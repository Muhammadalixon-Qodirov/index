import "@fontsource-variable/golos-text";
import "../globals.css";
import type { Metadata } from "next";
import { cookies } from "next/headers";
import Link from "next/link";
import { notFound } from "next/navigation";
import { Suspense, type ReactNode } from "react";
import { Assistant } from "@/components/assistant";
import { Logo } from "@/components/logo";
import { ThemeToggle } from "@/components/theme";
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
  const theme = (await cookies()).get("theme")?.value === "dark" ? "dark" : "light";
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
                <Logo />
                <b>INDEX</b><span>{t("full")}</span>
              </L>
              {run && <YearSelect lang={lang} first={run.first_year} last={run.last_year} />}
              <LangSwitch lang={lang} />
              <Link className="icon" href={`/${lang}/search`} prefetch={false} aria-label={t("searchHint")} title={t("search")}>
                <svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true"><circle cx="10.5" cy="10.5" r="6.5" /><path d="m15.5 15.5 5 5" /></svg>
              </Link>
              <ThemeToggle lang={lang} theme={theme} />
              <Link className="cabinet-link" href={`/${lang}/cabinet`} prefetch={false}>{cabinetText(lang)("cabinet")}</Link>
            </div>
            <div className="nav-row"><div className="wrap"><Nav lang={lang} /></div></div>
          </Suspense>
        </header>
        <main id="main" className="wrap">{children}</main>
        <footer className="wrap foot">
          {run && <p>{t("official")}: {t("methodologyV")} {run.methodology}, {t("run")} №{run.id}, <span className="mono">{run.input_hash.slice(0, 12)}</span></p>}
          <p>{t("license")} {t("boundaries")}</p>
        </footer>
        {run && <Assistant lang={lang} years={[run.first_year, run.last_year]} />}
      </body>
    </html>
  );
}
