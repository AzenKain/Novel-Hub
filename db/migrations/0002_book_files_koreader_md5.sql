-- Repair columns and indexes that were added to baseline schema files before v1.0 lock.
-- +ensure-column book_files koreader_md5 TEXT
CREATE INDEX IF NOT EXISTS idx_book_files_koreader_md5 ON book_files(koreader_md5);
CREATE INDEX IF NOT EXISTS idx_books_updated_at ON books(updated_at DESC, id DESC);
