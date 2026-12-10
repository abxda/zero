#!/usr/bin/env python3
"""End-to-end smoke test of a Zero lean build against the scripted model.

Usage: run_smoke.py <path to zero binary> [--no-lean]

Several passes, each in its own temporary profile and workspace (the user's
configuration is never touched):

  sandbox as shipped        informational: does the platform sandbox let a
                            shell command through on this machine?
  after `zero sandbox setup`  informational, Windows only
  without PowerShell 7      informational, Windows only: hides pwsh so Zero
                            falls back to Windows PowerShell 5.1
  sandbox switched off      required: file tools and the shell must work

--no-lean runs the same script without --lean and without the lean checks, to
compare against a build that has no lean mode. Exits non-zero if the required
pass fails.
"""
import json
import os
import re
import subprocess
import sys
import tempfile
import time
import urllib.request

HERE = os.path.dirname(os.path.abspath(__file__))
MARKER = "lean-smoke-marker-7391"
PORT = 18931
LEAN_TOOLS = ["edit_file", "exec_command", "read_file", "view_image", "write_file", "write_stdin"]


def run_pass(zero, lean, sandbox_enabled, setup=False, hide_pwsh7=False):
    """Returns the list of failed checks for one pass."""
    root = tempfile.mkdtemp(prefix="lean-smoke-")
    work = os.path.join(root, "work")
    os.makedirs(work)
    log = os.path.join(root, "requests.jsonl")
    env = dict(os.environ)
    # One isolated profile on every platform: XDG on Linux/macOS, AppData on Windows.
    for key in ("XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "APPDATA", "LOCALAPPDATA"):
        env[key] = os.path.join(root, key.lower())
        os.makedirs(env[key], exist_ok=True)
    env["ZERO_DISABLE_MODELS_FETCH"] = "1"
    if hide_pwsh7:
        path_key = next((k for k in env if k.lower() == "path"), "PATH")
        env[path_key] = os.pathsep.join(d for d in env.get(path_key, "").split(os.pathsep)
                                        if not os.path.exists(os.path.join(d, "pwsh.exe")))
        # Windows environment names are case-insensitive: drop every spelling first.
        for key in [k for k in env if k.lower() == "programfiles"]:
            del env[key]
        env["ProgramFiles"] = os.path.join(root, "no-program-files")

    def zero_run(*args, timeout=180):
        return subprocess.run([zero, *args], cwd=work, env=env, stdin=subprocess.DEVNULL,
                              capture_output=True, text=True, timeout=timeout)

    failures = []
    server = subprocess.Popen([sys.executable, os.path.join(HERE, "fake_model.py"), str(PORT), log])
    try:
        for _ in range(50):
            try:
                urllib.request.urlopen("http://127.0.0.1:%d/v1/models" % PORT, timeout=1).read()
                break
            except OSError:
                time.sleep(0.2)

        added = zero_run("providers", "add", "custom-openai-compatible", "--name", "smoke",
                         "--base-url", "http://127.0.0.1:%d/v1" % PORT, "--model", "smoke-model",
                         "--auth-header-value", "Bearer no-key")
        if added.returncode != 0:
            return ["providers add failed: " + added.stdout + added.stderr]
        if not sandbox_enabled:
            match = re.search(r"Added provider smoke to (.+config\.json)", added.stdout)
            if not match:
                return ["could not find the config path in: %r" % added.stdout]
            path = match.group(1).strip()
            with open(path, encoding="utf-8") as handle:
                config = json.load(handle)
            config["sandbox"] = {"enabled": False}
            with open(path, "w", encoding="utf-8") as handle:
                json.dump(config, handle, indent=2)

        if not lean:
            # A build without lean mode starts a remote MCP server by default; keep the test local.
            zero_run("mcp", "disable", "exa")
        if setup:
            done = zero_run("sandbox", "setup", "--json")
            print("  sandbox setup: rc=%d %s" % (done.returncode, " ".join((done.stdout + done.stderr).split())[:400]))

        policy = zero_run("sandbox", "policy")
        print("  sandbox:", " | ".join(line for line in policy.stdout.splitlines()
                                       if line.split(":")[0] in ("mode", "backend", "backend_available", "enforcement_level")))

        mode = ["--lean"] if lean else []
        run = zero_run("exec", *mode, "--auto", "high", "--max-turns", "6",
                       "--output-format", "stream-json", "smoke test")
        events = []
        for line in run.stdout.splitlines():
            if line.startswith("{"):
                try:
                    events.append(json.loads(line))
                except ValueError:
                    pass
        results = [e for e in events if e.get("type") == "tool_result"]
        for event in results:
            print("  tool_result:", event.get("status"), repr(str(event.get("output"))[:220]))
        print("  exit code:", run.returncode)
        if run.stderr.strip():
            print("  stderr:", run.stderr.strip()[:500])

        if run.returncode != 0:
            failures.append("zero exec exited with %d" % run.returncode)
        written = os.path.join(work, "smoke.txt")
        if not os.path.exists(written) or "written by lean smoke" not in open(written, encoding="utf-8").read():
            failures.append("write_file did not create smoke.txt with the expected content")
        if not any(MARKER in str(e.get("output")) for e in results):
            failures.append("exec_command did not return the shell output (marker missing)")

        requests = [json.loads(line) for line in open(log, encoding="utf-8")] if os.path.exists(log) else []
        if not requests:
            failures.append("the model server received no request")
        else:
            first = requests[0]
            system = "".join(m.get("content") or "" for m in first.get("messages", [])
                             if m.get("role") == "system" and isinstance(m.get("content"), str))
            names = sorted(t.get("function", {}).get("name", "") for t in first.get("tools", []))
            print("  requests: %d | system prompt: %d chars | tools: %s" % (len(requests), len(system), ", ".join(names)))
            if lean and len(system) > 6000:
                failures.append("system prompt is %d chars; lean should be well under 6000" % len(system))
            if lean and names != LEAN_TOOLS:
                failures.append("unexpected lean tool set: %s" % names)
    finally:
        server.terminate()
        server.wait(timeout=10)
    return failures


def main():
    args = [a for a in sys.argv[1:] if not a.startswith("--")]
    lean = "--no-lean" not in sys.argv
    zero = os.path.abspath(args[0])
    version = subprocess.run([zero, "--version"], capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=60)
    print("version:", version.stdout.strip(), "| lean:", lean)
    if lean and "lean" not in version.stdout:
        print("FAILED: binary does not report a lean version")
        return 1

    passes = [("sandbox-as-shipped", dict(sandbox_enabled=True), False)]
    if os.name == "nt":
        passes.append(("sandbox-after-setup", dict(sandbox_enabled=True, setup=True), False))
        passes.append(("sandbox-without-pwsh7", dict(sandbox_enabled=True, hide_pwsh7=True), False))
        passes.append(("sandbox-off-without-pwsh7", dict(sandbox_enabled=False, hide_pwsh7=True), False))
    passes.append(("sandbox-off", dict(sandbox_enabled=False), True))

    summary = []
    failed = False
    for name, options, required in passes:
        print("\nPass %s (%s)" % (name, "required" if required else "informational"))
        try:
            failures = run_pass(zero, lean, **options)
        except Exception as error:  # an informational pass must not hide the others
            failures = ["crashed: %r" % (error,)]
        print("  result:", "ok" if not failures else "; ".join(failures))
        summary.append("SUMMARY %s: %s" % (name, "PASS" if not failures else "FAIL"))
        failed = failed or (required and bool(failures))

    print()
    print("\n".join(summary))
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
