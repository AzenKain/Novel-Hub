package repositories

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
)

func TestRemoveAllWithRetry(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{name: "busy", err: syscall.EBUSY},
		{name: "not empty", err: syscall.ENOTEMPTY},
	} {
		t.Run(tc.name, func(t *testing.T) {
			booksDir := t.TempDir()
			bookID := "019f92cb-c0c2-7bc8-8f3b-5f91d796bbcd"
			bookDir := filepath.Join(booksDir, bookID)
			if err := os.Mkdir(bookDir, 0750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(bookDir, "book.epub"), []byte("book"), 0600); err != nil {
				t.Fatal(err)
			}

			root, err := os.OpenRoot(booksDir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()

			attempts := 0
			err = removeAllWithRetry(context.Background(), func() error {
				attempts++
				if attempts == 1 {
					return fmt.Errorf("transient remove error: %w", tc.err)
				}
				return root.RemoveAll(bookID)
			})
			if err != nil {
				t.Fatal(err)
			}
			if attempts != 2 {
				t.Fatalf("got %d removal attempts, want 2", attempts)
			}
			if _, err := os.Stat(bookDir); !os.IsNotExist(err) {
				t.Fatalf("book directory still exists: %v", err)
			}
		})
	}
}

func TestIsRetryableRemoveError(t *testing.T) {
	if isRetryableRemoveError(nil) {
		t.Fatal("nil error must not be retryable")
	}
	for _, nonRetryable := range []error{os.ErrNotExist, os.ErrPermission, errors.New("boom")} {
		if isRetryableRemoveError(nonRetryable) {
			t.Fatalf("expected %v not to be retryable", nonRetryable)
		}
	}
	for _, retryable := range []error{syscall.EBUSY, syscall.ENOTEMPTY} {
		if !isRetryableRemoveError(fmt.Errorf("wrapped: %w", retryable)) {
			t.Fatalf("expected wrapped %v to be retryable", retryable)
		}
	}

	winSharing := &os.PathError{Op: "remove", Path: "cover.svg", Err: windowsSharingViolation}
	winLock := &os.PathError{Op: "remove", Path: "cover.svg", Err: windowsLockViolation}
	winDirNotEmpty := &os.PathError{Op: "remove", Path: "book", Err: windowsDirNotEmpty}
	wantWin := runtime.GOOS == "windows"
	for _, err := range []error{winSharing, winLock, winDirNotEmpty} {
		if got := isRetryableRemoveError(err); got != wantWin {
			t.Fatalf("isRetryableRemoveError(%v) on %s = %v, want %v", err, runtime.GOOS, got, wantWin)
		}
	}
}

func TestRemoveAllWithRetryStopsOnNonRetryableError(t *testing.T) {
	attempts := 0
	err := removeAllWithRetry(context.Background(), func() error {
		attempts++
		return os.ErrPermission
	})
	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("got %v, want os.ErrPermission", err)
	}
	if attempts != 1 {
		t.Fatalf("got %d attempts, want 1", attempts)
	}
}

func TestRemoveBookDirTransientOpenHandle(t *testing.T) {
	booksDir := t.TempDir()
	repo, err := NewBookFileRepository(booksDir)
	if err != nil {
		t.Fatal(err)
	}
	bookID := "01a23235-2faf-73fb-a0fd-aa59c809d4ae"
	bookDir := filepath.Join(booksDir, bookID)
	if err := os.Mkdir(bookDir, 0750); err != nil {
		t.Fatal(err)
	}
	svgPath := filepath.Join(bookDir, bookID+".svg")
	if err := os.WriteFile(svgPath, []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`), 0600); err != nil {
		t.Fatal(err)
	}

	f, err := os.Open(svgPath)
	if err != nil {
		t.Fatal(err)
	}
	released := make(chan struct{})
	go func() {
		time.Sleep(120 * time.Millisecond)
		_ = f.Close()
		close(released)
	}()

	if err := repo.RemoveBookDir(context.Background(), bookID); err != nil {
		<-released
		t.Fatalf("RemoveBookDir returned error: %v", err)
	}
	<-released

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, statErr := os.Stat(bookDir); os.IsNotExist(statErr) {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("book directory %s still exists after handle closed", bookDir)
}

func TestRemoveBookDirDelayedCleanupAfterSyncWindow(t *testing.T) {
	booksDir := t.TempDir()
	repo, err := NewBookFileRepository(booksDir)
	if err != nil {
		t.Fatal(err)
	}
	bookID := "01a23235-2faf-73fb-a0fd-aa59c809d4af"
	bookDir := filepath.Join(booksDir, bookID)
	if err := os.Mkdir(bookDir, 0750); err != nil {
		t.Fatal(err)
	}
	svgPath := filepath.Join(bookDir, bookID+".svg")
	if err := os.WriteFile(svgPath, []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`), 0600); err != nil {
		t.Fatal(err)
	}

	f, err := os.Open(svgPath)
	if err != nil {
		t.Fatal(err)
	}
	released := make(chan struct{})
	go func() {
		time.Sleep(650 * time.Millisecond)
		_ = f.Close()
		close(released)
	}()

	if err := repo.RemoveBookDir(context.Background(), bookID); err != nil {
		<-released
		t.Fatalf("RemoveBookDir returned unexpected error: %v", err)
	}
	<-released

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, statErr := os.Stat(bookDir); os.IsNotExist(statErr) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("book directory %s was not cleaned up by delayed removal", bookDir)
}
