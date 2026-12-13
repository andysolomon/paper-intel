#!/usr/bin/env python3
"""Check that each agent's `canvas` MCP server runs from a canvas-mcp checkout and works."""
import json
import re
import shutil
import subprocess
import sys
from pathlib import Path

REPO = re.compile(r"github\.com[:/]andysolomon/canvas-mcp(\.git)?$")
TOOLS = {
    "list_designs", "get_design", "create_design", "write_design",
    "update_style", "delete_design", "render_design", "preview_design",
}


def run(*command, stdin=None):
    result = subprocess.run(command, input=stdin, capture_output=True, text=True, timeout=60)
    if result.returncode:
        raise ValueError((result.stderr or result.stdout).strip() or f"{command[0]} failed")
    return result.stdout


def claude():
    fields = dict(re.findall(r"^\s+(Command|Args): (.*)$", run("claude", "mcp", "get", "canvas"), re.M))
    if "Command" not in fields:
        raise ValueError("canvas is not a local stdio server")
    return [fields["Command"], *fields.get("Args", "").split()]


def codex():
    server = json.loads(run("codex", "mcp", "get", "canvas", "--json"))
    if not server.get("enabled", True):
        raise ValueError("canvas is disabled")
    transport = server["transport"]
    if "command" not in transport:
        raise ValueError("canvas is not a local stdio server")
    return [transport["command"], *transport.get("args", [])]


def opencode():
    server = None
    for source in json.loads(run("opencode", "debug", "config")):  # lowest precedence first
        server = source.get("info", {}).get("mcp", {}).get("servers", {}).get("canvas", server)
    if not server:
        raise ValueError("canvas is not registered")
    if server.get("disabled") or "command" not in server:
        raise ValueError("canvas is disabled or is not a local server")
    return server["command"]


def check_source(command):
    entry = next((Path(arg) for arg in command if arg.endswith("src/index.ts")), None)
    if not entry or not entry.is_file():
        raise ValueError(f"canvas does not run a canvas-mcp checkout: {' '.join(command)}")
    origin = run("git", "-C", str(entry.parent), "remote", "get-url", "origin").strip()
    if not REPO.search(origin):
        raise ValueError(f"{entry} belongs to {origin}, not canvas-mcp")


def check_tools(command):
    requests = [
        {"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {
            "protocolVersion": "2025-03-26", "capabilities": {},
            "clientInfo": {"name": "check-binding", "version": "1"}}},
        {"jsonrpc": "2.0", "method": "notifications/initialized"},
        {"jsonrpc": "2.0", "id": 2, "method": "tools/list"},
    ]
    output = run(*command, stdin="".join(json.dumps(r) + "\n" for r in requests))
    replies = {r.get("id"): r for r in map(json.loads, output.splitlines())}
    if "result" not in replies.get(2, {}):
        raise ValueError("server started but did not list its tools")
    missing = TOOLS - {tool["name"] for tool in replies[2]["result"]["tools"]}
    if missing:
        raise ValueError(f"server lacks {', '.join(sorted(missing))}; update the checkout")


def main():
    installed = [c for c in (claude, codex, opencode) if shutil.which(c.__name__)]
    if not installed:
        sys.exit("No supported agent found (claude, codex, opencode).")
    failed = False
    for client in installed:
        try:
            command = client()
            check_source(command)
            check_tools(command)
            print(f"ok    {client.__name__}: {' '.join(command)}")
        except Exception as error:
            failed = True
            print(f"FAIL  {client.__name__}: {error}")
    sys.exit(failed)


if __name__ == "__main__":
    main()
