package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestMCPResponseContract(t *testing.T) {
	escapedPAT := strings.Replace(testPAT, "s", `\u0073`, 1)
	for _, tc := range []struct {
		name, reqID, responseID, fields, want string
	}{
		{"escaped ID", `"ab"`, `"a\u0062"`, `"result":{"text":"verified"}`, "verified"},
		{"large integer", "9007199254740993", "9007199254740993", `"result":{"text":"verified"}`, "verified"},
		{"typed ID", `"7"`, "7", `"result":{}`, ""},
		{"wrong integer", "9007199254740993", "9007199254740992", `"result":{}`, ""},
		{"null ID", "7", "null", `"result":{}`, ""},
		{"object ID", "7", "{}", `"result":{}`, ""},
		{"array ID", "7", "[]", `"result":{}`, ""},
		{"bool ID", "7", "true", `"result":{}`, ""},
		{"fractional ID", "7", "7.1", `"result":{}`, ""},
		{"neither", "7", "7", `"details":"private"`, ""},
		{"both", "7", "7", `"result":{},"error":{"code":-1,"message":"private"}`, ""},
		{"missing code", "7", "7", `"error":{"message":"private"}`, ""},
		{"missing message", "7", "7", `"error":{"code":-1}`, ""},
		{"fractional code", "7", "7", `"error":{"code":0.1,"message":"private"}`, ""},
		{"null error", "7", "7", `"error":null`, ""},
		{"safe error", "7", "7", `"error":{"code":-32003,"message":"private ` + escapedPAT + `","data":"private"}`, "-32003"},
		{"tool error", "7", "7", `"result":{"isError":true,"content":[{"text":"private ` + escapedPAT + `"}]}`, "MCP tool failed"},
		{"escaped echo", "7", "7", `"result":{"content":[{"text":"` + escapedPAT + `"}]}`, ""},
		{"only result", "7", "7", `"result":{"content":[{"text":"verified"}]},"details":"private"`, "verified"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			frame := json.RawMessage(`{"jsonrpc":"2.0","id":` + tc.responseID + `,` + tc.fields + `}`)
			key, ok := mcpID(json.RawMessage(tc.reqID), testPAT)
			if !ok {
				t.Fatal("invalid test request ID")
			}
			var out bytes.Buffer
			valid := writeMCPResponse(&out, frame, json.RawMessage(tc.reqID), key, testPAT)
			if valid != (tc.want != "") || (!valid && out.Len() != 0) || !strings.Contains(out.String(), tc.want) ||
				strings.Contains(out.String(), "private") || strings.Contains(out.String(), testPAT) || strings.Contains(out.String(), escapedPAT) {
				t.Fatal("unexpected response contract or diagnostic exposure")
			}
		})
	}
}

type mockMCPTransport func(*http.Request) (*http.Response, error)

func (f mockMCPTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type checkedBody struct {
	io.Reader
	closed bool
	err    error
}

func (b *checkedBody) Close() error { b.closed = true; return b.err }

type mockReadError struct{}

func (mockReadError) Read([]byte) (int, error) { return 0, errors.New("private read error") }

func TestMCPBoundedResponse(t *testing.T) {
	const frame = `{"jsonrpc":"2.0","id":1,"result":{"ok":true}}`
	for _, mode := range []string{"ok", "short read", "close error", "oversized", "notification"} {
		t.Run(mode, func(t *testing.T) {
			body := &checkedBody{Reader: strings.NewReader(frame)}
			line := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
			switch mode {
			case "short read":
				body.Reader = io.MultiReader(body.Reader, mockReadError{})
			case "close error":
				body.err = errors.New("private close error")
			case "oversized":
				body.Reader = io.MultiReader(body.Reader, strings.NewReader(strings.Repeat(" ", maxBridgeResponse+1-len(frame))))
			case "notification":
				line = `{"jsonrpc":"2.0","method":"notifications/initialized"}`
			}
			client := &http.Client{Transport: mockMCPTransport(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Body: body}, nil
			})}
			cfg, err := resolveMCPConfig(nil, testMCPEnv("https://hub.example.test"))
			if err != nil {
				t.Fatal(err)
			}
			var out, diag bytes.Buffer
			if err := runMCPBridge(cfg, strings.NewReader(line), &out, &diag, client); err != nil {
				t.Fatal(err)
			}
			if !body.closed || strings.Contains(diag.String()+out.String(), "private") {
				t.Fatal("unclosed body or diagnostic exposure")
			}
			switch mode {
			case "ok":
				if !strings.Contains(out.String(), `"ok":true`) {
					t.Fatal("missing success")
				}
			case "notification":
				if out.Len() != 0 {
					t.Fatal("notification produced output")
				}
			default:
				if !strings.Contains(out.String(), "invalid MCP response") {
					t.Fatal("expected safe error")
				}
			}
		})
	}
}
