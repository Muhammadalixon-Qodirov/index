import { redirect } from "next/navigation";
import { LoginForm } from "@/components/action";
import { Head } from "@/components/ui";
import { cabinetText } from "@/lib/cabinet-text";
import { me, titledC } from "@/lib/closed";
import { isLang } from "@/lib/i18n";
import type { Props } from "@/lib/page";
import { notFound } from "next/navigation";

export const generateMetadata = titledC("login");

export default async function Page(props: Props) {
  const [{ lang }, { next }] = await Promise.all([props.params, props.searchParams]);
  if (!isLang(lang)) notFound();
  // Faqat kabinet ichidagi manzil qabul qilinadi: kirishdan keyin boshqa saytga o'tib bo'lmaydi.
  const path = typeof next === "string" && /^\/cabinet(\/[a-z]+)?$/.test(next) ? next : "/cabinet";
  if (await me()) redirect(`/${lang}${path}`);
  const c = cabinetText(lang);
  return (
    <>
      <Head title={c("login")}>{c("loginLead")}</Head>
      <section className="section" style={{ width: "fit-content", maxWidth: "100%" }}><LoginForm lang={lang} next={`/${lang}${path}`} /></section>
    </>
  );
}
