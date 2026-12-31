package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/coder/websocket"
	"github.com/newnol/sbox-cli/pkg/api"
	"golang.org/x/term"
)

func cmdExec(args []string) error {
	// Support combined `-it` flag cleanly
	expanded := make([]string, 0, len(args))
	for _, a := range args {
		if a == "-it" || a == "-ti" {
			expanded = append(expanded, "-i", "-t")
		} else {
			expanded = append(expanded, a)
		}
	}
	fs := flag.NewFlagSet("exec", flag.ExitOnError)
	interactive := fs.Bool("i", false, "Interactive session")
	tty := fs.Bool("t", false, "Allocate PTY over WebSocket")
	workdir := fs.String("w", "", "Working directory")
	_ = fs.Parse(expanded)

	rest := fs.Args()
	if len(rest) < 1 {
		return errors.New("usage: sbxh exec [-it] <sandbox-id> [--] [command...]")
	}
	sandboxID := rest[0]
	cmdArgs := rest[1:]
	if len(cmdArgs) > 0 && cmdArgs[0] == "--" {
		cmdArgs = cmdArgs[1:]
	}

	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	if *interactive || *tty {
		return runInteractivePTY(cfg, sandboxID)
	}
	if len(cmdArgs) == 0 {
		return errors.New("command is required for non-interactive exec (or pass -it for shell)")
	}

	var resp api.ExecResponse
	if err := apiRequest(cfg, http.MethodPost, "/api/v1/sandboxes/"+sandboxID+"/exec", api.ExecRequest{
		Command: cmdArgs,
		Workdir: *workdir,
	}, &resp); err != nil {
		return err
	}
	printExecOutput(resp)
	if resp.ExitCode != 0 {
		return exitCodeError{code: resp.ExitCode}
	}
	return nil
}

func printExecOutput(resp api.ExecResponse) {
	if resp.Stdout != "" {
		fmt.Fprint(os.Stdout, resp.Stdout)
	}
	if resp.Stderr != "" {
		fmt.Fprint(os.Stderr, resp.Stderr)
	}
	if resp.StdoutTruncated || resp.StderrTruncated {
		fmt.Fprintln(os.Stderr, "\nsbxh: command output truncated by SBX Hub")
	}
}

func runInteractivePTY(cfg cliConfig, sandboxID string) error {
	u, err := url.Parse(cfg.Server)
	if err != nil {
		return err
	}
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	default:
		u.Scheme = "ws"
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/api/v1/sandboxes/" + sandboxID + "/terminal"

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	conn, _, err := websocket.Dial(ctx, u.String(), &websocket.DialOptions{
		HTTPHeader: http.Header{
			"Authorization": []string{"Bearer " + cfg.Token},
		},
	})
	if err != nil {
		return fmt.Errorf("connect terminal websocket: %w", err)
	}
	defer conn.CloseNow()

	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		oldState, err := term.MakeRaw(fd)
		if err == nil {
			defer term.Restore(fd, oldState)
		}
		if cols, rows, err := term.GetSize(fd); err == nil {
			b, _ := json.Marshal(api.WSClientFrame{Type: "resize", Cols: uint16(cols), Rows: uint16(rows)})
			_ = conn.Write(ctx, websocket.MessageText, b)
		}
		sigCh := make(chan os.Signal, 1)
		watchTerminalResize(sigCh)
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case <-sigCh:
					if cols, rows, err := term.GetSize(fd); err == nil {
						b, _ := json.Marshal(api.WSClientFrame{Type: "resize", Cols: uint16(cols), Rows: uint16(rows)})
						_ = conn.Write(ctx, websocket.MessageText, b)
					}
				}
			}
		}()
	}

	// stdin -> websocket
	go func() {
		buf := make([]byte, 1024)
		for {
			n, err := os.Stdin.Read(buf)
			if n > 0 {
				b, _ := json.Marshal(api.WSClientFrame{Type: "input", Data: string(buf[:n])})
				if writeErr := conn.Write(ctx, websocket.MessageText, b); writeErr != nil {
					cancel()
					return
				}
			}
			if err != nil {
				cancel()
				return
			}
		}
	}()

	// websocket -> stdout
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return nil
		}
		var frame api.WSServerFrame
		if err := json.Unmarshal(data, &frame); err != nil {
			continue
		}
		switch frame.Type {
		case "output":
			_, _ = os.Stdout.WriteString(frame.Data)
		case "exit":
			if frame.Code != nil && *frame.Code != 0 {
				return exitCodeError{code: *frame.Code}
			}
			return nil
		case "error":
			fmt.Fprintf(os.Stderr, "\r\n[terminal error] %s\r\n", frame.Message)
		}
	}
}
