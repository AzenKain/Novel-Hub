-- name: CreateReadList :one
INSERT INTO read_lists (
    id, user_id, name, description, visibility, share_highlights
) VALUES (
    ?, ?, ?, ?, ?, ?
)
RETURNING id, user_id, name, description, visibility, share_highlights, created_at, updated_at;

-- name: GetUserReadListIDs :many
SELECT rl.id FROM read_lists rl
WHERE (
    rl.user_id = sqlc.arg('user_id')
    OR EXISTS (SELECT 1 FROM read_list_members rm WHERE rm.read_list_id = rl.id AND rm.user_id = sqlc.arg('user_id'))
    OR (sqlc.arg('include_public') = 1 AND rl.visibility = 'public')
) AND
    (rl.created_at <= COALESCE(CAST(sqlc.narg('cursor_created_at') AS TEXT), '9999-12-31 23:59:59')
     AND (sqlc.narg('cursor_created_at') IS NULL OR rl.created_at < CAST(sqlc.narg('cursor_created_at') AS TEXT) OR rl.id < sqlc.narg('cursor_id')))
ORDER BY rl.created_at DESC, rl.id DESC
LIMIT sqlc.arg('limit');

-- name: GetReadListsByIDs :many
SELECT rl.id, rl.user_id, COALESCE(u.full_name, u.email, '') AS owner_name, rl.name, rl.description, rl.visibility, rl.share_highlights, rl.created_at, rl.updated_at,
       (SELECT COUNT(*) FROM read_list_members rm WHERE rm.read_list_id = rl.id) AS member_count
FROM read_lists rl
LEFT JOIN users u ON u.id = rl.user_id
WHERE rl.id IN (sqlc.slice('ids'));

-- name: ReadListOwnedByUser :one
SELECT EXISTS(
    SELECT 1 FROM read_lists
    WHERE id = ? AND user_id = ?
);

-- name: GetReadListAccessRole :one
SELECT COALESCE(
    CASE
        WHEN rl.user_id = sqlc.arg('user_id') THEN 'owner'
        ELSE (SELECT rm.role FROM read_list_members rm WHERE rm.read_list_id = rl.id AND rm.user_id = sqlc.arg('user_id') LIMIT 1)
    END,
    CASE WHEN rl.visibility = 'public' THEN 'viewer' ELSE '' END
) AS access_role
FROM read_lists rl
WHERE rl.id = sqlc.arg('read_list_id')
LIMIT 1;

-- name: UpdateReadList :one
UPDATE read_lists
SET name = ?, description = ?, visibility = ?, share_highlights = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND user_id = ?
RETURNING id, user_id, name, description, visibility, share_highlights, created_at, updated_at;

-- name: DeleteReadList :exec
DELETE FROM read_lists
WHERE id = ? AND user_id = ?;

-- name: UpsertReadListMember :exec
INSERT INTO read_list_members (read_list_id, user_id, role)
VALUES (?, ?, ?)
ON CONFLICT(read_list_id, user_id) DO UPDATE SET role = excluded.role;

-- name: RemoveReadListMember :exec
DELETE FROM read_list_members
WHERE read_list_id = ? AND user_id = ?;

-- name: GetReadListMembers :many
SELECT rm.read_list_id, rm.user_id, rm.role, rm.added_at, u.email, COALESCE(u.full_name, u.email) AS display_name, u.avatar_url
FROM read_list_members rm
JOIN users u ON u.id = rm.user_id
WHERE rm.read_list_id = ? AND u.is_deleted = 0
ORDER BY rm.added_at ASC;

-- name: GetReadListBookIDs :many
SELECT book_id FROM read_list_books
WHERE read_list_id = ?
ORDER BY position ASC;

-- name: CountBooksInReadLists :many
SELECT read_list_id, COUNT(*) AS book_count
FROM read_list_books
WHERE read_list_id IN (SELECT value FROM json_each(sqlc.arg('read_list_ids')))
GROUP BY read_list_id;

-- name: AppendBookToReadList :exec
INSERT INTO read_list_books (
    read_list_id, book_id, position
) VALUES (
    sqlc.arg('read_list_id'),
    sqlc.arg('book_id'),
    COALESCE((SELECT MAX(position) + 1 FROM read_list_books WHERE read_list_id = sqlc.arg('read_list_id')), 0)
) ON CONFLICT DO NOTHING;

-- name: RemoveBookFromReadList :exec
DELETE FROM read_list_books
WHERE read_list_id = ? AND book_id = ?;

-- name: SetReadListBookPosition :exec
UPDATE read_list_books
SET position = sqlc.arg('position')
WHERE read_list_id = sqlc.arg('read_list_id') AND book_id = sqlc.arg('book_id');

-- name: GetNextInReadList :one
SELECT rlb.book_id, rlb.position
FROM read_list_books rlb
JOIN books b ON b.id = rlb.book_id
WHERE rlb.read_list_id = sqlc.arg('read_list_id')
  AND b.status != 'archived'
  AND rlb.position > (
      SELECT prev.position FROM read_list_books prev
      WHERE prev.read_list_id = sqlc.arg('read_list_id') AND prev.book_id = sqlc.arg('after_book_id')
  )
ORDER BY rlb.position ASC
LIMIT 1;

-- name: GetFirstInReadList :one
SELECT rlb.book_id, rlb.position
FROM read_list_books rlb
JOIN books b ON b.id = rlb.book_id
WHERE rlb.read_list_id = sqlc.arg('read_list_id')
  AND b.status != 'archived'
ORDER BY rlb.position ASC
LIMIT 1;

-- name: MatchBooksBySeriesNames :many
SELECT LOWER(s.name) AS series_key, bs.series_index, bs.book_id
FROM book_series bs
JOIN series s ON s.id = bs.series_id
JOIN books b ON b.id = bs.book_id
WHERE LOWER(s.name) IN (SELECT value FROM json_each(sqlc.arg('series_keys')))
  AND b.status != 'archived';
