package repositories

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"golang.org/x/sync/singleflight"

	"novelhub/internal/gen/sqlc"
	"novelhub/internal/models"
	"novelhub/pkg/cache"
	"novelhub/pkg/constants"
	"novelhub/pkg/convert"
	"novelhub/pkg/jsonx"
)

type BookRequestFilter struct {
	UserID string
	Status string
	Query  string
	Limit  int64
	Offset int64
}

type BookRequestRepository interface {
	Create(ctx context.Context, entity *models.BookRequestEntity) (*models.BookRequestEntity, error)
	GetByID(ctx context.Context, id string) (*models.BookRequestEntity, error)
	GetByIDs(ctx context.Context, ids []string) ([]*models.BookRequestEntity, error)
	ListIDsAndCount(ctx context.Context, filter BookRequestFilter) ([]*models.BookRequestEntity, int64, error)
	UpdateStatus(ctx context.Context, id, status string, adminNote, fulfilledBookID, reviewedBy *string) (*models.BookRequestEntity, error)
	Delete(ctx context.Context, id string) error
	WithTx(tx *sql.Tx) BookRequestRepository
}

type bookRequestRepository struct {
	q    *sqlc.Queries
	c    cache.Cache
	inTx bool
	sf   *singleflight.Group
}

func NewBookRequestRepository(db sqlc.DBTX, c cache.Cache) BookRequestRepository {
	return &bookRequestRepository{
		q:  sqlc.New(db),
		c:  c,
		sf: &singleflight.Group{},
	}
}

func (r *bookRequestRepository) WithTx(tx *sql.Tx) BookRequestRepository {
	if tx == nil {
		return r
	}
	return &bookRequestRepository{
		q:    r.q.WithTx(tx),
		c:    r.c,
		inTx: true,
		sf:   r.sf,
	}
}

func (r *bookRequestRepository) Create(ctx context.Context, entity *models.BookRequestEntity) (*models.BookRequestEntity, error) {
	row, err := r.q.CreateBookRequest(ctx, sqlc.CreateBookRequestParams{
		ID:          entity.ID,
		UserID:      entity.UserID,
		Title:       entity.Title,
		Author:      convert.StrPtrToNullString(entity.Author),
		Isbn:        convert.StrPtrToNullString(entity.ISBN),
		Series:      convert.StrPtrToNullString(entity.Series),
		Language:    convert.StrPtrToNullString(entity.Language),
		CoverUrl:    convert.StrPtrToNullString(entity.CoverURL),
		Description: convert.StrPtrToNullString(entity.Description),
		Source:      convert.StrPtrToNullString(entity.Source),
		ExternalID:  convert.StrPtrToNullString(entity.ExternalID),
		Note:        convert.StrPtrToNullString(entity.Note),
		Status:      entity.Status,
	})
	if err != nil {
		return nil, err
	}

	if r.c != nil && !r.inTx {
		_ = r.c.DelByPattern(ctx, constants.CacheKeyBookRequestPattern)
	}

	res, err := r.GetByID(ctx, row.ID)
	if err == nil && res != nil {
		return res, nil
	}
	return (&models.BookRequestEntity{}).FromSqlc(row), nil
}

func (r *bookRequestRepository) GetByID(ctx context.Context, id string) (*models.BookRequestEntity, error) {
	cacheKey := cache.BuildKey("book_request", id)
	if r.c != nil && !r.inTx {
		var cached models.BookRequestEntity
		if err := r.c.Get(ctx, cacheKey, &cached); err == nil {
			return &cached, nil
		}
	}

	v, err, _ := r.sf.Do(cacheKey, func() (any, error) {
		row, err := r.q.GetBookRequestByID(ctx, id)
		if err != nil {
			return nil, err
		}
		res := (&models.BookRequestEntity{}).FromGetRow(row)
		if r.c != nil && !r.inTx {
			_ = r.c.Set(ctx, cacheKey, res, constants.NormalCacheDuration)
		}
		return res, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(*models.BookRequestEntity), nil
}

func (r *bookRequestRepository) GetByIDs(ctx context.Context, ids []string) ([]*models.BookRequestEntity, error) {
	if len(ids) == 0 {
		return []*models.BookRequestEntity{}, nil
	}

	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = cache.BuildKey("book_request", id)
	}

	results := make([]*models.BookRequestEntity, len(ids))
	missingIDs := make([]string, 0)
	missingIndices := make([]int, 0)

	if r.c != nil && !r.inTx {
		cachedBytes := r.c.MGet(ctx, keys...)
		for i, raw := range cachedBytes {
			if len(raw) > 0 {
				var entity models.BookRequestEntity
				if err := jsonx.Unmarshal(raw, &entity); err == nil {
					results[i] = &entity
					continue
				}
			}
			missingIDs = append(missingIDs, ids[i])
			missingIndices = append(missingIndices, i)
		}
	} else {
		missingIDs = ids
		for i := range ids {
			missingIndices = append(missingIndices, i)
		}
	}

	if len(missingIDs) > 0 {
		rows, err := queryInChunks(missingIDs, func(chunk []string) ([]sqlc.GetBookRequestsByIDsRow, error) {
			return r.q.GetBookRequestsByIDs(ctx, chunk)
		})
		if err != nil {
			return nil, err
		}

		missingMap := make(map[string]*models.BookRequestEntity, len(rows))
		for _, row := range rows {
			entity := (&models.BookRequestEntity{}).FromListRow(row)
			missingMap[entity.ID] = entity
		}

		if r.c != nil && !r.inTx {
			toCache := make(map[string]any, len(missingMap))
			for _, id := range missingIDs {
				if entity, ok := missingMap[id]; ok {
					toCache[cache.BuildKey("book_request", id)] = entity
				}
			}
			if len(toCache) > 0 {
				_ = r.c.MSet(ctx, toCache, constants.NormalCacheDuration)
			}
		}

		for idx, pos := range missingIndices {
			if entity, ok := missingMap[missingIDs[idx]]; ok {
				results[pos] = entity
			}
		}
	}

	filtered := make([]*models.BookRequestEntity, 0, len(results))
	for _, entity := range results {
		if entity != nil {
			filtered = append(filtered, entity)
		}
	}
	return filtered, nil
}

func nullableFilterParam(val string) any {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return nil
	}
	return trimmed
}

func (r *bookRequestRepository) ListIDsAndCount(ctx context.Context, filter BookRequestFilter) ([]*models.BookRequestEntity, int64, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	userArg := nullableFilterParam(filter.UserID)
	statusArg := nullableFilterParam(filter.Status)
	queryArg := nullableFilterParam(filter.Query)

	listKey := cache.BuildKey(
		"book_request",
		"list",
		fmt.Sprintf("%s_%s_%s_%d_%d", filter.UserID, filter.Status, filter.Query, limit, offset),
	)

	type listPayload struct {
		IDs   []string `json:"ids"`
		Total int64    `json:"total"`
	}

	var payload listPayload
	if r.c != nil && !r.inTx {
		if err := r.c.Get(ctx, listKey, &payload); err == nil {
			items, err := r.GetByIDs(ctx, payload.IDs)
			if err == nil {
				return items, payload.Total, nil
			}
		}
	}

	v, err, _ := r.sf.Do(listKey, func() (any, error) {
		ids, err := r.q.ListBookRequestIDs(ctx, sqlc.ListBookRequestIDsParams{
			UserID: userArg,
			Status: statusArg,
			Query:  queryArg,
			Offset: offset,
			Limit:  limit,
		})
		if err != nil {
			return nil, err
		}
		total, err := r.q.CountBookRequests(ctx, sqlc.CountBookRequestsParams{
			UserID: userArg,
			Status: statusArg,
			Query:  queryArg,
		})
		if err != nil {
			return nil, err
		}
		res := listPayload{IDs: ids, Total: total}
		if r.c != nil && !r.inTx {
			_ = r.c.Set(ctx, listKey, res, constants.NormalCacheDuration)
		}
		return res, nil
	})
	if err != nil {
		return nil, 0, err
	}
	payload = v.(listPayload)
	items, err := r.GetByIDs(ctx, payload.IDs)
	if err != nil {
		return nil, 0, err
	}
	return items, payload.Total, nil
}

func (r *bookRequestRepository) UpdateStatus(ctx context.Context, id, status string, adminNote, fulfilledBookID, reviewedBy *string) (*models.BookRequestEntity, error) {
	if _, err := r.q.UpdateBookRequestStatus(ctx, sqlc.UpdateBookRequestStatusParams{
		Status:          status,
		AdminNote:       convert.StrPtrToNullString(adminNote),
		FulfilledBookID: convert.StrPtrToNullString(fulfilledBookID),
		ReviewedBy:      convert.StrPtrToNullString(reviewedBy),
		ID:              id,
	}); err != nil {
		return nil, err
	}

	if r.c != nil && !r.inTx {
		_ = r.c.Del(ctx, cache.BuildKey("book_request", id))
		_ = r.c.DelByPattern(ctx, constants.CacheKeyBookRequestPattern)
	}
	return r.GetByID(ctx, id)
}

func (r *bookRequestRepository) Delete(ctx context.Context, id string) error {
	if err := r.q.DeleteBookRequest(ctx, id); err != nil {
		return err
	}
	if r.c != nil && !r.inTx {
		_ = r.c.Del(ctx, cache.BuildKey("book_request", id))
		_ = r.c.DelByPattern(ctx, constants.CacheKeyBookRequestPattern)
	}
	return nil
}
