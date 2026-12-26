"""Smoke-test local handshakes without using real credentials or sending a prompt."""
import json
import os
from pathlib import Path
import select
import subprocess
import tempfile
import time

root = Path(os.environ.get("HARMONYGET_HOME", Path.home() / ".harmonyget"))
cases = [
    ("codex", ["app-server"], dict(jsonrpc="2.0", id=1, method="initialize",
      params=dict(clientInfo=dict(name="harmonyget", title="HarmonyGet", version="0.1.4")))),
    ("agy", ["acp"], dict(jsonrpc="2.0", id=1, method="initialize",
      params=dict(protocolVersion=1, clientCapabilities={}))),
    ("claude", ["--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--print"],
     dict(type="control_request", request_id="probe",
          request=dict(subtype="initialize", hooks={}, sdkMcpServers=[], agents={})))
]


def probe(name, args, request):
    with tempfile.TemporaryDirectory(dir=root) as home:
        env = dict(HOME=home, TMPDIR=home, SHELL="/usr/bin/zsh", LANG="en_US.UTF-8",
                   PATH="/usr/bin:/bin:/system/bin", CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC="1")
        p = subprocess.Popen([root / "bin" / name, *args], env=env, cwd=home,
                             stdin=subprocess.PIPE, stdout=subprocess.PIPE, bufsize=0)
        try:
            p.stdin.write(json.dumps(request).encode() + b"\n")
            deadline = time.monotonic() + 25
            while time.monotonic() < deadline:
                if not select.select([p.stdout], [], [], 1)[0]:
                    continue
                line = p.stdout.readline()
                if not line:
                    break
                reply = json.loads(line)
                if name == "claude":
                    if reply.get("request_id") == "probe" or reply.get("type") == "control_response":
                        assert reply["response"]["request_id"] == "probe"
                        assert reply["response"]["subtype"] == "success"
                        return
                elif reply.get("id") == 1:
                    key = "userAgent" if name == "codex" else "protocolVersion"
                    assert key in reply["result"]
                    return
            raise RuntimeError(f"{name} did not initialize")
        finally:
            p.stdin.close()
            try:
                p.wait(timeout=4)
            except subprocess.TimeoutExpired:
                p.kill()
                p.wait()
            p.stdout.close()


for case in cases:
    probe(*case)
    print(case[0], "OK")
