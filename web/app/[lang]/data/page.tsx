import { Head, Section } from "@/components/ui";
import { api } from "@/lib/api";
import { apostrophes, nm, type Key } from "@/lib/i18n";
import { context, titled, type Props } from "@/lib/page";

export const generateMetadata = titled("sources");
const FILES: [string, Key][] = [["hithi", "d_hithi"], ["directions", "d_directions"], ["iti", "d_iti"], ["indicator-scores", "d_scores"], ["observations", "d_observations"], ["headline", "d_headline"]];

export default async function Page(props: Props) {
  const { lang, t } = await context(props);
  const sources = await api.sources();
  return (
    <>
      <Head title={t("sourcesTitle")}>{t("license")}</Head>
      <Section title={t("download")} note={t("downloadText")}>
        <div className="scroll"><table>
          <tbody>{FILES.map(([file, key]) => (
            <tr key={file}><th scope="row">{t(key)}</th>{["csv", "xlsx", "json"].map((f) => <td key={f}><a href={`/api/v1/export/${file}?format=${f}`} download aria-label={`${t(key)}, ${f.toUpperCase()}`}>{f.toUpperCase()}</a></td>)}</tr>
          ))}</tbody></table></div>
        <p>API: <a className="mono" href="/api/v1/results/overview">/api/v1/results/overview</a></p>
      </Section>
      <Section title={t("source")}>
        <div className="scroll"><table>
          <thead><tr><th>{t("name")}</th><th>{t("provides")}</th><th>{t("access")}</th><th>{t("usedInIndex")}</th></tr></thead>
          <tbody>{sources.map((s) => {
            const name = typeof s.name === "string" ? apostrophes(s.name) : nm(s.name, lang);
            return <tr key={s.code}><th scope="row">{s.url ? <a href={s.url} rel="noreferrer">{name}</a> : name}</th><td lang="uz">{apostrophes(s.provides)}</td><td>{t(s.access)}</td><td>{t(s.in_index ? "yes" : "no")}</td></tr>;
          })}</tbody></table></div>
      </Section>
    </>
  );
}
