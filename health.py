"""Forward Engine logs and remember a failed core loop until the next start."""

import json
import os
import signal
import subprocess
import sys
import urllib.request
from pathlib import Path

FAILED = Path("/tmp/acestream-core-failed")
CORE_ERROR = b"|AceStreamCoreThread|acestream.LM|_run: error"
VERSION = "http://127.0.0.1:6878/webui/api/service?method=get_version"


def check():
    if FAILED.exists():
        sys.exit("AceStreamCoreThread: core loop failed")
    client = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    with client.open(VERSION, timeout=3) as response:
        data = json.load(response)
    if data.get("error") is not None or not data.get("result", {}).get("version"):
        sys.exit("Invalid Engine version response")


def run(command):
    FAILED.unlink(missing_ok=True)
    with subprocess.Popen(
        command, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, start_new_session=True, bufsize=-1
    ) as engine:

        def forward(signum, frame):
            try:
                os.killpg(engine.pid, signum)
            except ProcessLookupError:
                pass

        for sig in (signal.SIGTERM, signal.SIGINT):
            signal.signal(sig, forward)
        for line in engine.stdout:
            if CORE_ERROR in line:
                FAILED.touch()
            sys.stdout.buffer.write(line)
            sys.stdout.buffer.flush()
        return engine.wait()


if __name__ == "__main__":
    if sys.argv[1:] == ["check"]:
        check()
    else:
        sys.exit(run(sys.argv[1:]))
