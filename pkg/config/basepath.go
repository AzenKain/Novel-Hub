package config

import (
	"os"
	"strings"
)

// NormalizeBasePath sanitizes a subpath prefix into "" (root) or "/prefix" without a trailing slash.
func NormalizeBasePath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "/" {
		return ""
	}
	trimmed = "/" + strings.Trim(trimmed, "/")
	if trimmed == "/" {
		return ""
	}
	return trimmed
}

// GetBasePath returns the configured URL subpath prefix (e.g. "/novelhub"), or "" for root.
func GetBasePath() string {
	return NormalizeBasePath(os.Getenv("BASE_PATH"))
}

// CookiePath returns the cookie Path attribute matching BASE_PATH (e.g. "/novelhub/" or "/").
func CookiePath() string {
	bp := GetBasePath()
	if bp == "" {
		return "/"
	}
	return bp + "/"
}

// WithBasePath prepends GetBasePath() to an internal route path when BASE_PATH is configured.
func WithBasePath(p string) string {
	bp := GetBasePath()
	if p == "" {
		if bp == "" {
			return "/"
		}
		return bp
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	if bp == "" {
		return p
	}
	if p == bp || strings.HasPrefix(p, bp+"/") {
		return p
	}
	return bp + p
}

// StripBasePath strips the configured BASE_PATH prefix from an incoming request path.
func StripBasePath(p string) string {
	bp := GetBasePath()
	if bp == "" {
		return p
	}
	if p == bp {
		return "/"
	}
	if strings.HasPrefix(p, bp+"/") {
		return strings.TrimPrefix(p, bp)
	}
	return p
}
