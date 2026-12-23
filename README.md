<p align="center">
  <a href="https://timecodin.com"><img src="docs/images/banner.png" alt="timecodin. Time tracking for Developers and Agents" width="100%"></a>
</p>

<p align="center">
  <a href="https://timecodin.com">Website</a> ·
  <a href="#start">Start</a> ·
  <a href="docs/README.md">Guides</a> ·
  <a href="https://marketplace.visualstudio.com/items?itemName=damunga.timecodin">VS Code extension</a> ·
  <a href="CHANGELOG.md">What’s new</a>
</p>

TimeCodin shows where your coding time goes, by project, language and branch, and
how much of the work your AI agents did. An extension in your editor counts the
time, so there is no timer to start or stop.

Use it on [timecodin.com](https://timecodin.com), or run it yourself. It is one
program with the website inside.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/overview-dark.png">
    <img src="docs/images/overview-light.png" alt="The overview page: 75 hours and 8 minutes coded in a week, with a bar for each day" width="760">
  </picture>
</p>

## What you get

- **Your week at a glance.** Time by day, project, language, editor and
  computer, with goals, streaks and a weekly email.
- **AI next to your own work.** How much of your code AI wrote, and what your
  Claude Code sessions would cost at list prices.
- **Teams.** A shared dashboard and ranking, with control over who sees what.
- **A public side, if you want one.** A profile, a README badge, groups, and
  leaderboards for every country and language.
- **Privacy.** The contents of your files are never sent, and nothing is public
  until you say so.

<a id="quick-start"></a>

## Start

### On timecodin.com

[Sign up](https://timecodin.com/login). Three short steps take you to your first
tracked minute.

### On your own computer

Everything stays on it. On Mac and Linux:

```bash
curl -fsSL https://timecodin.com/install.sh | TIMECODIN_LOCAL=1 sh
```

On Windows, in PowerShell:

```powershell
$env:TIMECODIN_LOCAL = 1; irm https://timecodin.com/install.ps1 | iex
```

This installs TimeCodin and its editor extension, starts it, and opens it in
your browser, where you choose a password. It runs until you close that window.
`timecodin serve` starts it again. While it is off, your editor keeps your time
and sends it later.

### On a server, for you or a team

The [server guide](docs/self-hosting.md) takes about 15 minutes, with or without
Docker. You end up with HTTPS, a backup every night, and one command to update.

### Only looking?

With [Docker](https://docs.docker.com/get-started/get-docker/), this starts a
copy with sample data. Open http://localhost:8080 and choose the demo account:

```bash
docker run --rm -p 127.0.0.1:8080:8080 ghcr.io/davidamunga/timecodin serve -demo
```

## Connect your editor

It works in VS Code, Cursor, Windsurf, VSCodium and other editors built on VS
Code. Paste one command on each computer you code on. On Mac and Linux:

```bash
curl -fsSL https://timecodin.com/install.sh | sh
```

On Windows, in PowerShell:

```powershell
irm https://timecodin.com/install.ps1 | iex
```

If you run your own server, use its address in place of `timecodin.com`. Your
browser then opens and shows a code. If the code matches the one in your
terminal, allow the computer, and you're done.

[Your editor and computers](docs/editor.md) covers installing by hand, private
projects, and using WakaTime's plugins instead.

## Your data

- **What is sent:** times, the project, branch, language and file name, line
  counts, your editor, and the name of your computer. Never what is in your
  files.
- **For work you can't name,** `timecodin private on` keeps the name of a
  project on your computer.
- <a id="encryption"></a>**On the server,** names and secrets are
  [encrypted](docs/maintenance.md#encryption).
- **It's yours.** Export it as JSON at any time, and import it into any
  TimeCodin server.

## Guides

| Guide | Read it to |
| --- | --- |
| [Your editor and computers](docs/editor.md) | Connect an editor, keep a project private, look up a command |
| [Teams and sharing](docs/sharing.md) | Work in a team, share a profile, join a leaderboard or a group |
| [Your own server](docs/self-hosting.md) | Set up a server from start to finish |
| [Settings](docs/settings.md) | Look up a setting or a limit |
| [Email](docs/email.md) | Send password resets, invites and weekly reports |
| <a id="the-server-page"></a><a id="activity"></a>[Accounts and admins](docs/accounts.md) | Understand sign-in and keys, and run the Server page |
| [Backups and updates](docs/maintenance.md) | Back up, restore, update, and look after the encryption key |

## Contributing

Bug reports, ideas and pull requests are welcome. Start with
[CONTRIBUTING.md](CONTRIBUTING.md). Report security problems
[in private](SECURITY.md), not in an issue.

## License

TimeCodin is free software under the [GNU Affero General Public License,
version 3](LICENSE), and comes with no warranty. You may use, change and share
it. If others use your changed copy over a network, you must offer them its
source under the same license: set
[`-source-url`](docs/settings.md#basics) to where it is.

Copyright (C) 2026 [David Amunga](https://davidamunga.com).
