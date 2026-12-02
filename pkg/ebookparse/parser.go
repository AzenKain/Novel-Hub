package ebookparse

const RawFileContentPath = "__novelhub_raw_file__"

type BookMetadata struct {
	Title            string
	Author           string
	Description      string
	Publisher        string
	Language         string
	Date             string
	Subjects         []string
	Series           string
	SeriesIndex      string
	CoverData        []byte
	CoverType        string
	MetadataJSON     string
	ReadingDirection string
	IsDefaultCover   bool
}

type ChapterData struct {
	Title       string
	Content     string
	ContentPath string
	Index       int
}

type BookData struct {
	Metadata BookMetadata
	Chapters []ChapterData
}

type Parser interface {
	ParseMetadata(filePath string) (*BookMetadata, error)

	ParseSpine(filePath string) ([]ChapterData, error)

	ParseBook(filePath string) (*BookData, error)

	GetChapterContent(filePath, contentPath string) (string, error)

	GetAsset(filePath, assetPath string) ([]byte, error)

	ListImages(filePath string) ([]string, error)

	SaveOriginalMetadataAndFix(filePath string, meta *BookMetadata) error
}

// PlainTextExtractor is optionally implemented by raw-file parsers (such as PDF)
// to provide reflowed plain-text sections for full-text search indexing.
type PlainTextExtractor interface {
	ExtractPlainTextChapters(filePath string) ([]ChapterData, error)
}

// SpineMetadataExtractor is optionally implemented by parsers that can return both
// metadata and spine chapters from a single open/parse pass.
type SpineMetadataExtractor interface {
	ParseMetadataAndSpine(filePath string) (*BookMetadata, []ChapterData, error)
}

// BatchAssetExtractor is optionally implemented by parsers that can read multiple
// embedded assets from a single file open / archive parse pass.
type BatchAssetExtractor interface {
	GetAssets(filePath string, assetPaths []string) (map[string][]byte, error)
}
