-- name: UpsertReadAlongLink :one
INSERT INTO book_read_along_links (
    id, user_id, ebook_id, ebook_file_id, audiobook_id, audio_file_id
) VALUES (
    ?, ?, ?, ?, ?, ?
)
ON CONFLICT(ebook_id, audiobook_id) DO UPDATE SET
    ebook_file_id = excluded.ebook_file_id,
    audio_file_id = excluded.audio_file_id,
    updated_at = CURRENT_TIMESTAMP
RETURNING id, user_id, ebook_id, ebook_file_id, audiobook_id, audio_file_id, created_at, updated_at;

-- name: ListReadAlongLinksByBook :many
SELECT l.id, l.user_id, l.ebook_id, l.ebook_file_id, l.audiobook_id, l.audio_file_id, l.created_at, l.updated_at,
       eb.title AS ebook_title, eb.library_id AS ebook_library_id, eb.cover_url AS ebook_cover_url,
       ab.title AS audiobook_title, ab.library_id AS audiobook_library_id, ab.cover_url AS audiobook_cover_url
FROM book_read_along_links l
JOIN books eb ON eb.id = l.ebook_id
JOIN books ab ON ab.id = l.audiobook_id
WHERE l.ebook_id = sqlc.arg('book_id') OR l.audiobook_id = sqlc.arg('book_id')
ORDER BY l.updated_at DESC, l.id DESC;

-- name: GetReadAlongLinkByID :one
SELECT id, user_id, ebook_id, ebook_file_id, audiobook_id, audio_file_id, created_at, updated_at
FROM book_read_along_links
WHERE id = ?
LIMIT 1;

-- name: DeleteReadAlongLink :exec
DELETE FROM book_read_along_links
WHERE id = ?;
