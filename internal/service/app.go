// Package service 是应用编排层：把 store、ingest、calib、align、quarantine、snapshot
// 组装为可调用的用例，维护运行状态机（receiving→calibrating→associating→published→sealed）。
package service

import (
	"context"
	"fmt"
	"time"

	"task285-solalign/internal/align"
	"task285-solalign/internal/calib"
	"task285-solalign/internal/ingest"
	"task285-solalign/internal/model"
	"task285-solalign/internal/quarantine"
	"task285-solalign/internal/snapshot"
	"task285-solalign/internal/store"
)

// App 聚合所有用例。
type App struct {
	Runs        *store.RunStore
	Payloads    *store.PayloadStore
	Frames      *store.FrameStore
	Clocks      *store.ClockStore
	Datelines   *store.DatelineStore
	Events      *store.EventStore
	Snapshots   *store.SnapshotStore
	Quarantines *store.QuarantineStore

	Ingest     *ingest.Ingestor
	Calibrator *calib.Calibrator
	ClockSvc   *calib.ClockService
	Aligner    *align.Aligner
	Quarantine *quarantine.Service
	Snapshot   *snapshot.Publisher
}

// New 组装全部依赖。
func New(db *store.DB) *App {
	runs := store.NewRunStore(db)
	payloads := store.NewPayloadStore(db)
	frames := store.NewFrameStore(db)
	clocks := store.NewClockStore(db)
	datelines := store.NewDatelineStore(db)
	events := store.NewEventStore(db)
	snaps := store.NewSnapshotStore(db)
	quars := store.NewQuarantineStore(db)

	return &App{
		Runs: runs, Payloads: payloads, Frames: frames, Clocks: clocks,
		Datelines: datelines, Events: events, Snapshots: snaps, Quarantines: quars,
		Ingest:     ingest.New(frames, runs),
		Calibrator: calib.New(frames, clocks, datelines, runs),
		ClockSvc:   calib.NewClockService(clocks, payloads, runs),
		Aligner:    align.New(frames, events, runs),
		Quarantine: quarantine.New(clocks, frames, events, quars, runs),
		Snapshot:   snapshot.New(frames, clocks, events, snaps, runs),
	}
}

// CreateRun 创建运行（receiving）。
func (a *App) CreateRun(ctx context.Context, name, mission string, windowSecs float64) (*model.Run, error) {
	if name == "" {
		return nil, fmt.Errorf("name is required")
	}
	if windowSecs <= 0 {
		windowSecs = 30
	}
	now := time.Now().UTC()
	r := &model.Run{
		ID:         fmt.Sprintf("run-%d", now.UnixNano()),
		Name:       name,
		Mission:    mission,
		Status:     model.RunReceiving,
		WindowSecs: windowSecs,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := a.Runs.Create(ctx, r); err != nil {
		return nil, err
	}
	return r, nil
}

// RegisterPayload 注册载荷。
func (a *App) RegisterPayload(ctx context.Context, runID, name, kind string) (*model.Payload, error) {
	if _, err := a.Runs.Get(ctx, runID); err != nil {
		return nil, err
	}
	dup, err := a.Payloads.ExistsByRun(ctx, runID, name)
	if err != nil {
		return nil, err
	}
	if dup {
		return nil, fmt.Errorf("%w: payload %s already exists in run %s", model.ErrConflict, name, runID)
	}
	p := &model.Payload{
		ID:        fmt.Sprintf("p-%d", time.Now().UnixNano()),
		RunID:     runID,
		Name:      name,
		Kind:      kind,
		CreatedAt: time.Now().UTC(),
	}
	if err := a.Payloads.Create(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

// AddDateline 添加日界标记（自动激活为新日界）。
func (a *App) AddDateline(ctx context.Context, runID string, anchorUTC time.Time, solNumber int64) (*model.Dateline, error) {
	if _, err := a.Runs.Get(ctx, runID); err != nil {
		return nil, err
	}
	d := &model.Dateline{
		ID:        fmt.Sprintf("dl-%d", time.Now().UnixNano()),
		RunID:     runID,
		AnchorUTC: anchorUTC,
		SolNumber: solNumber,
		Active:    true,
		CreatedAt: time.Now().UTC(),
	}
	if err := a.Datelines.Create(ctx, d); err != nil {
		return nil, err
	}
	return d, nil
}

// SealRun 封存运行（只读）。
func (a *App) SealRun(ctx context.Context, runID string) (*model.Run, error) {
	run, err := a.Runs.Get(ctx, runID)
	if err != nil {
		return nil, err
	}
	if run.Status == model.RunSealed {
		return run, nil
	}
	if err := a.Runs.UpdateStatus(ctx, runID, model.RunSealed); err != nil {
		return nil, err
	}
	run.Status = model.RunSealed
	return run, nil
}

// PublishRun 发布运行对齐版本：创建快照并发布（published）。
func (a *App) PublishRun(ctx context.Context, runID string) (*model.AlignmentSnapshot, error) {
	draft, err := a.Snapshot.CreateDraft(ctx, runID)
	if err != nil {
		return nil, err
	}
	return a.Snapshot.Publish(ctx, runID, draft.ID)
}
