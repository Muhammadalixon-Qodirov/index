import { Chat } from "@/components/chat";
import { Head } from "@/components/ui";
import { context, titled, type Props } from "@/lib/page";

export const generateMetadata = titled("ask");

export default async function Page(props: Props) {
  const { lang, t, run } = await context(props);
  return (
    <>
      <Head title={t("askTitle")}>{t("askLead")}</Head>
      <Chat lang={lang} years={[run.first_year, run.last_year]} />
    </>
  );
}
