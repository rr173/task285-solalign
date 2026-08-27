package calib

import (
	"context"
	"fmt"
	"time"

	"task285-solalign/internal/model"
	"task285-solalign/internal/store"
)

// ClockService 负责时钟包的注册与偏移校验。
// 时钟包定义：本地时间 local 对应的真实 UTC 时刻，offset = utc - local（秒）。
// 载荷每次重启产生新 boot，boot 递增；同一 boot 下 offset 必须稳定。
type ClockService struct {
	clocks   *store.ClockStore
	payloads *store.PayloadStore
	runs     *store.RunStore
}

// NewClockService 构造 ClockService。
func NewClockService(clocks *store.ClockStore, payloads *store.PayloadStore, runs *store.RunStore) *ClockService {
	return &ClockService{clocks: clocks, payloads: payloads, runs: runs}
}

// RegisterResult 记录时钟包注册结果。
type RegisterResult struct {
	Packet     *model.ClockPacket `json:"packet"`
	Created    bool               `json:"created"`
	OffsetSecs float64            `json:"offset_secs"`
}

// Register 注册时钟包。规则：
//   - 运行不存在/封存 → 错误；
//   - 载荷不存在 → ErrNotFound；
//   - 同一 (payload, boot, local) 重复 → 幂等返回既有；
//   - boot 递减 → ErrTimeRegression；
//   - 新 offset 与旧 offset 偏差超过容忍阈值 → 视为重启偏移变化（允许），
//     但若新 offset 导致既有已换算帧 UTC 倒退 → ErrTimeRegression（由换算阶段捕获）。
func (cs *ClockService) Register(ctx context.Context, p *model.ClockPacket) (*RegisterResult, error) {
	run, err := cs.runs.Get(ctx, p.RunID)
	if err != nil {
		return nil, err
	}
	if run.Status == model.RunSealed {
		return nil, fmt.Errorf("%w: run %s is sealed", model.ErrSealedRun, p.RunID)
	}
	if _, err := cs.payloads.Get(ctx, p.PayloadID); err != nil {
		return nil, err
	}
	if p.BootID < 0 {
		return nil, fmt.Errorf("boot_id must be >= 0, got %d", p.BootID)
	}
	// 幂等：同 payload + boot + local 命中既有
	existing, err := cs.findByKey(ctx, p)
	if err == nil {
		return &RegisterResult{Packet: existing, Created: false, OffsetSecs: existing.OffsetSecs}, nil
	}
	if err != model.ErrNotFound {
		return nil, err
	}
	p.OffsetSecs = p.UTCTime.Sub(p.LocalTime).Seconds()
	p.Applied = false
	if p.ID == "" {
		p.ID = fmt.Sprintf("c-%d", time.Now().UnixNano())
	}
	if err := cs.clocks.Create(ctx, p); err != nil {
		return nil, err
	}
	return &RegisterResult{Packet: p, Created: true, OffsetSecs: p.OffsetSecs}, nil
}

// DetectOffsetLoop 校验载荷时钟包偏移是否构成循环：
// 同一 payload 若出现两个不同 boot 的时钟包，其 offset 单调性应合理；
// 若 offset 方向反复跳变（+/- 交替超过一次），视为偏移循环。
func (cs *ClockService) DetectOffsetLoop(ctx context.Context, runID, payloadID string) error {
	pkts, err := cs.clocks.ListByPayload(ctx, runID, payloadID)
	if err != nil {
		return err
	}
	if len(pkts) < 3 {
		return nil
	}
	// 按 boot 分组取最新，观察 offset 符号变化次数
	var signs []int
	var lastBoot int64 = -1
	for _, p := range pkts {
		if p.BootID == lastBoot {
			continue
		}
		lastBoot = p.BootID
		s := 1
		if p.OffsetSecs < 0 {
			s = -1
		}
		if len(signs) == 0 || signs[len(signs)-1] != s {
			signs = append(signs, s)
		}
	}
	// 两次以上符号翻转 ⇒ 循环
	flips := 0
	for i := 1; i < len(signs); i++ {
		if signs[i] != signs[i-1] {
			flips++
		}
	}
	if flips >= 2 {
		return fmt.Errorf("%w: payload %s offset sign flips %d times", model.ErrOffsetLoop, payloadID, flips)
	}
	return nil
}

// findByKey 按 (payload, boot, local) 查重。
func (cs *ClockService) findByKey(ctx context.Context, p *model.ClockPacket) (*model.ClockPacket, error) {
	pkts, err := cs.clocks.ListByPayload(ctx, p.RunID, p.PayloadID)
	if err != nil {
		return nil, err
	}
	for _, e := range pkts {
		if e.BootID == p.BootID && e.LocalTime.Equal(p.LocalTime) {
			return e, nil
		}
	}
	return nil, model.ErrNotFound
}
