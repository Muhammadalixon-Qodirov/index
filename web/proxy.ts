import { NextResponse, type NextRequest } from "next/server";
import { LANGS } from "./lib/i18n.ts";

// Til doim manzilda ko'rinadi: /uz/..., /ru/..., /en/...
export function proxy(req: NextRequest) {
  const { pathname } = req.nextUrl;
  if (LANGS.some((l) => pathname === `/${l}` || pathname.startsWith(`/${l}/`))) return;
  const wanted = req.headers.get("accept-language")?.slice(0, 2).toLowerCase();
  const url = req.nextUrl.clone();
  url.pathname = `/${LANGS.find((l) => l === wanted) ?? "uz"}${pathname === "/" ? "" : pathname}`;
  return NextResponse.redirect(url);
}

export const config = { matcher: ["/((?!api|_next|.*\\..*).*)"] };
