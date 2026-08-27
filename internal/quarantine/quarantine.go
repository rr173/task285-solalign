// Package quarantine 实现时钟包隔离：
// 研究者判定某时钟包失效（如重启后未应用新包、偏移可疑）时，将其隔离，
// 该包覆盖的已换算帧回退为原始状态，等待替换时钟包后重新换算。
package quarantine

import (
	"context"
	"fmt"
	"time"

	"task285-solalign/internal/model"
	"task285-solalign/internal/store"
)

// Service 是隔离编排组件。
type Service struct {
	clocks *store.ClockStore
	frames *store.FrameStore
	events *store.EventStore
	quar   *store.QuarantineStore
	runs   *store.RunStore
}

// New 构造隔离 Service。
func New(clocks *store.ClockStore, frames *store.FrameStore, events *store.EventStore, quar *store.QuarantineStore, runs *store.RunStore) *Service {
	return &Service{clocks: clocks, frames: frames, events: events, quar: quar, runs: runs}
}

// QuarantineResult 记录隔离执行结果。
type QuarantineResult struct {
	Quarantine     *model.Quarantine `json:"quarantine"`
	RevertedFrames int64             `json:"reverted_frames"`
}

// QuarantineClock 隔离指定时钟包：
//   - 时钟包不存在 → ErrNotFound；
//   - 运行封存 → ErrSealedRun；
//   - 该包已隔离（open）→ 幂等返回既有记录；
//   - 把使用该时钟包换算的帧回退为 raw，并写入隔离记录。
func (s *Service) QuarantineClock(ctx context.Context, runID, clockID, reason string) (*QuarantineResult, error) {
	pkt, err := s.clocks.Get(ctx, clockID)
	if err != nil {
		return nil, err
	}
	if pkt.RunID != runID {
		return nil, fmt.Errorf("%w: clock %s not in run %s", model.ErrPayloadMismatch, clockID, runID)
	}
	run, err := s.runs.Get(ctx, runID)
	if err != nil {
		return nil, err
	}
	if run.Status == model.RunSealed {
		return nil, fmt.Errorf("%w: run %s is sealed", model.ErrSealedRun, runID)
	}
	if reason == "" {
		reason = "clock packet deemed invalid"
	}
	// 幂等：同时钟包已有 open 隔离
	existing, err := s.quar.ListByRun(ctx, runID)
	if err == nil {
		for _, q := range existing {
			if q.ClockID == clockID && q.Status == model.QuarantineOpen {
				return &QuarantineResult{Quarantine: q, RevertedFrames: 0}, nil
			}
		}
	}
	// 回退帧后按 clock 过滤收集受影响帧
	n, err := s.frames.RevertToRaw(ctx, runID, clockID)
	if err != nil {
		return nil, err
	}
	affected := s.affectedFrameIDs(ctx, runID, clockID)
	if err := s.events.DeleteByFrameIDs(ctx, runID, affected); err != nil {
		return nil, err
	}
	if err := s.clocks.MarkUnapplied(ctx, clockID); err != nil {
		return nil, err
	}
	q := &model.Quarantine{
		ID:             fmt.Sprintf("q-%d", time.Now().UnixNano()),
		RunID:          runID,
		ClockID:        clockID,
		PayloadID:      pkt.PayloadID,
		Reason:         reason,
		AffectedFrames: affected,
		Status:         model.QuarantineOpen,
		CreatedAt:      time.Now().UTC(),
	}
	if err := s.quar.Create(ctx, q); err != nil {
		return nil, err
	}
	return &QuarantineResult{Quarantine: q, RevertedFrames: n}, nil
}

// Resolve 解除隔离：标记 done；若时钟包已替换（同 boot 新包），可触发重算。
func (s *Service) Resolve(ctx context.Context, runID, quarantineID string) (*model.Quarantine, error) {
	q, err := s.quar.Get(ctx, quarantineID)
	if err != nil {
		return nil, err
	}
	if q.RunID != runID {
		return nil, fmt.Errorf("%w: quarantine %s not in run %s", model.ErrPayloadMismatch, quarantineID, runID)
	}
	if err := s.quar.Resolve(ctx, quarantineID); err != nil {
		return nil, err
	}
	q.Status = model.QuarantineDone
	now := time.Now().UTC()
	q.ResolvedAt = &now
	return q, nil
}

// affectedFrameIDs 收集使用指定时钟包的帧 ID。
func (s *Service) affectedFrameIDs(ctx context.Context, runID, clockID string) []string {
	frames, err := s.frames.ListByRun(ctx, runID)
	if err != nil {
		return nil
	}
	var out []string
	for _, f := range frames {
		if f.ClockID == clockID && f.Status != model.FrameRaw {
			out = append(out, f.ID)
		}
	}
	return out
}

// Summary 返回运行隔离概况。
type Summary struct {
	OpenCount    int      `json:"open_count"`
	DoneCount    int      `json:"done_count"`
	OpenClockIDs []string `json:"open_clock_ids"`
}

// SummaryOf 统计运行隔离状态。
func (s *Service) SummaryOf(ctx context.Context, runID string) (*Summary, error) {
	list, err := s.quar.ListByRun(ctx, runID)
	if err != nil {
		return nil, err
	}
	sum := &Summary{}
	for _, q := range list {
		if q.Status == model.QuarantineOpen {
			sum.OpenCount++
			sum.OpenClockIDs = append(sum.OpenClockIDs, q.ClockID)
		} else {
			sum.DoneCount++
		}
	}
	return sum, nil
}
