package service

import (
	"context"
	"testing"
	"time"

	"task285-solalign/internal/model"
	"task285-solalign/internal/store"
)

// newTestApp 创建隔离的临时库应用。
func newTestApp(t *testing.T) (*App, *store.DB) {
	t.Helper()
	db, err := store.Open(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return New(db), db
}

func TestConvertOffsetApplied(t *testing.T) {
	app, _ := newTestApp(t)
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
	utc := local.Add(2 * time.Hour)
	if _, err := app.ClockSvc.Register(ctx, &model.ClockPacket{
		RunID: run.ID, PayloadID: p.ID, BootID: 0, LocalTime: local, UTCTime: utc,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Ingest.Ingest(ctx, &model.Frame{
		RunID: run.ID, PayloadID: p.ID, Seq: 1, BootID: 0,
		LocalTime: local, Metric: "temp", Value: 1,
	}); err != nil {
		t.Fatal(err)
	}
	res, err := app.Calibrator.ConvertAll(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 1 || res[0].Status != model.FrameConverted {
		t.Fatalf("convert result: %+v", res)
	}
	wantUTC := local.Add(2 * time.Hour)
	if !res[0].UTCTime.Equal(wantUTC) {
		t.Fatalf("utc=%v want %v", res[0].UTCTime, wantUTC)
	}
}

func TestConvertConflictOnMissingClock(t *testing.T) {
	app, _ := newTestApp(t)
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
	// 不注册时钟包，直接换算 → 帧标记 conflict
	if _, err := app.Ingest.Ingest(ctx, &model.Frame{
		RunID: run.ID, PayloadID: p.ID, Seq: 1, BootID: 0,
		LocalTime: time.Now(), Metric: "temp", Value: 1,
	}); err != nil {
		t.Fatal(err)
	}
	res, err := app.Calibrator.ConvertAll(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res[0].Status != model.FrameConflict {
		t.Fatalf("want conflict, got %s (%s)", res[0].Status, res[0].Error)
	}
}

func TestSealedRunRejectsModification(t *testing.T) {
	app, _ := newTestApp(t)
	ctx := context.Background()
	run, err := app.CreateRun(ctx, "r", "m", 30)
	if err != nil {
		t.Fatal(err)
	}
	p, err := app.RegisterPayload(ctx, run.ID, "temp", "temperature")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.SealRun(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	_, err = app.Ingest.Ingest(ctx, &model.Frame{
		RunID: run.ID, PayloadID: p.ID, Seq: 1, BootID: 0,
		LocalTime: time.Now(), Metric: "temp", Value: 1,
	})
	if err == nil {
		t.Fatal("expected sealed error")
	}
}

func TestFrameIdempotency(t *testing.T) {
	app, _ := newTestApp(t)
	ctx := context.Background()
	run, err := app.CreateRun(ctx, "r", "m", 30)
	if err != nil {
		t.Fatal(err)
	}
	p, err := app.RegisterPayload(ctx, run.ID, "temp", "temperature")
	if err != nil {
		t.Fatal(err)
	}
	f := &model.Frame{
		RunID: run.ID, PayloadID: p.ID, Seq: 7, BootID: 0,
		LocalTime: time.Now(), Metric: "temp", Value: 1,
	}
	r1, err := app.Ingest.Ingest(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	r2, err := app.Ingest.Ingest(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	if !r1.Created || r2.Created {
		t.Fatalf("idempotency broken: r1.created=%v r2.created=%v", r1.Created, r2.Created)
	}
	if r1.Frame.ID != r2.Frame.ID {
		t.Fatalf("ids differ: %s vs %s", r1.Frame.ID, r2.Frame.ID)
	}
}

func TestSnapshotPublishAndImmutable(t *testing.T) {
	app, _ := newTestApp(t)
	ctx := context.Background()
	run, err := app.CreateRun(ctx, "r", "m", 30)
	if err != nil {
		t.Fatal(err)
	}
	p1, _ := app.RegisterPayload(ctx, run.ID, "temp", "temperature")
	p2, _ := app.RegisterPayload(ctx, run.ID, "spec", "spectrum")
	anchor := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	if _, err := app.AddDateline(ctx, run.ID, anchor, 100); err != nil {
		t.Fatal(err)
	}
	local := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)
	for _, p := range []string{p1.ID, p2.ID} {
		if _, err := app.ClockSvc.Register(ctx, &model.ClockPacket{
			RunID: run.ID, PayloadID: p, BootID: 0, LocalTime: local, UTCTime: local.Add(3600 * time.Second),
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := app.Ingest.Ingest(ctx, &model.Frame{
		RunID: run.ID, PayloadID: p1.ID, Seq: 1, BootID: 0,
		LocalTime: local, Metric: "temp", Value: 280,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Ingest.Ingest(ctx, &model.Frame{
		RunID: run.ID, PayloadID: p2.ID, Seq: 1, BootID: 0,
		LocalTime: local.Add(10 * time.Second), Metric: "flux", Value: 2,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Calibrator.ConvertAll(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	assoc, err := app.Aligner.Associate(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if assoc.Matched != 1 {
		t.Fatalf("matched=%d want 1", assoc.Matched)
	}
	snap, err := app.PublishRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Status != model.SnapshotPublished {
		t.Fatalf("snapshot status=%s", snap.Status)
	}
	// 再次发布已发布快照 → 拒绝
	_, err = app.Snapshot.Publish(ctx, run.ID, snap.ID)
	if err == nil {
		t.Fatal("expected immutable snapshot error")
	}
}
