// The login in use (its role, its clusters, a new password) and, for admins, every login:
// add one, make it an admin or a user, tick the clusters a user may see, new password, delete.
import { Alert, Button, Card, FieldError, Input, Label, Separator, TextField } from "@heroui/react";
import { useState } from "react";
import { postJSON, useJSON } from "./lib";
import type { Live, Me } from "./lib";
import { Badge, ProfileTag, Segmented, ServerTag } from "./ui";
import { SettingsSection } from "./ui/blocks/settings-section/component";

interface Account { name: string; role: "admin" | "user"; allow: string[] | null }
interface Draft { name: string; isNew: boolean; password: string; again: string; role: "admin" | "user"; allow: string[] }

// Repeat: the new password typed a second time; the form does not send until both match,
// so a typo cannot lock anyone out.
const Repeat = ({ name, value, onChange, password, isRequired }: { name: string; value: string; onChange: (v: string) => void; password: string; isRequired?: boolean }) => (
  <TextField name={name} type="password" value={value} onChange={onChange} isRequired={isRequired}
    validate={(v) => (v === password ? null : "Not the same as the new password")}>
    <Label>Repeat the new password</Label><Input variant="secondary" autoComplete="new-password" />
    <FieldError />
  </TextField>
);

const Note = ({ tone, children }: { tone: "danger" | "success" | "warning"; children: string }) => (
  <Alert status={tone} role={tone === "danger" ? "alert" : "status"}><Alert.Indicator /><Alert.Content><Alert.Title>{children}</Alert.Title></Alert.Content></Alert>
);

// A cluster is one profile on one server, written "server/profile".
const split = (c: string) => { const i = c.indexOf("/"); return [c.slice(0, i), c.slice(i + 1)] as const; };

function Clusters({ list, profiles }: { list: string[]; profiles: string[] }) {
  if (!list.length) return <Badge tone="warning">no cluster: sees nothing</Badge>;
  const servers = [...new Set(list.map((c) => split(c)[0]))].sort();
  return (
    <span className="flex flex-wrap items-center gap-x-4 gap-y-1.5">
      {servers.map((sv) => (
        <span key={sv} className="inline-flex flex-wrap items-center gap-1">
          <ServerTag name={sv} />
          {list.filter((c) => split(c)[0] === sv).sort().map((c) => <ProfileTag key={c} name={split(c)[1]} profiles={profiles} />)}
        </span>
      ))}
    </span>
  );
}

function Password({ me }: { me: Me }) {
  const [old, setOld] = useState("");
  const [next, setNext] = useState("");
  const [again, setAgain] = useState("");
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState<{ tone: "danger" | "success"; text: string }>();
  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (next !== again) return; // the form shows why
    setBusy(true);
    try {
      await postJSON("api/password", { old, new: next });
      setOld(""); setNext(""); setAgain("");
      setNote({ tone: "success", text: "Password changed. Other browsers logged in as you have to log in again." });
    } catch (e) { setNote({ tone: "danger", text: (e as Error).message }); }
    setBusy(false);
  };
  return (
    <form onSubmit={submit}>
      <SettingsSection title="Password" description="8 characters or more, typed twice. Other browsers logged in as you have to log in again."
        footer={<Button type="submit" isPending={busy}>Change password</Button>}>
        {/* lets a password manager file the new password under the right login */}
        <input type="text" name="username" autoComplete="username" value={me.user} readOnly hidden />
        <div className="grid max-w-sm gap-3">
          <TextField name="current" type="password" value={old} onChange={setOld} isRequired>
            <Label>Current password</Label><Input variant="secondary" autoComplete="current-password" />
          </TextField>
          <TextField name="new" type="password" value={next} onChange={setNext} isRequired minLength={8}>
            <Label>New password</Label><Input variant="secondary" autoComplete="new-password" />
            <FieldError />
          </TextField>
          <Repeat name="new-again" value={again} onChange={setAgain} password={next} isRequired />
        </div>
        {note && <Note tone={note.tone}>{note.text}</Note>}
      </SettingsSection>
    </form>
  );
}

// Picker: per server, a box per profile; "all" and "none" for the whole server.
function ClusterPicker({ known, value, onChange, profiles }: { known: string[]; value: string[]; onChange: (v: string[]) => void; profiles: string[] }) {
  const servers = [...new Set(known.map((c) => split(c)[0]))];
  const set = (list: string[], on: boolean) => onChange(on ? [...new Set([...value, ...list])] : value.filter((c) => !list.includes(c)));
  if (!known.length) return <p className="text-sm text-muted">No cluster known yet: none of the agents has answered.</p>;
  return (
    <div className="grid gap-3">
      {servers.map((sv) => {
        const mine = known.filter((c) => split(c)[0] === sv);
        return (
          <fieldset key={sv} className="rounded-xl border border-border px-3 py-2">
            <legend className="flex items-center gap-2 px-1 text-sm">
              <ServerTag name={sv} />
              <button type="button" className="cursor-pointer text-xs text-accent underline-offset-2 hover:underline" onClick={() => set(mine, true)}>all</button>
              <button type="button" className="cursor-pointer text-xs text-accent underline-offset-2 hover:underline" onClick={() => set(mine, false)}>none</button>
            </legend>
            <div className="flex flex-wrap gap-x-4 gap-y-2 py-1">
              {mine.map((c) => (
                <label key={c} className="flex cursor-pointer items-center gap-1.5">
                  <input type="checkbox" className="size-4 accent-(--accent)" checked={value.includes(c)} onChange={(e) => set([c], e.target.checked)} />
                  <ProfileTag name={split(c)[1]} profiles={profiles} />
                </label>
              ))}
            </div>
          </fieldset>
        );
      })}
    </div>
  );
}

function Logins({ me, live, profiles }: { me: Me; live?: Live; profiles: string[] }) {
  const [rev, setRev] = useState(0);
  const r = useJSON<{ users: Account[] }>(`accounts-${rev}`, () => "api/admin/users", 30000);
  const [draft, setDraft] = useState<Draft>();
  const [confirm, setConfirm] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const users = r.data?.users ?? [];
  // every cluster the agents report now, and those already given to someone (its agent may be down)
  const known = [...new Set([...(live?.instances.map((i) => `${i.server}/${i.profile}`) ?? []), ...users.flatMap((u) => u.allow ?? []), ...(draft?.allow ?? [])])].sort();

  const send = async (body: object) => {
    setBusy(true);
    setError("");
    try {
      await postJSON("api/admin/users", body);
      setDraft(undefined);
      setConfirm("");
      setRev((n) => n + 1);
    } catch (e) { setError((e as Error).message); }
    setBusy(false);
  };
  const save = (e: React.FormEvent) => {
    e.preventDefault();
    if (draft && draft.password === draft.again) send({ name: draft.name.trim(), password: draft.password, role: draft.role, allow: draft.role === "user" ? draft.allow : [] });
  };

  return (
    <SettingsSection stacked title="Logins" description="Who may log in to this dashboard. An admin sees every cluster; a user only the clusters ticked for it. A change applies at once; a new password or a deleted login ends that login's sessions."
      footer={!draft && <Button onPress={() => { setError(""); setDraft({ name: "", isNew: true, password: "", again: "", role: "user", allow: [] }); }}>Add a login</Button>}>
      {(error || r.error) && <Note tone="danger">{error || r.error}</Note>}
      <ul className={`text-sm ${r.loading ? "stale" : ""}`}>
        {users.map((u) => (
          <li key={u.name} className="flex flex-wrap items-center gap-x-3 gap-y-2 border-t border-border py-2.5 first:border-t-0">
            <span className="mono min-w-28 font-semibold">{u.name}{u.name === me.user && <span className="ml-1 font-normal text-muted">(you)</span>}</span>
            <Badge tone={u.role === "admin" ? "success" : "default"}>{u.role}</Badge>
            <span className="min-w-0 grow">{u.role === "admin" ? <span className="text-xs text-muted">every cluster</span> : <Clusters list={u.allow ?? []} profiles={profiles} />}</span>
            <Button size="sm" variant="secondary" onPress={() => { setError(""); setConfirm(""); setDraft({ name: u.name, isNew: false, password: "", again: "", role: u.role, allow: u.allow ?? [] }); }}>Edit</Button>
            {confirm === u.name
              ? <Button size="sm" variant="danger" isPending={busy} onPress={() => send({ name: u.name, delete: true })}>Delete {u.name}?</Button>
              : <Button size="sm" variant="ghost" onPress={() => setConfirm(u.name)}>Delete</Button>}
          </li>
        ))}
        {!r.data && !r.error && <li className="py-4 text-center text-muted">Loading…</li>}
      </ul>
      {draft && (
        <form onSubmit={save} className="grid gap-4 rounded-xl border border-border p-4">
          <b className="text-sm">{draft.isNew ? "New login" : `Login ${draft.name}`}</b>
          <div className="grid gap-3 sm:grid-cols-3">
            <TextField name="login-name" value={draft.name} onChange={(name) => setDraft({ ...draft, name })} isRequired isReadOnly={!draft.isNew} autoFocus={draft.isNew}>
              <Label>Name</Label><Input variant="secondary" autoComplete="off" />
            </TextField>
            <TextField name="login-password" type="password" value={draft.password} onChange={(password) => setDraft({ ...draft, password })} isRequired={draft.isNew} minLength={8}>
              <Label>{draft.isNew ? "Password (8 characters or more)" : "New password (empty = keep it)"}</Label><Input variant="secondary" autoComplete="new-password" />
              <FieldError />
            </TextField>
            <Repeat name="login-password-again" value={draft.again} onChange={(again) => setDraft({ ...draft, again })} password={draft.password} isRequired={draft.password !== ""} />
          </div>
          <div className="flex flex-wrap items-center gap-3 text-sm">
            <span>Role</span>
            <Segmented label="Role" value={draft.role} options={["user", "admin"]} onChange={(v) => setDraft({ ...draft, role: v as Draft["role"] })} />
            <span className="text-xs text-muted">{draft.role === "admin" ? "sees every cluster, manages logins and the Create VPN APIs" : "sees only the clusters ticked below, and may create VPNs in them"}</span>
          </div>
          {draft.role === "user" && (
            <div className="grid gap-2">
              <span className="text-sm">May see, and create VPNs in <span className="num text-muted">({draft.allow.length} of {known.length})</span></span>
              <ClusterPicker known={known} value={draft.allow} onChange={(allow) => setDraft({ ...draft, allow })} profiles={profiles} />
            </div>
          )}
          <div className="flex gap-2">
            <Button type="submit" isPending={busy}>Save</Button>
            <Button variant="ghost" onPress={() => { setDraft(undefined); setError(""); }}>Cancel</Button>
          </div>
        </form>
      )}
      <p className="text-xs text-muted">
        If no admin can log in any more, on the dash host: <code className="mono">docker compose exec dash /app -passwd &lt;name&gt;</code> (adds an admin, or sets a login's password).
      </p>
    </SettingsSection>
  );
}

export function Accounts({ me, live, profiles }: { me: Me; live?: Live; profiles: string[] }) {
  const admin = me.role === "admin";
  return (
    <Card className="min-w-0">
      <Card.Content>
        <SettingsSection title="My login" description={admin ? "An admin sees every cluster, manages the logins and the Create VPN APIs." : "You see, and may create VPNs in, these clusters. An admin changes them."}>
          <div className="flex flex-wrap items-center gap-3 text-sm">
            <span className="mono font-semibold">{me.user}</span>
            <Badge tone={admin ? "success" : "default"}>{me.role}</Badge>
            {!admin && <Clusters list={me.allow ?? []} profiles={profiles} />}
          </div>
        </SettingsSection>
        <Separator />
        <Password me={me} />
        {admin && <><Separator /><Logins me={me} live={live} profiles={profiles} /></>}
      </Card.Content>
    </Card>
  );
}
