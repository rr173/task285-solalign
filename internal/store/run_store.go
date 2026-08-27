package store

import (
	"context"
	"database/sql"
	"fmt"

	"task285-solalign/internal/model"
)

// RunStore 提供 runs 表的读写。
type RunStore struct{ db *DB }

// NewRunStore 构造 RunStore。
func NewRunStore(db *DB) *RunStore { return &RunStore{db: db} }

// Create 插入一条运行。
func (s *RunStore) Create(ctx context.Context, r *model.Run) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO runs(id,name,mission,status,window_secs,created_at,updated_at,frame_count,event_count)
		 VALUES(?,?,?,?,?,?,?,?,?)`,
		r.ID, r.Name, r.Mission, string(r.Status), r.WindowSecs,
		r.CreatedAt.UTC().Format(timeFmt), r.UpdatedAt.UTC().Format(timeFmt),
		r.FrameCount, r.EventCount)
	return err
}

// Get 按 ID 查询运行。
func (s *RunStore) Get(ctx context.Context, id string) (*model.Run, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id,name,mission,status,window_secs,created_at,updated_at,frame_count,event_count
		 FROM runs WHERE id=?`, id)
	return scanRun(row)
}

// List 列出全部运行（按创建时间升序）。
func (s *RunStore) List(ctx context.Context) ([]*model.Run, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,name,mission,status,window_secs,created_at,updated_at,frame_count,event_count
		 FROM runs ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.Run
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// UpdateStatus 更新运行状态与更新时间。
func (s *RunStore) UpdateStatus(ctx context.Context, id string, st model.RunStatus) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE runs SET status=?, updated_at=? WHERE id=?`,
		string(st), Now(), id)
	if err != nil {
		return err
	}
	return checkAffected(res)
}

// AddFrameCount 累加帧计数。
func (s *RunStore) AddFrameCount(ctx context.Context, id string, delta int) error {
	run, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx,
		`UPDATE runs SET frame_count=?, updated_at=? WHERE id=?`,
		run.FrameCount+delta, Now(), id)
	return err
}

// AddEventCount 原子累加事件计数。
func (s *RunStore) AddEventCount(ctx context.Context, id string, delta int) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE runs SET event_count=event_count+?, updated_at=? WHERE id=?`,
		delta, Now(), id)
	return err
}

// Stat 返回指定运行的计数统计。
func (s *RunStore) Stat(ctx context.Context, runID string) (*model.Stats, error) {
	st := &model.Stats{RunID: runID}
	var raw, conv, conf, excl, tot, mis int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*), 
		   COALESCE(SUM(CASE WHEN status='raw' THEN 1 ELSE 0 END),0),
		   COALESCE(SUM(CASE WHEN status='converted' THEN 1 ELSE 0 END),0),
		   COALESCE(SUM(CASE WHEN status='conflict' THEN 1 ELSE 0 END),0),
		   COALESCE(SUM(CASE WHEN status='excluded' THEN 1 ELSE 0 END),0),
		   COALESCE(SUM(is_mismatch),0)
		 FROM frames WHERE run_id=?`, runID,
	).Scan(&tot, &raw, &conv, &conf, &excl, &mis); err != nil {
		return nil, err
	}
	st.TotalFrames, st.RawFrames, st.Converted, st.Conflicts, st.Excluded = tot, raw, conv, conf, excl
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM clock_packets WHERE run_id=?`, runID).Scan(&st.ClockPackets); err != nil {
		return nil, err
	}
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM datelines WHERE run_id=?`, runID).Scan(&st.Datelines); err != nil {
		return nil, err
	}
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM association_events WHERE run_id=?`, runID).Scan(&st.Events); err != nil {
		return nil, err
	}
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM snapshots WHERE run_id=?`, runID).Scan(&st.Snapshots); err != nil {
		return nil, err
	}
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM quarantines WHERE run_id=?`, runID).Scan(&st.Quarantines); err != nil {
		return nil, err
	}
	_ = mis
	return st, nil
}

const timeFmt = "2006-01-02T15:04:05.999999999Z07:00"

type scanner interface{ Scan(dest ...any) error }

func scanRun(row scanner) (*model.Run, error) {
	var r model.Run
	var createdAt, updatedAt string
	var status string
	if err := row.Scan(&r.ID, &r.Name, &r.Mission, &status, &r.WindowSecs,
		&createdAt, &updatedAt, &r.FrameCount, &r.EventCount); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	r.Status = model.RunStatus(status)
	r.CreatedAt, _ = ParseTime(createdAt)
	r.UpdatedAt, _ = ParseTime(updatedAt)
	return &r, nil
}

func checkAffected(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w: no matching row", model.ErrNotFound)
	}
	return nil
}
