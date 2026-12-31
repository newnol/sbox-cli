package api

import "time"

// Volume represents a persistent user volume / Active Data Vault mountable to workspaces and streamable directly.
type Volume struct {
	ID                string     `json:"id"`
	UserID            string     `json:"user_id"`
	AccountID         string     `json:"account_id"`
	AccountMode       string     `json:"account_mode"`
	ProviderType      string     `json:"provider_type,omitempty"`
	StorageBackend    string     `json:"storage_backend,omitempty"`
	Portable          bool       `json:"portable,omitempty"`
	SizeLimitGB       int        `json:"size_limit_gb,omitempty"`
	Name              string     `json:"name"`
	DisplayName       string     `json:"display_name,omitempty"`
	ProviderName      string     `json:"provider_name"`
	MountPath         string     `json:"mount_path"`
	UsedBytes         int64      `json:"used_bytes"`
	FileCount         int64      `json:"file_count"`
	EncryptionMode    string     `json:"encryption_mode,omitempty"`
	LastIndexedAt     *time.Time `json:"last_indexed_at,omitempty"`
	StreamerActive    bool       `json:"streamer_active,omitempty"`
	AttachedSandboxID *string    `json:"attached_sandbox_id"`
	Status            string     `json:"status"`
	CreatedAt         time.Time  `json:"created_at"`
}

// VolumesResponse is returned by GET /api/v1/volumes.
type VolumesResponse struct {
	Volumes []Volume `json:"volumes"`
}

// VolumeResponse wraps a single Volume.
type VolumeResponse struct {
	Volume Volume `json:"volume"`
}

// CreateVolumeRequest is the payload for POST /api/v1/volumes.
type CreateVolumeRequest struct {
	AccountMode      string  `json:"account_mode"`
	BYOAccountID     *string `json:"byo_account_id,omitempty"`
	DisplayName      string  `json:"display_name,omitempty"`
	MountPath        string  `json:"mount_path,omitempty"`
	PreferredRuntime string  `json:"preferred_runtime,omitempty"`
	SizeLimitGB      int     `json:"size_limit_gb,omitempty"`
	EncryptionMode   string  `json:"encryption_mode,omitempty"`
}
