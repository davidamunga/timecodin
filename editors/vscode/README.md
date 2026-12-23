# TimeCodin for VS Code

See where your coding time goes, without starting or stopping a timer.

- **Automatic:** your time is tracked by project, language and git branch as you
  code.
- **In your editor:** today's coding time is in the status bar. Click it to open
  your dashboard.
- **Alone or in a team:** use [timecodin.com](https://timecodin.com), or
  [run your own server](https://github.com/davidamunga/timecodin/blob/main/docs/self-hosting.md).
- **Your code stays yours:** the contents of your files are never sent, and
  TimeCodin is open source.

It works in VS Code, Cursor, Windsurf, VSCodium and other editors built on VS
Code.

## Set up

Sign up on [timecodin.com](https://timecodin.com) or your own server. It shows
one command that installs the `timecodin` program and this extension, and signs
your computer in. Today's coding time then appears in the status bar.

If you installed the extension yourself, it still needs the program: paste that
command, or [install it by hand](https://github.com/davidamunga/timecodin#connect-your-editor).
Then run **TimeCodin: Sign In** from the command palette. Each computer gets a
key of its own, and you never copy one.

## What it sends

The path of the file inside its project (unless you hide file names), project, git branch, language, cursor line and whether you saved,
about once every two minutes while you work, and on every save. Never the
contents of your files.

When your server cannot be reached, heartbeats wait on disk in
`~/.timecodin/heartbeats.jsonl` and are sent when it is back.

## Commands

- **TimeCodin: Sign In**: connect to a server.
- **TimeCodin: Open Dashboard**: also what clicking the status bar does.
- **TimeCodin: Pause or Resume Tracking**
- **TimeCodin: Make This Project Private**: the server gets a made-up name for
  the open project, and no branch or file names. **Stop Keeping This Project
  Private** undoes it.
- **TimeCodin: Show Log**: what went wrong, if something did.

## Settings

- `timecodin.binaryPath`: where the `timecodin` program is, when it is not on
  your PATH or in `~/.timecodin/bin`, `~/go/bin`, `/opt/homebrew/bin` or
  `/usr/local/bin`.
- `timecodin.statusBar`: show today's time in the status bar (on by default).
- `timecodin.hideFileNames`: send `HIDDEN.<extension>` instead of each file's
  path, for work you'd rather not name. The project, language and branch are
  still sent. To hide them from every editor, add `hide_file_names = true` to
  `~/.timecodin/config`.
