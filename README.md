# Shell2 CLI (`sbxh`)

Client for [Shell2 Sandbox Hub](https://shell2.tech). No Go or source checkout required for end users.

## Install

macOS / Linux / WSL (Intel/AMD64 and ARM64):

```sh
curl -fsSL https://raw.githubusercontent.com/newnol/sbox-cli/main/install.sh | sh
```

Windows PowerShell (AMD64 and ARM64):

```powershell
irm https://raw.githubusercontent.com/newnol/sbox-cli/main/install.ps1 | iex
```

The installers download the latest stable binary from [GitHub Releases](https://github.com/newnol/sbox-cli/releases) and verify SHA-256 before installation. No administrator privileges required. On Unix, open a new shell or follow the printed PATH instructions. On Windows, the current PowerShell session and user PATH are updated.

For a specific version, set `SBXH_VERSION` (e.g. `v0.1.0`). Override the installation directory with `SBXH_INSTALL_DIR`. Re-run the installer to upgrade. For extra inspection, download the installer file first rather than piping it into a shell. You can also download the matching binary and `SHA256SUMS` manually from Releases.

## Quick start

Create a scoped API token at [Shell2 settings](https://shell2.tech/settings) (typically `sandboxes:read`, `sandboxes:write`, `exec`; do not select `mcp:only` for normal CLI usage).

```sh
sbxh --version
sbxh login --server https://shell2.tech --token YOUR_TOKEN
sbxh templates
sbxh ls
sbxh create --template shell-lab --shape small --ttl 2h
sbxh exec -it SANDBOX_ID
sbxh vault ls
sbxh app --help
```

Your login is stored in `~/.config/sbxh/config.json` (Unix mode 0600; on Windows it inherits the user directory ACL). Do not share tokens or config files. MCP uses separate `SBX_HUB_URL` and `SBX_HUB_TOKEN` environment variables. Windows interactive PTY supports initial sizing, but live resize notifications are Unix-only in the upstream CLI.

## Develop

Install Go 1.26.5 or newer and run:

```sh
go test ./...
go build -trimpath -o sbxh ./cmd/sbxh
```

Source extracted from Sandbox Hub CLI at upstream commit `15251436d3d2b06c444a284539d6efc33e984856`. Only client code and public API data types are included; no server internals or service credentials.

CI tests on Linux/macOS/Windows. Releases are built for all six OS/architecture combinations and carry a SHA-256 manifest. To release, update `VERSION` on `main`; the workflow publishes the new version after tests pass.

Copyright © Newnol. All rights reserved unless a separate license is provided.
