package models

import (
	"time"

	"novelhub/internal/dtos/response"
	"novelhub/internal/gen/sqlc"
	"novelhub/pkg/convert"
)

type BookRequestEntity struct {
	ID                 string
	UserID             string
	UserName           string
	UserEmail          string
	Title              string
	Author             *string
	ISBN               *string
	Series             *string
	Language           *string
	CoverURL           *string
	Description        *string
	Source             *string
	ExternalID         *string
	Note               *string
	Status             string
	AdminNote          *string
	FulfilledBookID    *string
	FulfilledBookTitle string
	ReviewedBy         *string
	ReviewedAt         *time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

func (e *BookRequestEntity) FromSqlc(r sqlc.BookRequest) *BookRequestEntity {
	e.ID = r.ID
	e.UserID = r.UserID
	e.Title = r.Title
	e.Author = convert.NullStringToStrPtr(r.Author)
	e.ISBN = convert.NullStringToStrPtr(r.Isbn)
	e.Series = convert.NullStringToStrPtr(r.Series)
	e.Language = convert.NullStringToStrPtr(r.Language)
	e.CoverURL = convert.NullStringToStrPtr(r.CoverUrl)
	e.Description = convert.NullStringToStrPtr(r.Description)
	e.Source = convert.NullStringToStrPtr(r.Source)
	e.ExternalID = convert.NullStringToStrPtr(r.ExternalID)
	e.Note = convert.NullStringToStrPtr(r.Note)
	e.Status = r.Status
	e.AdminNote = convert.NullStringToStrPtr(r.AdminNote)
	e.FulfilledBookID = convert.NullStringToStrPtr(r.FulfilledBookID)
	e.ReviewedBy = convert.NullStringToStrPtr(r.ReviewedBy)
	if r.ReviewedAt.Valid {
		t := r.ReviewedAt.Time
		e.ReviewedAt = &t
	}
	if r.CreatedAt.Valid {
		e.CreatedAt = r.CreatedAt.Time
	}
	if r.UpdatedAt.Valid {
		e.UpdatedAt = r.UpdatedAt.Time
	}
	return e
}

func (e *BookRequestEntity) FromGetRow(r sqlc.GetBookRequestByIDRow) *BookRequestEntity {
	e.ID = r.ID
	e.UserID = r.UserID
	e.UserName = r.UserName
	e.UserEmail = r.UserEmail
	e.Title = r.Title
	e.Author = convert.NullStringToStrPtr(r.Author)
	e.ISBN = convert.NullStringToStrPtr(r.Isbn)
	e.Series = convert.NullStringToStrPtr(r.Series)
	e.Language = convert.NullStringToStrPtr(r.Language)
	e.CoverURL = convert.NullStringToStrPtr(r.CoverUrl)
	e.Description = convert.NullStringToStrPtr(r.Description)
	e.Source = convert.NullStringToStrPtr(r.Source)
	e.ExternalID = convert.NullStringToStrPtr(r.ExternalID)
	e.Note = convert.NullStringToStrPtr(r.Note)
	e.Status = r.Status
	e.AdminNote = convert.NullStringToStrPtr(r.AdminNote)
	e.FulfilledBookID = convert.NullStringToStrPtr(r.FulfilledBookID)
	e.FulfilledBookTitle = r.FulfilledBookTitle
	e.ReviewedBy = convert.NullStringToStrPtr(r.ReviewedBy)
	if r.ReviewedAt.Valid {
		t := r.ReviewedAt.Time
		e.ReviewedAt = &t
	}
	if r.CreatedAt.Valid {
		e.CreatedAt = r.CreatedAt.Time
	}
	if r.UpdatedAt.Valid {
		e.UpdatedAt = r.UpdatedAt.Time
	}
	return e
}

func (e *BookRequestEntity) FromListRow(r sqlc.GetBookRequestsByIDsRow) *BookRequestEntity {
	return e.FromGetRow(sqlc.GetBookRequestByIDRow(r))
}

func (e *BookRequestEntity) ToResponse() *response.BookRequestResponse {
	return &response.BookRequestResponse{
		ID:                 e.ID,
		UserID:             e.UserID,
		UserName:           e.UserName,
		UserEmail:          e.UserEmail,
		Title:              e.Title,
		Author:             e.Author,
		ISBN:               e.ISBN,
		Series:             e.Series,
		Language:           e.Language,
		CoverURL:           e.CoverURL,
		Description:        e.Description,
		Source:             e.Source,
		ExternalID:         e.ExternalID,
		Note:               e.Note,
		Status:             e.Status,
		AdminNote:          e.AdminNote,
		FulfilledBookID:    e.FulfilledBookID,
		FulfilledBookTitle: e.FulfilledBookTitle,
		ReviewedBy:         e.ReviewedBy,
		ReviewedAt:         e.ReviewedAt,
		CreatedAt:          e.CreatedAt,
		UpdatedAt:          e.UpdatedAt,
	}
}
