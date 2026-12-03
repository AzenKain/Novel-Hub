package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"novelhub/pkg/database"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"golang.org/x/sync/singleflight"

	"novelhub/internal/dtos/request"
	"novelhub/internal/dtos/response"
	"novelhub/internal/models"
	"novelhub/internal/repositories"
	"novelhub/pkg/apperrors"
	"novelhub/pkg/cache"
	"novelhub/pkg/config"
	"novelhub/pkg/constants"
	"novelhub/pkg/convert"
	"novelhub/pkg/ebookparse"
	"novelhub/pkg/griddoc"
	"novelhub/pkg/jsonx"
	"novelhub/pkg/worker"
)

type BookService interface {
	GetBook(ctx context.Context, id string) (*models.BookEntity, error)
	GetBookSeriesContext(ctx context.Context, bookID string, claims *response.JWTClaims) (*response.BookSeriesContextResponse, error)
	SearchBooks(ctx context.Context, libraryID *string, search *string, nav, collection, chip, facet, facetID string, sort string, cursor string, limit int64, userID string) ([]*models.BookEntity, error)
	SearchSmartFilterBooks(ctx context.Context, libraryID *string, rules []request.SmartFilterRuleItemDto, cursor *time.Time, cursorID string, limit int64, userID string) ([]*models.BookEntity, error)
	SearchSmartFilterBooksByFilter(ctx context.Context, filterID string, userID string, queryDto *request.SearchBookDto, claims *response.JWTClaims) (*response.CursorPaginatedResponse, error)
	SearchBooksPage(ctx context.Context, queryDto *request.SearchBookDto, claims *response.JWTClaims) (*response.CursorPaginatedResponse, error)
	GetBookWithAccess(ctx context.Context, id string, claims *response.JWTClaims) (*response.BookResponse, error)
	GetBookFileForDownload(ctx context.Context, bookID string, fileID string, claims *response.JWTClaims) (string, string, error)
	ListBookFilesWithAccess(ctx context.Context, bookID string, claims *response.JWTClaims) ([]*response.BookFileResponse, error)
	ListChaptersWithAccess(ctx context.Context, bookID string, claims *response.JWTClaims) ([]*response.ChapterResponse, error)
	SearchInBookWithAccess(ctx context.Context, bookID string, query string, claims *response.JWTClaims) ([]*response.BookSearchSnippetResponse, error)

	ListChapters(ctx context.Context, bookID string) ([]*models.ChapterEntity, error)
	GetBookFilePath(ctx context.Context, bookID string) (string, error)
	GetBookFile(ctx context.Context, bookID string, fileID string) (*models.BookFileEntity, error)
	ListBookFiles(ctx context.Context, bookID string) ([]*models.BookFileEntity, error)
	UploadBookFiles(ctx context.Context, bookID string, files []*multipart.FileHeader) (*models.BookFileUploadResult, error)
	ProcessSingleLocalFile(ctx context.Context, bookID string, filename string, localFilePath string) error
	ExtractMetadata(ctx context.Context, bookID string) error
	SearchDeep(ctx context.Context, query string, limit, offset int64, claims *response.JWTClaims) ([]*response.FTSResultResponse, error)
	SearchInBook(ctx context.Context, bookID string, query string) ([]*models.BookSearchSnippet, error)
	GetDuplicates(ctx context.Context) ([]*models.DuplicateFileEntity, error)
	GetDuplicateGroups(ctx context.Context) ([]*response.DuplicateGroupResponse, error)
	PotentialDuplicateBooks(ctx context.Context) ([]*response.PotentialDuplicateResponse, error)
	MergeBooks(ctx context.Context, sourceID string, targetID string) error
	DeleteBookFile(ctx context.Context, fileID string) error
	UpdateMetadata(ctx context.Context, bookID string, req *request.UpdateBookMetadataDto) error
	GetReaderBootstrap(ctx context.Context, bookID string, fileID string) (*models.ReaderBootstrapEntity, error)
	GetReaderBootstrapWithAccess(ctx context.Context, bookID string, fileID string, claims *response.JWTClaims) (*response.ReaderBootstrapResponse, error)
	GetChapterHTML(ctx context.Context, bookID string, chapterID string, fileID string) (string, error)
	GetMediaOverlay(ctx context.Context, bookID string, chapterID string, fileID string) (*response.MediaOverlayResponse, error)
	GetPresentationDeck(ctx context.Context, bookID string, fileID string) (*response.DeckDocumentResponse, error)
	GetSpreadsheet(ctx context.Context, bookID string, fileID string, sheet *int, rowStart int, rowLimit int) (*response.GridDocumentResponse, error)
	GetWordDocument(ctx context.Context, bookID string, fileID string) (*response.WordDocumentResponse, error)
	GetAsset(ctx context.Context, bookID string, assetPath string, fileID string) (*models.ReaderAssetEntity, error)
	ListImages(ctx context.Context, bookID string, fileID string) ([]string, error)
	UpdateCover(ctx context.Context, bookID string, input request.UpdateCoverDto) (string, error)
	GetBookCoverPath(ctx context.Context, bookID string, claims *response.JWTClaims) (string, error)
	ValidateBookEPUB(ctx context.Context, bookID string, fileID string, claims *response.JWTClaims) (*response.ValidationReportResponse, error)
	RepairBookEPUB(ctx context.Context, bookID string, fileID string, req *request.RepairBookRequest, claims *response.JWTClaims) (*response.BookRepairResponse, error)
	ExecuteBatchRepairBooksJob(ctx context.Context, payloadJSON string) error
	AutoEnrichBook(ctx context.Context, bookID string) error
	BatchEnrichBooks(ctx context.Context) error
	QueueBatchEnrichBooks(ctx context.Context) (string, error)
	ProxyCover(ctx context.Context, coverURL string) ([]byte, string, error)
	ArchiveBook(ctx context.Context, id string, archived bool) error
	DeleteBook(ctx context.Context, id string) error
	SendBookToEmail(ctx context.Context, bookID string, recipientEmail string, claims *response.JWTClaims) error
	ExecuteSendBookEmailJob(ctx context.Context, payloadJSON string) error
	ConvertBook(ctx context.Context, bookID string, fileID string, targetFormat string) (string, error)
	BulkConvertBooks(ctx context.Context, items []request.BulkConvertItemDto) ([]string, error)
	ExecuteConvertBookJob(ctx context.Context, payloadJSON string) error

	BulkDeleteBooks(ctx context.Context, dto *request.BulkDeleteBooksDto, claims *response.JWTClaims) (*response.BulkOperationResponse, error)
	BulkMoveBooks(ctx context.Context, dto *request.BulkMoveBooksDto, claims *response.JWTClaims) (*response.BulkOperationResponse, error)
	BulkAssignCollections(ctx context.Context, dto *request.BulkAssignCollectionsDto, claims *response.JWTClaims) (*response.BulkOperationResponse, error)
	BulkAddTags(ctx context.Context, dto *request.BulkAddTagsDto, claims *response.JWTClaims) (*response.BulkOperationResponse, error)
	BulkUpdateMetadata(ctx context.Context, dto *request.BulkUpdateMetadataDto, claims *response.JWTClaims) (*response.BulkOperationResponse, error)

	SetWebhookService(webhook WebhookService)

	CanReadBook(ctx context.Context, book *models.BookEntity, claims *response.JWTClaims) bool
	CanDownloadBook(ctx context.Context, book *models.BookEntity, claims *response.JWTClaims) bool
	CanUpdateBook(ctx context.Context, book *models.BookEntity, claims *response.JWTClaims) bool
	CanRepairBook(ctx context.Context, book *models.BookEntity, claims *response.JWTClaims) bool
	CanDeleteBook(ctx context.Context, book *models.BookEntity, claims *response.JWTClaims) bool
	FilterReadableBooks(ctx context.Context, books []*models.BookEntity, claims *response.JWTClaims) ([]*models.BookEntity, bool)
	SafeDownloadFilename(title string, ext string) string
}

type cachedGridWorkbook struct {
	key string
	wb  *griddoc.Workbook
}

type cachedGridDTO struct {
	key string
	dto *response.GridDocumentResponse
}

type cachedPresentationDeck struct {
	key string
	dto *response.DeckDocumentResponse
}

type cachedWordDocument struct {
	key string
	dto *response.WordDocumentResponse
}

type bookService struct {
	bookRepo       repositories.BookDBRepository
	featureRepo    repositories.FeatureRepository
	libraryRepo    repositories.LibraryRepository
	fileRepo       repositories.BookFileRepository
	parsers        ebookparse.Registry
	txManager      database.TxManager
	settings       SettingsService
	permissions    PermissionCache
	jobQueue       *worker.Queue
	webhookService WebhookService
	assetCache     cache.ByteCache
	gridWbMu       sync.Mutex
	gridWbLRU      []cachedGridWorkbook
	gridWbSFG      singleflight.Group
	gridDTOMu      sync.Mutex
	gridDTOLRU     []cachedGridDTO
	deckMu         sync.Mutex
	deckLRU        []cachedPresentationDeck
	deckSFG        singleflight.Group
	wordMu         sync.Mutex
	wordLRU        []cachedWordDocument
	wordSFG        singleflight.Group
	convertMu      sync.Map
}

func NewBookService(repo repositories.BookDBRepository, featureRepo repositories.FeatureRepository, libraryRepo repositories.LibraryRepository, fileRepo repositories.BookFileRepository, parsers ebookparse.Registry, txManager database.TxManager, settings SettingsService, permissions PermissionCache, jobQueue *worker.Queue, assetCache cache.ByteCache) BookService {
	return &bookService{
		bookRepo:    repo,
		featureRepo: featureRepo,
		libraryRepo: libraryRepo,
		fileRepo:    fileRepo,
		parsers:     parsers,
		txManager:   txManager,
		settings:    settings,
		permissions: permissions,
		jobQueue:    jobQueue,
		assetCache:  assetCache,
	}
}

func (s *bookService) SetWebhookService(webhook WebhookService) {
	s.webhookService = webhook
}

func (s *bookService) GetBook(ctx context.Context, id string) (*models.BookEntity, error) {
	book, err := s.bookRepo.GetBook(ctx, id)
	if err != nil {
		return nil, err
	}
	s.enrichBook(ctx, book)
	return book, nil
}

func (s *bookService) SearchBooks(ctx context.Context, libraryID *string, search *string, nav, collection, chip, facet, facetID string, sort string, cursor string, limit int64, userID string) ([]*models.BookEntity, error) {
	if limit <= 0 || limit > 100 {
		limit = 18
	}
	books, err := s.bookRepo.SearchBooks(ctx, libraryID, search, nav, collection, chip, facet, facetID, sort, cursor, limit, userID)
	if err != nil {
		return nil, err
	}
	s.enrichBooks(ctx, books)
	return books, nil
}

func (s *bookService) SearchSmartFilterBooks(ctx context.Context, libraryID *string, rules []request.SmartFilterRuleItemDto, cursor *time.Time, cursorID string, limit int64, userID string) ([]*models.BookEntity, error) {
	if limit <= 0 || limit > 100 {
		limit = 18
	}
	books, err := s.bookRepo.SearchSmartFilterBooks(ctx, libraryID, rules, cursor, cursorID, limit, userID)
	if err != nil {
		return nil, err
	}
	s.enrichBooks(ctx, books)
	return books, nil
}

func (s *bookService) SearchSmartFilterBooksByFilter(ctx context.Context, filterID string, userID string, queryDto *request.SearchBookDto, claims *response.JWTClaims) (*response.CursorPaginatedResponse, error) {
	filter, err := s.featureRepo.GetSmartFilter(ctx, filterID, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperrors.New(apperrors.ErrNotFound, "Smart filter not found")
		}
		return nil, err
	}

	var rules []request.SmartFilterRuleItemDto
	if err := jsonx.Unmarshal([]byte(filter.RulesJson), &rules); err != nil {
		return nil, apperrors.New(apperrors.ErrInternalError, "Failed to parse filter rules")
	}

	var cursorTime *time.Time
	var cursorID string
	if queryDto.Cursor != "" {
		if parts := strings.SplitN(queryDto.Cursor, "|", 2); len(parts) == 2 {
			if t, err := time.Parse(time.RFC3339Nano, parts[0]); err == nil {
				cursorTime = &t
				cursorID = parts[1]
			}
		} else if t, err := time.Parse(time.RFC3339Nano, queryDto.Cursor); err == nil {
			cursorTime = &t
		}
	}

	var libID *string
	if queryDto.LibraryID != "" {
		libID = &queryDto.LibraryID
	}

	books, err := s.SearchSmartFilterBooks(ctx, libID, rules, cursorTime, cursorID, int64(queryDto.Limit), userID)
	if err != nil {
		return nil, err
	}

	filtered, allowed := s.FilterReadableBooks(ctx, books, claims)
	if !allowed {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "Access denied")
	}

	var nextCursor string
	if len(books) >= int(queryDto.Limit) && len(books) > 0 {
		last := books[len(books)-1]
		nextCursor = last.CreatedAt.Format(time.RFC3339Nano) + "|" + last.ID
	}

	var nextPtr *string
	if nextCursor != "" {
		nextPtr = &nextCursor
	}

	return &response.CursorPaginatedResponse{
		Status:     true,
		Data:       models.BookEntitiesToResponse(filtered),
		NextCursor: nextPtr,
	}, nil
}

func (s *bookService) SearchBooksPage(ctx context.Context, queryDto *request.SearchBookDto, claims *response.JWTClaims) (*response.CursorPaginatedResponse, error) {
	var libID *string
	if queryDto.LibraryID != "" {
		libID = &queryDto.LibraryID
	}
	var searchStr *string
	if queryDto.Search != "" {
		searchStr = &queryDto.Search
	}

	var userID string
	if claims != nil && claims.UId != "" && claims.UId != "0" {
		userID = claims.UId
	}

	books, err := s.SearchBooks(ctx, libID, searchStr, queryDto.Nav, queryDto.Collection, queryDto.Chip, queryDto.Facet, queryDto.FacetID, queryDto.Sort, queryDto.Cursor, int64(queryDto.Limit), userID)
	if err != nil {
		return nil, err
	}

	filtered, allowed := s.FilterReadableBooks(ctx, books, claims)
	if !allowed {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "Login required")
	}

	var nextCursor string
	if len(books) >= int(queryDto.Limit) && len(books) > 0 {
		last := books[len(books)-1]
		switch queryDto.Sort {
		case "title_az":
			nextCursor = convert.EncodeCursor(last.Title, last.ID)
		case "series_order":
			seriesList, _ := s.bookRepo.GetBookSeries(ctx, last.ID)
			var seriesName string
			var seriesIndex string
			if len(seriesList) > 0 {
				seriesName = seriesList[0].SeriesName
				if seriesList[0].SeriesIndex != nil {
					seriesIndex = *seriesList[0].SeriesIndex
				}
			}
			nextCursor = convert.EncodeCursor(seriesName+"|"+seriesIndex, last.ID)
		default:
			nextCursor = last.CreatedAt.Format(time.RFC3339Nano) + "|" + last.ID
		}
	}

	var nextPtr *string
	if nextCursor != "" {
		nextPtr = &nextCursor
	}

	return &response.CursorPaginatedResponse{
		Status:     true,
		Data:       models.BookEntitiesToResponse(filtered),
		NextCursor: nextPtr,
	}, nil
}

func (s *bookService) GetBookWithAccess(ctx context.Context, id string, claims *response.JWTClaims) (*response.BookResponse, error) {
	book, err := s.GetBook(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperrors.New(apperrors.ErrNotFound, "Book not found")
		}
		return nil, err
	}
	if !s.CanReadBook(ctx, book, claims) {
		return nil, apperrors.New(apperrors.ErrForbidden, "You do not have access to this book")
	}
	return book.ToResponse(), nil
}

func (s *bookService) GetBookFileForDownload(ctx context.Context, bookID string, fileID string, claims *response.JWTClaims) (string, string, error) {
	book, err := s.GetBook(ctx, bookID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", "", apperrors.New(apperrors.ErrNotFound, "Book not found")
		}
		return "", "", err
	}
	if !s.CanDownloadBook(ctx, book, claims) {
		return "", "", apperrors.New(apperrors.ErrForbidden, "Downloads are not allowed")
	}

	file, err := s.GetBookFile(ctx, bookID, fileID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", "", apperrors.New(apperrors.ErrNotFound, "Book file not found")
		}
		return "", "", err
	}
	_ = s.featureRepo.UpsertBookDownloadStats(ctx, bookID, 1)

	ext := ebookparse.FileExtension(file.Format, file.Path)
	downloadName := s.SafeDownloadFilename(book.Title, ext)
	return file.Path, downloadName, nil
}

func (s *bookService) ListBookFilesWithAccess(ctx context.Context, bookID string, claims *response.JWTClaims) ([]*response.BookFileResponse, error) {
	book, err := s.GetBook(ctx, bookID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperrors.New(apperrors.ErrNotFound, "Book not found")
		}
		return nil, err
	}
	if !s.CanReadBook(ctx, book, claims) {
		return nil, apperrors.New(apperrors.ErrForbidden, "You do not have access to this book")
	}
	files, err := s.ListBookFiles(ctx, bookID)
	if err != nil {
		return nil, err
	}
	return models.BookFileEntitiesToResponse(files), nil
}

func (s *bookService) ListChaptersWithAccess(ctx context.Context, bookID string, claims *response.JWTClaims) ([]*response.ChapterResponse, error) {
	book, err := s.GetBook(ctx, bookID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperrors.New(apperrors.ErrNotFound, "Book not found")
		}
		return nil, err
	}
	if !s.CanReadBook(ctx, book, claims) {
		return nil, apperrors.New(apperrors.ErrForbidden, "You do not have access to this book")
	}
	chapters, err := s.ListChapters(ctx, bookID)
	if err != nil {
		return nil, err
	}
	return models.ChapterEntitiesToResponse(chapters), nil
}

func (s *bookService) SearchInBookWithAccess(ctx context.Context, bookID string, query string, claims *response.JWTClaims) ([]*response.BookSearchSnippetResponse, error) {
	publicSettings, err := s.settings.Public(ctx)
	if err != nil {
		return nil, err
	}
	if publicSettings == nil || !publicSettings.EnableInBookSearch {
		return nil, apperrors.New(apperrors.ErrForbidden, "in-book search is disabled by system administrator")
	}

	book, err := s.GetBook(ctx, bookID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperrors.New(apperrors.ErrNotFound, "Book not found")
		}
		return nil, err
	}
	if !s.CanReadBook(ctx, book, claims) {
		return nil, apperrors.New(apperrors.ErrForbidden, "You do not have access to this book")
	}

	results, err := s.SearchInBook(ctx, bookID, query)
	if err != nil {
		return nil, err
	}
	return models.BookSearchSnippetsToResponse(results), nil
}

func (s *bookService) enrichBooks(ctx context.Context, books []*models.BookEntity) {
	if len(books) == 0 {
		return
	}

	var missingFilesBookIDs []string
	var missingAuthorIDs []string
	authorIDMap := make(map[string]bool)

	for _, book := range books {
		if book == nil {
			continue
		}
		if book.Files == nil {
			missingFilesBookIDs = append(missingFilesBookIDs, book.ID)
		}
		if book.AuthorName == nil && book.AuthorID != nil && *book.AuthorID != "" {
			if !authorIDMap[*book.AuthorID] {
				authorIDMap[*book.AuthorID] = true
				missingAuthorIDs = append(missingAuthorIDs, *book.AuthorID)
			}
		}
	}

	if len(missingFilesBookIDs) == 0 && len(missingAuthorIDs) == 0 {
		return
	}

	filesByBookID := make(map[string][]*models.BookFileEntity)
	if len(missingFilesBookIDs) > 0 {
		if files, err := s.bookRepo.GetFilesByBookIDs(ctx, missingFilesBookIDs); err == nil {
			for _, f := range files {
				if f != nil {
					filesByBookID[f.BookID] = append(filesByBookID[f.BookID], f)
				}
			}
		}
	}

	authorNameByID := make(map[string]string)
	if len(missingAuthorIDs) > 0 {
		if authors, err := s.bookRepo.GetAuthorsByIDs(ctx, missingAuthorIDs); err == nil {
			for _, a := range authors {
				if a != nil && a.Name != "" {
					authorNameByID[a.ID] = a.Name
				}
			}
		}
	}

	for _, book := range books {
		if book == nil {
			continue
		}
		if book.Files == nil {
			if files, ok := filesByBookID[book.ID]; ok {
				book.Files = files
			} else {
				book.Files = []*models.BookFileEntity{}
			}
		}
		if book.AuthorName == nil && book.AuthorID != nil && *book.AuthorID != "" {
			if name, ok := authorNameByID[*book.AuthorID]; ok {
				authorName := name
				book.AuthorName = &authorName
				continue
			}
		}
		if book.AuthorName == nil && book.MetadataJSON != nil && *book.MetadataJSON != "" {
			var meta struct {
				Creator  string   `json:"creator"`
				Creators []string `json:"creators"`
			}
			if err := jsonx.UnmarshalString(*book.MetadataJSON, &meta); err == nil {
				authorName := strings.TrimSpace(meta.Creator)
				if authorName == "" && len(meta.Creators) > 0 {
					authorName = strings.Join(meta.Creators, ", ")
				}
				if authorName != "" {
					book.AuthorName = &authorName
				}
			}
		}
	}
}

func (s *bookService) enrichBook(ctx context.Context, book *models.BookEntity) {
	if book == nil {
		return
	}
	s.enrichBooks(ctx, []*models.BookEntity{book})
}

func (s *bookService) ListChapters(ctx context.Context, bookID string) ([]*models.ChapterEntity, error) {
	return s.bookRepo.ListChaptersByBook(ctx, bookID)
}

func (s *bookService) preferReadableFile(files []*models.BookFileEntity) *models.BookFileEntity {
	if len(files) == 0 {
		return nil
	}
	for _, file := range files {
		if s.isReadableFile(file) && strings.EqualFold(file.Format, "epub") {
			return file
		}
	}
	for _, file := range files {
		if s.isReadableFile(file) {
			return file
		}
	}
	return files[0]
}

func (s *bookService) isReadableFile(file *models.BookFileEntity) bool {
	if file == nil {
		return false
	}
	if s.parsers.HasFormat(file.Format) {
		return true
	}
	return s.parsers.HasPath(file.Path)
}

func (s *bookService) parserForFile(file *models.BookFileEntity) (ebookparse.Parser, error) {
	if file == nil {
		return nil, fmt.Errorf("book file is nil")
	}
	return s.parsers.Parser(file.Format, file.Path)
}

func isAllowedBookFormat(ext string) bool {
	return ebookparse.IsAllowedBookFormat(ext)
}

func (s *bookService) ExtractMetadata(ctx context.Context, bookID string) error {
	book, err := s.bookRepo.GetBook(ctx, bookID)
	if err != nil {
		return err
	}

	files, err := s.bookRepo.GetFilesByBookId(ctx, bookID)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("no files found for book %s", bookID)
	}

	file := s.preferReadableFile(files)
	filePath := file.Path
	meta := &ebookparse.BookMetadata{}
	var spine []ebookparse.ChapterData
	parser, parserErr := s.parserForFile(file)
	if parserErr == nil {
		if combined, ok := parser.(ebookparse.SpineMetadataExtractor); ok {
			if parsedMeta, parsedSpine, err := combined.ParseMetadataAndSpine(filePath); err == nil {
				if parsedMeta != nil {
					meta = parsedMeta
				}
				spine = parsedSpine
			}
		} else {
			parsed, err := parser.ParseMetadata(filePath)
			if err == nil && parsed != nil {
				meta = parsed
			}
		}
		if len(meta.CoverData) == 0 {
			if coverData, coverType, err := fallbackCoverFromImages(parser, filePath, file.Format); err == nil {
				meta.CoverData = coverData
				meta.CoverType = coverType
			}
		}
	}

	if meta.Title != "" {
		book.Title = meta.Title
	}
	if meta.Description != "" {
		book.Description = &meta.Description
	}
	if meta.MetadataJSON != "" {
		book.MetadataJSON = &meta.MetadataJSON
	} else if book.MetadataJSON == nil || *book.MetadataJSON == "" {
		fallback := map[string]string{
			"title":  book.Title,
			"format": file.Format,
		}
		if meta.ReadingDirection != "" {
			fallback["readingDirection"] = meta.ReadingDirection
		}
		fallbackJSON, _ := jsonx.MarshalString(fallback)
		book.MetadataJSON = &fallbackJSON
	}

	if len(meta.CoverData) > 0 {
		ext := coverExtFromContent(meta.CoverType, meta.CoverData)
		ext, meta.CoverData = s.optimizeCoverIfEnabled(ctx, ext, meta.CoverData)
		if coverURL, _, err := s.fileRepo.SaveCover(ctx, bookID, ext, meta.CoverData); err == nil {
			book.CoverURL = &coverURL
		} else {
			log.Warn().Err(err).Str("book_id", bookID).Msg("failed to save extracted cover")
		}
	}

	if parserErr == nil && len(spine) == 0 {
		if parsed, err := parser.ParseSpine(filePath); err == nil {
			spine = parsed
		}
	}

	tx, err := s.txManager.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	txRepo := s.bookRepo.WithTx(tx)

	if meta.Author != "" {
		if authorID, err := ensureAuthor(ctx, txRepo, meta.Author); err == nil && authorID != "" {
			book.AuthorID = &authorID
		}
	}

	if len(spine) > 0 {
		_ = txRepo.DeleteChaptersByBook(ctx, bookID)
		for _, ch := range spine {
			contentPath := ch.ContentPath
			chapter := &models.ChapterEntity{
				ID:           uuid.Must(uuid.NewV7()).String(),
				BookID:       bookID,
				Title:        ch.Title,
				ContentPath:  &contentPath,
				ChapterIndex: int64(ch.Index),
			}
			if err := txRepo.CreateChapter(ctx, chapter); err != nil {
				return err
			}
		}
	}

	book.Status = "ready"
	if err := txRepo.UpdateBook(ctx, book); err != nil {
		return err
	}

	if err := s.syncParsedMetadata(ctx, txRepo, book.ID, meta); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}
	txRepo.FlushCache(ctx)

	var settings *models.PublicSettings
	if s.settings != nil {
		if pub, err := s.settings.Public(ctx); err == nil {
			settings = pub
		}
	}
	if settings != nil && settings.EnableAutoEnrich {
		go func() {
			ctxBg, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err := s.AutoEnrichBook(ctxBg, bookID); err != nil {
				log.Warn().Err(err).Str("book_id", bookID).Msg("failed to auto-enrich book metadata on import")
			}
		}()
	}

	return nil
}

func (s *bookService) syncParsedMetadata(ctx context.Context, repo repositories.BookDBRepository, bookID string, meta *ebookparse.BookMetadata) error {
	if meta == nil {
		return nil
	}
	if err := repo.ClearBookSeries(ctx, bookID); err != nil {
		return err
	}
	if meta.Series != "" {
		series, err := repo.GetSeriesByName(ctx, meta.Series)
		if err != nil {
			series = &models.SeriesEntity{ID: uuid.Must(uuid.NewV7()).String(), Name: meta.Series}
			if err := repo.CreateSeries(ctx, series); err != nil {
				return err
			}
		}
		if series == nil || series.ID == "" {
			return fmt.Errorf("resolved series has no ID")
		}
		var index *string
		if meta.SeriesIndex != "" {
			index = &meta.SeriesIndex
		}
		if err := repo.LinkBookSeries(ctx, bookID, series.ID, index); err != nil {
			return err
		}
	}

	if err := repo.ClearBookPublishers(ctx, bookID); err != nil {
		return err
	}
	if meta.Publisher != "" {
		publisher, err := repo.GetPublisherByName(ctx, meta.Publisher)
		if err != nil {
			publisher = &models.PublisherEntity{ID: uuid.Must(uuid.NewV7()).String(), Name: meta.Publisher}
			if err := repo.CreatePublisher(ctx, publisher); err != nil {
				return err
			}
		}
		if publisher == nil || publisher.ID == "" {
			return fmt.Errorf("resolved publisher has no ID")
		}
		if err := repo.LinkBookPublisher(ctx, bookID, publisher.ID); err != nil {
			return err
		}
	}

	if err := repo.ClearBookLanguages(ctx, bookID); err != nil {
		return err
	}
	if meta.Language != "" {
		language, err := repo.GetLanguageByName(ctx, meta.Language)
		if err != nil {
			language = &models.LanguageEntity{ID: uuid.Must(uuid.NewV7()).String(), Name: meta.Language}
			if err := repo.CreateLanguage(ctx, language); err != nil {
				return err
			}
		}
		if language == nil || language.ID == "" {
			return fmt.Errorf("resolved language has no ID")
		}
		if err := repo.LinkBookLanguage(ctx, bookID, language.ID); err != nil {
			return err
		}
	}

	if err := repo.ClearBookTags(ctx, bookID); err != nil {
		return err
	}
	for _, tagName := range meta.Subjects {
		tagName = strings.TrimSpace(tagName)
		if tagName == "" {
			continue
		}
		tag, err := repo.GetTagByName(ctx, tagName)
		if err != nil {
			tag = &models.TagEntity{ID: uuid.Must(uuid.NewV7()).String(), Name: tagName}
			if err := repo.CreateTag(ctx, tag); err != nil {
				return err
			}
		}
		if tag == nil || tag.ID == "" {
			return fmt.Errorf("resolved tag has no ID")
		}
		if err := repo.AddBookTag(ctx, bookID, tag.ID); err != nil {
			return err
		}
	}
	return nil
}

func (s *bookService) SearchDeep(ctx context.Context, query string, limit, offset int64, claims *response.JWTClaims) ([]*response.FTSResultResponse, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}

	candidates, err := s.bookRepo.SearchFTS(ctx, query, 100, offset)
	if err != nil {
		return nil, err
	}
	bookIDs := make([]string, 0, len(candidates))
	seen := make(map[string]struct{}, len(candidates))
	for _, result := range candidates {
		if _, ok := seen[result.BookID]; !ok {
			seen[result.BookID] = struct{}{}
			bookIDs = append(bookIDs, result.BookID)
		}
	}
	books, err := s.bookRepo.GetBooksByIDs(ctx, bookIDs)
	if err != nil {
		return nil, err
	}
	booksByID := make(map[string]*models.BookEntity, len(books))
	for _, book := range books {
		if book != nil {
			booksByID[book.ID] = book
		}
	}

	claims = resolveClaims(claims)
	visible := make([]*models.FTSResultEntity, 0, min(int(limit), len(candidates)))
	for _, result := range candidates {
		book := booksByID[result.BookID]
		if book == nil || !s.CanReadBook(ctx, book, claims) {
			continue
		}
		if !s.permissions.CanRoles(claims.RoleIDs, claims.Roles, constants.PermBookSearchDeep, map[string]any{"library_id": book.LibraryID}) {
			continue
		}
		visible = append(visible, result)
		if int64(len(visible)) == limit {
			break
		}
	}
	return models.FTSResultEntitiesToResponse(visible), nil
}

func (s *bookService) GetDuplicates(ctx context.Context) ([]*models.DuplicateFileEntity, error) {
	return s.bookRepo.GetDuplicateFiles(ctx, 1000, 0)
}

func (s *bookService) GetDuplicateGroups(ctx context.Context) ([]*response.DuplicateGroupResponse, error) {
	details, err := s.bookRepo.GetDuplicateFileDetails(ctx, constants.MaxPaginationLimit)
	if err != nil {
		return nil, err
	}

	groupMap := make(map[string][]*response.DuplicateFileDetailResponse)
	hashOrder := make([]string, 0)

	for _, d := range details {
		if d == nil {
			continue
		}
		if _, exists := groupMap[d.Hash]; !exists {
			hashOrder = append(hashOrder, d.Hash)
		}
		groupMap[d.Hash] = append(groupMap[d.Hash], d.ToResponse())
	}

	result := make([]*response.DuplicateGroupResponse, 0, len(hashOrder))
	for _, h := range hashOrder {
		files := groupMap[h]
		if len(files) < 2 {
			continue
		}
		result = append(result, &response.DuplicateGroupResponse{
			Hash:           h,
			DuplicateCount: len(files),
			Files:          files,
		})
	}

	return result, nil
}

func (s *bookService) UpdateMetadata(ctx context.Context, bookID string, req *request.UpdateBookMetadataDto) error {
	book, err := s.bookRepo.GetBook(ctx, bookID)
	if err != nil {
		return err
	}

	tx, err := s.txManager.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	txRepo := s.bookRepo.WithTx(tx)

	var authorID *string
	if req.Author != "" {
		if id, err := ensureAuthor(ctx, txRepo, req.Author); err == nil && id != "" {
			authorID = &id
		}
	}

	book.Title = req.Title
	if req.Description != "" {
		book.Description = &req.Description
	} else {
		book.Description = nil
	}
	book.AuthorID = authorID
	if req.AgeRating != "" {
		book.AgeRating = req.AgeRating
	}

	if newJSON, err := mergeBookMetadataJSON(book.MetadataJSON, req); err == nil {
		book.MetadataJSON = &newJSON
	}

	err = txRepo.UpdateBook(ctx, book)
	if err != nil {
		return err
	}

	if err := s.syncParsedMetadata(ctx, txRepo, book.ID, &ebookparse.BookMetadata{
		Series:      req.Series,
		SeriesIndex: req.SeriesIndex,
		Publisher:   req.Publisher,
		Language:    req.Language,
		Subjects:    req.Subjects,
	}); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}
	txRepo.FlushCache(ctx)

	meta := &ebookparse.BookMetadata{
		Title:       req.Title,
		Author:      req.Author,
		Description: req.Description,
		Series:      req.Series,
		SeriesIndex: req.SeriesIndex,
		Publisher:   req.Publisher,
		Language:    req.Language,
		Subjects:    req.Subjects,
	}
	files, err := s.bookRepo.GetFilesByBookId(ctx, bookID)
	if err != nil {
		log.Warn().Err(err).Str("book_id", bookID).Msg("metadata source synchronization skipped: list files failed")
	} else if len(files) > 0 {
		for _, file := range files {
			parser, parserErr := s.parserForFile(file)
			if parserErr != nil {
				continue
			}
			if saveErr := parser.SaveOriginalMetadataAndFix(file.Path, meta); saveErr != nil {
				log.Error().Err(saveErr).Str("book_id", bookID).Str("path", file.Path).Msg("metadata source synchronization failed")
			}
		}
	}

	if s.webhookService != nil {
		if updatedBook, getErr := s.GetBook(ctx, bookID); getErr == nil && updatedBook != nil {
			s.webhookService.DispatchEvent(ctx, "metadata.updated", BuildBookWebhookPayload(updatedBook))
		}
	}

	return nil
}

func (s *bookService) GetReaderBootstrap(ctx context.Context, bookID string, fileID string) (*models.ReaderBootstrapEntity, error) {
	book, err := s.GetBook(ctx, bookID)
	if err != nil {
		return nil, err
	}
	if fileID != "" {
		file, err := s.GetBookFile(ctx, bookID, fileID)
		if err != nil {
			return nil, err
		}
		chapters, err := s.parseFileChapters(file)
		if err != nil {
			return nil, err
		}
		return &models.ReaderBootstrapEntity{Book: book, Chapters: chapters}, nil
	}
	chapters, err := s.ListChapters(ctx, bookID)
	if err != nil {
		return nil, err
	}
	if len(chapters) == 0 {
		file, fileErr := s.GetBookFile(ctx, bookID, "")
		if fileErr == nil && s.isReadableFile(file) {
			if parsedChapters, parseErr := s.parseFileChapters(file); parseErr == nil {
				chapters = parsedChapters
			}
		}
	}
	return &models.ReaderBootstrapEntity{Book: book, Chapters: chapters}, nil
}

func (s *bookService) GetReaderBootstrapWithAccess(ctx context.Context, bookID string, fileID string, claims *response.JWTClaims) (*response.ReaderBootstrapResponse, error) {
	book, err := s.GetBook(ctx, bookID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperrors.New(apperrors.ErrNotFound, "Book not found")
		}
		return nil, err
	}
	if !s.CanReadBook(ctx, book, claims) {
		return nil, apperrors.New(apperrors.ErrForbidden, "You do not have access to this book")
	}

	bootstrap, err := s.GetReaderBootstrap(ctx, bookID, fileID)
	if err != nil {
		return nil, err
	}
	return bootstrap.ToResponse(), nil
}

func (s *bookService) parseFileChapters(file *models.BookFileEntity) ([]*models.ChapterEntity, error) {
	parser, err := s.parserForFile(file)
	if err != nil {
		return nil, err
	}
	spine, err := parser.ParseSpine(file.Path)
	if err != nil {
		return nil, err
	}
	chapters := make([]*models.ChapterEntity, 0, len(spine))
	for _, ch := range spine {
		contentPath := ch.ContentPath
		chapters = append(chapters, &models.ChapterEntity{
			ID:           file.ID + ":" + strconv.Itoa(ch.Index),
			BookID:       file.BookID,
			Title:        ch.Title,
			ContentPath:  &contentPath,
			ChapterIndex: int64(ch.Index),
		})
	}
	return chapters, nil
}

func (s *bookService) GetChapterHTML(ctx context.Context, bookID string, chapterID string, fileID string) (string, error) {
	file, err := s.GetBookFile(ctx, bookID, fileID)
	if err != nil {
		return "", err
	}
	filePath := file.Path
	parser, err := s.parserForFile(file)
	if err != nil {
		return "", err
	}

	var contentPath string
	if fileID != "" {
		targetIndex, ok := fileChapterIndex(file.ID, chapterID)
		if !ok {
			return "", apperrors.New(apperrors.ErrNotFound, "Chapter not found")
		}
		spine, err := parser.ParseSpine(filePath)
		if err != nil {
			return "", err
		}
		for _, ch := range spine {
			if ch.Index == targetIndex {
				contentPath = ch.ContentPath
				break
			}
		}
	} else {
		if ch, cErr := s.bookRepo.GetChapter(ctx, chapterID); cErr == nil && ch != nil && ch.BookID == bookID {
			if ch.ContentPath != nil {
				contentPath = *ch.ContentPath
			}
		} else {
			chapters, err := s.ListChapters(ctx, bookID)
			if err != nil {
				return "", err
			}
			for _, ch := range chapters {
				if ch.ID == chapterID {
					if ch.ContentPath != nil {
						contentPath = *ch.ContentPath
					}
					break
				}
			}
		}
		if contentPath == "" && s.isReadableFile(file) {
			if index, ok := fileChapterIndex(file.ID, chapterID); ok {
				spine, err := parser.ParseSpine(filePath)
				if err == nil {
					for _, ch := range spine {
						if ch.Index == index {
							contentPath = ch.ContentPath
							break
						}
					}
				}
			}
		}
	}
	if contentPath == "" {
		return "", apperrors.New(apperrors.ErrNotFound, "Chapter not found")
	}

	if contentPath == ebookparse.RawFileContentPath {
		return rawFileReaderHTML(bookID, file.ID, file.Path), nil
	}

	if s.assetCache != nil {
		htmlKey := cache.BuildKey("reader", "chapter_html", config.GetBasePath(), bookID, file.ID, file.ModTime, contentPath, fileID)
		data, cacheErr := s.assetCache.GetOrLoad(htmlKey, func() ([]byte, error) {
			content, cerr := parser.GetChapterContent(filePath, contentPath)
			if cerr != nil {
				return nil, cerr
			}
			return []byte(rewriteReaderHTML(content, bookID, contentPath, fileID)), nil
		})
		if cacheErr != nil {
			return "", cacheErr
		}
		return string(data), nil
	}

	content, err := parser.GetChapterContent(filePath, contentPath)
	if err != nil {
		return "", err
	}

	return rewriteReaderHTML(content, bookID, contentPath, fileID), nil
}

func isActiveReaderAssetContent(contentType string, data []byte) bool {
	lowCT := strings.ToLower(contentType)
	if strings.Contains(lowCT, "html") || strings.Contains(lowCT, "javascript") || strings.Contains(lowCT, "ecmascript") || strings.Contains(lowCT, "svg") {
		return true
	}
	if len(data) > 0 && (strings.Contains(lowCT, "xml") || strings.HasPrefix(lowCT, "text/plain")) {
		head := data
		if len(head) > 512 {
			head = head[:512]
		}
		lowHead := strings.ToLower(string(head))
		if strings.Contains(lowHead, "<svg") || strings.Contains(lowHead, "<!doctype html") || strings.Contains(lowHead, "<html") || strings.Contains(lowHead, "<script") {
			return true
		}
	}
	return false
}

func (s *bookService) GetAsset(ctx context.Context, bookID string, assetPath string, fileID string) (*models.ReaderAssetEntity, error) {
	file, err := s.GetBookFile(ctx, bookID, fileID)
	if err != nil {
		return nil, err
	}
	contentType := readerAssetContentType(assetPath)
	if isActiveReaderAssetContent(contentType, nil) {
		return nil, apperrors.New(apperrors.ErrForbidden, "active reader assets are not served inline")
	}

	load := func() ([]byte, error) {
		parser, parserErr := s.parserForFile(file)
		if parserErr != nil {
			return nil, parserErr
		}
		return parser.GetAsset(file.Path, assetPath)
	}

	var data []byte
	if s.assetCache != nil && strings.HasPrefix(contentType, "image/") {
		data, err = s.assetCache.GetOrLoad(cache.BuildKey("asset", file.ID, file.ModTime, assetPath), load)
		if err != nil {
			return nil, err
		}
	} else if s.assetCache != nil && contentType == "text/css" {
		data, err = s.assetCache.GetOrLoad(cache.BuildKey("asset_css", file.ID, file.ModTime, assetPath), func() ([]byte, error) {
			raw, lerr := load()
			if lerr != nil {
				return nil, lerr
			}
			return []byte(scopeReaderCSS(string(raw))), nil
		})
		if err != nil {
			return nil, err
		}
		return &models.ReaderAssetEntity{
			Data:        data,
			ContentType: contentType,
		}, nil
	} else {
		data, err = load()
		if err != nil {
			return nil, err
		}
	}

	if contentType == "application/octet-stream" {
		contentType = http.DetectContentType(data)
		if isActiveReaderAssetContent(contentType, data) {
			return nil, apperrors.New(apperrors.ErrForbidden, "active reader assets are not served inline")
		}
	}

	if contentType == "text/css" {
		data = []byte(scopeReaderCSS(string(data)))
	}

	return &models.ReaderAssetEntity{
		Data:        data,
		ContentType: contentType,
	}, nil
}

func (s *bookService) ListImages(ctx context.Context, bookID string, fileID string) ([]string, error) {
	file, err := s.GetBookFile(ctx, bookID, fileID)
	if err != nil {
		return nil, err
	}
	parser, err := s.parserForFile(file)
	if err != nil {
		return []string{}, nil
	}
	return parser.ListImages(file.Path)
}

func (s *bookService) ArchiveBook(ctx context.Context, id string, archived bool) error {
	book, err := s.bookRepo.GetBook(ctx, id)
	if err != nil {
		return err
	}
	if archived {
		book.Status = "archived"
	} else if book.Status == "archived" {
		book.Status = "ready"
	}
	return s.bookRepo.UpdateBook(ctx, book)
}

func (s *bookService) DeleteBook(ctx context.Context, id string) error {
	book, _ := s.GetBook(ctx, id)

	tx, err := s.txManager.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	txRepo := s.bookRepo.WithTx(tx)
	if err := txRepo.DeleteFTSBook(ctx, id); err != nil {
		return err
	}
	if err := txRepo.DeleteBook(ctx, id); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	txRepo.FlushCache(ctx)

	if err := s.fileRepo.RemoveBookDir(ctx, id); err != nil {
		log.Warn().Err(err).Str("book_id", id).Msg("failed to remove book files")
	}
	if book != nil && s.webhookService != nil {
		s.webhookService.DispatchEvent(ctx, "book.deleted", BuildBookWebhookPayload(book))
	}
	return nil
}
