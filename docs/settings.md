# Settings

Every setting is a flag for `timecodin serve` and an environment variable. If you
give both, the flag wins.

| How you run it | Where settings go | After a change |
| --- | --- | --- |
| [With Docker](self-hosting.md#with-docker) | `.env`, next to `compose.yaml` | `docker compose up -d --wait` |
| [Without Docker](self-hosting.md#without-docker) | `/etc/timecodin/timecodin.env` | `sudo systemctl restart timecodin` |
| By hand | Flags or your shell | Start it again |

- [Basics](#basics)
- [Who can sign in](#who-can-sign-in)
- [Sign in with GitHub, Google or SSO](#sign-in-with-github-google-or-sso)
- [Behind a proxy](#behind-a-proxy)
- [Room and load](#room-and-load)
- [Email](#email)
- [Updates and metrics](#updates-and-metrics)
- [Built-in limits](#built-in-limits)

## Basics

| Setting | Default | What it does |
| --- | --- | --- |
| `-addr`<br>`TIMECODIN_ADDR` | `127.0.0.1:8080` | The address to listen on. `:8080` accepts connections from other machines. |
| `-public-url`<br>`TIMECODIN_PUBLIC_URL` | none | The address people open, like `https://time.example.com`. Needed for links in emails, sign-in with other accounts, passkeys and link previews. |
| `-db`<br>`TIMECODIN_DB` | `~/.timecodin/timecodin.db` | A SQLite file, or a `postgres://` URL. |
| `-key-file`<br>`TIMECODIN_KEY_FILE` | next to a SQLite database | The file with the [encryption key](maintenance.md#encryption). `TIMECODIN_KEY` can hold the key itself instead. |
| `-backups`<br>`TIMECODIN_BACKUPS` | `backups` next to the database, and `/var/backups/timecodin` | Where the Server page looks for the last backup. |
| `-demo`<br>`TIMECODIN_DEMO=true` | off | Adds a read-only demo account with sample data. |
| `-source-url`<br>`TIMECODIN_SOURCE_URL` | this repository | Where the "Source code" link goes. Set it to your source if you run a changed copy for others. |

## Who can sign in

| Setting | Default | What it does |
| --- | --- | --- |
| `-signup`<br>`TIMECODIN_SIGNUP=true` | off | Lets anyone create an account. |
| `-admin`<br>`TIMECODIN_ADMINS` | the first account | Usernames that may open the [Server page](accounts.md#the-server-page), separated by commas. Nobody can sign up with these names: make the account with `timecodin user create`, then `timecodin user password`. |
| `-key-sign-in`<br>`TIMECODIN_KEY_SIGN_IN` | `auto` | Lets people sign in to the website with their API key: `on`, `off` or `auto`. `auto` allows it only on a private server that listens on this computer alone. |

## Sign in with GitHub, Google or SSO

Create an OAuth app with the provider, and give it this callback address, with
your own domain:

```
https://time.example.com/api/auth/oauth/<provider>/callback
```

`<provider>` is `github`, `google` or `oidc`. Then set `TIMECODIN_PUBLIC_URL` and
the app's ID and secret. Use the variables rather than the flags, so that secrets
stay out of `ps`.

| Provider | Variables |
| --- | --- |
| GitHub | `TIMECODIN_GITHUB_CLIENT_ID`<br>`TIMECODIN_GITHUB_CLIENT_SECRET` |
| Google | `TIMECODIN_GOOGLE_CLIENT_ID`<br>`TIMECODIN_GOOGLE_CLIENT_SECRET` |
| Any OpenID Connect provider | `TIMECODIN_OIDC_ISSUER`<br>`TIMECODIN_OIDC_CLIENT_ID`<br>`TIMECODIN_OIDC_CLIENT_SECRET`<br>`TIMECODIN_OIDC_NAME`, the button's label (`SSO` if you leave it out) |

## Behind a proxy

TimeCodin has no HTTPS of its own. On a server, put it behind a proxy that does,
such as Caddy, nginx or Traefik. The [server guide](self-hosting.md) sets this up
for you.

Every request then comes from the proxy's address, so tell TimeCodin where to
find the visitor's:

| In front of TimeCodin | `TIMECODIN_PROXY_HEADER` |
| --- | --- |
| Cloudflare, or Cloudflare Tunnel | `cloudflare` |
| Caddy, nginx or Traefik on the same machine | `x-forwarded-for` |
| A proxy that sends `X-Real-IP` | `x-real-ip` |

> [!IMPORTANT]
> Without it, one person guessing passwords locks everyone out.

TimeCodin believes the header only from this machine or a private network. Keep
its port closed to the internet, so that the proxy is the only way in.

## Room and load

For all three, `0` means no limit.

| Setting | Default | What it does |
| --- | --- | --- |
| `-max-stored`<br>`TIMECODIN_MAX_STORED` | `2000000` with `-signup`, otherwise none | The most heartbeats one account may keep. |
| `-max-db-mb`<br>`TIMECODIN_MAX_DB_MB` | `2048` with `-signup`, otherwise none | Refuses new heartbeats when the database is this many MB, so that it can't fill the disk. Editors keep them and send them later. |
| `-max-requests`<br>`TIMECODIN_MAX_REQUESTS` | `512` | Requests handled at once. Past this, TimeCodin answers 503. |

## Email

[The email guide](email.md) has the value for each mail service.

| Setting | Default | What it does |
| --- | --- | --- |
| `-smtp`<br>`TIMECODIN_SMTP` | none | The mail server. `log` writes emails to the log instead, for trying it out. Use the variable, so that the password stays out of `ps`. |
| `-mail-from`<br>`TIMECODIN_MAIL_FROM` | none | The address emails come from. |
| `-smtp-reports`<br>`TIMECODIN_SMTP_REPORTS` | same as `-smtp` | A second mail server, for weekly reports only. |
| `-mail-from-reports`<br>`TIMECODIN_MAIL_FROM_REPORTS` | same as `-mail-from` | The address weekly reports come from. |
| `-mail-daily-limit`<br>`TIMECODIN_MAIL_DAILY_LIMIT` | `0`, no limit | The most emails sent in any 24 hours. |

## Updates and metrics

| Setting | Default | What it does |
| --- | --- | --- |
| `-update-check`<br>`TIMECODIN_UPDATE_CHECK` | on | Asks GitHub about once a day whether a newer version is out, and tells the admin. It installs nothing. `false` turns it off. |
| `TIMECODIN_UPDATE_REPO` | this repository | Gets updates, and news of them, from your own copy, as `owner/name`. |
| `-metrics`<br>`TIMECODIN_METRICS=true` | off | Serves Prometheus metrics at `/metrics`. |
| `-metrics-token`<br>`TIMECODIN_METRICS_TOKEN` | none | The token needed to read them. Without one, only this computer can. |

## Built-in limits

These can't be changed. They keep one visitor from slowing the server down, or
guessing their way in.

| What | Limit |
| --- | --- |
| Heartbeats from one account | 120 requests at once, then one every 2 seconds. Editors send the rest later, so nothing is lost |
| Failed sign-ins from one address | 10, then a wait of 15 minutes |
| Wrong API keys or tokens from one address | 100, then a wait of 15 minutes. Counted apart from sign-ins, so an editor with an old key doesn't lock its owner out |
| Wrong codes when allowing a computer | 10, then a wait of 15 minutes. A code lasts 10 minutes and works once |
| New accounts from one address | 5 an hour |
| Browser sign-ins of computers from one address | 20 an hour |
| Emails caused by one address, account or organization | 5 an hour |
| Time for a request | A minute to arrive and a minute to answer. Imports and exports have 30 minutes |

Also:

- A browser can change something only from a TimeCodin page. Requests that other
  websites send are refused. Editors and scripts aren't affected.
- The website can't be shown inside another site's frame, and runs only its own
  scripts.
- Passwords are checked a few at a time, so a flood of sign-ins waits its turn
  while heartbeats keep flowing.
