-- Add shared visibility & club membership for collections/read_lists,
-- shared highlight support, multi-user book_requests wishlist, and
-- read-along eBook/audiobook pairing links.

ALTER TABLE collections ADD COLUMN description TEXT;
ALTER TABLE collections ADD COLUMN visibility TEXT NOT NULL DEFAULT 'private';
ALTER TABLE collections ADD COLUMN share_highlights INTEGER NOT NULL DEFAULT 0;

ALTER TABLE read_lists ADD COLUMN visibility TEXT NOT NULL DEFAULT 'private';
ALTER TABLE read_lists ADD COLUMN share_highlights INTEGER NOT NULL DEFAULT 0;

ALTER TABLE highlights ADD COLUMN is_shared INTEGER NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS idx_collections_visibility ON collections(visibility, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_read_lists_visibility ON read_lists(visibility, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_highlights_book_shared ON highlights(book_id, chapter_id, is_shared);

CREATE TABLE IF NOT EXISTS collection_members (
    collection_id TEXT NOT NULL,
    user_id TEXT NOT NULL,
    role TEXT NOT NULL DEFAULT 'member',
    added_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (collection_id, user_id),
    FOREIGN KEY (collection_id) REFERENCES collections(id) ON DELETE CASCADE,
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_collection_members_user ON collection_members(user_id);

CREATE TABLE IF NOT EXISTS read_list_members (
    read_list_id TEXT NOT NULL,
    user_id TEXT NOT NULL,
    role TEXT NOT NULL DEFAULT 'member',
    added_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (read_list_id, user_id),
    FOREIGN KEY (read_list_id) REFERENCES read_lists(id) ON DELETE CASCADE,
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_read_list_members_user ON read_list_members(user_id);

CREATE TABLE IF NOT EXISTS book_requests (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    title TEXT NOT NULL,
    author TEXT,
    isbn TEXT,
    series TEXT,
    language TEXT,
    cover_url TEXT,
    description TEXT,
    source TEXT,
    external_id TEXT,
    note TEXT,
    status TEXT NOT NULL DEFAULT 'pending',
    admin_note TEXT,
    fulfilled_book_id TEXT,
    reviewed_by TEXT,
    reviewed_at DATETIME,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    FOREIGN KEY (fulfilled_book_id) REFERENCES books(id) ON DELETE SET NULL,
    FOREIGN KEY (reviewed_by) REFERENCES users(id) ON DELETE SET NULL
);
CREATE INDEX IF NOT EXISTS idx_book_requests_user_created ON book_requests(user_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_book_requests_status_created ON book_requests(status, created_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS book_read_along_links (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    ebook_id TEXT NOT NULL,
    ebook_file_id TEXT,
    audiobook_id TEXT NOT NULL,
    audio_file_id TEXT,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (ebook_id, audiobook_id),
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    FOREIGN KEY (ebook_id) REFERENCES books(id) ON DELETE CASCADE,
    FOREIGN KEY (ebook_file_id) REFERENCES book_files(id) ON DELETE SET NULL,
    FOREIGN KEY (audiobook_id) REFERENCES books(id) ON DELETE CASCADE,
    FOREIGN KEY (audio_file_id) REFERENCES book_files(id) ON DELETE SET NULL
);
CREATE INDEX IF NOT EXISTS idx_read_along_ebook ON book_read_along_links(ebook_id);
CREATE INDEX IF NOT EXISTS idx_read_along_audiobook ON book_read_along_links(audiobook_id);

INSERT INTO permissions (key, description) VALUES
    ('book_request.create', 'Submit and manage own book wishlist requests'),
    ('book_request.manage', 'Approve, fulfill, or reject user book wishlist requests')
ON CONFLICT(key) DO UPDATE SET
    description = excluded.description;

INSERT INTO role_permissions (role_id, permission_key, effect, conditions_json)
SELECT r.id, p.key, 'allow', '{}'
FROM roles r
JOIN permissions p ON p.key IN ('book_request.create')
WHERE r.name = 'USER'
ON CONFLICT(role_id, permission_key) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_key, effect, conditions_json)
SELECT r.id, p.key, 'allow', '{}'
FROM roles r
JOIN permissions p ON p.key IN ('book_request.create', 'book_request.manage')
WHERE r.name = 'MOD'
ON CONFLICT(role_id, permission_key) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_key, effect, conditions_json)
SELECT r.id, p.key, 'allow', '{}'
FROM roles r
CROSS JOIN permissions p
WHERE r.name = 'ADMIN'
ON CONFLICT(role_id, permission_key) DO UPDATE SET
    effect = 'allow',
    conditions_json = '{}';
