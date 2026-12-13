---
name: canvas-mcp
description: Binds paper-intel to canvas-mcp, the only MCP server this repo uses. Use for any MCP question or design work here - designing, mocking up, restyling or previewing a UI, setting up or registering an MCP server, connecting an agent to Paper, or a blocked or missing MCP tool. Not for editing the build scripts or the Go relay source.
---

# Canvas MCP

paper-intel uses one MCP server: `canvas`, run from a checkout of [canvas-mcp](https://github.com/andysolomon/canvas-mcp). Paper Desktop's own MCP, Figma, Artifacts and every other server are off limits here, even when the user names one. T3 Code's own tools (`t3-code`) are the exception, because they run the session rather than do the work.

Canvas and Paper Desktop do not share files. Canvas designs are HTML files; they never appear in Paper, and canvas cannot read or change a Paper file. If a request needs a Paper file, say that and offer to rebuild the design in canvas from a screenshot or export.

## Design

1. Load the `canvas` tools, with tool search if they are deferred. If there are none, go to **Repair**. Done when `list_designs` answers.
2. Keep this repo's designs under `paper-intel/` in the workspace, such as `paper-intel/installer.html`. The workspace is shared with other projects, so leave other folders alone. `write_design` replaces the whole file: call `get_design` first if it exists.
3. Make targeted changes with `update_style`. `selector` must equal the rule's whole selector (`h1` does not match `.hero h1`). Pass `media` to reach a rule inside `@media`.
4. Call `render_design`. Done when the screenshot looks right and it reports no console errors.
5. Call `preview_design`. Report the design path and the preview URL.

## Repair

Use this when canvas tools are missing or failing, or after any MCP config change.

1. From the repo root, run `python3 .agents/skills/canvas-mcp/scripts/check_binding.py`. It checks that `canvas` in Claude Code, Codex and OpenCode starts from a canvas-mcp checkout, and that the server offers the tools above.
2. Fix what it reports. The checkout is `~/canvas-mcp` on the Omarchy machine. Registering a server changes the user's global config, so ask first. Never point `canvas` at another server or register a second design server.
3. Done when the script exits 0. Tell the user to restart the session, since tools load at startup.

If canvas itself has a bug or lacks a tool, the fix belongs in the canvas-mcp repo. Say so; do not switch to another server.

## When a call is blocked

`scripts/guard.py` refuses every MCP call outside the allowed servers. Do the work with canvas, or tell the user canvas cannot do it. Do not go around the guard with `paper mcp`, with HTTP calls to Paper's port 29979, or by editing the guard. Only the user lifts it, by changing `ALLOWED` in that file.

Testing the Go relay in `relay/` is not MCP use: run it in a shell and pipe JSON-RPC to it.
