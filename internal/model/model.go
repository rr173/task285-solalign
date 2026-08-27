// Package model 定义行星车科学载荷时标对齐服务的领域实体、状态与错误。
//
// 领域核心：多种科学载荷（温度、光谱、磁场等）各自携带本地时钟，
// 通过时钟包换算到统一 UTC，再按日界标记换算到火星日（sol）时标，
// 进而跨载荷做同窗关联，最后冻结为不可变对齐快照。
package model

import (
	"time"
)

// RunStatus 表示观测运行的生命周期状态。
type RunStatus string

const (
	RunReceiving RunStatus = "receiving"   // 接收中：允许写入帧与校时包
	RunCalibrate RunStatus = "calibrating" // 待校时：运行中至少有一个未换算帧
	RunAssociate RunStatus = "associating" // 待关联：换算完成等待跨载荷匹配
	RunPublished RunStatus = "published"   // 已发布：已产出对齐快照
	RunSealed    RunStatus = "sealed"      // 封存：只读，拒绝一切修改
)

// FrameStatus 表示单帧观测数据的换算状态。
type FrameStatus string

const (
	FrameRaw       FrameStatus = "raw"       // 原始：等待换算
	FrameConverted FrameStatus = "converted" // 已换算：具备 UTC 与 sol 时标
	FrameConflict  FrameStatus = "conflict"  // 时标冲突：换算结果违反时序不变量
	FrameExcluded  FrameStatus = "excluded"  // 排除：被隔离或人工排除
)

// EventStatus 表示跨载荷关联事件的判定状态。
type EventStatus string

const (
	EventCandidate EventStatus = "candidate" // 候选：待复核
	EventSameSol   EventStatus = "same_sol"  // 同窗：确认位于同一火星日窗口
	EventMismatch  EventStatus = "mismatch"  // 错配：不同载荷时标不一致
	EventConfirmed EventStatus = "confirmed" // 确认：人工复核通过
	EventVetoed    EventStatus = "vetoed"    // 否决：人工复核否决
)

// SnapshotStatus 表示对齐快照的生命周期。
type SnapshotStatus string

const (
	SnapshotDraft      SnapshotStatus = "draft"      // 草稿
	SnapshotPublished  SnapshotStatus = "published"  // 已发布（不可变）
	SnapshotSuperseded SnapshotStatus = "superseded" // 已被替代
)

// QuarantineStatus 表示时钟包隔离状态。
type QuarantineStatus string

const (
	QuarantineOpen QuarantineStatus = "open" // 隔离中
	QuarantineDone QuarantineStatus = "done" // 已解除
)

// Run 是一次观测运行，聚合若干载荷的帧、时钟包与日界标记。
type Run struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Mission    string    `json:"mission"` // 任务代号，如 perseverance-2026
	Status     RunStatus `json:"status"`
	WindowSecs float64   `json:"window_secs"` // 关联窗口（sol 内秒）
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
	FrameCount int       `json:"frame_count"`
	EventCount int       `json:"event_count"`
}

// Payload 是单个科学载荷（温度计、光谱仪、磁力计等）。
type Payload struct {
	ID        string    `json:"id"`
	RunID     string    `json:"run_id"`
	Name      string    `json:"name"`
	Kind      string    `json:"kind"` // temperature|spectrum|magnetometer|radar
	CreatedAt time.Time `json:"created_at"`
}

// Frame 是一条载荷观测记录，携带载荷本地时钟读数。
type Frame struct {
	ID         string      `json:"id"`
	RunID      string      `json:"run_id"`
	PayloadID  string      `json:"payload_id"`
	Seq        int64       `json:"seq"`        // 载荷内序号（幂等键）
	BootID     int64       `json:"boot_id"`    // 载荷重启代号
	LocalTime  time.Time   `json:"local_time"` // 载荷本地时钟读数
	Metric     string      `json:"metric"`     // 测量项名称
	Value      float64     `json:"value"`      // 测量值
	Status     FrameStatus `json:"status"`
	UTCTime    time.Time   `json:"utc_time"`    // 换算后的 UTC（零值表示未换算）
	Sol        int64       `json:"sol"`         // 换算后的火星日编号
	SolSecond  float64     `json:"sol_second"`  // 换算后的 sol 内秒
	ClockID    string      `json:"clock_id"`    // 使用的时钟包
	IsMismatch bool        `json:"is_mismatch"` // 关联阶段是否被标为错配
}

// ClockPacket 是载荷本地时钟与 UTC 的校准关系。
// 载荷每次重启会产生新的 boot_id，boot 递增时旧时钟包失效。
type ClockPacket struct {
	ID         string    `json:"id"`
	RunID      string    `json:"run_id"`
	PayloadID  string    `json:"payload_id"`
	BootID     int64     `json:"boot_id"`
	LocalTime  time.Time `json:"local_time"`  // 校准时载荷本地读数
	UTCTime    time.Time `json:"utc_time"`    // 校准时刻的 UTC
	OffsetSecs float64   `json:"offset_secs"` // utc - local（秒）
	Applied    bool      `json:"applied"`     // 是否已用于换算
	CreatedAt  time.Time `json:"created_at"`
}

// Dateline 定义火星日边界：UTC 锚点时刻对应某个 sol 的起点。
type Dateline struct {
	ID        string    `json:"id"`
	RunID     string    `json:"run_id"`
	AnchorUTC time.Time `json:"anchor_utc"` // 锚点 UTC 时刻
	SolNumber int64     `json:"sol_number"` // 锚点对应的 sol 编号
	Active    bool      `json:"active"`     // 是否当前生效（同运行仅一个激活）
	CreatedAt time.Time `json:"created_at"`
}

// AssociationEvent 是跨载荷关联结果：两个（或更多）帧是否同窗。
type AssociationEvent struct {
	ID        string      `json:"id"`
	RunID     string      `json:"run_id"`
	FrameAID  string      `json:"frame_a_id"`
	FrameBID  string      `json:"frame_b_id"`
	Sol       int64       `json:"sol"`
	DeltaSecs float64     `json:"delta_secs"` // A 与 B 的 sol 内秒差
	Status    EventStatus `json:"status"`
	Reason    string      `json:"reason"`
	CreatedAt time.Time   `json:"created_at"`
}

// AlignmentSnapshot 是冻结的对齐版本：帧集合 + 校时包集合 + 关联事件集合。
type AlignmentSnapshot struct {
	ID          string         `json:"id"`
	RunID       string         `json:"run_id"`
	Version     int            `json:"version"`
	Status      SnapshotStatus `json:"status"`
	FrameIDs    []string       `json:"frame_ids"`
	ClockIDs    []string       `json:"clock_ids"`
	EventIDs    []string       `json:"event_ids"`
	FrameCount  int            `json:"frame_count"`
	CreatedAt   time.Time      `json:"created_at"`
	PublishedAt *time.Time     `json:"published_at,omitempty"`
}

// Quarantine 记录一次时钟包隔离：该包覆盖的帧回退为原始状态。
type Quarantine struct {
	ID             string           `json:"id"`
	RunID          string           `json:"run_id"`
	ClockID        string           `json:"clock_id"`
	PayloadID      string           `json:"payload_id"`
	Reason         string           `json:"reason"`
	AffectedFrames []string         `json:"affected_frames"`
	Status         QuarantineStatus `json:"status"`
	CreatedAt      time.Time        `json:"created_at"`
	ResolvedAt     *time.Time       `json:"resolved_at,omitempty"`
}

// Stats 是运行级统计视图。
type Stats struct {
	RunID        string `json:"run_id"`
	TotalFrames  int    `json:"total_frames"`
	RawFrames    int    `json:"raw_frames"`
	Converted    int    `json:"converted"`
	Conflicts    int    `json:"conflicts"`
	Excluded     int    `json:"excluded"`
	ClockPackets int    `json:"clock_packets"`
	Datelines    int    `json:"datelines"`
	Events       int    `json:"events"`
	Snapshots    int    `json:"snapshots"`
	Quarantines  int    `json:"quarantines"`
}
