package api

import "time"

// SandboxVPNState describes the VPN state returned with a sandbox.
type SandboxVPNState struct {
	Mode                  string     `json:"mode"` // "relay" | "direct" | "byo" | "off"
	ProfileID             *string    `json:"profile_id,omitempty"`
	Label                 string     `json:"label,omitempty"`
	CountryCode           string     `json:"country_code,omitempty"`
	EndpointIP            string     `json:"endpoint_ip,omitempty"`
	EndpointPort          int        `json:"endpoint_port,omitempty"`
	KillSwitch            bool       `json:"kill_switch"`
	NATPMPEnabled         bool       `json:"nat_pmp_enabled"`
	ForwardedPublicPort   int        `json:"forwarded_public_port,omitempty"`
	ForwardedInternalPort int        `json:"forwarded_internal_port,omitempty"`
	ExitIP                string     `json:"exit_ip,omitempty"`
	ExitCountry           string     `json:"exit_country,omitempty"`
	ExitISP               string     `json:"exit_isp,omitempty"`
	LatencyMs             int        `json:"latency_ms,omitempty"`
	SocksProxy            string     `json:"socks_proxy,omitempty"`
	HTTPProxy             string     `json:"http_proxy,omitempty"`
	Status                string     `json:"status"` // "connected" | "connecting" | "error" | "off"
	LastVerifiedAt        *time.Time `json:"last_verified_at,omitempty"`
	UpdatedAt             time.Time  `json:"updated_at"`
}

