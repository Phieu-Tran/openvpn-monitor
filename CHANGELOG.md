# Changelog

Up to 0.1.14 a version applied to both images. From 0.1.15 each image, `ovpn-agent` and
`ovpn-dash`, has its own version and a release bumps only the one that changed (tags
`dash-vX.Y.Z`, `agent-vX.Y.Z`). Upgrade: load the new image, change the version on the
`image:` line of that host's `docker-compose.yml`, `docker compose up -d` (see README, Upgrade).

## agent 0.1.17 and dash 0.1.18 - 2026-12-25

There is no agent 0.1.16.

### Security

- The dash talks to the agents over TLS 1.3. Before, the token, user names and IPs crossed the
  network readable by anyone on the way. No certificates to manage: the agent's key is derived
  from `data/agent.token` and the dash accepts only that key.

### Upgrade

- The agent no longer answers plain HTTP. Upgrade the agents, then the dash with `https://`
  instead of `http://` in `OVPN_AGENT` (dash 0.1.17 and older cannot talk to agent 0.1.17; dash
  0.1.18 still talks to older agents over `http://`). The names in `OVPN_AGENT` stay the same.
- The token can stay. A new one in `data/agent.token` on the dash and all agents is safer: the old
  one was sent unencrypted, and whoever read it can still use it.
- Something else that reads an agent directly (Prometheus, curl) needs `https://` and no
  certificate check (`insecure_skip_verify`, `-k`); better let it read the dash's `/metrics`.

## dash 0.1.17 - 2026-12-25

Dash only: the agent stays 0.1.15 (no new agent image).

### Security

- `/metrics` on the dash was open to anyone who could reach it; it now needs the bearer token in
  `data/metrics.token`. **On upgrade** create that file and give Prometheus the token (README,
  Prometheus), or its scrapes get 401. Without the file nobody can read `/metrics`.

## agent 0.1.15 - 2026-12-17

Agent only: the same code as 0.1.14, built with Go 1.26.12, which fixes three net/http
vulnerabilities of Go 1.26.11 (GO-2026-7049, GO-2026-7051 and one more found by govulncheck).
Same API as 0.1.14. Nothing to do on upgrade.

## dash 0.1.16 - 2026-12-17

Dash only: the agent stayed 0.1.14 (no new agent image). Nothing to do on upgrade.
dash 0.1.15 was tagged but never published: CI stopped on Go vulnerabilities, fixed here.

### Security

- Built with Go 1.26.12: fixes three net/http vulnerabilities of Go 1.26.11
  (GO-2026-7049, GO-2026-7051 and one more found by govulncheck).

### Changed

- "Create VPN" no longer waits a minute between two VPNs of a cluster: each press of Create
  sends one request at once. `GET /api/vpn-issue` and `POST /api/vpn-issue` no longer answer
  `wait` / `every`, and a request is never refused with 429.
- "Create VPN", admins: the list of cluster APIs is folded under one line that says how many
  clusters have one ("3 of 5 set"); a click opens it, and the browser remembers.
- Changing a password asks for the new one twice and sends nothing until both match, on
  "My login" and when an admin sets a login's password: a typo can no longer lock a login out.
- New look from the Observability UI kit (HeroUI v3, same colours): a sidebar in two groups
  (Monitor, Manage) that stays in place while the page scrolls and becomes a menu on phones;
  a title and a one-line description on each page; an account menu (Accounts / My login,
  Log out) in the header; the login page follows the light or dark theme; Accounts laid out
  as settings sections (My login, Password, Logins).

## 0.1.14 - 2026-12-09

Dash only. The logins of 0.1.13 stay as they are and become admins: nothing to do on upgrade.
For "Create VPN" the dash host needs a route to each cluster's API.

### Added

- Roles. An **admin** sees every cluster and manages logins; a **user** sees only the
  clusters (profile on a server, like `hn/sales`) an admin ticked for it. The dash
  cuts everything it serves a user down to those: online sessions, history, users, access
  log, "Not authenticated", charts, CSV, search. See README, "Login".
- "Accounts" view: admins add, change and delete logins (name, password, role, clusters) on
  the page; every login changes its own password there. `-passwd <name>` still adds an admin
  or resets a password from the host.
- "Create VPN" view: pick a cluster, type an email, and the dash POSTs `{"email": ...}` to
  that cluster's API. Admins set one API per cluster on the page; a cluster left empty cannot
  create. A login creates in the clusters it may see and is told why a request failed (no
  API set, the API's status); the addresses are for admins only. After a VPN is created in a
  cluster the next one there waits a minute; every request is listed and kept. See README,
  "Create VPN".

### Changed

- `/api/dash-logins` is `/api/admin/dash-logins`, admins only, like the view. `/api/admin/*`
  answers 403 to a user.
- `data/users`: a user's line ends with its clusters, `name:salt:hash:["server/profile",...]`;
  an admin's line is unchanged. Going back to 0.1.13 keeps the admins and locks the users out.
- A user's charts have no traffic: samples keep it per server, not per profile.

### Fixed

- "Dashboard logins" rendered twice on every load (a table without a CN column had no row
  header; React recovered, with an error in the console).
- The login form's fields were hard to see in the dark theme.

## 0.1.13 - 2026-12-01

Dash only. **Add a user before or right after upgrading** (`docker compose exec dash /app
-passwd <name>`): without one nobody can open the page.

### Changed

- Login is always required. In 0.1.12 no `data/users` file at start meant no login (anyone
  reaching the dash saw everything, and deleting the file then restarting opened it). Now no
  file or no user = nobody gets in; the login page says how to add the first user. A new user
  needs no restart. `/healthz` and `/metrics` stay open.

## 0.1.12 - 2026-11-30

Dash only. Nothing changes until `data/users` exists.

### Added

- Login (user + password) on the dash itself: `docker compose exec dash /app -passwd <name>`
  writes `data/users` (PBKDF2-SHA256), restart once for the first user. `/api/*` answers 401
  without a session (cookie, 7 days); the page shows a login form and a Log out button.
  Failed logins are slowed to one per second. See README, "Login".
- "Dashboard logins" view: every login attempt (time, user, IP, result), kept as long as the
  history. `/api/dash-logins`.

## 0.1.11 - 2026-11-30

Upgrade the agents too (they read OpenVPN's log). Nothing to mount or configure.

### Added

- "Not authenticated" says what each attempt was, from OpenVPN's own log lines (the `log all`
  cache the agent already reads): certificate rejected (with the certificate's name and why),
  valid certificate but TLS stuck, no tls-crypt key, scan (not OpenVPN), timed out, closed.
  Cards per kind filter the list; hover a row for OpenVPN's words. The attempts too short for
  a poll to see (most scans) are listed too: before, they were missing. `kind` in
  `/api/probes`, CSV and `/api/v1/failures` on the agent. See README, "What a Not authenticated
  attempt was".
- Online: "Unstable connections", users with 5 or more sessions started in the last hour in one
  profile (a phone going to sleep, a weak mobile network). `/api/unstable`.
- `/metrics` on the dash covers every server, so Prometheus needs to scrape only the dash: per
  instance up, authenticated clients and connections not authenticated yet; counters of "Not
  authenticated" attempts (per kind), of logins and of access-log connections; whether each
  agent records the access log, reads the connect history and reports failures. See README, API.

## 0.1.10 - 2026-11-27

Upgrade the agents too, with the new data/log volumes (see README, "Connect history").

### Added

- Connect history: when OpenVPN has a client-connect hook writing
  `data/log/history-YYYY-MM.log` (one line per successful login), the agent reads it, read-only,
  from `/srv/ovpn-log/<profile>` (`OVPN_HISTORY_ROOT`; times in `OVPN_HISTORY_TZ`, default
  Asia/Ho_Chi_Minh) and serves the logins (`GET /api/v1/logins?since=`). The dash names with
  them what it saw as UNDEF: a session or a "Not authenticated" entry with the same server and
  real IP:port, within two minutes of a login, was that user; such an entry goes back to the
  user's sessions. `-check` reports the profiles and the latest login.

### Fixed

- "Not authenticated" listed users: 0.1.9 moved sessions stored by older versions as UNDEF
  without a VPN IP there, and some were users caught mid-handshake (e.g. a 21 s login over
  TCP). With the connect history they go back to their users; the view says where it is not
  checked. Its "Profile" column is now "Reached": the server (port) connected to, not who.

## 0.1.9 - 2026-11-27

Dash only: the agents stay on 0.1.8.

### Added

- "Not authenticated": connections to the OpenVPN ports that never finish their TLS
  handshake (no valid certificate: scans from the internet, a wrong or revoked certificate),
  logged apart and in red. Online lists the ones in progress (red panel, red count in the
  menu); a view lists every attempt (start, real IP and country, server, profile, how long),
  per country, searchable by IP, with CSV. `/api/probes`, `/api/probes.csv`.

### Fixed

- A "user" named UNDEF, with real IPs from many countries: OpenVPN shows a connection whose
  TLS handshake is not done yet with the common name UNDEF. Scans were stored as sessions,
  and a real user caught in that second kept the name UNDEF (with their access log rows).
  Now such a connection is never a user: it goes to "Not authenticated" and, once its
  handshake is done, to the user with their real name. Sessions stored as UNDEF get the real
  name on the next poll while still open; the scans among them (never a VPN IP) move to
  "Not authenticated"; older ones that cannot be named show a red "not authenticated" badge.
- Online counts, charts and per-profile numbers no longer count connections not yet authenticated.

## 0.1.8 - 2026-11-27

Upgrade the agents too (the access-log filter below lives there).

### Changed

- Access log: connections to the VPN server itself (its tun gateways, LAN and public
  addresses) and to the broadcast address of its subnets (Windows NetBIOS chatter) are left
  out by the agent, which reads both from its interfaces: any subnet size, nothing to
  configure. Multicast (mDNS, SSDP) and 255.255.255.255 are left out too. Rows 0.1.7 stored to
  these addresses are removed once the upgraded agent reports them.
- Access log: HTTPS (port 443) apart: hidden by default, "Only 443" or "All ports" on demand;
  a user's details list 443 separately. `/api/access` takes `port=` and `xport=` (all but).
- A user's details show "Access, last 30 days" right under the summary, always (with a note
  when nothing is recorded): the destinations (IP:port, connections, last time) and the latest
  rows, with a link to all of them.

### Fixed

- Access log rows of some users showed "unknown": OpenVPN can list a client before it has its
  VPN IP, and a session first seen that way kept an empty VPN IP in the history. The VPN IP
  is now updated on later polls, and rows of the last two hours without a user are matched
  again on every poll.

## 0.1.7 - 2026-11-27

### Added

- Access log: which user opened which IP:port, when. Optional per OpenVPN host:
  `OVPN_FLOWS=<VPN client subnets>` and `cap_add: [NET_ADMIN]` on the agent, which then
  listens to the kernel's "new connection" events (read only; source = the client's VPN IP,
  before NAT). The dash stores one row per user, destination and minute (first/last time,
  count), names the user from the session that had the VPN IP, and shows an "Access log" view
  (search by user, IP or `ip:port`, CSV) and "Recent access" in a user's details. A banner says
  which agents do not record it and why.

## 0.1.6 - 2026-11-27

### Added

- Countries (GeoIP of the real IP): Online shows "Connecting from", users and sessions per
  country right now; History shows "Countries", users, sessions and traffic per country in the
  filtered range. A card filters by that country. `/api/history` returns `countries`.

## 0.1.5 - 2026-11-27

### Added

- Several OpenVPN hosts in one dash: one `ovpn-agent` per host, and
  `OVPN_AGENT=name=url,name=url` on the dash (e.g.
  `vpn-a=http://<vpn-host-1>:9177,vpn-b=http://<vpn-host-2>:9177`). All agents share the
  dash's `data/agent.token`. A server bar above every view picks all servers or one; Online
  groups the instances by server (agent status, instances up, online, rate) and charts online
  sessions by server; tables get a Server column, the CSV files a `server`/`servers` column.
- A server whose agent does not answer is shown red with its last known sessions (greyed);
  the others keep working and recording. `/api/status` lists `agents`; the dash metrics carry
  a `server` label.

### Upgrade

- The history so far becomes the first server's in `OVPN_AGENT`, once, on the first start:
  put the existing OpenVPN host first and pick the names before upgrading. A name is stored
  with every session; renaming a server later splits its history.
- `/api/status`: `agent` is now `agents` (a list).

## 0.1.4 - 2026-11-27

### Added

- History: "Devices that connected" in the filtered range (OS + app, users, sessions, last
  seen); a card filters the history by that OS. A Device filter (OS, or "Unknown device") in
  History and Users; the Device column shows OS and app.

### Fixed

- Devices disappeared a few minutes after connecting: the agent's own polls fill OpenVPN's
  250-line log cache in ~4 minutes, and when a client's `peer info` block was cut at the top,
  the remaining half (no OS) replaced the full device. Cut blocks are now ignored, and the agent
  never trades a full device for a partial one.
- After an agent restart, open sessions get their device back from the dash's history at once
  instead of after the next renegotiation (up to an hour).
- Half devices stored by 0.1.3 are cleared when the dash starts.

## 0.1.3 - 2026-11-27

### Added

- Device of each session (OS with logo, OS version, app, OpenVPN version, MAC when sent), from
  the `peer info` lines in OpenVPN's log cache: the agent now also sends `log all` on the same
  connection. Needs verb 3 or higher on the server; self-reported by the client, not verified.
- Device column in Online and History, device logos in Users, a Device section in the session
  panel. The user panel now shows online sessions, a 30-day summary, devices and recent sessions.
- CSV: `device` column in sessions, `platforms` in users.
- Existing databases get the new `device` column on start; older sessions show "–".

### Changed

- Charts: the drawn line is a moving average (ranges of 60+ points; the tooltip keeps the
  exact values), and each stacked band fades from its own top edge, so the colours stay clear.

## 0.1.2 - 2026-11-27

### Security

- Built with Go 1.26.11 instead of 1.26.3. govulncheck finds 20 known vulnerabilities in the
  older standard library that the binaries reach (mostly `net/http`, also `net/textproto`,
  `crypto/tls`, `crypto/x509`), all fixed by 1.26.11: GO-2026-5026, -5037, -5039, -5856,
  -5972, -6089, -6090, -6218, -6603, -6605, -6607 to -6613, -6617, -6809, -6859.
  No code change; upgrade both hosts.
- CI fails on any vulnerability govulncheck finds (that is how these were caught).

## 0.1.1 - 2026-11-26

### Added

- ovpn-dash ships a country database (DB-IP "IP to Country Lite", 2026-11, CC BY 4.0): country
  flags work right after install. A file at `data/geoip.mmdb` still wins over it, so the monthly
  refresh needs no new image. `-check` and the page footer say which one is in use; the footer
  credits DB-IP as its licence asks.
- Profiles are told apart at a glance: each has one colour, the same in the charts, a tag in the
  Profile column, and a bar at the start of each row. The Online table has profile tabs with
  their session counts instead of the profile drop-down, and sorts by profile by default.

### Changed

- Deploy files: one `docker-compose.yml` per host that takes every host-specific value (IPs, the
  profiles' `data/run` paths, limits) from `.env`. Git has `docker-compose.example.yml` and
  `.env.example`; the real files stay out of git (`.gitignore`). `scripts/release.sh` copies both
  into `dist/`.
- `OVPN_AGENT` has no built-in default any more: ovpn-dash refuses to start without it.

## 0.1.0 - 2026-11-26

First release.

### ovpn-agent

- Polls every OpenVPN management socket every 5 s (`status 3`, then `quit`: never holds the
  socket), serves `/api/v1/sessions` and Prometheus `/metrics` behind a bearer token, `/healthz`,
  `-check`, `-dump`.

### ovpn-dash

- History in SQLite (`data/ovpn-dash.db`): one row per session, one chart sample per minute
  (merged to 10 minutes after 48 hours). Kept 90 days and at most 5 GB, oldest days first
  (`OVPN_RETENTION`, `OVPN_DATA_MAX`). Filtering, sorting, paging, totals and CSV export run in
  the database. History files of earlier builds (`*.jsonl`, `open.json`) are imported on the first
  start. `-backup` writes a consistent copy while the dash runs.
- Web UI (React + HeroUI, served from the binary, nothing loaded from the internet, strict CSP):
  Online view with KPIs, instance status, stacked online-by-profile and throughput charts (5 min to
  90 days), live session table, weekday x hour heatmap; History and Users views with date range,
  filters, paging and CSV; session and user details (14-day timeline, traffic per day, real IPs);
  quick search (Ctrl+K); light / dark / system theme.
- Alerts on the page: a session above `OVPN_ALERT_RATE` (default 5 MB/s), the same CN twice in
  one profile, instances down, history not being written, history trimmed by the size cap.
