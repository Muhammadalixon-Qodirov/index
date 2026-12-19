import { Scenario } from "@/components/scenario";
import { Head } from "@/components/ui";
import { api } from "@/lib/api";
import { closed, member, titledC, type Compass } from "@/lib/closed";
import { nm } from "@/lib/i18n";
import type { Props } from "@/lib/page";

export const generateMetadata = titledC("scenario");

export default async function Page(props: Props) {
  const { lang, c, user } = await member(props, "/scenario", "analytics.read");
  const [regions, directions, indicators, compass] = await Promise.all([
    api.regions(), api.directions(), api.indicators(), closed<Compass>("/analytics/compass"),
  ]);
  return (
    <>
      <Head title={c("scenario")}>{c("scenarioLead")}</Head>
      <Scenario lang={lang} compass={compass} home={user.region ?? null}
        regions={regions.map((r) => ({ id: r.soato, name: nm(r.name, lang) }))}
        directions={directions.map((d) => ({ code: d.code, name: nm(d.name, lang) }))}
        indicators={indicators.filter((i) => i.status === "active").map((i) => ({ code: i.code, name: nm(i.name, lang) }))} />
    </>
  );
}
