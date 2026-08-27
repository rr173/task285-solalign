package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"task285-solalign/internal/model"
)

func newProbeDB(t *testing.T) *DB {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "probe.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestFrameListsDoNotShareBackingArray(t *testing.T) {
	db := newProbeDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	run := &model.Run{
		ID: "run-a", Name: "a", Mission: "m", Status: model.RunReceiving,
		WindowSecs: 30, CreatedAt: now, UpdatedAt: now,
	}
	if err := NewRunStore(db).Create(ctx, run); err != nil {
		t.Fatal(err)
	}
	ps := NewPayloadStore(db)
	if err := ps.Create(ctx, &model.Payload{
		ID: "p1", RunID: run.ID, Name: "temp", Kind: "temperature", CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	fs := NewFrameStore(db)
	f1 := &model.Frame{
		ID: "f1", RunID: run.ID, PayloadID: "p1", Seq: 1, BootID: 0,
		LocalTime: now, Metric: "temp", Value: 1, Status: model.FrameRaw,
	}
	f2 := &model.Frame{
		ID: "f2", RunID: run.ID, PayloadID: "p1", Seq: 2, BootID: 0,
		LocalTime: now.Add(time.Second), Metric: "temp", Value: 2, Status: model.FrameRaw,
	}
	if err := fs.Create(ctx, f1); err != nil {
		t.Fatal(err)
	}
	if err := fs.Create(ctx, f2); err != nil {
		t.Fatal(err)
	}
	first, err := fs.ListByRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) < 2 {
		t.Fatalf("want 2 frames, got %d", len(first))
	}
	wantStatus := first[0].Status
	second, err := fs.ListByRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(second) == 0 {
		t.Fatal("second list empty")
	}
	second[0].Status = model.FrameConflict
	if first[0].Status != wantStatus {
		t.Fatalf("first list mutated: status=%s want=%s", first[0].Status, wantStatus)
	}
}
