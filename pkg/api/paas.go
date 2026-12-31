package api

import "time"

// PaaSApp represents a long-lived Scale-to-Zero Web Application served at https://app-<slug>.shell2.tech.
type PaaSApp struct {
	ID              string     `json:"id"`
	UserID          string     `json:"user_id"`
	Slug            string     `json:"slug"`
	Name            string     `json:"name"`
	Description     string     `json:"description,omitempty"`
	PublicURL       string     `json:"public_url"`
	TemplateSlug    string     `json:"template_slug"`
	SnapshotID      *string    `json:"snapshot_id,omitempty"`
	CustomImage     string     `json:"custom_image,omitempty"`
	VolumeID        *string    `json:"volume_id,omitempty"`
	StartCommand    string     `json:"start_command"`
	InternalPort    int        `json:"internal_port"`
	Shape           string     `json:"shape"`
	IdleTimeoutSec  int        `json:"idle_timeout_sec"`
	Status          string     `json:"status"` // "sleeping" | "waking" | "running" | "error" | "disabled"
	ActiveSandboxID string     `json:"active_sandbox_id,omitempty"`
	UpstreamURL     string     `json:"upstream_url,omitempty"`
	LastRequestAt   *time.Time `json:"last_request_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// PaaSAppsResponse wraps a list of Scale-to-Zero apps.
type PaaSAppsResponse struct {
	Apps []PaaSApp `json:"apps"`
}

// PaaSAppResponse wraps a single Scale-to-Zero app.
type PaaSAppResponse struct {
	App PaaSApp `json:"app"`
}

// CreatePaaSAppRequest is the payload for POST /api/v1/apps.
type CreatePaaSAppRequest struct {
	Name           string  `json:"name"`
	Slug           string  `json:"slug"`
	Description    string  `json:"description,omitempty"`
	TemplateSlug   string  `json:"template_slug,omitempty"`
	SnapshotID     *string `json:"snapshot_id,omitempty"`
	CustomImage    string  `json:"custom_image,omitempty"`
	VolumeID       *string `json:"volume_id,omitempty"`
	StartCommand   string  `json:"start_command"`
	InternalPort   int     `json:"internal_port"`
	Shape          string  `json:"shape,omitempty"`
	IdleTimeoutSec int     `json:"idle_timeout_sec,omitempty"`
	WakeNow        bool    `json:"wake_now,omitempty"`
}

// VaultJob represents a reusable or scheduled batch ETL / processing job attached to a Cloud Vault.
type VaultJob struct {
	ID            string     `json:"id"`
	UserID        string     `json:"user_id"`
	VolumeID      string     `json:"volume_id"`
	Name          string     `json:"name"`
	Description   string     `json:"description,omitempty"`
	TemplateSlug  string     `json:"template_slug"`
	CustomImage   string     `json:"custom_image,omitempty"`
	SnapshotID    *string    `json:"snapshot_id,omitempty"`
	CommandScript string     `json:"command_script"`
	Shape         string     `json:"shape"`
	CronExpr      string     `json:"cron_expr,omitempty"`
	Enabled       bool       `json:"enabled"`
	LastRunAt     *time.Time `json:"last_run_at,omitempty"`
	LastStatus    string     `json:"last_status"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// VaultJobRun records a single ephemeral execution of a VaultJob.
type VaultJobRun struct {
	ID         string     `json:"id"`
	JobID      string     `json:"job_id"`
	UserID     string     `json:"user_id"`
	SandboxID  string     `json:"sandbox_id,omitempty"`
	Status     string     `json:"status"` // "running" | "succeeded" | "failed"
	ExitCode   int        `json:"exit_code"`
	DurationMs int64      `json:"duration_ms"`
	OutputTail string     `json:"output_tail"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

// VaultJobsResponse wraps jobs and recent runs for the caller.
type VaultJobsResponse struct {
	Jobs       []VaultJob    `json:"jobs"`
	RecentRuns []VaultJobRun `json:"recent_runs"`
}

// CreateVaultJobRequest is the payload for POST /api/v1/jobs.
type CreateVaultJobRequest struct {
	VolumeID      string  `json:"volume_id"`
	Name          string  `json:"name"`
	Description   string  `json:"description,omitempty"`
	TemplateSlug  string  `json:"template_slug,omitempty"`
	CustomImage   string  `json:"custom_image,omitempty"`
	SnapshotID    *string `json:"snapshot_id,omitempty"`
	CommandScript string  `json:"command_script"`
	Shape         string  `json:"shape,omitempty"`
	CronExpr      string  `json:"cron_expr,omitempty"`
	RunNow        bool    `json:"run_now,omitempty"`
}

// TriggerVaultJobResponse wraps a job and its newly completed/started run.
type TriggerVaultJobResponse struct {
	Job VaultJob    `json:"job"`
	Run VaultJobRun `json:"run"`
}

// UpdateVaultJobRequest is the payload for PATCH /api/v1/jobs/{id}.
// All fields are optional; only non-nil fields are applied.
type UpdateVaultJobRequest struct {
	Name          *string `json:"name,omitempty"`
	Description   *string `json:"description,omitempty"`
	CommandScript *string `json:"command_script,omitempty"`
	Shape         *string `json:"shape,omitempty"`
	CronExpr      *string `json:"cron_expr,omitempty"`
	Enabled       *bool   `json:"enabled,omitempty"`
}
