package models

import (
	"time"

	"novelhub/internal/dtos/response"
	"novelhub/internal/gen/sqlc"
	"novelhub/pkg/convert"
)

type ReadAlongLinkEntity struct {
	ID                 string
	UserID             string
	EbookID            string
	EbookFileID        *string
	AudiobookID        string
	AudioFileID        *string
	EbookTitle         string
	EbookLibraryID     string
	EbookCoverURL      *string
	AudiobookTitle     string
	AudiobookLibraryID string
	AudiobookCoverURL  *string
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

func (e *ReadAlongLinkEntity) FromRow(r sqlc.ListReadAlongLinksByBookRow) *ReadAlongLinkEntity {
	e.ID = r.ID
	e.UserID = r.UserID
	e.EbookID = r.EbookID
	e.EbookFileID = convert.NullStringToStrPtr(r.EbookFileID)
	e.AudiobookID = r.AudiobookID
	e.AudioFileID = convert.NullStringToStrPtr(r.AudioFileID)
	e.EbookTitle = r.EbookTitle
	e.EbookLibraryID = r.EbookLibraryID
	e.EbookCoverURL = convert.NullStringToStrPtr(r.EbookCoverUrl)
	e.AudiobookTitle = r.AudiobookTitle
	e.AudiobookLibraryID = r.AudiobookLibraryID
	e.AudiobookCoverURL = convert.NullStringToStrPtr(r.AudiobookCoverUrl)
	if r.CreatedAt.Valid {
		e.CreatedAt = r.CreatedAt.Time
	}
	if r.UpdatedAt.Valid {
		e.UpdatedAt = r.UpdatedAt.Time
	}
	return e
}

func (e *ReadAlongLinkEntity) FromSqlc(r sqlc.BookReadAlongLink) *ReadAlongLinkEntity {
	e.ID = r.ID
	e.UserID = r.UserID
	e.EbookID = r.EbookID
	e.EbookFileID = convert.NullStringToStrPtr(r.EbookFileID)
	e.AudiobookID = r.AudiobookID
	e.AudioFileID = convert.NullStringToStrPtr(r.AudioFileID)
	if r.CreatedAt.Valid {
		e.CreatedAt = r.CreatedAt.Time
	}
	if r.UpdatedAt.Valid {
		e.UpdatedAt = r.UpdatedAt.Time
	}
	return e
}

func (e *ReadAlongLinkEntity) ToResponse() *response.ReadAlongLinkResponse {
	return &response.ReadAlongLinkResponse{
		ID:                 e.ID,
		UserID:             e.UserID,
		EbookID:            e.EbookID,
		EbookFileID:        e.EbookFileID,
		AudiobookID:        e.AudiobookID,
		AudioFileID:        e.AudioFileID,
		EbookTitle:         e.EbookTitle,
		EbookLibraryID:     e.EbookLibraryID,
		EbookCoverURL:      e.EbookCoverURL,
		AudiobookTitle:     e.AudiobookTitle,
		AudiobookLibraryID: e.AudiobookLibraryID,
		AudiobookCoverURL:  e.AudiobookCoverURL,
		CreatedAt:          e.CreatedAt,
		UpdatedAt:          e.UpdatedAt,
	}
}
