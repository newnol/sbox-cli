package main

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
)

const maxBridgeResponse = 32 << 20

// mcpID takes an already-parsed JSON value. Keep integer IDs exact (no
// float64 rounding) and compare strings after decoding JSON escapes.
func mcpID(raw json.RawMessage, token string) (string, bool) {
	if len(raw) == 0 {
		return "", false
	}
	if raw[0] == '"' {
		var s string
		if json.Unmarshal(raw, &s) != nil || strings.Contains(s, token) {
			return "", false
		}
		return "s:" + s, true
	}
	if (raw[0] != '-' && (raw[0] < '0' || raw[0] > '9')) || bytes.ContainsAny(raw, ".eE") {
		return "", false
	}
	if string(raw) == "-0" {
		return "n:0", true
	}
	return "n:" + string(raw), true
}

// Only forward the correlated result. Never copy server diagnostics or
// arbitrary top-level fields into an agent's output.
func writeMCPResponse(out io.Writer, body, requestID json.RawMessage, wantID, token string) bool {
	var frame map[string]json.RawMessage
	var version string
	if json.Unmarshal(body, &frame) != nil || json.Unmarshal(frame["jsonrpc"], &version) != nil || version != "2.0" {
		return false
	}
	got, valid := mcpID(frame["id"], token)
	result, hasResult := frame["result"]
	failure, hasError := frame["error"]
	if !valid || got != wantID || hasResult == hasError {
		return false
	}
	if hasError {
		var rpcErr struct {
			Code    *int    `json:"code"`
			Message *string `json:"message"`
		}
		if json.Unmarshal(failure, &rpcErr) != nil || rpcErr.Code == nil || rpcErr.Message == nil {
			return false
		}
		writeBridgeError(out, requestID, *rpcErr.Code, "MCP request failed")
		return true
	}

	var tool struct {
		IsError bool `json:"isError"`
	}
	if json.Unmarshal(result, &tool) == nil && tool.IsError {
		result = json.RawMessage(`{"isError":true,"content":[{"type":"text","text":"MCP tool failed"}]}`)
	} else if hasBridgeCredential(result, token) {
		return false
	}
	_ = json.NewEncoder(out).Encode(struct {
		Version string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Result  json.RawMessage `json:"result"`
	}{"2.0", requestID, result})
	return true
}

// Reject a direct echo of this bridge's credential, including a JSON-escaped
// echo. This is not a generic secret scanner for sandbox files or tool output.
func hasBridgeCredential(result json.RawMessage, token string) bool {
	if bytes.Contains(result, []byte(token)) {
		return true
	}
	if !bytes.Contains(result, []byte(`\u`)) {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(result))
	d.UseNumber()
	for {
		item, err := d.Token()
		if err != nil {
			return err != io.EOF
		}
		if value, ok := item.(string); ok && strings.Contains(value, token) {
			return true
		}
	}
}
