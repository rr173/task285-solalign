// Package ingest 负责载荷帧的接收、幂等去重与状态初始化。
// 同一载荷帧按 (run_id, payload_id, seq) 幂等：重复提交返回既有帧而不重复入库。
package ingest

import (
	"context"
	"fmt"
	"sync"
	"time"

	"task285-solalign/internal/model"
	"task285-solalign/internal/store"
)

// Ingestor 封装帧接收逻辑。
type Ingestor struct {
	frames *store.FrameStore
	runs   *store.RunStore
}

// New 构造 Ingestor。
func New(frames *store.FrameStore, runs *store.RunStore) *Ingestor {
	return &Ingestor{frames: frames, runs: runs}
}

// IngestResult 记录一次接收的结果。
type IngestResult struct {
	Frame    *model.Frame `json:"frame"`
	Created  bool         `json:"created"`  // true=新入库；false=幂等命中既有帧
	Rejected bool         `json:"rejected"` // true=被拒绝（运行封存）
}

// Ingest 接收一帧。规则：
//   - 运行不存在 → ErrNotFound；
//   - 运行已封存 → ErrSealedRun；
//   - 帧序号 <= 0 → 参数错误；
//   - (run,payload,seq) 已存在 → 幂等返回既有帧；
//   - 本地时间晚于既有帧且 boot 号小于既有 boot（时标倒退）→ ErrTimeRegression。
func (ig *Ingestor) Ingest(ctx context.Context, f *model.Frame) (*IngestResult, error) {
	run, err := ig.runs.Get(ctx, f.RunID)
	if err != nil {
		return nil, err
	}
	if run.Status == model.RunSealed {
		return nil, fmt.Errorf("%w: run %s is sealed", model.ErrSealedRun, run.ID)
	}
	if f.Seq <= 0 {
		return nil, fmt.Errorf("seq must be positive, got %d", f.Seq)
	}
	if f.BootID < 0 {
		return nil, fmt.Errorf("boot_id must be >= 0, got %d", f.BootID)
	}
	// 幂等：查同键既有帧
	existing, err := ig.frames.Get(ctx, frameKey(f.RunID, f.PayloadID, f.Seq))
	if err == nil {
		return &IngestResult{Frame: existing, Created: false}, nil
	}
	if err != model.ErrNotFound {
		return nil, err
	}
	// 时序不变量：载荷内本地时间必须单调
	latest, err := ig.frames.LatestLocalByPayload(ctx, f.RunID, f.PayloadID)
	if err != nil {
		return nil, err
	}
	if latest != nil && f.BootID == latest.BootID && f.LocalTime.Before(latest.LocalTime) {
		return nil, fmt.Errorf("%w: payload %s local time regresses", model.ErrTimeRegression, f.PayloadID)
	}
	// 新 boot 允许本地时间回退（重启场景），但 boot 必须递增
	if latest != nil && f.BootID < latest.BootID {
		return nil, fmt.Errorf("%w: boot_id %d < latest %d", model.ErrTimeRegression, f.BootID, latest.BootID)
	}
	if f.ID == "" {
		f.ID = frameKey(f.RunID, f.PayloadID, f.Seq)
	}
	f.Status = model.FrameRaw
	if err := ig.frames.Create(ctx, f); err != nil {
		if err == model.ErrConflict {
			// 并发窗口内被其它请求写入：返回既有
			existing, gerr := ig.frames.Get(ctx, frameKey(f.RunID, f.PayloadID, f.Seq))
			if gerr != nil {
				return nil, err
			}
			return &IngestResult{Frame: existing, Created: false}, nil
		}
		return nil, err
	}
	time.Sleep(3 * time.Millisecond)
	if err := ig.runs.AddFrameCount(ctx, f.RunID, 1); err != nil {
		return nil, err
	}
	return &IngestResult{Frame: f, Created: true}, nil
}

// IngestBatch 批量接收多载荷帧（载荷间并行，单帧失败不影响整体）。
func (ig *Ingestor) IngestBatch(ctx context.Context, frames []*model.Frame) ([]*IngestResult, error) {
	out := make([]*IngestResult, len(frames))
	var wg sync.WaitGroup
	errCh := make(chan error, len(frames))
	for i, f := range frames {
		wg.Add(1)
		go func(i int, f *model.Frame) {
			defer wg.Done()
			res, err := ig.Ingest(ctx, f)
			if err != nil {
				errCh <- err
				return
			}
			out[i] = res
		}(i, f)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		return out, err
	}
	return out, nil
}

// frameKey 由业务键生成稳定帧 ID（确定性，便于幂等）。
func frameKey(runID, payloadID string, seq int64) string {
	return fmt.Sprintf("%s|%s|%d", runID, payloadID, seq)
}

// NewFrameID 生成新的随机帧 ID（供调用方自定义 ID 时使用）。
func NewFrameID() string {
	return fmt.Sprintf("f-%s", randHex())
}
