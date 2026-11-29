package response

import "time"

// KosyncSetupResponse is the browser-facing setup card payload returned inside CommonResponse.
type KosyncSetupResponse struct {
	ServerURL      string     `json:"server_url"`
	Username       string     `json:"username"`
	SyncKey        string     `json:"sync_key"`
	IsLocalAddress bool       `json:"is_local_address"`
	Configured     bool       `json:"configured"`
	CreatedAt      *time.Time `json:"created_at,omitempty"`
	LastUsedAt     *time.Time `json:"last_used_at,omitempty"`
}

// KosyncAuthResponse is returned by GET /users/auth per KOReader sync spec.
type KosyncAuthResponse struct {
	Authorized string `json:"authorized"`
}

// KosyncHealthResponse is returned by GET /healthcheck per KOReader sync spec.
type KosyncHealthResponse struct {
	State string `json:"state"`
}

// KosyncPushResponse is returned by PUT /syncs/progress per KOReader sync spec.
type KosyncPushResponse struct {
	Document  string `json:"document"`
	Timestamp int64  `json:"timestamp"`
}
