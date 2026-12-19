"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { isLang, translator } from "@/lib/i18n";

export function Missing() {
  const part = usePathname().split("/")[1] ?? "";
  const lang = isLang(part) ? part : "uz";
  const t = translator(lang);
  return <section className="section"><h1>{t("notFoundTitle")}</h1><p><Link href={`/${lang}`}>{t("toHome")}</Link></p></section>;
}
