import { Atlas } from "@/components/atlas";
import { Head } from "@/components/ui";
import { context, titled, type Props } from "@/lib/page";

export const generateMetadata = titled("map");

export default async function Page(props: Props) {
  const { lang, t, run } = await context(props);
  return (
    <>
      <Head title={t("mapTitle")}>{t("mapLead")}</Head>
      <Atlas lang={lang} first={run.first_year} last={run.last_year} full />
    </>
  );
}
