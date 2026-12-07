# Paper Intel

Unofficial scripts for running [Paper Desktop](https://paper.design/downloads) on Intel Macs and on Linux. Read `README.md` before changing the build.

`build.sh` downloads the official Apple Silicon app, checks Paper's signature, swaps in the matching x86-64 Electron, and builds the Go relay in `relay/` so `paper mcp` works on Intel. `install-linux.sh` installs the official AppImage for a desktop user without root. The `paper mcp` relay is the CLI this repo ships. It is not the design canvas.

## Canvas MCP

Use [canvas-mcp](https://github.com/andysolomon/canvas-mcp) for MCP. It is the design canvas: a self-hosted stdio server with no account and no call cap. A design is one `.html` file (markup plus a `<style>` block).

Use it for any request to design, mock up, sketch, or prototype a UI, screen, page, component, landing page, dashboard, or other visual, even when canvas is not named. Its tools may be deferred; load them with tool search before deciding canvas is unavailable. Use Paper's MCP, Figma, or Artifacts only when the user names them.

On this machine the server is:

```json
{
  "mcpServers": {
    "canvas": {
      "command": "/home/andysolomon/.local/share/mise/installs/bun/latest/bin/bun",
      "args": ["run", "/home/andysolomon/canvas-mcp/src/index.ts"]
    }
  }
}
```

Codex already has this as `[mcp_servers.canvas]`. For T3 Code, add or replace the `canvas` server with `t3_mcp_server_update` (command and args above). Do not write it into `settings.json`. Restart the session after registering so the tools show up. Setup for other clients is in the [canvas-mcp README](https://github.com/andysolomon/canvas-mcp).

Designs live in the canvas workspace (`CANVAS_WORKSPACE`, otherwise `designs/` next to that checkout), not in this repo.

Workflow:

1. `list_designs` to see what exists.
2. `create_design` or `write_design` to make the canvas. Omit `html` on `create_design` for the starter template. `write_design` overwrites the whole file.
3. `update_style` for one CSS rule. `selector` must equal the rule's whole selector (`h1` does not match `.hero h1` or `h1, h2`). Omit `media` for a top-level rule; pass it (for example `"(max-width: 600px)"`) to target that `@media` block. Declarations merge unless `replace` is true. If the selector matches more than one rule, nothing changes.
4. `render_design` after an edit. Read the screenshot and any console errors before calling the design done.
5. `preview_design` when someone should watch the work. Report the design path and the preview URL. The page reloads on each change.

Paths stay inside the workspace. `..`, absolute paths, and symlinks that leave it are rejected.
