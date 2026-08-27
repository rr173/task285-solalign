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

func TestConvertDetectsUTCRegressionAcrossBoot(t *testing.T) {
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
	t1 := time.Date(2026, 8, 30, 0, 0, 0, 0, time.UTC)
	if _, err := app.ClockSvc.Register(ctx, &model.ClockPacket{
		RunID: run.ID, PayloadID: p.ID, BootID: 0, LocalTime: t1, UTCTime: t1.Add(-96 * time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Ingest.Ingest(ctx, &model.Frame{
		RunID: run.ID, PayloadID: p.ID, Seq: 1, BootID: 0,
		LocalTime: t1, Metric: "temp", Value: 1,
	}); err != nil {
		t.Fatal(err)
	}
	t2Local := time.Date(2026, 8, 20, 0, 0, 0, 0, time.UTC)
	if _, err := app.ClockSvc.Register(ctx, &model.ClockPacket{
		RunID: run.ID, PayloadID: p.ID, BootID: 1, LocalTime: t2Local, UTCTime: t2Local.Add(216 * time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Ingest.Ingest(ctx, &model.Frame{
		RunID: run.ID, PayloadID: p.ID, Seq: 2, BootID: 1,
		LocalTime: t2Local, Metric: "temp", Value: 2,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Calibrator.ConvertAll(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	t3 := time.Date(2026, 8, 25, 0, 0, 0, 0, time.UTC)
	if _, err := app.ClockSvc.Register(ctx, &model.ClockPacket{
		RunID: run.ID, PayloadID: p.ID, BootID: 2, LocalTime: t3, UTCTime: t3.Add(48 * time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Ingest.Ingest(ctx, &model.Frame{
		RunID: run.ID, PayloadID: p.ID, Seq: 3, BootID: 2,
		LocalTime: t3, Metric: "temp", Value: 3,
	}); err != nil {
		t.Fatal(err)
	}
	res, err := app.Calibrator.ConvertAll(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	var seq3 *model.FrameStatus
	for _, r := range res {
		if r.FrameID == run.ID+"|"+p.ID+"|3" {
			st := r.Status
			seq3 = &st
			break
		}
	}
	if seq3 == nil {
		t.Fatal("missing seq3 convert result")
	}
	if *seq3 != model.FrameConflict {
		t.Fatalf("seq3 status=%s want conflict (UTC regresses vs seq2)", *seq3)
	}
}
