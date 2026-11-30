package database

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"modernc.org/sqlite"

	novelhubdb "novelhub/db"
	"novelhub/pkg/jsonx"
)

const (
	baselineLockPath            = "schema.lock.json"
	preMigrationRetentionCount  = 10
	migrationNoTxDirective      = "-- +no-tx"
	ensureColumnDirectivePrefix = "-- +ensure-column "
	defaultPreMigrationEnvKey   = "SQLITE_PRE_MIGRATION_BACKUP"
)

var (
	validMigrationNameRegex = regexp.MustCompile(`^\d{4,}_[a-z0-9_]+\.sql$`)
	validSQLIdentRegex      = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)
)

type schemaLockManifest struct {
	BaselineVersion string            `json:"baseline_version"`
	LockedNote      string            `json:"locked_note"`
	Files           map[string]string `json:"files"`
}

type migrationStep struct {
	Version       string
	FSPath        string
	SQL           string
	Checksum      string
	IsBaseline    bool
	Transactional bool
}

// Snapshot creates a consistent online SQLite backup at destination without locking readers.
func Snapshot(ctx context.Context, db *sql.DB, destination string) error {
	if db == nil {
		return fmt.Errorf("sqlite snapshot: db is nil")
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	return conn.Raw(func(driverConn any) error {
		backupConn, ok := driverConn.(interface {
			NewBackup(string) (*sqlite.Backup, error)
		})
		if !ok {
			return fmt.Errorf("sqlite backup API unavailable")
		}
		backup, err := backupConn.NewBackup(destination)
		if err != nil {
			return err
		}
		if _, err := backup.Step(-1); err != nil {
			_ = backup.Finish()
			return err
		}
		return backup.Finish()
	})
}

// ApplySchema verifies the locked baseline schema, captures a pre-migration snapshot
// if upgrading an existing file-backed database, and applies pending baseline and
// append-only versioned migrations.
func ApplySchema(db *sql.DB) error {
	return applySchemaFromFS(context.Background(), db, novelhubdb.SchemaFS)
}

// VerifyBaselineLock checks that embedded baseline schema/*.sql files strictly match schema.lock.json.
func VerifyBaselineLock(fsys fs.FS) error {
	lockBytes, err := fs.ReadFile(fsys, baselineLockPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", baselineLockPath, err)
	}
	var lock schemaLockManifest
	if err := jsonx.Unmarshal(lockBytes, &lock); err != nil {
		return fmt.Errorf("parse %s: %w", baselineLockPath, err)
	}

	entries, err := fs.ReadDir(fsys, "schema")
	if err != nil {
		return fmt.Errorf("read schema dir: %w", err)
	}

	actual := make(map[string]string, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".sql" {
			continue
		}
		raw, err := fs.ReadFile(fsys, "schema/"+entry.Name())
		if err != nil {
			return fmt.Errorf("read schema/%s: %w", entry.Name(), err)
		}
		actual[entry.Name()] = normalizedSQLSHA256(raw)
	}

	for name, expectedHash := range lock.Files {
		gotHash, exists := actual[name]
		if !exists {
			return fmt.Errorf("locked baseline schema file missing: schema/%s", name)
		}
		if gotHash != expectedHash {
			return fmt.Errorf("locked baseline schema modified: schema/%s (got %s, locked %s); add a new migration in db/migrations/ instead", name, gotHash, expectedHash)
		}
	}
	for name := range actual {
		if _, locked := lock.Files[name]; !locked {
			return fmt.Errorf("unregistered baseline schema file schema/%s is not in %s; new SQL must go in db/migrations/", name, baselineLockPath)
		}
	}
	return nil
}

func applySchemaFromFS(ctx context.Context, db *sql.DB, fsys fs.FS) error {
	if err := VerifyBaselineLock(fsys); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version TEXT PRIMARY KEY);`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	steps, err := loadMigrationSteps(fsys)
	if err != nil {
		return err
	}

	appliedSet, err := loadAppliedVersions(ctx, db)
	if err != nil {
		return err
	}

	historyChecksums, hasHistory, err := loadHistoryChecksums(ctx, db)
	if err != nil {
		return err
	}

	pending := make([]migrationStep, 0)
	for _, step := range steps {
		if appliedSet[step.Version] {
			if !step.IsBaseline && hasHistory {
				if recorded, ok := historyChecksums[step.Version]; ok && recorded != "" && recorded != step.Checksum {
					return fmt.Errorf("migration %s checksum mismatch (applied %s, binary %s): append-only migrations must never be edited", step.Version, recorded, step.Checksum)
				}
			}
			continue
		}
		pending = append(pending, step)
	}

	if len(pending) == 0 {
		return nil
	}

	backupPath, err := maybePreMigrationSnapshot(ctx, db, len(appliedSet) > 0, pending[0].Version)
	if err != nil {
		return err
	}

	for _, step := range pending {
		if err := applySingleStep(ctx, db, step, backupPath); err != nil {
			return err
		}
	}
	return nil
}

func loadMigrationSteps(fsys fs.FS) ([]migrationStep, error) {
	var out []migrationStep

	schemaEntries, err := fs.ReadDir(fsys, "schema")
	if err != nil {
		return nil, fmt.Errorf("read schema directory: %w", err)
	}
	schemaNames := make([]string, 0, len(schemaEntries))
	for _, entry := range schemaEntries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".sql" {
			schemaNames = append(schemaNames, entry.Name())
		}
	}
	sort.Strings(schemaNames)
	for _, name := range schemaNames {
		raw, err := fs.ReadFile(fsys, "schema/"+name)
		if err != nil {
			return nil, fmt.Errorf("read schema/%s: %w", name, err)
		}
		sqlStr := normalizeLF(string(raw))
		txAllowed := name != "00_pragmas.sql" && !hasNoTxDirective(sqlStr)
		out = append(out, migrationStep{
			Version:       name,
			FSPath:        "schema/" + name,
			SQL:           sqlStr,
			Checksum:      normalizedSQLSHA256(raw),
			IsBaseline:    true,
			Transactional: txAllowed,
		})
	}

	migEntries, err := fs.ReadDir(fsys, "migrations")
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return out, nil
		}
		return nil, fmt.Errorf("read migrations directory: %w", err)
	}
	migNames := make([]string, 0, len(migEntries))
	for _, entry := range migEntries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".sql" {
			continue
		}
		if !validMigrationNameRegex.MatchString(entry.Name()) {
			return nil, fmt.Errorf("invalid migration filename %q: expected NNNN_description.sql", entry.Name())
		}
		migNames = append(migNames, entry.Name())
	}
	sort.Strings(migNames)
	for _, name := range migNames {
		raw, err := fs.ReadFile(fsys, "migrations/"+name)
		if err != nil {
			return nil, fmt.Errorf("read migrations/%s: %w", name, err)
		}
		sqlStr := normalizeLF(string(raw))
		out = append(out, migrationStep{
			Version:       "migrations/" + name,
			FSPath:        "migrations/" + name,
			SQL:           sqlStr,
			Checksum:      normalizedSQLSHA256(raw),
			IsBaseline:    false,
			Transactional: !hasNoTxDirective(sqlStr),
		})
	}

	return out, nil
}

type sqlRunner interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func applySingleStep(ctx context.Context, db *sql.DB, step migrationStep, backupPath string) error {
	record := func(execer sqlRunner) error {
		if _, err := execer.ExecContext(ctx, `INSERT INTO schema_migrations (version) VALUES (?)`, step.Version); err != nil {
			return fmt.Errorf("record migration %s: %w", step.Version, err)
		}
		hasHist, err := tableExists(ctx, execer, "schema_migration_history")
		if err != nil {
			return err
		}
		if hasHist {
			if _, err := execer.ExecContext(
				ctx,
				`INSERT INTO schema_migration_history (version, checksum, backup_path) VALUES (?, ?, ?)`,
				step.Version, step.Checksum, backupPath,
			); err != nil {
				return fmt.Errorf("record migration history %s: %w", step.Version, err)
			}
		}
		return nil
	}

	if !step.Transactional {
		if !step.IsBaseline {
			if err := ensureColumnsIfMissing(ctx, db, step.SQL); err != nil {
				return fmt.Errorf("apply %s: %w", step.FSPath, err)
			}
		}
		if _, err := db.ExecContext(ctx, step.SQL); err != nil {
			if !step.IsBaseline || (!strings.Contains(err.Error(), "duplicate column name") && !strings.Contains(err.Error(), "already exists")) {
				return fmt.Errorf("apply %s: %w", step.FSPath, err)
			}
			log.Printf("Warning: object already present in %s, marking as applied", step.Version)
		}
		return record(db)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx for %s: %w", step.FSPath, err)
	}
	defer func() { _ = tx.Rollback() }()

	if !step.IsBaseline {
		if err := ensureColumnsIfMissing(ctx, tx, step.SQL); err != nil {
			return fmt.Errorf("apply %s: %w", step.FSPath, err)
		}
	}
	if _, err := tx.ExecContext(ctx, step.SQL); err != nil {
		if step.IsBaseline && (strings.Contains(err.Error(), "duplicate column name") || strings.Contains(err.Error(), "already exists")) {
			log.Printf("Warning: legacy schema notice in %s (%v), marking as applied", step.Version, err)
		} else {
			return fmt.Errorf("apply %s: %w", step.FSPath, err)
		}
	}
	if err := record(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit %s: %w", step.FSPath, err)
	}
	return nil
}

type ensureColumnSpec struct {
	table      string
	column     string
	definition string
}

func parseEnsureColumnDirectives(sqlStr string) ([]ensureColumnSpec, error) {
	var specs []ensureColumnSpec
	for _, rawLine := range strings.Split(sqlStr, "\n") {
		line := strings.TrimSpace(rawLine)
		if !strings.HasPrefix(line, ensureColumnDirectivePrefix) {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(line, ensureColumnDirectivePrefix))
		fields := strings.Fields(rest)
		if len(fields) < 3 {
			return nil, fmt.Errorf("invalid ensure-column directive %q: expected <table> <column> <definition>", line)
		}
		table, col := fields[0], fields[1]
		if !validSQLIdentRegex.MatchString(table) || !validSQLIdentRegex.MatchString(col) {
			return nil, fmt.Errorf("invalid identifier in ensure-column directive %q", line)
		}
		afterTable := strings.TrimSpace(rest[len(table):])
		def := strings.TrimSpace(afterTable[len(col):])
		if def == "" {
			return nil, fmt.Errorf("missing column definition in ensure-column directive %q", line)
		}
		specs = append(specs, ensureColumnSpec{table: table, column: col, definition: def})
	}
	return specs, nil
}

func ensureColumnsIfMissing(ctx context.Context, execer sqlRunner, sqlStr string) error {
	specs, err := parseEnsureColumnDirectives(sqlStr)
	if err != nil {
		return err
	}
	for _, spec := range specs {
		exists, err := columnExists(ctx, execer, spec.table, spec.column)
		if err != nil {
			return fmt.Errorf("inspect %s.%s: %w", spec.table, spec.column, err)
		}
		if exists {
			continue
		}
		stmt := fmt.Sprintf(`ALTER TABLE "%s" ADD COLUMN "%s" %s`, spec.table, spec.column, spec.definition)
		if _, err := execer.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("add missing column %s.%s: %w", spec.table, spec.column, err)
		}
	}
	return nil
}

func columnExists(ctx context.Context, q sqlRunner, table, column string) (bool, error) {
	rows, err := q.QueryContext(ctx, fmt.Sprintf(`PRAGMA table_info("%s")`, table))
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			cid         int
			name, ctype string
			notNull     int
			dfltValue   sql.NullString
			pk          int
		)
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dfltValue, &pk); err != nil {
			return false, err
		}
		if strings.EqualFold(name, column) {
			return true, nil
		}
	}
	return false, rows.Err()
}

func maybePreMigrationSnapshot(ctx context.Context, db *sql.DB, hasAppliedMigrations bool, firstPendingVersion string) (string, error) {
	if strings.EqualFold(strings.TrimSpace(os.Getenv(defaultPreMigrationEnvKey)), "false") {
		return "", nil
	}
	dbFile, err := mainSQLiteFilePath(ctx, db)
	if err != nil || dbFile == "" {
		return "", err
	}

	initialized := hasAppliedMigrations
	if !initialized {
		if hasBooks, checkErr := tableExists(ctx, db, "books"); checkErr == nil && hasBooks {
			initialized = true
		}
	}
	if !initialized {
		return "", nil
	}

	backupDir := resolvePreMigrationBackupDir(dbFile)
	if err := os.MkdirAll(backupDir, 0700); err != nil {
		return "", fmt.Errorf("create pre-migration backup directory: %w", err)
	}

	safeLabel := sanitizeVersionForFilename(firstPendingVersion)
	stamp := time.Now().UTC().Format("20060102-150405.000")
	name := fmt.Sprintf("novelhub-pre-migrate-%s-%s.db", stamp, safeLabel)
	finalPath := filepath.Join(backupDir, name)
	tmpPath := finalPath + ".tmp"
	_ = os.Remove(tmpPath)

	if err := Snapshot(ctx, db, tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("pre-migration sqlite snapshot backup failed: %w", err)
	}
	if err := os.Chmod(tmpPath, 0600); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("finalize pre-migration snapshot: %w", err)
	}

	prunePreMigrationSnapshots(backupDir, preMigrationRetentionCount)
	log.Printf("Created pre-migration SQLite snapshot: %s", finalPath)
	return finalPath, nil
}

func resolvePreMigrationBackupDir(dbFile string) string {
	if envDataDir := strings.TrimSpace(os.Getenv("DATA_DIR")); envDataDir != "" {
		return filepath.Join(envDataDir, "backups", "pre-migrations")
	}
	return filepath.Join(filepath.Dir(dbFile), "backups", "pre-migrations")
}

func prunePreMigrationSnapshots(dir string, keep int) {
	if keep < 1 {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type snapFile struct {
		path    string
		modTime time.Time
		name    string
	}
	snaps := make([]snapFile, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "novelhub-pre-migrate-") || filepath.Ext(e.Name()) != ".db" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		snaps = append(snaps, snapFile{path: filepath.Join(dir, e.Name()), modTime: info.ModTime(), name: e.Name()})
	}
	if len(snaps) <= keep {
		return
	}
	sort.Slice(snaps, func(i, j int) bool {
		if snaps[i].modTime.Equal(snaps[j].modTime) {
			return snaps[i].name > snaps[j].name
		}
		return snaps[i].modTime.After(snaps[j].modTime)
	})
	for _, old := range snaps[keep:] {
		_ = os.Remove(old.path)
	}
}

func mainSQLiteFilePath(ctx context.Context, db *sql.DB) (string, error) {
	rows, err := db.QueryContext(ctx, `PRAGMA database_list;`)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var seq int
		var name, file string
		if err := rows.Scan(&seq, &name, &file); err != nil {
			return "", err
		}
		if name == "main" {
			return strings.TrimSpace(file), nil
		}
	}
	return "", rows.Err()
}

func loadAppliedVersions(ctx context.Context, db *sql.DB) (map[string]bool, error) {
	rows, err := db.QueryContext(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return nil, fmt.Errorf("query schema_migrations: %w", err)
	}
	defer rows.Close()
	applied := make(map[string]bool)
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		applied[v] = true
	}
	return applied, rows.Err()
}

func loadHistoryChecksums(ctx context.Context, db *sql.DB) (map[string]string, bool, error) {
	exists, err := tableExists(ctx, db, "schema_migration_history")
	if err != nil || !exists {
		return nil, false, err
	}
	rows, err := db.QueryContext(ctx, `SELECT version, checksum FROM schema_migration_history`)
	if err != nil {
		return nil, true, fmt.Errorf("query schema_migration_history: %w", err)
	}
	defer rows.Close()
	out := make(map[string]string)
	for rows.Next() {
		var v, c string
		if err := rows.Scan(&v, &c); err != nil {
			return nil, true, err
		}
		out[v] = c
	}
	return out, true, rows.Err()
}

func tableExists(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, name string) (bool, error) {
	var count int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, name).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func hasNoTxDirective(sqlStr string) bool {
	trimmed := strings.TrimSpace(sqlStr)
	return strings.HasPrefix(trimmed, migrationNoTxDirective)
}

func normalizeLF(s string) string {
	return strings.ReplaceAll(s, "\r\n", "\n")
}

func normalizedSQLSHA256(raw []byte) string {
	norm := bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
	sum := sha256.Sum256(norm)
	return hex.EncodeToString(sum[:])
}

func sanitizeVersionForFilename(version string) string {
	base := filepath.Base(version)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	var b strings.Builder
	for _, r := range base {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "migration"
	}
	return b.String()
}
