# Changelog

What changed in each version of the TimeCodin server and program, newest
first. The VS Code extension has [its own](editors/vscode/CHANGELOG.md).

## 0.6.0

### Minor Changes

- **The editor extension goes to the stores**: the VS Code Marketplace, and Open
  VSX for Cursor, Windsurf and VSCodium. It has a new publisher, so editors see it
  as another extension. If you already have it, uninstall the old one and install
  it from the store, or run the command on your Account page once more, which
  replaces it.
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
