package cache

import (
	"context"
	"testing"
	"time"
)

// A nil *time.Time used to panic here: it matched the fmt.Stringer case, and time.Time.String has a value receiver, so calling it through a nil pointer dereferences nothing.
func TestBuildKeyHandlesNilPointers(t *testing.T) {
	var (
		nilTime   *time.Time
		nilString *string
		untyped   any
	)

	for _, tc := range []struct {
		name string
		part any
	}{
		{"nil *time.Time", nilTime},
		{"nil *string", nilString},
		{"untyped nil", untyped},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("BuildKey panicked on %s: %v", tc.name, r)
				}
			}()
			if got := BuildKey("book_ids", tc.part, "id", int64(24)); got == "" {
				t.Error("BuildKey returned an empty key")
			}
		})
	}
}

// Cursors are keyed by value, not by address: two equal timestamps must hit the same cache entry and two different ones must not collide.
func TestBuildKeyIsValueStableForCursors(t *testing.T) {
	first := time.Date(2026, 8, 5, 10, 0, 0, 0, time.UTC)
	same := time.Date(2026, 8, 5, 10, 0, 0, 0, time.UTC)
	later := time.Date(2026, 8, 5, 11, 0, 0, 0, time.UTC)

	if BuildKey("k", &first) != BuildKey("k", &same) {
		t.Error("equal timestamps produced different keys, so every page misses the cache")
	}
	if BuildKey("k", &first) == BuildKey("k", &later) {
		t.Error("different timestamps collided, so one page serves another page's rows")
	}
	if BuildKey("k", &first) == BuildKey("k", (*time.Time)(nil)) {
		t.Error("a real cursor collided with the nil cursor, so page 2 could serve page 1")
	}
}

func TestDelPatternsMatchesSequentialDelByPattern(t *testing.T) {
	ctx := context.Background()
	seq := NewRamCache()
	batch := NewRamCache()

	entries := []string{
		"books:search:q1",
		"books:search:q2",
		"book_ids:all:1",
		"book:id:keep-1",
		"user:token:keep-2",
		"metadata:authors:1",
	}
	for _, k := range entries {
		_ = seq.Set(ctx, k, "v", time.Minute)
		_ = batch.Set(ctx, k, "v", time.Minute)
	}

	patterns := []string{"books:search:*", "book_ids:*", "metadata:*"}
	for _, pat := range patterns {
		if err := seq.DelByPattern(ctx, pat); err != nil {
			t.Fatalf("seq DelByPattern(%q): %v", pat, err)
		}
	}
	if err := DelPatterns(ctx, batch, patterns...); err != nil {
		t.Fatalf("DelPatterns: %v", err)
	}

	for _, k := range entries {
		var sv, bv string
		sErr := seq.Get(ctx, k, &sv)
		bErr := batch.Get(ctx, k, &bv)
		if (sErr == nil) != (bErr == nil) {
			t.Fatalf("key %q mismatch: seqErr=%v batchErr=%v", k, sErr, bErr)
		}
	}
}

func BenchmarkBuildKey(b *testing.B) {
	ts := time.Date(2026, 8, 5, 10, 0, 0, 0, time.UTC)
	b.ReportAllocs()
	for b.Loop() {
		_ = BuildKey("books", "search", "lib-1", &ts, "cursor-123", int64(20))
	}
}

func BenchmarkQueryKeyParts(b *testing.B) {
	params := struct {
		LibraryID string
		Limit     int64
		Cursor    string
	}{"lib-1", 20, "cur-99"}
	b.ReportAllocs()
	for b.Loop() {
		_ = QueryKeyParts(params, "metadata_count", "author", "all")
	}
}

func BenchmarkRamCacheGetInt32Object(b *testing.B) {
	ctx := context.Background()
	c := NewRamCache()
	key := BuildKey("user", "token", "u-1")
	_ = c.SetObject(ctx, key, int32(7), time.Minute)
	var out int32
	b.ReportAllocs()
	
	for b.Loop() {
		if err := c.Get(ctx, key, &out); err != nil || out != 7 {
			b.Fatalf("Get = (%d, %v)", out, err)
		}
	}
}

func BenchmarkRamCacheDelPatterns(b *testing.B) {
	ctx := context.Background()
	c := NewRamCache()
	for i := 0; i < 500; i++ {
		_ = c.SetObject(ctx, BuildKey("books", "search", i), i, time.Minute)
	}
	b.ReportAllocs()
	
	for b.Loop() {
		_ = DelPatterns(ctx, c, "books:search:*", "book_ids:*", "metadata:*", "komga:series:*")
	}
}
