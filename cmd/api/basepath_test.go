package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"novelhub/pkg/cache"
	"novelhub/pkg/database"
	"novelhub/pkg/jsonx"
)

func TestBasePath_HTMLRewriteAndRuntimeScript(t *testing.T) {
	raw := `<html><head><link rel="manifest" href="/manifest.webmanifest"><link rel="icon" href="/favicon.ico"></head><body><script type="module" src="/assets/index.js"></script><script src="https://cdn.example.com/x.js"></script></body></html>`
	rewritten := applyRuntimeBasePathToHTML(raw, "/novelhub")
	require.Contains(t, rewritten, `window.__NOVELHUB_BASE_PATH__="/novelhub";`)
	require.Contains(t, rewritten, `href="/novelhub/manifest.webmanifest"`)
	require.Contains(t, rewritten, `href="/novelhub/favicon.ico"`)
	require.Contains(t, rewritten, `src="/novelhub/assets/index.js"`)
	require.Contains(t, rewritten, `src="https://cdn.example.com/x.js"`)
}

func TestBasePath_SubpathServerRoutingAndManifest(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("SQLITE_DB_PATH", filepath.Join(tmpDir, "basepath.db"))
	t.Setenv("DATA_DIR", tmpDir)
	t.Setenv("BASE_PATH", "/novelhub")

	db, err := database.NewSQLiteDB()
	require.NoError(t, err)
	require.NoError(t, database.ApplySchema(db))

	ramCache := cache.NewRamCache()
	srv := NewHTTPServer()
	srv.SetupServer(db, ramCache)

	t.Cleanup(func() {
		if srv.InboxWatcher != nil {
			srv.InboxWatcher.Stop()
		}
		if srv.Scheduler != nil {
			srv.Scheduler.Stop()
		}
		if srv.JobQueue != nil {
			srv.JobQueue.Stop()
		}
		_ = db.Close()
	})

	// 1. Health endpoint under /novelhub/api/v1/health
	resp, err := srv.App.Test(httptest.NewRequest(http.MethodGet, "/novelhub/api/v1/health", nil))
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	_ = resp.Body.Close()

	// 2. Old unprefixed health endpoint returns 404 when BASE_PATH=/novelhub
	rootResp, err := srv.App.Test(httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))
	require.NoError(t, err)
	require.Equal(t, http.StatusNotFound, rootResp.StatusCode)
	_ = rootResp.Body.Close()

	// 3. Frontend index served at /novelhub/ with runtime __NOVELHUB_BASE_PATH__
	idxResp, err := srv.App.Test(httptest.NewRequest(http.MethodGet, "/novelhub/", nil))
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, idxResp.StatusCode)
	bodyBytes, err := io.ReadAll(idxResp.Body)
	require.NoError(t, err)
	_ = idxResp.Body.Close()
	require.Contains(t, string(bodyBytes), `window.__NOVELHUB_BASE_PATH__="/novelhub";`)

	// 4. SPA deep route under /novelhub/books/missing serves index.html cleanly
	spaResp, err := srv.App.Test(httptest.NewRequest(http.MethodGet, "/novelhub/books/nonexistent", nil))
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, spaResp.StatusCode)
	spaBytes, err := io.ReadAll(spaResp.Body)
	require.NoError(t, err)
	_ = spaResp.Body.Close()
	require.Contains(t, string(spaBytes), `window.__NOVELHUB_BASE_PATH__="/novelhub";`)

	// 5. Web manifest rewrites start_url & scope when served under BASE_PATH
	mResp, err := srv.App.Test(httptest.NewRequest(http.MethodGet, "/novelhub/manifest.webmanifest", nil))
	require.NoError(t, err)
	if mResp.StatusCode == http.StatusOK {
		mBytes, readErr := io.ReadAll(mResp.Body)
		require.NoError(t, readErr)
		var doc map[string]any
		require.NoError(t, jsonx.Unmarshal(mBytes, &doc))
		require.Equal(t, "/novelhub/", doc["start_url"])
		require.Equal(t, "/novelhub/", doc["scope"])
		if rawIcons, ok := doc["icons"].([]any); ok && len(rawIcons) > 0 {
			if first, ok := rawIcons[0].(map[string]any); ok {
				if src, ok := first["src"].(string); ok {
					require.True(t, strings.HasPrefix(src, "/novelhub/"))
				}
			}
		}
	}
	_ = mResp.Body.Close()
}
