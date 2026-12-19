import type { Metadata } from "next";
import type { ReactNode } from "react";
import { Logout } from "@/components/action";
import { SideNav } from "@/components/nav";
import { cabinetText, type CKey } from "@/lib/cabinet-text";
import { closed, me, type Notices, type Perm } from "@/lib/closed";
import { isLang } from "@/lib/i18n";

export const metadata: Metadata = { robots: { index: false } };

const MENU: [CKey | "", [CKey, string, Perm?][]][] = [
  ["", [["home", ""], ["assignments", "/assignments", "assignments.ack"], ["documents", "/documents", "assignments.manage"]]],
  ["gAnalysis", [["forecast", "/forecast", "analytics.read"], ["risks", "/risks", "analytics.read"], ["compass", "/compass", "analytics.read"],
    ["scenario", "/scenario", "analytics.read"], ["gaps", "/gaps", "analytics.read"]]],
  ["gData", [["quality", "/quality", "quality.read"], ["entry", "/entry", "data.enter"], ["runs", "/runs", "runs.internal"],
    ["goalposts", "/goalposts", "goalposts.propose"]]],
  ["gAdmin", [["users", "/users", "users.manage"], ["audit", "/audit", "audit.read"], ["account", "/account"]]],
];

export default async function Layout({ children, params }: { children: ReactNode; params: Promise<{ lang: string }> }) {
  const [{ lang }, user] = await Promise.all([params, me()]);
  // Sessiya bo'lmasa, sahifaning o'zi kirish sahifasiga yo'naltiradi.
  if (!user || !isLang(lang)) return children;
  const c = cabinetText(lang);
  // Menyu belgisi yordamchi ma'lumot: u olinmasa ham kabinet ochiladi.
  const unread = user.permissions.includes("assignments.ack") ? (await closed<Notices>("/notices").catch(() => null))?.unread : 0;
  const groups = MENU.map(([title, items]) => ({
    title: title && c(title),
    items: items.filter(([, , perm]) => !perm || user.permissions.includes(perm)).map(([key, path]) => ({ href: `/${lang}/cabinet${path}`, name: c(key), count: key === "assignments" ? unread : 0 })),
  }));
  return (
    <div className="cabinet">
      <div className="rail no-print">
        <div className="who"><b>{user.full_name}</b><span>{c(user.role)}</span><Logout lang={lang} /></div>
        <SideNav label={c("cabinet")} groups={groups} />
      </div>
      <div className="body">{children}</div>
    </div>
  );
}
