package api

import "time"

// PublishedPort describes a published TCP port on a sandbox.
type PublishedPort struct {
	Port     int    `json:"port"`
	Protocol string `json:"protocol"`
	URL      string `json:"url"`
}

// Sandbox represents a managed cloud sandbox.
type Sandbox struct {
	ID               string          `json:"id"`
	Name             string          `json:"name"` // Hub display name, not the Docker name.
	Description      string          `json:"description"`
	ProviderID       string          `json:"provider_id"`
	TemplateSlug     string          `json:"template_slug"`
	Category         string          `json:"category"`
	Runtime          string          `json:"runtime"`
	CustomImage      string          `json:"custom_image,omitempty"`
	ImagePackages    []string        `json:"image_packages,omitempty"`
	AccountMode      string          `json:"account_mode"`
	AccountLabel     string          `json:"account_label"`
	Shape            string          `json:"shape"`
	CPUs             int             `json:"cpus"`
	MemoryMiB        int             `json:"memory_mib"`
	Status           string          `json:"status"`
	StopReason       string          `json:"stop_reason,omitempty"`
	BilledSeconds    int64           `json:"billed_seconds"`
	NetworkMode      string          `json:"network_mode"`
	AllowedNetworks  []string        `json:"allowed_networks"`
	AllowPortPublish bool            `json:"allow_port_publish"`
	PublishedPorts   []PublishedPort `json:"published_ports"`
	OnTimeout        string          `json:"on_timeout"`
	IdleTimeoutSec   int             `json:"idle_timeout_sec"`
	RecordSessions   bool            `json:"record_sessions"`
	VolumeID         *string          `json:"volume_id,omitempty"`
	VPN              *SandboxVPNState `json:"vpn,omitempty"`
	LastActivityAt   time.Time        `json:"last_activity_at"`
	ExpiresAt        time.Time       `json:"expires_at"`
	HardCeilingAt    time.Time       `json:"hard_ceiling_at"`
	CreatedAt        time.Time       `json:"created_at"`
}

// SandboxesResponse is returned by GET /api/v1/sandboxes.
type SandboxesResponse struct {
	Sandboxes []Sandbox `json:"sandboxes"`
}

// SandboxResponse wraps a single Sandbox.
type SandboxResponse struct {
	Sandbox Sandbox `json:"sandbox"`
}

// CreateSandboxRequest is the payload for POST /api/v1/sandboxes.
type CreateSandboxRequest struct {
	TemplateSlug   string   `json:"template_slug"`
	Runtime        *string  `json:"runtime,omitempty"`
	CustomImage    *string  `json:"custom_image,omitempty"`
	ImagePackages  []string `json:"image_packages,omitempty"`
	SnapshotID     *string  `json:"snapshot_id,omitempty"`
	NetworkMode    *string  `json:"network_mode,omitempty"`
	Name           *string  `json:"name,omitempty"`
	Description    *string `json:"description,omitempty"`
	Shape          *string `json:"shape,omitempty"`
	TTLSec         *int    `json:"ttl_sec,omitempty"`
	OnTimeout      *string `json:"on_timeout,omitempty"`
	AccountMode    string  `json:"account_mode"`
	BYOAccountID   *string `json:"byo_account_id,omitempty"`
	VolumeID       *string `json:"volume_id,omitempty"`
	RecordSessions *bool   `json:"record_sessions,omitempty"`
	VPNMode        *string `json:"vpn_mode,omitempty"`
	VPNProfileID   *string `json:"vpn_profile_id,omitempty"`
	VPNCountry     *string `json:"vpn_country,omitempty"`
	VPNKillSwitch  *bool   `json:"vpn_kill_switch,omitempty"`
	VPNNATPMP      *bool   `json:"vpn_nat_pmp,omitempty"`
	VPNInternalPort *int   `json:"vpn_internal_port,omitempty"`
	VPNBYOConfig   *string `json:"vpn_byo_config,omitempty"`
}

// RenameSandboxRequest is the payload for PATCH /api/v1/sandboxes/{id}.
type RenameSandboxRequest struct {
	Name string `json:"name"`
}

// DeleteSandboxResponse is returned by DELETE /api/v1/sandboxes/{id}.
type DeleteSandboxResponse struct {
	Deleted bool   `json:"deleted"`
	ID      string `json:"id"`
}

// ExtendTTLRequest is the payload for POST /api/v1/sandboxes/{id}/ttl.
type ExtendTTLRequest struct {
	ExtendSeconds int `json:"extend_seconds"`
}

// ExecRequest is the payload for POST /api/v1/sandboxes/{id}/exec.
type ExecRequest struct {
	Command    []string `json:"command"`
	Workdir    string   `json:"workdir,omitempty"`
	TimeoutSec int      `json:"timeout_sec,omitempty"`
	Background bool     `json:"background,omitempty"`
}

// ExecResponse is returned by POST /api/v1/sandboxes/{id}/exec.
type ExecResponse struct {
	ExitCode        int        `json:"exit_code"`
	Stdout          string     `json:"stdout"`
	Stderr          string     `json:"stderr"`
	StdoutTruncated bool       `json:"stdout_truncated,omitempty"`
	StderrTruncated bool       `json:"stderr_truncated,omitempty"`
	DurationMs      int64      `json:"duration_ms,omitempty"`
	ExpiresAt       *time.Time `json:"expires_at,omitempty"`
	TTLRemainingSec *int64     `json:"ttl_remaining_sec,omitempty"`
	JobID           string     `json:"job_id,omitempty"`
	SandboxID       string     `json:"sandbox_id,omitempty"`
	Status          string     `json:"status,omitempty"`
	Running         bool       `json:"running,omitempty"`
	PID             int        `json:"pid,omitempty"`
	StartedAt       *time.Time `json:"started_at,omitempty"`
}

// ExecJobOutputRequest configures polling or termination of a background exec job.
type ExecJobOutputRequest struct {
	StdoutOffset int64 `json:"stdout_offset,omitempty"`
	StderrOffset int64 `json:"stderr_offset,omitempty"`
	MaxBytes     int   `json:"max_bytes,omitempty"`
	WaitSec      int   `json:"wait_sec,omitempty"`
	Kill         bool  `json:"kill,omitempty"`
}

// ExecJobResponse describes the current state and incremental output of a background exec job.
type ExecJobResponse struct {
	JobID            string     `json:"job_id"`
	SandboxID        string     `json:"sandbox_id"`
	Status           string     `json:"status"`
	Running          bool       `json:"running"`
	PID              int        `json:"pid,omitempty"`
	ExitCode         *int       `json:"exit_code,omitempty"`
	Stdout           string     `json:"stdout"`
	Stderr           string     `json:"stderr"`
	StdoutOffset     int64      `json:"stdout_offset"`
	StdoutNextOffset int64      `json:"stdout_next_offset"`
	StdoutTotalBytes int64      `json:"stdout_total_bytes"`
	StdoutTruncated  bool       `json:"stdout_truncated,omitempty"`
	StderrOffset     int64      `json:"stderr_offset"`
	StderrNextOffset int64      `json:"stderr_next_offset"`
	StderrTotalBytes int64      `json:"stderr_total_bytes"`
	StderrTruncated  bool       `json:"stderr_truncated,omitempty"`
	StartedAt        *time.Time `json:"started_at,omitempty"`
	FinishedAt       *time.Time `json:"finished_at,omitempty"`
	DurationMs       int64      `json:"duration_ms,omitempty"`
	ExpiresAt        *time.Time `json:"expires_at,omitempty"`
	TTLRemainingSec  *int64     `json:"ttl_remaining_sec,omitempty"`
}

// WSClientFrame is a JSON WebSocket frame sent from client to server.
type WSClientFrame struct {
	Type string `json:"type"`
	Data string `json:"data,omitempty"`
	Cols uint16 `json:"cols,omitempty"`
	Rows uint16 `json:"rows,omitempty"`
}

// WSServerFrame is a JSON WebSocket frame sent from server to client.
type WSServerFrame struct {
	Type    string `json:"type"`
	State   string `json:"state,omitempty"`
	Data    string `json:"data,omitempty"`
	Code    *int   `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
	Count   int    `json:"count,omitempty"`
}

// WorkspaceEntry describes an item inside a sandbox workspace directory.
type WorkspaceEntry struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// WorkspaceListing is returned by GET /api/v1/sandboxes/{id}/files.
type WorkspaceListing struct {
	Root      string           `json:"root,omitempty"`
	Entries   []WorkspaceEntry `json:"entries"`
	Truncated bool             `json:"truncated"`
}

// FileUploadResponse is returned by POST /api/v1/sandboxes/{id}/files/upload.
type FileUploadResponse struct {
	Uploaded bool   `json:"uploaded"`
	Path     string `json:"path"`
	Bytes    int64  `json:"bytes"`
}

// PublishPortRequest is the payload for POST /api/v1/sandboxes/{id}/ports.
type PublishPortRequest struct {
	Port int `json:"port"`
}

// MigrateSandboxRequest is the payload for POST /api/v1/sandboxes/{id}/migrate.
type MigrateSandboxRequest struct {
	TargetRuntime    string `json:"target_runtime"`
	IncludeWorkspace *bool  `json:"include_workspace,omitempty"`
}

// MigrateSandboxResponse is returned by POST /api/v1/sandboxes/{id}/migrate.
type MigrateSandboxResponse struct {
	Sandbox         Sandbox `json:"sandbox"`
	PreviousRuntime string  `json:"previous_runtime"`
	TargetRuntime   string  `json:"target_runtime"`
	PreviousAccount string  `json:"previous_account"`
	TargetAccount   string  `json:"target_account"`
	WorkspaceCopied bool    `json:"workspace_copied"`
	MigratedFiles   int     `json:"migrated_files"`
	MigratedBytes   int64   `json:"migrated_bytes"`
	DurationMs      int64   `json:"duration_ms"`
}
