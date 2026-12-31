package api

// User represents a platform user returned by auth and admin endpoints.
type User struct {
	ID                     string `json:"id"`
	Email                  string `json:"email"`
	DisplayName            string `json:"display_name"`
	Role                   string `json:"role"`
	AuthProvider           string `json:"auth_provider"`
	MaxConcurrentSandboxes int    `json:"max_concurrent_sandboxes"`
	MaxShape               string `json:"max_shape"`
	DefaultTTLSec          int    `json:"default_ttl_sec"`
	MonthlyVCPUMinuteCap   int    `json:"monthly_vcpu_minute_cap"`
	CreditBalance          int64  `json:"credit_balance"`
	ActiveSandboxes        int    `json:"active_sandboxes"`
	VPNEnabled             bool   `json:"vpn_enabled"`
	Status                 string `json:"status"`
}

// QuotaSummary reports user and shared pool concurrency usage.
type QuotaSummary struct {
	UserActivePool    int `json:"user_active_pool"`
	UserMaxPool       int `json:"user_max_pool"`
	UserActiveBYO     int `json:"user_active_byo"`
	PoolActiveTotal   int `json:"pool_active_total"`
	PoolTotalCapacity int `json:"pool_total_capacity"`
}

// LoginRequest is the payload for POST /api/v1/auth/login.
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// LoginResponse is returned by POST /api/v1/auth/login.
type LoginResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"`
	User        User   `json:"user"`
}

// LogoutResponse is returned by POST /api/v1/auth/logout.
type LogoutResponse struct {
	OK bool `json:"ok"`
}

// MeResponse is returned by GET /api/v1/auth/me.
type MeResponse struct {
	User                      User         `json:"user"`
	Quota                     QuotaSummary `json:"quota"`
	MilliCreditsPerVCPUMinute int64        `json:"milli_credits_per_vcpu_minute"`
}
