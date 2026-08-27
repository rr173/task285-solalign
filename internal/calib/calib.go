// Package calib 实现载荷帧的时标换算：
//  1. 用载荷 boot 对应的最新时钟包把本地时间换算为 UTC；
//  2. 用运行激活日界把 UTC 换算为火星日（sol）时标；
//  3. 检测换算后时序倒退（跨帧不变量）并标记冲突。
package calib

import (
	"context"
	"fmt"
	"time"

	"task285-solalign/internal/model"
	"task285-solalign/internal/store"
)

// Calibrator 是校时换算的编排组件。
type Calibrator struct {
	frames   *store.FrameStore
	clocks   *store.ClockStore
	dateline *store.DatelineStore
	runs     *store.RunStore
}

// New 构造 Calibrator。
func New(frames *store.FrameStore, clocks *store.ClockStore, dateline *store.DatelineStore, runs *store.RunStore) *Calibrator {
	return &Calibrator{frames: frames, clocks: clocks, dateline: dateline, runs: runs}
}

// ConvertResult 记录单帧换算结果。
type ConvertResult struct {
	FrameID   string            `json:"frame_id"`
	PayloadID string            `json:"payload_id"`
	BootID    int64             `json:"boot_id"`
	Status    model.FrameStatus `json:"status"`
	UTCTime   time.Time         `json:"utc_time"`
	Sol       int64             `json:"sol"`
	SolSecond float64           `json:"sol_second"`
	ClockID   string            `json:"clock_id"`
	Error     string            `json:"error,omitempty"`
}

// ConvertAll 换算运行下全部原始帧；返回每帧结果。
// 规则：
//   - 运行不存在 → ErrNotFound；
//   - 运行封存 → ErrSealedRun；
//   - 无激活日界 → ErrDatelineMissing（整批停止）；
//   - 某 boot 无时钟包 → 该帧标记 conflict（不阻塞其它帧）；
//   - 换算后同一载荷内 UTC 倒退 → 标记 conflict（时标冲突）。
func (c *Calibrator) ConvertAll(ctx context.Context, runID string) ([]*ConvertResult, error) {
	run, err := c.runs.Get(ctx, runID)
	if err != nil {
		return nil, err
	}
	if run.Status == model.RunSealed {
		return nil, fmt.Errorf("%w: run %s is sealed", model.ErrSealedRun, runID)
	}
	dl, err := c.dateline.GetActive(ctx, runID)
	if err != nil {
		return nil, err
	}
	if dl == nil {
		return nil, fmt.Errorf("%w: run %s has no active dateline", model.ErrDatelineMissing, runID)
	}
	raws, err := c.frames.ListByStatus(ctx, runID, model.FrameRaw)
	if err != nil {
		return nil, err
	}
	results := make([]*ConvertResult, 0, len(raws))
	for _, f := range raws {
		res := c.convertOne(ctx, f, dl)
		results = append(results, res)
	}
	return results, nil
}

// convertOne 换算单帧。
func (c *Calibrator) convertOne(ctx context.Context, f *model.Frame, dl *model.Dateline) *ConvertResult {
	res := &ConvertResult{FrameID: f.ID, PayloadID: f.PayloadID, BootID: f.BootID, Status: model.FrameConflict}
	pkt, err := c.clocks.LatestByBoot(ctx, f.RunID, f.PayloadID, f.BootID)
	if err != nil {
		res.Error = err.Error()
		_ = c.frames.MarkConflict(ctx, f.ID)
		return res
	}
	if pkt == nil {
		res.Error = fmt.Sprintf("clock packet missing: payload %s boot %d", f.PayloadID, f.BootID)
		_ = c.frames.MarkConflict(ctx, f.ID)
		return res
	}
	utc := f.LocalTime.Add(time.Duration(pkt.OffsetSecs * float64(time.Second)))
	sol := model.ConvertUTCToSol(utc, dl.AnchorUTC, dl.SolNumber)

	// 时标倒退检测：参考载荷内本地时标最晚帧（重启场景）
	prev, perr := c.frames.LatestLocalByPayload(ctx, f.RunID, f.PayloadID)
	if perr == nil && prev != nil && prev.Seq < f.Seq {
		prevUTC := prev.UTCTime
		if prevUTC.IsZero() {
			prevUTC = prev.LocalTime
		}
		if !prevUTC.IsZero() && utc.Before(prevUTC) {
			res.Error = fmt.Sprintf("time regression: utc %s < prev %s", utc, prevUTC)
			_ = c.frames.MarkConflict(ctx, f.ID)
			return res
		}
	}

	utcStr := utc.UTC().Format(time.RFC3339Nano)
	if err := c.frames.UpdateConverted(ctx, f.ID, utcStr, sol.Sol, sol.SolSecond, pkt.ID); err != nil {
		res.Error = err.Error()
		return res
	}
	_ = c.clocks.MarkApplied(ctx, pkt.ID)
	res.Status = model.FrameConverted
	res.UTCTime = utc
	res.Sol = sol.Sol
	res.SolSecond = sol.SolSecond
	res.ClockID = pkt.ID
	return res
}

// Reconvert 重新换算指定帧（隔离解除后调用）。
func (c *Calibrator) Reconvert(ctx context.Context, runID, frameID string) (*ConvertResult, error) {
	f, err := c.frames.Get(ctx, frameID)
	if err != nil {
		return nil, err
	}
	if f.RunID != runID {
		return nil, fmt.Errorf("%w: frame %s not in run %s", model.ErrPayloadMismatch, frameID, runID)
	}
	dl, err := c.dateline.GetActive(ctx, runID)
	if err != nil {
		return nil, err
	}
	if dl == nil {
		return nil, fmt.Errorf("%w: run %s has no active dateline", model.ErrDatelineMissing, runID)
	}
	return c.convertOne(ctx, f, dl), nil
}
