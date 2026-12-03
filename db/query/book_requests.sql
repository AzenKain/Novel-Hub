-- name: CreateBookRequest :one
INSERT INTO book_requests (
    id, user_id, title, author, isbn, series, language, cover_url, description, source, external_id, note, status
) VALUES (
    ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?
) RETURNING id, user_id, title, author, isbn, series, language, cover_url, description, source, external_id, note, status, admin_note, fulfilled_book_id, reviewed_by, reviewed_at, created_at, updated_at;

-- name: GetBookRequestByID :one
SELECT br.id, br.user_id, COALESCE(u.full_name, u.email, '') AS user_name, COALESCE(u.email, '') AS user_email,
       br.title, br.author, br.isbn, br.series, br.language, br.cover_url, br.description, br.source, br.external_id,
       br.note, br.status, br.admin_note, br.fulfilled_book_id, br.reviewed_by, br.reviewed_at, br.created_at, br.updated_at,
       COALESCE(b.title, '') AS fulfilled_book_title
FROM book_requests br
LEFT JOIN users u ON u.id = br.user_id
LEFT JOIN books b ON b.id = br.fulfilled_book_id
WHERE br.id = ?
LIMIT 1;

-- name: ListBookRequestIDs :many
SELECT br.id
FROM book_requests br
WHERE (sqlc.narg('user_id') IS NULL OR br.user_id = CAST(sqlc.narg('user_id') AS TEXT))
  AND (sqlc.narg('status') IS NULL OR br.status = CAST(sqlc.narg('status') AS TEXT))
  AND (sqlc.narg('query') IS NULL OR (LOWER(br.title) LIKE '%' || LOWER(CAST(sqlc.narg('query') AS TEXT)) || '%' OR LOWER(COALESCE(br.author, '')) LIKE '%' || LOWER(CAST(sqlc.narg('query') AS TEXT)) || '%'))
ORDER BY br.created_at DESC, br.id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountBookRequests :one
SELECT COUNT(*) AS total
FROM book_requests br
WHERE (sqlc.narg('user_id') IS NULL OR br.user_id = CAST(sqlc.narg('user_id') AS TEXT))
  AND (sqlc.narg('status') IS NULL OR br.status = CAST(sqlc.narg('status') AS TEXT))
  AND (sqlc.narg('query') IS NULL OR (LOWER(br.title) LIKE '%' || LOWER(CAST(sqlc.narg('query') AS TEXT)) || '%' OR LOWER(COALESCE(br.author, '')) LIKE '%' || LOWER(CAST(sqlc.narg('query') AS TEXT)) || '%'));

-- name: GetBookRequestsByIDs :many
SELECT br.id, br.user_id, COALESCE(u.full_name, u.email, '') AS user_name, COALESCE(u.email, '') AS user_email,
       br.title, br.author, br.isbn, br.series, br.language, br.cover_url, br.description, br.source, br.external_id,
       br.note, br.status, br.admin_note, br.fulfilled_book_id, br.reviewed_by, br.reviewed_at, br.created_at, br.updated_at,
       COALESCE(b.title, '') AS fulfilled_book_title
FROM book_requests br
LEFT JOIN users u ON u.id = br.user_id
LEFT JOIN books b ON b.id = br.fulfilled_book_id
WHERE br.id IN (sqlc.slice('ids'))
ORDER BY br.created_at DESC, br.id DESC;

-- name: UpdateBookRequestStatus :one
UPDATE book_requests
SET status = ?, admin_note = ?, fulfilled_book_id = ?, reviewed_by = ?, reviewed_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
WHERE id = ?
RETURNING id, user_id, title, author, isbn, series, language, cover_url, description, source, external_id, note, status, admin_note, fulfilled_book_id, reviewed_by, reviewed_at, created_at, updated_at;

-- name: DeleteBookRequest :exec
DELETE FROM book_requests
WHERE id = ?;
