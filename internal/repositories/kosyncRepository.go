package repositories

import (
	"context"
	"database/sql"
	"errors"

	"golang.org/x/sync/singleflight"

	"novelhub/internal/gen/sqlc"
	"novelhub/internal/models"
	"novelhub/pkg/apperrors"
	"novelhub/pkg/cache"
	"novelhub/pkg/constants"
)

type KosyncRepository interface {
	UpsertCredential(ctx context.Context, userID, username, syncKeyEncrypted, authKeyMD5 string) (*models.KosyncCredentialEntity, error)
	GetCredentialByUser(ctx context.Context, userID string) (*models.KosyncCredentialEntity, error)
	GetCredentialByUsername(ctx context.Context, username string) (*models.KosyncCredentialEntity, error)
	TouchCredential(ctx context.Context, userID string) error
	DeleteCredential(ctx context.Context, userID string) error
	UpsertProgress(ctx context.Context, params sqlc.UpsertKosyncProgressParams) (*models.KosyncProgressEntity, error)
	GetProgress(ctx context.Context, userID, document string) (*models.KosyncProgressEntity, error)
	WithTx(tx *sql.Tx) KosyncRepository
}

type kosyncRepository struct {
	q    *sqlc.Queries
	c    cache.Cache
	inTx bool
	sfg  *singleflight.Group
}

func NewKosyncRepository(db sqlc.DBTX, c cache.Cache) KosyncRepository {
	return &kosyncRepository{q: sqlc.New(db), c: c, sfg: &singleflight.Group{}}
}

func (r *kosyncRepository) WithTx(tx *sql.Tx) KosyncRepository {
	if tx == nil {
		return r
	}
	return &kosyncRepository{q: r.q.WithTx(tx), c: r.c, inTx: true, sfg: &singleflight.Group{}}
}

func (r *kosyncRepository) UpsertCredential(ctx context.Context, userID, username, syncKeyEncrypted, authKeyMD5 string) (*models.KosyncCredentialEntity, error) {
	row, err := r.q.UpsertKosyncCredential(ctx, sqlc.UpsertKosyncCredentialParams{
		UserID:           userID,
		Username:         username,
		SyncKeyEncrypted: syncKeyEncrypted,
		AuthKeyMd5:       authKeyMD5,
	})
	if err != nil {
		return nil, err
	}
	if r.c != nil {
		_ = r.c.Del(ctx, cache.BuildKey("kosync", "user", userID))
		_ = r.c.DelByPattern(context.Background(), constants.CacheKeyKosyncUsernamePattern)
	}
	return (&models.KosyncCredentialEntity{}).FromSqlc(row), nil
}

func (r *kosyncRepository) GetCredentialByUser(ctx context.Context, userID string) (*models.KosyncCredentialEntity, error) {
	key := cache.BuildKey("kosync", "user", userID)
	if r.c != nil && !r.inTx {
		var entity models.KosyncCredentialEntity
		if err := r.c.Get(ctx, key, &entity); err == nil {
			return &entity, nil
		}
	}
	value, err, _ := r.sfg.Do(key, func() (any, error) {
		row, err := r.q.GetKosyncCredentialByUser(ctx, userID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, apperrors.New(apperrors.ErrNotFound, "KOReader sync credential not found")
			}
			return nil, err
		}
		entity := (&models.KosyncCredentialEntity{}).FromSqlc(row)
		if r.c != nil && !r.inTx {
			_ = r.c.Set(ctx, key, entity, constants.NormalCacheDuration)
		}
		return entity, nil
	})
	if err != nil {
		return nil, err
	}
	return value.(*models.KosyncCredentialEntity), nil
}

func (r *kosyncRepository) GetCredentialByUsername(ctx context.Context, username string) (*models.KosyncCredentialEntity, error) {
	key := cache.BuildKey("kosync", "username", username)
	if r.c != nil && !r.inTx {
		var entity models.KosyncCredentialEntity
		if err := r.c.Get(ctx, key, &entity); err == nil {
			return &entity, nil
		}
	}
	value, err, _ := r.sfg.Do(key, func() (any, error) {
		row, err := r.q.GetKosyncCredentialByUsername(ctx, username)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, apperrors.New(apperrors.ErrNotFound, "KOReader sync credential not found")
			}
			return nil, err
		}
		entity := (&models.KosyncCredentialEntity{}).FromSqlc(row)
		if r.c != nil && !r.inTx {
			_ = r.c.Set(ctx, key, entity, constants.NormalCacheDuration)
		}
		return entity, nil
	})
	if err != nil {
		return nil, err
	}
	return value.(*models.KosyncCredentialEntity), nil
}

func (r *kosyncRepository) TouchCredential(ctx context.Context, userID string) error {
	return r.q.TouchKosyncCredential(ctx, userID)
}

func (r *kosyncRepository) DeleteCredential(ctx context.Context, userID string) error {
	if err := r.q.DeleteKosyncCredential(ctx, userID); err != nil {
		return err
	}
	if r.c != nil {
		_ = r.c.Del(ctx, cache.BuildKey("kosync", "user", userID))
		_ = r.c.DelByPattern(context.Background(), constants.CacheKeyKosyncUsernamePattern)
	}
	return nil
}

func (r *kosyncRepository) UpsertProgress(ctx context.Context, params sqlc.UpsertKosyncProgressParams) (*models.KosyncProgressEntity, error) {
	row, err := r.q.UpsertKosyncProgress(ctx, params)
	if err != nil {
		return nil, err
	}
	return (&models.KosyncProgressEntity{}).FromSqlc(row), nil
}

func (r *kosyncRepository) GetProgress(ctx context.Context, userID, document string) (*models.KosyncProgressEntity, error) {
	row, err := r.q.GetKosyncProgress(ctx, sqlc.GetKosyncProgressParams{
		UserID:   userID,
		Document: document,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperrors.New(apperrors.ErrNotFound, "KOSync progress not found")
		}
		return nil, err
	}
	return (&models.KosyncProgressEntity{}).FromSqlc(row), nil
}
