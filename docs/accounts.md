# Accounts and admins

- [Ways in](#ways-in)
- [Keep an account safe](#keep-an-account-safe)
- [The Server page](#the-server-page)
- [Activity](#activity)

## Ways in

There are four, and each reaches only its own part:

| Way in | Who uses it | What it can do |
| --- | --- | --- |
| Browser sign-in | People | Everything they are allowed |
| API key | Editors, `timecodin`, Claude Code, Codex, WakaTime's plugins | Send time, and read it through the WakaTime routes. Nothing else |
| Read-only token | Scripts and dashboards | Read. Never changes anything |
| Metrics token | Prometheus and similar | Read `/metrics` |

Each computer you connect through the browser has its own API key. The account
key is for WakaTime's plugins. A copied API key can send time as you, but can't
read your dashboard, change settings or act as an admin.

## Keep an account safe

**2FA** asks for a code after your password.

**Passkeys** sign you in with your device's fingerprint, face or PIN, with no
password or code. The server keeps only the public half, so a copy of the
database signs nobody in. Browsers allow passkeys on HTTPS and on `localhost`, so
a server that others reach needs
[`TIMECODIN_PUBLIC_URL`](settings.md#basics).

**Signed-in browsers** are listed on your account page, with where and when each
was last used. You can sign out any one of them.

**Risky changes** ask you to confirm it's you, unless you did in the last 10
minutes. These are:

- your password, 2FA, passkeys and sign-in methods
- API keys, read-only tokens, and allowing a computer
- forwarding and the digest webhook
- deleting your account or an organization
- every admin action

**Two steps for admins.** An organization can ask this of its admins. Until an
admin or owner has 2FA or a passkey, their admin changes are refused. Members
aren't affected. Whoever turns it on must meet it already.

## The Server page

Whoever runs the server opens it from their account page. By default that is the
first account; [`TIMECODIN_ADMINS`](settings.md#who-can-sign-in) names others.

| Part | What is there |
| --- | --- |
| **Overview** | How many accounts there are, what needs a look, and the last backup, disk, database size and emails |
| **Accounts** | Find someone, reset their password or 2FA, keep them off the leaderboard, suspend or delete them |
| **Activity** | What happened, and who did it |
| **Settings** | Who can sign up, whether visitors see a front page, and two steps for the server's admins |

**The front page** tells visitors what TimeCodin is, with a sample week and a
sign-up button. It is off at first, so visitors land on the sign-in form.

**What needs a look** is a full disk or database, a backup that is missing or
older than two days, emails that failed or are stuck, repeated wrong passwords,
and your own account having no second step.

**Suspending** an account signs it out and refuses its password, outside
sign-ins, keys and tokens. It leaves the leaderboard, groups and its public page,
and its reports, webhooks and forwarding stop. Its organizations still list it.
Nothing is deleted: let it back in and everything works as before, with the time
its editors kept in the meantime.

**Admins can't** see anyone's projects or files, or sign in as them.

**The last backup** is the newest `.db` file in `backups`, next to the database,
or in `/var/backups/timecodin`. Set
[`TIMECODIN_BACKUPS`](settings.md#basics) if yours go elsewhere. On Postgres the
server can't tell.

## Activity

The Server page lists:

- what admins did
- changes to how people sign in
- repeated wrong passwords and codes, and blocked addresses
- updates, and backups made with `timecodin backup`

Each entry has the time and the address it came from. Everyone sees the entries
about their own account on their account page, along with their own sign-ins and
exports, which the Server page leaves out.

It never records the names people gave their projects, computers, passkeys or
tokens.

| Entries | Kept for |
| --- | --- |
| By admins, and about the server | a year |
| About accounts | 90 days |

Deleting an account deletes the entries about its sign-ins at once. That it was
deleted, and what admins did to it, stays with the username.

Nobody can change the list from the site, but someone who can write to the
database can. A backup job that may only read the database works, but isn't
listed.
