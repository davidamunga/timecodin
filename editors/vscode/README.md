# TimeCodin for VS Code

Tracks the time you spend coding and sends it to your TimeCodin server. Works in
VS Code, Cursor, Windsurf, VSCodium and other editors built on VS Code.

## Set up

1. Install the `timecodin` program on your computer, and sign in once:

   ```
   timecodin login -server http://localhost:8080
   ```

   It opens your browser: check the code and allow this computer. You can
   also run **TimeCodin: Sign In** from the command palette, which does the
   same from the editor. Each computer gets a key of its own, and you never
   copy one.

2. Install this extension. Today's coding time appears in the status bar.

## What it sends

The file path (unless you hide file names), project, git branch, language, cursor line and whether you saved,
about once every two minutes while you work, and on every save. Never the
contents of your files.

When your server cannot be reached, heartbeats wait on disk in
`~/.timecodin/heartbeats.jsonl` and are sent when it is back.

## Commands

- **TimeCodin: Sign In**: connect to a server.
- **TimeCodin: Open Dashboard**: also what clicking the status bar does.
- **TimeCodin: Pause or Resume Tracking**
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
