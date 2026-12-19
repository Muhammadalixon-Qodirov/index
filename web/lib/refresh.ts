"use server";

import { updateTag } from "next/cache";
import { PUBLIC } from "./api";
import { me } from "./closed";

/** E'lon qilingan yoki qaytarib olingan natija ochiq sahifalarda kesh muddatini kutmasdan almashadi. */
export async function refreshPublic(): Promise<void> {
  if ((await me())?.permissions.includes("runs.publish")) updateTag(PUBLIC);
}
