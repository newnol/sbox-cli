package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

var testPAT = "sbxh_" + base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))

func testMCPEnv(origin string) func(string) string {
	return func(key string) string {
		return map[string]string{"SBX_HUB_URL": origin, "SBX_HUB_TOKEN": testPAT}[key]
	}
}

func TestMCPStdioBridge(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/mcp" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer "+testPAT {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		if req["method"] == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"ok":true}}`))
	}))
	defer srv.Close()

	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"ping"}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		``,
	}, "\n")

	var stdout, stderr bytes.Buffer
	cfg, err := resolveMCPConfig(nil, testMCPEnv(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	err = runMCPBridge(cfg, strings.NewReader(input), &stdout, &stderr, srv.Client())
	if err != nil {
		t.Fatalf("runMCPBridge: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected exactly 1 stdout response line (notification silent), got %d: %q", len(lines), stdout.String())
	}
	if !strings.Contains(lines[0], `"ok":true`) {
		t.Fatalf("unexpected stdout line: %q", lines[0])
	}
}

func TestMCPProfileCredentialSources(t *testing.T) {
	const origin = "https://hub.example.test:8443"
	for _, tc := range []struct {
		name string
		args []string
		env  map[string]string
		want string
	}{
		{"environment", nil, map[string]string{"SBX_HUB_URL": origin + "/", "SBX_HUB_TOKEN": testPAT}, origin},
		{"legacy", nil, map[string]string{"SBX_HUB_SERVER": origin, "SBX_HUB_TOKEN": testPAT}, origin},
		{"paired flags", []string{"--server", origin, "--token", testPAT}, map[string]string{"SBX_HUB_URL": "https://other.example.test", "SBX_HUB_TOKEN": "not-a-pat"}, origin},
		{"no automatic login", nil, nil, ""},
		{"no implicit origin", nil, map[string]string{"SBX_HUB_TOKEN": testPAT}, ""},
		{"no implicit token", nil, map[string]string{"SBX_HUB_URL": origin}, ""},
		{"ambiguous origins", nil, map[string]string{"SBX_HUB_SERVER": origin, "SBX_HUB_URL": "https://other.example.test", "SBX_HUB_TOKEN": testPAT}, ""},
		{"partial flag origin", []string{"--server", "https://other.example.test"}, map[string]string{"SBX_HUB_URL": origin, "SBX_HUB_TOKEN": testPAT}, ""},
		{"partial flag token", []string{"--token", testPAT}, map[string]string{"SBX_HUB_URL": origin}, ""},
		{"blank flag", []string{"--token="}, map[string]string{"SBX_HUB_URL": origin, "SBX_HUB_TOKEN": testPAT}, ""},
		{"session not API token", nil, map[string]string{"SBX_HUB_URL": origin, "SBX_HUB_TOKEN": "invalid.jwt.value"}, ""},
		{"malformed token", nil, map[string]string{"SBX_HUB_URL": origin, "SBX_HUB_TOKEN": "sbxh_"}, ""},
		{"positional arguments", []string{testPAT}, nil, ""},
		{"private flag error", []string{"--" + testPAT}, nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			profile, err := resolveMCPConfig(tc.args, func(k string) string { return tc.env[k] })
			if tc.want == "" {
				if err == nil || strings.Contains(err.Error(), testPAT) || profile != (mcpProfile{}) {
					t.Fatal("expected safe configuration rejection")
				}
				return
			}
			if err != nil || profile.endpoint != tc.want+"/mcp" || profile.token != testPAT {
				t.Fatal("expected complete credential pair")
			}
		})
	}
}

func TestMCPOriginPolicy(t *testing.T) {
	for _, tc := range []struct {
		raw     string
		dev, ok bool
	}{
		{"https://hub.example.test", false, true},
		{"https://hub.example.test/prefix", false, false},
		{"https://hub.example.test:65536", false, false},
		{"https://hub.example.test:0", false, false},
		{"https://hub.example.test:", false, false},
		{"https://user@hub.example.test", false, false},
		{"https://hub.example.test?query", false, false},
		{"https://hub.example.test/#", false, false},
		{"http://hub.example.test", true, false},
		{"http://localhost:8080", true, false},
		{"http://127.0.0.1:8080", false, false},
		{"http://127.0.0.1:8080", true, true},
		{"http://[::1]:8080", true, true},
		{"ftp://127.0.0.1", true, false},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			var args []string
			if tc.dev {
				args = []string{"--allow-loopback-http"}
			}
			if _, err := resolveMCPConfig(args, testMCPEnv(tc.raw)); (err == nil) != tc.ok {
				t.Fatal("wrong scheme/origin policy")
			}
		})
	}
}

func TestMCPRejectRedirectAndPrivateDiagnostics(t *testing.T) {
	var reached atomic.Int32
	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached.Add(1) }))
	defer other.Close()
	for _, mode := range []string{"redirect", "gateway", "non-json", "echo", "empty", "wrong-id", "non-RPC"} {
		t.Run(mode, func(t *testing.T) {
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch mode {
				case "redirect":
					w.Header().Set("Location", other.URL)
					w.WriteHeader(http.StatusTemporaryRedirect)
				case "gateway":
					http.Error(w, "private details "+testPAT, http.StatusBadGateway)
				case "non-json":
					_, _ = io.WriteString(w, "private details "+testPAT)
				case "echo":
					_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": 7, "result": testPAT})
				case "wrong-id":
					_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":12,"result":"private details"}`)
				case "non-RPC":
					_, _ = io.WriteString(w, `{"id":7,"data":"private details"}`)
				case "empty":
					w.WriteHeader(http.StatusNoContent)
				}
			}))
			defer srv.Close()
			cfg, err := resolveMCPConfig(nil, testMCPEnv(srv.URL))
			if err != nil {
				t.Fatal(err)
			}
			var out, diag bytes.Buffer
			if err := runMCPBridge(cfg, strings.NewReader(`{"jsonrpc":"2.0","id":7,"method":"ping"}`), &out, &diag, srv.Client()); err != nil {
				t.Fatal(err)
			}
			combined := out.String() + diag.String()
			if reached.Load() != 0 || strings.Contains(combined, testPAT) || strings.Contains(combined, "private details") {
				t.Fatal("bridge forwarded or echoed credentials")
			}
			var response struct {
				ID    int
				Error *struct{ Code int }
			}
			if json.Unmarshal(out.Bytes(), &response) != nil || response.ID != 7 || response.Error == nil {
				t.Fatal("expected local JSON-RPC error with matching ID")
			}
		})
	}
}

func TestMetadataPATBridgeProfile(t *testing.T) {
	payload := strings.TrimPrefix(testPAT, "sbxh_")
	for _, tc := range []struct {
		value  string
		accept bool
	}{
		{"sbxh_m1." + payload, true},
		{"sbxh_m1.", false},
		{"sbxh_m1." + payload + "=", false},
		{"sbxh_m2." + payload, false},
		{"sbxh_m1." + payload[:42], false},
		{"sbxh_m1." + payload + ".", false},
	} {
		cfg, err := resolveMCPConfig([]string{"--server", "https://hub.example.test", "--token", tc.value}, nil)
		if (err == nil) != tc.accept || (tc.accept && cfg.token != tc.value) {
			t.Fatal("incorrect inventory credential handling")
		}
	}
}
