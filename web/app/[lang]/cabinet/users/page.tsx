import { ActionForm } from "@/components/action";
import { Badge } from "@/components/cabinet";
import { Head, Section } from "@/components/ui";
import { api } from "@/lib/api";
import type { CKey } from "@/lib/cabinet-text";
import { closed, member, ROLES, titledC, type Org, type User } from "@/lib/closed";
import { when } from "@/lib/format";
import { nm } from "@/lib/i18n";
import type { Props } from "@/lib/page";

export const generateMetadata = titledC("users");
const KINDS = ["ministry", "agency", "khokimiyat", "research", "other"];

export default async function Page(props: Props) {
  const { lang, t, c, user } = await member(props, "/users", "users.manage");
  const [users, orgs, regions, executors] = await Promise.all([closed<User[]>("/admin/users"), closed<Org[]>("/admin/orgs"), api.regions(), api.executors()]);
  const region = (v?: number | null) => <label className="field">{t("region")}<select name="region" data-type="number" data-initial={v ?? ""} defaultValue={v ?? ""}><option value="">—</option>{regions.map((r) => <option key={r.soato} value={r.soato}>{nm(r.name, lang)}</option>)}</select></label>;
  const org = (v?: number | null) => <label className="field">{c("org")}<select name="org_id" data-type="number" data-initial={v ?? ""} defaultValue={v ?? ""}><option value="">—</option>{orgs.map((o) => <option key={o.id} value={o.id}>{o.name}</option>)}</select></label>;
  const role = (v: string) => <label className="field">{c("role")}<select name="role" data-initial={v} defaultValue={v}>{ROLES.map((r) => <option key={r} value={r}>{c(r)}</option>)}</select></label>;
  return (
    <>
      <Head title={c("users")} />
      <Section title={`${c("total")}: ${users.length}`}>
        <div className="scroll"><table>
          <thead><tr><th>{c("fullName")}</th><th>{c("loginName")}</th><th>{c("role")}</th><th>{c("org")}, {t("region").toLowerCase()}</th><th>{c("lastLogin")}</th><th>{c("state")}</th><th>{c("edit")}</th></tr></thead>
          <tbody>{users.map((u) => (
            <tr key={u.id}><th scope="row">{u.full_name}</th><td>{u.login}</td><td>{c(u.role)}</td>
              <td>{[orgs.find((o) => o.id === u.org_id)?.name, u.region && nm(regions.find((r) => r.soato === u.region)!.name, lang)].filter(Boolean).join(", ") || "—"}</td>
              <td>{u.last_login_at ? when(u.last_login_at) : c("never")}</td><td><Badge level={u.locked ? "bad" : u.active ? "good" : "calm"}>{c(u.locked ? "locked" : u.active ? "active" : "inactive")}</Badge></td>
              <td>{u.id !== user.id && <details className="more"><summary>{c("open")}</summary>
                <ActionForm key={`${u.role}${u.active}${u.locked}${u.region}${u.org_id}`} lang={lang} path={`/admin/users/${u.id}`} method="PATCH" submit={c("save")} onlyChanged className="stack">
                  {role(u.role)}{region(u.region)}{org(u.org_id)}
                  <label><input type="checkbox" name="active" defaultChecked={u.active} data-initial={String(u.active)} /> {c("active")}</label>
                  {u.locked && <label><input type="checkbox" name="unlock" data-initial="false" /> {c("unlock")}</label>}
                </ActionForm></details>}</td></tr>
          ))}</tbody></table></div>
      </Section>
      <Section title={c("newUser")} note={c("roleRule")}>
        <ActionForm lang={lang} path="/admin/users" submit={c("create")}>
          <label className="field">{c("fullName")}<input name="full_name" required /></label>
          <label className="field">{c("loginName")}<input name="login" required pattern="[a-z0-9._\-]{3,64}" autoCapitalize="none" autoComplete="off" /></label>
          <label className="field">{c("password")}<input name="password" type="password" required minLength={12} autoComplete="new-password" title={c("passwordRule")} /></label>
          {role("researcher")}{region()}{org()}
          <p className="note" style={{ flexBasis: "100%" }}>{c("password")}: {c("passwordRule").toLowerCase()}.</p>
        </ActionForm>
      </Section>
      <Section title={c("orgs")}>
        <div className="scroll"><table><thead><tr><th>{t("name")}</th><th>{c("kind")}</th><th>{c("orgExecutor")}</th><th className="n">{c("users")}</th></tr></thead>
          <tbody>{orgs.map((o) => <tr key={o.id}><th scope="row">{o.name}</th><td>{c(`o_${o.kind}` as CKey)}</td><td>{o.executor ? nm(executors.find((e) => e.code === o.executor)!.name, lang) : "—"}</td><td className="n">{o.users}</td></tr>)}</tbody></table></div>
        <h3>{c("newOrg")}</h3>
        <ActionForm lang={lang} path="/admin/orgs" submit={c("create")}>
          <label className="field wide">{t("name")}<input name="name" required /></label>
          <label className="field">{c("kind")}<select name="kind">{KINDS.map((k) => <option key={k} value={k}>{c(`o_${k}` as CKey)}</option>)}</select></label>{region()}
          <label className="field wide">{c("orgExecutor")}<select name="executor"><option value="">—</option>{executors.map((e) => <option key={e.code} value={e.code}>{nm(e.name, lang)}</option>)}</select></label>
          <p className="note" style={{ flexBasis: "100%" }}>{c("orgExecutorNote")}</p>
        </ActionForm>
      </Section>
    </>
  );
}
