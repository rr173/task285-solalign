package store

import (
	"context"
	"database/sql"

	"task285-solalign/internal/model"
)

// EventStore 提供 association_events 表的读写。
type EventStore struct{ db *DB }

// NewEventStore 构造 EventStore。
func NewEventStore(db *DB) *EventStore { return &EventStore{db: db} }

// Create 插入关联事件；同帧对重复时返回 ErrConflict。
func (s *EventStore) Create(ctx context.Context, e *model.AssociationEvent) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO association_events(id,run_id,frame_a_id,frame_b_id,sol,delta_secs,status,reason,created_at)
		 VALUES(?,?,?,?,?,?,?,?,?)`,
		e.ID, e.RunID, e.FrameAID, e.FrameBID, e.Sol, e.DeltaSecs,
		string(e.Status), e.Reason, e.CreatedAt.UTC().Format(timeFmt))
	return mapUniqueErr(err, "association_events")
}

// Get 按 ID 查询事件。
func (s *EventStore) Get(ctx context.Context, id string) (*model.AssociationEvent, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id,run_id,frame_a_id,frame_b_id,sol,delta_secs,status,reason,created_at
		 FROM association_events WHERE id=?`, id)
	return scanEvent(row)
}

// ListByRun 列出运行下全部事件。
func (s *EventStore) ListByRun(ctx context.Context, runID string) ([]*model.AssociationEvent, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,run_id,frame_a_id,frame_b_id,sol,delta_secs,status,reason,created_at
		 FROM association_events WHERE run_id=? ORDER BY sol, delta_secs`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanEvents(rows)
}

// ListPending 列出待复核事件（candidate 与 same_sol / mismatch 未确认）。
func (s *EventStore) ListPending(ctx context.Context, runID string) ([]*model.AssociationEvent, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,run_id,frame_a_id,frame_b_id,sol,delta_secs,status,reason,created_at
		 FROM association_events WHERE run_id=?
		 AND status IN ('candidate','same_sol','mismatch') ORDER BY sol`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanEvents(rows)
}

// UpdateStatus 更新事件判定状态。
func (s *EventStore) UpdateStatus(ctx context.Context, id string, st model.EventStatus, reason string) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE association_events SET status=?, reason=? WHERE id=?`,
		string(st), reason, id)
	if err != nil {
		return err
	}
	return checkAffected(res)
}

// DeleteByFrameIDs 删除涉及指定帧的关联事件（隔离回退后清理过期判定）。
func (s *EventStore) DeleteByFrameIDs(ctx context.Context, runID string, frameIDs []string) error {
	if len(frameIDs) == 0 {
		return nil
	}
	for _, fid := range frameIDs {
		if _, err := s.db.ExecContext(ctx,
			`DELETE FROM association_events WHERE run_id=? AND (frame_a_id=? OR frame_b_id=?)`,
			runID, fid, fid); err != nil {
			return err
		}
	}
	return nil
}

// CountByRun 统计运行事件总数。
func (s *EventStore) CountByRun(ctx context.Context, runID string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM association_events WHERE run_id=?`, runID).Scan(&n)
	return n, err
}

// ListByIDs 按 ID 集合批量读取事件（用于快照冻结）。
func (s *EventStore) ListByIDs(ctx context.Context, ids []string) ([]*model.AssociationEvent, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,run_id,frame_a_id,frame_b_id,sol,delta_secs,status,reason,created_at
		 FROM association_events WHERE id IN (`+inPlaceholders(ids)+`)`, strArgs(ids)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanEvents(rows)
}

func scanEvents(rows *sql.Rows) ([]*model.AssociationEvent, error) {
	var out []*model.AssociationEvent
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func scanEvent(row scanner) (*model.AssociationEvent, error) {
	var e model.AssociationEvent
	var createdAt string
	var status string
	if err := row.Scan(&e.ID, &e.RunID, &e.FrameAID, &e.FrameBID, &e.Sol,
		&e.DeltaSecs, &status, &e.Reason, &createdAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	e.Status = model.EventStatus(status)
	e.CreatedAt, _ = ParseTime(createdAt)
	return &e, nil
}

// inPlaceholders 生成 (?,?,...) 占位串。
func inPlaceholders(ids []string) string {
	out := ""
	for i := range ids {
		if i > 0 {
			out += ","
		}
		out += "?"
	}
	return out
}

// strArgs 转 []any 参数。
func strArgs(ids []string) []any {
	out := make([]any, len(ids))
	for i, v := range ids {
		out[i] = v
	}
	return out
}
