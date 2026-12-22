#!/bin/bash
# Lets GitHub update your server after each release. Run it once, on your own
# computer, from your copy of the repository, signed in with the GitHub CLI:
#
#   deploy/github-deploy.sh <ssh name of the server> <its web address>
#   deploy/github-deploy.sh myserver https://time.example.com
#
# It makes a new key. The server lets that key do one thing: update TimeCodin to
# the newest release. It can't open a shell, copy files or choose a version.
# GitHub gets the private half, for jobs on main only, and no copy stays here.
# Running it again replaces the key.
set -euo pipefail

# The part that runs on the server, as root.
if [ "${1:-}" = --on-server ]; then
  key=${2:?no key}
  [ "$(id -u)" = 0 ] || { echo "This part needs sudo."; exit 1; }
  [[ $key =~ ^ssh-ed25519\ [A-Za-z0-9+/=]+$ ]] || { echo "That isn't a public key."; exit 1; }
  [ -x /usr/local/bin/timecodin ] || { echo "TimeCodin isn't at /usr/local/bin/timecodin."; exit 1; }
  command -v visudo >/dev/null || { echo "This server has no sudo."; exit 1; }

  home=/var/lib/timecodin-deploy
  id timecodin-deploy >/dev/null 2>&1 ||
    useradd --system --home-dir "$home" --no-create-home --shell /bin/sh timecodin-deploy

  cat >/usr/local/sbin/timecodin-deploy <<'DEPLOY'
#!/bin/bash
# Run by GitHub after a release, through the timecodin-deploy user.
set -euo pipefail
trap '' HUP # a lost connection doesn't stop an update halfway
exec 9>/run/timecodin-deploy.lock
flock -w 600 9
/usr/local/bin/timecodin update
/usr/local/bin/timecodin version
DEPLOY
  chmod 755 /usr/local/sbin/timecodin-deploy

  rule=$(mktemp)
  echo 'timecodin-deploy ALL=(root) NOPASSWD: /usr/local/sbin/timecodin-deploy ""' >"$rule"
  visudo -cqf "$rule"
  install -m 440 "$rule" /etc/sudoers.d/timecodin-deploy
  rm "$rule"

  # Everything here belongs to root, so the key can't be used to add another.
  install -d -m 755 "$home" "$home/.ssh"
  echo "restrict,command=\"sudo -n /usr/local/sbin/timecodin-deploy\" $key github" >"$home/.ssh/authorized_keys"
  chmod 644 "$home/.ssh/authorized_keys"
  echo "The server is ready."
  exit 0
fi

server=${1:?usage: deploy/github-deploy.sh <ssh name of the server> <its web address>}
url=${2:?usage: deploy/github-deploy.sh <ssh name of the server> <its web address>}
url=${url%/}
[[ $url =~ ^https://[A-Za-z0-9.-]+(:[0-9]+)?$ ]] || { echo "The address should look like https://time.example.com"; exit 1; }
repo=$(gh repo view --json nameWithOwner -q .nameWithOwner)
host=$(ssh -G "$server" | awk '$1 == "hostname" {print $2}')
port=$(ssh -G "$server" | awk '$1 == "port" {print $2}')
if [ "$port" = 22 ]; then at=$host; else at="[$host]:$port"; fi
known=$(ssh-keygen -F "$at" | grep -v '^#') || { echo "Connect once with: ssh $server"; exit 1; }

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
ssh-keygen -q -t ed25519 -N '' -C github -f "$work/key"
public=$(cut -d' ' -f1,2 "$work/key.pub")

echo "1. Setting up $server. It may ask for your password there."
there=$(ssh "$server" mktemp)
scp -q "$0" "$server:$there"
ssh -t "$server" "sudo bash $there --on-server '$public'; code=\$?; rm -f $there; exit \$code"

echo "2. Trying the key. It updates the server if there is a newer release."
printf '%s\n' "$known" >"$work/known_hosts"
ssh -n -i "$work/key" -o IdentitiesOnly=yes -o IdentityAgent=none -o BatchMode=yes \
  -o UserKnownHostsFile="$work/known_hosts" -o StrictHostKeyChecking=yes "ssh://timecodin-deploy@$host:$port"

echo "3. Setting up $repo on GitHub."
for environment in production editor-stores; do
  gh api "repos/$repo/environments/$environment" >/dev/null 2>&1 && continue
  gh api -X PUT "repos/$repo/environments/$environment" --silent \
    -F 'deployment_branch_policy[protected_branches]=false' -F 'deployment_branch_policy[custom_branch_policies]=true'
  gh api -X POST "repos/$repo/environments/$environment/deployment-branch-policies" --silent -f name=main
done
gh secret set DEPLOY_KEY --repo "$repo" --env production <"$work/key"
gh secret set DEPLOY_KNOWN_HOSTS --repo "$repo" --env production <"$work/known_hosts"
gh variable set DEPLOY_HOST --repo "$repo" --body "$host:$port"
gh variable set DEPLOY_URL --repo "$repo" --body "$url"
# So the Release workflow can open the pull request for the next version.
gh api -X PUT "repos/$repo/actions/permissions/workflow" --silent \
  -f default_workflow_permissions=read -F can_approve_pull_request_reviews=true

echo "Done. From now on, each release of $repo updates $url."
