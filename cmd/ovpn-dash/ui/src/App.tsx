import { Alert, Toast } from "@heroui/react";
import { useEffect, useState } from "react";
import { AccessLog } from "./Access";
import { Accounts } from "./Accounts";
import { QuickSearch, SessionDrawer, UserDrawer } from "./Drawers";
import { Sessions, UserList } from "./History";
import type { Filters } from "./History";
import { logout } from "./Login";
import { DashLogins } from "./DashLogins";
import { Online } from "./Online";
import { ProbeLog } from "./Probes";
import { F, PRESETS, UNDEF, bytes, rate, useHash, useJSON, usePref } from "./lib";
import type { Facets, Live, LiveRow, Me, Preset, Status } from "./lib";
import { Brand, Icon, ServerSwitch, ThemeButton } from "./ui";
import { UserMenu } from "./ui/blocks/header-menus/component";
import { PageHeader } from "./ui/blocks/page-header/component";
import { SidebarLayout } from "./ui/blocks/sidebar-layout/component";
import { CreateVPN } from "./Vpn";

// about: the line under the page title
const VIEWS = [
  { id: "online", label: "Online", icon: "online", section: "Monitor", about: "Who is connected right now: profile, address, device, traffic." },
  { id: "history", label: "History", icon: "history", section: "Monitor", about: "Every session in a time range, with filters and a CSV export." },
  { id: "users", label: "Users", icon: "users", section: "Monitor", about: "One row per user over a time range: sessions, time online, traffic." },
  { id: "access", label: "Access log", icon: "log", section: "Monitor", about: "Which addresses each user reached through the VPN, minute by minute." },
  { id: "probes", label: "Not authenticated", icon: "shield", section: "Monitor", about: "Connections that never finished the TLS handshake: scans, bad certificates, timeouts." },
  { id: "vpn", label: "Create VPN", icon: "mail", section: "Manage", about: "Ask a cluster's API to issue a VPN for an email address." },
  { id: "logins", label: "Dashboard logins", icon: "key", section: "Manage", about: "Who logged in to this dashboard, from which IP, and the failed attempts.", admin: true },
  { id: "account", label: "Accounts", icon: "user", section: "Manage", about: "Logins of this dashboard: role, clusters, password." },
] as const;

const Banner = ({ tone, children }: { tone: "danger" | "warning"; children: string }) => (
  <Alert status={tone} role="alert">
    <Alert.Indicator />
    <Alert.Content><Alert.Title>{children}</Alert.Title></Alert.Content>
  </Alert>
);

export function App({ me }: { me: Me }) {
  const { path, query } = useHash();
  const admin = me.role === "admin";
  // a user gets no admin view; the dash would refuse it anyway
  const views = VIEWS.filter((v) => admin || !("admin" in v))
    .map((v) => (v.id === "account" && !admin ? { ...v, label: "My login", about: "Your role, the clusters you may see, and your password." } : v));
  const page = views.find((v) => v.id === path) ?? views[0];
  const view = page.id;

  const live = useJSON<Live>("live", () => "api/sessions", 5000);
  const status = useJSON<Status>("status", () => "api/status", 30000);
  const facets = useJSON<Facets>("facets", () => "api/facets", 5 * 60000);

  const [preset, setPreset] = usePref<Preset>("hpreset", "7d");
  const [filters, setFilterState] = useState<Filters>(() => ({
    range: { preset: preset in PRESETS ? preset : "7d" }, q: query.get("q") ?? "", server: "", profile: "", proto: "", country: "", plat: "", alerts: false,
  }));
  // One agent per OpenVPN host. The configured ones first, then names only the history knows.
  const [saved, setServer] = usePref("server", "");
  const servers = [...new Set([...(status.data?.agents.map((a) => a.name) ?? []), ...(live.data?.servers.map((s) => s.name) ?? []), ...(facets.data?.servers ?? [])])];
  const multi = servers.length > 1;
  const server = multi && servers.includes(saved) ? saved : "";
  const setFilters = (f: Filters) => { setFilterState(f); if ("preset" in f.range) setPreset(f.range.preset); };
  // links like #history?q=name set the search box
  const linked = query.get("q");
  useEffect(() => { if (linked !== null && path === "history") setFilterState((f) => ({ ...f, q: linked })); }, [linked, path]);

  const [session, setSession] = useState<LiveRow>();
  const [user, setUser] = useState("");
  const [finding, setFinding] = useState(false);
  const openUser = (cn: string) => { setSession(undefined); setFinding(false); setUser(cn); };
  const showSessions = (cn: string) => {
    setUser("");
    setFilterState((f) => ({ ...f, q: cn })); // the hash may not change if it already names this user
    location.hash = "#history?q=" + encodeURIComponent(cn);
  };
  const showAccess = (cn: string) => { setUser(""); location.hash = "#access?q=" + encodeURIComponent(cn); };
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") { e.preventDefault(); setFinding(true); }
    };
    addEventListener("keydown", key);
    return () => removeEventListener("keydown", key);
  }, []);

  // not yet authenticated (UNDEF) are not anyone: kept apart, in red
  const rows: LiveRow[] = (live.data?.instances ?? []).flatMap((i) => i.sessions.filter((s) => s.cn !== UNDEF)
    .map((s) => ({ ...s, server: i.server, instance: i.name, proto: i.proto, profile: i.profile })));
  const probing = (live.data?.instances ?? []).filter((i) => !server || i.server === server)
    .reduce((n, i) => n + i.sessions.filter((s) => s.cn === UNDEF).length, 0);
  const shown = server ? rows.filter((r) => r.server === server) : rows;
  // a profile keeps its chart colour: the position in this sorted list of all known profiles
  const profiles = [...new Set([...(facets.data?.profiles ?? []), ...(live.data?.instances.map((i) => i.profile) ?? [])])].sort();
  const same = (a: LiveRow, b: LiveRow) => a.server === b.server && a.instance === b.instance && a.cid === b.cid && a.connected_since === b.connected_since;
  const down = live.data?.servers.filter((s) => !s.ok) ?? [];
  const current = session && rows.find((r) => same(r, session));

  const st = status.data?.store;
  const alertRate = status.data?.alerts.rate ?? 0;
  const banners: { tone: "danger" | "warning"; text: string }[] = [];
  if (!admin && !me.allow?.length) banners.push({ tone: "warning", text: "This login may not see any VPN cluster yet: an admin ticks them on the Accounts page." });
  if (st && st.write_errors > 0) banners.push({ tone: "danger", text: `History is not being saved (${st.write_errors} write errors): check the data/ folder ownership (uid 65532) and free disk space on the dash host.` });
  if (status.error) banners.push({ tone: "danger", text: `The dashboard server does not answer: ${status.error}` });
  if (!live.error && view === "online") {
    for (const s of down) banners.push({ tone: "danger", text: `Agent ${s.name} does not answer: ${s.error}` + (s.last_ok ? ` — its sessions are as of ${F.abs.format(Date.parse(s.last_ok))}` : "") });
  }
  if (live.error && view === "online") banners.push({ tone: "danger", text: live.error + (live.data ? ` — showing data from ${F.abs.format(Date.parse(live.data.generated_at))}` : "") });
  if (st?.trimmed) banners.push({ tone: "warning", text: `History was trimmed to stay under ${bytes(st.max_bytes)}: the oldest data is from ${st.oldest ? F.abs.format(Date.parse(st.oldest)) : "–"}.` });

  const agentText = live.error ? (live.error.includes("401") && !multi ? "Agent: bad token" : multi ? "Agents unreachable" : "Agent unreachable")
    : !live.data ? "Connecting…" : down.length ? `${down.length} of ${live.data.servers.length} agents down` : "Live";
  const chip = live.error ? "bg-danger-soft text-danger" : !live.data ? "bg-default text-muted" : down.length ? "bg-warning-soft text-warning" : "bg-success-soft text-success";
  // the sidebar: Monitor, then Manage; a count after Online, a red one after Not authenticated
  const sections = (["Monitor", "Manage"] as const).map((title) => ({
    title,
    items: views.filter((v) => v.section === title).map((v) => ({
      id: v.id, label: v.label, href: `#${v.id}`, icon: <Icon name={v.icon} />,
      badge: v.id === "online" && live.data ? <span className="num">{shown.length}</span>
        : v.id === "probes" && probing > 0 ? <span className="num text-danger">{probing}</span> : undefined,
    })),
  }));
  const props = { filters: { ...filters, server }, setFilters, facets: facets.data, alertRate, onUser: openUser, profiles, multi };

  return (
    <>
      <Toast.Provider />
      <SidebarLayout brand={Brand} sections={sections} activeId={view} contentWidth="full"
        breadcrumbs={[{ label: page.section }, { label: page.label }]}
        search={
          // looks like a search box, opens the Ctrl+K search
          <button type="button" onClick={() => setFinding(true)}
            className="flex h-9 w-full cursor-pointer items-center gap-2 rounded-xl border border-border bg-default px-3 text-sm text-muted transition-colors hover:text-foreground md:w-72">
            <Icon name="search" className="size-4" /><span className="truncate">Find a user or IP…</span>
            <kbd className="ml-auto rounded-md border border-border px-1.5 text-[11px] max-sm:hidden">Ctrl K</kbd>
          </button>
        }
        actions={<>
          <span title={live.error || `last update ${live.data ? F.abs.format(Date.parse(live.data.generated_at)) : "–"}`}
            className={`flex shrink-0 items-center gap-2 rounded-full px-2.5 py-1 text-xs font-medium ${chip}`}>
            <i className={live.data && !live.error && !down.length ? "live-dot" : "size-2 rounded-full bg-current"} />
            <span className="max-sm:hidden">{agentText}</span>
            {live.data && !live.error && <span className="num font-normal max-lg:hidden">{F.clock.format(Date.parse(live.data.generated_at))}</span>}
          </span>
          <ThemeButton />
          <UserMenu name={me.user} detail={me.role} initials={me.user.slice(0, 2).toUpperCase()}
            items={[{ id: "account", label: admin ? "Accounts" : "My login", icon: <Icon name="user" /> }, { id: "logout", label: "Log out", danger: true }]}
            onAction={(id) => (id === "logout" ? logout() : (location.hash = "#account"))} />
        </>}
        footer={status.data && st && (
          <p className="text-xs">
            {[
              `ovpn-dash ${status.data.version}`,
              multi ? `agents ${status.data.agents.map((a) => `${a.name} ${a.version || "?"}`).join(", ")}` : `agent ${status.data.agents[0]?.version || "?"}`,
              `history since ${st.oldest ? F.abs.format(Date.parse(st.oldest)) : "–"}: ${st.sessions.toLocaleString("en-GB")} sessions, ${bytes(st.data_bytes)}${st.max_bytes > 0 ? ` of ${bytes(st.max_bytes)}` : ""}, kept ${Math.round(st.retention_days)} days`,
              `alert above ${alertRate ? rate(alertRate) : "off"}`,
              status.data.geoip_ok ? `IP geolocation: ${status.data.geoip} (offline database)` : "GeoIP not installed",
            ].join(" · ")}
            {/* DB-IP Lite is CC BY 4.0: credit the source */}
            {status.data.geoip_ok && status.data.geoip.startsWith("DBIP") && (
              <> · <a href="https://db-ip.com" target="_blank" rel="noopener noreferrer" className="underline underline-offset-2 hover:text-foreground">IP Geolocation by DB-IP</a></>
            )}
          </p>
        )}>
        <div className="mx-auto w-full max-w-[1600px] min-w-0">
          <PageHeader title={page.label} description={page.about}>
            {multi && <ServerSwitch value={server} onChange={setServer} servers={servers.map((name) => {
              const s = live.data?.servers.find((x) => x.name === name);
              return { name, ok: s?.ok, error: s?.error, online: live.data && s ? rows.filter((r) => r.server === name).length : undefined };
            })} />}
          </PageHeader>
          <div className="grid min-w-0 content-start gap-4">
            {banners.map((b) => <Banner key={b.text} tone={b.tone}>{b.text}</Banner>)}
            {view === "online" && <Online live={live.data} error={live.error} alertRate={alertRate} profiles={profiles} server={server} multi={multi} traffic={admin} onSession={setSession} onUser={openUser} />}
            {view === "history" && <Sessions {...props} />}
            {view === "users" && <UserList {...props} />}
            {view === "logins" && <DashLogins />}
            {view === "vpn" && <CreateVPN me={me} profiles={profiles} />}
            {view === "account" && <Accounts me={me} live={live.data} profiles={profiles} />}
            {view === "probes" && <ProbeLog server={server} multi={multi} profiles={profiles} agents={status.data?.agents ?? []} />}
            {view === "access" && <AccessLog server={server} multi={multi} profiles={profiles} agents={status.data?.agents ?? []}
              linked={path === "access" ? linked : null} onUser={openUser} />}
          </div>
        </div>
      </SidebarLayout>

      {session && <SessionDrawer session={current ?? session} online={!!current || !!live.error} multi={multi} onUser={openUser} onClose={() => setSession(undefined)} />}
      {user && <UserDrawer cn={user} profiles={profiles} multi={multi} onSessions={showSessions} onAccess={showAccess} onClose={() => setUser("")} />}
      {finding && <QuickSearch live={rows} multi={multi} onUser={openUser} onClose={() => setFinding(false)} />}
    </>
  );
}
