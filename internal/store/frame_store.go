package store

import (
	"context"
	"database/sql"
	"fmt"

	"task285-solalign/internal/model"
)

// FrameStore 提供 frames 表的读写与换算更新。
type FrameStore struct{ db *DB }

// NewFrameStore 构造 FrameStore。
func NewFrameStore(db *DB) *FrameStore { return &FrameStore{db: db} }

// Create 插入帧；违反 (run_id,payload_id,seq) 唯一键时返回 ErrConflict。
func (s *FrameStore) Create(ctx context.Context, f *model.Frame) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO frames(id,run_id,payload_id,seq,boot_id,local_time,metric,value,status,
		                   utc_time,sol,sol_second,clock_id,is_mismatch)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		f.ID, f.RunID, f.PayloadID, f.Seq, f.BootID,
		f.LocalTime.UTC().Format(timeFmt), f.Metric, f.Value, string(f.Status),
		nullTime(f.UTCTime), nullInt64(f.Sol), nullFloat(f.SolSecond),
		nullString(f.ClockID), boolInt(f.IsMismatch))
	return mapUniqueErr(err, "frames")
}

// Get 按 ID 查询帧。
func (s *FrameStore) Get(ctx context.Context, id string) (*model.Frame, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id,run_id,payload_id,seq,boot_id,local_time,metric,value,status,
		        utc_time,sol,sol_second,clock_id,is_mismatch FROM frames WHERE id=?`, id)
	return scanFrame(row)
}

var frameScratch []*model.Frame

// ListByRun 列出运行下全部帧（按 payload, seq 排序）。
func (s *FrameStore) ListByRun(ctx context.Context, runID string) ([]*model.Frame, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,run_id,payload_id,seq,boot_id,local_time,metric,value,status,
		        utc_time,sol,sol_second,clock_id,is_mismatch FROM frames
		 WHERE run_id=? ORDER BY payload_id, seq`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out, err := scanFrames(rows)
	if err != nil {
		return nil, err
	}
	if cap(frameScratch) >= len(out) {
		frameScratch = frameScratch[:len(out)]
		copy(frameScratch, out)
		return frameScratch, nil
	}
	frameScratch = out
	return frameScratch, nil
}

// ListByStatus 列出指定状态的帧。
func (s *FrameStore) ListByStatus(ctx context.Context, runID string, st model.FrameStatus) ([]*model.Frame, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,run_id,payload_id,seq,boot_id,local_time,metric,value,status,
		        utc_time,sol,sol_second,clock_id,is_mismatch FROM frames
		 WHERE run_id=? AND status=? ORDER BY payload_id, seq`, runID, string(st))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanFrames(rows)
}

// ListByPayload 列出载荷下全部帧。
func (s *FrameStore) ListByPayload(ctx context.Context, runID, payloadID string) ([]*model.Frame, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,run_id,payload_id,seq,boot_id,local_time,metric,value,status,
		        utc_time,sol,sol_second,clock_id,is_mismatch FROM frames
		 WHERE run_id=? AND payload_id=? ORDER BY seq`, runID, payloadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanFrames(rows)
}

// ListConverted 列出已换算帧（供关联与快照使用）。
func (s *FrameStore) ListConverted(ctx context.Context, runID string) ([]*model.Frame, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,run_id,payload_id,seq,boot_id,local_time,metric,value,status,
		        utc_time,sol,sol_second,clock_id,is_mismatch FROM frames
		 WHERE run_id=? AND status='converted' ORDER BY sol, sol_second`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanFrames(rows)
}

// UpdateConverted 更新帧的换算结果（仅转换状态为 converted）。
func (s *FrameStore) UpdateConverted(ctx context.Context, id string, utc string, sol int64, solSec float64, clockID string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE frames SET status='converted', utc_time=?, sol=?, sol_second=?, clock_id=?
		 WHERE id=? AND status='raw'`, utc, sol, solSec, clockID, id)
	return err
}

// MarkConflict 把帧标记为时标冲突。
func (s *FrameStore) MarkConflict(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE frames SET status='conflict' WHERE id=? AND status='raw'`, id)
	return err
}

// MarkExcluded 把帧标记为排除。
func (s *FrameStore) MarkExcluded(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE frames SET status='excluded' WHERE id=?`, id)
	return err
}

// RevertToRaw 把帧回退为原始状态（隔离时钟包后触发重算）。
func (s *FrameStore) RevertToRaw(ctx context.Context, runID, clockID string) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE frames SET status='raw', utc_time=NULL, sol=NULL, sol_second=NULL, clock_id=NULL, is_mismatch=0
		 WHERE run_id=? AND clock_id=?`, runID, clockID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// MarkMismatch 标记帧在关联阶段被判为错配。
func (s *FrameStore) MarkMismatch(ctx context.Context, id string, mismatch bool) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE frames SET is_mismatch=? WHERE id=?`, boolInt(mismatch), id)
	return err
}

// LatestConvertedByPayload 返回载荷内 seq 最大的已换算帧（用于 UTC 倒退检测）。
func (s *FrameStore) LatestConvertedByPayload(ctx context.Context, runID, payloadID string) (*model.Frame, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id,run_id,payload_id,seq,boot_id,local_time,metric,value,status,
		        utc_time,sol,sol_second,clock_id,is_mismatch FROM frames
		 WHERE run_id=? AND payload_id=? AND status='converted' ORDER BY seq DESC LIMIT 1`,
		runID, payloadID)
	f, err := scanFrame(row)
	if err == model.ErrNotFound {
		return nil, nil
	}
	return f, err
}

// LatestLocalByPayload 返回载荷内本地时间最晚的帧序号（用于幂等去重）。
func (s *FrameStore) LatestLocalByPayload(ctx context.Context, runID, payloadID string) (*model.Frame, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id,run_id,payload_id,seq,boot_id,local_time,metric,value,status,
		        utc_time,sol,sol_second,clock_id,is_mismatch FROM frames
		 WHERE run_id=? AND payload_id=? ORDER BY local_time DESC, seq DESC LIMIT 1`,
		runID, payloadID)
	f, err := scanFrame(row)
	if err == model.ErrNotFound {
		return nil, nil
	}
	return f, err
}

func scanFrames(rows *sql.Rows) ([]*model.Frame, error) {
	var out []*model.Frame
	for rows.Next() {
		f, err := scanFrame(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func scanFrame(row scanner) (*model.Frame, error) {
	var f model.Frame
	var localTime, utcTime string
	var status string
	var sol sql.NullInt64
	var solSec sql.NullFloat64
	var clockID sql.NullString
	var mismatch int
	if err := row.Scan(&f.ID, &f.RunID, &f.PayloadID, &f.Seq, &f.BootID,
		&localTime, &f.Metric, &f.Value, &status,
		&utcTime, &sol, &solSec, &clockID, &mismatch); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	f.Status = model.FrameStatus(status)
	f.LocalTime, _ = ParseTime(localTime)
	if utcTime != "" {
		f.UTCTime, _ = ParseTime(utcTime)
	}
	if sol.Valid {
		f.Sol = sol.Int64
	}
	if solSec.Valid {
		f.SolSecond = solSec.Float64
	}
	if clockID.Valid {
		f.ClockID = clockID.String
	}
	f.IsMismatch = mismatch != 0
	return &f, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func mapUniqueErr(err error, table string) error {
	if err == nil {
		return nil
	}
	if isUniqueViolation(err) {
		return fmt.Errorf("%w: duplicate key in %s", model.ErrConflict, table)
	}
	return err
}
