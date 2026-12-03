package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBasePathHelpers(t *testing.T) {
	require.Equal(t, "", NormalizeBasePath(""))
	require.Equal(t, "", NormalizeBasePath("/"))
	require.Equal(t, "", NormalizeBasePath("///"))
	require.Equal(t, "/novelhub", NormalizeBasePath("novelhub"))
	require.Equal(t, "/novelhub", NormalizeBasePath("/novelhub/"))
	require.Equal(t, "/apps/novelhub", NormalizeBasePath("/apps/novelhub/"))

	t.Setenv("BASE_PATH", "/novelhub/")
	require.Equal(t, "/novelhub", GetBasePath())
	require.Equal(t, "/novelhub/", CookiePath())
	require.Equal(t, "/novelhub/api/v1/books", WithBasePath("/api/v1/books"))
	require.Equal(t, "/novelhub/api/v1/books", WithBasePath("/novelhub/api/v1/books"))
	require.Equal(t, "/api/v1/books", StripBasePath("/novelhub/api/v1/books"))
	require.Equal(t, "/", StripBasePath("/novelhub"))

	t.Setenv("BASE_PATH", "")
	require.Equal(t, "", GetBasePath())
	require.Equal(t, "/", CookiePath())
	require.Equal(t, "/api/v1/books", WithBasePath("/api/v1/books"))
	require.Equal(t, "/api/v1/books", StripBasePath("/api/v1/books"))
}
