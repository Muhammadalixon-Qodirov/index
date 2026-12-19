import "server-only";
import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { api, type Run } from "./api.ts";
import { isLang, translator, type Lang, type Key, type T } from "./i18n.ts";

export interface Props<P = object> {
  params: Promise<{ lang: string } & P>;
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}

export interface Ctx<P> { lang: Lang; t: T; year: number; run: Run; params: P; q: (key: string) => string; many: (key: string) => string[] }

/** Har bir sahifaga umumiy: til, yagona yil tanlovi va rasmiy sikl. */
export async function context<P>(props: Props<P>): Promise<Ctx<P>> {
  const [params, search, { run }] = await Promise.all([props.params, props.searchParams, api.overview()]);
  if (!isLang(params.lang)) notFound();
  const many = (key: string) => [search[key] ?? []].flat().map((v) => v.trim().slice(0, 200));
  const q = (key: string) => many(key)[0] ?? "";
  const y = Number(q("year"));
  const year = Number.isInteger(y) && y >= run.first_year && y <= run.last_year ? y : run.last_year;
  return { lang: params.lang, t: translator(params.lang), year, run, params, q, many };
}

/** Sahifa sarlavhasi tanlangan tilda. */
export const titled = (key: Key) => async ({ params }: Props): Promise<Metadata> => {
  const { lang } = await params;
  return isLang(lang) ? { title: translator(lang)(key) } : {};
};
