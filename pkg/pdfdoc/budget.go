package pdfdoc

import (
	"errors"
	"fmt"
	"sync/atomic"
)

var (
	ErrInputLimit     = errors.New("pdf input exceeds size limit")
	ErrDecodeBudget   = errors.New("pdf decode budget exceeded")
	ErrDepthLimit     = errors.New("pdf object nesting depth exceeded")
	ErrObjectLimit    = errors.New("pdf object count exceeds limit")
	ErrPageLimit      = errors.New("pdf page count exceeds limit")
	ErrImagePixelLimit = errors.New("pdf image pixel count exceeds limit")
)

// Limits bounds parser, decoder, and raster allocations against malformed/adversarial PDFs.
type Limits struct {
	MaxInputBytes        int64
	MaxObjects           int
	MaxRecursionDepth    int
	MaxStreamDecodeBytes int64
	MaxTotalDecodeBytes  int64
	MaxPages             int
	MaxImagePixels       int64
}

// DefaultLimits returns conservative production-safe PDF processing bounds.
func DefaultLimits() Limits {
	return Limits{
		MaxInputBytes:        256 * 1024 * 1024, // 256 MiB
		MaxObjects:           500_000,
		MaxRecursionDepth:    64,
		MaxStreamDecodeBytes: 32 * 1024 * 1024,  // 32 MiB per stream
		MaxTotalDecodeBytes:  128 * 1024 * 1024, // 128 MiB cumulative
		MaxPages:             10_000,
		MaxImagePixels:       64_000_000,
	}
}

func (l Limits) withDefaults() Limits {
	d := DefaultLimits()
	if l.MaxInputBytes <= 0 {
		l.MaxInputBytes = d.MaxInputBytes
	}
	if l.MaxObjects <= 0 {
		l.MaxObjects = d.MaxObjects
	}
	if l.MaxRecursionDepth <= 0 {
		l.MaxRecursionDepth = d.MaxRecursionDepth
	}
	if l.MaxStreamDecodeBytes <= 0 {
		l.MaxStreamDecodeBytes = d.MaxStreamDecodeBytes
	}
	if l.MaxTotalDecodeBytes <= 0 {
		l.MaxTotalDecodeBytes = d.MaxTotalDecodeBytes
	}
	if l.MaxPages <= 0 {
		l.MaxPages = d.MaxPages
	}
	if l.MaxImagePixels <= 0 {
		l.MaxImagePixels = d.MaxImagePixels
	}
	return l
}

type budgetTracker struct {
	limits       Limits
	totalDecoded atomic.Int64
}

func newBudgetTracker(limits Limits) *budgetTracker {
	return &budgetTracker{limits: limits.withDefaults()}
}

func (b *budgetTracker) reserveStreamBytes(n int64) error {
	if n < 0 {
		return fmt.Errorf("%w: negative byte count %d", ErrDecodeBudget, n)
	}
	if n > b.limits.MaxStreamDecodeBytes {
		return fmt.Errorf("%w: stream size %d > %d", ErrDecodeBudget, n, b.limits.MaxStreamDecodeBytes)
	}
	next := b.totalDecoded.Add(n)
	if next > b.limits.MaxTotalDecodeBytes {
		b.totalDecoded.Add(-n)
		return fmt.Errorf("%w: cumulative decoded %d > %d", ErrDecodeBudget, next, b.limits.MaxTotalDecodeBytes)
	}
	return nil
}

func (b *budgetTracker) checkImagePixels(w, h int64) error {
	if w <= 0 || h <= 0 {
		return fmt.Errorf("%w: invalid image dimensions %dx%d", ErrImagePixelLimit, w, h)
	}
	if h > b.limits.MaxImagePixels/w {
		return fmt.Errorf("%w: image pixels exceed %d", ErrImagePixelLimit, b.limits.MaxImagePixels)
	}
	return nil
}

func (b *budgetTracker) checkAlloc(n int64) error {
	if n < 0 || n > b.limits.MaxStreamDecodeBytes {
		return fmt.Errorf("%w: allocation size %d exceeds limit %d", ErrDecodeBudget, n, b.limits.MaxStreamDecodeBytes)
	}
	return nil
}
