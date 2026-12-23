# Run TimeCodin on your own server

This takes about 15 minutes. At the end you have TimeCodin on your own domain
with HTTPS, a backup every night, and one command to update it.

To run it only on your laptop, use the
[one command in the README](../README.md#on-your-own-computer) instead.

1. [Get ready](#get-ready)
2. Install it, [with Docker](#with-docker) or [without](#without-docker)
3. [After you sign in](#after-you-sign-in)
4. [Keep a copy somewhere else](#keep-a-copy-somewhere-else)

Later: [Restore a backup](#restore-a-backup) ·
[Behind your own web server](#behind-your-own-web-server) ·
[When something is wrong](#when-something-is-wrong) · [Remove it](#remove-it)

## Get ready

You need:

- **A Linux server** with a public address. The smallest one most hosts sell,
  with 1 GB of memory, is enough for a team.
- **A domain or subdomain**, like `time.example.com`.
- **Ports 80 and 443 open**, also in your host's firewall if it has one.

Point the domain at the server: where you manage its DNS, add an **A record**
with the server's IPv4 address. Then check it from your computer. This must print
the server's address before you go on:

```bash
dig +short time.example.com
```

> [!TIP]
> If the domain also has an AAAA (IPv6) record that points somewhere else, remove
> it, or the certificate can't be made.

Then choose one way:

| | Choose it if |
| --- | --- |
| [With Docker](#with-docker) | you already use Docker, or run other things in it |
| [Without Docker](#without-docker) | the server is only for this, or is small |

> [!NOTE]
> In every command below, put your own domain and username in place of
> `time.example.com` and `you`.

## With Docker

You need Docker with Compose 2.20 or newer
([how to install it](https://docs.docker.com/engine/install/)). Ports 80 and
443 must be free; if a web server is here already, see
[Behind your own web server](#behind-your-own-web-server).

### 1. Get the two files

```bash
mkdir timecodin && cd timecodin
curl -fsSLO https://raw.githubusercontent.com/davidamunga/timecodin/main/deploy/compose.yaml
curl -fsSL -o .env https://raw.githubusercontent.com/davidamunga/timecodin/main/deploy/env.example
chmod 600 .env
```

### 2. Name your domain and yourself

In `.env`, change the lines `DOMAIN=` and `TIMECODIN_ADMINS=`.

### 3. Start it, and set your password

```bash
docker compose up -d --wait
docker compose exec timecodin /timecodin user password you
```

Open `https://time.example.com` and sign in. The first visit can take a few
seconds while the certificate is made.

### 4. Back up every night

Add this line with `crontab -e`, with the folder from step 1:

```
30 3 * * * cd /home/you/timecodin && docker compose exec -T timecodin /timecodin backup -keep 14 /data/backups/
```

The copies are inside the `data` volume. To get them out:

```bash
docker compose cp timecodin:/data/backups ./backups
```

### Update later

Make a copy, then get the new image:

```bash
docker compose exec timecodin /timecodin backup /data/backups/
docker compose pull && docker compose up -d --wait
```

To go back, set `TIMECODIN_VERSION` in `.env` to the version before, like
`v0.3.0`, and run `docker compose up -d --wait`.

## Without Docker

This works on a server with systemd, such as Ubuntu 24.04 or Debian 12.

### 1. Get the install script, read it, and run it

```bash
curl -fsSLO https://raw.githubusercontent.com/davidamunga/timecodin/main/deploy/install.sh
less install.sh
sudo bash install.sh time.example.com you
```

The script:

- installs the newest release after checking its checksum
- runs it as a user of its own, which can write only to its own folder
- backs up the database every night
- sets up [Caddy](https://caddyserver.com) for HTTPS

If a web server is here already, it leaves that alone. See
[Behind your own web server](#behind-your-own-web-server).

### 2. Set your password

```bash
sudo -u timecodin timecodin user password you -db /var/lib/timecodin/timecodin.db
```

Open `https://time.example.com` and sign in.

### Update later

```bash
sudo timecodin update
```

It copies the database first, and goes back by itself if the new version
doesn't start. See [Updates](maintenance.md#updates).

### Where things are

| What | Where |
| --- | --- |
| Settings | `/etc/timecodin/timecodin.env` |
| Data | `/var/lib/timecodin/timecodin.db` |
| Backups, the last 14 nights | `/var/lib/timecodin/backups` |
| The key that decrypts the data | `/var/lib/timecodin/timecodin.db.key` |
| Logs | `sudo journalctl -u timecodin` |

## After you sign in

- **Connect your computer.** Sign in to your server's site: the overview shows
  one command to paste on the computer you code on. It installs the program and
  the [editor extension](editor.md), and signs in.
- **Turn on 2FA or add a passkey** on your account page. Your account is the
  server's admin.
- **Invite people** from **Members** in an organization. To let anyone sign
  up, set `TIMECODIN_SIGNUP=true`.
- **Set up email** if others use the server, so they can reset a password. See
  [Email](email.md).

Every setting is in [Settings](settings.md). After changing one:

```bash
docker compose up -d --wait           # with Docker
sudo systemctl restart timecodin      # without
```

When a new version is out, you'll see a notice in the dashboard. That is the time
to run the update command above.

## Keep a copy somewhere else

The nightly copies are on the same server, so they don't help if you lose it.
Now and then, copy one to your computer. Without Docker:

```bash
ssh -t you@time.example.com 'sudo cp "$(sudo ls -t /var/lib/timecodin/backups/*.db | head -1)" /tmp/timecodin.db && sudo chown $USER /tmp/timecodin.db'
scp you@time.example.com:/tmp/timecodin.db . && ssh you@time.example.com rm /tmp/timecodin.db
```

A copy holds everyone's data, so keep it as safe as the server. Project names
and secrets in it are [encrypted](maintenance.md#encryption), and the key isn't in
the copy.

> [!IMPORTANT]
> Save the key once, apart from the copies, such as in your password manager.
> Without it, a backup can't be used.

```bash
sudo cat /var/lib/timecodin/timecodin.db.key                                   # without Docker
docker compose cp timecodin:/data/timecodin.db.key - | tar -xO                 # with Docker
```

## Restore a backup

The names here are examples. What was there before is kept next to the
database, with `before-restore` in its name.

**On a new server,** first put the key you saved at `timecodin.db.key` next to
the database, owned by the user that runs TimeCodin and readable only by it.

Without Docker:

```bash
sudo ls /var/lib/timecodin/backups
sudo systemctl stop timecodin
sudo -u timecodin timecodin restore -db /var/lib/timecodin/timecodin.db /var/lib/timecodin/backups/timecodin-2026-12-22-033000.db
sudo systemctl start timecodin
```

With Docker, from the folder with `compose.yaml`:

```bash
docker compose cp timecodin:/data/backups ./backups && ls backups
docker compose stop timecodin
docker compose run --rm timecodin restore /data/backups/timecodin-2026-12-22-033000.db
docker compose up -d --wait
```

## Behind your own web server

Send the domain to TimeCodin's port, and pass on the visitor's address.

> [!IMPORTANT]
> Set `X-Forwarded-For` to the visitor's address instead of adding to what they
> sent, since TimeCodin limits sign-ins by it.

With Docker, take the `caddy` service out of `compose.yaml` and give
`timecodin` a port that only this machine can reach:

```yaml
    ports:
      - "127.0.0.1:8080:8080"
```

**nginx** (then run `certbot --nginx -d time.example.com` for HTTPS):

```nginx
server {
    listen 80;
    listen [::]:80;
    server_name time.example.com;
    client_max_body_size 64m;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_read_timeout 35m;
        proxy_send_timeout 35m;
    }
}
```

**Caddy:**

```
time.example.com {
	reverse_proxy 127.0.0.1:8080
}
```

## When something is wrong

| What you see | What to do |
| --- | --- |
| The browser can't connect | Check that ports 80 and 443 are open in your host's firewall, and that `dig +short` prints the server's address. |
| A certificate warning | Look at why it couldn't be made: `docker compose logs caddy`, or `sudo journalctl -u caddy`. Usually DNS, or a closed port 80. |
| "502 Bad Gateway" | TimeCodin isn't running: `docker compose logs timecodin`, or `sudo journalctl -u timecodin`. |
| Everyone is locked out after a few wrong passwords | TimeCodin sees one address for all visitors. Check `TIMECODIN_PROXY_HEADER` and the web server's `X-Forwarded-For`. |
| "this database is encrypted, and its key isn't at …" | Put the key you saved back in that file. Without it, restore a backup from before the encryption. |
| You forgot your password | Set a new one with the `user password` command above. |

## Remove it

> [!CAUTION]
> Both of these delete the data for good. Copy a backup first if you may want it.

With Docker:

```bash
docker compose down --volumes
```

Without Docker:

```bash
sudo systemctl disable --now timecodin timecodin-backup.timer
sudo rm -rf /etc/systemd/system/timecodin* /etc/timecodin /var/lib/timecodin /usr/local/bin/timecodin*
sudo systemctl daemon-reload && sudo userdel timecodin
```
