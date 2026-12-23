# TimeCodin

Time tracking for developers. TimeCodin’s editor extension sends
what you work on to a TimeCodin server, which shows where your coding time goes,
alone or in a team.

Use it on [timecodin.com](https://timecodin.com), or run your own: it is one
binary with the web interface inside, and works on your laptop with SQLite or on
a server with Postgres. The extension is on the
[VS Code Marketplace](https://marketplace.visualstudio.com/items?itemName=damunga.timecodin).

## Quick start

**On timecodin.com:** [sign up](https://timecodin.com/login). Three short steps
take you from there to your first tracked minute.

**On your own computer,** with nothing sent anywhere else. For Mac and Linux:

```bash
curl -fsSL https://timecodin.com/install.sh | TIMECODIN_LOCAL=1 sh
```

For Windows, in PowerShell:

```powershell
$env:TIMECODIN_LOCAL = 1; irm https://timecodin.com/install.ps1 | iex
```

It installs the program and the editor extension, starts TimeCodin, connects
this computer to it and opens it in your browser, where you choose a password.
It runs until you close that window; `timecodin serve` starts it again. While
it is off, your editors keep your time and send it later.

**On a server,** for yourself or a team: follow the
[server guide](docs/self-hosting.md), or use [Docker](#docker).

**From source:**

```bash
cd web && pnpm install && pnpm build && cd ..
go build -o timecodin ./cmd/timecodin
./timecodin serve
```

On a new database, `serve` creates a user and prints a link that signs you in
once and helps you set up. Until that user has a password or another way to
sign in, every start prints a new link. Started in a terminal on your own
computer, it also opens the link, and connects the computer if
`~/.timecodin/config` doesn't exist yet and the database is in its usual place.

To try it with sample data first:

```bash
./timecodin serve -demo
```

The login page then shows a read-only demo account with a team and about a year
of activity.

## Connect your editor

Your TimeCodin site shows one command to paste on each computer you code on.
On timecodin.com, for Mac and Linux:

```bash
curl -fsSL https://timecodin.com/install.sh | sh
```

For Windows, in PowerShell:

```powershell
irm https://timecodin.com/install.ps1 | iex
```

If you run your own server, use its address instead: every server hands out
these scripts, set to connect to itself. The command:

1. gets the newest [release](https://github.com/davidamunga/timecodin/releases)
   and checks it against the release's list of checksums;
2. puts the program in `~/.timecodin/bin` and adds that to your PATH, without
   `sudo`;
3. adds the extension to VS Code, Cursor, Windsurf and VSCodium, if you have
   them (set `TIMECODIN_NO_EDITOR=1` first to skip this);
4. runs `timecodin login`, which opens the site in your browser and shows a code.

Check that the page shows the same code and allow the computer. It then gets
an API key of its own, which you can revoke on your account page without
touching your other computers. You never copy a key.

Rather do it by hand? Get the program and `timecodin-vscode.vsix` from the
[releases](https://github.com/davidamunga/timecodin/releases), or build the
program with `go install github.com/davidamunga/timecodin/cmd/timecodin@latest`.
Then run `timecodin login -server <address>`, and pick "Install from VSIX" in the
editor's Extensions menu.

On a fresh private server, nobody has a password yet: open the link the server
printed when it started and choose one, or use `timecodin login -paste` with the
key it printed the first time.

The address and key are saved in `~/.timecodin/config`, which is separate from
any WakaTime setup.

The [extension](editors/vscode) runs `timecodin heartbeat` when you edit, save or switch files,
and shows today's time in the status bar. When the server cannot be reached,
heartbeats wait in `~/.timecodin/heartbeats.jsonl` and are sent later.

Times are stored in UTC. Days begin at midnight in your own time zone, which
your browser and editor tell the server. The leaderboard counts in UTC days, the same for
everyone.

To give a folder a project name other than its own, put the name on the first
line of a `.timecodin-project` file in it.

Files are named from their project's folder, such as `src/app.ts`. The folders
above it, which often hold your name or a client's, stay on your computer.

**For work you can't name**, make the project private. Run this in its folder, or
"TimeCodin: Make This Project Private" in the editor:

```bash
timecodin private on
```

The server then gets a made-up name, such as `quiet-harbor-41`, and no branch
or file names. It still gets the times, the language, line counts, and the name
of your computer. Claude Code sessions in that folder use the made-up name too.

- Only this computer knows which project it is: `timecodin private` lists them,
  from `~/.timecodin/private.json`.
- On another computer, use the same name with `timecodin private on -name
  quiet-harbor-41`, so that the time adds up.
- Time that was sent before keeps the real name.
- If you move or rename the folder, run it again there.
- It works for TimeCodin's own extension and for Claude Code, not for WakaTime's
  plugins.

To keep file names on your computer in every project, add `hide_file_names = true` under
`[settings]` in `~/.timecodin/config`, or turn on `timecodin.hideFileNames` in
the editor. The server then gets `HIDDEN.go` in place of the path. The
project, language and branch are still sent.

The server also accepts the WakaTime editor plugins and `wakatime-cli`. Point
their `api_url` at `http://<server>/api/v1` to use them instead.

## Commands

| Command | What it does |
| --- | --- |
| `timecodin serve` | Runs the server and the web interface. |
| `timecodin user create <name>` | Creates a user and prints the API key. Use this on a private instance. |
| `timecodin user password <name>` | Sets the password an account signs in to the dashboard with, and signs it out everywhere. |
| `timecodin backup <file or folder>` | Writes a copy of a SQLite database to a new file, named by date in a folder. You can do this while the server runs. `-keep 14` keeps the newest 14 in the folder. |
| `timecodin restore <file>` | Puts a backup back, and keeps what was there. Stop the server first. |
| `timecodin health` | Says whether the server on this machine answers. |
| `timecodin update` | Gets the newest release and restarts the server. See [Updates](#updates). |
| `timecodin loops` | Sets up [Loops](#loops) to send the emails. |
| `timecodin login` | Connects this computer to a server through the browser. `-paste` asks for a key instead. |
| `timecodin heartbeat -entity <file>` | Sends one heartbeat. Editor extensions run this. |
| `timecodin private on` | Keeps the name of the project in this folder on your computer. `off` undoes it. |
| `timecodin today` | Prints today's coding time. Add `-json` for status bars. |
| `timecodin agent install` | Tracks Claude Code sessions, and what their tokens cost at list API prices. |

## Settings

Every flag has an environment variable. The flag wins when you give both.

| Flag | Variable | Default | Meaning |
| --- | --- | --- | --- |
| `-addr` | `TIMECODIN_ADDR` | `127.0.0.1:8080` | Address to listen on. Use `:8080` to accept connections from other machines. |
| `-db` | `TIMECODIN_DB` | `~/.timecodin/timecodin.db` | A SQLite file path, or a `postgres://` URL. |
| `-signup` | `TIMECODIN_SIGNUP=true` | off | Lets anyone create an account. Use this for a public instance. |
| `-admin` | `TIMECODIN_ADMINS` | the first account | Usernames, separated by commas, that may open the server admin page. Nobody can sign up with these names: make the account with `timecodin user create`, then `timecodin user password`. |
| `-key-file` | `TIMECODIN_KEY_FILE` | next to a SQLite database | The file with the [encryption key](#encryption). `TIMECODIN_KEY` can hold the key itself instead. |
| `-max-stored` | `TIMECODIN_MAX_STORED` | `2000000` with `-signup` | The most heartbeats one account may keep. `0` means no limit. |
| `-max-db-mb` | `TIMECODIN_MAX_DB_MB` | `2048` with `-signup` | New heartbeats are refused once the database is this many MB, so it can't fill the disk. Editors keep them and send them later. `0` means no limit. |
| `-backups` | `TIMECODIN_BACKUPS` | `backups` next to the database, and `/var/backups/timecodin` | The folder the Server page looks in to say when a SQLite database was last backed up. |
| `-demo` | `TIMECODIN_DEMO=true` | off | Adds the read-only demo account and offers it on the login page. |
| `-proxy-header` | `TIMECODIN_PROXY_HEADER` | none | Behind a proxy or tunnel, where to find the visitor's address: `cloudflare`, `x-forwarded-for` or `x-real-ip`. |
| `-max-requests` | `TIMECODIN_MAX_REQUESTS` | `512` | Requests handled at once. Past this, TimeCodin answers 503 at once. `0` turns the limit off. |
| `-key-sign-in` | `TIMECODIN_KEY_SIGN_IN` | `auto` | Lets people sign in to the dashboard with their API key: `on`, `off`, or `auto`, which is on only for a private server that listens on this computer alone (no `-signup`, no `-proxy-header`). |
| `-public-url` | `TIMECODIN_PUBLIC_URL` | none | The address people reach this server at, like `https://time.example.com`. Used in sign-in callbacks and email links. |
| `-smtp` | `TIMECODIN_SMTP` | none | Mail server for every email: `smtp://user:password@host:587` (STARTTLS) or `smtps://user:password@host:465`, or the `loops://` line that `timecodin loops` prints. `log` writes the emails to the log instead, for trying it out. Prefer the variable, so the password stays out of `ps`. See [Email](#email) for each service's value. |
| `-mail-from` | `TIMECODIN_MAIL_FROM` | none | The address emails come from, like `timecodin@example.com`. |
| `-smtp-reports` | `TIMECODIN_SMTP_REPORTS` | `-smtp` | A second mail server, used for the weekly reports only. |
| `-mail-from-reports` | `TIMECODIN_MAIL_FROM_REPORTS` | `-mail-from` | The address reports come from, like `reports@updates.example.com`. |
| `-mail-daily-limit` | `TIMECODIN_MAIL_DAILY_LIMIT` | `0` | The most emails sent in any 24 hours, to stay within a free plan. Account emails go first; reports wait. `0` means no limit. |
| `-update-check` | `TIMECODIN_UPDATE_CHECK=false` turns it off | on | Asks GitHub about once a day whether a newer version is out, and tells the admin. It installs nothing. |
| `-source-url` | `TIMECODIN_SOURCE_URL` | this repository | Where the "Source code" link at the foot of each page goes. Set it to your copy's source if you changed TimeCodin. |

To set up a server of your own from start to finish, follow the
[server guide](docs/self-hosting.md).

TimeCodin has no TLS. On a server, put it behind a reverse proxy (Caddy, nginx,
Traefik) that serves HTTPS.

### On the internet

Behind a proxy or tunnel, every request reaches TimeCodin from the proxy's
address. Set `-proxy-header` so TimeCodin limits each visitor by their own
address. Without it, one person guessing passwords locks everyone out.

| In front of TimeCodin | Use |
| --- | --- |
| Cloudflare, or Cloudflare Tunnel | `-proxy-header cloudflare` |
| Caddy, nginx or Traefik on the same machine | `-proxy-header x-forwarded-for` |

TimeCodin believes the header only from this machine or a private network,
where a proxy would be. Keep its port closed to the internet, so the proxy is
the only way in.

## Docker

```bash
docker run -d --name timecodin -p 127.0.0.1:8080:8080 -v timecodin-data:/data ghcr.io/davidamunga/timecodin
docker exec -it timecodin /timecodin user password timecodin-user
```

Then open http://localhost:8080 and sign in as `timecodin-user`. The database
is at `/data/timecodin.db` in the volume. For a server with HTTPS, use the
Compose file in the [server guide](docs/self-hosting.md#with-docker). To build
the image yourself: `docker build -t timecodin .`

## Encryption

The server encrypts the details that can give work away before they reach the
database: the names of projects, branches, files, folders and computers,
dependencies, rules and notes. It does the same with secrets it has to use
again: two-step sign-in secrets, forwarding keys, digest addresses and emails
that wait to be sent. Passwords and keys that people sign in with are only
stored as hashes.

Someone who gets hold of the database or a backup can still read usernames,
email and IP addresses, times, languages, editors, and the names of
organizations, teams and groups. They can see that two entries are about the
same project, but not which. Encryption doesn't help against someone who controls the
running server, since the server has the key.

**SQLite.** The first start makes a key next to the database, such as
`timecodin.db.key`, and encrypts what is there. It first copies the database to
`timecodin.db.before-encryption`. That copy is readable; the server removes it
after two weeks, and you can do so sooner. Expect the database to become up to
twice as large.

**Keep a copy of the key somewhere else**, such as a password manager. Backups
don't include it, and without it nobody can get the names back. To move the
server, take the key along with the database.

**Postgres.** Several servers can share the database, so you make the key, after
your own `pg_dump`. Give every server the same one:

```bash
openssl rand -base64 32   # put it in TIMECODIN_KEY, or in the file TIMECODIN_KEY_FILE names
```

Without a key, a Postgres database isn't encrypted. Once it is, the server
doesn't start without that key.

## Backups

**SQLite.** Make a copy with the server still running:

```bash
timecodin backup -db ~/.timecodin/timecodin.db timecodin-$(date +%F).db
```

In Docker:

```bash
docker exec timecodin /timecodin backup /data/backups/
```

To restore, stop the server and run `timecodin restore -db <database> <copy>`.
The copy needs the [key](#encryption) the database had when you made it.

**Postgres.** Use `pg_dump`:

```bash
pg_dump --format=custom --file=timecodin.dump "$TIMECODIN_DB"
```

Each user can also export their own heartbeats as JSON from the **Account**
page. They can import that file, or a WakaTime export, into any TimeCodin server.

## Updates

On a Linux server where systemd runs TimeCodin:

```bash
sudo timecodin update
```

This gets the newest [release](https://github.com/davidamunga/timecodin/releases)
and checks it against the release's checksum. It copies the SQLite database to
`backups` next to it and keeps the last three such copies. Then it swaps the
program, restarts the service and waits for it to answer. If the new version
doesn't start, the old one is put back and started again.

| Option | What it does |
| --- | --- |
| `-check` | Only says whether there is a newer version. |
| `v0.2.0` | Gets that version instead of the newest. |
| `-service <name>` | The systemd service, if it isn't called `timecodin`. |
| `-backup-dir <folder>` | Where the database copy goes. The server's own user must be able to write there. |
| `-no-backup` | Skips the copy. Needed on Postgres, after your own `pg_dump`. |

Without a service, such as on your laptop, it replaces only the program:
`timecodin update`. In Docker, [get the new image](docs/self-hosting.md#with-docker)
instead.

Going back to an older version keeps the database as it is. If a version's
notes say it changed the database, put the copy from before the update back too.

For a private copy of the repository, make a fine-grained GitHub token that can
only read that repository's contents, and save it once. It is typed in hidden:

```bash
sudo timecodin update -save-token
```

`-repo owner/name` gets releases from your own copy of TimeCodin. Set
`TIMECODIN_UPDATE_REPO` instead to use it for the update notice too.

**The notice.** When a newer version is out, the server's admin sees it in the
dashboard, with what is new and the command to run. For that, the server asks
GitHub's public API about once a day. GitHub sees the server's address and
nothing about you or your data. `-update-check=false` turns it off.

## Teams

Every user has a personal organization. To work with others, create an
organization and send an invite link from **Members**. Members see the team
dashboard and the team's own ranking. Each member can hide themselves from that
ranking; their time still counts toward the team total. An admin can hide
file names for the whole organization.

## Sharing

Nothing about you is public until you turn it on, on the **Account** page.

**Your page.** **Share my coding time** gives you a page at `/u/<name>` with
your totals, languages, editors, level and achievements, and a badge for a
README:

```markdown
[![Coding time](https://your-timecodin/api/public/users/<name>/badge.svg)](https://your-timecodin/u/<name>)
```

Add `?days=7` or `?days=365` to change the period. If you also allow project
names, `?project=<name>` shows the time for one project. You can add a name, an
introduction and a country, all optional. **Show that I'm open to work** puts a
badge beside your name on your page and the leaderboard.

**The leaderboard** at `/leaderboard` ranks everyone on the server who joined
it, by time coded in the last 7 or 30 days, 50 to a page, and can be searched by
name. Every country and language has a page of
its own to share, such as `/leaderboard/kenya`, `/leaderboard/go` and
`/leaderboard/kenya/go`, which invites visitors to join. Set `TIMECODIN_PUBLIC_URL`
so that links to these pages, public profiles, groups and invites show a preview
with a picture in chat apps, and search engines get a sitemap at `/sitemap.xml`.
Leaderboards and groups have the same address for everyone. A visitor who opens
the page of a public group, such as `/groups/night-shift`, sees its name, what it
is for and its size, and is invited to join; who is in it shows after signing in.
Everything else on the server asks search engines to stay away. Joining is a separate switch. Your country is the one you pick; the
server never guesses it. Time typed in by hand doesn't count. An admin can keep
an account off the leaderboard from the **Server** page.

**Your picture** is one you upload on the **Account** page, or a copy of the one on
the account you sign in with, such as GitHub. Your browser crops and shrinks an
upload before sending it. The server keeps its own copy, so visitors' browsers never contact
GitHub or Google for it. Without one, or if you prefer, a picture is drawn from
your username.

## Groups

Anyone can create a group on the **Groups** page to compare coding time with
others. It needs no organization, and gives nobody access to anyone's
dashboard. Members see each other's name, picture, country, coding time and
top languages, never projects.

- A **private** group can be seen only by its members. People join through a
  link its owner makes; a new link ends the one before. A private group can't be
  made public later, because its members didn't agree to that.
- A **public** group is listed for everyone signed in, who can see its members
  and join. Its address works as an invite: anyone who opens it sees the
  group's name, description and size, but not who is in it.

Either invite takes someone new from creating an account to joining, then
shows them the command that installs TimeCodin.

The owner can remove people. When the owner leaves, the member who joined first
takes over.

## Levels and achievements

An hour of coding earns 10 points, for up to 8 hours a day, each day coded 10,
and each focus session 5, for up to 4 a day. Achievements count time, streaks,
days, focus sessions, languages and projects. Both are worked out from your
time, including time typed in by hand, so they carry over when you import your
history or move to another server.

## Forwarding

TimeCodin can send a copy of each heartbeat to another WakaTime-compatible server,
for example WakaTime itself or a team TimeCodin. Set this on the **Account** page.

A private instance (no `-signup`) can forward to addresses on your own network.
A public instance can forward only to public addresses, so its users cannot
reach machines behind it.

## Sign-in and keys

TimeCodin tells apart four ways in, and each reaches only its own part:

| Way in | Who uses it | What it can do |
| --- | --- | --- |
| Browser sign-in | People | Everything they are allowed. Asks for the 2FA code when it is on. A passkey signs in on its own, with no password or code. |
| API key | Editors, `timecodin`, agent hooks, WakaTime plugins | Send heartbeats and agent events, and read time through the WakaTime routes. Nothing else. Each computer signed in through the browser has its own; the account key is for WakaTime plugins. |
| Read-only token | Scripts and dashboards | Read. Never changes anything. |
| Metrics token | Prometheus and similar | Read `/metrics`. Without `-metrics-token`, only this computer can read them. |

A copied API key can send heartbeats as you, but cannot read your dashboard,
change settings, or act as an admin.

Changes that could hand your account or data to someone else ask you to
confirm it's you, unless you did in the last 10 minutes: with your password,
a 2FA code, a passkey, or by signing in again through GitHub, Google or SSO. These are:
forwarding, the digest webhook, read-only tokens, a new API key, your password,
2FA, passkeys, connecting or removing a sign-in method, allowing a computer, deleting your account or an
organization, and every admin action. Admin pages also need a browser sign-in.

**Passkeys** sign you in with your device's fingerprint, face or PIN. The
server keeps only each passkey's public key, so a copy of the database signs
nobody in, and a passkey works only on its own site. Browsers allow them on
https and on `localhost`: set `-public-url https://…` on a server others
reach. Add them on your account page.

The account page also lists every signed-in browser, with where and when it
was last used, and signs out any one of them.

An organization can ask its **admins to sign in with two steps**. Until an
admin or owner turns on 2FA or adds a passkey, their admin changes are
refused; what members can do is not affected. Whoever turns it on must meet
it already. The Server page has the same switch for the server's own admins.

### The Server page

Whoever runs the server opens it from their account page. It has four parts:

- **Overview**: how many accounts there are, what needs a look, and the
  server's health: its last backup, disk, database size and emails. What needs
  a look is a full disk or database, a backup that is missing or older than two
  days, emails that failed or are stuck, repeated wrong passwords, and your own
  account having no second step.
- **Accounts**: find someone, reset their password or 2FA, keep them off the
  leaderboard, suspend them or delete them.
- **Activity**: see below.
- **Settings**: who can sign up, and two steps for admins.

**Suspending** an account signs it out and refuses its password, outside
sign-ins, keys and tokens. It leaves the leaderboard, groups' lists and its
public page, and its reports, webhooks and forwarding stop. Its organizations
still list it. Nothing is deleted: let it back in and everything works as
before, with the time its editors kept in the meantime.

Admins can't see anyone's projects or files, or sign in as them.

The last backup is the newest `.db` file in `backups`, next to the database, or
in `/var/backups/timecodin`. Set `-backups` if yours go elsewhere. On Postgres
the server can't tell.

### Activity

The Server page lists what admins did, changes to how people sign in, repeated
wrong passwords and codes, blocked addresses, updates, and backups made with
`timecodin backup`, each with the time and the address it came from. Everyone
sees the entries about their own account on their account page, along with their
own sign-ins and exports, which the Server page leaves out.

It never records names people gave their projects, computers, passkeys or
tokens. Entries by admins and about the server stay for a year, and entries
about accounts for 90 days. Deleting an account deletes the entries about its
sign-ins at once; that it was deleted, and what admins did to it, stays with the
username. A backup job that may only read the database isn't listed, though it
works as before. Nobody can change the list from the site, but someone who can write to
the database can.

## Email

Email is off until you set `-smtp` and `-mail-from`. On a server others reach,
set `-public-url` too, so the links in emails point to it. TimeCodin sends
through plain SMTP, so any mail service works, or a mail server of your own.
For [Loops](#loops), see below.

| Service | `-smtp` | Free plan (check theirs) |
| --- | --- | --- |
| Resend | `smtps://resend:API_KEY@smtp.resend.com:465` | 100 a day |
| Brevo | `smtp://LOGIN:SMTP_KEY@smtp-relay.brevo.com:587` | 300 a day |
| Amazon SES | `smtp://SMTP_USER:SMTP_PASSWORD@email-smtp.REGION.amazonaws.com:587` | none; about $0.10 per 1,000 |
| Postmark | `smtp://SERVER_TOKEN:SERVER_TOKEN@smtp.postmarkapp.com:587` | 100 a month |
| Mailgun | `smtp://postmaster%40mg.example.com:PASSWORD@smtp.mailgun.org:587` | 100 a day |
| Gmail | `smtps://you%40gmail.com:APP_PASSWORD@smtp.gmail.com:465` | for a small server of your own |
| Postfix on the same machine | `smtp://localhost:25` | |
| [Mailpit](https://mailpit.axllent.org), for testing | `smtp://localhost:1025` | shows every email in a web page; nothing is sent |

Write any `@` in a user name as `%40`, and any other special character in a
password the same way (`%2F` for `/`). TLS is required, except to a mail server
on the same machine.

Mail services only deliver for a domain that proves the mail is really from
it: add the SPF and DKIM records the service shows you to your DNS, and a
DMARC record such as `_dmarc  TXT  "v=DMARC1; p=none"`. Gmail and Yahoo
deliver mail without them to spam, or not at all.

### Loops

[Loops](https://loops.so) keeps the design of each email on its own site, so it
needs two templates before it can send. Verify your sending domain there, make
an API key under **Settings → API**, and run:

```bash
timecodin loops -test you@example.com
```

It asks for the key, makes and publishes the templates, sends you a test email,
and prints the `TIMECODIN_SMTP` line to start TimeCodin with. You don't need
`-mail-from`: emails come from `hello@` your sending domain, or the name you
give with `-from`. You can change the design on Loops, as long as the variables
stay. Running the command again leaves your design alone; `-reset` puts
TimeCodin's back.

Two things work less well than with a mail server. Loops shows most bounces only
on its own site, so TimeCodin doesn't stop sending to those addresses. And
weekly reports have a link that stops them, but not the Unsubscribe button that
mail apps show.

### What it sends

With email on:

- People can add an email on their account page. It counts once they open the
  link sent to it, and one email belongs to one account.
- **Forgot your password?** on the sign-in page sends a link to that email.
  The link works once, for 30 minutes. Setting a new password signs the account
  out everywhere, and 2FA, when on, is still asked for.
- Admins can send an invite to an email address. That link works for one person.
- A confirmed address hears of changes that guard the account: a new or reset
  password, 2FA on or off, new recovery codes, a passkey added or removed, a
  sign-in method connected or removed, a new API key or read-only token, a
  computer allowed, forwarding turned on, and the email changed (the old address
  is told). Each says when, from which address, and what to do if it wasn't you.

- **Weekly report:** on Monday morning, in each person's time zone, last
  week's coding time, top projects and goals go to their confirmed address.
  It is skipped after a week with no coding. It is on by default and can be
  turned off on the account page, by the link at the foot of each report, or
  by the Unsubscribe button mail apps show (one-click unsubscribe, which Gmail
  and Yahoo ask of regular mail). The link only opens a page with a button,
  so mail scanners that open every link can't unsubscribe anyone.

The address is used only for these emails. Emails wait in the database and
are sent in the background, and tried again for about 18 hours if the mail
server is down. Once sent, their text is deleted, since it holds the link.
Links carry their code after `#`, so it never reaches a server log.

**Bounces.** When a mail server refuses an address for good (a 5xx answer,
like "no such user"), TimeCodin stops sending to it, reports included, and
says so on that person's account page with the server's reason. **Try again**
there, or confirming the address again, clears it.

**Reports apart from account email.** Reports are most of the mail a busy
server sends. To keep complaints about them from hurting password resets,
send them from another address, ideally on a subdomain, with
`-mail-from-reports reports@updates.example.com` (that domain needs its own
SPF and DKIM records), or through another service with `-smtp-reports`.

**Free plans.** `-mail-daily-limit 100` (or what your plan allows) keeps
TimeCodin under the limit over any 24 hours, counting all mail it sends.
Account emails always go first, and reports keep a tenth of the limit free for
them. Reports that don't fit wait for room, and are dropped after three days.
When the limit holds mail back, the log says so once an hour.

## Limits

- A user can send 120 heartbeat requests at once, then one every 2 seconds.
  The editor extensions keep heartbeats they cannot send and try again later, so
  nothing is lost.
- After 10 failed sign-ins from one address, TimeCodin refuses more for 15 minutes.
- After 100 wrong API keys or tokens from one address, it refuses keys from
  there for 15 minutes. This is counted apart from sign-ins, so an editor with
  an old key does not lock its owner out.
- One address can create 5 accounts an hour, and start 20 browser sign-ins.
- After 10 wrong codes on the allow-a-computer page, an account waits 15 minutes.
  A code lasts 10 minutes and works once.
- One address, account or organization can cause 5 emails an hour.
- A browser can change something (save, delete, sign in) only from a TimeCodin
  page. Requests that other websites send are refused. Editors, agents and
  scripts are not browsers and are not affected.
- The dashboard cannot be shown inside another site's frame, and runs only
  its own scripts.
- A request has a minute to arrive and a minute to be answered. Imports and
  exports have 30 minutes.
- Passwords are checked a few at a time, so a flood of sign-in attempts waits
  its turn and heartbeats keep flowing.

## Reporting security problems

Please report them privately, not in an issue. [SECURITY.md](SECURITY.md) says
how, and what happens next.

## Development

[CONTRIBUTING.md](CONTRIBUTING.md) says how to run TimeCodin from its source,
how to name commits, and what a pull request needs. Coding agents start at
[AGENTS.md](AGENTS.md). [docs/releasing.md](docs/releasing.md) says how a version
goes out.

## License

Copyright (C) 2026 David Amunga.

TimeCodin is free software under the [GNU Affero General Public License,
version 3](LICENSE). You may use, change and share it. If you run a changed
copy as a service that others use over a network, you must offer them its
source under the same license. The license comes with no warranty.

Each page links to the source at its foot. If you run a changed copy for
others, set `-source-url` to where your changed source is.
