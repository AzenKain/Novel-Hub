package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/rs/zerolog/log"

	"novelhub/pkg/ebookparse"
	"novelhub/pkg/localfs"
)

const inboxImportTimeout = 10 * time.Minute

// InboxWatcher monitors <DATA_DIR>/inbox in real time using fsnotify and
// imports dropped files after an inactivity settle delay so partially copied
// files are not ingested mid-write.
type InboxWatcher struct {
	watcher     *fsnotify.Watcher
	inboxRoot   string
	librarySvc  LibraryService
	parsers     ebookparse.Registry
	settleDelay time.Duration

	timersMu sync.Mutex
	timers   map[string]*time.Timer

	ctx      context.Context
	cancel   context.CancelFunc
	wg       sync.WaitGroup
	stopOnce sync.Once
}

// NewInboxWatcher creates a real-time watcher for inboxRoot with the standard
// 10-second settle debounce matching scan_library_inbox.
func NewInboxWatcher(librarySvc LibraryService, parsers ebookparse.Registry, inboxRoot string) (*InboxWatcher, error) {
	return NewInboxWatcherWithDelay(librarySvc, parsers, inboxRoot, inboxSettleDelay)
}

// NewInboxWatcherWithDelay creates a real-time inbox watcher with a custom
// debounce duration (useful for unit tests).
func NewInboxWatcherWithDelay(librarySvc LibraryService, parsers ebookparse.Registry, inboxRoot string, settleDelay time.Duration) (*InboxWatcher, error) {
	if settleDelay <= 0 {
		settleDelay = inboxSettleDelay
	}
	absRoot, err := filepath.Abs(inboxRoot)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(absRoot, 0o750); err != nil {
		return nil, err
	}

	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithCancel(context.Background())
	iw := &InboxWatcher{
		watcher:     w,
		inboxRoot:   absRoot,
		librarySvc:  librarySvc,
		parsers:     parsers,
		settleDelay: settleDelay,
		timers:      make(map[string]*time.Timer),
		ctx:         ctx,
		cancel:      cancel,
	}

	if err := iw.addDirTree(absRoot, 0, true); err != nil {
		_ = w.Close()
		cancel()
		return nil, err
	}

	return iw, nil
}

// Start launches the background fsnotify event loop.
func (w *InboxWatcher) Start() {
	if w == nil {
		return
	}
	w.wg.Add(1)
	go w.loop()
}

// Stop cancels all pending debounce timers, closes the underlying fsnotify
// watcher, and waits for the event loop to exit.
func (w *InboxWatcher) Stop() {
	if w == nil {
		return
	}
	w.stopOnce.Do(func() {
		w.cancel()
		w.timersMu.Lock()
		for path, timer := range w.timers {
			timer.Stop()
			delete(w.timers, path)
		}
		w.timersMu.Unlock()
		_ = w.watcher.Close()
		w.wg.Wait()
	})
}

func (w *InboxWatcher) loop() {
	defer w.wg.Done()
	for {
		select {
		case <-w.ctx.Done():
			return
		case ev, ok := <-w.watcher.Events:
			if !ok {
				return
			}
			w.handleEvent(ev)
		case err, ok := <-w.watcher.Errors:
			if !ok {
				return
			}
			log.Warn().Err(err).Msg("inbox fsnotify watcher error")
		}
	}
}

func (w *InboxWatcher) handleEvent(ev fsnotify.Event) {
	cleanPath := filepath.Clean(ev.Name)
	if ev.Has(fsnotify.Remove) || ev.Has(fsnotify.Rename) {
		w.cancelTimer(cleanPath)
		if !ev.Has(fsnotify.Create) && !ev.Has(fsnotify.Write) {
			return
		}
	}

	if !ev.Has(fsnotify.Create) && !ev.Has(fsnotify.Write) && !ev.Has(fsnotify.Rename) {
		return
	}

	info, err := os.Lstat(cleanPath)
	if err != nil {
		if os.IsNotExist(err) {
			w.cancelTimer(cleanPath)
		}
		return
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return
	}

	depth, ok := w.relDepth(cleanPath)
	if !ok {
		return
	}

	if info.IsDir() {
		// depth 0 = inboxRoot, depth 1 = libraryID, depth 2..inboxMaxDepth+1 = nested folders.
		if depth <= inboxMaxDepth+1 {
			_ = w.addDirTree(cleanPath, depth, true)
		}
		return
	}

	// Only schedule files inside <inboxRoot>/<libraryID>/... (depth >= 2).
	if depth < 2 || depth > inboxMaxDepth+2 {
		return
	}
	if w.parsers != nil && !w.parsers.HasPath(info.Name()) {
		return
	}
	w.scheduleFile(cleanPath, w.settleDelay)
}

func (w *InboxWatcher) addDirTree(dirPath string, depth int, scheduleExisting bool) error {
	cleanDir := filepath.Clean(dirPath)
	info, err := os.Lstat(cleanDir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return err
	}
	if err := w.watcher.Add(cleanDir); err != nil {
		return err
	}

	entries, err := os.ReadDir(cleanDir)
	if err != nil {
		return nil
	}
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		childPath, err := localfs.SafeJoin(cleanDir, entry.Name())
		if err != nil {
			continue
		}
		if entry.IsDir() {
			if depth+1 <= inboxMaxDepth+1 {
				_ = w.addDirTree(childPath, depth+1, scheduleExisting)
			}
			continue
		}
		if scheduleExisting && depth >= 1 && depth+1 <= inboxMaxDepth+2 {
			if w.parsers != nil && !w.parsers.HasPath(entry.Name()) {
				continue
			}
			delay := w.settleDelay
			if fi, statErr := entry.Info(); statErr == nil {
				if elapsed := time.Since(fi.ModTime()); elapsed >= w.settleDelay {
					delay = 10 * time.Millisecond
				} else if elapsed > 0 {
					delay = w.settleDelay - elapsed
				}
			}
			w.scheduleFile(childPath, delay)
		}
	}
	return nil
}

func (w *InboxWatcher) relDepth(targetPath string) (int, bool) {
	rel, err := filepath.Rel(w.inboxRoot, targetPath)
	if err != nil || rel == "." {
		return 0, rel == "."
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return 0, false
	}
	parts := strings.Split(rel, string(filepath.Separator))
	return len(parts), true
}

func (w *InboxWatcher) scheduleFile(filePath string, delay time.Duration) {
	if delay < 0 {
		delay = 0
	}
	w.timersMu.Lock()
	defer w.timersMu.Unlock()
	if w.ctx.Err() != nil {
		return
	}
	if existing, ok := w.timers[filePath]; ok {
		existing.Stop()
	}
	w.timers[filePath] = time.AfterFunc(delay, func() {
		w.onTimerFire(filePath)
	})
}

func (w *InboxWatcher) cancelTimer(filePath string) {
	w.timersMu.Lock()
	if t, ok := w.timers[filePath]; ok {
		t.Stop()
		delete(w.timers, filePath)
	}
	w.timersMu.Unlock()
}

func (w *InboxWatcher) onTimerFire(filePath string) {
	w.timersMu.Lock()
	if w.ctx.Err() != nil {
		delete(w.timers, filePath)
		w.timersMu.Unlock()
		return
	}
	delete(w.timers, filePath)
	w.timersMu.Unlock()

	info, err := os.Lstat(filePath)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || info.IsDir() {
		return
	}
	if elapsed := time.Since(info.ModTime()); elapsed < w.settleDelay {
		w.scheduleFile(filePath, w.settleDelay-elapsed)
		return
	}

	rel, err := filepath.Rel(w.inboxRoot, filePath)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return
	}
	parts := strings.Split(rel, string(filepath.Separator))
	if len(parts) < 2 {
		return
	}
	libraryID := parts[0]
	libraryPath, err := localfs.SafeJoin(w.inboxRoot, libraryID)
	if err != nil {
		return
	}

	ctx, cancel := context.WithTimeout(w.ctx, inboxImportTimeout)
	defer cancel()
	if _, err := w.librarySvc.ImportInboxFile(ctx, libraryID, libraryPath, filePath, w.settleDelay); err != nil {
		log.Error().Err(err).Str("library_id", libraryID).Str("file", filepath.Base(filePath)).Msg("real-time inbox import failed")
	}
}
