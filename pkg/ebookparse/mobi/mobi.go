package mobi

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"

	"novelhub/pkg/ebookparse"
	"novelhub/pkg/ebookparse/defaultcover"
	"novelhub/pkg/jsonx"
)

type Parser struct{}

type mobiSection struct {
	Title   string
	Content string
}

type mobiAsset struct {
	Name        string
	Data        []byte
	Ext         string
	RecordIndex int
	KindleIndex int
}

type palmDocHeader struct {
	Compression     uint16
	CryptoType      uint16
	TextLength      uint32
	RecordCount     uint16
	RecordSize      uint16
	Encoding        uint32
	Language        string
	Title           string
	Author          string
	Publisher       string
	Description     string
	Subjects        []string
	Date            string
	Identifiers     map[string]string
	CoverOffset     int
	CoverKindleIdx  int
	FirstImageIndex uint32
	HuffOffset      uint32
	HuffCount       uint32
	ExtraDataFlags  uint32
	FDSTOffset      uint32
	KF8Boundary     uint32
	HeaderBaseRec   int
}

var (
	recordRefRegex = regexp.MustCompile(`(?i)images/record-0*(\d+)\.`)
)

func NewParser() *Parser {
	return &Parser{}
}

func (p *Parser) ParseMetadata(filePath string) (*ebookparse.BookMetadata, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("read mobi metadata: %w", err)
	}
	records, err := recordSlices(data)
	if err != nil {
		meta := fallbackBookMetadata(filePath)
		return meta, nil
	}
	header, err := parseHeaderFromRecords(records, data, filePath)
	if err != nil {
		return fallbackBookMetadata(filePath), nil
	}
	assets := extractAssetsFromRecords(records, header.FirstImageIndex)
	return buildBookMetadata(filePath, header, assets), nil
}

func fallbackBookMetadata(filePath string) *ebookparse.BookMetadata {
	meta := &ebookparse.BookMetadata{Title: ebookparse.TitleFromPath(filePath)}
	merged := ebookparse.MergeMetadataSidecar(filePath, meta)
	if len(merged.CoverData) == 0 {
		merged.CoverData = defaultcover.GenerateSVG(merged.Title, merged.Author)
		merged.IsDefaultCover = true
		merged.CoverType = "image/svg+xml"
	}
	return merged
}

func buildBookMetadata(filePath string, header *palmDocHeader, assets []mobiAsset) *ebookparse.BookMetadata {
	title := strings.TrimSpace(header.Title)
	if title == "" {
		title = ebookparse.TitleFromPath(filePath)
	}

	meta := &ebookparse.BookMetadata{
		Title:       title,
		Author:      header.Author,
		Publisher:   header.Publisher,
		Description: header.Description,
		Language:    header.Language,
		Subjects:    header.Subjects,
		Date:        header.Date,
	}
	if len(header.Identifiers) > 0 {
		meta.MetadataJSON, _ = jsonx.MarshalString(header.Identifiers)
	}

	if len(assets) > 0 {
		var coverAsset *mobiAsset
		if header.CoverOffset >= 0 && header.FirstImageIndex > 0 {
			targetRecord := int(header.FirstImageIndex) + header.CoverOffset
			for i := range assets {
				if assets[i].RecordIndex == targetRecord {
					coverAsset = &assets[i]
					break
				}
			}
		}
		if coverAsset == nil && header.CoverKindleIdx > 0 {
			for i := range assets {
				if assets[i].KindleIndex == header.CoverKindleIdx {
					coverAsset = &assets[i]
					break
				}
			}
		}
		if coverAsset == nil {
			coverAsset = &assets[0]
		}
		if coverAsset != nil && len(coverAsset.Data) > 0 {
			meta.CoverData = coverAsset.Data
			meta.CoverType = ebookparse.NormalizeImageMIME(coverAsset.Ext, coverAsset.Data)
		}
	}

	merged := ebookparse.MergeMetadataSidecar(filePath, meta)
	if len(merged.CoverData) == 0 {
		merged.CoverData = defaultcover.GenerateSVG(merged.Title, merged.Author)
		merged.IsDefaultCover = true
		merged.CoverType = "image/svg+xml"
	}
	return merged
}

func (p *Parser) ParseSpine(filePath string) ([]ebookparse.ChapterData, error) {
	header, readerHTML, err := parseMobiReaderHTML(filePath)
	if err != nil {
		return nil, err
	}
	title := headerTitleOrPath(header, filePath)
	sections := splitMobiSections(readerHTML, title)
	if len(sections) == 0 {
		return fallbackMobiSpine(title), nil
	}
	chapters := make([]ebookparse.ChapterData, 0, len(sections))
	for index, section := range sections {
		chapters = append(chapters, ebookparse.ChapterData{
			Title:       section.Title,
			ContentPath: "mobi-section:" + strconv.Itoa(index),
			Index:       index,
		})
	}
	return chapters, nil
}

func (p *Parser) ParseBook(filePath string) (*ebookparse.BookData, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("read mobi book: %w", err)
	}
	records, err := recordSlices(data)
	if err != nil {
		meta := fallbackBookMetadata(filePath)
		return &ebookparse.BookData{
			Metadata: *meta,
			Chapters: []ebookparse.ChapterData{{
				Title:       meta.Title,
				Content:     unsupportedHTML(filePath, err),
				ContentPath: "mobi-document",
				Index:       0,
			}},
		}, nil
	}

	header, err := parseHeaderFromRecords(records, data, filePath)
	if err != nil {
		meta := fallbackBookMetadata(filePath)
		return &ebookparse.BookData{
			Metadata: *meta,
			Chapters: []ebookparse.ChapterData{{
				Title:       meta.Title,
				Content:     unsupportedHTML(filePath, err),
				ContentPath: "mobi-document",
				Index:       0,
			}},
		}, nil
	}

	assets := extractAssetsFromRecords(records, header.FirstImageIndex)
	meta := buildBookMetadata(filePath, header, assets)
	readerHTML, extractErr := renderMobiReaderHTML(records, header, assets, filePath)
	if extractErr != nil {
		readerHTML = unsupportedHTML(filePath, extractErr)
		return &ebookparse.BookData{
			Metadata: *meta,
			Chapters: []ebookparse.ChapterData{{
				Title:       meta.Title,
				Content:     readerHTML,
				ContentPath: "mobi-document",
				Index:       0,
			}},
		}, nil
	}

	sections := splitMobiSections(readerHTML, meta.Title)
	if len(sections) == 0 {
		return &ebookparse.BookData{
			Metadata: *meta,
			Chapters: []ebookparse.ChapterData{{
				Title:       meta.Title,
				Content:     normalizeMobiSectionHTML(readerHTML),
				ContentPath: "mobi-document",
				Index:       0,
			}},
		}, nil
	}

	chapters := make([]ebookparse.ChapterData, 0, len(sections))
	for index, sec := range sections {
		chapters = append(chapters, ebookparse.ChapterData{
			Title:       sec.Title,
			Content:     sec.Content,
			ContentPath: "mobi-section:" + strconv.Itoa(index),
			Index:       index,
		})
	}
	return &ebookparse.BookData{Metadata: *meta, Chapters: chapters}, nil
}

func (p *Parser) GetChapterContent(filePath, contentPath string) (string, error) {
	header, readerHTML, err := parseMobiReaderHTML(filePath)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(contentPath, "mobi-section:") {
		index, err := strconv.Atoi(strings.TrimPrefix(contentPath, "mobi-section:"))
		if err != nil {
			return "", fmt.Errorf("invalid mobi section path %q", contentPath)
		}
		sections := splitMobiSections(readerHTML, headerTitleOrPath(header, filePath))
		if index < 0 || index >= len(sections) {
			return "", fmt.Errorf("mobi section %d not found", index)
		}
		return sections[index].Content, nil
	}
	return normalizeMobiSectionHTML(stripPagebreaks(readerHTML)), nil
}

func headerTitleOrPath(header *palmDocHeader, filePath string) string {
	if header != nil {
		if t := strings.TrimSpace(header.Title); t != "" {
			return t
		}
	}
	return ebookparse.TitleFromPath(filePath)
}

func parseMobiReaderHTML(filePath string) (*palmDocHeader, string, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, "", fmt.Errorf("read mobi content: %w", err)
	}
	records, err := recordSlices(data)
	if err != nil {
		return nil, unsupportedHTML(filePath, err), nil
	}
	header, err := parseHeaderFromRecords(records, data, filePath)
	if err != nil {
		return nil, unsupportedHTML(filePath, err), nil
	}
	assets := extractAssetsFromRecords(records, header.FirstImageIndex)
	htmlOut, err := renderMobiReaderHTML(records, header, assets, filePath)
	if err != nil {
		return header, unsupportedHTML(filePath, err), nil
	}
	return header, htmlOut, nil
}

func renderMobiReaderHTML(records [][]byte, header *palmDocHeader, assets []mobiAsset, filePath string) (string, error) {
	text, flows, err := extractTextFromRecords(records, header)
	if err != nil {
		return "", err
	}
	value := decodeText(text, header.Encoding)
	if !looksLikeHTML(value) {
		return ebookparse.PlainTextToHTML(value), nil
	}
	decodedFlows := make(map[int]string, len(flows))
	for k, fb := range flows {
		decodedFlows[k] = decodeText(fb, header.Encoding)
	}
	readerHTML := htmlDocumentToReaderHTMLWithResources(value, decodedFlows, assets)
	if readableHTMLTextLength(readerHTML) < 32 && !mobiSectionHasImage(readerHTML) {
		return "", fmt.Errorf("no readable text found in decoded MOBI/AZW payload")
	}
	return readerHTML, nil
}

func fallbackMobiSpine(title string) []ebookparse.ChapterData {
	return []ebookparse.ChapterData{{
		Title:       title,
		ContentPath: "mobi-document",
		Index:       0,
	}}
}

func resolveMobiAsset(assets []mobiAsset, rawAssetPath string) ([]byte, bool) {
	assetPath := normalizeMobiAssetPath(rawAssetPath)
	if assetPath == "" {
		return nil, false
	}
	if kindleIndex, ok := mobiKindleRefIndex(assetPath); ok {
		for _, asset := range assets {
			if asset.KindleIndex == kindleIndex {
				return asset.Data, true
			}
		}
		if kindleIndex > 0 && kindleIndex <= len(assets) {
			return assets[kindleIndex-1].Data, true
		}
	}
	if recordIndex, ok := mobiRecordRefIndex(assetPath); ok {
		for _, asset := range assets {
			if asset.RecordIndex == recordIndex {
				return asset.Data, true
			}
		}
		if len(assets) > 0 && recordIndex > 0 && recordIndex <= len(assets) {
			return assets[recordIndex-1].Data, true
		}
	}
	for _, asset := range assets {
		if mobiAssetNameMatches(asset, assetPath) {
			return asset.Data, true
		}
	}
	return nil, false
}

func (p *Parser) GetAssets(filePath string, assetPaths []string) (map[string][]byte, error) {
	assets, err := readMobiAssets(filePath)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]byte, len(assetPaths))
	for _, ap := range assetPaths {
		if data, ok := resolveMobiAsset(assets, ap); ok {
			out[ap] = data
		}
	}
	return out, nil
}

func (p *Parser) GetAsset(filePath, assetPath string) ([]byte, error) {
	assets, err := readMobiAssets(filePath)
	if err != nil {
		return nil, err
	}
	if data, ok := resolveMobiAsset(assets, assetPath); ok {
		return data, nil
	}
	return nil, fmt.Errorf("mobi asset %q not found", normalizeMobiAssetPath(assetPath))
}

func (p *Parser) ListImages(filePath string) ([]string, error) {
	assets, err := readMobiAssets(filePath)
	if err != nil {
		return nil, err
	}
	images := make([]string, 0, len(assets))
	for _, asset := range assets {
		images = append(images, asset.Name)
	}
	return images, nil
}

func (p *Parser) SaveOriginalMetadataAndFix(filePath string, meta *ebookparse.BookMetadata) error {
	return ebookparse.SaveMetadataSidecar(filePath, meta)
}

func readMobiAssets(filePath string) ([]mobiAsset, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("read mobi assets: %w", err)
	}
	records, err := recordSlices(data)
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return []mobiAsset{}, nil
	}
	firstImageIndex := mobiFirstImageIndex(records[0])
	// Check if KF8 boundary exists in combo MOBI/AZW3 files where FirstImageIndex differs.
	if h, herr := parseHeaderAtRecord(records, data, 0, filePath); herr == nil && h.KF8Boundary > 0 {
		if h2, herr2 := parseHeaderAtRecord(records, data, int(h.KF8Boundary), filePath); herr2 == nil && h2.FirstImageIndex > 0 {
			if int(h2.FirstImageIndex) < len(records) {
				firstImageIndex = int(h2.FirstImageIndex)
			}
		}
	}
	return extractAssetsFromRecords(records, uint32(max(0, firstImageIndex))), nil
}

func extractAssetsFromRecords(records [][]byte, firstImageIdx uint32) []mobiAsset {
	if len(records) == 0 {
		return []mobiAsset{}
	}
	firstImageIndex := -1
	if firstImageIdx > 0 && firstImageIdx != 0xffffffff {
		firstImageIndex = int(firstImageIdx)
	}
	assets := make([]mobiAsset, 0)
	for recordIndex, record := range records {
		ext, ok := detectMobiImageExt(record)
		if !ok {
			continue
		}
		kindleIndex := 0
		if firstImageIndex >= 0 && recordIndex >= firstImageIndex {
			kindleIndex = recordIndex - firstImageIndex + 1
		}
		assets = append(assets, mobiAsset{
			Name:        mobiAssetName(recordIndex, kindleIndex, ext),
			Data:        record,
			Ext:         ext,
			RecordIndex: recordIndex,
			KindleIndex: kindleIndex,
		})
	}
	return assets
}

func mobiFirstImageIndex(first []byte) int {
	mobiStart := bytes.Index(first, []byte("MOBI"))
	if mobiStart < 0 || len(first) < mobiStart+0x60 {
		return -1
	}
	value := binary.BigEndian.Uint32(first[mobiStart+0x5c : mobiStart+0x60])
	if value == 0 || value == 0xffffffff {
		return -1
	}
	return int(value)
}

func detectMobiImageExt(record []byte) (string, bool) {
	if bytes.HasPrefix(record, []byte{0xff, 0xd8, 0xff}) {
		return "jpg", true
	}
	if bytes.HasPrefix(record, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		return "png", true
	}
	if bytes.HasPrefix(record, []byte("GIF8")) {
		return "gif", true
	}
	if len(record) >= 12 && bytes.Equal(record[:4], []byte("RIFF")) && bytes.Equal(record[8:12], []byte("WEBP")) {
		return "webp", true
	}
	if bytes.HasPrefix(record, []byte("BM")) {
		return "bmp", true
	}
	trimmed := bytes.TrimLeft(record, "\x00\t\r\n ")
	if len(trimmed) == 0 || trimmed[0] != '<' {
		return "", false
	}
	probeLength := len(trimmed)
	if probeLength > 512 {
		probeLength = 512
	}
	probe := bytes.ToLower(trimmed[:probeLength])
	if bytes.HasPrefix(probe, []byte("<svg")) || (bytes.HasPrefix(probe, []byte("<?xml")) && bytes.Contains(probe, []byte("<svg"))) {
		return "svg", true
	}
	return "", false
}

func mobiAssetName(recordIndex int, kindleIndex int, ext string) string {
	if kindleIndex > 0 {
		return fmt.Sprintf("images/kindle-%04X.%s", kindleIndex, ext)
	}
	return fmt.Sprintf("images/record-%04d.%s", recordIndex, ext)
}

func normalizeMobiAssetPath(assetPath string) string {
	assetPath = strings.TrimSpace(assetPath)
	if idx := strings.IndexByte(assetPath, '?'); idx >= 0 {
		assetPath = assetPath[:idx]
	}
	if decoded, err := url.PathUnescape(assetPath); err == nil {
		assetPath = decoded
	}
	assetPath = strings.ReplaceAll(assetPath, "\\", "/")
	assetPath = strings.TrimLeft(assetPath, "/")
	return assetPath
}

func mobiKindleRefIndex(assetPath string) (int, bool) {
	match := kindleRefRegex.FindStringSubmatch(assetPath)
	if len(match) >= 2 {
		if value, err := strconv.ParseInt(match[1], 32, 32); err == nil && value > 0 {
			return int(value), true
		}
	}
	// Also match rewritten "images/kindle-0001.ext" (hex canonical index stored by mobiAssetName).
	if strings.Contains(strings.ToLower(assetPath), "images/kindle-") {
		base := strings.TrimPrefix(strings.ToLower(assetPath), "images/kindle-")
		if dot := strings.IndexByte(base, '.'); dot >= 0 {
			base = base[:dot]
		}
		if value, err := strconv.ParseInt(base, 16, 32); err == nil && value > 0 {
			return int(value), true
		}
	}
	return 0, false
}

func mobiRecordRefIndex(assetPath string) (int, bool) {
	match := recordRefRegex.FindStringSubmatch(assetPath)
	if len(match) < 2 {
		return 0, false
	}
	value, err := strconv.Atoi(match[1])
	if err != nil || value <= 0 {
		return 0, false
	}
	return value, true
}

func mobiAssetNameMatches(asset mobiAsset, target string) bool {
	if strings.EqualFold(asset.Name, target) {
		return true
	}
	baseAsset := strings.TrimSuffix(strings.ToLower(asset.Name), "."+strings.ToLower(asset.Ext))
	if idx := strings.IndexByte(target, '.'); idx >= 0 && strings.EqualFold(baseAsset, target[:idx]) {
		return true
	}
	return false
}

func parseHeader(data []byte, filePath string) (*palmDocHeader, error) {
	records, err := recordSlices(data)
	if err != nil {
		return nil, err
	}
	return parseHeaderFromRecords(records, data, filePath)
}

func parseHeaderFromRecords(records [][]byte, data []byte, filePath string) (*palmDocHeader, error) {
	header, err := parseHeaderAtRecord(records, data, 0, filePath)
	if err != nil {
		return nil, err
	}
	// For dual MOBI6+KF8 archives, prefer the KF8 section when present and valid.
	if header.KF8Boundary > 0 && int(header.KF8Boundary) < len(records) {
		if kf8Header, kerr := parseHeaderAtRecord(records, data, int(header.KF8Boundary), filePath); kerr == nil {
			// Preserve shared main EXTH fields when KF8 EXTH omits them.
			if kf8Header.Title == "" || kf8Header.Title == ebookparse.TitleFromPath(filePath) {
				kf8Header.Title = header.Title
			}
			if kf8Header.Author == "" {
				kf8Header.Author = header.Author
			}
			if kf8Header.Publisher == "" {
				kf8Header.Publisher = header.Publisher
			}
			if kf8Header.Description == "" {
				kf8Header.Description = header.Description
			}
			if kf8Header.Language == "" {
				kf8Header.Language = header.Language
			}
			if len(kf8Header.Subjects) == 0 {
				kf8Header.Subjects = header.Subjects
			}
			if kf8Header.CoverOffset < 0 {
				kf8Header.CoverOffset = header.CoverOffset
			}
			if kf8Header.FirstImageIndex == 0 || kf8Header.FirstImageIndex == 0xffffffff {
				kf8Header.FirstImageIndex = header.FirstImageIndex
			}
			return kf8Header, nil
		}
	}
	return header, nil
}

func parseHeaderAtRecord(records [][]byte, data []byte, baseRec int, filePath string) (*palmDocHeader, error) {
	if baseRec < 0 || baseRec >= len(records) || len(records[baseRec]) < 16 {
		return nil, fmt.Errorf("missing PalmDOC header")
	}
	first := records[baseRec]
	header := &palmDocHeader{
		Compression:   binary.BigEndian.Uint16(first[0:2]),
		TextLength:    binary.BigEndian.Uint32(first[4:8]),
		RecordCount:   binary.BigEndian.Uint16(first[8:10]),
		RecordSize:    binary.BigEndian.Uint16(first[10:12]),
		CryptoType:    binary.BigEndian.Uint16(first[12:14]),
		CoverOffset:   -1,
		FDSTOffset:    0xffffffff,
		HeaderBaseRec: baseRec,
	}
	if mobiStart := bytes.Index(first, []byte("MOBI")); mobiStart >= 0 {
		// PalmDOC encoding is at offset 0x0c relative to "MOBI" (bytes 28..32 in record 0).
		if len(first) >= mobiStart+16 {
			header.Encoding = binary.BigEndian.Uint32(first[mobiStart+12 : mobiStart+16])
		}
		headerLen := 0
		if len(first) >= mobiStart+8 {
			headerLen = int(binary.BigEndian.Uint32(first[mobiStart+4 : mobiStart+8]))
		}
		if len(first) >= mobiStart+0x50 {
			locale := binary.BigEndian.Uint32(first[mobiStart+0x4c : mobiStart+0x50])
			if lang := mobiLocaleToISO(locale); lang != "" {
				header.Language = lang
			}
		}
		if len(first) >= mobiStart+0x60 {
			header.FirstImageIndex = binary.BigEndian.Uint32(first[mobiStart+0x5c : mobiStart+0x60])
		}
		if len(first) >= mobiStart+0x68 {
			header.HuffOffset = binary.BigEndian.Uint32(first[mobiStart+0x60 : mobiStart+0x64])
			header.HuffCount = binary.BigEndian.Uint32(first[mobiStart+0x64 : mobiStart+0x68])
		}
		if headerLen >= 0xb4 && len(first) >= mobiStart+0xb4 {
			header.FDSTOffset = binary.BigEndian.Uint32(first[mobiStart+0xb0 : mobiStart+0xb4])
		}
		if headerLen >= 0xe4 && len(first) >= mobiStart+0xe4 {
			header.ExtraDataFlags = binary.BigEndian.Uint32(first[mobiStart+0xe0 : mobiStart+0xe4])
		}
		if title := mobiFullName(first, mobiStart, header.Encoding); title != "" {
			header.Title = title
		}
		if headerLen > 0 {
			parseEXTH(first, mobiStart+headerLen, header)
		}
	}
	if header.Title == "" {
		header.Title = decodeText(palmDatabaseNameBytes(data), header.Encoding)
		header.Title = cleanText(header.Title)
	}
	if header.Title == "" {
		header.Title = ebookparse.TitleFromPath(filePath)
	}
	return header, nil
}

func extractText(data []byte, filePath string) (*palmDocHeader, []byte, error) {
	records, err := recordSlices(data)
	if err != nil {
		return nil, nil, err
	}
	header, err := parseHeaderFromRecords(records, data, filePath)
	if err != nil {
		return nil, nil, err
	}
	text, _, err := extractTextFromRecords(records, header)
	return header, text, err
}

func extractTextFromRecords(records [][]byte, header *palmDocHeader) ([]byte, map[int][]byte, error) {
	if header.CryptoType != 0 {
		return nil, nil, fmt.Errorf("DRM-protected MOBI/AZW (encryption type %d) cannot be decrypted", header.CryptoType)
	}
	base := header.HeaderBaseRec
	recordCount := int(header.RecordCount)
	if recordCount <= 0 || base+recordCount > len(records)-1 {
		recordCount = len(records) - 1 - base
	}
	if recordCount <= 0 {
		return nil, nil, fmt.Errorf("no text records present in MOBI archive")
	}

	var huff *huffDecoder
	if header.Compression == compressionHuff {
		var herr error
		huff, herr = newHuffDecoder(records, base+int(header.HuffOffset), int(header.HuffCount))
		if herr != nil {
			return nil, nil, herr
		}
	}

	var out bytes.Buffer
	if header.TextLength > 0 && header.TextLength < 64<<20 {
		out.Grow(int(header.TextLength))
	}
	for i := 1; i <= recordCount; i++ {
		rec := trimMOBIRecordTrailing(records[base+i], header.ExtraDataFlags)
		var part []byte
		var derr error
		switch header.Compression {
		case compressionNone:
			part = rec
		case compressionPalmDOC:
			part, derr = decompressPalmDOC(rec)
		case compressionHuff:
			part, derr = huff.decompress(rec)
		default:
			return nil, nil, fmt.Errorf("unsupported MOBI compression %d", header.Compression)
		}
		if derr != nil {
			return nil, nil, derr
		}
		out.Write(part)
		if header.TextLength > 0 && uint32(out.Len()) >= header.TextLength {
			break
		}
	}

	raw := out.Bytes()
	if header.TextLength > 0 && len(raw) > int(header.TextLength) {
		raw = raw[:header.TextLength]
	}

	// Split out KF8 FDST secondary flows so CSS/JS/SVG flows never spill into reading HTML.
	if header.FDSTOffset != 0xffffffff {
		if flows := parseFDSTFlows(records, base+int(header.FDSTOffset)); len(flows) > 0 {
			flow0 := flows[0]
			var mainHTML []byte
			if flow0[0] >= 0 && flow0[1] <= len(raw) && flow0[0] <= flow0[1] {
				mainHTML = raw[flow0[0]:flow0[1]]
			} else {
				mainHTML = raw
			}
			secFlows := make(map[int][]byte, len(flows)-1)
			for idx := 1; idx < len(flows); idx++ {
				sp := flows[idx]
				if sp[0] >= 0 && sp[1] <= len(raw) && sp[0] < sp[1] {
					secFlows[idx] = raw[sp[0]:sp[1]]
				}
			}
			return mainHTML, secFlows, nil
		}
	}
	return raw, nil, nil
}

func recordSlices(data []byte) ([][]byte, error) {
	if len(data) < 78 {
		return nil, fmt.Errorf("invalid PalmDB header")
	}
	recordCount := int(binary.BigEndian.Uint16(data[76:78]))
	if recordCount == 0 {
		return nil, fmt.Errorf("PalmDB has no records")
	}
	tableEnd := 78 + recordCount*8
	if len(data) < tableEnd {
		return nil, fmt.Errorf("truncated PalmDB record table")
	}
	offsets := make([]int, recordCount+1)
	for i := 0; i < recordCount; i++ {
		offset := int(binary.BigEndian.Uint32(data[78+i*8 : 82+i*8]))
		if offset < tableEnd || offset > len(data) {
			return nil, fmt.Errorf("invalid PalmDB record offset")
		}
		if i > 0 && offset < offsets[i-1] {
			return nil, fmt.Errorf("PalmDB record offsets are not ordered")
		}
		offsets[i] = offset
	}
	offsets[recordCount] = len(data)
	records := make([][]byte, 0, recordCount)
	for i := 0; i < recordCount; i++ {
		if offsets[i+1] < offsets[i] {
			return nil, fmt.Errorf("invalid PalmDB record range")
		}
		records = append(records, data[offsets[i]:offsets[i+1]])
	}
	return records, nil
}

func decompressPalmDOC(data []byte) ([]byte, error) {
	out := make([]byte, 0, len(data)*2)
	for i := 0; i < len(data); i++ {
		c := data[i]
		switch {
		case c == 0:
			out = append(out, 0)
		case c <= 8:
			count := int(c)
			if i+1+count > len(data) {
				out = append(out, data[i+1:]...)
				return out, nil
			}
			out = append(out, data[i+1:i+1+count]...)
			i += count
		case c <= 0x7f:
			out = append(out, c)
		case c <= 0xbf:
			if i+1 >= len(data) {
				return out, nil
			}
			next := data[i+1]
			i++
			value := (uint16(c&0x3f) << 8) | uint16(next)
			distance := int(value >> 3)
			length := int(value&0x07) + 3
			if distance == 0 || distance > len(out) {
				continue
			}
			if distance >= length {
				start := len(out) - distance
				out = append(out, out[start:start+length]...)
			} else {
				for rem := length; rem > 0; {
					take := rem
					if take > distance {
						take = distance
					}
					start := len(out) - distance
					out = append(out, out[start:start+take]...)
					rem -= take
				}
			}
		default:
			out = append(out, ' ', c^0x80)
		}
	}
	return out, nil
}

func palmDatabaseNameBytes(data []byte) []byte {
	if len(data) < 32 {
		return nil
	}
	return bytes.Trim(data[:32], "\x00 ")
}

func mobiFullName(first []byte, mobiStart int, encoding uint32) string {
	if len(first) < mobiStart+0x4C {
		return ""
	}
	offset := int(binary.BigEndian.Uint32(first[mobiStart+0x44 : mobiStart+0x48]))
	length := int(binary.BigEndian.Uint32(first[mobiStart+0x48 : mobiStart+0x4C]))
	if offset <= 0 || length <= 0 || offset+length > len(first) {
		return ""
	}
	return cleanText(decodeText(first[offset:offset+length], encoding))
}

func parseEXTH(first []byte, exthStart int, header *palmDocHeader) {
	if exthStart < 0 || len(first) < exthStart+12 {
		return
	}
	if string(first[exthStart:exthStart+4]) != "EXTH" {
		return
	}
	count := int(binary.BigEndian.Uint32(first[exthStart+8 : exthStart+12]))
	offset := exthStart + 12
	var authors []string
	for i := 0; i < count && offset+8 <= len(first); i++ {
		recType := binary.BigEndian.Uint32(first[offset : offset+4])
		recLen := int(binary.BigEndian.Uint32(first[offset+4 : offset+8]))
		if recLen < 8 || offset+recLen > len(first) {
			break
		}
		data := first[offset+8 : offset+recLen]
		offset += recLen
		switch recType {
		case 100: // Author
			if a := cleanText(decodeText(data, header.Encoding)); a != "" {
				authors = append(authors, a)
			}
		case 101: // Publisher
			if p := cleanText(decodeText(data, header.Encoding)); p != "" {
				header.Publisher = p
			}
		case 103: // Description
			if d := cleanHTMLText(decodeText(data, header.Encoding)); d != "" {
				header.Description = d
			}
		case 104: // ISBN
			if isbn := cleanText(decodeText(data, header.Encoding)); isbn != "" {
				if header.Identifiers == nil {
					header.Identifiers = map[string]string{}
				}
				header.Identifiers["isbn"] = isbn
			}
		case 105: // Subject
			if s := cleanText(decodeText(data, header.Encoding)); s != "" {
				header.Subjects = append(header.Subjects, s)
			}
		case 106: // Publishing date
			if d := cleanText(decodeText(data, header.Encoding)); d != "" {
				header.Date = d
			}
		case 113, 504: // ASIN
			if asin := cleanText(decodeText(data, header.Encoding)); asin != "" {
				if header.Identifiers == nil {
					header.Identifiers = map[string]string{}
				}
				header.Identifiers["asin"] = asin
			}
		case 121: // KF8 boundary offset
			if len(data) == 4 {
				v := binary.BigEndian.Uint32(data)
				if v != 0xffffffff && v > 0 {
					header.KF8Boundary = v
				}
			}
		case 129: // KF8 cover URI (e.g. kindle:embed:000H)
			rawURI := strings.TrimSpace(string(data))
			if sub := kindleRefRegex.FindStringSubmatch(rawURI); len(sub) >= 2 {
				if idx, err := strconv.ParseInt(sub[1], 32, 32); err == nil && idx > 0 {
					header.CoverKindleIdx = int(idx)
				}
			}
		case 201: // Cover offset (relative to FirstImageIndex)
			if len(data) == 4 {
				v := binary.BigEndian.Uint32(data)
				if v != 0xffffffff {
					header.CoverOffset = int(v)
				}
			}
		case 202: // Thumbnail offset fallback
			if len(data) == 4 && header.CoverOffset < 0 {
				v := binary.BigEndian.Uint32(data)
				if v != 0xffffffff {
					header.CoverOffset = int(v)
				}
			}
		case 503: // Updated title
			if t := cleanText(decodeText(data, header.Encoding)); t != "" {
				header.Title = t
			}
		case 524: // Language tag
			if l := cleanText(decodeText(data, header.Encoding)); l != "" {
				header.Language = l
			}
		}
	}
	if len(authors) > 0 {
		header.Author = strings.Join(authors, ", ")
	}
}

func mobiLocaleToISO(locale uint32) string {
	switch byte(locale & 0xff) {
	case 0x09:
		return "en"
	case 0x2a:
		return "vi"
	case 0x11:
		return "ja"
	case 0x12:
		return "ko"
	case 0x04:
		return "zh"
	case 0x0c:
		return "fr"
	case 0x07:
		return "de"
	case 0x0a:
		return "es"
	case 0x10:
		return "it"
	case 0x16:
		return "pt"
	case 0x19:
		return "ru"
	case 0x01:
		return "ar"
	case 0x1e:
		return "th"
	case 0x21:
		return "id"
	case 0x39:
		return "hi"
	default:
		return ""
	}
}
