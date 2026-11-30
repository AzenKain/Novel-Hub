# Database Migrations Workflow

`db/schema/*.sql` is the **locked v1.0 baseline schema** (verified against `db/schema.lock.json`).
**Never modify, rename, add, or delete files inside `db/schema/` after v1.0.**

## Adding a new schema change

1. Create a new zero-padded sequentially numbered `.sql` file in `db/migrations/`:
   ```text
   db/migrations/0002_add_example_column.sql
   db/migrations/0003_add_example_index.sql
   ```
2. Keep migrations **append-only** and additive (`ALTER TABLE ... ADD COLUMN ...`, `CREATE TABLE IF NOT EXISTS ...`, `CREATE INDEX IF NOT EXISTS ...`).
3. Ensure every migration is valid SQLite SQL runnable inside a transaction (add `-- +no-tx` on the first line only when SQLite forbids transactional execution, e.g. `VACUUM` or `PRAGMA`).
4. Run `make sqlc` (`sqlc generate`) so `internal/gen/sqlc` picks up schema changes cleanly.
5. Run `go test ./pkg/database/...` to confirm baseline lock verification, pre-migration snapshot creation, and clean application on both fresh and existing databases.

## Startup behavior on upgrade

When NovelHub starts (e.g. after `docker compose pull`):
- `database.ApplySchema(db)` verifies `db/schema/*.sql` against `db/schema.lock.json`.
- If the database is already initialized and there are pending migrations or baseline steps, NovelHub automatically captures a consistent SQLite Online Backup snapshot under `<DATA_DIR>/backups/pre-migrations/` before applying any SQL.
- Migrations run transactionally (`migrations/*.sql` fails fast on SQL errors with automatic rollback) and record SHA-256 checksums in `schema_migration_history`.
