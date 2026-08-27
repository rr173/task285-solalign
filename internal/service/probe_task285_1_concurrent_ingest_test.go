package service

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"task285-solalign/internal/model"
	"task285-solalign/internal/store"
)

func newProbeApp(t *testing.T) (*App, *store.DB) {
	t.Helper()
	db, err := store.Open(t.TempDir() + "/probe.db")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return New(db), db
}

func TestConcurrentIngestDistinctSeqFrameCount(t *testing.T) {
	app, _ := newProbeApp(t)
	ctx := context.Background()
	run, err := app.CreateRun(ctx, "probe-run", "m", 30)
	if err != nil {
		t.Fatal(err)
	}
	p, err := app.RegisterPayload(ctx, run.ID, "temp", "temperature")
	if err != nil {
		t.Fatal(err)
	}
	const workers = 20
	var wg sync.WaitGroup
	errCh := make(chan error, workers)
	base := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)
	for i := 1; i <= workers; i++ {
		wg.Add(1)
		go func(seq int64) {
			defer wg.Done()
			_, err := app.Ingest.Ingest(ctx, &model.Frame{
				RunID: run.ID, PayloadID: p.ID, Seq: seq, BootID: 0,
				LocalTime: base,
				Metric: "temp", Value: float64(seq),
			})
			if err != nil {
				errCh <- fmt.Errorf("seq %d: %w", seq, err)
			}
		}(int64(i))
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}
	got, err := app.Runs.Get(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.FrameCount != workers {
		t.Fatalf("frame_count=%d want=%d", got.FrameCount, workers)
	}
}
