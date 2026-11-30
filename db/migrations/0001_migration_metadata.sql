-- Append-only migration 0001: audit trail for applied migrations and pre-migration snapshots.
CREATE TABLE IF NOT EXISTS schema_migrations (
    version TEXT PRIMARY KEY
);

CREATE TABLE IF NOT EXISTS schema_migration_history (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    version TEXT NOT NULL,
    checksum TEXT NOT NULL DEFAULT '',
    backup_path TEXT NOT NULL DEFAULT '',
    applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_schema_migration_history_version
    ON schema_migration_history(version);
