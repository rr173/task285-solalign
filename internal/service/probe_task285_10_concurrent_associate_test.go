package service

import (
	"context"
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

func TestConcurrentAssociateExactEventCount(t *testing.T) {
	app, _ := newProbeApp(t)
	ctx := context.Background()
	run, err := app.CreateRun(ctx, "r", "m", 30)
	if err != nil {
		t.Fatal(err)
	}
	p1, err := app.RegisterPayload(ctx, run.ID, "temp", "temperature")
	if err != nil {
		t.Fatal(err)
	}
	p2, err := app.RegisterPayload(ctx, run.ID, "spec", "spectrum")
	if err != nil {
		t.Fatal(err)
	}
	anchor := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	if _, err := app.AddDateline(ctx, run.ID, anchor, 100); err != nil {
		t.Fatal(err)
	}
	local := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)
	for _, pid := range []string{p1.ID, p2.ID} {
		if _, err := app.ClockSvc.Register(ctx, &model.ClockPacket{
			RunID: run.ID, PayloadID: pid, BootID: 0, LocalTime: local, UTCTime: local.Add(time.Hour),
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, spec := range []struct {
		pid string
		seq int64
	}{
		{p1.ID, 1}, {p2.ID, 1},
	} {
		if _, err := app.Ingest.Ingest(ctx, &model.Frame{
			RunID: run.ID, PayloadID: spec.pid, Seq: spec.seq, BootID: 0,
			LocalTime: local, Metric: "m", Value: 1,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := app.Calibrator.ConvertAll(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	const workers = 20
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = app.Aligner.Associate(ctx, run.ID)
		}()
	}
	wg.Wait()
	dbCount, err := app.Events.CountByRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	got, err := app.Runs.Get(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.EventCount != dbCount {
		t.Fatalf("run.event_count=%d db=%d", got.EventCount, dbCount)
	}
	if dbCount != 1 {
		t.Fatalf("event rows=%d want exactly 1", dbCount)
	}
	events, err := app.Events.ListByRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, e := range events {
		key := e.FrameAID + "|" + e.FrameBID
		if e.FrameAID > e.FrameBID {
			key = e.FrameBID + "|" + e.FrameAID
		}
		seen[key]++
	}
	for key, n := range seen {
		if n != 1 {
			t.Fatalf("duplicate event pair %s count=%d", key, n)
		}
	}
}
