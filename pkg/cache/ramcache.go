package cache

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Yiling-J/theine-go"
	"golang.org/x/sync/singleflight"

	"novelhub/pkg/config"
	"novelhub/pkg/jsonx"
	"novelhub/pkg/sysmem"
)

// PatternBatchDeleter allows deleting multiple wildcard patterns in a single cache scan.
type PatternBatchDeleter interface {
	DelByPatterns(ctx context.Context, patterns ...string) error
}

// DelPatterns invalidates multiple cache patterns using a single pass when supported.
func DelPatterns(ctx context.Context, c Cache, patterns ...string) error {
	if c == nil || len(patterns) == 0 {
		return nil
	}
	if batch, ok := c.(PatternBatchDeleter); ok {
		return batch.DelByPatterns(ctx, patterns...)
	}
	for _, p := range patterns {
		if err := c.DelByPattern(ctx, p); err != nil {
			return err
		}
	}
	return nil
}

var ErrCacheMiss = errors.New("cache miss")

const (
	defaultMaxCost     int64 = 64 << 20
	minAutoMaxCost     int64 = 128 << 20
	autoMaxCostDivisor int64 = 16
)

type CacheStats struct {
	Hits       uint64  `json:"hits"`
	Misses     uint64  `json:"misses"`
	HitRate    float64 `json:"hit_rate"`
	MaxCost    int64   `json:"max_cost"`
	EntryCount int64   `json:"entry_count"`
}

type Cache interface {
	Set(ctx context.Context, key string, value any, ttl time.Duration) error
	Get(ctx context.Context, key string, dest any) error
	Del(ctx context.Context, keys ...string) error
	DelByPattern(ctx context.Context, pattern string) error
	MGet(ctx context.Context, keys ...string) [][]byte
	MSet(ctx context.Context, pairs map[string]any, ttl time.Duration) error
	Exists(ctx context.Context, key string) (bool, error)
	GetOrFetch(ctx context.Context, key string, dest any, ttl time.Duration, fetcher func() (any, error)) error
	Stats() CacheStats
	SetObject(ctx context.Context, key string, value any, ttl time.Duration) error
	GetObject(key string) (any, bool)
	MSetObjects(ctx context.Context, pairs map[string]any, ttl time.Duration) error
	MGetObjects(keys ...string) []any
}

type RamCache struct {
	items   *theine.Cache[string, any]
	sf      singleflight.Group
	maxCost int64
}

func NewRamCache() Cache {
	return NewTheineCache(autoMaxCost())
}

func NewTheineCache(maxCost int64) Cache {
	if maxCost <= 0 {
		maxCost = autoMaxCost()
	}
	items, err := theine.NewBuilder[string, any](maxCost).
		Cost(func(value any) int64 {
			if b, ok := value.([]byte); ok {
				if len(b) == 0 {
					return 1
				}
				return int64(len(b))
			}
			return objectCacheCost
		}).
		Build()
	if err != nil {
		panic(err)
	}
	return &RamCache{
		items:   items,
		maxCost: maxCost,
	}
}

const objectCacheCost int64 = 2048

func autoMaxCost() int64 {
	if configured := config.GetIntConfigWithDefault("CACHE_MAX_COST_BYTES", 0); configured > 0 {
		return int64(configured)
	}
	total := sysmem.TotalMemoryBytes()
	if total <= 0 {
		return defaultMaxCost
	}
	maxCost := total / autoMaxCostDivisor
	if maxCost < minAutoMaxCost {
		return minAutoMaxCost
	}
	return maxCost
}

func (r *RamCache) Set(ctx context.Context, key string, value any, ttl time.Duration) error {
	data, err := jsonx.Marshal(value)
	if err != nil {
		return err
	}
	if ok := r.items.SetWithTTL(key, data, int64(len(data)), ttl); !ok {
		return errors.New("cache set rejected")
	}
	return nil
}

func (r *RamCache) Get(ctx context.Context, key string, dest any) error {
	data, ok := r.items.Get(key)
	if !ok {
		return ErrCacheMiss
	}
	if b, ok := data.([]byte); ok {
		return jsonx.Unmarshal(b, dest)
	}
	if d, ok := dest.(*int32); ok {
		if v, vok := data.(int32); vok {
			*d = v
			return nil
		}
	}
	return ErrCacheMiss
}

func (r *RamCache) Del(ctx context.Context, keys ...string) error {
	for _, key := range keys {
		r.items.Delete(key)
	}
	return nil
}

// Prefix match, not filepath.Match: '*' there does not cross '/', so any key holding a filesystem path or a raw search term was unreachable by the "prefix*" sweeps we use.
func (r *RamCache) DelByPattern(ctx context.Context, pattern string) error {
	prefix, ok := strings.CutSuffix(pattern, "*")
	if !ok {
		return r.Del(ctx, pattern)
	}
	var keys []string
	r.items.Range(func(key string, value any) bool {
		if strings.HasPrefix(key, prefix) {
			keys = append(keys, key)
		}
		return true
	})
	for _, key := range keys {
		r.items.Delete(key)
	}
	return nil
}

// DelByPatterns deletes multiple wildcard patterns in a single cache scan.
func (r *RamCache) DelByPatterns(ctx context.Context, patterns ...string) error {
	if len(patterns) == 0 {
		return nil
	}
	var exact []string
	prefixes := make([]string, 0, len(patterns))
	for _, pattern := range patterns {
		if pattern == "" {
			continue
		}
		if prefix, ok := strings.CutSuffix(pattern, "*"); ok {
			prefixes = append(prefixes, prefix)
		} else {
			exact = append(exact, pattern)
		}
	}
	for _, key := range exact {
		r.items.Delete(key)
	}
	if len(prefixes) == 0 {
		return nil
	}
	var keys []string
	r.items.Range(func(key string, value any) bool {
		for _, prefix := range prefixes {
			if strings.HasPrefix(key, prefix) {
				keys = append(keys, key)
				break
			}
		}
		return true
	})
	for _, key := range keys {
		r.items.Delete(key)
	}
	return nil
}

func (r *RamCache) MSet(ctx context.Context, pairs map[string]any, ttl time.Duration) error {
	for key, value := range pairs {
		if err := r.Set(ctx, key, value, ttl); err != nil {
			return err
		}
	}
	return nil
}

func (r *RamCache) MGet(ctx context.Context, keys ...string) [][]byte {
	results := make([][]byte, len(keys))
	for i, key := range keys {
		data, ok := r.items.Get(key)
		if !ok {
			continue
		}
		if b, ok := data.([]byte); ok {
			results[i] = append([]byte(nil), b...)
		}
	}
	return results
}

func (r *RamCache) SetObject(ctx context.Context, key string, value any, ttl time.Duration) error {
	if ok := r.items.SetWithTTL(key, value, objectCacheCost, ttl); !ok {
		return errors.New("cache set rejected")
	}
	return nil
}

func (r *RamCache) GetObject(key string) (any, bool) {
	v, ok := r.items.Get(key)
	if !ok {
		return nil, false
	}
	if _, isBytes := v.([]byte); isBytes {
		return nil, false
	}
	return v, true
}

func (r *RamCache) MSetObjects(ctx context.Context, pairs map[string]any, ttl time.Duration) error {
	for key, value := range pairs {
		if err := r.SetObject(ctx, key, value, ttl); err != nil {
			return err
		}
	}
	return nil
}

func (r *RamCache) MGetObjects(keys ...string) []any {
	results := make([]any, len(keys))
	for i, key := range keys {
		if v, ok := r.items.Get(key); ok {
			if _, isBytes := v.([]byte); !isBytes {
				results[i] = v
			}
		}
	}
	return results
}

func (r *RamCache) Exists(ctx context.Context, key string) (bool, error) {
	_, ok := r.items.Get(key)
	return ok, nil
}

func (r *RamCache) GetOrFetch(ctx context.Context, key string, dest any, ttl time.Duration, fetcher func() (any, error)) error {
	if err := r.Get(ctx, key, dest); err == nil {
		return nil
	}
	res, err, _ := r.sf.Do(key, func() (any, error) {
		if raw, ok := r.items.Get(key); ok {
			if b, ok := raw.([]byte); ok {
				return b, nil
			}
		}
		val, fetchErr := fetcher()
		if fetchErr != nil {
			return nil, fetchErr
		}
		data, marshalErr := jsonx.Marshal(val)
		if marshalErr != nil {
			return nil, marshalErr
		}
		_ = r.items.SetWithTTL(key, data, int64(len(data)), ttl)
		return data, nil
	})
	if err != nil {
		return err
	}
	data, ok := res.([]byte)
	if !ok {
		return errors.New("invalid cache payload")
	}
	return jsonx.Unmarshal(data, dest)
}

func (r *RamCache) Stats() CacheStats {
	st := r.items.Stats()
	return CacheStats{
		Hits:       st.Hits(),
		Misses:     st.Misses(),
		HitRate:    st.HitRatio(),
		MaxCost:    r.maxCost,
		EntryCount: int64(r.items.Len()),
	}
}
