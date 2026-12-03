-- name: CreateHighlight :one
INSERT INTO highlights (
    id, user_id, book_id, chapter_id, text_content, start_index, end_index, color, note, cfi_range, is_shared
) VALUES (
    ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?
) RETURNING id, user_id, book_id, chapter_id, text_content, start_index, end_index, color, note, created_at, updated_at, cfi_range, is_shared;

-- name: GetHighlightsByIDs :many
SELECT id, user_id, book_id, chapter_id, text_content, start_index, end_index, color, note, created_at, updated_at, cfi_range, is_shared FROM highlights
WHERE id IN (sqlc.slice('ids'));

-- name: DeleteHighlight :exec
DELETE FROM highlights
WHERE id = ? AND user_id = ?;

-- name: UpdateHighlightNote :one
UPDATE highlights
SET note = ?, color = ?, is_shared = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND user_id = ?
RETURNING id, user_id, book_id, chapter_id, text_content, start_index, end_index, color, note, created_at, updated_at, cfi_range, is_shared;

-- name: GetHighlightsByChapter :many
SELECT id, user_id, book_id, chapter_id, text_content, start_index, end_index, color, note, created_at, updated_at, cfi_range, is_shared FROM highlights
WHERE user_id = ? AND chapter_id = ?
ORDER BY start_index ASC;

-- name: GetClubHighlightsByChapter :many
SELECT h.id, h.user_id, h.book_id, h.chapter_id, h.text_content, h.start_index, h.end_index, h.color, h.note, h.created_at, h.updated_at, h.cfi_range, h.is_shared,
       COALESCE(u.full_name, u.email, '') AS author_display_name, u.avatar_url AS author_avatar_url
FROM highlights h
JOIN users u ON u.id = h.user_id
WHERE h.book_id = sqlc.arg('book_id')
  AND h.chapter_id = sqlc.arg('chapter_id')
  AND h.is_shared = 1
  AND h.user_id != sqlc.arg('viewer_user_id')
  AND u.is_deleted = 0
  AND (
      EXISTS (
          SELECT 1 FROM collection_books cb
          JOIN collections c ON c.id = cb.collection_id
          WHERE cb.book_id = h.book_id AND c.share_highlights = 1
            AND (
                c.visibility = 'public'
                OR (
                    c.visibility = 'shared'
                    AND (c.user_id = sqlc.arg('viewer_user_id') OR EXISTS (SELECT 1 FROM collection_members cmv WHERE cmv.collection_id = c.id AND cmv.user_id = sqlc.arg('viewer_user_id')))
                    AND (c.user_id = h.user_id OR EXISTS (SELECT 1 FROM collection_members cma WHERE cma.collection_id = c.id AND cma.user_id = h.user_id))
                )
            )
      )
      OR EXISTS (
          SELECT 1 FROM read_list_books rlb
          JOIN read_lists rl ON rl.id = rlb.read_list_id
          WHERE rlb.book_id = h.book_id AND rl.share_highlights = 1
            AND (
                rl.visibility = 'public'
                OR (
                    rl.visibility = 'shared'
                    AND (rl.user_id = sqlc.arg('viewer_user_id') OR EXISTS (SELECT 1 FROM read_list_members rmv WHERE rmv.read_list_id = rl.id AND rmv.user_id = sqlc.arg('viewer_user_id')))
                    AND (rl.user_id = h.user_id OR EXISTS (SELECT 1 FROM read_list_members rma WHERE rma.read_list_id = rl.id AND rma.user_id = h.user_id))
                )
            )
      )
  )
ORDER BY h.start_index ASC
LIMIT 200;

-- name: GetClubHighlightsByBook :many
SELECT h.id, h.user_id, h.book_id, h.chapter_id, h.text_content, h.start_index, h.end_index, h.color, h.note, h.created_at, h.updated_at, h.cfi_range, h.is_shared,
       COALESCE(u.full_name, u.email, '') AS author_display_name, u.avatar_url AS author_avatar_url
FROM highlights h
JOIN users u ON u.id = h.user_id
WHERE h.book_id = sqlc.arg('book_id')
  AND h.is_shared = 1
  AND h.user_id != sqlc.arg('viewer_user_id')
  AND u.is_deleted = 0
  AND (
      EXISTS (
          SELECT 1 FROM collection_books cb
          JOIN collections c ON c.id = cb.collection_id
          WHERE cb.book_id = h.book_id AND c.share_highlights = 1
            AND (
                c.visibility = 'public'
                OR (
                    c.visibility = 'shared'
                    AND (c.user_id = sqlc.arg('viewer_user_id') OR EXISTS (SELECT 1 FROM collection_members cmv WHERE cmv.collection_id = c.id AND cmv.user_id = sqlc.arg('viewer_user_id')))
                    AND (c.user_id = h.user_id OR EXISTS (SELECT 1 FROM collection_members cma WHERE cma.collection_id = c.id AND cma.user_id = h.user_id))
                )
            )
      )
      OR EXISTS (
          SELECT 1 FROM read_list_books rlb
          JOIN read_lists rl ON rl.id = rlb.read_list_id
          WHERE rlb.book_id = h.book_id AND rl.share_highlights = 1
            AND (
                rl.visibility = 'public'
                OR (
                    rl.visibility = 'shared'
                    AND (rl.user_id = sqlc.arg('viewer_user_id') OR EXISTS (SELECT 1 FROM read_list_members rmv WHERE rmv.read_list_id = rl.id AND rmv.user_id = sqlc.arg('viewer_user_id')))
                    AND (rl.user_id = h.user_id OR EXISTS (SELECT 1 FROM read_list_members rma WHERE rma.read_list_id = rl.id AND rma.user_id = h.user_id))
                )
            )
      )
  )
ORDER BY h.created_at ASC
LIMIT 500;

-- name: GetHighlightsByBook :many
SELECT h.id, h.user_id, h.book_id, h.chapter_id, h.text_content, h.start_index, h.end_index, h.color, h.note, h.created_at, h.updated_at, h.cfi_range, h.is_shared,
       b.title AS book_title, COALESCE(a.name, '') AS author_name
FROM highlights h
JOIN books b ON b.id = h.book_id
LEFT JOIN authors a ON a.id = b.author_id
WHERE h.user_id = ? AND h.book_id = ?
ORDER BY h.created_at ASC;

-- name: GetHighlightBooksByIDs :many
SELECT h.id, h.user_id, h.book_id, h.chapter_id, h.text_content, h.start_index, h.end_index, h.color, h.note, h.created_at, h.updated_at, h.cfi_range, h.is_shared,
       b.title AS book_title, COALESCE(a.name, '') AS author_name
FROM highlights h
JOIN books b ON b.id = h.book_id
LEFT JOIN authors a ON a.id = b.author_id
WHERE h.id IN (sqlc.slice('ids'));
