package worker

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

const recordClickTimeout = 5 * time.Second

type ClickEvent struct {
	URLID     string
	ClickedAt time.Time
}

type AnalyticsRecorder interface {
	RecordClick(ctx context.Context, urlID string, clickedAt time.Time) error
}

type AnalyticsWorker struct {
	recorder    AnalyticsRecorder
	logger      *slog.Logger
	workerCount int
	jobs        chan ClickEvent
	wg          sync.WaitGroup
	stopOnce    sync.Once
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

func (w *AnalyticsWorker) Start() {
	for i := 0; i < w.workerCount; i++ {
		w.wg.Add(1)
		go w.run(i + 1)
	}
}

// Enqueue submits a click event without blocking the redirect response.
func (w *AnalyticsWorker) Enqueue(event ClickEvent) {
	select {
	case w.jobs <- event:
	default:
		w.logger.Warn("analytics queue full, dropping click event", "url_id", event.URLID)
	}
}

// Stop closes the job queue and waits for workers to finish processing queued events.
func (w *AnalyticsWorker) Stop() {
	w.stopOnce.Do(func() {
		close(w.jobs)
	})
	w.wg.Wait()
}

func (w *AnalyticsWorker) run(workerID int) {
	defer w.wg.Done()

	for event := range w.jobs {
		ctx, cancel := context.WithTimeout(context.Background(), recordClickTimeout)
		err := w.recorder.RecordClick(ctx, event.URLID, event.ClickedAt)
		cancel()

		if err != nil {
			w.logger.Error("failed to record click", "worker_id", workerID, "url_id", event.URLID, "error", err)
		}
	}
}
