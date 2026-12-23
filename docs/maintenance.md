# Backups and updates

- [Backups](#backups)
- [Updates](#updates)
- [Encryption](#encryption)

## Backups

The [server guide](self-hosting.md) sets up a backup every night. This is how to
make one yourself, with the server still running:

| | Command |
| --- | --- |
| SQLite | `timecodin backup -db <database> <file or folder>` |
| SQLite in Docker Compose | `docker compose exec timecodin /timecodin backup /data/backups/` |
| Postgres | `pg_dump --format=custom --file=timecodin.dump "$TIMECODIN_DB"` |

In a folder, copies are named by date. `-keep 14` keeps only the newest 14.

> [!IMPORTANT]
> A copy doesn't include the [encryption key](#encryption). Save the key once,
> somewhere else. Without it, nobody can get the names back.

**To restore,** stop the server and run
`timecodin restore -db <database> <copy>`. What was there is kept. The server
guide has [every step](self-hosting.md#restore-a-backup).

**Your own time.** Each person can export their heartbeats as JSON from the
**Account** page, and import that file or a WakaTime export into any TimeCodin
server.

## Updates

On a Linux server where systemd runs TimeCodin:

```bash
sudo timecodin update
```

1. It gets the newest [release](https://github.com/davidamunga/timecodin/releases)
   and checks it against the release's checksum.
2. It copies the SQLite database to `backups`, next to it, and keeps the last
   three such copies.
3. It swaps the program, restarts the service and waits for it to answer.
4. If the new version doesn't start, it puts the old one back.

| Option | What it does |
| --- | --- |
| `-check` | Only says whether there is a newer version. |
| `v0.2.0` | Gets that version instead of the newest. |
| `-service <name>` | The systemd service, if it isn't called `timecodin`. |
| `-backup-dir <folder>` | Where the database copy goes. The server's own user must be able to write there. |
| `-no-backup` | Skips the copy. Needed on Postgres, after your own `pg_dump`. |
| `-repo <owner/name>` | Gets releases from your own copy of TimeCodin. |

**On your own computer,** `timecodin update` replaces only the program.

**In Docker,** [get the new image](self-hosting.md#with-docker) instead.

**To go back** to an older version, name it: `sudo timecodin update v0.2.0`. The
database stays as it is. If a version's notes say it changed the database, put
the copy from before the update back too.

**When a newer version is out,** the server's admin sees it in the dashboard,
with what is new and the command to run. For that, the server asks GitHub about
once a day. GitHub sees the server's address and nothing about you or your data.
`TIMECODIN_UPDATE_CHECK=false` turns it off.

<details>
<summary>Updating from a private copy of the repository</summary>

Make a fine-grained GitHub token that can only read that repository's contents,
and save it once. It is typed in hidden:

```bash
sudo timecodin update -save-token
```

Set `TIMECODIN_UPDATE_REPO` to `owner/name` to use your copy for the notice in
the dashboard too.

</details>

## Encryption

The server encrypts the details that can give work away before they reach the
database.

| Someone with a copy of the database | |
| --- | --- |
| **Can't read** | The names of projects, branches, files, folders and computers, dependencies, rules and notes. Two-step secrets, forwarding keys, digest addresses and emails waiting to be sent |
| **Can still read** | Usernames, email and IP addresses, times, languages, editors, and the names of organizations, teams and groups |

Passwords, and keys that people sign in with, are stored only as hashes. A reader
can tell that two entries are about the same project, but not which. Encryption
doesn't help against someone who controls the running server, since the server has
the key.

### SQLite

The first start makes a key next to the database, such as `timecodin.db.key`, and
encrypts what is there.

> [!IMPORTANT]
> Keep a copy of the key somewhere else, such as a password manager. To move the
> server, take the key along with the database.

Before it encrypts, it copies the database to
`timecodin.db.before-encryption`. That copy is readable. The server removes it
after two weeks, and you can do so sooner. The database can become up to twice as
large.

### Postgres

Several servers can share the database, so you make the key yourself, after your
own `pg_dump`:

```bash
openssl rand -base64 32
```

Put it in `TIMECODIN_KEY`, or in the file that `TIMECODIN_KEY_FILE` names, and
give every server the same one. Without a key, a Postgres database isn't
encrypted. Once it is, the server doesn't start without that key.
