package worker

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"
)

const recordClickTimeout = 5 * time.Second

type ClickEvent struct {
	URLID     string
	ClickedAt time.Time
}

type WorkerStats struct {
	Processed int64
	Failed    int64
	Dropped   int64
}

type AnalyticsRecorder interface {
	RecordClick(ctx context.Context, urlID string, clickedAt time.Time) error
}

type AnalyticsWorker struct {
	recorder    AnalyticsRecorder
	logger      *slog.Logger
	workerCount int
	jobs        chan ClickEvent

	startOnce sync.Once
	wg        sync.WaitGroup

	// Guards closed flag and sending/closing on jobs to prevent send-on-closed-channel panics.
	mu     sync.RWMutex
	closed bool

	processed atomic.Int64
	failed    atomic.Int64
	dropped   atomic.Int64
}

func NewAnalyticsWorker(recorder AnalyticsRecorder, logger *slog.Logger, workerCount, queueSize int) *AnalyticsWorker {
	if workerCount <= 0 {
		workerCount = 2
	}
	if queueSize <= 0 {
		queueSize = 256
	}

	return &AnalyticsWorker{
		recorder:    recorder,
		logger:      logger,
		workerCount: workerCount,
		jobs:        make(chan ClickEvent, queueSize),
	}
}

// Start launches the worker pool exactly once.
func (w *AnalyticsWorker) Start() {
	w.startOnce.Do(func() {
		w.logger.Info("starting analytics worker pool", "workers", w.workerCount, "queue_size", cap(w.jobs))
		for i := 0; i < w.workerCount; i++ {
			w.wg.Add(1)
			go w.run(i + 1)
		}
	})
}

// Enqueue submits a click event safely without blocking the caller.
func (w *AnalyticsWorker) Enqueue(event ClickEvent) bool {
	w.mu.RLock()
	if w.closed {
		w.mu.RUnlock()
		w.dropped.Add(1)
		return false
	}

	select {
	case w.jobs <- event:
		w.mu.RUnlock()
		return true
	default:
		w.mu.RUnlock()
		w.dropped.Add(1)
		w.logger.Warn("analytics queue full, dropping click event", "url_id", event.URLID)
		return false
	}
}

// Stop closes the queue and waits for queued events to finish until ctx expires.
func (w *AnalyticsWorker) Stop(ctx context.Context) error {
	w.mu.Lock()
	if !w.closed {
		w.closed = true
		close(w.jobs)
	}
	w.mu.Unlock()

	done := make(chan struct{})
	go func() {
		w.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (w *AnalyticsWorker) Stats() WorkerStats {
	return WorkerStats{
		Processed: w.processed.Load(),
		Failed:    w.failed.Load(),
		Dropped:   w.dropped.Load(),
	}
}

func (w *AnalyticsWorker) run(workerID int) {
	defer w.wg.Done()

	for event := range w.jobs {
		w.processOne(workerID, event)
	}
}

func (w *AnalyticsWorker) processOne(workerID int, event ClickEvent) {
	defer func() {
		if r := recover(); r != nil {
			w.failed.Add(1)
			w.logger.Error("analytics worker recovered from panic", "worker_id", workerID, "url_id", event.URLID, "panic", r)
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), recordClickTimeout)
	defer cancel()

	if err := w.recorder.RecordClick(ctx, event.URLID, event.ClickedAt); err != nil {
		w.failed.Add(1)
		w.logger.Error("failed to record click", "worker_id", workerID, "url_id", event.URLID, "error", err)
		return
	}

	w.processed.Add(1)
}
