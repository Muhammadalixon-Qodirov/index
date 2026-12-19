"use server";

import { updateTag } from "next/cache";
import { PUBLIC } from "./api";
import { me } from "./closed";

/** E'lon qilingan, qaytarib olingan natija yoki yuborilgan hujjat ochiq sahifalarda kesh muddatini kutmasdan almashadi. */
export async function refreshPublic(): Promise<void> {
  const perms = (await me())?.permissions ?? [];
  if (perms.includes("runs.publish") || perms.includes("assignments.manage")) updateTag(PUBLIC);
}
