"use client";

import { usePathname } from "next/navigation";
import { isLang, translator } from "@/lib/i18n";

export default function Failure({ reset }: { reset: () => void }) {
  const lang = usePathname().split("/")[1] ?? "";
  const t = translator(isLang(lang) ? lang : "uz");
  return (
    <section className="section" role="alert">
      <h1>{t("errorTitle")}</h1>
      <p>{t("errorText")}</p>
      <button type="button" className="button" onClick={reset}>{t("retry")}</button>
    </section>
  );
}
