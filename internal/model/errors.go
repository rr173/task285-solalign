package model

import "errors"

// 领域错误统一在此定义，HTTP 层依据错误映射状态码。
var (
	// ErrNotFound 表示资源不存在。
	ErrNotFound = errors.New("resource not found")
	// ErrConflict 表示唯一键或状态冲突（如帧序号重复但内容不同）。
	ErrConflict = errors.New("conflict with existing resource")
	// ErrInvalidState 表示状态机不允许的流转。
	ErrInvalidState = errors.New("invalid state transition")
	// ErrSealedRun 表示对已封存运行的修改尝试。
	ErrSealedRun = errors.New("run is sealed, modifications rejected")
	// ErrDatelineMissing 表示换算时缺少生效日界标记。
	ErrDatelineMissing = errors.New("no active dateline for sol conversion")
	// ErrClockMissing 表示换算时缺少该 boot 的时钟包。
	ErrClockMissing = errors.New("no clock packet for boot")
	// ErrTimeRegression 表示换算结果违反时序不变量（时标倒退）。
	ErrTimeRegression = errors.New("converted time regresses, time invariant violated")
	// ErrOffsetLoop 表示时钟包偏移构成循环（无法确定唯一基准）。
	ErrOffsetLoop = errors.New("clock offset loop detected")
	// ErrPayloadMismatch 表示实体与运行/载荷不匹配。
	ErrPayloadMismatch = errors.New("entity does not belong to run or payload")
	// ErrSnapshotPublished 表示已发布快照不可再改。
	ErrSnapshotPublished = errors.New("published snapshot is immutable")
	// ErrFrameNotConverted 表示帧尚未完成换算。
	ErrFrameNotConverted = errors.New("frame is not converted yet")
)

// APIError 是面向调用方的可读错误包装。
type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Err     error  `json:"-"`
}

func (e *APIError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return e.Message
}

// NewAPIError 构造带错误码的 API 错误。
func NewAPIError(code, message string, cause error) *APIError {
	return &APIError{Code: code, Message: message, Err: cause}
}

// CodeOf 从 error 中提取错误码；未知错误归类为 internal。
func CodeOf(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, ErrNotFound):
		return "not_found"
	case errors.Is(err, ErrConflict):
		return "conflict"
	case errors.Is(err, ErrInvalidState):
		return "invalid_state"
	case errors.Is(err, ErrSealedRun):
		return "sealed_run"
	case errors.Is(err, ErrDatelineMissing):
		return "dateline_missing"
	case errors.Is(err, ErrClockMissing):
		return "clock_missing"
	case errors.Is(err, ErrTimeRegression):
		return "time_regression"
	case errors.Is(err, ErrOffsetLoop):
		return "offset_loop"
	case errors.Is(err, ErrPayloadMismatch):
		return "payload_mismatch"
	case errors.Is(err, ErrSnapshotPublished):
		return "snapshot_published"
	case errors.Is(err, ErrFrameNotConverted):
		return "frame_not_converted"
	default:
		return "internal"
	}
}

// HTTPStatusOf 依据错误码返回推荐 HTTP 状态码。
func HTTPStatusOf(err error) int {
	switch {
	case err == nil:
		return 200
	case errors.Is(err, ErrNotFound):
		return 404
	case errors.Is(err, ErrConflict), errors.Is(err, ErrSnapshotPublished):
		return 409
	case errors.Is(err, ErrInvalidState), errors.Is(err, ErrSealedRun):
		return 422
	case errors.Is(err, ErrDatelineMissing), errors.Is(err, ErrClockMissing),
		errors.Is(err, ErrTimeRegression), errors.Is(err, ErrOffsetLoop),
		errors.Is(err, ErrPayloadMismatch), errors.Is(err, ErrFrameNotConverted):
		return 400
	default:
		return 500
	}
}
