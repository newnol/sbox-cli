package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/newnol/sbox-cli/pkg/api"
)

type cliConfig struct {
	Server string `json:"server"`
	Token  string `json:"token"`
}

var apiHTTPClient = &http.Client{Timeout: 180 * time.Second}

func configPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "sbxh", "config.json"), nil
}

func saveConfig(cfg cliConfig) error {
	p, err := configPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o600)
}

func loadConfig() (cliConfig, error) {
	p, err := configPath()
	if err != nil {
		return cliConfig{}, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return cliConfig{}, fmt.Errorf("not logged in (run 'sbxh login --server <url>'): %w", err)
	}
	var cfg cliConfig
	if err := json.Unmarshal(b, &cfg); err != nil {
		return cliConfig{}, err
	}
	cfg.Server = strings.TrimRight(cfg.Server, "/")
	if cfg.Server == "" || cfg.Token == "" {
		return cliConfig{}, errors.New("incomplete sbxh config; please run 'sbxh login'")
	}
	return cfg, nil
}

func apiRequest(cfg cliConfig, method, endpoint string, body any, out any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, cfg.Server+endpoint, rdr)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cfg.Token != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.Token)
	}
	resp, err := apiHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errEnv api.ErrorResponse
		if json.Unmarshal(respBytes, &errEnv) == nil && errEnv.Error.Code != "" {
			return fmt.Errorf("%s (%d): %s", errEnv.Error.Code, resp.StatusCode, errEnv.Error.Message)
		}
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}
	if out != nil && len(respBytes) > 0 {
		return json.Unmarshal(respBytes, out)
	}
	return nil
}
