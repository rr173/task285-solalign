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

func TestQuarantineRecordsAffectedFrameIDs(t *testing.T) {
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
	for seq := int64(1); seq <= 2; seq++ {
		if _, err := app.Ingest.Ingest(ctx, &model.Frame{
			RunID: run.ID, PayloadID: p.ID, Seq: seq, BootID: 0,
			LocalTime: local.Add(time.Duration(seq) * time.Second),
			Metric: "temp", Value: float64(seq),
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := app.Calibrator.ConvertAll(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	res, err := app.Quarantine.QuarantineClock(ctx, run.ID, pkt.Packet.ID, "bad")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Quarantine.AffectedFrames) != 2 {
		t.Fatalf("affected_frames=%d want=2", len(res.Quarantine.AffectedFrames))
	}
}
