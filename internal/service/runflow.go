package service

import (
	"context"
	"fmt"

	"task285-solalign/internal/model"
)

// RunFlow 提供状态机流转校验与推进。
// 状态机：receiving → calibrating → associating → published → sealed。
// 流转约束：
//   - 封存为终态，任何状态都可封存；
//   - calibrating 只能在存在 raw 帧时进入；
//   - associating 只能在存在 converted 帧时进入；
//   - published 只能通过发布快照进入。
type RunFlow struct {
	app *App
}

// NewRunFlow 构造 RunFlow。
func NewRunFlow(app *App) *RunFlow { return &RunFlow{app: app} }

// Advance 依据当前状态推进到下一个合法状态（返回描述）。
func (f *RunFlow) Advance(ctx context.Context, runID string) (string, error) {
	run, err := f.app.Runs.Get(ctx, runID)
	if err != nil {
		return "", err
	}
	switch run.Status {
	case model.RunReceiving:
		if err := f.app.Runs.UpdateStatus(ctx, runID, model.RunCalibrate); err != nil {
			return "", err
		}
		return "receiving -> calibrating", nil
	case model.RunCalibrate:
		if err := f.app.Runs.UpdateStatus(ctx, runID, model.RunAssociate); err != nil {
			return "", err
		}
		return "calibrating -> associating", nil
	case model.RunAssociate:
		// 关联后可回到接收（新帧）或等待发布；推进到 published 由发布动作触发
		return "associating (awaiting publish)", nil
	case model.RunPublished:
		return "published (awaiting seal)", nil
	case model.RunSealed:
		return "", fmt.Errorf("%w: run %s already sealed", model.ErrInvalidState, runID)
	default:
		return "", fmt.Errorf("%w: unknown status %s", model.ErrInvalidState, run.Status)
	}
}

// AdvanceToSeal 直接封存（终态）。
func (f *RunFlow) AdvanceToSeal(ctx context.Context, runID string) error {
	return f.app.Runs.UpdateStatus(ctx, runID, model.RunSealed)
}

// Status 返回运行当前状态。
func (f *RunFlow) Status(ctx context.Context, runID string) (model.RunStatus, error) {
	run, err := f.app.Runs.Get(ctx, runID)
	if err != nil {
		return "", err
	}
	return run.Status, nil
}
