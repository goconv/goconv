package v1

// HealthResponse is the liveness response body.
type HealthResponse struct {
	Status string `json:"status"`
}

// ReadyzResponse is the readiness response body.
type ReadyzResponse struct {
	Status string            `json:"status"`
	Checks map[string]string `json:"checks"`
}
