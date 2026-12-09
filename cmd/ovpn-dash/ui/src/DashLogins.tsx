// Who logged in to this dashboard (data/users), newest first, kept as long as the history.
import { useState } from "react";
import { F, useJSON } from "./lib";
import { Badge, DataTable, Panel } from "./ui";
import type { Col, Sort } from "./ui";

interface DashLogin { id: number; t: string; user: string; ip: string; ok: boolean }

export function DashLogins() {
  const r = useJSON<{ logins: DashLogin[] }>("dash-logins", () => "api/admin/dash-logins", 30000);
  const [sort, setSort] = useState<Sort>({ k: "t", dir: -1 });
  const key = (x: DashLogin) => (sort.k === "user" ? x.user : sort.k === "ip" ? x.ip : sort.k === "ok" ? String(x.ok) : x.t);
  const rows = [...(r.data?.logins ?? [])].sort((a, b) => key(a).localeCompare(key(b)) * sort.dir);
  const cols: Col<DashLogin>[] = [
    { id: "t", label: "Time", cell: (x) => <span className="num whitespace-nowrap">{F.abs.format(Date.parse(x.t))}</span> },
    { id: "user", label: "User", cell: (x) => <span className="mono">{x.user}</span> },
    { id: "ip", label: "From IP", cell: (x) => <span className="mono">{x.ip}</span> },
    { id: "ok", label: "Result", cell: (x) => <Badge tone={x.ok ? "success" : "danger"}>{x.ok ? "Logged in" : "Wrong user or password"}</Badge> },
  ];
  return (
    <Panel title="Dashboard logins" actions={<span className="text-xs text-muted">last 1000 attempts · kept as long as the history</span>} flush>
      <DataTable label="Dashboard logins" cols={cols} rows={rows} rowId={(x) => String(x.id)} sort={sort} onSort={setSort}
        descFirst={["t"]} rowClass={(x) => (x.ok ? "" : "row-alert")} stale={r.loading || !!r.error}
        empty={r.error || (!r.data ? "Loading…" : "No login yet")} />
    </Panel>
  );
}
