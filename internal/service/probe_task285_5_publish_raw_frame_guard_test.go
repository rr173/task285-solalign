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

func TestPublishRejectsRevertedFrames(t *testing.T) {
	app, _ := newProbeApp(t)
	ctx := context.Background()
	run, err := app.CreateRun(ctx, "r", "m", 30)
	if err != nil {
		t.Fatal(err)
	}
	p, err := app.RegisterPayload(ctx, run.ID, "temp", "temperature")
	if err != nil {
		t.Fatal(err)
	}
	anchor := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	if _, err := app.AddDateline(ctx, run.ID, anchor, 100); err != nil {
		t.Fatal(err)
	}
	local := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)
	pkt, err := app.ClockSvc.Register(ctx, &model.ClockPacket{
		RunID: run.ID, PayloadID: p.ID, BootID: 0, LocalTime: local, UTCTime: local.Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Ingest.Ingest(ctx, &model.Frame{
		RunID: run.ID, PayloadID: p.ID, Seq: 1, BootID: 0,
		LocalTime: local, Metric: "temp", Value: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Calibrator.ConvertAll(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	draft, err := app.Snapshot.CreateDraft(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Quarantine.QuarantineClock(ctx, run.ID, pkt.Packet.ID, "invalid"); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Snapshot.Publish(ctx, run.ID, draft.ID); err == nil {
		t.Fatal("expected publish to fail after quarantine reverted frames")
	}
	runGot, err := app.Runs.Get(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if runGot.Status == model.RunPublished {
		t.Fatalf("run published despite reverted frames")
	}
}
