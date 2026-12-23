#!/bin/sh
# Connects this computer to TimeCodin:
#
#   curl -fsSL @ORIGIN@/install.sh | sh
#
# It gets the newest release from GitHub and checks it, puts the program in
# ~/.timecodin/bin, adds the extension to VS Code, Cursor, Windsurf and
# VSCodium if you have them, and signs this computer in through your browser.
# It never needs sudo. Set TIMECODIN_NO_EDITOR=1 to leave your editors alone.
#
# To keep everything on this computer, without an account anywhere:
#
#   curl -fsSL @ORIGIN@/install.sh | TIMECODIN_LOCAL=1 sh
#
# That starts TimeCodin here instead of signing in, and opens it to set it up.
set -eu

server='@ORIGIN@'
releases='https://github.com/@REPO@/releases'
tmp=''

say() { printf '%s\n' "$*"; }
die() {
  printf 'error: %s\n' "$*" >&2
  exit 1
}
has() { command -v "$1" >/dev/null 2>&1; }
clean() { [ -z "$tmp" ] || rm -rf "$tmp"; }

sum() {
  if has sha256sum; then sha256sum "$1"; else shasum -a 256 "$1"; fi | cut -d ' ' -f 1
}

# get downloads a file of the release and checks it against SHA256SUMS.
get() {
  curl -fsSL --retry 3 -o "$tmp/$1" "$releases/download/$tag/$1" || die "could not download $1"
  want=$(awk -v f="$1" '$2 == f || $2 == "*" f { print $1 }' "$tmp/SHA256SUMS")
  [ -n "$want" ] && [ "$want" = "$(sum "$tmp/$1")" ] || die "$1 isn't the file that was released, so it was not installed"
}

editors() {
  for name in code cursor windsurf codium; do
    if has "$name"; then command -v "$name"; continue; fi
    # On a Mac the command is often only inside the app.
    case $name in
      code) app='Visual Studio Code' ;;
      cursor) app=Cursor ;;
      windsurf) app=Windsurf ;;
      codium) app=VSCodium ;;
    esac
    for dir in /Applications "$HOME/Applications"; do
      if [ -x "$dir/$app.app/Contents/Resources/app/bin/$name" ]; then
        printf '%s\n' "$dir/$app.app/Contents/Resources/app/bin/$name"
        break
      fi
    done
  done
}

add_extension() {
  file=timecodin-vscode.vsix
  [ -z "${TIMECODIN_NO_EDITOR:-}" ] || return 0
  grep -q " [*]*$file\$" "$tmp/SHA256SUMS" || return 0 # a release from before it was included
  editors >"$tmp/editors"
  if [ ! -s "$tmp/editors" ]; then
    say "No VS Code, Cursor, Windsurf or VSCodium found. If you use one, install the extension from"
    say "  $releases/latest/download/$file"
    return 0
  fi
  get "$file"
  while IFS= read -r editor; do
    # Up to 0.5.0 it had another publisher, so an editor would keep both.
    "$editor" --uninstall-extension timecodin.timecodin >/dev/null 2>&1 </dev/null || true
    if "$editor" --install-extension "$tmp/$file" --force >"$tmp/log" 2>&1 </dev/null; then
      say "Added the extension to $(basename "$editor")."
    else
      say "Could not add the extension to $(basename "$editor"). Get it from $releases/latest/download/$file"
    fi
  done <"$tmp/editors"
}

# add_to_path makes "timecodin" work in new terminals.
add_to_path() {
  if has timecodin; then return 0; fi
  # The unexpanded $HOME is meant for the file.
  # shellcheck disable=SC2016
  line='export PATH="$HOME/.timecodin/bin:$PATH"'
  case $(basename "${SHELL:-sh}") in
    zsh) file=${ZDOTDIR:-$HOME}/.zshrc ;;
    bash) if [ "$os" = darwin ]; then file=$HOME/.bash_profile; else file=$HOME/.bashrc; fi ;;
    fish)
      file=${XDG_CONFIG_HOME:-$HOME/.config}/fish/conf.d/timecodin.fish
      # shellcheck disable=SC2016
      line='fish_add_path "$HOME/.timecodin/bin"'
      ;;
    *) file=$HOME/.profile ;;
  esac
  if ! grep -qsF "$line" "$file"; then
    if ! { mkdir -p "$(dirname "$file")" && printf '\n# TimeCodin\n%s\n' "$line" >>"$file"; } 2>/dev/null; then
      say "Could not change $file. To use timecodin in a terminal, add this line to it: $line"
      return 0
    fi
  fi
  say "Added ~/.timecodin/bin to your PATH in $file. New terminals will find timecodin."
}

main() {
  if [ "$(id -u)" = 0 ] && [ -n "${SUDO_USER:-}" ]; then
    die "run this without sudo, as yourself"
  fi
  for need in curl tar awk; do has "$need" || die "this needs $need; install it and try again"; done
  has sha256sum || has shasum || die "this needs sha256sum; install it and try again"

  case $(uname -s) in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    *) die "there is no download for $(uname -s). On Windows, use the PowerShell command at $server" ;;
  esac
  case $(uname -m) in
    x86_64 | amd64) arch=amd64 ;;
    arm64 | aarch64) arch=arm64 ;;
    *) die "there is no download for $(uname -m)" ;;
  esac
  # A terminal running under Rosetta says Intel on an Apple chip.
  if [ "$os" = darwin ] && [ "$(sysctl -n sysctl.proc_translated 2>/dev/null || true)" = 1 ]; then arch=arm64; fi

  tmp=$(mktemp -d)
  trap clean EXIT
  trap 'exit 1' HUP INT TERM

  latest=$(curl -fsSLI --retry 3 -o /dev/null -w '%{url_effective}' "$releases/latest") || die "could not reach GitHub"
  tag=${latest##*/}
  case $tag in v[0-9]*) ;; *) die "could not find the newest release at $releases" ;; esac
  say "Getting TimeCodin $tag..."
  curl -fsSL --retry 3 -o "$tmp/SHA256SUMS" "$releases/download/$tag/SHA256SUMS" || die "could not download the list of files"
  file=timecodin_${tag#v}_${os}_${arch}.tar.gz
  get "$file"
  tar -xzf "$tmp/$file" -C "$tmp" timecodin
  "$tmp/timecodin" version >/dev/null || die "the program doesn't run on this computer"

  bin=$HOME/.timecodin/bin
  mkdir -p "$bin"
  chmod 700 "$HOME/.timecodin"
  # Next to its place first, so it is swapped in whole even while in use.
  cp "$tmp/timecodin" "$bin/.timecodin.new"
  chmod 755 "$bin/.timecodin.new"
  mv -f "$bin/.timecodin.new" "$bin/timecodin"
  say "Installed $bin/timecodin"
  add_to_path
  add_extension
  clean
  tmp=''
  say

  if [ -n "${TIMECODIN_LOCAL:-}" ]; then
    if ! (: </dev/tty) 2>/dev/null; then
      say "Now start it: $bin/timecodin serve"
      return 0
    fi
    say "Starting TimeCodin on this computer. It runs until you close this window or press Ctrl-C."
    say "To start it again later: timecodin serve"
    exec "$bin/timecodin" serve </dev/tty
  fi

  # The script itself arrives on stdin, so the terminal is asked for by name.
  if (: </dev/tty) 2>/dev/null; then
    "$bin/timecodin" login -server "$server" </dev/tty
    say
    say "All set. If your editor is open, restart it, then code as usual."
  else
    say "Now sign in: $bin/timecodin login -server $server"
  fi
}

# On the last line, so a download that was cut short does nothing.
main
