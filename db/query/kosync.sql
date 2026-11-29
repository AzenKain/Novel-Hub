-- name: UpsertKosyncCredential :one
INSERT INTO kosync_credentials (
    user_id, username, sync_key_encrypted, auth_key_md5
) VALUES (
    ?, ?, ?, ?
)
ON CONFLICT (user_id) DO UPDATE SET
    username = excluded.username,
    sync_key_encrypted = excluded.sync_key_encrypted,
    auth_key_md5 = excluded.auth_key_md5,
    created_at = CURRENT_TIMESTAMP,
    last_used_at = NULL
RETURNING user_id, username, sync_key_encrypted, auth_key_md5, created_at, last_used_at;

-- name: GetKosyncCredentialByUser :one
SELECT user_id, username, sync_key_encrypted, auth_key_md5, created_at, last_used_at
FROM kosync_credentials
WHERE user_id = ? LIMIT 1;

-- name: GetKosyncCredentialByUsername :one
SELECT user_id, username, sync_key_encrypted, auth_key_md5, created_at, last_used_at
FROM kosync_credentials
WHERE username = ? LIMIT 1;

-- name: TouchKosyncCredential :exec
UPDATE kosync_credentials
SET last_used_at = CURRENT_TIMESTAMP
WHERE user_id = ?;

-- name: DeleteKosyncCredential :exec
DELETE FROM kosync_credentials
WHERE user_id = ?;

-- name: UpsertKosyncProgress :one
INSERT INTO kosync_progress (
    user_id, document, book_id, progress, percentage, device, device_id, synced_at
) VALUES (
    ?, ?, ?, ?, ?, ?, ?, ?
)
ON CONFLICT (user_id, document) DO UPDATE SET
    book_id = COALESCE(excluded.book_id, kosync_progress.book_id),
    progress = excluded.progress,
    percentage = excluded.percentage,
    device = excluded.device,
    device_id = excluded.device_id,
    synced_at = excluded.synced_at,
    updated_at = CURRENT_TIMESTAMP
RETURNING user_id, document, book_id, progress, percentage, device, device_id, synced_at, updated_at;

-- name: GetKosyncProgress :one
SELECT user_id, document, book_id, progress, percentage, device, device_id, synced_at, updated_at
FROM kosync_progress
WHERE user_id = ? AND document = ?
LIMIT 1;
