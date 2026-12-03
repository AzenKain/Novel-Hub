package services

import (
	"bytes"
	"context"
	"html"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"novelhub/internal/dtos/response"
	"novelhub/pkg/apperrors"
	"novelhub/pkg/cache"
	"novelhub/pkg/config"
	"novelhub/pkg/constants"
	"novelhub/pkg/deckdoc"
	"novelhub/pkg/ebookparse"
	"novelhub/pkg/ebookparse/archivebook"
	"novelhub/pkg/ebookparse/epub"
	"novelhub/pkg/griddoc"
	"novelhub/pkg/jsonx"
	"novelhub/pkg/worddoc"

	nethtml "golang.org/x/net/html"
)

func (s *bookService) GetPresentationDeck(ctx context.Context, bookID string, fileID string) (*response.DeckDocumentResponse, error) {
	file, err := s.GetBookFile(ctx, bookID, fileID)
	if err != nil {
		return nil, err
	}

	deckKey := bookID + "|" + file.ID + "|" + strconv.FormatInt(file.ModTime.UnixNano(), 10)
	lookupDeckLRU := func() *response.DeckDocumentResponse {
		s.deckMu.Lock()
		defer s.deckMu.Unlock()
		for i, entry := range s.deckLRU {
			if entry.key == deckKey {
				if i > 0 {
					copy(s.deckLRU[1:i+1], s.deckLRU[0:i])
					s.deckLRU[0] = entry
				}
				return entry.dto
			}
		}
		return nil
	}
	storeDeckLRU := func(dto *response.DeckDocumentResponse) {
		if dto == nil {
			return
		}
		s.deckMu.Lock()
		defer s.deckMu.Unlock()
		const maxCachedDecks = 4
		filtered := make([]cachedPresentationDeck, 0, len(s.deckLRU)+1)
		filtered = append(filtered, cachedPresentationDeck{key: deckKey, dto: dto})
		for _, entry := range s.deckLRU {
			if entry.key == deckKey {
				continue
			}
			filtered = append(filtered, entry)
			if len(filtered) >= maxCachedDecks {
				break
			}
		}
		s.deckLRU = filtered
	}

	if cached := lookupDeckLRU(); cached != nil {
		return cached, nil
	}

	v, loadErr, _ := s.deckSFG.Do(deckKey, func() (any, error) {
		if cached := lookupDeckLRU(); cached != nil {
			return cached, nil
		}

		buildDTO := func() (*response.DeckDocumentResponse, error) {
			var deck *deckdoc.Deck
			var parseErr error
			if strings.EqualFold(file.Format, "zip") {
				name, _, data, uerr := archivebook.ReadPrimaryEntryBytes(file.Path)
				if uerr != nil {
					return nil, apperrors.New(apperrors.ErrBadRequest, "Failed to extract zipped presentation: "+uerr.Error())
				}
				deck, parseErr = deckdoc.ParseBytesForRender(data, name)
			} else {
				deck, parseErr = deckdoc.OpenForRender(file.Path)
			}
			if parseErr != nil {
				return nil, apperrors.New(apperrors.ErrBadRequest, "Failed to parse presentation: "+parseErr.Error())
			}
			assetPrefix := config.WithBasePath(`/api/v1/reader/` + url.PathEscape(bookID) + `/asset`)
			return deck.ToRenderDTO(assetPrefix, file.ID), nil
		}

		if s.assetCache != nil {
			key := cache.BuildKey(constants.CacheKeyReaderDeck, bookID, file.ID, file.ModTime)
			var builtDTO *response.DeckDocumentResponse
			raw, cacheErr := s.assetCache.GetOrLoad(key, func() ([]byte, error) {
				dto, derr := buildDTO()
				if derr != nil {
					return nil, derr
				}
				builtDTO = dto
				return jsonx.Marshal(dto)
			})
			if cacheErr != nil {
				return nil, cacheErr
			}
			if builtDTO != nil {
				storeDeckLRU(builtDTO)
				return builtDTO, nil
			}
			var out response.DeckDocumentResponse
			if uerr := jsonx.Unmarshal(raw, &out); uerr == nil {
				storeDeckLRU(&out)
				return &out, nil
			}
		}

		dto, derr := buildDTO()
		if derr != nil {
			return nil, derr
		}
		storeDeckLRU(dto)
		return dto, nil
	})
	if loadErr != nil {
		return nil, loadErr
	}
	return v.(*response.DeckDocumentResponse), nil
}

func (s *bookService) GetSpreadsheet(ctx context.Context, bookID string, fileID string, sheet *int, rowStart int, rowLimit int) (*response.GridDocumentResponse, error) {
	file, err := s.GetBookFile(ctx, bookID, fileID)
	if err != nil {
		return nil, err
	}

	sheetIdx := -1
	sheetKey := "default"
	if sheet != nil {
		sheetIdx = *sheet
		sheetKey = strconv.Itoa(sheetIdx)
	}
	if rowStart < 0 {
		rowStart = 0
	}
	if rowLimit <= 0 {
		rowLimit = griddoc.DefaultRenderRowLimit
	}
	if rowLimit > griddoc.MaxRenderRowLimit {
		rowLimit = griddoc.MaxRenderRowLimit
	}

	dtoKey := bookID + "|" + file.ID + "|" + strconv.FormatInt(file.ModTime.UnixNano(), 10) + "|" + sheetKey + "|" + strconv.Itoa(rowStart) + "|" + strconv.Itoa(rowLimit)
	lookupDTOLRU := func() *response.GridDocumentResponse {
		s.gridDTOMu.Lock()
		defer s.gridDTOMu.Unlock()
		for i, entry := range s.gridDTOLRU {
			if entry.key == dtoKey {
				if i > 0 {
					copy(s.gridDTOLRU[1:i+1], s.gridDTOLRU[0:i])
					s.gridDTOLRU[0] = entry
				}
				return entry.dto
			}
		}
		return nil
	}
	storeDTOLRU := func(dto *response.GridDocumentResponse) {
		if dto == nil {
			return
		}
		s.gridDTOMu.Lock()
		defer s.gridDTOMu.Unlock()
		const maxCachedDTOs = 4
		filtered := make([]cachedGridDTO, 0, len(s.gridDTOLRU)+1)
		filtered = append(filtered, cachedGridDTO{key: dtoKey, dto: dto})
		for _, entry := range s.gridDTOLRU {
			if entry.key == dtoKey {
				continue
			}
			filtered = append(filtered, entry)
			if len(filtered) >= maxCachedDTOs {
				break
			}
		}
		s.gridDTOLRU = filtered
	}
	if cached := lookupDTOLRU(); cached != nil {
		return cached, nil
	}

	buildDTO := func() (*response.GridDocumentResponse, error) {
		wbKey := bookID + "|" + file.ID + "|" + strconv.FormatInt(file.ModTime.UnixNano(), 10)
		lookupGridLRU := func() *griddoc.Workbook {
			s.gridWbMu.Lock()
			defer s.gridWbMu.Unlock()
			for i, entry := range s.gridWbLRU {
				if entry.key == wbKey {
					if i > 0 {
						copy(s.gridWbLRU[1:i+1], s.gridWbLRU[0:i])
						s.gridWbLRU[0] = entry
					}
					return entry.wb
				}
			}
			return nil
		}

		wb := lookupGridLRU()
		if wb == nil {
			v, parseErr, _ := s.gridWbSFG.Do(wbKey, func() (any, error) {
				if cached := lookupGridLRU(); cached != nil {
					return cached, nil
				}
				var parsed *griddoc.Workbook
				var err error
				if strings.EqualFold(file.Format, "zip") {
					name, _, data, uerr := archivebook.ReadPrimaryEntryBytes(file.Path)
					if uerr != nil {
						return nil, uerr
					}
					parsed, err = griddoc.ParseBytes(data, name)
				} else {
					parsed, err = griddoc.Open(file.Path)
				}
				if err != nil {
					return nil, err
				}
				// ToRenderDTO only emits asset URLs; drop embedded asset blobs to keep LRU memory bounded.
				parsed.Assets = nil

				s.gridWbMu.Lock()
				const maxCachedWorkbooks = 4
				filtered := make([]cachedGridWorkbook, 0, len(s.gridWbLRU)+1)
				filtered = append(filtered, cachedGridWorkbook{key: wbKey, wb: parsed})
				for _, entry := range s.gridWbLRU {
					if entry.key == wbKey {
						continue
					}
					filtered = append(filtered, entry)
					if len(filtered) >= maxCachedWorkbooks {
						break
					}
				}
				s.gridWbLRU = filtered
				s.gridWbMu.Unlock()
				return parsed, nil
			})
			if parseErr != nil {
				return nil, apperrors.New(apperrors.ErrBadRequest, "Failed to parse spreadsheet: "+parseErr.Error())
			}
			wb = v.(*griddoc.Workbook)
		}

		assetPrefix := config.WithBasePath(`/api/v1/reader/` + url.PathEscape(bookID) + `/asset`)
		return wb.ToRenderDTO(assetPrefix, file.ID, sheetIdx, rowStart, rowLimit), nil
	}

	if s.assetCache != nil {
		key := cache.BuildKey(constants.CacheKeyReaderGrid, bookID, file.ID, file.ModTime, sheetKey, rowStart, rowLimit)
		raw, cacheErr := s.assetCache.GetOrLoad(key, func() ([]byte, error) {
			dto, derr := buildDTO()
			if derr != nil {
				return nil, derr
			}
			return jsonx.Marshal(dto)
		})
		if cacheErr != nil {
			return nil, cacheErr
		}
		var out response.GridDocumentResponse
		if uerr := jsonx.Unmarshal(raw, &out); uerr == nil {
			storeDTOLRU(&out)
			return &out, nil
		}
	}

	dto, err := buildDTO()
	if err == nil {
		storeDTOLRU(dto)
	}
	return dto, err
}

func (s *bookService) GetWordDocument(ctx context.Context, bookID string, fileID string) (*response.WordDocumentResponse, error) {
	file, err := s.GetBookFile(ctx, bookID, fileID)
	if err != nil {
		return nil, err
	}

	wordKey := bookID + "|" + file.ID + "|" + strconv.FormatInt(file.ModTime.UnixNano(), 10)
	lookupWordLRU := func() *response.WordDocumentResponse {
		s.wordMu.Lock()
		defer s.wordMu.Unlock()
		for i, entry := range s.wordLRU {
			if entry.key == wordKey {
				if i > 0 {
					copy(s.wordLRU[1:i+1], s.wordLRU[0:i])
					s.wordLRU[0] = entry
				}
				return entry.dto
			}
		}
		return nil
	}
	storeWordLRU := func(dto *response.WordDocumentResponse) {
		if dto == nil {
			return
		}
		s.wordMu.Lock()
		defer s.wordMu.Unlock()
		const maxCachedWords = 4
		filtered := make([]cachedWordDocument, 0, len(s.wordLRU)+1)
		filtered = append(filtered, cachedWordDocument{key: wordKey, dto: dto})
		for _, entry := range s.wordLRU {
			if entry.key == wordKey {
				continue
			}
			filtered = append(filtered, entry)
			if len(filtered) >= maxCachedWords {
				break
			}
		}
		s.wordLRU = filtered
	}

	if cached := lookupWordLRU(); cached != nil {
		return cached, nil
	}

	v, loadErr, _ := s.wordSFG.Do(wordKey, func() (any, error) {
		if cached := lookupWordLRU(); cached != nil {
			return cached, nil
		}

		buildDTO := func() (*response.WordDocumentResponse, error) {
			var doc *worddoc.Document
			var parseErr error
			if strings.EqualFold(file.Format, "zip") {
				name, _, data, uerr := archivebook.ReadPrimaryEntryBytes(file.Path)
				if uerr != nil {
					return nil, apperrors.New(apperrors.ErrBadRequest, "Failed to extract zipped document: "+uerr.Error())
				}
				hint := strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), ".")
				doc, parseErr = worddoc.ParseBytes(data, hint)
			} else {
				doc, parseErr = worddoc.Open(file.Path)
			}
			if parseErr != nil {
				return nil, apperrors.New(apperrors.ErrBadRequest, "Failed to parse Word document: "+parseErr.Error())
			}
			assetPrefix := config.WithBasePath(`/api/v1/reader/` + url.PathEscape(bookID) + `/asset`)
			return doc.ToRenderDTO(assetPrefix, file.ID), nil
		}

		if s.assetCache != nil {
			key := cache.BuildKey(constants.CacheKeyReaderWord, bookID, file.ID, file.ModTime)
			var builtDTO *response.WordDocumentResponse
			raw, cacheErr := s.assetCache.GetOrLoad(key, func() ([]byte, error) {
				dto, derr := buildDTO()
				if derr != nil {
					return nil, derr
				}
				builtDTO = dto
				return jsonx.Marshal(dto)
			})
			if cacheErr != nil {
				return nil, cacheErr
			}
			if builtDTO != nil {
				storeWordLRU(builtDTO)
				return builtDTO, nil
			}
			var out response.WordDocumentResponse
			if uerr := jsonx.Unmarshal(raw, &out); uerr == nil {
				storeWordLRU(&out)
				return &out, nil
			}
		}

		dto, derr := buildDTO()
		if derr != nil {
			return nil, derr
		}
		storeWordLRU(dto)
		return dto, nil
	})
	if loadErr != nil {
		return nil, loadErr
	}
	return v.(*response.WordDocumentResponse), nil
}

func fileChapterIndex(fileID string, chapterID string) (int, bool) {
	prefix := fileID + ":"
	if !strings.HasPrefix(chapterID, prefix) {
		return 0, false
	}
	index, err := strconv.Atoi(strings.TrimPrefix(chapterID, prefix))
	return index, err == nil
}

func rawFileReaderHTML(bookID string, fileID string, filePath string) string {
	sourceURL := config.WithBasePath(`/api/v1/reader/` + url.PathEscape(bookID) + `/file?file_id=` + url.QueryEscape(fileID))
	title := html.EscapeString(ebookparse.TitleFromPath(filePath))
	return `<div class="novelhub-raw-reader" style="width: 100%; height: 100%; margin: 0; padding: 0; overflow: hidden;"><iframe title="` + title + `" src="` + sourceURL + `" style="width: 100%; height: 100%; border: 0; background: #fff;" loading="eager"></iframe></div>`
}

func rewriteReaderHTML(content string, bookID string, contentPath string, fileID string) string {
	baseDir := filepath.ToSlash(filepath.Dir(contentPath))
	if baseDir == "." {
		baseDir = ""
	}

	doc, err := nethtml.Parse(strings.NewReader(content))
	if err != nil {
		return content
	}

	var walk func(*nethtml.Node)
	walk = func(n *nethtml.Node) {
		if n.Type == nethtml.ElementNode {
			for i, attr := range n.Attr {
				if attr.Key == "src" || attr.Key == "href" || attr.Key == "xlink:href" || (attr.Namespace == "xlink" && attr.Key == "href") {
					value := strings.TrimSpace(attr.Val)
					lower := strings.ToLower(value)
					if strings.HasPrefix(value, "#") {
						continue
					}
					if strings.HasPrefix(lower, "http:") || strings.HasPrefix(lower, "https:") || strings.HasPrefix(lower, "data:") || strings.HasPrefix(lower, "javascript:") || strings.HasPrefix(lower, "vbscript:") || strings.HasPrefix(value, "//") {
						n.Attr[i].Val = "#"
						continue
					}

					resolved := filepath.ToSlash(filepath.Join(baseDir, value))
					assetURL := config.WithBasePath(`/api/v1/reader/` + url.PathEscape(bookID) + `/asset/` + escapeAssetPath(resolved))
					if fileID != "" {
						assetURL += `?file_id=` + url.QueryEscape(fileID)
					}
					n.Attr[i].Val = assetURL
				}
			}

			if n.Data == "style" {
				if n.FirstChild != nil && n.FirstChild.Type == nethtml.TextNode {
					n.FirstChild.Data = scopeReaderCSS(n.FirstChild.Data)
				}
			}
		}

		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}

	walk(doc)

	var buf bytes.Buffer
	if err := nethtml.Render(&buf, doc); err != nil {
		return content
	}

	return buf.String()
}

func escapeAssetPath(assetPath string) string {
	parts := strings.Split(filepath.ToSlash(assetPath), "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

func scopeReaderCSS(css string) string {
	var out strings.Builder
	out.Grow(len(css) + len(css)/8)
	for i := 0; i < len(css); {
		openRel := strings.IndexByte(css[i:], '{')
		if openRel < 0 {
			out.WriteString(css[i:])
			break
		}
		open := i + openRel
		close := matchingCSSBrace(css, open)
		if close < 0 {
			out.WriteString(css[i:])
			break
		}

		selector := css[i:open]
		selectorTrimmed := strings.TrimSpace(selector)
		out.WriteString(scopeReaderSelectorList(selector))
		out.WriteByte('{')
		block := css[open+1 : close]
		if readerCSSAtRuleScopesChildren(selectorTrimmed) {
			out.WriteString(scopeReaderCSS(block))
		} else {
			out.WriteString(block)
		}
		out.WriteByte('}')
		i = close + 1
	}
	return out.String()
}

func matchingCSSBrace(css string, open int) int {
	depth := 0
	for i := open; i < len(css); i++ {
		switch css[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func scopeReaderSelectorList(selector string) string {
	trimmed := strings.TrimSpace(selector)
	if strings.HasPrefix(trimmed, "@") {
		return selector
	}
	parts := strings.Split(selector, ",")
	for i, part := range parts {
		parts[i] = scopeReaderSelector(part)
	}
	return strings.Join(parts, ",")
}

func scopeReaderSelector(selector string) string {
	trimmed := strings.TrimSpace(selector)
	if trimmed == "" {
		return selector
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, ".reader-content") {
		return trimmed
	}
	for _, prefix := range []string{"body", "html"} {
		if lower == prefix {
			return ".reader-content"
		}
		if strings.HasPrefix(lower, prefix+" ") {
			return ".reader-content " + strings.TrimSpace(trimmed[len(prefix):])
		}
		if strings.HasPrefix(lower, prefix+">") {
			return ".reader-content " + strings.TrimSpace(trimmed[len(prefix):])
		}
		if strings.HasPrefix(lower, prefix+".") || strings.HasPrefix(lower, prefix+"#") || strings.HasPrefix(lower, prefix+":") {
			restStart := len(prefix)
			for restStart < len(trimmed) && trimmed[restStart] != ' ' && trimmed[restStart] != '>' && trimmed[restStart] != '+' && trimmed[restStart] != '~' {
				restStart++
			}
			if restStart < len(trimmed) {
				return ".reader-content " + strings.TrimSpace(trimmed[restStart:])
			}
			return ".reader-content"
		}
	}
	return ".reader-content " + trimmed
}

func readerCSSAtRuleScopesChildren(selector string) bool {
	lower := strings.ToLower(strings.TrimSpace(selector))
	return strings.HasPrefix(lower, "@media") ||
		strings.HasPrefix(lower, "@supports") ||
		strings.HasPrefix(lower, "@container") ||
		strings.HasPrefix(lower, "@layer") ||
		strings.HasPrefix(lower, "@scope")
}

func coverExtFromContent(contentType string, data []byte) string {
	contentType = strings.ToLower(contentType)
	if !isSupportedCoverContentType(contentType) {
		contentType = strings.ToLower(http.DetectContentType(data))
	}
	switch {
	case strings.Contains(contentType, "svg"):
		return ".svg"
	case strings.Contains(contentType, "png"):
		return ".png"
	case strings.Contains(contentType, "webp"):
		return ".webp"
	case strings.Contains(contentType, "gif"):
		return ".gif"
	case strings.Contains(contentType, "bmp"):
		return ".bmp"
	default:
		return ".jpg"
	}
}

func isSupportedCoverContentType(contentType string) bool {
	contentType = strings.ToLower(contentType)
	return strings.Contains(contentType, "jpeg") ||
		strings.Contains(contentType, "jpg") ||
		strings.Contains(contentType, "png") ||
		strings.Contains(contentType, "webp") ||
		strings.Contains(contentType, "gif") ||
		strings.Contains(contentType, "bmp") ||
		strings.Contains(contentType, "svg")
}

func readerAssetContentType(assetPath string) string {
	switch strings.ToLower(filepath.Ext(assetPath)) {
	case ".css":
		return "text/css"
	case ".html", ".xhtml":
		return "text/html"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".bmp":
		return "image/bmp"
	case ".avif":
		return "image/avif"
	case ".svg":
		return "image/svg+xml"
	case ".js":
		return "application/javascript"
	case ".woff":
		return "font/woff"
	case ".woff2":
		return "font/woff2"
	case ".ttf":
		return "font/ttf"
	case ".mp3":
		return "audio/mpeg"
	case ".m4a", ".m4b":
		return "audio/mp4"
	case ".flac":
		return "audio/flac"
	case ".ogg":
		return "audio/ogg"
	case ".wav":
		return "audio/wav"
	case ".aac":
		return "audio/aac"
	case ".opus":
		return "audio/opus"
	case ".smil":
		return "application/smil+xml"
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".ogv":
		return "video/ogg"
	default:
		return "application/octet-stream"
	}
}

func (s *bookService) GetMediaOverlay(ctx context.Context, bookID string, chapterID string, fileID string) (*response.MediaOverlayResponse, error) {
	file, err := s.GetBookFile(ctx, bookID, fileID)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(filepath.Ext(file.Path), ".epub") && !strings.EqualFold(file.Format, "epub") {
		return &response.MediaOverlayResponse{
			Segments: []response.MediaOverlaySegmentResponse{},
			HasSmil:  false,
		}, nil
	}

	parser, err := s.parserForFile(file)
	if err != nil {
		return nil, err
	}

	var contentPath string
	if fileID != "" {
		if targetIndex, ok := fileChapterIndex(file.ID, chapterID); ok {
			if spine, sErr := parser.ParseSpine(file.Path); sErr == nil {
				for _, ch := range spine {
					if ch.Index == targetIndex {
						contentPath = ch.ContentPath
						break
					}
				}
			}
		}
	} else {
		if ch, cErr := s.bookRepo.GetChapter(ctx, chapterID); cErr == nil && ch != nil && ch.BookID == bookID {
			if ch.ContentPath != nil {
				contentPath = *ch.ContentPath
			}
		} else if chapters, cErr := s.ListChapters(ctx, bookID); cErr == nil {
			for _, ch := range chapters {
				if ch.ID == chapterID && ch.ContentPath != nil {
					contentPath = *ch.ContentPath
					break
				}
			}
		}
		if contentPath == "" {
			if targetIndex, ok := fileChapterIndex(file.ID, chapterID); ok {
				if spine, sErr := parser.ParseSpine(file.Path); sErr == nil {
					for _, ch := range spine {
						if ch.Index == targetIndex {
							contentPath = ch.ContentPath
							break
						}
					}
				}
			}
		}
	}

	if contentPath == "" || contentPath == ebookparse.RawFileContentPath {
		return &response.MediaOverlayResponse{
			Segments: []response.MediaOverlaySegmentResponse{},
			HasSmil:  false,
		}, nil
	}

	overlay, err := epub.NewParser().ParseMediaOverlay(file.Path, contentPath)
	if err != nil || overlay == nil || len(overlay.Segments) == 0 {
		return &response.MediaOverlayResponse{
			Segments: []response.MediaOverlaySegmentResponse{},
			HasSmil:  false,
		}, nil
	}

	buildAssetURL := func(relPath string) string {
		if relPath == "" {
			return ""
		}
		escapedSegments := strings.Split(strings.TrimLeft(relPath, "/"), "/")
		for i, seg := range escapedSegments {
			escapedSegments[i] = url.PathEscape(seg)
		}
		u := config.WithBasePath("/api/v1/reader/" + url.PathEscape(bookID) + "/asset/" + strings.Join(escapedSegments, "/"))
		if fileID != "" {
			u += "?file_id=" + url.QueryEscape(fileID)
		}
		return u
	}

	segments := make([]response.MediaOverlaySegmentResponse, len(overlay.Segments))
	for i, seg := range overlay.Segments {
		segments[i] = response.MediaOverlaySegmentResponse{
			ID:           seg.ID,
			FragmentID:   seg.FragmentID,
			AudioPath:    seg.AudioPath,
			AudioURL:     buildAssetURL(seg.AudioPath),
			ClipBeginSec: seg.ClipBeginSec,
			ClipEndSec:   seg.ClipEndSec,
		}
	}

	return &response.MediaOverlayResponse{
		SmilPath: overlay.SmilPath,
		AudioURL: buildAssetURL(overlay.AudioPath),
		Segments: segments,
		HasSmil:  true,
	}, nil
}
