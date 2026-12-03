package request

type UpsertReadAlongDto struct {
	PartnerBookID string  `json:"partner_book_id" validate:"required,min=1,max=64"`
	PartnerRole   string  `json:"partner_role" validate:"omitempty,oneof=audiobook ebook"`
	EbookFileID   *string `json:"ebook_file_id" validate:"omitempty,max=64"`
	AudioFileID   *string `json:"audio_file_id" validate:"omitempty,max=64"`
}
