package main

import (
	"errors"
	"fmt"
	"os"
)

var version = "dev"

type exitCodeError struct {
	code int
}

func (e exitCodeError) Error() string {
	return fmt.Sprintf("exit status %d", e.code)
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}
	cmd := os.Args[1]
	args := os.Args[2:]

	var err error
	switch cmd {
	case "login":
		err = cmdLogin(args)
	case "templates":
		err = cmdTemplates()
	case "create":
		err = cmdCreate(args)
	case "ls", "list":
		err = cmdList(args)
	case "exec":
		err = cmdExec(args)
	case "cp":
		err = cmdCopy(args)
	case "ttl":
		err = cmdTTL(args)
	case "stop":
		err = cmdSimpleAction("stop", args)
	case "start":
		err = cmdSimpleAction("start", args)
	case "rm", "delete":
		err = cmdRemove(args)
	case "vault", "vaults":
		err = cmdVault(args)
	case "app":
		err = cmdApp(args)
	case "mcp":
		err = cmdMCP(args)
	case "-v", "--version", "version":
		fmt.Println("sbxh " + version)
		return
	case "-h", "--help", "help":
		usage()
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", cmd)
		usage()
		os.Exit(1)
	}
	if err != nil {
		var ec exitCodeError
		if errors.As(err, &ec) {
			os.Exit(ec.code)
		}
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Println(`sbxh — SBX Hub CLI

Usage:
  sbxh --version
  sbxh login --server <url> [--token <sbxh_token> | --email <email> [--password <pw>]]
  sbxh templates
  sbxh create --template <slug> [--shape <shape>] [--ttl <dur>] [--on-timeout <stop|delete>] [--account-mode pool]
  sbxh ls [--all]
  sbxh exec [-i] [-t] [-w <workdir>] <sandbox-id> [--] [command...]
  sbxh cp <local-path> <sandbox-id>:<remote-path>
  sbxh cp <sandbox-id>:<remote-path> <local-path>
  sbxh ttl +<duration> <sandbox-id>
  sbxh stop <sandbox-id>
  sbxh start <sandbox-id>
  sbxh rm <sandbox-id>
  sbxh vault ls [vault://<name-or-id>[/path]]
  sbxh vault create [--name <label>] [--size-gb <gb>] [--mount /workspace/data]
  sbxh vault keygen [--out ~/.config/sbxh/vault.key]
  sbxh vault sync [--delete] [--compress auto] [--encrypt] <local-dir> vault://<name-or-id>[/prefix]
  sbxh vault push [--encrypt] <local-file> vault://<name-or-id>/<remote-path>
  sbxh vault pull [--decrypt] vault://<name-or-id>/<remote-path> <local-file>
  sbxh app deploy <directory> --slug <slug> [--name <name>] [--port 3000] [--shape small]
      [--start-command <cmd>] [--template <slug>] [--description <text>]
      [--idle-timeout <sec>] [--wake]
  sbxh mcp [--allow-loopback-http] [--server <https-origin> --token <sbxh_token>]
    Prefer SBX_HUB_URL and SBX_HUB_TOKEN together; sbxh login is never used for MCP.`)
}
