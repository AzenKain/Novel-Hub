package controllers

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"novelhub/pkg/apperrors"

	"github.com/gofiber/fiber/v3"

	"novelhub/internal/dtos/request"
	"novelhub/internal/dtos/response"
	"novelhub/internal/services"
	"novelhub/pkg/validator"
)

type ReaderController struct {
	bookService services.BookService
	settings    services.SettingsService
	permissions services.PermissionCache
}

func NewReaderController(bookService services.BookService, settings services.SettingsService, permissions services.PermissionCache) *ReaderController {
	return &ReaderController{
		bookService: bookService,
		settings:    settings,
		permissions: permissions,
	}
}

func (h *ReaderController) GetBootstrap(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	bookID := c.Params("id")
	fileDto := &request.BookFileQueryDto{}
	if err := validator.ValidateQueryDto(c, fileDto); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(response.CommonResponse{Status: false, Errors: err})
	}

	bootstrap, err := h.bookService.GetReaderBootstrapWithAccess(ctx, bookID, fileDto.FileID, getOptionalClaims(c))
	if err != nil {
		return apperrors.HandleError(c, err)
	}

	return c.JSON(response.CommonResponse{Status: true, Data: bootstrap})
}

func (h *ReaderController) GetChapter(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	bookID := c.Params("id")
	chapterID := decodeRouteParam(c.Params("chapterId"))
	book, err := h.bookService.GetBook(ctx, bookID)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	if !h.bookService.CanReadBook(ctx, book, getOptionalClaims(c)) {
		return c.Status(fiber.StatusForbidden).JSON(response.CommonResponse{Status: false, Message: "You do not have access to this book"})
	}

	fileDto := &request.BookFileQueryDto{}
	if err := validator.ValidateQueryDto(c, fileDto); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(response.CommonResponse{Status: false, Errors: err})
	}
	content, err := h.bookService.GetChapterHTML(ctx, bookID, chapterID, fileDto.FileID)
	if err != nil {
		return apperrors.HandleError(c, err)
	}

	c.Set("Content-Type", "text/html; charset=utf-8")
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Content-Security-Policy", "default-src 'none'; img-src 'self' data:; style-src 'unsafe-inline'; font-src 'self' data:")
	c.Set("Cache-Control", "private, max-age=3600")
	return c.SendString(content)
}

func (h *ReaderController) GetMediaOverlay(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	bookID := c.Params("id")
	chapterID := decodeRouteParam(c.Params("chapterId"))
	book, err := h.bookService.GetBook(ctx, bookID)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	if !h.bookService.CanReadBook(ctx, book, getOptionalClaims(c)) {
		return c.Status(fiber.StatusForbidden).JSON(response.CommonResponse{Status: false, Message: "You do not have access to this book"})
	}

	fileDto := &request.BookFileQueryDto{}
	if err := validator.ValidateQueryDto(c, fileDto); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(response.CommonResponse{Status: false, Errors: err})
	}
	overlay, err := h.bookService.GetMediaOverlay(ctx, bookID, chapterID, fileDto.FileID)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	return c.JSON(response.CommonResponse{Status: true, Data: overlay})
}

func (h *ReaderController) GetDeck(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	bookID := c.Params("id")
	book, err := h.bookService.GetBook(ctx, bookID)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	if !h.bookService.CanReadBook(ctx, book, getOptionalClaims(c)) {
		return c.Status(fiber.StatusForbidden).JSON(response.CommonResponse{Status: false, Message: "You do not have access to this book"})
	}

	fileDto := &request.BookFileQueryDto{}
	if err := validator.ValidateQueryDto(c, fileDto); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(response.CommonResponse{Status: false, Errors: err})
	}
	deck, err := h.bookService.GetPresentationDeck(ctx, bookID, fileDto.FileID)
	if err != nil {
		return apperrors.HandleError(c, err)
	}

	c.Set(fiber.HeaderCacheControl, "private, no-cache")
	return c.JSON(response.CommonResponse{Status: true, Data: deck})
}

func (h *ReaderController) GetWord(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	bookID := c.Params("id")
	book, err := h.bookService.GetBook(ctx, bookID)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	if !h.bookService.CanReadBook(ctx, book, getOptionalClaims(c)) {
		return c.Status(fiber.StatusForbidden).JSON(response.CommonResponse{Status: false, Message: "You do not have access to this book"})
	}

	fileDto := &request.BookFileQueryDto{}
	if err := validator.ValidateQueryDto(c, fileDto); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(response.CommonResponse{Status: false, Errors: err})
	}
	wordDoc, err := h.bookService.GetWordDocument(ctx, bookID, fileDto.FileID)
	if err != nil {
		return apperrors.HandleError(c, err)
	}

	c.Set(fiber.HeaderCacheControl, "private, no-cache")
	return c.JSON(response.CommonResponse{Status: true, Data: wordDoc})
}

func (h *ReaderController) GetGrid(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	bookID := c.Params("id")
	book, err := h.bookService.GetBook(ctx, bookID)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	if !h.bookService.CanReadBook(ctx, book, getOptionalClaims(c)) {
		return c.Status(fiber.StatusForbidden).JSON(response.CommonResponse{Status: false, Message: "You do not have access to this book"})
	}

	queryDto := &request.ReaderGridQueryDto{}
	if err := validator.ValidateQueryDto(c, queryDto); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(response.CommonResponse{Status: false, Errors: err})
	}
	grid, err := h.bookService.GetSpreadsheet(ctx, bookID, queryDto.FileID, queryDto.Sheet, queryDto.RowStart, queryDto.RowLimit)
	if err != nil {
		return apperrors.HandleError(c, err)
	}

	c.Set(fiber.HeaderCacheControl, "private, no-cache")
	return c.JSON(response.CommonResponse{Status: true, Data: grid})
}

func (h *ReaderController) GetFile(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	bookID := c.Params("id")
	book, err := h.bookService.GetBook(ctx, bookID)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	if !h.bookService.CanReadBook(ctx, book, getOptionalClaims(c)) {
		return c.Status(fiber.StatusForbidden).JSON(response.CommonResponse{Status: false, Message: "You do not have access to this book"})
	}
	fileDto := &request.BookFileQueryDto{}
	if err := validator.ValidateQueryDto(c, fileDto); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(response.CommonResponse{Status: false, Errors: err})
	}
	file, err := h.bookService.GetBookFile(ctx, bookID, fileDto.FileID)
	if err != nil {
		return apperrors.HandleError(c, err)
	}

	contentType := rawFileContentType(file.Path)
	c.Set("Content-Type", contentType)
	c.Set("X-Content-Type-Options", "nosniff")
	if strings.HasPrefix(contentType, "text/html") {
		c.Set("Content-Security-Policy", "sandbox; default-src 'none'; img-src data:; style-src 'unsafe-inline'")
	}
	c.Set("Content-Disposition", inlineContentDisposition(filepath.Base(file.Path)))
	c.Set("Accept-Ranges", "bytes")
	return SendLocalFile(c, file.Path, fiber.SendFile{ByteRange: true})
}

func (h *ReaderController) GetAsset(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	bookID := c.Params("id")
	assetPath := decodeRouteParam(c.Params("*"))
	book, err := h.bookService.GetBook(ctx, bookID)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	if !h.bookService.CanReadBook(ctx, book, getOptionalClaims(c)) {
		return c.Status(fiber.StatusForbidden).JSON(response.CommonResponse{Status: false, Message: "You do not have access to this book"})
	}

	fileDto := &request.BookFileQueryDto{}
	if err := validator.ValidateQueryDto(c, fileDto); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(response.CommonResponse{Status: false, Errors: err})
	}
	asset, err := h.bookService.GetAsset(ctx, bookID, assetPath, fileDto.FileID)
	if err != nil {
		return apperrors.HandleError(c, err)
	}

	c.Set("Content-Type", asset.ContentType)
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Content-Security-Policy", "default-src 'none'")
	c.Set("Accept-Ranges", "bytes")
	c.Set(fiber.HeaderCacheControl, "private, max-age=3600")

	if rangeHeader := strings.TrimSpace(c.Get("Range")); strings.HasPrefix(rangeHeader, "bytes=") && len(asset.Data) > 0 {
		spec := strings.TrimPrefix(rangeHeader, "bytes=")
		if !strings.Contains(spec, ",") {
			startStr, endStr, hasDash := strings.Cut(spec, "-")
			total := int64(len(asset.Data))
			var start, end int64
			valid := false
			if hasDash {
				if startStr == "" && endStr != "" {
					if suffixLen, perr := strconv.ParseInt(endStr, 10, 64); perr == nil && suffixLen > 0 {
						if suffixLen > total {
							suffixLen = total
						}
						start = total - suffixLen
						end = total - 1
						valid = true
					}
				} else if startStr != "" {
					if parsedStart, perr := strconv.ParseInt(startStr, 10, 64); perr == nil && parsedStart >= 0 && parsedStart < total {
						start = parsedStart
						end = total - 1
						if endStr != "" {
							if parsedEnd, eerr := strconv.ParseInt(endStr, 10, 64); eerr == nil && parsedEnd >= start {
								if parsedEnd < total {
									end = parsedEnd
								}
								valid = true
							}
						} else {
							valid = true
						}
					}
				}
			}
			if valid {
				c.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, total))
				return c.Status(fiber.StatusPartialContent).Send(asset.Data[start : end+1])
			}
		}
	}

	return c.Send(asset.Data)
}

func decodeRouteParam(value string) string {
	decoded, err := url.PathUnescape(value)
	if err != nil {
		return value
	}
	return decoded
}

func (h *ReaderController) ListImages(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	bookID := c.Params("id")
	book, err := h.bookService.GetBook(ctx, bookID)
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	if !h.bookService.CanReadBook(ctx, book, getOptionalClaims(c)) {
		return c.Status(fiber.StatusForbidden).JSON(response.CommonResponse{Status: false, Message: "You do not have access to this book"})
	}

	fileDto := &request.BookFileQueryDto{}
	if err := validator.ValidateQueryDto(c, fileDto); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(response.CommonResponse{Status: false, Errors: err})
	}
	images, err := h.bookService.ListImages(ctx, bookID, fileDto.FileID)
	if err != nil {
		return apperrors.HandleError(c, err)
	}

	return c.JSON(response.CommonResponse{Status: true, Data: images})
}

func (h *ReaderController) UpdateCover(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	bookID := c.Params("id")
	input := request.UpdateCoverDto{
		CoverURL:      c.FormValue("cover_url"),
		EPUBImagePath: c.FormValue("epub_image_path"),
	}
	file, err := c.FormFile("cover")
	if err == nil && file != nil {
		f, err := file.Open()
		if err != nil {
			return apperrors.HandleError(c, apperrors.New(apperrors.ErrInternalError, "Failed to open uploaded file"))
		}
		defer f.Close()
		limit := h.settings.Limits().CoverBytes
		input.UploadedData, err = io.ReadAll(io.LimitReader(f, limit+1))
		if err != nil {
			return apperrors.HandleError(c, err)
		}
		if int64(len(input.UploadedData)) > limit {
			return c.Status(fiber.StatusRequestEntityTooLarge).JSON(response.CommonResponse{Status: false, Message: "Cover exceeds size limit"})
		}
		input.UploadedFileName = file.Filename
	}

	coverURLPath, err := h.bookService.UpdateCover(ctx, bookID, input)
	if err != nil {
		return apperrors.HandleError(c, err)
	}

	return c.JSON(response.CommonResponse{Status: true, Message: "Cover updated successfully", Data: response.CoverUpdateResponse{CoverURL: coverURLPath}})
}

func rawFileContentType(filePath string) string {
	switch strings.ToLower(filepath.Ext(filePath)) {
	case ".pdf":
		return "application/pdf"
	case ".txt", ".md", ".markdown":
		return "text/plain; charset=utf-8"
	case ".docx", ".docm":
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	case ".dotx", ".dotm":
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.template"
	case ".doc":
		return "application/msword"
	case ".odt", ".ott", ".fodt":
		return "application/vnd.oasis.opendocument.text"
	case ".pptx", ".pptm":
		return "application/vnd.openxmlformats-officedocument.presentationml.presentation"
	case ".potx", ".potm":
		return "application/vnd.openxmlformats-officedocument.presentationml.template"
	case ".ppsx", ".ppsm":
		return "application/vnd.openxmlformats-officedocument.presentationml.slideshow"
	case ".ppt", ".pot", ".pps":
		return "application/vnd.ms-powerpoint"
	case ".odp", ".otp", ".fodp":
		return "application/vnd.oasis.opendocument.presentation"
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	case ".rtf":
		return "application/rtf"
	case ".fb2", ".fbz":
		return "application/x-fictionbook+xml"
	case ".zip":
		return "application/zip"
	case ".cbz":
		return "application/vnd.comicbook+zip"
	case ".cbr", ".rar":
		return "application/vnd.comicbook-rar"
	case ".cbt":
		return "application/x-tar"
	case ".cb7", ".7z":
		return "application/x-7z-compressed"
	case ".mobi", ".azw", ".azw3", ".amz":
		return "application/octet-stream"
	case ".mp3":
		return "audio/mpeg"
	case ".m4a", ".m4b":
		return "audio/mp4"
	case ".flac":
		return "audio/flac"
	case ".xlsx", ".xlsm", ".xltx", ".xltm":
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case ".xlsb":
		return "application/vnd.ms-excel.sheet.binary.macroEnabled.12"
	case ".xls", ".xlt":
		return "application/vnd.ms-excel"
	case ".ods", ".ots", ".fods":
		return "application/vnd.oasis.opendocument.spreadsheet"
	case ".csv":
		return "text/csv; charset=utf-8"
	case ".tsv", ".tab":
		return "text/tab-separated-values; charset=utf-8"
	case ".slk", ".sylk":
		return "text/plain; charset=utf-8"
	default:
		if contentType := mime.TypeByExtension(filepath.Ext(filePath)); contentType != "" {
			return contentType
		}
		return "application/octet-stream"
	}
}

func inlineContentDisposition(filename string) string {
	filename = strings.ReplaceAll(filename, `"`, "")
	filename = strings.ReplaceAll(filename, "\r", "")
	filename = strings.ReplaceAll(filename, "\n", "")
	if filename == "" {
		filename = "book"
	}
	return `inline; filename="` + filename + `"`
}

func (h *ReaderController) ProxyCover(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	coverURL := c.Query("url")
	if coverURL == "" {
		return c.Status(fiber.StatusBadRequest).JSON(response.CommonResponse{Status: false, Message: "url query parameter is required"})
	}

	data, contentType, err := h.bookService.ProxyCover(ctx, coverURL)
	if err != nil {
		return apperrors.HandleError(c, err)
	}

	c.Set("Content-Type", contentType)
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Cache-Control", "public, max-age=86400")

	return c.Send(data)
}
