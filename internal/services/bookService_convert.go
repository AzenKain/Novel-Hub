package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"novelhub/internal/dtos/request"
	"novelhub/internal/gen/sqlc"
	"novelhub/internal/models"
	"novelhub/pkg/apperrors"
	"novelhub/pkg/convert"
	"novelhub/pkg/ebookconv"
	"novelhub/pkg/ebookparse"
	"novelhub/pkg/jsonx"
	"novelhub/pkg/worker"
)

const convertBookJobType = "convert_book"

type convertBookPayload struct {
	BookID       string `json:"book_id"`
	FileID       string `json:"file_id"`
	TargetFormat string `json:"target_format"`
}

func (s *bookService) lockBookConvert(bookID string) func() {
	muAny, _ := s.convertMu.LoadOrStore(bookID, &sync.Mutex{})
	mu := muAny.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func (s *bookService) validateConvertRequest(ctx context.Context, bookID, fileID, targetFormat string) (*models.BookFileEntity, string, error) {
	target := ebookparse.NormalizeFormat(targetFormat)
	if !ebookconv.IsTargetSupported(target) {
		return nil, "", apperrors.New(apperrors.ErrBadRequest, "target format not supported")
	}
	if s.parsers == nil {
		return nil, "", apperrors.New(apperrors.ErrInternalError, "parser registry is not configured")
	}
	file, err := s.bookRepo.GetBookFileById(ctx, fileID)
	if err != nil || file == nil {
		return nil, "", apperrors.New(apperrors.ErrNotFound, "source file not found")
	}
	if file.BookID != bookID {
		return nil, "", apperrors.New(apperrors.ErrBadRequest, "source file does not belong to this book")
	}
	srcFormat := ebookparse.NormalizeFormat(file.Format)
	if srcFormat == "" {
		srcFormat = ebookparse.FormatFromPath(file.Path)
	}
	if !ebookconv.IsSourceConvertible(srcFormat) {
		return nil, "", apperrors.New(apperrors.ErrBadRequest, "source format cannot be converted")
	}
	if srcFormat == target {
		return nil, "", apperrors.New(apperrors.ErrBadRequest, "source and target format are the same")
	}
	if _, err := s.parsers.Parser(srcFormat, file.Path); err != nil {
		return nil, "", apperrors.New(apperrors.ErrBadRequest, "source format parser is not available")
	}
	return file, target, nil
}

func (s *bookService) ConvertBook(ctx context.Context, bookID string, fileID string, targetFormat string) (string, error) {
	_, target, err := s.validateConvertRequest(ctx, bookID, fileID, targetFormat)
	if err != nil {
		return "", err
	}

	payload, err := jsonx.MarshalString(convertBookPayload{BookID: bookID, FileID: fileID, TargetFormat: target})
	if err != nil {
		return "", apperrors.New(apperrors.ErrInternalError, "Failed to marshal convert payload")
	}

	jobID := uuid.Must(uuid.NewV7()).String()
	if s.jobQueue != nil {
		if err := s.jobQueue.Enqueue(ctx, worker.Job{ID: jobID, Type: convertBookJobType, Payload: payload}); err != nil {
			return "", apperrors.New(apperrors.ErrInternalError, "Failed to enqueue convert job")
		}
		return jobID, nil
	}
	return jobID, s.ExecuteConvertBookJob(ctx, payload)
}

func convertOutputStem(filePath string) string {
	baseName := filepath.Base(filePath)
	if strings.HasSuffix(strings.ToLower(baseName), ".kepub.epub") {
		return baseName[:len(baseName)-len(".kepub.epub")]
	}
	return strings.TrimSuffix(baseName, filepath.Ext(baseName))
}

func (s *bookService) ExecuteConvertBookJob(ctx context.Context, payloadJSON string) error {
	var payload convertBookPayload
	if err := jsonx.UnmarshalString(payloadJSON, &payload); err != nil {
		return worker.NonRetryable(apperrors.New(apperrors.ErrBadRequest, "Invalid convert job payload"))
	}
	target := ebookparse.NormalizeFormat(payload.TargetFormat)
	if !ebookconv.IsTargetSupported(target) {
		return worker.NonRetryable(apperrors.New(apperrors.ErrBadRequest, "target format not supported"))
	}
	file, err := s.bookRepo.GetBookFileById(ctx, payload.FileID)
	if err != nil || file == nil {
		return worker.NonRetryable(apperrors.New(apperrors.ErrNotFound, "source file not found"))
	}
	if file.BookID != payload.BookID {
		return worker.NonRetryable(apperrors.New(apperrors.ErrBadRequest, "source file does not belong to this book"))
	}
	srcFormat := ebookparse.NormalizeFormat(file.Format)
	if srcFormat == "" {
		srcFormat = ebookparse.FormatFromPath(file.Path)
	}
	if !ebookconv.IsSourceConvertible(srcFormat) || srcFormat == target {
		return worker.NonRetryable(apperrors.New(apperrors.ErrBadRequest, "invalid source or target format for conversion"))
	}

	tmp, err := os.CreateTemp("", "novelhub-convert-*."+target)
	if err != nil {
		return apperrors.New(apperrors.ErrInternalError, "Failed to create temp output")
	}
	tmpPath := tmp.Name()
	convErr := ebookconv.ConvertToWriter(ctx, s.parsers, file.Format, file.Path, target, tmp)
	closeErr := tmp.Close()
	if convErr != nil {
		_ = os.Remove(tmpPath)
		errOut := apperrors.New(apperrors.ErrInternalError, "Failed to convert book: "+convErr.Error())
		if !errors.Is(convErr, context.DeadlineExceeded) && !errors.Is(convErr, context.Canceled) {
			return worker.NonRetryable(errOut)
		}
		return errOut
	}
	if closeErr != nil {
		_ = os.Remove(tmpPath)
		return closeErr
	}

	unlock := s.lockBookConvert(payload.BookID)
	defer unlock()

	existingFiles, existingErr := s.bookRepo.GetFilesByBookId(ctx, payload.BookID)

	src, err := os.Open(tmpPath)
	if err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	stem := convertOutputStem(file.Path)
	saved, err := s.fileRepo.SaveBook(ctx, payload.BookID, stem+"."+target, src)
	_ = src.Close()
	_ = os.Remove(tmpPath)
	if err != nil {
		return err
	}

	hash, _ := s.fileRepo.HashSHA256(ctx, saved.Path)
	var hashPtr *string
	if hash != "" {
		hashPtr = &hash
	}
	managedState := "managed"
	newFileID := uuid.Must(uuid.NewV7()).String()

	if err := s.bookRepo.UpsertBookFile(ctx, sqlc.UpsertBookFileParams{
		ID:          newFileID,
		BookID:      payload.BookID,
		Path:        saved.Path,
		Format:      target,
		SizeBytes:   saved.SizeBytes,
		ModTime:     saved.ModTime,
		Hash:        convert.StrPtrToNullString(hashPtr),
		KoreaderMd5: convert.StrPtrToNullString(&saved.KOReaderMD5),
		State:       convert.StrPtrToNullString(&managedState),
	}); err != nil {
		if rmErr := os.Remove(saved.Path); rmErr != nil && !os.IsNotExist(rmErr) {
			log.Warn().Err(rmErr).Str("path", saved.Path).Msg("failed to clean up unsaved converted book file")
		}
		return err
	}

	if existingErr == nil {
		for _, f := range existingFiles {
			if f != nil && f.ID != newFileID && ebookparse.NormalizeFormat(f.Format) == target {
				if repErr := s.bookRepo.RepointFileUserData(ctx, f.ID, newFileID); repErr != nil {
					log.Warn().Err(repErr).Str("book_id", payload.BookID).Str("old_file_id", f.ID).Msg("failed to repoint user data before deleting old converted file")
				}
				if delErr := s.DeleteBookFile(ctx, f.ID); delErr != nil {
					log.Warn().Err(delErr).Str("book_id", payload.BookID).Str("file_id", f.ID).Msg("failed to delete duplicate book file during conversion")
				}
			}
		}
	}
	return nil
}

func (s *bookService) BulkConvertBooks(ctx context.Context, items []request.BulkConvertItemDto) ([]string, error) {
	if len(items) == 0 {
		return nil, apperrors.New(apperrors.ErrBadRequest, "no conversion items provided")
	}

	type preparedConvertJob struct {
		id      string
		payload string
	}
	prepared := make([]preparedConvertJob, 0, len(items))
	seen := make(map[string]bool, len(items))

	for _, item := range items {
		_, target, err := s.validateConvertRequest(ctx, item.BookID, item.FileID, item.TargetFormat)
		if err != nil {
			return nil, err
		}
		dedupeKey := item.BookID + ":" + target
		if seen[dedupeKey] {
			return nil, apperrors.New(apperrors.ErrBadRequest, "duplicate target format for book in bulk convert request")
		}
		seen[dedupeKey] = true

		payload, err := jsonx.MarshalString(convertBookPayload{
			BookID:       item.BookID,
			FileID:       item.FileID,
			TargetFormat: target,
		})
		if err != nil {
			return nil, apperrors.New(apperrors.ErrInternalError, "Failed to marshal convert payload")
		}
		prepared = append(prepared, preparedConvertJob{
			id:      uuid.Must(uuid.NewV7()).String(),
			payload: payload,
		})
	}

	jobIDs := make([]string, 0, len(prepared))
	for _, job := range prepared {
		if s.jobQueue != nil {
			if err := s.jobQueue.Enqueue(ctx, worker.Job{ID: job.id, Type: convertBookJobType, Payload: job.payload}); err != nil {
				return nil, apperrors.New(apperrors.ErrInternalError, "Failed to enqueue convert job")
			}
		} else {
			if err := s.ExecuteConvertBookJob(ctx, job.payload); err != nil {
				return nil, err
			}
		}
		jobIDs = append(jobIDs, job.id)
	}
	return jobIDs, nil
}
