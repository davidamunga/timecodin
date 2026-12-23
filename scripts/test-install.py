"""Runs the install command the way a new user does, without GitHub.

    python3 scripts/test-install.py

It builds the program, serves it as a pretend release, starts a TimeCodin
server, and runs the script that server hands out, in an empty home folder
with a pretend VS Code. On Windows it runs the PowerShell script in both
Windows PowerShell and PowerShell 7, and changes the user's PATH.
"""

import hashlib
import http.server
import io
import json
import os
import pathlib
import platform
import re
import shutil
import socket
import subprocess
import sys
import tarfile
import tempfile
import threading
import time
import urllib.request

ROOT = pathlib.Path(__file__).resolve().parent.parent
WINDOWS = os.name == "nt"
EXE = "timecodin.exe" if WINDOWS else "timecodin"
TAG = "v9.8.7"


def free_port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def main():
    work = pathlib.Path(tempfile.mkdtemp())
    files = {}
    built = work / EXE
    subprocess.run(["go", "build", "-trimpath", "-ldflags", f"-X main.release={TAG}", "-o", str(built), "./cmd/timecodin"], cwd=ROOT, check=True)

    arch = "arm64" if platform.machine().lower() in ("arm64", "aarch64") and not WINDOWS else "amd64"
    system = {"Darwin": "darwin", "Linux": "linux", "Windows": "windows"}[platform.system()]
    archive = f"timecodin_{TAG[1:]}_{system}_{arch}.tar.gz"
    packed = io.BytesIO()
    with tarfile.open(fileobj=packed, mode="w:gz") as t:
        t.add(built, EXE)
    files[archive] = packed.getvalue()
    files["timecodin-vscode.vsix"] = b"a pretend extension"
    good = "".join(f"{hashlib.sha256(b).hexdigest()}  {n}\n" for n, b in files.items()).encode()
    files["SHA256SUMS"] = good

    class Releases(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            if self.path == "/latest":
                self.send_response(302)
                self.send_header("Location", f"/tag/{TAG}")
                self.end_headers()
                return
            body = b"page" if self.path == f"/tag/{TAG}" else files.get(self.path.removeprefix(f"/download/{TAG}/"))
            self.send_response(200 if body else 404)
            self.send_header("Content-Length", str(len(body or b"")))
            self.end_headers()
            if self.command != "HEAD":
                self.wfile.write(body or b"")

        do_HEAD = do_GET

        def log_message(self, *args):
            pass

    github = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Releases)
    threading.Thread(target=github.serve_forever, daemon=True).start()

    port = free_port()
    address = f"http://127.0.0.1:{port}"
    env = dict(os.environ, HOME=str(work / "server"))
    env.pop("GOROOT", None)  # its list of time zones must come from the program
    log = open(work / "server.log", "w")
    server = subprocess.Popen([str(built), "serve", "-addr", f"127.0.0.1:{port}", "-db", str(work / "t.db"), "-update-check=false"], env=env, stdout=log, stderr=log)
    try:
        name = "install.ps1" if WINDOWS else "install.sh"
        for _ in range(100):
            try:
                script = urllib.request.urlopen(f"{address}/{name}").read().decode()
                break
            except OSError:
                time.sleep(0.1)
        knows_time_zones(address, work / "server.log")
        repo = "$repo" if WINDOWS else "davidamunga/timecodin"
        real = f"https://github.com/{repo}/releases"
        assert script.count(real) == 1, "where the script gets releases has moved"
        script = script.replace(real, f"http://127.0.0.1:{github.server_port}")

        shells = [["powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", "-"], ["pwsh", "-NoProfile", "-Command", "-"]] if WINDOWS else [["sh"], ["bash"]]
        for shell in shells:
            check(shell, script, work / shell[0], address, files, archive, good)
            print("ok:", shell[0])
    finally:
        server.terminate()
        server.wait()
        log.close()
        github.shutdown()
        shutil.rmtree(work, ignore_errors=True)


def knows_time_zones(address, log):
    """Windows has no list of them, so the program brings its own."""
    for _ in range(50):
        found = re.search(r"API key: (\S+)", log.read_text())
        if found:
            break
        time.sleep(0.1)
    ask = urllib.request.Request(f"{address}/api/v1/users/current/status_bar/today?timezone=Africa/Nairobi", headers={"Authorization": "Bearer " + found[1]})
    today = json.load(urllib.request.urlopen(ask))["data"]["range"]
    assert today["start"].endswith("T21:00:00Z"), today


def check(shell, script, home, address, files, archive, good):
    tools = home / "tools"
    tools.mkdir(parents=True)
    called = home / "editor.txt"
    if WINDOWS:
        (tools / "code.cmd").write_text(f'@echo %* >> "{called}"\r\n@exit /b 0\r\n')
    else:
        (tools / "code").write_text(f'#!/bin/sh\necho "$@" >> "{called}"\n')
        (tools / "code").chmod(0o755)
    # A TimeCodin this computer has already is not the new user's.
    others = [d for d in os.environ["PATH"].split(os.pathsep) if not (pathlib.Path(d) / EXE).exists()]
    env = dict(os.environ, HOME=str(home), USERPROFILE=str(home), HOMEDRIVE=home.drive, HOMEPATH=str(home)[len(home.drive):], SHELL="/bin/zsh", PATH=os.pathsep.join([str(tools), *others]))
    env.pop("ZDOTDIR", None)
    program = home / ".timecodin" / "bin" / EXE

    def run():
        # Apart from any terminal, so it can't stop to sign in.
        if WINDOWS:
            file = home / "install.ps1"
            file.write_text(script)
            args = shell[:-1] + [f"Get-Content -Raw '{file}' | Invoke-Expression"]
            r = subprocess.run(args, env=env, input="", capture_output=True, text=True, timeout=120)
        else:
            r = subprocess.run(shell, env=env, input=script, capture_output=True, text=True, timeout=120, start_new_session=True)
        return r, r.stdout + r.stderr

    # A changed download must never be installed.
    whole = files[archive]
    files[archive] = whole + b"x"
    r, out = run()
    assert r.returncode != 0 and "isn't the file that was released" in out and not program.exists(), out
    files[archive] = whole

    # A script cut short does nothing.
    if not WINDOWS:
        half = subprocess.run(shell, env=env, input=script[: script.rindex("main")], capture_output=True, text=True, start_new_session=True)
        assert not program.exists(), half.stdout + half.stderr

    # Twice, because people do.
    for _ in range(2):
        r, out = run()
        assert r.returncode == 0 and f"login -server {address}" in out, out
        said = subprocess.run([str(program), "version"], capture_output=True, text=True, check=True).stdout
        assert said.strip() == f"timecodin {TAG[1:]}", said
        assert "Added the extension to code" in out, out
    calls = called.read_text()
    assert calls.count("--install-extension") == 2 and "timecodin-vscode.vsix" in calls, calls
    first = calls.split("--install-extension")[0]
    assert "--uninstall-extension timecodin.timecodin" in first, calls
    if not WINDOWS:
        rc = (home / ".zshrc").read_text()
        assert rc.count(".timecodin/bin") == 1, rc

    # Keeping everything on this computer: nothing to sign in to.
    env["TIMECODIN_LOCAL"] = "1"
    r, out = run()
    del env["TIMECODIN_LOCAL"]
    assert r.returncode == 0 and "Now start it:" in out and "serve" in out and "login -server" not in out, out

    if not WINDOWS:
        start_here(shell, script, home, dict(env, TIMECODIN_LOCAL="1"))

    # A release from before the extension was included still installs.
    files["SHA256SUMS"] = b"".join(x for x in good.splitlines(True) if b"vsix" not in x)
    r, out = run()
    files["SHA256SUMS"] = good
    assert r.returncode == 0 and "extension" not in out, out


def start_here(shell, script, home, env):
    """In a terminal, the local install starts the server, connects this
    computer to it and opens the link that signs in."""
    import pty
    import signal

    opened = home / "opened.txt"
    for name in ("open", "xdg-open"):
        (home / "tools" / name).write_text(f'#!/bin/sh\necho "$1" >> "{opened}"\n')
        (home / "tools" / name).chmod(0o755)
    file = home / "install.sh"
    file.write_text(script)
    address = f"127.0.0.1:{free_port()}"
    for name in [n for n in env if n.startswith("TIMECODIN_") and n != "TIMECODIN_LOCAL"] + ["SSH_CONNECTION"]:
        env.pop(name, None)
    env.update(TIMECODIN_ADDR=address, TIMECODIN_UPDATE_CHECK="false")
    pid, terminal = pty.fork()
    if pid == 0:
        os.execvpe("sh", ["sh", "-c", f'cat "{file}" | {shell[0]}'], env)
    out = []

    def read():
        try:
            while part := os.read(terminal, 4096):
                out.append(part)
        except OSError:
            pass  # the terminal closed

    threading.Thread(target=read, daemon=True).start()
    try:
        for _ in range(300):
            if opened.exists() and opened.read_text().endswith("\n"):
                break
            time.sleep(0.1)
        said = b"".join(out).decode(errors="replace")
        assert opened.exists(), said
        link = opened.read_text().strip()
        assert link.startswith(f"http://{address}/start#token="), link
        body = json.dumps({"token": link.split("token=")[1]}).encode()
        ask = urllib.request.Request(f"http://{address}/api/auth/start", body, {"Content-Type": "application/json"})
        assert urllib.request.urlopen(ask).status == 200, said
        config = (home / ".timecodin" / "config").read_text()
        assert f"http://{address}/api/v1" in config, config
    finally:
        os.killpg(pid, signal.SIGINT)  # as Ctrl-C does
        os.waitpid(pid, 0)
        os.close(terminal)


if __name__ == "__main__":
    sys.exit(main())
