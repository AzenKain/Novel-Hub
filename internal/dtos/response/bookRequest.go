package response

import "time"

type BookRequestResponse struct {
	ID                 string     `json:"id"`
	UserID             string     `json:"user_id"`
	UserName           string     `json:"user_name,omitempty"`
	UserEmail          string     `json:"user_email,omitempty"`
	Title              string     `json:"title"`
	Author             *string    `json:"author,omitempty"`
	ISBN               *string    `json:"isbn,omitempty"`
	Series             *string    `json:"series,omitempty"`
	Language           *string    `json:"language,omitempty"`
	CoverURL           *string    `json:"cover_url,omitempty"`
	Description        *string    `json:"description,omitempty"`
	Source             *string    `json:"source,omitempty"`
	ExternalID         *string    `json:"external_id,omitempty"`
	Note               *string    `json:"note,omitempty"`
	Status             string     `json:"status"`
	AdminNote          *string    `json:"admin_note,omitempty"`
	FulfilledBookID    *string    `json:"fulfilled_book_id,omitempty"`
	FulfilledBookTitle string     `json:"fulfilled_book_title,omitempty"`
	ReviewedBy         *string    `json:"reviewed_by,omitempty"`
	ReviewedAt         *time.Time `json:"reviewed_at,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}
