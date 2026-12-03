package response

import "time"

type ReadAlongLinkResponse struct {
	ID                 string    `json:"id"`
	UserID             string    `json:"user_id"`
	EbookID            string    `json:"ebook_id"`
	EbookFileID        *string   `json:"ebook_file_id,omitempty"`
	AudiobookID        string    `json:"audiobook_id"`
	AudioFileID        *string   `json:"audio_file_id,omitempty"`
	EbookTitle         string    `json:"ebook_title"`
	EbookLibraryID     string    `json:"ebook_library_id"`
	EbookCoverURL      *string   `json:"ebook_cover_url,omitempty"`
	AudiobookTitle     string    `json:"audiobook_title"`
	AudiobookLibraryID string    `json:"audiobook_library_id"`
	AudiobookCoverURL  *string   `json:"audiobook_cover_url,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

type MediaOverlaySegmentResponse struct {
	ID           string  `json:"id,omitempty"`
	FragmentID   string  `json:"fragment_id"`
	AudioPath    string  `json:"audio_path"`
	AudioURL     string  `json:"audio_url"`
	ClipBeginSec float64 `json:"clip_begin_sec"`
	ClipEndSec   float64 `json:"clip_end_sec"`
}

type MediaOverlayResponse struct {
	SmilPath  string                        `json:"smil_path,omitempty"`
	AudioURL  string                        `json:"audio_url,omitempty"`
	Segments  []MediaOverlaySegmentResponse `json:"segments"`
	HasSmil   bool                          `json:"has_smil"`
}
