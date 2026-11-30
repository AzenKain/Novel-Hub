package database

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	novelhubdb "novelhub/db"
	"novelhub/pkg/jsonx"
)

func buildTestFSWithLockedBaseline(extraMigrations map[string]string) fstest.MapFS {
	m := fstest.MapFS{}
	_ = fs.WalkDir(novelhubdb.SchemaFS, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, readErr := fs.ReadFile(novelhubdb.SchemaFS, path)
		if readErr != nil {
			return readErr
		}
		m[path] = &fstest.MapFile{Data: raw}
		return nil
	})
	for name, sqlContent := range extraMigrations {
		m["migrations/"+name] = &fstest.MapFile{Data: []byte(sqlContent)}
	}
	return m
}

func openTestSQLiteFile(t *testing.T, dbPath string) *sql.DB {
	t.Helper()
	t.Setenv("SQLITE_DB_PATH", dbPath)
	db, err := NewSQLiteDB()
	if err != nil {
		t.Fatalf("open test sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestBaselineSchemaLocked(t *testing.T) {
	if err := VerifyBaselineLock(novelhubdb.SchemaFS); err != nil {
		t.Fatalf("VerifyBaselineLock(novelhubdb.SchemaFS) failed: %v", err)
	}
}

func TestVerifyBaselineLockDetectsTamperAndExtraFiles(t *testing.T) {
	t.Run("modified baseline file", func(t *testing.T) {
		fsys := buildTestFSWithLockedBaseline(nil)
		fsys["schema/20_books.sql"] = &fstest.MapFile{Data: []byte("-- modified")}
		err := VerifyBaselineLock(fsys)
		if err == nil || !strings.Contains(err.Error(), "locked baseline schema modified") {
			t.Fatalf("expected locked baseline schema modified error, got: %v", err)
		}
	})

	t.Run("unregistered schema file", func(t *testing.T) {
		fsys := buildTestFSWithLockedBaseline(nil)
		fsys["schema/99z_sneaky.sql"] = &fstest.MapFile{Data: []byte("SELECT 1;")}
		err := VerifyBaselineLock(fsys)
		if err == nil || !strings.Contains(err.Error(), "unregistered baseline schema file") {
			t.Fatalf("expected unregistered baseline error, got: %v", err)
		}
	})

	t.Run("missing locked file", func(t *testing.T) {
		fsys := buildTestFSWithLockedBaseline(nil)
		delete(fsys, "schema/99c_kosync.sql")
		err := VerifyBaselineLock(fsys)
		if err == nil || !strings.Contains(err.Error(), "missing") {
			t.Fatalf("expected missing baseline file error, got: %v", err)
		}
	})
}

func TestApplySchemaCreatesSnapshotBeforeUpgradingExistingDB(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "novelhub.db")
	t.Setenv("DATA_DIR", tmp)

	db := openTestSQLiteFile(t, dbPath)
	if err := ApplySchema(db); err != nil {
		t.Fatalf("initial ApplySchema: %v", err)
	}

	if _, err := db.Exec(`INSERT INTO libraries (id, name) VALUES ('lib-1', 'Main')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO books (id, library_id, title, status) VALUES ('book-1', 'lib-1', 'Pre-Upgrade Book', 'ready')`); err != nil {
		t.Fatal(err)
	}

	// Simulate docker compose pull bringing a new append-only migration.
	upgradedFS := buildTestFSWithLockedBaseline(map[string]string{
		"0002_add_book_note.sql": `ALTER TABLE books ADD COLUMN migration_note TEXT NOT NULL DEFAULT '';`,
	})
	if err := applySchemaFromFS(context.Background(), db, upgradedFS); err != nil {
		t.Fatalf("upgraded ApplySchema: %v", err)
	}

	// Verify active DB got the new column.
	var note string
	if err := db.QueryRow(`SELECT migration_note FROM books WHERE id = 'book-1'`).Scan(&note); err != nil {
		t.Fatalf("query new column on upgraded DB: %v", err)
	}

	// Verify pre-migration SQLite snapshot exists and captures state BEFORE migration 0002 ran.
	snaps, err := filepath.Glob(filepath.Join(tmp, "backups", "pre-migrations", "novelhub-pre-migrate-*.db"))
	if err != nil || len(snaps) != 1 {
		t.Fatalf("expected 1 pre-migration snapshot, got %v (err=%v)", snaps, err)
	}

	snapDB, err := sql.Open("sqlite", snaps[0])
	if err != nil {
		t.Fatal(err)
	}
	defer snapDB.Close()

	var title string
	if err := snapDB.QueryRow(`SELECT title FROM books WHERE id = 'book-1'`).Scan(&title); err != nil || title != "Pre-Upgrade Book" {
		t.Fatalf("snapshot missing pre-upgrade row: title=%q err=%v", title, err)
	}
	if _, err := snapDB.Query(`SELECT migration_note FROM books WHERE id = 'book-1'`); err == nil {
		t.Fatal("snapshot should not already contain column added by migration 0002")
	}

	// Verify migration history recorded checksum & snapshot path.
	var checksum, backupPath string
	if err := db.QueryRow(`SELECT checksum, backup_path FROM schema_migration_history WHERE version = 'migrations/0002_add_book_note.sql'`).Scan(&checksum, &backupPath); err != nil {
		t.Fatalf("query schema_migration_history: %v", err)
	}
	if checksum == "" || backupPath != snaps[0] {
		t.Fatalf("unexpected history record: checksum=%q backupPath=%q want %q", checksum, backupPath, snaps[0])
	}
}

func TestApplySchemaFreshAndNoPendingSkipsSnapshot(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "fresh.db")
	t.Setenv("DATA_DIR", tmp)

	db := openTestSQLiteFile(t, dbPath)
	if err := ApplySchema(db); err != nil {
		t.Fatalf("initial ApplySchema: %v", err)
	}
	// Second run with zero pending migrations should also not create any snapshot.
	if err := ApplySchema(db); err != nil {
		t.Fatalf("second ApplySchema: %v", err)
	}

	snaps, _ := filepath.Glob(filepath.Join(tmp, "backups", "pre-migrations", "*.db"))
	if len(snaps) != 0 {
		t.Fatalf("expected 0 pre-migration snapshots on fresh/up-to-date DB, got %v", snaps)
	}
}

func TestApplySchemaRollsBackFailedMigrationAndKeepsSnapshot(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "rollback.db")
	t.Setenv("DATA_DIR", tmp)

	db := openTestSQLiteFile(t, dbPath)
	if err := ApplySchema(db); err != nil {
		t.Fatal(err)
	}

	brokenFS := buildTestFSWithLockedBaseline(map[string]string{
		"0002_broken.sql": "ALTER TABLE books ADD COLUMN partial_col TEXT NOT NULL DEFAULT '';\nTHIS IS INVALID SQL;",
	})
	if err := applySchemaFromFS(context.Background(), db, brokenFS); err == nil {
		t.Fatal("expected error for broken migration")
	}

	// Column from statement #1 must be rolled back cleanly.
	if _, err := db.Query(`SELECT partial_col FROM books LIMIT 1`); err == nil {
		t.Fatal("partial migration column leaked despite transaction rollback")
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = 'migrations/0002_broken.sql'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("failed migration was recorded in schema_migrations: count=%d err=%v", count, err)
	}

	// Pre-migration snapshot must still have been captured before attempting migration.
	snaps, _ := filepath.Glob(filepath.Join(tmp, "backups", "pre-migrations", "*.db"))
	if len(snaps) != 1 {
		t.Fatalf("expected safety snapshot despite failed migration, got %v", snaps)
	}
}

func TestApplySchemaDetectsAppliedMigrationChecksumTamper(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "checksum.db")
	t.Setenv("DATA_DIR", tmp)

	db := openTestSQLiteFile(t, dbPath)
	if err := ApplySchema(db); err != nil {
		t.Fatal(err)
	}

	v1FS := buildTestFSWithLockedBaseline(map[string]string{
		"0002_extra.sql": `CREATE TABLE IF NOT EXISTS m_tmp (id TEXT PRIMARY KEY);`,
	})
	if err := applySchemaFromFS(context.Background(), db, v1FS); err != nil {
		t.Fatal(err)
	}

	// Subsequent binary has mutated 0002_extra.sql content.
	tamperedFS := buildTestFSWithLockedBaseline(map[string]string{
		"0002_extra.sql": `CREATE TABLE IF NOT EXISTS m_tmp (id TEXT PRIMARY KEY, mutated INT);`,
	})
	err := applySchemaFromFS(context.Background(), db, tamperedFS)
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("expected checksum mismatch error, got: %v", err)
	}
}

func TestApplySchemaAbortsIfPreMigrationSnapshotFails(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "fail-snap.db")
	t.Setenv("DATA_DIR", tmp)

	db := openTestSQLiteFile(t, dbPath)
	if err := ApplySchema(db); err != nil {
		t.Fatal(err)
	}

	// Block backups path by placing a regular file where backups directory would be created.
	if err := os.WriteFile(filepath.Join(tmp, "backups"), []byte("not-a-dir"), 0600); err != nil {
		t.Fatal(err)
	}

	upgradedFS := buildTestFSWithLockedBaseline(map[string]string{
		"0002_should_not_run.sql": `ALTER TABLE books ADD COLUMN abort_col TEXT NOT NULL DEFAULT '';`,
	})
	err := applySchemaFromFS(context.Background(), db, upgradedFS)
	if err == nil || !strings.Contains(err.Error(), "pre-migration") {
		t.Fatalf("expected snapshot error before migration, got: %v", err)
	}
	if _, qErr := db.Query(`SELECT abort_col FROM books LIMIT 1`); qErr == nil {
		t.Fatal("migration executed even though pre-migration snapshot failed")
	}
}

func TestApplySchemaRejectsInvalidMigrationFilename(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "badname.db")
	t.Setenv("DATA_DIR", tmp)

	db := openTestSQLiteFile(t, dbPath)
	badFS := buildTestFSWithLockedBaseline(map[string]string{
		"unnumbered.sql": `SELECT 1;`,
	})
	err := applySchemaFromFS(context.Background(), db, badFS)
	if err == nil || !strings.Contains(err.Error(), "invalid migration filename") {
		t.Fatalf("expected invalid migration filename error, got: %v", err)
	}
}

func TestPreMigrationSnapshotRetentionPrunesOldSnapshots(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().UTC()
	for i := 0; i < 5; i++ {
		name := fmt.Sprintf("novelhub-pre-migrate-20260101-00000%d-test.db", i)
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("db"), 0600); err != nil {
			t.Fatal(err)
		}
		ts := now.Add(time.Duration(i) * time.Minute)
		_ = os.Chtimes(p, ts, ts)
	}

	prunePreMigrationSnapshots(dir, 3)

	remaining, err := filepath.Glob(filepath.Join(dir, "novelhub-pre-migrate-*.db"))
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 3 {
		t.Fatalf("expected 3 retained snapshots, got %d (%v)", len(remaining), remaining)
	}
	for _, want := range []string{
		"novelhub-pre-migrate-20260101-000002-test.db",
		"novelhub-pre-migrate-20260101-000003-test.db",
		"novelhub-pre-migrate-20260101-000004-test.db",
	} {
		if _, err := os.Stat(filepath.Join(dir, want)); err != nil {
			t.Errorf("expected newest snapshot %s to be retained: %v", want, err)
		}
	}

	// Touch lock manifest parsing sanity via jsonx as well.
	rawLock, err := fs.ReadFile(novelhubdb.SchemaFS, baselineLockPath)
	if err != nil {
		t.Fatal(err)
	}
	var m schemaLockManifest
	if err := jsonx.Unmarshal(rawLock, &m); err != nil || len(m.Files) == 0 {
		t.Fatalf("invalid lock manifest: err=%v files=%d", err, len(m.Files))
	}
}

func TestApplySchemaInMemoryDBWorks(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("DATA_DIR", dataDir)

	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := ApplySchema(db); err != nil {
		t.Fatalf("ApplySchema(:memory:) failed: %v", err)
	}

	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migration_history WHERE version = 'migrations/0001_migration_metadata.sql'`).Scan(&count); err != nil {
		t.Fatalf("query schema_migration_history failed: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 applied migration record for 0001_migration_metadata.sql, got %d", count)
	}

	preMigDir := filepath.Join(dataDir, "backups", "pre-migrations")
	if _, err := os.Stat(preMigDir); !os.IsNotExist(err) {
		t.Fatalf("expected no pre-migrations backup dir for :memory: DB, got err=%v", err)
	}
}

func TestApplySchemaBackfillsMissingKoreaderMD5OnLegacyDB(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "legacy.db")
	t.Setenv("DATA_DIR", tmp)

	db := openTestSQLiteFile(t, dbPath)

	// Simulate an existing DB created before commit 6434398: apply baseline tables, then strip
	// koreader_md5 and drifted indexes while marking baseline + 0001 as already applied.
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (version TEXT PRIMARY KEY);`); err != nil {
		t.Fatal(err)
	}
	steps, err := loadMigrationSteps(novelhubdb.SchemaFS)
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range steps {
		if !step.IsBaseline && step.Version != "migrations/0001_migration_metadata.sql" {
			continue
		}
		if _, err := db.Exec(step.SQL); err != nil {
			t.Fatalf("seed legacy step %s: %v", step.Version, err)
		}
		if _, err := db.Exec(`INSERT INTO schema_migrations (version) VALUES (?)`, step.Version); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`
		DROP INDEX IF EXISTS idx_book_files_koreader_md5;
		DROP INDEX IF EXISTS idx_books_updated_at;
		ALTER TABLE book_files DROP COLUMN koreader_md5;
	`); err != nil {
		t.Fatalf("simulate legacy book_files without koreader_md5: %v", err)
	}

	// Upgrading with current SchemaFS should snapshot, add koreader_md5 + indexes, and succeed.
	if err := ApplySchema(db); err != nil {
		t.Fatalf("upgrade legacy DB via ApplySchema: %v", err)
	}

	if _, err := db.Exec(`SELECT koreader_md5 FROM book_files LIMIT 1`); err != nil {
		t.Fatalf("koreader_md5 missing after migration 0002: %v", err)
	}
	for _, idxName := range []string{"idx_book_files_koreader_md5", "idx_books_updated_at"} {
		var count int
		if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name=?`, idxName).Scan(&count); err != nil || count != 1 {
			t.Fatalf("expected index %s after migration 0002: count=%d err=%v", idxName, count, err)
		}
	}

	// Verify fresh DB also runs ApplySchema + 0002 idempotently without duplicate column errors.
	freshDB := openTestSQLiteFile(t, filepath.Join(tmp, "fresh-idempotent.db"))
	if err := ApplySchema(freshDB); err != nil {
		t.Fatalf("fresh ApplySchema with 0002 failed: %v", err)
	}
}

func TestEnsureColumnDirectiveRejectsInvalidSyntax(t *testing.T) {
	if _, err := parseEnsureColumnDirectives(`-- +ensure-column bad-table col TEXT`); err == nil {
		t.Fatal("expected invalid identifier error")
	}
	if _, err := parseEnsureColumnDirectives(`-- +ensure-column book_files missing_def`); err == nil {
		t.Fatal("expected invalid arity error")
	}
	specs, err := parseEnsureColumnDirectives("-- +ensure-column book_files koreader_md5 TEXT DEFAULT ''")
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if len(specs) != 1 || specs[0].table != "book_files" || specs[0].column != "koreader_md5" || specs[0].definition != "TEXT DEFAULT ''" {
		t.Fatalf("unexpected specs: %#v", specs)
	}
}
