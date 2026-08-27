// Package align 实现跨载荷观测的同窗关联：
// 把已换算帧按 (sol, sol_second) 对齐，同一火星日窗口内的不同载荷帧
// 匹配为 same_sol 事件；跨日界或窗口外则标为 mismatch 候选，供人工复核。
package align

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"task285-solalign/internal/model"
	"task285-solalign/internal/store"
)

// Aligner 是跨载荷关联组件。
type Aligner struct {
	frames      *store.FrameStore
	events      *store.EventStore
	runs        *store.RunStore
	associateMu sync.Mutex
}

// New 构造 Aligner。
func New(frames *store.FrameStore, events *store.EventStore, runs *store.RunStore) *Aligner {
	return &Aligner{frames: frames, events: events, runs: runs}
}

// AssociateResult 汇总一次关联扫描。
type AssociateResult struct {
	Matched        int      `json:"matched"` // 新生成的同窗事件
	Mismatch       int      `json:"mismatch"`
	Total          int      `json:"total"`
	Frames         int      `json:"frames"`
	MismatchFrames []string `json:"mismatch_frames"`
}

// Associate 对运行内已换算帧执行跨载荷同窗关联。
// 算法：
//  1. 取全部 converted 帧，按 sol 分组；
//  2. 每个 sol 内按 payload 再分组，载荷间两两比较；
//  3. |sol_second 差| <= window → same_sol；否则 mismatch（并标记帧 is_mismatch）；
//  4. 同帧对已存在事件 → 幂等跳过。
func (a *Aligner) Associate(ctx context.Context, runID string) (*AssociateResult, error) {
	a.associateMu.Lock()
	defer a.associateMu.Unlock()
	run, err := a.runs.Get(ctx, runID)
	if err != nil {
		return nil, err
	}
	if run.Status == model.RunSealed {
		return nil, fmt.Errorf("%w: run %s is sealed", model.ErrSealedRun, runID)
	}
	frames, err := a.frames.ListConverted(ctx, runID)
	if err != nil {
		return nil, err
	}
	res := &AssociateResult{Frames: len(frames)}
	if len(frames) < 2 {
		return res, nil
	}
	existing, err := a.events.ListByRun(ctx, runID)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, e := range existing {
		seen[eventKey(e.FrameAID, e.FrameBID)] = true
	}
	// 按 (sol, payload) 分组
	groups := map[int64]map[string][]*model.Frame{}
	var sols []int64
	for _, f := range frames {
		if groups[f.Sol] == nil {
			groups[f.Sol] = map[string][]*model.Frame{}
			sols = append(sols, f.Sol)
		}
		groups[f.Sol][f.PayloadID] = append(groups[f.Sol][f.PayloadID], f)
	}
	sort.Slice(sols, func(i, j int) bool { return sols[i] < sols[j] })
	now := time.Now().UTC()
	for _, sol := range sols {
		payloads := groups[sol]
		// 载荷内排序（按 sol_second）
		payloadIDs := make([]string, 0, len(payloads))
		for pid := range payloads {
			payloadIDs = append(payloadIDs, pid)
		}
		sort.Strings(payloadIDs)
		for i := 0; i < len(payloadIDs); i++ {
			for j := i + 1; j < len(payloadIDs); j++ {
				faList, fbList := payloads[payloadIDs[i]], payloads[payloadIDs[j]]
				for _, fa := range faList {
					for _, fb := range fbList {
						key := eventKey(fa.ID, fb.ID)
						if seen[key] {
							continue
						}
						delta := abs(fa.SolSecond - fb.SolSecond)
						ev := &model.AssociationEvent{
							ID:        fmt.Sprintf("e-%d", now.UnixNano()),
							RunID:     runID,
							FrameAID:  fa.ID,
							FrameBID:  fb.ID,
							Sol:       sol,
							DeltaSecs: delta,
							Status:    model.EventSameSol,
							CreatedAt: now,
						}
						if delta > run.WindowSecs {
							ev.Status = model.EventMismatch
							ev.Reason = fmt.Sprintf("sol_second delta %.3fs exceeds window %.3fs", delta, run.WindowSecs)
							res.Mismatch++
							res.MismatchFrames = append(res.MismatchFrames, fa.ID, fb.ID)
							_ = a.frames.MarkMismatch(ctx, fa.ID, true)
							_ = a.frames.MarkMismatch(ctx, fb.ID, true)
						} else {
							ev.Reason = fmt.Sprintf("same sol %d, delta %.3fs within window %.3fs", sol, delta, run.WindowSecs)
							res.Matched++
						}
						if err := a.events.Create(ctx, ev); err != nil {
							return res, err
						}
						seen[key] = true
						res.Total++
					}
				}
			}
		}
	}
	n, err := a.events.CountByRun(ctx, runID)
	if err != nil {
		return res, err
	}
	if res.Total == 0 {
		res.Total = n
	}
	if err := a.runs.AddEventCount(ctx, runID, res.Total); err != nil {
		return res, err
	}
	return res, nil
}

// Review 人工复核事件：确认（confirmed）或否决（vetoed）。
func (a *Aligner) Review(ctx context.Context, eventID string, approve bool, reason string) (*model.AssociationEvent, error) {
	ev, err := a.events.Get(ctx, eventID)
	if err != nil {
		return nil, err
	}
	st := model.EventVetoed
	if approve {
		st = model.EventConfirmed
	}
	if reason == "" {
		if approve {
			reason = "manually confirmed"
		} else {
			reason = "manually vetoed"
		}
	}
	if err := a.events.UpdateStatus(ctx, eventID, st, reason); err != nil {
		return nil, err
	}
	ev.Status = st
	ev.Reason = reason
	return ev, nil
}

// eventKey 生成帧对幂等键（有序拼接）。
func eventKey(a, b string) string {
	if a < b {
		return a + "|" + b
	}
	return b + "|" + a
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
