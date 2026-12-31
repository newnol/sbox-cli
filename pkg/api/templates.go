package api

// Template describes a sandbox template.
type Template struct {
	ID               string   `json:"id"`
	Slug             string   `json:"slug"`
	Name             string   `json:"name"`
	Description      string   `json:"description"`
	Category         string   `json:"category"`
	SourceType       string   `json:"source_type"`
	SourceRef        string   `json:"source_ref"`
	Runtime          string   `json:"runtime"`
	DefaultShape     string   `json:"default_shape"`
	DefaultTTLSec    int      `json:"default_ttl_sec"`
	MaxTTLSec        int      `json:"max_ttl_sec"`
	IdleTimeoutSec   int      `json:"idle_timeout_sec"`
	OnTimeout        string   `json:"on_timeout"`
	NetworkMode      string   `json:"network_mode"`
	AllowedNetworks  []string `json:"allowed_networks"`
	AllowPortPublish bool     `json:"allow_port_publish"`
	StaticMCP        []string `json:"static_mcp"`
	RecordSessions   bool     `json:"record_sessions"`
	MinRole          string   `json:"min_role"`
	Enabled          bool     `json:"enabled"`
}

// TemplateResponse wraps a single Template.
type TemplateResponse struct {
	Template Template `json:"template"`
}

// CreateTemplateRequest is the payload for POST /api/v1/admin/templates.
type CreateTemplateRequest struct {
	Slug             string   `json:"slug"`
	Name             string   `json:"name"`
	Description      string   `json:"description"`
	Category         string   `json:"category"`
	SourceType       string   `json:"source_type"`
	SourceRef        string   `json:"source_ref"`
	Runtime          string   `json:"runtime,omitempty"`
	DefaultShape     string   `json:"default_shape"`
	DefaultTTLSec    int      `json:"default_ttl_sec"`
	MaxTTLSec        int      `json:"max_ttl_sec"`
	IdleTimeoutSec   *int     `json:"idle_timeout_sec,omitempty"`
	OnTimeout        string   `json:"on_timeout"`
	NetworkMode      string   `json:"network_mode"`
	AllowedNetworks  []string `json:"allowed_networks,omitempty"` // Must be empty for allow_all.
	AllowPortPublish bool     `json:"allow_port_publish"`
	StaticMCP        []string `json:"static_mcp,omitempty"`
	RecordSessions   bool     `json:"record_sessions,omitempty"`
	MinRole          string   `json:"min_role"`
	Enabled          *bool    `json:"enabled,omitempty"`
}

// UpdateTemplateRequest is the payload for PATCH /api/v1/admin/templates/{slug}.
type UpdateTemplateRequest struct {
	Name             *string   `json:"name,omitempty"`
	Description      *string   `json:"description,omitempty"`
	Category         *string   `json:"category,omitempty"`
	SourceType       *string   `json:"source_type,omitempty"`
	SourceRef        *string   `json:"source_ref,omitempty"`
	Runtime          *string   `json:"runtime,omitempty"`
	DefaultShape     *string   `json:"default_shape,omitempty"`
	DefaultTTLSec    *int      `json:"default_ttl_sec,omitempty"`
	MaxTTLSec        *int      `json:"max_ttl_sec,omitempty"`
	IdleTimeoutSec   *int      `json:"idle_timeout_sec,omitempty"`
	OnTimeout        *string   `json:"on_timeout,omitempty"`
	NetworkMode      *string   `json:"network_mode,omitempty"`
	AllowedNetworks  *[]string `json:"allowed_networks,omitempty"` // Clear when switching to allow_all.
	AllowPortPublish *bool     `json:"allow_port_publish,omitempty"`
	StaticMCP        *[]string `json:"static_mcp,omitempty"`
	RecordSessions   *bool     `json:"record_sessions,omitempty"`
	MinRole          *string   `json:"min_role,omitempty"`
	Enabled          *bool     `json:"enabled,omitempty"`
}

// TemplatesResponse is returned by GET /api/v1/templates.
type TemplatesResponse struct {
	Templates []Template `json:"templates"`
}
