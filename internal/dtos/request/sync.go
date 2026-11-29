package request

import (
	"bytes"
	"strconv"

	"novelhub/pkg/jsonx"
)

type ProgressSyncDto struct {
	BookID          string   `json:"book_id" validate:"required"`
	ProgressPercent *float64 `json:"progress_percent"`
	LocationCfi     *string  `json:"location_cfi"`
	LocationType    *string  `json:"location_type"`
	ChapterTitle    *string  `json:"chapter_title"`
	ChapterIndex    *int64   `json:"chapter_index"`
	Timestamp       *int64   `json:"timestamp"`
	Device          *string  `json:"device"`
}

// FlexString accepts either a JSON string (XPointer/page) or a JSON number (PDF page number)
// from KOReader clients without rejecting numeric payloads.
type FlexString string

func (f *FlexString) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*f = ""
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := jsonx.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		*f = FlexString(s)
		return nil
	}
	if _, err := strconv.ParseFloat(string(trimmed), 64); err != nil {
		return err
	}
	*f = FlexString(trimmed)
	return nil
}

type KosyncPushProgressDto struct {
	Document   string         `json:"document"`
	Metadata   map[string]any `json:"metadata,omitempty"`
	Progress   FlexString     `json:"progress"`
	Percentage float64        `json:"percentage"`
	Timestamp  int64          `json:"timestamp"`
	Device     string         `json:"device"`
	DeviceID   string         `json:"device_id"`
}
