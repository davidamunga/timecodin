# Your editor and computers

- [Connect a computer](#connect-a-computer)
- [Install by hand](#install-by-hand)
- [Projects and time](#projects-and-time)
- [Keep a project private](#keep-a-project-private)
- [Track Claude Code and Codex](#track-claude-code-and-codex)
- [Use WakaTime’s plugins](#use-wakatimes-plugins)
- [Send a copy elsewhere](#send-a-copy-elsewhere)
- [Commands](#commands)

## Connect a computer

Your TimeCodin site shows one command to paste on each computer you code on. On
timecodin.com, for Mac and Linux:

```bash
curl -fsSL https://timecodin.com/install.sh | sh
```

For Windows, in PowerShell:

```powershell
irm https://timecodin.com/install.ps1 | iex
```

Every server hands out these scripts, set to connect to itself. If you run your
own, use its address instead.

The command:

1. Gets the newest [release](https://github.com/davidamunga/timecodin/releases)
   and checks it against the release's checksums.
2. Puts the program in `~/.timecodin/bin` and adds that to your PATH, without
   `sudo`.
3. Adds the extension to VS Code, Cursor, Windsurf and VSCodium, if you have
   them. To skip this, set `TIMECODIN_NO_EDITOR=1` first.
4. Opens the site in your browser and shows a code. If the page shows the same
   code, allow the computer.

Each computer gets a key of its own, so you never copy one. You can revoke a
computer on your account page without touching the others.

## Install by hand

1. Get the program and `timecodin-vscode.vsix` from the
   [releases](https://github.com/davidamunga/timecodin/releases). With Go, you
   can build the program instead:

   ```bash
   go install github.com/davidamunga/timecodin/cmd/timecodin@latest
   ```

2. In your editor's Extensions menu, choose **Install from VSIX**.
3. Connect to your server:

   ```bash
   timecodin login -server https://timecodin.com
   ```

On a new server of your own, nobody has a password yet. Open the link it printed
when it started and choose one, or use `timecodin login -paste` with the key it
printed the first time.

Your server's address and key are saved in `~/.timecodin/config`, apart from any
WakaTime setup.

## Projects and time

The extension sends a heartbeat when you edit, save or switch files, and shows
today's time in the status bar. If the server can't be reached, heartbeats wait
in `~/.timecodin/heartbeats.jsonl` and are sent later.

**Project names** come from the folder. To use another name, put it on the first
line of a file called `.timecodin-project` in that folder.

**File names** start at the project's folder, such as `src/app.ts`. The folders
above it, which often hold your name or a client's, stay on your computer.

**Days** begin at midnight in your own time zone. Times are stored in UTC, and
the public leaderboard counts in UTC days, the same for everyone.

## Keep a project private

For work you can't name, run this in the project's folder. In the editor, it is
**TimeCodin: Make This Project Private**.

```bash
timecodin private on
```

The server then gets a made-up name, such as `quiet-harbor-41`, and no branch or
file names. It still gets the times, the language, line counts, and the name of
your computer.

- Only this computer knows which project it is. `timecodin private` lists them,
  from `~/.timecodin/private.json`.
- On another computer, use the same name so that the time adds up:
  `timecodin private on -name quiet-harbor-41`.
- Time that was sent before keeps the real name.
- If you move or rename the folder, run it again there.
- It covers TimeCodin's extension, Claude Code and Codex, not WakaTime's plugins.

**To hide only file names, in every project,** add this to
`~/.timecodin/config`, or turn on `timecodin.hideFileNames` in the editor:

```ini
[settings]
hide_file_names = true
```

The server then gets `HIDDEN.go` in place of the path. The project, language and
branch are still sent.

## Track Claude Code and Codex

```bash
timecodin agent install
```

This sets up the agents it finds on your computer. It tracks their sessions, and
what their tokens would cost at list prices. Your prompts and code are never
sent.

**In Codex, one more step:** type `/hooks` and trust TimeCodin's hooks. Codex
skips new hooks until you do. You need a version of Codex that has `/hooks`.

- To set up only one, name it: `timecodin agent install codex`, or
  `claude-code`.
- `timecodin agent status` says what is set up, and `timecodin agent uninstall`
  stops it.
- When Codex hands work to helper agents, the time counts, but the helpers'
  tokens are not included.

## Use WakaTime's plugins

The server also accepts WakaTime's editor plugins and `wakatime-cli`. Set their
`api_url` to `https://<your server>/api/v1`, and use the account key from your
account page.

## Send a copy elsewhere

TimeCodin can send a copy of each heartbeat to another server that works like
WakaTime, such as WakaTime itself or your team's TimeCodin. Set this on the
**Account** page.

A private server can forward to addresses on your own network. A server with
open sign-up forwards only to public addresses, so its users can't reach
machines behind it.

## Commands

**On your computer**

| Command | What it does |
| --- | --- |
| `timecodin login` | Connects this computer through the browser. `-server` names the server, and `-paste` asks for a key instead. |
| `timecodin today` | Prints today's coding time. Add `-json` for status bars. |
| `timecodin private on` | Keeps this folder's project name on your computer. `off` undoes it. |
| `timecodin agent install` | Tracks Claude Code and Codex. `uninstall` stops it, and `status` says what is set up. |
| `timecodin heartbeat -entity <file>` | Sends one heartbeat. Editor extensions run this. |

**On a server**

| Command | What it does |
| --- | --- |
| `timecodin serve` | Runs the server and the website. See [Settings](settings.md). |
| `timecodin user create <name>` | Creates an account and prints its API key. |
| `timecodin user password <name>` | Sets an account's password, and signs it out everywhere. |
| `timecodin backup <file or folder>` | Copies a SQLite database. See [Backups](maintenance.md#backups). |
| `timecodin restore <file>` | Puts a backup back. Stop the server first. |
| `timecodin update` | Gets the newest release and restarts the server. See [Updates](maintenance.md#updates). |
| `timecodin health` | Says whether the server on this machine answers. |
| `timecodin loops` | Sets up [Loops](email.md#loops) to send the emails. |
