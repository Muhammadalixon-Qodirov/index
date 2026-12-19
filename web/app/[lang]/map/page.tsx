import { Atlas } from "@/components/atlas";
import { DistrictAtlas } from "@/components/district-atlas";
import { L } from "@/components/nav";
import { Head } from "@/components/ui";
import { context, titled, type Props } from "@/lib/page";

export const generateMetadata = titled("map");

export default async function Page(props: Props) {
  const { lang, t, run, q } = await context(props);
  const districts = q("level") === "districts";
  return (
    <>
      <Head title={t(districts ? "districtMapTitle" : "mapTitle")}>{t(districts ? "districtMapLead" : "mapLead")}</Head>
      <nav className="tabs" aria-label={t("mapLevel")}>
        <L href={`/${lang}/map`} aria-current={districts ? undefined : "page"}>{t("regions")}</L>
        <L href={`/${lang}/map?level=districts`} aria-current={districts ? "page" : undefined}>{t("districts")}</L>
      </nav>
      {districts ? <DistrictAtlas lang={lang} /> : <Atlas lang={lang} first={run.first_year} last={run.last_year} full />}
    </>
  );
}
