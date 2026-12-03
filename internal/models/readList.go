package models

import (
	"time"

	"novelhub/internal/dtos/response"
	"novelhub/internal/gen/sqlc"
)

type ReadListEntity struct {
	ID              string    `json:"id"`
	UserID          string    `json:"user_id"`
	OwnerName       string    `json:"owner_name,omitempty"`
	Name            string    `json:"name"`
	Description     string    `json:"description"`
	Visibility      string    `json:"visibility"`
	ShareHighlights bool      `json:"share_highlights"`
	BookCount       int64     `json:"book_count,omitempty"`
	MemberCount     int64     `json:"member_count,omitempty"`
	AccessRole      string    `json:"access_role,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func (e *ReadListEntity) FromCreateRow(res sqlc.CreateReadListRow) *ReadListEntity {
	e.ID = res.ID
	e.UserID = res.UserID
	e.Name = res.Name
	e.Description = res.Description.String
	e.Visibility = normalizeVisibility(res.Visibility)
	e.ShareHighlights = res.ShareHighlights != 0
	e.CreatedAt = res.CreatedAt
	e.UpdatedAt = res.UpdatedAt.Time
	return e
}

func (e *ReadListEntity) FromUpdateRow(res sqlc.UpdateReadListRow) *ReadListEntity {
	e.ID = res.ID
	e.UserID = res.UserID
	e.Name = res.Name
	e.Description = res.Description.String
	e.Visibility = normalizeVisibility(res.Visibility)
	e.ShareHighlights = res.ShareHighlights != 0
	e.CreatedAt = res.CreatedAt
	e.UpdatedAt = res.UpdatedAt.Time
	return e
}

func (e *ReadListEntity) FromByIDsRow(res sqlc.GetReadListsByIDsRow) *ReadListEntity {
	e.ID = res.ID
	e.UserID = res.UserID
	e.OwnerName = res.OwnerName
	e.Name = res.Name
	e.Description = res.Description.String
	e.Visibility = normalizeVisibility(res.Visibility)
	e.ShareHighlights = res.ShareHighlights != 0
	e.MemberCount = res.MemberCount
	e.CreatedAt = res.CreatedAt
	e.UpdatedAt = res.UpdatedAt.Time
	return e
}

func (e *ReadListEntity) ToResponse(bookCount int64) *response.ReadListResponse {
	if e == nil {
		return nil
	}
	count := bookCount
	if count == 0 && e.BookCount > 0 {
		count = e.BookCount
	}
	return &response.ReadListResponse{
		ID:              e.ID,
		UserID:          e.UserID,
		OwnerName:       e.OwnerName,
		Name:            e.Name,
		Description:     e.Description,
		Visibility:      normalizeVisibility(e.Visibility),
		ShareHighlights: e.ShareHighlights,
		BookCount:       count,
		MemberCount:     e.MemberCount,
		AccessRole:      e.AccessRole,
		CreatedAt:       e.CreatedAt,
		UpdatedAt:       e.UpdatedAt,
	}
}

func ReadListEntitiesToResponse(entities []*ReadListEntity, counts map[string]int64) []*response.ReadListResponse {
	out := make([]*response.ReadListResponse, 0, len(entities))
	for _, rl := range entities {
		if rl == nil {
			continue
		}
		var count int64
		if counts != nil {
			count = counts[rl.ID]
		}
		if count == 0 {
			count = rl.BookCount
		}
		out = append(out, rl.ToResponse(count))
	}
	return out
}
