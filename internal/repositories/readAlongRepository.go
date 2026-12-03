package repositories

import (
	"context"

	"golang.org/x/sync/singleflight"

	"novelhub/internal/gen/sqlc"
	"novelhub/internal/models"
	"novelhub/pkg/cache"
	"novelhub/pkg/constants"
	"novelhub/pkg/convert"
)

type ReadAlongRepository interface {
	ListByBook(ctx context.Context, bookID string) ([]*models.ReadAlongLinkEntity, error)
	GetByID(ctx context.Context, id string) (*models.ReadAlongLinkEntity, error)
	Upsert(ctx context.Context, entity *models.ReadAlongLinkEntity) (*models.ReadAlongLinkEntity, error)
	Delete(ctx context.Context, id string) error
}

type readAlongRepository struct {
	q  *sqlc.Queries
	c  cache.Cache
	sf *singleflight.Group
}

func NewReadAlongRepository(db sqlc.DBTX, c cache.Cache) ReadAlongRepository {
	return &readAlongRepository{
		q:  sqlc.New(db),
		c:  c,
		sf: &singleflight.Group{},
	}
}

func (r *readAlongRepository) ListByBook(ctx context.Context, bookID string) ([]*models.ReadAlongLinkEntity, error) {
	key := cache.BuildKey("read_along", "book", bookID)
	if r.c != nil {
		var cached []*models.ReadAlongLinkEntity
		if err := r.c.Get(ctx, key, &cached); err == nil {
			return cached, nil
		}
	}

	v, err, _ := r.sf.Do(key, func() (any, error) {
		rows, err := r.q.ListReadAlongLinksByBook(ctx, bookID)
		if err != nil {
			return nil, err
		}
		out := make([]*models.ReadAlongLinkEntity, len(rows))
		for i, row := range rows {
			out[i] = (&models.ReadAlongLinkEntity{}).FromRow(row)
		}
		if r.c != nil {
			_ = r.c.Set(ctx, key, out, constants.NormalCacheDuration)
		}
		return out, nil
	})
	if err != nil {
		return nil, err
	}
	return v.([]*models.ReadAlongLinkEntity), nil
}

func (r *readAlongRepository) GetByID(ctx context.Context, id string) (*models.ReadAlongLinkEntity, error) {
	key := cache.BuildKey("read_along", "id", id)
	if r.c != nil {
		var cached models.ReadAlongLinkEntity
		if err := r.c.Get(ctx, key, &cached); err == nil {
			return &cached, nil
		}
	}

	v, err, _ := r.sf.Do(key, func() (any, error) {
		row, err := r.q.GetReadAlongLinkByID(ctx, id)
		if err != nil {
			return nil, err
		}
		entity := (&models.ReadAlongLinkEntity{}).FromSqlc(row)
		if r.c != nil {
			_ = r.c.Set(ctx, key, entity, constants.NormalCacheDuration)
		}
		return entity, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(*models.ReadAlongLinkEntity), nil
}

func (r *readAlongRepository) Upsert(ctx context.Context, entity *models.ReadAlongLinkEntity) (*models.ReadAlongLinkEntity, error) {
	row, err := r.q.UpsertReadAlongLink(ctx, sqlc.UpsertReadAlongLinkParams{
		ID:          entity.ID,
		UserID:      entity.UserID,
		EbookID:     entity.EbookID,
		EbookFileID: convert.StrPtrToNullString(entity.EbookFileID),
		AudiobookID: entity.AudiobookID,
		AudioFileID: convert.StrPtrToNullString(entity.AudioFileID),
	})
	if err != nil {
		return nil, err
	}

	if r.c != nil {
		_ = r.c.DelByPattern(ctx, constants.CacheKeyReadAlongPattern)
	}

	links, err := r.ListByBook(ctx, entity.EbookID)
	if err == nil {
		for _, item := range links {
			if item.EbookID == row.EbookID && item.AudiobookID == row.AudiobookID {
				return item, nil
			}
		}
	}
	return (&models.ReadAlongLinkEntity{}).FromSqlc(row), nil
}

func (r *readAlongRepository) Delete(ctx context.Context, id string) error {
	if err := r.q.DeleteReadAlongLink(ctx, id); err != nil {
		return err
	}
	if r.c != nil {
		_ = r.c.DelByPattern(ctx, constants.CacheKeyReadAlongPattern)
	}
	return nil
}
