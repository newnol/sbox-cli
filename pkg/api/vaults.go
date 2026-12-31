package api

import "time"

// VaultEntry describes a single file or directory indexed inside a persistent Vault.
type VaultEntry struct {
	ID              string    `json:"id"`
	VolumeID        string    `json:"volume_id"`
	Path            string    `json:"path"`
	ParentPath      string    `json:"parent_path"`
	Name            string    `json:"name"`
	IsDir           bool      `json:"is_dir"`
	SizeBytes       int64     `json:"size_bytes"`
	CompressedBytes int64     `json:"compressed_bytes,omitempty"`
	Compression     string    `json:"compression,omitempty"`
	SHA256          string    `json:"sha256,omitempty"`
	MimeType        string    `json:"mime_type,omitempty"`
	Encrypted       bool      `json:"encrypted"`
	HasInlineBlob   bool      `json:"has_inline_blob,omitempty"`
	ModTime         time.Time `json:"mod_time"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// VaultEntriesResponse is returned by GET /api/v1/vaults/{id}/entries.
type VaultEntriesResponse struct {
	Vault      Volume       `json:"vault"`
	ParentPath string       `json:"parent_path"`
	Query      string       `json:"query,omitempty"`
	Entries    []VaultEntry `json:"entries"`
	TotalBytes int64        `json:"total_bytes"`
	TotalFiles int64        `json:"total_files"`
}

// VaultCreateDirRequest is the payload for POST /api/v1/vaults/{id}/mkdir.
type VaultCreateDirRequest struct {
	Path string `json:"path"`
}

// VaultStreamTicketRequest requests an authenticated Direct-Stream session for a Vault.
type VaultStreamTicketRequest struct {
	Mode       string `json:"mode"`                  // "read" | "write" | "sync"
	PathPrefix string `json:"path_prefix,omitempty"` // default "/"
}

// VaultStreamTicketResponse returns the direct HTTPS streaming endpoint (Modal tunnel or Hub fallback)
// plus a short-lived HMAC-SHA256 signed ticket so large multi-GB transfers bypass Cloudflare's 100 MB cap.
type VaultStreamTicketResponse struct {
	VaultID          string    `json:"vault_id"`
	StreamBaseURL    string    `json:"stream_base_url"`
	Ticket           string    `json:"ticket"`
	Transport        string    `json:"transport"` // "modal_direct_https" | "hub_direct_https"
	ChunkSizeBytes   int64     `json:"chunk_size_bytes"`
	IdleSleepSeconds int       `json:"idle_sleep_seconds"`
	ExpiresAt        time.Time `json:"expires_at"`
}

// VaultSyncManifestItem represents a local file examined by `sbxh vault sync`.
type VaultSyncManifestItem struct {
	Path      string    `json:"path"`
	IsDir     bool      `json:"is_dir"`
	SizeBytes int64     `json:"size_bytes"`
	SHA256    string    `json:"sha256,omitempty"`
	Encrypted bool      `json:"encrypted,omitempty"`
	ModTime   time.Time `json:"mod_time"`
}

// VaultSyncPlanRequest compares a Homelab folder manifest against the PostgreSQL Vault catalog.
type VaultSyncPlanRequest struct {
	TargetPrefix  string                  `json:"target_prefix,omitempty"`
	Items         []VaultSyncManifestItem `json:"items"`
	DeleteMissing bool                    `json:"delete_missing,omitempty"`
}

// VaultSyncPlanResponse returns only the delta paths that need uploading (plus a ready Direct-Stream ticket).
type VaultSyncPlanResponse struct {
	VaultID       string                     `json:"vault_id"`
	UploadPaths   []string                   `json:"upload_paths"`
	SkipCount     int                        `json:"skip_count"`
	DeletePaths   []string                   `json:"delete_paths,omitempty"`
	TransferBytes int64                      `json:"transfer_bytes"`
	Stream        *VaultStreamTicketResponse `json:"stream,omitempty"`
}

// VaultSyncCompleteItem records a completed transfer item into the PostgreSQL Vault catalog.
type VaultSyncCompleteItem struct {
	Path            string    `json:"path"`
	IsDir           bool      `json:"is_dir"`
	SizeBytes       int64     `json:"size_bytes"`
	CompressedBytes int64     `json:"compressed_bytes,omitempty"`
	Compression     string    `json:"compression,omitempty"`
	SHA256          string    `json:"sha256,omitempty"`
	MimeType        string    `json:"mime_type,omitempty"`
	Encrypted       bool      `json:"encrypted,omitempty"`
	ModTime         time.Time `json:"mod_time"`
}

// VaultSyncCompleteRequest commits uploaded/deleted entries to the Vault catalog.
type VaultSyncCompleteRequest struct {
	Upserts []VaultSyncCompleteItem `json:"upserts"`
	Deletes []string                `json:"deletes,omitempty"`
}

// VaultPreviewResponse returns inline UTF-8 or base64 preview content for a file inside a Vault.
type VaultPreviewResponse struct {
	Entry     VaultEntry `json:"entry"`
	Encoding  string     `json:"encoding"` // "utf8" | "base64" | "encrypted"
	Content   string     `json:"content"`
	Truncated bool       `json:"truncated"`
}
