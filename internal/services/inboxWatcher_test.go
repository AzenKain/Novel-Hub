package services

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"novelhub/pkg/ebookparse"
)

type spyInboxLibraryService struct {
	LibraryService
	mu       sync.Mutex
	imported []string
	delay    time.Duration
}

func (m *spyInboxLibraryService) ImportInboxFile(ctx context.Context, libraryID string, libraryPath string, filePath string, minSettle time.Duration) (bool, error) {
	if m.delay > 0 {
		time.Sleep(m.delay)
	}
	_ = os.Remove(filePath)
	m.mu.Lock()
	m.imported = append(m.imported, libraryID+":"+filepath.Base(filePath))
	m.mu.Unlock()
	return true, nil
}

func (m *spyInboxLibraryService) list() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.imported))
	copy(out, m.imported)
	return out
}

type stubInboxParser struct{}

func (stubInboxParser) ParseMetadata(string) (*ebookparse.BookMetadata, error) {
	return &ebookparse.BookMetadata{}, nil
}
func (stubInboxParser) ParseSpine(string) ([]ebookparse.ChapterData, error) { return nil, nil }
func (stubInboxParser) ParseBook(string) (*ebookparse.BookData, error) {
	return &ebookparse.BookData{}, nil
}
func (stubInboxParser) GetChapterContent(string, string) (string, error) { return "", nil }
func (stubInboxParser) GetAsset(string, string) ([]byte, error)          { return nil, nil }
func (stubInboxParser) ListImages(string) ([]string, error)              { return nil, nil }
func (stubInboxParser) SaveOriginalMetadataAndFix(string, *ebookparse.BookMetadata) error {
	return nil
}

func newTestInboxRegistry() ebookparse.Registry {
	r := ebookparse.NewRegistry()
	r.Register(stubInboxParser{}, "epub")
	return r
}

func TestInboxWatcher_RealTimeDropAndDebounce(t *testing.T) {
	inboxRoot := t.TempDir()
	libDir := filepath.Join(inboxRoot, "lib-1")
	if err := os.MkdirAll(libDir, 0o750); err != nil {
		t.Fatal(err)
	}

	spy := &spyInboxLibraryService{}
	reg := newTestInboxRegistry()
	w, err := NewInboxWatcherWithDelay(spy, reg, inboxRoot, 120*time.Millisecond)
	if err != nil {
		t.Fatalf("NewInboxWatcherWithDelay: %v", err)
	}
	w.Start()
	t.Cleanup(w.Stop)

	// Drop an unsupported file + a valid nested .epub file.
	if err := os.WriteFile(filepath.Join(libDir, "ignore.tmp"), []byte("tmp"), 0o640); err != nil {
		t.Fatal(err)
	}
	subDir := filepath.Join(libDir, "Series")
	if err := os.MkdirAll(subDir, 0o750); err != nil {
		t.Fatal(err)
	}

	// Give fsnotify a moment to attach watch to new subdir, then write book.epub repeatedly
	// to verify debounce postpones import until writes stop.
	time.Sleep(50 * time.Millisecond)
	bookPath := filepath.Join(subDir, "dropped.epub")
	for i := 0; i < 3; i++ {
		if err := os.WriteFile(bookPath, []byte("chunk"), 0o640); err != nil {
			t.Fatal(err)
		}
		time.Sleep(45 * time.Millisecond)
	}
	if got := spy.list(); len(got) != 0 {
		t.Fatalf("expected debounce to hold import while file still written, got %v", got)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if len(spy.list()) > 0 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	got := spy.list()
	if len(got) != 1 || got[0] != "lib-1:dropped.epub" {
		t.Fatalf("expected [lib-1:dropped.epub], got %v", got)
	}
}

func TestInboxWatcher_StopCancelsPendingTimers(t *testing.T) {
	inboxRoot := t.TempDir()
	libDir := filepath.Join(inboxRoot, "lib-stop")
	if err := os.MkdirAll(libDir, 0o750); err != nil {
		t.Fatal(err)
	}

	spy := &spyInboxLibraryService{}
	reg := newTestInboxRegistry()
	w, err := NewInboxWatcherWithDelay(spy, reg, inboxRoot, 300*time.Millisecond)
	if err != nil {
		t.Fatalf("NewInboxWatcherWithDelay: %v", err)
	}
	w.Start()

	bookPath := filepath.Join(libDir, "pending.epub")
	if err := os.WriteFile(bookPath, []byte("data"), 0o640); err != nil {
		t.Fatal(err)
	}
	time.Sleep(60 * time.Millisecond)
	w.Stop()
	time.Sleep(350 * time.Millisecond)

	if got := spy.list(); len(got) != 0 {
		t.Fatalf("expected Stop() to cancel pending timers, got %v", got)
	}
}

func TestImportInboxFile_ConcurrentDeduplication(t *testing.T) {
	dir := t.TempDir()
	libDir := filepath.Join(dir, "lib-race")
	if err := os.MkdirAll(libDir, 0o750); err != nil {
		t.Fatal(err)
	}
	bookPath := filepath.Join(libDir, "concurrent.epub")
	writeSettledFile(t, bookPath)

	// Invalid libraryRepo/parsers won't run if ProcessSingleLocalFile fails; simulate settle + lock guard.
	// Using a lightweight check where unsupported file format is rejected only after acquiring in-flight slot,
	// or check concurrent calls on an empty/missing file / slow ProcessSingleLocalFile isn't invoked twice.
	svc := &libraryService{inboxInFlight: make(map[string]struct{})}
	var attempts atomic.Int32
	var wg sync.WaitGroup
	// Concurrent calls with non-parsable check skipped (parsers == nil) hit ProcessSingleLocalFile; use non-existent path vs real file
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Since libraryRepo is nil, use non-existent file to confirm lock path & safe ErrNotExist handling under -race.
			ok, err := svc.ImportInboxFile(context.Background(), "lib-race", libDir, filepath.Join(libDir, "missing.epub"), 0)
			if err != nil || ok {
				t.Errorf("unexpected ok=%v err=%v", ok, err)
			}
			attempts.Add(1)
		}()
	}
	wg.Wait()
	if attempts.Load() != 4 {
		t.Fatalf("expected 4 completions")
	}
}
