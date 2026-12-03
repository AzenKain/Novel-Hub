package database

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	_ "modernc.org/sqlite"

	"novelhub/pkg/config"
	"novelhub/pkg/sysmem"
)

func defaultMaxOpenConns() int {
	conns := runtime.NumCPU() * 2
	if conns < 4 {
		return 4
	}
	if conns > 16 {
		return 16
	}
	return conns
}

func autoSQLiteCacheKB(maxOpen int) int {
	totalKB := config.GetIntConfigWithDefault("SQLITE_CACHE_SIZE_KB", 0)
	if totalKB <= 0 {
		totalKB = int(sysmem.TotalMemoryBytes() / 64 / 1024)
		if totalKB < 64*1024 {
			totalKB = 64 * 1024
		}
		if totalKB > 512*1024 {
			totalKB = 512 * 1024
		}
	}
	if maxOpen < 1 {
		maxOpen = 1
	}
	perConnection := totalKB / maxOpen
	if perConnection < 4*1024 {
		perConnection = 4 * 1024
	}
	return perConnection
}

func autoSQLiteMmapSize() int64 {
	if configured := config.GetIntConfigWithDefault("SQLITE_MMAP_SIZE_BYTES", 0); configured > 0 {
		return int64(configured)
	}
	mmap := sysmem.TotalMemoryBytes() / 8
	if mmap < 256<<20 {
		mmap = 256 << 20
	}
	if mmap > 2<<30 {
		mmap = 2 << 30
	}
	return mmap
}

func NewSQLiteDB() (*sql.DB, error) {
	dataDir := config.GetConfigWithDefault("DATA_DIR", "./data")
	dbPath := config.GetConfigWithDefault("SQLITE_DB_PATH", filepath.Join(dataDir, "novelhub.db"))
	if err := os.MkdirAll(filepath.Dir(dbPath), 0700); err != nil {
		return nil, err
	}
	if _, err := os.Stat(dbPath); err == nil {
		_ = os.Chmod(dbPath, 0600)
	}

	maxOpen := config.GetIntConfigWithDefault("SQLITE_MAX_OPEN_CONNS", defaultMaxOpenConns())
	if maxOpen < 1 {
		maxOpen = defaultMaxOpenConns()
	}
	cacheKB := autoSQLiteCacheKB(maxOpen)
	mmapBytes := autoSQLiteMmapSize()
	db, err := sql.Open("sqlite", sqliteDSN(dbPath, cacheKB, mmapBytes))
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(maxOpen)
	db.SetMaxIdleConns(config.GetIntConfigWithDefault("SQLITE_MAX_IDLE_CONNS", maxOpen))

	if err := db.PingContext(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func sqliteDSN(dbPath string, cacheKB int, mmapBytes int64) string {
	values := url.Values{}
	values.Add("_txlock", "immediate")
	values.Add("_pragma", "busy_timeout=10000")
	values.Add("_pragma", "foreign_keys(ON)")
	values.Add("_pragma", "trusted_schema(OFF)")
	values.Add("_pragma", "journal_mode(WAL)")
	values.Add("_pragma", "synchronous(NORMAL)")
	values.Add("_pragma", "temp_store(MEMORY)")
	values.Add("_pragma", fmt.Sprintf("cache_size(-%d)", cacheKB))
	values.Add("_pragma", fmt.Sprintf("mmap_size(%d)", mmapBytes))

	separator := "?"
	if strings.Contains(dbPath, "?") {
		separator = "&"
	}
	return dbPath + separator + values.Encode()
}

func CheckpointWALAndClose(db *sql.DB) error {
	if db == nil {
		return nil
	}
	if _, err := db.ExecContext(context.Background(), `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		log.Printf("Warning: WAL checkpoint failed: %v", err)
	}
	return db.Close()
}
