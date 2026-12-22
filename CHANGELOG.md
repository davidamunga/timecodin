# Changelog

What changed in each version of the TimeCodin server and program, newest
first. The VS Code extension has [its own](editors/vscode/CHANGELOG.md).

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
