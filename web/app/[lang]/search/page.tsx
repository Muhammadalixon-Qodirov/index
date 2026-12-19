import { L } from "@/components/nav";
import { Head, Section } from "@/components/ui";
import { api } from "@/lib/api";
import { matches } from "@/lib/content";
import { nm, type Name } from "@/lib/i18n";
import { context, titled, type Props } from "@/lib/page";

export const generateMetadata = titled("search");

export default async function Page(props: Props) {
  const { lang, t, q } = await context(props);
  const text = q("q");
  const [regions, directions, indicators, districts] = await Promise.all([api.regions(), api.directions(), api.indicators(), api.districts()]);
  const hit = (name: Name, code = "") => text !== "" && matches(text, code, name.uz, name.ru, name.en);
  const slug = (soato: number) => regions.find((r) => r.soato === soato)!.slug;
  const groups = [
    { title: t("regions"), items: regions.filter((r) => hit(r.name)).map((r) => ({ key: r.slug, name: nm(r.name, lang), href: `/regions/${r.slug}` })) },
    { title: t("directions"), items: directions.filter((d) => hit(d.name, d.code)).map((d) => ({ key: d.code, name: nm(d.name, lang), href: `/directions/${d.code}` })) },
    { title: t("districts"), items: districts.filter((d) => hit(d.name)).map((d) => ({ key: String(d.code), name: nm(d.name, lang), href: `/districts?region=${slug(d.region)}&a=${d.code}` })) },
    { title: t("indicators"), items: indicators.filter((x) => hit(x.name, x.code)).map((x) => ({ key: x.code, name: nm(x.name, lang), href: `/indicators/${x.code}` })) },
  ].filter((g) => g.items.length);
  return (
    <>
      <Head title={t("search")} />
      <form className="filters" role="search"><label className="field">{t("searchHint")}<input type="search" name="q" defaultValue={text} size={40} /></label><button className="button">{t("search")}</button></form>
      {text && !groups.length && <p className="empty">{t("nothing")}</p>}
      {groups.map((g) => <Section key={g.title} title={`${g.title}: ${g.items.length}`}><ul className="list">{g.items.map((i) => <li key={i.key}><L href={`/${lang}${i.href}`}>{i.name}</L></li>)}</ul></Section>)}
    </>
  );
}
