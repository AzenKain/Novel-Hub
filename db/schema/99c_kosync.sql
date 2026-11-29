CREATE TABLE IF NOT EXISTS kosync_credentials (
    user_id TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    username TEXT NOT NULL UNIQUE,
    sync_key_encrypted TEXT NOT NULL,
    auth_key_md5 TEXT NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_used_at DATETIME
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_kosync_credentials_username ON kosync_credentials(username);

CREATE TABLE IF NOT EXISTS kosync_progress (
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    document TEXT NOT NULL,
    book_id TEXT REFERENCES books(id) ON DELETE SET NULL,
    progress TEXT NOT NULL DEFAULT '',
    percentage REAL NOT NULL DEFAULT 0 CHECK (percentage >= 0 AND percentage <= 1),
    device TEXT NOT NULL DEFAULT '',
    device_id TEXT NOT NULL DEFAULT '',
    synced_at INTEGER NOT NULL,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (user_id, document)
);

CREATE INDEX IF NOT EXISTS idx_kosync_progress_book ON kosync_progress(user_id, book_id);
