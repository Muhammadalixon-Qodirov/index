import { ManualEntry, type EntryRow } from "@/components/manual-entry";
import { Head, Section } from "@/components/ui";
import { api } from "@/lib/api";
import { closed, member, titledC } from "@/lib/closed";
import { unit } from "@/lib/content";
import { apostrophes, nm } from "@/lib/i18n";
import type { Props } from "@/lib/page";

export const generateMetadata = titledC("entry");

export default async function Page(props: Props) {
  const { lang, t, c, q } = await member(props, "/entry", "data.enter");
  const [indicators, directions, sources, regions] = await Promise.all([api.indicators(), api.directions(), api.sources(), api.regions()]);
  const last = new Date().getFullYear();
  const usable = indicators.filter((i) => i.status === "active");
  const x = usable.find((i) => i.code === q("indicator"));
  const asked = Number(q("y"));
  const year = Number.isInteger(asked) && asked >= 2010 && asked <= last ? asked : last - 1;
  const form = x ? await closed<{ rows: (Omit<EntryRow, "name"> & { name: string })[] }>(`/ingest/manual/${x.code}/${year}`) : null;
  return (
    <>
      <Head title={c("entry")}>{c("entryLead")}</Head>
      <form className="filters">
        <label className="field wide">{t("indicators")}<select name="indicator" defaultValue={x?.code ?? ""} required><option value="">—</option>
          {directions.map((d) => <optgroup key={d.code} label={nm(d.name, lang)}>{usable.filter((i) => i.direction === d.code).map((i) => <option key={i.code} value={i.code}>{i.code} {nm(i.name, lang)}</option>)}</optgroup>)}</select></label>
        <label className="field">{t("year")}<select name="y" defaultValue={year}>{Array.from({ length: last - 2009 }, (_, i) => last - i).map((y) => <option key={y}>{y}</option>)}</select></label>
        <button className="button">{t("show")}</button>
      </form>
      {x && form && (
        <Section title={`${nm(x.name, lang)}, ${year}`} note={unit(x.unit, lang)}>
          <ManualEntry key={`${x.code}${year}`} lang={lang} indicator={x.code} year={year}
            rows={form.rows.map((r) => ({ ...r, name: nm(regions.find((g) => g.soato === r.region)!.name, lang) }))}
            sources={sources.filter((s) => s.in_index).map((s) => ({ code: s.code, name: typeof s.name === "string" ? apostrophes(s.name) : nm(s.name, lang) }))} />
        </Section>
      )}
    </>
  );
}
