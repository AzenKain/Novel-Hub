package ebookconv

import (
	"bytes"
	"encoding/base64"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	nethtml "golang.org/x/net/html"

	"novelhub/pkg/ebookparse"
)

type imageResolver struct {
	byPath map[string]int
	byBase map[string]int
}

func newImageResolver(images []Image) imageResolver {
	r := imageResolver{
		byPath: make(map[string]int, len(images)*2),
		byBase: make(map[string]int, len(images)*2),
	}
	for i, img := range images {
		if key := normAssetKey(img.Src); key != "" {
			if _, exists := r.byPath[key]; !exists {
				r.byPath[key] = i
			}
		}
		if b := base(img.Src); b != "" {
			if _, exists := r.byBase[b]; !exists {
				r.byBase[b] = i
			}
		}
		if b := base(img.Name); b != "" {
			if _, exists := r.byBase[b]; !exists {
				r.byBase[b] = i
			}
		}
	}
	return r
}

func (r imageResolver) resolve(chapterPath, rawRef string) (int, bool) {
	cleanRef := normAssetKey(rawRef)
	if chapterPath != "" && cleanRef != "" && !strings.HasPrefix(cleanRef, "images/") {
		dir := path.Dir(normAssetKey(chapterPath))
		if dir != "" && dir != "." {
			joined := path.Clean(dir + "/" + cleanRef)
			if idx, ok := r.byPath[strings.TrimPrefix(joined, "/")]; ok {
				return idx, true
			}
		}
	}
	if cleanRef != "" {
		if idx, ok := r.byPath[cleanRef]; ok {
			return idx, true
		}
	}
	if b := base(rawRef); b != "" {
		if idx, ok := r.byBase[b]; ok {
			return idx, true
		}
	}
	return 0, false
}

func imageLookup(images []Image) map[string]int {
	m := make(map[string]int, len(images)*2)
	for i, img := range images {
		if k := base(img.Src); k != "" {
			if _, exists := m[k]; !exists {
				m[k] = i
			}
		}
		if k := base(img.Name); k != "" {
			if _, exists := m[k]; !exists {
				m[k] = i
			}
		}
	}
	return m
}

func normAssetKey(src string) string {
	src = strings.SplitN(src, "?", 2)[0]
	src = strings.SplitN(src, "#", 2)[0]
	if decoded, err := url.PathUnescape(src); err == nil {
		src = decoded
	}
	src = strings.ReplaceAll(src, "\\", "/")
	src = strings.TrimSpace(src)
	if src == "" {
		return ""
	}
	cleaned := path.Clean("/" + src)
	return strings.ToLower(strings.TrimPrefix(cleaned, "/"))
}

func base(src string) string {
	src = strings.SplitN(src, "?", 2)[0]
	src = strings.SplitN(src, "#", 2)[0]
	if decoded, err := url.PathUnescape(src); err == nil {
		src = decoded
	}
	src = strings.ReplaceAll(src, "\\", "/")
	return strings.ToLower(filepath.Base(src))
}

func fileAttr(n *nethtml.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func splitAuthor(author string) (string, string) {
	author = strings.TrimSpace(author)
	if author == "" {
		return "", ""
	}
	parts := strings.Fields(author)
	if len(parts) == 1 {
		return "", parts[0]
	}
	return parts[0], strings.Join(parts[1:], " ")
}

func fallbackTitle(book *ebookparse.BookData) string {
	if strings.TrimSpace(book.Metadata.Title) != "" {
		return strings.TrimSpace(book.Metadata.Title)
	}
	for _, ch := range book.Chapters {
		if strings.TrimSpace(ch.Title) != "" {
			return strings.TrimSpace(ch.Title)
		}
	}
	return "Untitled"
}

func newID() string {
	return uuid.NewString()
}

func today() string {
	return time.Now().Format("2006-01-02")
}

func base64Encode(data []byte) string {
	return base64.StdEncoding.EncodeToString(data)
}

func detectImageExtBytes(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}):
		return ".jpg"
	case bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}):
		return ".png"
	case bytes.HasPrefix(data, []byte("GIF8")):
		return ".gif"
	case len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return ".webp"
	case bytes.HasPrefix(data, []byte("BM")):
		return ".bmp"
	case isSVGBytes(data):
		return ".svg"
	default:
		return ""
	}
}

func isSVGBytes(data []byte) bool {
	trimmed := bytes.TrimLeft(data, "\x00\t\r\n ")
	if len(trimmed) > 512 {
		trimmed = trimmed[:512]
	}
	lower := bytes.ToLower(trimmed)
	return bytes.HasPrefix(lower, []byte("<svg")) || (bytes.HasPrefix(lower, []byte("<?xml")) && bytes.Contains(lower, []byte("<svg")))
}

func imageExtForBytes(data []byte, src string) string {
	if ext := detectImageExtBytes(data); ext != "" {
		return ext
	}
	return imageExt(src)
}

func imageFilenameForBytes(data []byte, src string, idx int) string {
	return "img_" + strconv.Itoa(idx) + imageExtForBytes(data, src)
}

func mediaTypeForBytes(data []byte, hint string) string {
	if ext := detectImageExtBytes(data); ext != "" {
		return mediaType("file" + ext)
	}
	if hint != "" {
		return hint
	}
	if len(data) > 0 {
		return http.DetectContentType(data)
	}
	return "image/jpeg"
}

func isAudioSourceFormat(format string) bool {
	switch ebookparse.NormalizeFormat(format) {
	case "mp3", "m4a", "m4b", "flac", "ogg", "opus", "wav", "aac", "wma":
		return true
	default:
		return false
	}
}
