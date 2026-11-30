// Connections that never finished their TLS handshake (CN "UNDEF"): scans, clients without a
// valid certificate. A user connecting is listed only for the second it takes, then leaves.
// What each one was comes from OpenVPN's own log lines (agent 0.1.11).
import { Alert, Button, Card } from "@heroui/react";
import { useState } from "react";
import { DateRange, Pager, usePaged } from "./History";
import type { Filters } from "./History";
import { F, PRESETS, addr, duration, usePref } from "./lib";
import type { Preset, Probe, Probes, Range, Status } from "./lib";
import { Badge, CountryCards, CountryTag, DataTable, Icon, Panel, ProfileTag, Search, Segmented, ServerTag } from "./ui";
import type { Col, Sort } from "./ui";

const PROBE_PRESETS: Preset[] = ["24h", "7d", "30d", "90d"];

// The kinds the agent reads from OpenVPN's log, the ones worth a look first. "" = no log line about it.
// warning: someone with our CA's certificate or config, i.e. probably a user to help.
const KINDS: { id: string; label: string; tone: "danger" | "warning" | "default"; help: string }[] = [
  { id: "cert", label: "Certificate rejected", tone: "warning", help: "OpenVPN refused the certificate (expired, revoked, ...): a user or device to fix" },
  { id: "stalled", label: "Valid certificate, TLS stuck", tone: "warning", help: "Sent a certificate our CA signed, but the TLS handshake did not finish in time: a user with a bad network" },
  { id: "tls-crypt", label: "No tls-crypt key", tone: "danger", help: "Packets not sealed with the server's tls-crypt key: a scan, or an old .ovpn file" },
  { id: "not-openvpn", label: "Scan (not OpenVPN)", tone: "danger", help: "Sent something that is not OpenVPN (HTTP, TLS, ...) to the port: a scanner" },
  { id: "timeout", label: "Timed out", tone: "default", help: "Opened, but nothing came within the TLS time limit (60 s): a silent scan or a stuck client, the log does not tell which" },
  { id: "reset", label: "Closed", tone: "default", help: "Opened and closed before the TLS handshake: usually a port check" },
  { id: "unknown", label: "Unknown", tone: "default", help: "No OpenVPN log line about it: agent older than 0.1.11, or the lines left OpenVPN's log cache" },
];
const kindOf = (k?: string) => KINDS.find((x) => x.id === (k || "unknown"))!;

export function ProbeLog({ server, multi, profiles, agents }: { server: string; multi: boolean; profiles: string[]; agents: Status["agents"] }) {
  // without the connect history a user seen mid-handshake before 0.1.9 may still be listed here
  const unchecked = agents.filter((a) => (!server || a.name === server) && a.logins !== "on");
  const noKinds = agents.filter((a) => (!server || a.name === server) && a.ok && a.failures !== "on");
  const [kind, setKind] = useState("");
  const [preset, setPreset] = usePref<Preset>("ppreset", "7d");
  const [range, setRange] = useState<Range>({ preset: PROBE_PRESETS.includes(preset) && preset in PRESETS ? preset : "7d" });
  const [q, setQ] = useState("");
  const [country, setCountry] = useState("");
  const [sort, setSort] = usePref<Sort>("sort.probes", { k: "start", dir: -1 });
  const filters: Filters = { range, q, server, country, proto: "", profile: "", plat: "", alerts: false };
  const r = usePaged<Probes>("api/probes", filters, sort, kind ? { kind } : {});
  const s = r.data?.summary;

  const cols: Col<Probe>[] = [
    { id: "start", label: "Start", cell: (x) => <span className="num whitespace-nowrap">{F.abs.format(Date.parse(x.start))}</span> },
    { id: "kind", label: "What it was", cell: (x) => {
      const k = kindOf(x.kind);
      return (
        <span className="flex flex-wrap items-center gap-1.5" title={[k.help, x.reason && `OpenVPN: ${x.reason}`].filter(Boolean).join("\n")}>
          <Badge tone={k.tone}>{k.label}</Badge>
          {x.cn && <span className="mono text-xs">{x.cn}</span>}
          {x.kind === "cert" && x.reason && <span className="text-xs text-muted">{x.reason}</span>}
        </span>
      );
    } },
    { id: "real", label: "Real IP:port", cell: (x) => <span className="flex items-center"><CountryTag cc={x.country} /><span className="mono font-medium">{addr(x.real_ip, x.real_port)}</span></span> },
    ...(multi ? [{ id: "server", label: "Server", cell: (x: Probe) => <ServerTag name={x.server} /> }] : []),
    { id: "profile", label: "Reached", cell: (x) => <span title="The OpenVPN server (port) it connected to, not who it is"><ProfileTag name={x.profile} profiles={profiles} /></span> },
    { id: "proto", label: "Proto", cell: (x) => x.proto.toUpperCase() },
    { id: "dur", label: "Seen for", num: true, cell: (x) => duration((Date.parse(x.end) - Date.parse(x.start)) / 1000) },
    { id: "end", label: "Last seen", cell: (x) => <span className="num whitespace-nowrap text-muted">{F.abs.format(Date.parse(x.end))}</span> },
  ];

  return (
    <div className="grid min-w-0 gap-4">
      {noKinds.map((a) => (
        <Alert key={"k" + a.name} status="warning">
          <Alert.Indicator />
          <Alert.Content><Alert.Title>
            What the attempts were is not known{multi ? ` on ${a.name}` : ""}: it comes from OpenVPN's log, read by agent 0.1.11 or newer (this one: {a.version ?? "?"})
          </Alert.Title></Alert.Content>
        </Alert>
      ))}
      {unchecked.map((a) => (
        <Alert key={a.name} status="warning">
          <Alert.Indicator />
          <Alert.Content><Alert.Title>
            Not checked against the connect history{multi ? ` on ${a.name}` : ""}: {!a.logins ? "agent not answering"
              : a.logins === "off" ? "the agent has no data/log mounted (or is older than 0.1.10)" : a.logins}
          </Alert.Title></Alert.Content>
        </Alert>
      ))}
      <Card className="gap-3">
        <div className="flex flex-wrap items-center gap-3">
          <Segmented label="Time range" value={"preset" in range ? range.preset : ""} options={PROBE_PRESETS}
            onChange={(v) => { setRange({ preset: v as Preset }); setPreset(v as Preset); }} />
          <DateRange range={range} onChange={setRange} />
          <span className="ml-auto">
            <Button size="sm" variant="secondary" onPress={() => location.assign(r.csvURL())}><Icon name="download" className="size-4" />Export CSV</Button>
          </span>
        </div>
        <div className="flex flex-wrap items-center gap-3">
          <Search value={q} onChange={setQ} placeholder="Real IP" className="w-64 max-sm:w-full" />
          <span className="text-xs text-muted">
            Connections to the OpenVPN ports that never logged in. What each was comes from OpenVPN's log (hover for its words),
            including the ones too short for a poll to see. Whatever logged in (connect history) is a user, not listed here.
            Reached = the OpenVPN server (port), not who it is.
          </span>
        </div>
      </Card>
      {s && Object.keys(s.kinds ?? {}).length > 0 && (
        <Panel title="What they were" actions={<span className="text-xs text-muted">from OpenVPN's log · a card filters the list</span>}>
          <ul className={`grid grid-cols-[repeat(auto-fill,minmax(210px,1fr))] gap-2 ${r.loading ? "stale" : ""}`}>
            {KINDS.map((k) => {
              const n = s.kinds?.[k.id === "unknown" ? "" : k.id] ?? 0;
              if (!n) return null;
              return (
                <li key={k.id}>
                  <button type="button" aria-pressed={kind === k.id} title={k.help} onClick={() => setKind(kind === k.id ? "" : k.id)}
                    className={`flex w-full cursor-pointer flex-col items-start gap-1 rounded-xl border px-3 py-2 text-left transition-colors ${kind === k.id ? "border-accent bg-accent-soft" : "border-border hover:bg-default"}`}>
                    <Badge tone={k.tone}>{k.label}</Badge>
                    <span className="num text-sm">{n.toLocaleString("en-GB")} {n === 1 ? "attempt" : "attempts"}</span>
                  </button>
                </li>
              );
            })}
          </ul>
        </Panel>
      )}
      {s && s.countries.length > 0 && (
        <Panel title="Where they come from" actions={<span className="num text-sm text-muted">{s.attempts.toLocaleString("en-GB")} attempts · {s.ips} IPs</span>}>
          <CountryCards items={s.countries.map(({ bytes: _, ...c }) => c)} value={country} onPick={setCountry} stale={r.loading} units={["IP", "attempt"]} />
        </Panel>
      )}
      <Panel title="Not authenticated" flush>
        <DataTable label="Connections not authenticated" cols={cols} rows={r.data?.probes ?? []} stale={r.loading || !!r.error}
          rowId={(x) => `${x.instance}|${x.start}|${x.real_ip}|${x.real_port}`} sort={sort} onSort={setSort} descFirst={["start", "end", "dur"]}
          rowClass={() => "row-alert"} empty={r.error || (!r.data ? "Loading…" : "No attempt in this range")} />
        <Pager page={r.page} total={s?.attempts ?? 0} onPage={r.setPage} />
      </Panel>
    </div>
  );
}
