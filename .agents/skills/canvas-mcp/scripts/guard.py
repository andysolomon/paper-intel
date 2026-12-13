#!/usr/bin/env python3
"""PreToolUse hook for Claude Code and Codex: refuse MCP calls to any server but canvas."""
import json
import sys

# t3-code (t3_code in some clients) is the session's own plumbing, not a design server.
ALLOWED = ("canvas", "t3-code", "t3_code")

try:
    tool = json.load(sys.stdin)["tool_name"]
    blocked = tool.startswith("mcp__") and tool.split("__")[1] not in ALLOWED
except Exception as error:  # an unreadable call must not slip through
    tool, blocked = f"unreadable hook input ({error})", True

if blocked:
    print(
        f"Blocked {tool}: paper-intel uses only the canvas MCP server. "
        "Follow .agents/skills/canvas-mcp/SKILL.md.",
        file=sys.stderr,
    )
    sys.exit(2)
