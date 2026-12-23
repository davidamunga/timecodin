#!/bin/bash
# Sets up TimeCodin on a Linux server with systemd, without Docker:
#
#   sudo bash install.sh <domain> <your username>
#
# It installs the newest release, a service, a nightly backup, and Caddy for
# HTTPS if nothing else serves web pages here. It is safe to run again: your
# settings and data stay. Later versions come with: sudo timecodin update
set -euo pipefail

domain=${1:-} admin=${2:-}
repo=${TIMECODIN_REPO:-davidamunga/timecodin}
say() { printf '\n== %s\n' "$*"; }
die() { echo "error: $*" >&2; exit 1; }

[ "$(id -u)" = 0 ] || die "run it with sudo"
[[ $domain =~ ^[a-z0-9.-]+$ && $admin =~ ^[a-z0-9_-]{3,32}$ ]] ||
  die "usage: sudo bash install.sh time.example.com you   (lowercase; the username is 3-32 letters, digits, - or _)"
[ -d /run/systemd/system ] || die "this server doesn't use systemd"
for c in curl tar sha256sum; do command -v $c >/dev/null || die "$c is missing; install it first"; done
case $(uname -m) in
  x86_64) arch=amd64 ;;
  aarch64 | arm64) arch=arm64 ;;
  *) die "there is no release for $(uname -m)" ;;
esac

say "The program"
if [ -x /usr/local/bin/timecodin ]; then
  echo "$(/usr/local/bin/timecodin version) is here already. To update it: sudo timecodin update"
else
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  latest=$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$repo/releases/latest")
  tag=${latest##*/}
  [[ $tag == v* ]] || die "can't find the newest release of $repo"
  file=timecodin_${tag#v}_linux_$arch.tar.gz
  for f in "$file" SHA256SUMS; do curl -fsSL -o "$tmp/$f" "https://github.com/$repo/releases/download/$tag/$f"; done
  (cd "$tmp" && grep " $file\$" SHA256SUMS | sha256sum -c --quiet) || die "the download doesn't match its checksum"
  tar -xzf "$tmp/$file" -C "$tmp" timecodin
  install -m 755 "$tmp/timecodin" /usr/local/bin/timecodin
  /usr/local/bin/timecodin version
fi

say "Its own user, folder and settings"
id timecodin >/dev/null 2>&1 || useradd --system --home-dir /var/lib/timecodin --shell /usr/sbin/nologin timecodin
install -d -o timecodin -g timecodin -m 700 /var/lib/timecodin
install -d -m 755 /etc/timecodin
if [ -f /etc/timecodin/timecodin.env ]; then
  echo "Keeping /etc/timecodin/timecodin.env as it is."
else
  (umask 077; cat >/etc/timecodin/timecodin.env <<ENV)
# TimeCodin's settings. After a change: sudo systemctl restart timecodin
# docs/settings.md lists them all.
TIMECODIN_ADDR=127.0.0.1:8080
TIMECODIN_DB=/var/lib/timecodin/timecodin.db
TIMECODIN_PUBLIC_URL=https://$domain
TIMECODIN_PROXY_HEADER=x-forwarded-for
TIMECODIN_ADMINS=$admin
# Let anyone create an account? If not, invite people from the dashboard.
TIMECODIN_SIGNUP=false
# Email, for password resets, invites and weekly reports.
#TIMECODIN_SMTP=
#TIMECODIN_MAIL_FROM=timecodin@$domain
GOMEMLIMIT=300MiB
ENV
  echo "Wrote /etc/timecodin/timecodin.env"
fi

say "The service and a nightly backup"
sandbox='User=timecodin
Group=timecodin
UMask=0077
# It can write only its own data folder, and has no special powers.
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
PrivateDevices=true
ReadWritePaths=/var/lib/timecodin
ProtectKernelTunables=true
ProtectKernelModules=true
ProtectControlGroups=true
RestrictSUIDSGID=true
LockPersonality=true
CapabilityBoundingSet=
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX AF_NETLINK
RestrictNamespaces=true'
cat >/etc/systemd/system/timecodin.service <<UNIT
[Unit]
Description=TimeCodin
After=network-online.target
Wants=network-online.target

[Service]
ExecStart=/usr/local/bin/timecodin serve
EnvironmentFile=/etc/timecodin/timecodin.env
Restart=always
RestartSec=3
MemoryMax=400M
$sandbox

[Install]
WantedBy=multi-user.target
UNIT
cat >/etc/systemd/system/timecodin-backup.service <<UNIT
[Unit]
Description=Back up the TimeCodin database

[Service]
Type=oneshot
ExecStart=/usr/local/bin/timecodin backup -keep 14 /var/lib/timecodin/backups/
EnvironmentFile=/etc/timecodin/timecodin.env
$sandbox
UNIT
cat >/etc/systemd/system/timecodin-backup.timer <<UNIT
[Unit]
Description=Back up TimeCodin every night

[Timer]
OnCalendar=*-*-* 03:30:00
RandomizedDelaySec=20m
Persistent=true

[Install]
WantedBy=timers.target
UNIT
systemctl daemon-reload
systemctl enable -q timecodin.service
systemctl restart timecodin.service
if grep -q '^TIMECODIN_DB=postgres' /etc/timecodin/timecodin.env; then
  echo "On Postgres, back up with pg_dump: the nightly copy is only for SQLite."
else
  systemctl enable -q --now timecodin-backup.timer
fi
port=$(sed -n 's/^TIMECODIN_ADDR=.*:\([0-9]*\)$/\1/p' /etc/timecodin/timecodin.env)
port=${port:-8080}
for _ in $(seq 60); do curl -fs "http://127.0.0.1:$port/healthz" >/dev/null && ok=1 && break; sleep 0.5; done
[ -n "${ok:-}" ] || die "TimeCodin didn't start; see: journalctl -u timecodin"
echo "TimeCodin is running."

say "HTTPS"
if [ -f /etc/caddy/Caddyfile ] && grep -qF "$domain" /etc/caddy/Caddyfile; then
  echo "Caddy already serves $domain."
elif ! command -v caddy >/dev/null && ! ss -Hltn '( sport = :80 or sport = :443 )' | grep -q . &&
  command -v apt-get >/dev/null && apt-get update -q >/dev/null && apt-cache show caddy >/dev/null 2>&1; then
  DEBIAN_FRONTEND=noninteractive apt-get install -yq caddy >/dev/null
  cat >/etc/caddy/Caddyfile <<CADDY
$domain {
	reverse_proxy 127.0.0.1:$port
}
CADDY
  systemctl enable -q caddy
  systemctl restart caddy
  echo "Caddy serves https://$domain and gets its certificate by itself."
else
  echo "Not set up: a web server is here already, or Caddy can't be installed from apt."
  echo "Send $domain to 127.0.0.1:$port from it. docs/self-hosting.md shows how."
fi
if command -v ufw >/dev/null && ufw status | grep -q "Status: active"; then
  ufw allow 80/tcp >/dev/null && ufw allow 443 >/dev/null && echo "Opened ports 80 and 443 in ufw."
fi

cat <<DONE

Now set the password for $admin:

  sudo -u timecodin timecodin user password $admin -db /var/lib/timecodin/timecodin.db

Then sign in at https://$domain
DONE
