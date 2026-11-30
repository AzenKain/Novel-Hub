package worker

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestEnqueueAfterStopReturnsError(t *testing.T) {
	queue := NewQueue(1)
	queue.Start()
	queue.Stop()
	if err := queue.Enqueue(context.Background(), Job{ID: "1", Type: "test"}); !errors.Is(err, ErrQueueStopped) {
		t.Fatalf("expected ErrQueueStopped, got %v", err)
	}
}

func TestNonRetryableSkipsRetries(t *testing.T) {
	queue := NewQueue(1)
	var runs atomic.Int32
	queue.RegisterHandler("perm", func(context.Context, string, string) error {
		runs.Add(1)
		return NonRetryable(errors.New("bad input"))
	})
	queue.Start()
	if err := queue.Enqueue(context.Background(), Job{ID: "1", Type: "perm"}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && runs.Load() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	queue.Stop()
	if got := runs.Load(); got != 1 {
		t.Fatalf("expected 1 run for NonRetryable error, got %d", got)
	}
}
