---
"timecodin": minor
---

**Project names and secrets are encrypted in the database.** The names of projects, branches, files, folders and computers, and the secrets the server has to use again, are encrypted before they are stored. A copy of the database or a backup no longer tells what anyone works on. The first start makes a key next to a SQLite database and encrypts what is there. **Save a copy of that key somewhere else**: backups don't include it, and without it the names can't be brought back. The README says [where it is](https://github.com/davidamunga/timecodin#encryption). Postgres is encrypted once you give the server a key.

This changes the database. To go back to an older version, also put back the copy from before the update: older versions show encrypted names as they are stored, and two-step sign-in doesn't work with them. Backups and update copies made before this version stay readable, so delete those you don't need.

Forwarding from a Postgres server now also sends dependencies.
