package ebookconv

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"strings"

	"novelhub/pkg/ebookparse"
)

// SupportedTargets lists the output formats the pure-Go converters can write.
var SupportedTargets = []string{"epub", "fb2", "txt", "docx", "cbz", "kepub.epub", "mobi", "azw", "pdf"}

// Image is one embedded asset carried from the source into a target format.
type Image struct {
	Src     string
	Name    string
	Data    []byte
	IsCover bool
	Digest  [32]byte
}

// Convert parses `path` via the registry and writes it as `target`.
func Convert(reg ebookparse.Registry, format string, path string, target string) ([]byte, error) {
	var buf bytes.Buffer
	if err := ConvertToWriter(context.Background(), reg, format, path, target, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ConvertToWriter parses `path` via the registry and streams the converted `target` into `w`.
func ConvertToWriter(ctx context.Context, reg ebookparse.Registry, format string, path string, target string, w io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if w == nil {
		return fmt.Errorf("output writer is nil")
	}
	target = ebookparse.NormalizeFormat(target)
	if !IsTargetSupported(target) {
		return fmt.Errorf("target format %q is not supported (supported: %s)", target, strings.Join(SupportedTargets, ", "))
	}
	if reg == nil {
		return fmt.Errorf("parser registry is not configured")
	}
	srcFormat := ebookparse.NormalizeFormat(format)
	if srcFormat == "" {
		srcFormat = ebookparse.FormatFromPath(path)
	}
	if isAudioSourceFormat(srcFormat) {
		return fmt.Errorf("source format %q is an audio format and cannot be converted to %q", srcFormat, target)
	}
	parser, err := reg.Parser(format, path)
	if err != nil {
		return err
	}
	if srcFormat == target {
		return fmt.Errorf("source and target format are the same (%q)", target)
	}
	book, err := parser.ParseBook(path)
	if err != nil {
		return fmt.Errorf("parse %s: %w", format, err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	images := collectImages(ctx, parser, path, book.Metadata)
	if err := ctx.Err(); err != nil {
		return err
	}
	switch target {
	case "epub":
		return writeEPUBWithKoboToWriter(book, images, false, w)
	case "fb2":
		return writeFB2ToWriter(book, images, w)
	case "txt":
		return writeTXTToWriter(book, w)
	case "docx":
		return writeDOCXToWriter(book, images, w)
	case "cbz":
		return writeCBZToWriter(book, images, w)
	case "kepub.epub":
		return writeEPUBWithKoboToWriter(book, images, true, w)
	case "mobi", "azw":
		return writeMOBIToWriter(book, images, w)
	case "pdf":
		return writePDFToWriter(book, images, w)
	}
	return fmt.Errorf("target format %q is not supported", target)
}

func IsTargetSupported(target string) bool {
	norm := ebookparse.NormalizeFormat(target)
	for _, t := range SupportedTargets {
		if t == norm {
			return true
		}
	}
	return false
}

// IsSourceConvertible reports whether the given format can be converted into a document/ebook target.
func IsSourceConvertible(format string) bool {
	norm := ebookparse.NormalizeFormat(format)
	if norm == "" {
		return false
	}
	return !isAudioSourceFormat(norm)
}

func collectImages(ctx context.Context, parser ebookparse.Parser, path string, meta ebookparse.BookMetadata) []Image {
	names, _ := parser.ListImages(path)
	seen := make(map[string]bool, len(names))
	unique := make([]string, 0, len(names))
	for _, src := range names {
		key := normAssetKey(src)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		unique = append(unique, src)
	}
	var preloaded map[string][]byte
	if batch, ok := parser.(ebookparse.BatchAssetExtractor); ok && len(unique) > 1 && ctx.Err() == nil {
		if m, err := batch.GetAssets(path, unique); err == nil {
			preloaded = m
		}
	}
	out := make([]Image, 0, len(unique)+1)
	for _, src := range unique {
		if ctx.Err() != nil {
			break
		}
		var data []byte
		if preloaded != nil {
			data = preloaded[src]
		}
		if len(data) == 0 {
			var err error
			data, err = parser.GetAsset(path, src)
			if err != nil || len(data) == 0 {
				continue
			}
		}
		sum := sha256.Sum256(data)
		out = append(out, Image{
			Src:    src,
			Name:   imageFilenameForBytes(data, src, len(out)+1),
			Data:   data,
			Digest: sum,
		})
	}
	if len(meta.CoverData) > 0 && !meta.IsDefaultCover {
		coverSum := sha256.Sum256(meta.CoverData)
		matched := false
		for i := range out {
			if out[i].Digest == coverSum {
				out[i].IsCover = true
				matched = true
				break
			}
		}
		if !matched {
			ext := imageExtForBytes(meta.CoverData, coverNameHint(meta.CoverType))
			src := "cover" + ext
			out = append(out, Image{
				Src:     src,
				Name:    imageFilenameForBytes(meta.CoverData, src, len(out)+1),
				Data:    meta.CoverData,
				IsCover: true,
				Digest:  coverSum,
			})
		}
	}
	return out
}

func coverNameHint(coverType string) string {
	switch strings.ToLower(strings.TrimSpace(coverType)) {
	case "image/png":
		return "cover.png"
	case "image/gif":
		return "cover.gif"
	case "image/webp":
		return "cover.webp"
	case "image/svg+xml":
		return "cover.svg"
	case "image/bmp":
		return "cover.bmp"
	default:
		return "cover.jpg"
	}
}
