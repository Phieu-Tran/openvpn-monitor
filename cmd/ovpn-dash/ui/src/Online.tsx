import { Card, Skeleton, Tooltip } from "@heroui/react";
import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import { Heatmap, Legend, Sparkline, TimeChart, seriesColor } from "./charts";
import { F, M, H, PRESETS, UNDEF, appName, bytes, countryName, duration, osName, rangeKey, rangeParams, rate, relative, sum, useJSON, usePref, addr } from "./lib";
import type { Heat, Live, LiveRow, Preset, Series, Unstable } from "./lib";
import { Badge, ColumnMenu, CountryCards, CountryTag, DataTable, DeviceIcon, DeviceTag, ICONS, Icon, Panel, ProfileTabs, ProfileTag, Search, Segmented, ServerTag, Toggle, profileColor } from "./ui";
import type { Col, Sort } from "./ui";

const CHART_PRESETS: Preset[] = ["5m", "15m", "30m", "1h", "3h", "6h", "12h", "24h", "7d", "30d", "90d"];

const sortKeys: Record<string, (s: LiveRow) => number | string> = {
  cn: (s) => s.cn, server: (s) => s.server, profile: (s) => s.profile, proto: (s) => s.proto, vpn: (s) => s.vpn_ip,
  real: (s) => (s.country ?? "") + s.real_ip, since: (s) => Date.parse(s.connected_since),
  dur: (s) => -Date.parse(s.connected_since), traffic: (s) => s.bytes_rx + s.bytes_tx, rate: (s) => s.rate_rx + s.rate_tx,
  seen: (s) => (s.last_ref ? Date.parse(s.last_ref) : 0), cipher: (s) => s.cipher,
  device: (s) => (s.device?.plat ? osName(s.device) + appName(s.device) : "~"), // unknown last
};

function Kpi({ label, icon, value, sub, tone = "accent", children }: {
  label: string; icon: keyof typeof ICONS; value: ReactNode; sub?: ReactNode; tone?: "accent" | "danger" | "success"; children?: ReactNode;
}) {
  const tint = { accent: "bg-accent-soft text-accent", danger: "bg-danger-soft text-danger", success: "bg-success-soft text-success" }[tone];
  return (
    <Card className={`min-w-0 gap-1.5 ${tone === "danger" ? "ring-1 ring-danger" : ""}`}>
      <div className="flex items-center gap-2">
        <span className="mr-auto text-sm text-muted">{label}</span>
        <span className={`grid size-8 place-items-center rounded-full ${tint}`}><Icon name={icon} className="size-4" /></span>
      </div>
      {value === undefined ? <Skeleton className="h-8 w-20 rounded-lg" />
        : <span className={`num truncate text-[1.75rem] leading-8 font-semibold tracking-tight ${tone === "danger" ? "text-danger" : ""}`}>{value}</span>}
      <span className="truncate text-xs text-muted">{sub ?? "\u00a0"}</span>
      {children}
    </Card>
  );
}

// Users whose sessions keep dropping: many sessions in the last hour (a phone going to sleep,
// a weak mobile network). Only shown when there is one.
function UnstableUsers({ server, multi, profiles, onUser }: { server: string; multi: boolean; profiles: string[]; onUser: (cn: string) => void }) {
  const only = server ? "&server=" + encodeURIComponent(server) : "";
  const r = useJSON<{ minutes: number; min: number; users: Unstable[] }>(`unstable-${server}`, () => `api/unstable?minutes=60&min=5${only}`, M);
  const d = r.data;
  if (!d?.users.length) return null;
  return (
    <Panel title={`Unstable connections: ${d.users.length}`}
      actions={<span className="text-xs text-muted">{d.min}+ sessions in the last {d.minutes} min: the connection keeps dropping (phone asleep, weak mobile network)</span>}>
      <ul className={`text-sm ${r.loading ? "stale" : ""}`}>
        {d.users.map((u) => (
          <li key={`${u.server}|${u.cn}|${u.profile}`} className="flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-border py-1.5 first:border-t-0">
            <DeviceIcon plat={u.plat} />
            <button type="button" className="cursor-pointer font-medium underline-offset-2 hover:underline" onClick={() => onUser(u.cn)}>{u.cn}</button>
            {multi && <ServerTag name={u.server} />}
            <ProfileTag name={u.profile} profiles={profiles} />
            <span className="num ml-auto text-xs text-muted">
              <b className="text-warning">{u.sessions} sessions</b> · avg {duration(u.avg_s)} · {bytes(u.bytes)}{u.ips > 1 ? ` · ${u.ips} IPs` : ""} · last {relative(Date.parse(u.last))}
            </span>
          </li>
        ))}
      </ul>
    </Panel>
  );
}

// traffic: the charts have it per server only, so a login that sees some clusters gets none.
export function Online({ live, error, alertRate, profiles, server, multi, traffic, onSession, onUser }: {
  live?: Live; error: string; alertRate: number; profiles: string[]; server: string; multi: boolean; traffic: boolean; onSession: (s: LiveRow) => void;
  onUser: (cn: string) => void;
}) {
  const [saved, setRange] = usePref<Preset>("range", "24h");
  const range: Preset = CHART_PRESETS.includes(saved) ? saved : "24h";
  const [heatDays, setHeatDays] = usePref<"7d" | "30d" | "90d">("heat", "30d");
  // short ranges move fast: refresh the charts more often for them
  const only = server ? "&server=" + encodeURIComponent(server) : "";
  const series = useJSON<Series>(`series-${range}-${server}`, () => `api/series?${rangeParams({ preset: range })}${only}`, PRESETS[range] <= H ? 5000 : 60000);
  const heat = useJSON<Heat>(`heat-${heatDays}-${server}`, () => `api/heatmap?${rangeParams({ preset: heatDays })}${only}`, 10 * M);

  const [q, setQ] = useState("");
  const [profile, setProfile] = useState("");
  const [onlyAlerts, setOnlyAlerts] = useState(false);
  const [country, setCountry] = useState("");
  useEffect(() => { setProfile(""); setCountry(""); }, [server]); // may not exist on the other server
  const [sort, setSort] = usePref<Sort>("sort.online", { k: "profile", dir: 1 });
  const [hidden, setHidden] = usePref<string[]>("hidden.online", ["since", "cipher"]);

  // a server keeps its colour: its position in the agent list
  const serverNames = live?.servers.map((s) => s.name) ?? [];
  const groups = (live?.servers ?? []).filter((s) => !server || s.name === server);
  const shown = (live?.instances ?? []).filter((i) => !server || i.server === server);
  // UNDEF: TLS handshake not done. Not counted anywhere; listed apart, in red.
  const pending: LiveRow[] = shown.flatMap((i) => i.sessions.filter((s) => s.cn === UNDEF)
    .map((s) => ({ ...s, server: i.server, instance: i.name, proto: i.proto, profile: i.profile })));
  const insts = shown.map((i) => ({ ...i, sessions: i.sessions.filter((s) => s.cn !== UNDEF) }));
  const stale = (i: { server: string }) => live?.servers.some((s) => s.name === i.server && !s.ok);
  const all: LiveRow[] = insts.flatMap((i) => i.sessions.map((s) => ({ ...s, server: i.server, instance: i.name, proto: i.proto, profile: i.profile })));
  const alerting = (s: LiveRow) => alertRate > 0 && s.rate_rx + s.rate_tx > alertRate;
  // Each profile has its own PKI: the same CN twice inside one profile looks like a shared certificate.
  const perCN = new Map<string, number>();
  const cnKey = (s: LiveRow) => `${s.server}\n${s.profile}\n${s.cn}`;
  for (const s of all) perCN.set(cnKey(s), (perCN.get(cnKey(s)) ?? 0) + 1);
  const copies = (s: LiveRow) => perCN.get(cnKey(s)) ?? 1;
  const instName = (i: { server: string; name: string }) => (multi ? `${i.server}/${i.name}` : i.name);
  const down = insts.filter((i) => !i.up);
  const nAlerts = all.filter(alerting).length;

  // a response for another range must not be drawn on this range's axis
  const points = series.loading ? [] : (series.data?.points ?? []).map((p) => ({ ...p, t: Date.parse(p.t), n: sum(Object.values(p.online), (v) => v) }));
  const from = series.data ? Date.parse(series.data.from) : Date.now() - PRESETS[range];
  const to = series.data ? Date.parse(series.data.to) : Date.now();
  const step = (series.data?.step ?? 60) * 1000;
  const peak = points.reduce<(typeof points)[number] | undefined>((a, p) => (!a || p.n > a.n ? p : a), undefined);
  // all servers: one band per server; one server: one band per profile
  const byServer = multi && !server;
  type P = (typeof points)[number];
  const bands = byServer
    ? serverNames.filter((n) => points.some((x) => x.servers?.[n])).map((n) => ({ name: n, color: seriesColor(serverNames.indexOf(n)), v: (x: P) => x.servers?.[n] ?? 0 }))
    : profiles.filter((p) => points.some((x) => x.online[p])).map((p) => ({ name: p, color: seriesColor(profiles.indexOf(p)), v: (x: P) => x.online[p] ?? 0 }));
  const empty = series.error || (series.loading ? "Loading…" : "No data yet — one sample is recorded per minute");

  // who connects from where, right now
  const perCountry = new Map<string, { users: Set<string>; sessions: number }>();
  for (const s of all) {
    const c = perCountry.get(s.country ?? "") ?? { users: new Set(), sessions: 0 };
    c.users.add(s.cn);
    c.sessions++;
    perCountry.set(s.country ?? "", c);
  }
  const countries = [...perCountry].map(([cc, c]) => ({ country: cc, users: c.users.size, sessions: c.sessions }))
    .sort((a, b) => b.users - a.users || b.sessions - a.sessions);

  const needle = q.trim().toLowerCase();
  const cmpKey = sortKeys[sort.k] ?? sortKeys.cn;
  const rows = all
    .filter((s) => (!profile || s.profile === profile) && (!country || s.country === country) && (!onlyAlerts || alerting(s)) && (!needle ||
      [s.cn, s.vpn_ip, s.vpn_ip6, s.real_ip, s.server, s.profile, s.country, s.country && countryName(s.country), s.device?.plat && osName(s.device), appName(s.device)].some((v) => v?.toLowerCase().includes(needle))))
    .sort((a, b) => {
      const x = cmpKey(a), y = cmpKey(b);
      const r = typeof x === "number" ? x - (y as number) : String(x).localeCompare(String(y), undefined, { numeric: true });
      return r * sort.dir || a.server.localeCompare(b.server) || a.profile.localeCompare(b.profile) || a.cn.localeCompare(b.cn);
    });

  const cols: Col<LiveRow>[] = [
    { id: "cn", label: "CN", cell: (s) => (
      <span className="flex items-center gap-1.5">
        <span className="font-semibold">{s.cn}</span>
        {copies(s) > 1 && <Badge tone="warning" title={`${s.cn} is online ${copies(s)} times in ${multi ? s.server + "/" : ""}${s.profile}: possible shared certificate`}>×{copies(s)}</Badge>}
        {alerting(s) && <Badge tone="danger" title={`rate ${rate(s.rate_rx + s.rate_tx)} > ${rate(alertRate)}`}>⚠ rate</Badge>}
      </span>) },
    ...(multi ? [{ id: "server", label: "Server", cell: (s: LiveRow) => <ServerTag name={s.server} /> }] : []),
    { id: "profile", label: "Profile", cell: (s) => <ProfileTag name={s.profile} profiles={profiles} /> },
    { id: "proto", label: "Proto", cell: (s) => s.proto.toUpperCase() },
    { id: "vpn", label: "VPN IP", cell: (s) => <span className="mono">{s.vpn_ip}{s.vpn_ip6 && <span className="block text-xs text-muted">{s.vpn_ip6}</span>}</span> },
    { id: "real", label: "Real IP:port", cell: (s) => <><CountryTag cc={s.country} /><span className="mono">{addr(s.real_ip, s.real_port)}</span></> },
    { id: "device", label: "Device", cell: (s) => <DeviceTag device={s.device} /> },
    { id: "since", label: "Connected", cell: (s) => <span title={F.abs.format(Date.parse(s.connected_since))}>{relative(Date.parse(s.connected_since))}</span> },
    { id: "dur", label: "Duration", num: true, cell: (s) => duration((Date.now() - Date.parse(s.connected_since)) / 1000) },
    { id: "traffic", label: "Traffic ↑ / ↓", num: true, cell: (s) => `${bytes(s.bytes_rx)} / ${bytes(s.bytes_tx)}` },
    { id: "rate", label: "Rate ↑ / ↓", num: true, cell: (s) => `${rate(s.rate_rx)} / ${rate(s.rate_tx)}` },
    { id: "seen", label: "Last seen", cell: (s) => {
      if (!s.last_ref) return <span className="text-muted">–</span>;
      const t = Date.parse(s.last_ref);
      return <span title={F.abs.format(t)} className={Date.now() - t > M ? "text-muted" : ""}>{relative(t)}</span>;
    } },
    { id: "cipher", label: "Cipher", cell: (s) => <span className="text-muted">{s.cipher}</span> },
  ];

  return (
    <div className="grid min-w-0 gap-4">
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-5">
        <Kpi label="Online now" icon="online" value={live ? all.length : undefined} sub={live && `${new Set(all.map((s) => s.cn)).size} users`}>
          <Sparkline values={points.map((p) => p.n)} />
        </Kpi>
        <Kpi label="Instances up" icon="server" tone={down.length ? "danger" : "success"} value={live ? `${insts.length - down.length} / ${insts.length}` : undefined}
          sub={live && (down.length ? <span className="text-danger" title={down.map(instName).join("\n")}>down: {down.map(instName).join(", ")}</span> : "all up")} />
        <Kpi label="Throughput now" icon="speed" value={live ? rate(sum(all, (s) => s.rate_rx + s.rate_tx)) : undefined}
          sub={live && `↑ ${rate(sum(all, (s) => s.rate_rx))} · ↓ ${rate(sum(all, (s) => s.rate_tx))}`}>
          {traffic && <Sparkline values={points.map((p) => p.rx + p.tx)} />}
        </Kpi>
        <Kpi label={`Peak, last ${range}`} icon="peak" value={series.loading ? undefined : peak?.n ?? "–"} sub={peak && `sessions at ${F.dmhm.format(peak.t)}`} />
        <Kpi label="Alerts now" icon="alert" tone={nAlerts > 0 ? "danger" : "success"} value={live ? nAlerts : undefined}
          sub={alertRate ? `sessions above ${rate(alertRate)}` : "alerts off"} />
      </div>

      {groups.map((g) => {
        const gi = insts.filter((i) => i.server === g.name);
        const gs = all.filter((s) => s.server === g.name);
        return (
          <section key={g.name} aria-label={`Server ${g.name}`} className={`grid gap-2 ${error || !g.ok ? "stale" : ""}`}>
            {multi && (
              <h2 className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
                <span className="flex items-center gap-2 font-semibold"><i className={`size-2 rounded-full ${g.ok ? "bg-success" : "bg-danger"}`} /><Icon name="server" className="size-4 text-muted" />{g.name}</span>
                <span className="num text-muted">{gs.length} online · {gi.filter((i) => i.up).length}/{gi.length} instances up · {rate(sum(gs, (s) => s.rate_rx + s.rate_tx))}</span>
                <span className="text-xs text-muted">{g.ok ? `agent ${g.agent_version ?? "?"}` : <span className="text-danger">agent not answering: {g.error}</span>}</span>
              </h2>
            )}
            <div className="grid grid-cols-[repeat(auto-fill,minmax(200px,1fr))] gap-3">
              {profiles.filter((p) => gi.some((i) => i.profile === p)).map((p) => (
                <Card key={p} className="gap-2 py-3">
                  <div className="flex items-center gap-2">
                    <i className="size-2.5 shrink-0 rounded-full" style={{ background: seriesColor(profiles.indexOf(p)) }} />
                    <span className="mr-auto truncate text-sm font-semibold" title={p}>{p}</span>
                    <span className="num text-xs whitespace-nowrap text-muted">{sum(gi.filter((i) => i.profile === p), (i) => i.sessions.length)} online</span>
                  </div>
                  <div className="flex flex-wrap gap-1.5">
                  {gi.filter((i) => i.profile === p).map((i) => (
                    <Tooltip key={i.name} delay={150}>
                      <Tooltip.Trigger>
                        <span tabIndex={0} className={`inline-flex items-center gap-1.5 rounded-full px-2 py-0.5 text-xs font-medium ${i.up ? "bg-default" : "bg-danger-soft text-danger"}`}>
                          <i className={`inline-block size-1.5 rounded-full ${i.up ? "bg-success" : "bg-danger"}`} />
                          {i.proto.toUpperCase()} <b className="num">{i.up ? i.sessions.length : "down"}</b>
                        </span>
                      </Tooltip.Trigger>
                      <Tooltip.Content>
                        <div className="text-xs">
                          <b>{instName(i)}</b>
                          <div>{i.up ? `OpenVPN ${i.version ?? "?"}` : `DOWN: ${i.last_error}`}</div>
                          {i.last_ok && <div>last {i.up ? "poll" : "OK"} {F.abs.format(Date.parse(i.last_ok))}</div>}
                        </div>
                      </Tooltip.Content>
                    </Tooltip>
                  ))}
                  </div>
                </Card>
              ))}
            </div>
          </section>
        );
      })}

      <Panel title="Activity" actions={<Segmented label="Chart range" value={range} options={CHART_PRESETS} onChange={(v) => setRange(v as Preset)} />}>
        <div className={`grid gap-6 ${traffic ? "xl:grid-cols-2" : ""}`}>
          <figure className="min-w-0">
            <figcaption className="mb-2 flex flex-wrap items-center gap-x-4 text-sm text-muted">
              Online sessions by {byServer ? "server" : "profile"}
              <Legend items={bands.map((b) => ({ name: b.name, color: b.color, value: String(points.length ? b.v(points.at(-1)!) : 0) }))} />
            </figcaption>
            <TimeChart key={rangeKey({ preset: range }) + server} label="Online sessions" stacked integer floor={4} from={from} to={to} step={step} empty={empty}
              points={bands.length ? points.map((p) => ({ t: p.t, v: bands.map((b) => b.v(p)) })) : points.map((p) => ({ t: p.t, v: [0] }))}
              series={bands.length ? bands.map((b) => ({ name: b.name, color: b.color })) : [{ name: "Online", color: "var(--s1)" }]}
              fmt={(v) => String(Math.round(v))} />
          </figure>
          {traffic && <figure className="min-w-0">
            <figcaption className="mb-2 flex flex-wrap items-center gap-x-4 text-sm text-muted">
              Throughput
              <Legend items={[{ name: "↑ from clients", color: "var(--s1)" }, { name: "↓ to clients", color: "var(--s2)" }]} />
            </figcaption>
            <TimeChart label="Throughput" floor={1024} base={1024} from={from} to={to} step={step} empty={empty}
              points={points.map((p) => ({ t: p.t, v: [p.rx, p.tx] }))}
              series={[{ name: "↑ from clients", color: "var(--s1)" }, { name: "↓ to clients", color: "var(--s2)" }]}
              fmt={(v) => rate(v).replace(/\.0+ /, " ")} />
          </figure>}
        </div>
      </Panel>

      {pending.length > 0 && (
        <Card className="gap-2 ring-1 ring-danger">
          <div className="flex flex-wrap items-center gap-2">
            <Icon name="shield" className="size-5 text-danger" />
            <b className="text-danger">Not authenticated now: {pending.length}</b>
            <span className="text-xs text-muted">TLS handshake not done: someone connecting this second, or a scan / a client without a valid certificate.</span>
            <a href="#probes" className="ml-auto text-sm text-danger underline underline-offset-2">All attempts</a>
          </div>
          <ul className="text-sm">
            {pending.map((s) => (
              <li key={`${s.server}|${s.instance}|${s.cid}`} className="flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-border py-1.5">
                <span className="flex items-center"><CountryTag cc={s.country} /><span className="mono">{addr(s.real_ip, s.real_port)}</span></span>
                {multi && <ServerTag name={s.server} />}
                <ProfileTag name={s.profile} profiles={profiles} /><span className="text-xs text-muted">{s.proto.toUpperCase()}</span>
                <span className="ml-auto text-xs text-muted" title={F.abs.format(Date.parse(s.connected_since))}>since {relative(Date.parse(s.connected_since))}</span>
              </li>
            ))}
          </ul>
        </Card>
      )}

      <UnstableUsers server={server} multi={multi} profiles={profiles} onUser={onUser} />

      {live && all.length > 0 && (
        <Panel title="Connecting from" actions={<span className="text-xs text-muted">country of the real IP, online now{country && " · a card filters the sessions below"}</span>}>
          <CountryCards items={countries} value={country} onPick={setCountry} stale={!!error} />
        </Panel>
      )}

      <Panel title="Sessions" flush actions={<>
        <Toggle label="Alerts only" value={onlyAlerts} onChange={setOnlyAlerts} />
        <Search value={q} onChange={setQ} placeholder={multi ? "CN, IP, country, server, profile or device" : "CN, IP, country, profile or device"} />
        <ColumnMenu cols={cols} hidden={hidden} onChange={setHidden} />
      </>}>
        <div className="px-4 pb-3">
          <ProfileTabs profiles={profiles} value={profile} onChange={setProfile}
            counts={Object.fromEntries(profiles.filter((p) => insts.some((i) => i.profile === p)).map((p) => [p, all.filter((s) => s.profile === p).length]))} />
        </div>
        <DataTable label="Online sessions" cols={cols.filter((c) => !hidden.includes(c.id))} rows={rows} stale={!!error}
          accent={(s) => profileColor(profiles, s.profile)}
          rowId={(s) => `${s.server}|${s.instance}|${s.cid}|${s.connected_since}`} sort={sort} onSort={setSort}
          descFirst={["dur", "traffic", "rate", "seen", "since"]}
          rowClass={(s) => `${alerting(s) ? "row-alert" : copies(s) > 1 ? "row-warn" : ""}${stale(s) ? " stale" : ""}`} onRow={onSession}
          empty={!live ? (error ? "No data" : "Loading…") : q || profile || country || onlyAlerts ? "No session matches the filter" : "Nobody is online"} />
      </Panel>

      <Panel title="Usual load by weekday and hour" actions={<Segmented label="Heatmap range" value={heatDays} options={["7d", "30d", "90d"]} onChange={(v) => setHeatDays(v as "7d")} />}>
        {heat.data?.cells.length ? <Heatmap cells={heat.data.cells} />
          : <div className="py-8 text-center text-sm text-muted">{heat.error || (heat.loading ? "Loading…" : "No data yet")}</div>}
      </Panel>
    </div>
  );
}
