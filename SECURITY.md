# Security

TimeCodin holds people's coding history and the keys their editors sign in
with. If you find a way to get at someone else's data, sign in as someone
else, or take a server down, please tell us privately first.

## Reporting a problem

Use **Report a vulnerability** on the repository's **Security** tab. That
opens a private report that only the maintainers can see. Please don't open a
public issue, pull request or discussion for it.

Tell us:

- what you found, and what someone could do with it
- the steps or a small script to show it
- the version or commit you tried, and how the server was set up (SQLite or
  Postgres, behind a proxy or not, which sign-in methods were on)

You'll hear back within 3 working days. We'll say whether we agree it's a
problem, and keep you told as we fix it. When the fix is out, we publish an
advisory and credit you, unless you'd rather not be named.

Please give us 90 days, or until a fix is out if that comes first, before you
talk about it in public.

## What's covered

The server (`timecodin serve`), the web interface, the `timecodin` program
(`login`, `heartbeat`, `today`, `update`, the agent hook) and the editor extension in
`editors/vscode`.

Fixes go into the newest release and `main`. Older releases don't get them,
so keep your server up to date.

These are known and not treated as bugs:

- An API key can send time as its owner. That's what it's for: it can't read
  the dashboard or change settings, and each computer's key can be revoked on
  its own.
- Limits on sign-ins and keys are counted in memory, per server. They reset
  when the server restarts, and two servers count apart.
- Members of an organization see each other's coding time. Nobody is added
  without saying yes, by accepting an invitation or opening an invite link.
- With open sign-up, one account can use up to its share of the storage
  (`-max-stored`), and many accounts together can reach `-max-db-mb`.
- Problems that need someone to already control the server, or the computer the
  editor runs on. The server holds the key to its database.
- What [stays readable](README.md#encryption) in a copy of the database, such as
  usernames, email addresses and times. Reading an encrypted name or secret
  without the key is a bug, so please report that.

## Please don't

- test against servers that aren't yours, or people's accounts that aren't yours
- read, change or keep other people's data beyond what shows the problem
- flood a server or send spam through its email

Run your own copy instead: `timecodin serve -signup` starts one in a few
seconds.

## How we look after it

Every change runs the tests and `govulncheck`, which looks for known holes in
Go and in the libraries TimeCodin uses. The check also runs every week, so a
hole found later in a library still shows up. The Go version is pinned in
`go.mod` and the `Dockerfile`, and moved up when Go ships a security fix.
