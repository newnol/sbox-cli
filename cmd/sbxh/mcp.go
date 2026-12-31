package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/newnol/sbox-cli/pkg/api"
)

// The bridge never loads the interactive CLI login (which can be an admin JWT).
// One invocation binds one PAT to one explicit origin. Never mix credential sources.
type mcpProfile struct {
	endpoint string
	token    string
}

func resolveMCPConfig(args []string, getenv func(string) string) (mcpProfile, error) {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(io.Discard) // A parse error could include a credential from argv.
	server := fs.String("server", "", "Hub HTTPS origin")
	token := fs.String("token", "", "Hub API token")
	dev := fs.Bool("allow-loopback-http", false, "permit HTTP on 127.0.0.1 or [::1] for development")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return mcpProfile{}, errors.New("invalid sbxh mcp options; see sbxh help")
	}
	explicit := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "token" || f.Name == "server" {
			explicit = true
		}
	})
	if !explicit {
		*server = strings.TrimSpace(getenv("SBX_HUB_URL"))
		legacy := strings.TrimSpace(getenv("SBX_HUB_SERVER"))
		if *server == "" {
			*server = legacy
		} else if legacy != "" && strings.TrimSuffix(legacy, "/") != strings.TrimSuffix(*server, "/") {
			return mcpProfile{}, errors.New("conflicting MCP server environment variables")
		}
		*token = getenv("SBX_HUB_TOKEN")
	}
	raw, pat := strings.TrimSpace(*server), strings.TrimSpace(*token)
	if raw == "" || pat == "" {
		return mcpProfile{}, errors.New("MCP requires SBX_HUB_URL and SBX_HUB_TOKEN together, or both --server and --token; sbxh login is not used")
	}
	// Match the 32-byte opaque sbxh_ tokens minted by internal/auth.GenerateAPIToken.
	encoded, ok := strings.CutPrefix(pat, "sbxh_")
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(encoded)
	legacy := ok && err == nil && len(decoded) == 32 && len(encoded) == base64.RawURLEncoding.EncodedLen(32)
	if !legacy && !api.IsMetadataPAT(pat) {
		return mcpProfile{}, errors.New("MCP requires a dedicated sbxh_ API token, not a login session")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Opaque != "" ||
		(u.Path != "" && u.Path != "/") || strings.ContainsAny(raw, "?#%") || strings.HasSuffix(u.Host, ":") {
		return mcpProfile{}, errors.New("MCP server must be a bare HTTPS origin")
	}
	if port := u.Port(); port != "" {
		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			return mcpProfile{}, errors.New("invalid MCP server port")
		}
	}
	loopback := u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
	if u.Scheme != "https" && !(u.Scheme == "http" && *dev && loopback) {
		return mcpProfile{}, errors.New("MCP requires HTTPS; local development only: --allow-loopback-http with 127.0.0.1 or [::1]")
	}
	u.Path = "/mcp"
	return mcpProfile{endpoint: u.String(), token: pat}, nil
}

func cmdMCP(args []string) error {
	cfg, err := resolveMCPConfig(args, os.Getenv)
	if err != nil {
		return err
	}

	client := &http.Client{Timeout: 180 * time.Second}
	return runMCPBridge(cfg, os.Stdin, os.Stdout, os.Stderr, client)
}

func runMCPBridge(cfg mcpProfile, in io.Reader, out io.Writer, errOut io.Writer, client *http.Client) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 64*1024), 32*1024*1024)
	// Retain injected TLS settings/timeouts but never forward credentials or
	// attach ambient browser cookies, even on a same-site redirect.
	transport := &http.Client{
		Transport: client.Transport, Timeout: client.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}

		var envelope struct {
			ID json.RawMessage `json:"id"`
		}
		if json.Unmarshal(line, &envelope) != nil {
			writeBridgeError(out, nil, -32700, "invalid MCP request")
			continue
		}
		hasID := len(envelope.ID) > 0
		id, valid := mcpID(envelope.ID, cfg.token)
		if hasID && !valid {
			writeBridgeError(out, nil, -32600, "invalid MCP request ID")
			continue
		}

		req, err := http.NewRequest(http.MethodPost, cfg.endpoint, bytes.NewReader(line))
		if err != nil {
			if hasID {
				writeBridgeError(out, envelope.ID, -32603, "failed to construct MCP request")
			}
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+cfg.token)

		resp, err := transport.Do(req)
		if err != nil {
			fmt.Fprintln(errOut, "sbxh mcp transport error")
			if hasID {
				writeBridgeError(out, envelope.ID, -32603, "MCP transport error")
			}
			continue
		}

		// Do not echo arbitrary gateway responses, redirects or transport errors
		// to stderr or the agent. They can include URL or credential details.
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_ = resp.Body.Close()
			msg := fmt.Sprintf("MCP HTTP %d", resp.StatusCode)
			fmt.Fprintln(errOut, msg)
			if hasID {
				writeBridgeError(out, envelope.ID, -32000, msg)
			}
			continue
		}
		if !hasID {
			_ = resp.Body.Close()
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxBridgeResponse+1))
		closeErr := resp.Body.Close()
		if readErr != nil || closeErr != nil || len(body) > maxBridgeResponse ||
			!writeMCPResponse(out, body, envelope.ID, id, cfg.token) {
			writeBridgeError(out, envelope.ID, -32603, "invalid MCP response")
		}
	}
	return scanner.Err()
}

func writeBridgeError(out io.Writer, id json.RawMessage, code int, msg string) {
	payload := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"error": map[string]any{
			"code":    code,
			"message": msg,
		},
	}
	b, _ := json.Marshal(payload)
	_, _ = out.Write(append(b, '\n'))
}
