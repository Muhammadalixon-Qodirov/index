import { ActionForm } from "@/components/action";
import { Head, Section } from "@/components/ui";
import { closed, member, titledC } from "@/lib/closed";
import { num, when } from "@/lib/format";
import type { Props } from "@/lib/page";

export const generateMetadata = titledC("account");
interface Key { id: number; name: string; prefix: string; hourly_limit: number; last_used: string | null; revoked_at: string | null }

export default async function Page(props: Props) {
  const { lang, t, c, user, can } = await member(props, "/account");
  const keys = can("api_keys") ? await closed<Key[]>("/me/api-keys") : [];
  return (
    <>
      <Head title={c("account")}>{user.full_name}, {c(user.role)}. {c("loginName")}: {user.login}</Head>
      <Section title={c("changePassword")} note={`${c("passwordRule")}.`}>
        <ActionForm lang={lang} path="/auth/password" submit={c("save")} done={c("passwordChanged")}>
          <label className="field">{c("currentPassword")}<input type="password" name="current_password" required autoComplete="current-password" /></label>
          <label className="field">{c("newPassword")}<input type="password" name="new_password" required minLength={12} autoComplete="new-password" /></label>
        </ActionForm>
      </Section>
      {can("api_keys") && (
        <Section title={c("apiKeys")} note={c("apiKeysText")}>
          {keys.length > 0 && <div className="scroll"><table>
            <thead><tr><th>{t("name")}</th><th>{c("apiKeys")}</th><th className="n">{c("hourly")}</th><th>{c("when")}</th><th>{c("state")}</th></tr></thead>
            <tbody>{keys.map((k) => <tr key={k.id}><th scope="row">{k.name}</th><td className="mono">{k.prefix}…</td><td className="n">{num(k.hourly_limit, lang, 0)}</td><td>{when(k.last_used)}</td>
              <td>{k.revoked_at ? c("revoked") : <ActionForm lang={lang} path={`/me/api-keys/${k.id}`} method="DELETE" submit={c("revoke")} confirm={`${c("revoke")}? ${k.name}`} danger />}</td></tr>)}</tbody>
          </table></div>}
          <ActionForm lang={lang} path="/me/api-keys" submit={c("create")} reveal="key" revealNote={c("keyOnce")}><label className="field">{c("keyName")}<input name="name" required /></label></ActionForm>
        </Section>
      )}
    </>
  );
}
