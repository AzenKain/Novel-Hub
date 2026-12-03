package request

type CreateBookRequestDto struct {
	Title       string  `json:"title" validate:"required,min=1,max=255"`
	Author      *string `json:"author" validate:"omitempty,max=255"`
	ISBN        *string `json:"isbn" validate:"omitempty,max=64"`
	Series      *string `json:"series" validate:"omitempty,max=255"`
	Language    *string `json:"language" validate:"omitempty,max=32"`
	CoverURL    *string `json:"cover_url" validate:"omitempty,max=1024"`
	Description *string `json:"description" validate:"omitempty,max=4000"`
	Source      *string `json:"source" validate:"omitempty,max=64"`
	ExternalID  *string `json:"external_id" validate:"omitempty,max=255"`
	Note        *string `json:"note" validate:"omitempty,max=2000"`
}

type UpdateBookRequestStatusDto struct {
	Status          string  `json:"status" validate:"required,oneof=pending approved fulfilled rejected"`
	AdminNote       *string `json:"admin_note" validate:"omitempty,max=2000"`
	FulfilledBookID *string `json:"fulfilled_book_id" validate:"omitempty,max=64"`
}

type ListBookRequestsQuery struct {
	Scope  string `query:"scope" validate:"omitempty,oneof=mine all"`
	Status string `query:"status" validate:"omitempty,oneof=pending approved fulfilled rejected"`
	Query  string `query:"q" validate:"omitempty,max=200"`
	Limit  int    `query:"limit" validate:"omitempty,min=1,max=100"`
	Offset int    `query:"offset" validate:"omitempty,min=0"`
}
