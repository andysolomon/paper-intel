# Paper Intel

An unofficial build script for running [Paper Desktop](https://paper.design/downloads) on Intel Macs. Paper distributes an Apple Silicon build for macOS. This script downloads that build, verifies Paper's signature, replaces the Electron runtime with the matching x86-64 release, and builds a Go relay for `paper mcp`.

GitHub hosts the build scripts and relay source. The Paper app and Electron binaries are downloaded during setup.

## Intel macOS

Install Go 1.24 or later and Python 3. To build and verify the app without installing it, run:

```sh
./build.sh --no-install
```

The result is `build/out/Paper.app`. Run `./build.sh` to install it at `/Applications/Paper.app`. The installer only replaces an app built by this script and requires that app to be closed. Set `PAPER_DEST` to install elsewhere or `PAPER_DMG` to use a previously downloaded official DMG.

Rerun the build when Paper releases an update you need. Paper's built-in macOS updater distributes the Apple Silicon release.

The Intel build omits Paper's ARM-only plug-in for customizing the Dock tile while the app is closed.

## Linux

On Omarchy or another x86-64 or ARM64 Linux desktop with Bash, curl, and `xdg-mime`, run:

```sh
./install-linux.sh
```

The script extracts the official Paper AppImage into your user data directory, adds Paper to the app menu, and registers the `paper://` link handler. It runs without administrator access or FUSE 2. Open Paper from the app menu, then sign in. To update, quit Paper and rerun the installer.

Paper also provides native [Deb and RPM packages](https://paper.design/downloads).

## MCP

Agents working in this repo use [canvas-mcp](https://github.com/andysolomon/canvas-mcp) and no other MCP server. The [`canvas-mcp` skill](.agents/skills/canvas-mcp/SKILL.md) has the workflow, and project hooks block the rest. To check the setup on your machine, run:

```sh
python3 .agents/skills/canvas-mcp/scripts/check_binding.py
```

Canvas designs are HTML files and do not appear in Paper Desktop. Paper's own MCP server still ships inside the app; this repo does not use it.
