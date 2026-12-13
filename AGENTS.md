# Paper Intel

Unofficial scripts for running [Paper Desktop](https://paper.design/downloads) on Intel Macs and on Linux. Read `README.md` before changing the build.

`build.sh` downloads the official Apple Silicon app, checks Paper's signature, swaps in the matching x86-64 Electron, and builds the Go relay in `relay/` so `paper mcp` works on Intel. `install-linux.sh` installs the official AppImage for a desktop user without root. The `paper mcp` relay is the CLI this repo ships. It is not the design canvas.

## MCP

This repo uses one MCP server: `canvas`, from [canvas-mcp](https://github.com/andysolomon/canvas-mcp). Do not use Paper Desktop's MCP, Figma, Artifacts or any other server here, even when one is named. T3 Code's own `t3-code` tools are the only exception.

Before any design work, MCP setup, or MCP failure, read and follow the `canvas-mcp` skill at `.agents/skills/canvas-mcp/SKILL.md`. Hooks in `.claude/` and `.codex/` refuse calls to other servers; `opencode.json` denies the ones known on this machine.
