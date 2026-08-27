// Package snapshot 实现对齐快照的创建与发布。
// 快照冻结：帧集合 + 校时包集合 + 关联事件集合；发布后不可变，
// 新换算只能生成更高版本的替代快照，历史快照标记为 superseded。
package snapshot

import (
	"context"
	"fmt"
	"time"

	"task285-solalign/internal/model"
	"task285-solalign/internal/store"
)

// Publisher 是快照发布组件。
type Publisher struct {
	frames *store.FrameStore
	clocks *store.ClockStore
	events *store.EventStore
	snaps  *store.SnapshotStore
	runs   *store.RunStore
}

// New 构造 Publisher。
func New(frames *store.FrameStore, clocks *store.ClockStore, events *store.EventStore,
	snaps *store.SnapshotStore, runs *store.RunStore) *Publisher {
	return &Publisher{frames: frames, clocks: clocks, events: events, snaps: snaps, runs: runs}
}

// CreateDraft 创建草稿快照：冻结当前已换算帧、已应用校时包与已确认事件。
// 运行无已换算帧 → ErrFrameNotConverted。
func (p *Publisher) CreateDraft(ctx context.Context, runID string) (*model.AlignmentSnapshot, error) {
	run, err := p.runs.Get(ctx, runID)
	if err != nil {
		return nil, err
	}
	if run.Status == model.RunSealed {
		return nil, fmt.Errorf("%w: run %s is sealed", model.ErrSealedRun, runID)
	}
	conv, err := p.frames.ListConverted(ctx, runID)
	if err != nil {
		return nil, err
	}
	if len(conv) == 0 {
		return nil, fmt.Errorf("%w: run %s has no converted frames", model.ErrFrameNotConverted, runID)
	}
	clocks, err := p.clocks.ListByRun(ctx, runID)
	if err != nil {
		return nil, err
	}
	events, err := p.events.ListByRun(ctx, runID)
	if err != nil {
		return nil, err
	}
	ver, err := p.snaps.NextVersion(ctx, runID)
	if err != nil {
		return nil, err
	}
	snap := &model.AlignmentSnapshot{
		ID:         fmt.Sprintf("snap-%d", time.Now().UnixNano()),
		RunID:      runID,
		Version:    ver,
		Status:     model.SnapshotDraft,
		FrameCount: len(conv),
		CreatedAt:  time.Now().UTC(),
	}
	for _, f := range conv {
		snap.FrameIDs = append(snap.FrameIDs, f.ID)
	}
	for _, c := range clocks {
		if c.Applied {
			snap.ClockIDs = append(snap.ClockIDs, c.ID)
		}
	}
	for _, e := range events {
		if e.Status == model.EventConfirmed || e.Status == model.EventVetoed {
			snap.EventIDs = append(snap.EventIDs, e.ID)
		}
	}
	if err := p.snaps.Create(ctx, snap); err != nil {
		return nil, err
	}
	return snap, nil
}

// Publish 发布草稿快照：不可变；同运行先前 published 快照转为 superseded。
func (p *Publisher) Publish(ctx context.Context, runID, snapshotID string) (*model.AlignmentSnapshot, error) {
	snap, err := p.snaps.Get(ctx, snapshotID)
	if err != nil {
		return nil, err
	}
	if snap.RunID != runID {
		return nil, fmt.Errorf("%w: snapshot %s not in run %s", model.ErrPayloadMismatch, snapshotID, runID)
	}
	if snap.Status == model.SnapshotPublished {
		return nil, fmt.Errorf("%w: snapshot %s already published", model.ErrSnapshotPublished, snapshotID)
	}
	pubAt := time.Now().UTC()
	if err := p.snaps.Publish(ctx, snapshotID, runID, pubAt.UTC().Format(time.RFC3339Nano)); err != nil {
		return nil, err
	}
	for _, fid := range snap.FrameIDs {
		f, err := p.frames.Get(ctx, fid)
		if err != nil {
			return nil, err
		}
		if f.Status != model.FrameConverted {
			return nil, fmt.Errorf("%w: snapshot %s references frame %s in status %s",
				model.ErrFrameNotConverted, snapshotID, fid, f.Status)
		}
	}
	if err := p.runs.UpdateStatus(ctx, runID, model.RunPublished); err != nil {
		return nil, err
	}
	snap.Status = model.SnapshotPublished
	snap.PublishedAt = &pubAt
	return snap, nil
}

// Get 读取快照详情。
func (p *Publisher) Get(ctx context.Context, snapshotID string) (*model.AlignmentSnapshot, error) {
	return p.snaps.Get(ctx, snapshotID)
}

// List 列出运行全部快照。
func (p *Publisher) List(ctx context.Context, runID string) ([]*model.AlignmentSnapshot, error) {
	return p.snaps.ListByRun(ctx, runID)
}
