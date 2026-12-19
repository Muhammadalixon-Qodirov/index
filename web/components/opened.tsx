"use client";

import { useEffect } from "react";
import type { Lang } from "@/lib/i18n";
import { send } from "@/lib/send";

/** Hujjat haqiqatan ekranda ochilganini yozadi («tanishdim» dan alohida). */
export function Opened({ lang, id }: { lang: Lang; id: number }) {
  useEffect(() => void send(lang, "POST", `/assignments/${id}/open`), [lang, id]);
  return null;
}
