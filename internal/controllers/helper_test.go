package controllers

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
)

func TestSendLocalFileReleasesHandleImmediately(t *testing.T) {
	baseDir := t.TempDir()
	svgPayload := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 600 900">` +
		strings.Repeat(`<rect x="0" y="0" width="10" height="10" fill="#123456"/>`, 300) +
		`</svg>`)

	app := fiber.New()
	t.Cleanup(func() {
		_ = app.Shutdown()
	})

	app.Get("/books/:id/cover", func(c fiber.Ctx) error {
		return SendLocalFile(c, filepath.Join(baseDir, c.Params("id"), "cover.svg"))
	})
	app.Get("/books/:id/download", func(c fiber.Ctx) error {
		return downloadLocalFile(c, filepath.Join(baseDir, c.Params("id"), "book.svg"), "My Cover.svg")
	})

	for _, tc := range []struct {
		name     string
		bookID   string
		method   string
		path     string
		filename string
		wantCD   string
	}{
		{
			name:     "inline cover GET",
			bookID:   "01a23235-2faf-73fb-a0fd-aa59c809d4ae",
			method:   http.MethodGet,
			path:     "/books/01a23235-2faf-73fb-a0fd-aa59c809d4ae/cover",
			filename: "cover.svg",
		},
		{
			name:     "inline cover HEAD",
			bookID:   "01a23235-2faf-73fb-a0fd-aa59c809d4af",
			method:   http.MethodHead,
			path:     "/books/01a23235-2faf-73fb-a0fd-aa59c809d4af/cover",
			filename: "cover.svg",
		},
		{
			name:     "download book GET",
			bookID:   "01a23235-2faf-73fb-a0fd-aa59c809d4b0",
			method:   http.MethodGet,
			path:     "/books/01a23235-2faf-73fb-a0fd-aa59c809d4b0/download",
			filename: "book.svg",
			wantCD:   `attachment; filename="My Cover.svg"`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bookDir := filepath.Join(baseDir, tc.bookID)
			if err := os.MkdirAll(bookDir, 0750); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(bookDir, tc.filename)
			if err := os.WriteFile(target, svgPayload, 0600); err != nil {
				t.Fatal(err)
			}

			resp, err := app.Test(httptest.NewRequest(tc.method, tc.path, nil))
			if err != nil {
				t.Fatalf("request failed: %v", err)
			}
			body, readErr := io.ReadAll(resp.Body)
			closeErr := resp.Body.Close()
			if readErr != nil {
				t.Fatalf("read body: %v", readErr)
			}
			if closeErr != nil {
				t.Fatalf("close body: %v", closeErr)
			}
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want 200", resp.StatusCode)
			}
			if tc.method == http.MethodGet && !bytes.Equal(body, svgPayload) {
				t.Fatalf("body length = %d, want %d", len(body), len(svgPayload))
			}
			if tc.wantCD != "" {
				if got := resp.Header.Get(fiber.HeaderContentDisposition); got != tc.wantCD {
					t.Fatalf("Content-Disposition = %q, want %q", got, tc.wantCD)
				}
			}

			// File handle must already be closed without waiting for fasthttp's 10s cache expiry.
			if err := os.RemoveAll(bookDir); err != nil {
				t.Fatalf("immediate RemoveAll failed while server stayed alive: %v", err)
			}
		})
	}
}
