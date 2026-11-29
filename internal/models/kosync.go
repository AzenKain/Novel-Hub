package models

import (
	"time"

	"novelhub/internal/gen/sqlc"
	"novelhub/pkg/convert"
)

// KosyncCredentialEntity stores per-user revocable KOSync credentials.
type KosyncCredentialEntity struct {
	UserID           string
	Username         string
	SyncKeyEncrypted string
	AuthKeyMD5       string
	CreatedAt        time.Time
	LastUsedAt       *time.Time
}

func (e *KosyncCredentialEntity) FromSqlc(row sqlc.KosyncCredential) *KosyncCredentialEntity {
	e.UserID = row.UserID
	e.Username = row.Username
	e.SyncKeyEncrypted = row.SyncKeyEncrypted
	e.AuthKeyMD5 = row.AuthKeyMd5
	e.CreatedAt = row.CreatedAt
	if row.LastUsedAt.Valid {
		t := row.LastUsedAt.Time
		e.LastUsedAt = &t
	}
	return e
}

// KosyncProgressEntity stores the latest KOReader sync state for a (user, document).
type KosyncProgressEntity struct {
	UserID     string
	Document   string
	BookID     *string
	Progress   string
	Percentage float64
	Device     string
	DeviceID   string
	SyncedAt   int64
	UpdatedAt  time.Time
}

func (e *KosyncProgressEntity) FromSqlc(row sqlc.KosyncProgress) *KosyncProgressEntity {
	e.UserID = row.UserID
	e.Document = row.Document
	e.BookID = convert.NullStringToStrPtr(row.BookID)
	e.Progress = row.Progress
	e.Percentage = row.Percentage
	e.Device = row.Device
	e.DeviceID = row.DeviceID
	e.SyncedAt = row.SyncedAt
	e.UpdatedAt = row.UpdatedAt
	return e
}
