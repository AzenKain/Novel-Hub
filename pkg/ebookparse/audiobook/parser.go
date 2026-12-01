package audiobook

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/dhowden/tag"
	"novelhub/pkg/ebookparse"
	"novelhub/pkg/ebookparse/defaultcover"
	"novelhub/pkg/jsonx"
	"novelhub/pkg/waxflow"
	"novelhub/pkg/waxflow/container"
)

type AudiobookParser struct{}

func New() *AudiobookParser {
	return &AudiobookParser{}
}

func (p *AudiobookParser) ParseMetadata(filePath string) (*ebookparse.BookMetadata, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open file %s: %w", filePath, err)
	}
	defer file.Close()

	meta := &ebookparse.BookMetadata{}
	format := ebookparse.FormatFromPath(filePath)
	metaPayload := map[string]any{
		"format": format,
	}
	var audioCard defaultcover.AudioCardSpec
	audioCard.Format = format

	if m, err := tag.ReadFrom(file); err == nil && m != nil {
		meta.Title = strings.TrimSpace(m.Title())
		meta.Author = strings.TrimSpace(m.Artist())
		if meta.Author == "" {
			meta.Author = strings.TrimSpace(m.AlbumArtist())
		}
		meta.Series = strings.TrimSpace(m.Album())
		meta.Description = strings.TrimSpace(m.Comment())
		if y := m.Year(); y > 0 {
			meta.Date = strconv.Itoa(y)
		}
		if g := strings.TrimSpace(m.Genre()); g != "" {
			meta.Subjects = []string{g}
		}
		if raw := m.Raw(); raw != nil {
			for k, v := range raw {
				if strings.Contains(strings.ToLower(k), "asin") {
					if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
						metaPayload["asin"] = strings.TrimSpace(s)
						break
					}
				}
			}
		}
		if pic := m.Picture(); pic != nil && len(pic.Data) > 0 {
			meta.CoverData = pic.Data
			meta.CoverType = ebookparse.NormalizeImageMIME(pic.MIMEType, pic.Data)
		}
	}

	// Enrich tags, chapters, duration, and non-ID3 containers (WAV/OGG/AAC/M4B) via waxflow Probe.
	if _, seekErr := file.Seek(0, 0); seekErr == nil {
		if src, srcErr := container.FileSource(file); srcErr == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			info, pErr := waxflow.New().Probe(ctx, src, filepath.Ext(filePath), nil)
			cancel()
			if pErr == nil && info != nil {
				enrichFromWaxflow(meta, metaPayload, info.Container, info.Tags, info.Tracks, info.Chapters)
				fillAudioCardFromProbe(&audioCard, info.Tracks, info.Chapters)
			}
		}
	}

	if meta.Title == "" {
		meta.Title = ebookparse.TitleFromPath(filePath)
	}
	meta.MetadataJSON, _ = jsonx.MarshalString(metaPayload)

	merged := ebookparse.MergeMetadataSidecar(filePath, meta)
	audioCard.Title = merged.Title
	audioCard.Author = merged.Author
	audioCard.Series = merged.Series
	return withCoverFallback(merged, audioCard), nil
}

func enrichFromWaxflow(
	meta *ebookparse.BookMetadata,
	payload map[string]any,
	containerName string,
	tags map[string][]string,
	tracks []container.Track,
	chapters []container.Chapter,
) {
	firstTag := func(keys ...string) string {
		for _, k := range keys {
			if vals := tags[k]; len(vals) > 0 && strings.TrimSpace(vals[0]) != "" {
				return strings.TrimSpace(vals[0])
			}
		}
		return ""
	}

	if meta.Title == "" {
		meta.Title = firstTag("TITLE", "ALBUM")
	}
	if meta.Author == "" {
		meta.Author = firstTag("ARTIST", "ALBUM_ARTIST", "COMPOSER", "AUTHOR")
	}
	if meta.Series == "" {
		meta.Series = firstTag("SERIES", "ALBUM")
	}
	if meta.Publisher == "" {
		meta.Publisher = firstTag("PUBLISHER", "ORGANIZATION", "LABEL")
	}
	if meta.Language == "" {
		meta.Language = firstTag("LANGUAGE", "LANG")
	}
	if meta.Description == "" {
		meta.Description = firstTag("DESCRIPTION", "SYNOPSIS", "COMMENT", "SUBTITLE")
	}
	if meta.Date == "" {
		meta.Date = firstTag("DATE", "YEAR", "ORIGINALDATE")
	}
	if len(meta.Subjects) == 0 {
		if g := firstTag("GENRE"); g != "" {
			meta.Subjects = []string{g}
		}
	}
	if asin := firstTag("ASIN", "AUDIBLE_ASIN"); asin != "" {
		payload["asin"] = asin
	}
	if containerName != "" {
		payload["container"] = containerName
	}
	if len(tracks) > 0 {
		t := tracks[0]
		if t.Fmt.Rate > 0 {
			payload["sampleRate"] = t.Fmt.Rate
		}
		if t.Fmt.Channels > 0 {
			payload["channels"] = t.Fmt.Channels
		}
		if t.Samples > 0 && t.Fmt.Rate > 0 {
			payload["durationSeconds"] = float64(t.Samples) / float64(t.Fmt.Rate)
		}
		if t.Codec != "" {
			payload["codec"] = string(t.Codec)
		}
	}
	if len(chapters) > 0 {
		type chapterMeta struct {
			Title   string  `json:"title"`
			StartMs int64   `json:"startMs"`
			EndMs   int64   `json:"endMs"`
		}
		out := make([]chapterMeta, 0, len(chapters))
		for _, ch := range chapters {
			out = append(out, chapterMeta{
				Title:   ch.Title,
				StartMs: ch.Start.Milliseconds(),
				EndMs:   ch.End.Milliseconds(),
			})
		}
		payload["chapters"] = out
	}
}

func fillAudioCardFromProbe(card *defaultcover.AudioCardSpec, tracks []container.Track, chapters []container.Chapter) {
	if len(tracks) > 0 {
		t := tracks[0]
		card.SampleRate = t.Fmt.Rate
		card.Channels = t.Fmt.Channels
		if t.Samples > 0 && t.Fmt.Rate > 0 {
			card.DurationSeconds = float64(t.Samples) / float64(t.Fmt.Rate)
		}
		card.Codec = string(t.Codec)
	}
	if len(chapters) > 0 {
		card.Chapters = make([]defaultcover.AudioChapterPreview, 0, min(3, len(chapters)))
		for i, ch := range chapters {
			if i >= 3 {
				break
			}
			card.Chapters = append(card.Chapters, defaultcover.AudioChapterPreview{
				Title:   ch.Title,
				StartMs: ch.Start.Milliseconds(),
			})
		}
	}
}

func withCoverFallback(meta *ebookparse.BookMetadata, audioCard defaultcover.AudioCardSpec) *ebookparse.BookMetadata {
	if len(meta.CoverData) == 0 {
		meta.CoverData = defaultcover.RenderAudioCard(audioCard)
		meta.IsDefaultCover = true
		meta.CoverType = "image/svg+xml"
	}
	return meta
}

func (p *AudiobookParser) ParseSpine(filePath string) ([]ebookparse.ChapterData, error) {
	return []ebookparse.ChapterData{
		{
			Title:       "Audiobook",
			Content:     "Audiobook Content",
			ContentPath: ebookparse.RawFileContentPath,
			Index:       0,
		},
	}, nil
}

func (p *AudiobookParser) ParseBook(filePath string) (*ebookparse.BookData, error) {
	meta, err := p.ParseMetadata(filePath)
	if err != nil {
		return nil, err
	}
	spine, err := p.ParseSpine(filePath)
	if err != nil {
		return nil, err
	}
	return &ebookparse.BookData{
		Metadata: *meta,
		Chapters: spine,
	}, nil
}

func (p *AudiobookParser) GetChapterContent(filePath, contentPath string) (string, error) {
	return "", nil
}

func (p *AudiobookParser) GetAsset(filePath, assetPath string) ([]byte, error) {
	if assetPath == ebookparse.RawFileContentPath {
		return os.ReadFile(filePath)
	}
	return nil, os.ErrNotExist
}

func (p *AudiobookParser) ListImages(filePath string) ([]string, error) {
	return nil, nil
}

func (p *AudiobookParser) SaveOriginalMetadataAndFix(filePath string, meta *ebookparse.BookMetadata) error {
	return ebookparse.SaveMetadataSidecar(filePath, meta)
}
