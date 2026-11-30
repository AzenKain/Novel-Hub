package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestStorageAndPublicImageServing(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("DATA_DIR", dataDir)
	t.Setenv("JWT_SECRET", "test-access-secret")
	t.Setenv("JWT_REFRESH_SECRET", "test-refresh-secret")

	app, db, err := setupTestAppWithDB(t)
	if err != nil {
		t.Fatalf("failed to setup app: %v", err)
	}

	libID := "lib-storage-1"
	bookID := "01a03236-5448-7a34-9c97-ecff99ac1eb4"
	coverName := bookID + ".jpg"
	coverBytes := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10}

	if _, err := db.Exec(`INSERT INTO libraries (id, name) VALUES (?, 'Storage Test')`, libID); err != nil {
		t.Fatalf("seed library: %v", err)
	}
	coverURL := "/storage/books/" + bookID + "/" + coverName
	if _, err := db.Exec(`INSERT INTO books (id, library_id, title, cover_url, status) VALUES (?, ?, 'Cover Test', ?, 'ready')`,
		bookID, libID, coverURL); err != nil {
		t.Fatalf("seed book: %v", err)
	}

	bookCoverDir := filepath.Join(dataDir, "books", bookID)
	if err := os.MkdirAll(bookCoverDir, 0755); err != nil {
		t.Fatalf("mkdir cover dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bookCoverDir, coverName), coverBytes, 0644); err != nil {
		t.Fatalf("write cover file: %v", err)
	}
	// Also write a mismatched filename on disk to confirm only the book's CoverURL file is served.
	if err := os.WriteFile(filepath.Join(bookCoverDir, "other.jpg"), coverBytes, 0644); err != nil {
		t.Fatalf("write extra file: %v", err)
	}

	publicFileBytes := []byte{0x89, 0x50, 0x4E, 0x47}
	publicDir := filepath.Join(dataDir, "public")
	if err := os.MkdirAll(publicDir, 0755); err != nil {
		t.Fatalf("mkdir public dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(publicDir, "avatar_test.png"), publicFileBytes, 0644); err != nil {
		t.Fatalf("write public avatar: %v", err)
	}

	t.Run("serves book cover with query string on Windows absolute DATA_DIR", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, coverURL+"?t=1788107662000", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("cover request failed: %v", err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("cover status = %d, want 200", resp.StatusCode)
		}
		if got := resp.Header.Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
		}
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(resp.Body)
		if !bytes.Equal(buf.Bytes(), coverBytes) {
			t.Fatalf("cover body mismatch: got %x, want %x", buf.Bytes(), coverBytes)
		}
	})

	t.Run("returns 404 when filename does not match CoverURL", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/storage/books/"+bookID+"/other.jpg", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("mismatched cover request failed: %v", err)
		}
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("mismatched filename status = %d, want 404", resp.StatusCode)
		}
	})

	t.Run("returns 403 for unknown book", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/storage/books/nonexistent/cover.jpg", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("unknown book cover request failed: %v", err)
		}
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("unknown book status = %d, want 403", resp.StatusCode)
		}
	})

	t.Run("serves /public static asset on Windows absolute DATA_DIR", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/public/avatar_test.png", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("public asset request failed: %v", err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("public asset status = %d, want 200", resp.StatusCode)
		}
	})
}
