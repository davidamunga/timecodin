# Changelog

What changed in each version of the TimeCodin server and program, newest
first. The VS Code extension has [its own](editors/vscode/CHANGELOG.md).

## 0.7.0

### Minor Changes

- **Emails can go through Loops.** `timecodin loops` asks for your Loops API key,
  makes the two templates TimeCodin needs, and prints the setting to start with.
  Password resets, invites, security notices and weekly reports then go out
  through your Loops account. Any mail server still works as before.
- **Profiles, a leaderboard by country, groups, levels and achievements.** Add a name, an introduction and a country to your public page. Your picture comes from the account you sign in with, such as GitHub, or is drawn from your username. Join the new leaderboard to be ranked with everyone else on the server who joined, worldwide or in your country. Every country and language has its own page to share, such as `/leaderboard/kenya/go`. Links to leaderboards, public profiles, groups and invites show a preview with a picture in chat apps, and search engines find the public pages. Create private or public groups to compare coding time with friends. Their invites take someone new from signing up to joining and installing TimeCodin. Your overview now shows your level and achievements. All of it is off until you turn it on. If you had a public profile, you are not on the leaderboard until you join it, and that now also goes for the leaders list that WakaTime tools read.

### Patch Changes

- **The editor extension is easier to find.** Its page in the VS Code Marketplace
  now says what it does, and links to timecodin.com and to where you can report a
  problem.

## 0.6.0

### Minor Changes

- **The editor extension goes to the VS Code Marketplace.** It has a new publisher,
  so editors see it as another extension. If you already have it, run the command
  on your Account page once more, which replaces it. That works for Cursor,
  Windsurf and VSCodium too.
- **A new look for the whole web app**, with a new logo and type. The overview
  leads with the week's total and works on every screen size, in light and dark.
  The weekly email matches it, and the Rules page no longer says there are no
  rules when there are some that match nothing yet.

## 0.5.0

- **One command connects a computer.** Every server hands out an install script
  for Mac, Linux and Windows. It gets the program, adds the editor extension and
  signs in. No Go tools, no `sudo`.
- **A guide for new accounts:** the empty overview shows that command and ticks
  off each step as it happens.
- The VS Code extension is now a file in each release, with the same version.
- `-public-url` must be right if you set it: the install scripts use it.

## 0.4.0

- **Update notice:** the server asks GitHub about once a day whether a newer
  version is out, and tells its admin what is new and what to run. It installs
  nothing. Turn it off with `-update-check=false`.
- The Server page shows which version is running.
- On phones, a long organization name no longer makes the page wider than the
  screen.
- Updated the tool that packages the VS Code extension, for four security
  alerts in its libraries. None were in the server or the extension.

## 0.3.0

- **A [server guide](docs/self-hosting.md)** from an empty server to TimeCodin
  on your own domain with HTTPS, with or without Docker.
- **Docker images** for ordinary and ARM servers come with each release, with a
  Compose file that sets up HTTPS.
- **An install script** for servers without Docker, with a nightly backup.
- `timecodin restore` puts a backup back, and keeps what was there.
- `timecodin backup` can write to a folder, and keep only the newest copies.
- `timecodin health` says whether the server answers. Checks that find it well
  are no longer logged.

## 0.2.0

The first numbered release.

- **Updates:** `sudo timecodin update` gets the newest release, copies the
  database, restarts the server, and goes back to the old version if the new
  one doesn't start. `timecodin update -check` only looks.
- **Security review:** nobody joins an organization without saying yes, sign-in
  guessing is limited per account too, and only owners can make admins.
- **Storage limits** for servers with open sign-up: `-max-stored` and
  `-max-db-mb`. They are on by default with `-signup`.
- **Email:** weekly reports, password resets, invites and security notices,
  through any mail service.
- **Invite people by username**, and accept or decline an invitation in the
  dashboard.
- `timecodin user password <name>` sets a password from the server.
- **Licenses:** the licenses of everything inside TimeCodin come with each
  release and are linked at the foot of every page. The icons are now Lucide's.
- **Fixed:** the overview crashed when a new period put the projects in another
  order.
