import { L } from "@/components/nav";
import { Head, Section } from "@/components/ui";
import { api } from "@/lib/api";
import { exclusion, isContext, matches, unit } from "@/lib/content";
import { nm } from "@/lib/i18n";
import { context, titled, type Props } from "@/lib/page";

export const generateMetadata = titled("indicators");

export default async function Page(props: Props) {
  const { lang, t, year, q } = await context(props);
  const [all, directions] = await Promise.all([api.indicators(), api.directions()]);
  const [text, dir, status] = [q("q"), q("d"), q("s")];
  const rows = all.filter((x) => (!dir || x.direction === dir) && (!status || x.status === status)
    && (!text || matches(text, x.code, x.name.uz, x.name.ru, x.name.en)));
  return (
    <>
      <Head title={t("indicatorsTitle")}>{all.filter((x) => x.status === "active").length} {t("indicatorsIn")}</Head>
      <form className="filters">
        <input type="hidden" name="year" value={year} />
        <label className="field">{t("search")}<input type="search" name="q" defaultValue={text} /></label>
        <label className="field">{t("directions")}
          <select name="d" defaultValue={dir}><option value="">{t("all")}</option>
            {directions.map((d) => <option key={d.code} value={d.code}>{nm(d.name, lang)}</option>)}</select></label>
        <label className="field">{t("status")}
          <select name="s" defaultValue={status}><option value="">{t("all")}</option><option value="active">{t("active")}</option><option value="draft">{t("planned")}</option><option value="excluded">{t("excluded")}</option></select></label>
        <button className="button">{t("show")}</button>
      </form>
      <Section title={`${t("found")}: ${rows.length}`}>
        {rows.length ? (
          <div className="scroll"><table>
            <thead><tr><th>№</th><th>{t("name")}</th><th>{t("unit")}</th><th>{t("status")}</th></tr></thead>
            <tbody>{rows.map((x) => (
              <tr key={x.code}><td className="mono">{x.code}</td><th scope="row"><L href={`/${lang}/indicators/${x.code}`}>{nm(x.name, lang)}</L></th>
                <td>{unit(x.unit, lang) ?? "—"}</td><td>{t(isContext(x.exclusion_reason) ? "extraContext" : x.status === "draft" ? "planned" : x.status)}{x.exclusion_reason && <small style={{ display: "block", color: "var(--ink-2)" }}>{exclusion(x.exclusion_reason, lang)}</small>}</td></tr>
            ))}</tbody></table></div>
        ) : <p className="empty">{t("nothing")}</p>}
      </Section>
    </>
  );
}
