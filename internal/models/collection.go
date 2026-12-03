package models

import (
	"time"

	"novelhub/internal/dtos/response"
	"novelhub/internal/gen/sqlc"
	"novelhub/pkg/convert"
)

type CollectionEntity struct {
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

func (e *CollectionEntity) FromCreateRow(res sqlc.CreateCollectionRow) *CollectionEntity {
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

func (e *CollectionEntity) FromUpdateRow(res sqlc.UpdateCollectionRow) *CollectionEntity {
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

func (e *CollectionEntity) FromByIDsRow(res sqlc.GetCollectionsByIDsRow) *CollectionEntity {
	e.ID = res.ID
	e.UserID = res.UserID
	e.OwnerName = res.OwnerName
	e.Name = res.Name
	e.Description = res.Description.String
	e.Visibility = normalizeVisibility(res.Visibility)
	e.ShareHighlights = res.ShareHighlights != 0
	e.BookCount = res.BookCount
	e.MemberCount = res.MemberCount
	e.CreatedAt = res.CreatedAt
	e.UpdatedAt = res.UpdatedAt.Time
	return e
}

func normalizeVisibility(v string) string {
	switch v {
	case "shared", "public":
		return v
	default:
		return "private"
	}
}

func (e *CollectionEntity) ToResponse() *response.CollectionResponse {
	if e == nil {
		return nil
	}
	return &response.CollectionResponse{
		ID:              e.ID,
		UserID:          e.UserID,
		OwnerName:       e.OwnerName,
		Name:            e.Name,
		Description:     e.Description,
		Visibility:      normalizeVisibility(e.Visibility),
		ShareHighlights: e.ShareHighlights,
		BookCount:       e.BookCount,
		MemberCount:     e.MemberCount,
		AccessRole:      e.AccessRole,
		CreatedAt:       e.CreatedAt,
		UpdatedAt:       e.UpdatedAt,
	}
}

func CollectionEntitiesToResponse(entities []*CollectionEntity) []*response.CollectionResponse {
	out := make([]*response.CollectionResponse, 0, len(entities))
	for _, c := range entities {
		if c == nil {
			continue
		}
		out = append(out, c.ToResponse())
	}
	return out
}

type ClubMemberEntity struct {
	UserID      string
	Role        string
	Email       string
	DisplayName string
	AvatarURL   *string
	AddedAt     time.Time
}

func CollectionMembersToResponse(rows []sqlc.GetCollectionMembersRow) []*response.ClubMemberResponse {
	out := make([]*response.ClubMemberResponse, 0, len(rows))
	for _, r := range rows {
		out = append(out, &response.ClubMemberResponse{
			UserID:      r.UserID,
			Role:        r.Role,
			Email:       r.Email,
			DisplayName: r.DisplayName,
			AvatarURL:   convert.NullStringToStrPtr(r.AvatarUrl),
			AddedAt:     r.AddedAt.Time,
		})
	}
	return out
}

func ReadListMembersToResponse(rows []sqlc.GetReadListMembersRow) []*response.ClubMemberResponse {
	out := make([]*response.ClubMemberResponse, 0, len(rows))
	for _, r := range rows {
		out = append(out, &response.ClubMemberResponse{
			UserID:      r.UserID,
			Role:        r.Role,
			Email:       r.Email,
			DisplayName: r.DisplayName,
			AvatarURL:   convert.NullStringToStrPtr(r.AvatarUrl),
			AddedAt:     r.AddedAt.Time,
		})
	}
	return out
}
