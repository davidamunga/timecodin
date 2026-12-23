# TimeCodin for VS Code

Time tracking for Developers and Agents. See where your coding time goes, without
starting or stopping a timer.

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
command, or [install it by hand](https://github.com/davidamunga/timecodin/blob/main/docs/editor.md#install-by-hand).
Then run **TimeCodin: Sign In** from the command palette. Each computer gets a
key of its own, and you never copy one.

## What it sends

About once every two minutes while you work, and on every save:

- the project, git branch and language
- the path of the file inside its project, unless you hide file names
- the cursor line, and whether you saved

Never the contents of your files.

When your server cannot be reached, heartbeats wait on disk in
`~/.timecodin/heartbeats.jsonl` and are sent when it is back.

## Commands

All of them start with "TimeCodin:" in the command palette.

| Command                               | What it does                                                                       |
| ------------------------------------- | ---------------------------------------------------------------------------------- |
| **Sign In**                           | Connects to a server.                                                              |
| **Open Dashboard**                    | Opens your TimeCodin site. Clicking the status bar does the same.                  |
| **Pause or Resume Tracking**          | Stops counting, or starts again.                                                   |
| **Make This Project Private**         | Gives the server a made-up name for the open project, and no branch or file names. |
| **Stop Keeping This Project Private** | Undoes that.                                                                       |
| **Show Log**                          | Shows what went wrong, if something did.                                           |

## Settings

| Setting                   | What it does                                                                                                                              |
| ------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------- |
| `timecodin.statusBar`     | Shows today's time in the status bar. On by default.                                                                                      |
| `timecodin.hideFileNames` | Sends `HIDDEN.<extension>` instead of each file's path. The project, language and branch are still sent.                                  |
| `timecodin.binaryPath`    | Where the `timecodin` program is, if it isn't on your PATH or in `~/.timecodin/bin`, `~/go/bin`, `/opt/homebrew/bin` or `/usr/local/bin`. |

To hide file names from every editor, add `hide_file_names = true` under
`[settings]` in `~/.timecodin/config`.
