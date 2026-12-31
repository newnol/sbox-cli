package api

// ErrorResponse is the standard JSON error envelope for all non-2xx responses.
type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}

// ErrorDetail carries a machine-readable snake_case code and human message.
type ErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// HealthResponse is returned by GET /healthz and GET /readyz.
type HealthResponse struct {
	Status string `json:"status"`
}

// DeletedResponse is returned by generic DELETE endpoints.
type DeletedResponse struct {
	Deleted bool `json:"deleted"`
}

// RevokedResponse is returned by DELETE /api/v1/tokens/{id}.
type RevokedResponse struct {
	Revoked bool `json:"revoked"`
}
