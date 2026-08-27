package service

import (
	"context"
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

func TestQuarantineDeletesStaleAssociationEvents(t *testing.T) {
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
	var clockID string
	for _, p := range []string{p1.ID, p2.ID} {
		pkt, err := app.ClockSvc.Register(ctx, &model.ClockPacket{
			RunID: run.ID, PayloadID: p, BootID: 0, LocalTime: local, UTCTime: local.Add(time.Hour),
		})
		if err != nil {
			t.Fatal(err)
		}
		if p == p1.ID {
			clockID = pkt.Packet.ID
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
	if _, err := app.Aligner.Associate(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	before, err := app.Events.CountByRun(ctx, run.ID)
	if err != nil || before == 0 {
		t.Fatalf("expected events before quarantine, got %d err=%v", before, err)
	}
	if _, err := app.Quarantine.QuarantineClock(ctx, run.ID, clockID, "bad clock"); err != nil {
		t.Fatal(err)
	}
	after, err := app.Events.CountByRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after != 0 {
		t.Fatalf("stale events=%d want=0 after quarantine", after)
	}
}
