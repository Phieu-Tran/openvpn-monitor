// Create VPN: pick a cluster (a profile on a server), type an email, and the dash asks that
// cluster's API to issue a VPN for it (POST {"email": ...}, sent by the dash, not by this
// browser). A login creates in the clusters it may see, and is told why a request failed (no
// API set, the API's status). Admins set each cluster's API here; its address and the text it
// answered are theirs only. After a VPN is created in a cluster, the next there waits a minute.
import { Alert, Button, Input, Label, TextField } from "@heroui/react";
import { useEffect, useState } from "react";
import { F, postJSON, useJSON, usePref } from "./lib";
import type { Me } from "./lib";
import { Badge, DataTable, Panel, ProfileTag, ServerTag } from "./ui";
import type { Col, Sort } from "./ui";

interface Issue { id: number; t: string; user: string; cluster: string; email: string; ok: boolean; detail: string }
interface Cluster { cluster: string; wait: number; set: boolean; url?: string } // set: has an API; url: admins only
interface State { clusters: Cluster[]; every: number; issues: Issue[] }
interface Result { ok: boolean; wait: number; status: string; response?: string } // response: admins only

const split = (c: string) => { const i = c.indexOf("/"); return [c.slice(0, i), c.slice(i + 1)] as const; };

function ClusterTag({ cluster, profiles }: { cluster: string; profiles: string[] }) {
  const [sv, profile] = split(cluster);
  return <span className="inline-flex items-center gap-1"><ServerTag name={sv} /><ProfileTag name={profile} profiles={profiles} /></span>;
}

// One cluster's API (admins): its address, saved on its own.
function ApiRow({ c, profiles, onSaved }: { c: Cluster; profiles: string[]; onSaved: () => void }) {
  const [typed, setTyped] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const url = typed ?? c.url ?? "";
  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await postJSON("api/admin/vpn-issue", { cluster: c.cluster, url });
      setTyped(undefined);
      onSaved();
    } catch (e) { setError((e as Error).message); }
    setBusy(false);
  };
  return (
    <li className="border-t border-border py-2 first:border-t-0">
      <form onSubmit={save} className="flex flex-wrap items-center gap-x-3 gap-y-2">
        <span className="w-64 max-w-full"><ClusterTag cluster={c.cluster} profiles={profiles} /></span>
        <TextField aria-label={`API of ${c.cluster}`} value={url} onChange={setTyped} className="min-w-64 grow">
          <Input variant="secondary" placeholder="not set: nobody can create a VPN here" autoComplete="off" spellCheck={false} className="mono" />
        </TextField>
        <Button type="submit" size="sm" variant="secondary" isPending={busy} isDisabled={typed === undefined || typed === (c.url ?? "")}>Save</Button>
        {error && <span role="alert" className="basis-full text-xs text-danger">{error}</span>}
      </form>
    </li>
  );
}

export function CreateVPN({ me, profiles }: { me: Me; profiles: string[] }) {
  const admin = me.role === "admin";
  const [rev, setRev] = useState(0);
  const s = useJSON<State>(`vpn-${rev}`, () => "api/vpn-issue", 15000);
  const [sort, setSort] = useState<Sort>({ k: "t", dir: -1 });
  const clusters = s.data?.clusters ?? [];

  const [saved, setCluster] = usePref("vpn.cluster", "");
  const picked = clusters.find((c) => c.cluster === saved) ?? (clusters.length === 1 ? clusters[0] : undefined);

  // once a minute per cluster: the dash says how long to wait, the button counts it down
  const [at, setAt] = useState(Date.now());
  const [now, setNow] = useState(Date.now());
  useEffect(() => { setAt(Date.now()); setNow(Date.now()); }, [s.data]);
  useEffect(() => { const t = setInterval(() => setNow(Date.now()), 500); return () => clearInterval(t); }, []);
  const wait = picked ? Math.max(0, Math.ceil(picked.wait - (now - at) / 1000)) : 0;

  const [email, setEmail] = useState("");
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<Result & { email: string; cluster: string }>();
  const [error, setError] = useState("");
  const create = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!picked) return;
    setBusy(true);
    setError("");
    setResult(undefined);
    try {
      const r = await postJSON<Result>("api/vpn-issue", { cluster: picked.cluster, email: email.trim() });
      setResult({ ...r, email: email.trim(), cluster: picked.cluster });
      if (r.ok) setEmail("");
    } catch (e) { setError((e as Error).message); }
    setRev((n) => n + 1);
    setBusy(false);
  };

  const key = (x: Issue) => (sort.k === "email" ? x.email : sort.k === "user" ? x.user : sort.k === "cluster" ? x.cluster : sort.k === "ok" ? String(x.ok) : x.t);
  const rows = [...(s.data?.issues ?? [])].sort((a, b) => key(a).localeCompare(key(b)) * sort.dir);
  const cols: Col<Issue>[] = [
    { id: "t", label: "Time", cell: (x) => <span className="num whitespace-nowrap">{F.abs.format(Date.parse(x.t))}</span> },
    { id: "cluster", label: "Cluster", cell: (x) => <ClusterTag cluster={x.cluster} profiles={profiles} /> },
    { id: "email", label: "Email", cell: (x) => <span className="mono">{x.email}</span> },
    ...(admin ? [{ id: "user", label: "Asked by", cell: (x: Issue) => <span className="mono">{x.user}</span> }] : []),
    { id: "ok", label: "Result", cell: (x) => <span className="flex items-center gap-2"><Badge tone={x.ok ? "success" : "danger"}>{x.ok ? "Created" : "Failed"}</Badge><span className="text-xs text-muted">{x.detail}</span></span> },
  ];

  return (
    <div className="grid min-w-0 gap-4">
      {admin && (
        <Panel title="API of each cluster" actions={<span className="text-xs text-muted">admins only · users never see an address</span>}>
          <div className="grid gap-2">
            <ul className={s.loading ? "stale" : ""}>
              {clusters.map((c) => <ApiRow key={c.cluster} c={c} profiles={profiles} onSaved={() => setRev((n) => n + 1)} />)}
              {s.data && !clusters.length && <li className="py-4 text-center text-sm text-muted">No cluster known yet: none of the agents has answered.</li>}
            </ul>
            <p className="text-xs text-muted">
              The dash host calls a cluster's address: <code className="mono">POST</code>, <code className="mono">Content-Type: application/json</code>,
              body <code className="mono">{'{"email":"<the address typed below>"}'}</code>, so it has to be reachable from the dash host.
              A login creates VPNs in the clusters it may see (Accounts). A cluster left empty cannot create: asking there fails with "no API set".
            </p>
          </div>
        </Panel>
      )}

      <Panel title="Create a VPN" actions={<span className="text-xs text-muted">after a VPN is created in a cluster, the next one there waits a minute</span>}>
        <form onSubmit={create} className="grid gap-4">
          <div className="grid gap-2">
            <span className="text-sm font-medium">Cluster</span>
            <div role="radiogroup" aria-label="Cluster" className="flex flex-wrap gap-2">
              {clusters.map((c) => (
                <button key={c.cluster} type="button" role="radio" aria-checked={picked?.cluster === c.cluster} onClick={() => { setCluster(c.cluster); setResult(undefined); setError(""); }}
                  className={`flex cursor-pointer items-center gap-2 rounded-xl border px-2.5 py-1.5 transition-colors ${picked?.cluster === c.cluster ? "border-accent bg-accent-soft" : "border-border hover:bg-default"}`}>
                  <ClusterTag cluster={c.cluster} profiles={profiles} />
                  {!c.set && <span className="text-xs text-muted">no API set</span>}
                </button>
              ))}
              {s.data && !clusters.length && <span className="text-sm text-muted">{admin ? "No cluster known yet." : "This login has no cluster: an admin ticks them on the Accounts page."}</span>}
            </div>
          </div>
          <div className="flex flex-wrap items-end gap-3">
            <TextField name="email" type="email" value={email} onChange={setEmail} isRequired className="w-full max-w-md">
              <Label>Email of the person who gets the VPN</Label>
              <Input variant="secondary" placeholder="name@example.com" autoComplete="off" />
            </TextField>
            <Button type="submit" isPending={busy} isDisabled={!picked || wait > 0}>
              {wait > 0 ? <span className="num">Wait {wait} s</span> : "Create"}
            </Button>
          </div>
          {(error || s.error) && <Alert status="danger" role="alert"><Alert.Indicator /><Alert.Content><Alert.Title>{error || s.error}</Alert.Title></Alert.Content></Alert>}
          {result && (
            <Alert status={result.ok ? "success" : "danger"} role={result.ok ? "status" : "alert"}><Alert.Indicator /><Alert.Content>
              <Alert.Title>
                {result.ok ? `Created for ${result.email} in ${result.cluster}` : `Failed: no VPN was created for ${result.email} in ${result.cluster}`} · {result.status}
              </Alert.Title>
              {result.response && <Alert.Description><pre className="mono mt-1 max-h-60 overflow-auto whitespace-pre-wrap break-all">{result.response}</pre></Alert.Description>}
            </Alert.Content></Alert>
          )}
        </form>
      </Panel>

      <Panel title={admin ? "Requests" : "My requests"} actions={<span className="text-xs text-muted">last 200 · kept as long as the history</span>} flush>
        <DataTable label="VPN requests" cols={cols} rows={rows} rowId={(x) => String(x.id)} sort={sort} onSort={setSort}
          descFirst={["t"]} rowClass={(x) => (x.ok ? "" : "row-alert")} stale={s.loading || !!s.error}
          empty={s.error || (!s.data ? "Loading…" : "No request yet")} />
      </Panel>
    </div>
  );
}
