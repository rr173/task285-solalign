package store

import (
	"context"
	"database/sql"
	"strings"

	"task285-solalign/internal/model"
)

// QuarantineStore 提供 quarantines 表的读写。
type QuarantineStore struct{ db *DB }

// NewQuarantineStore 构造 QuarantineStore。
func NewQuarantineStore(db *DB) *QuarantineStore { return &QuarantineStore{db: db} }

// Create 插入隔离记录。
func (s *QuarantineStore) Create(ctx context.Context, q *model.Quarantine) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO quarantines(id,run_id,clock_id,payload_id,reason,affected_frames,status,created_at,resolved_at)
		 VALUES(?,?,?,?,?,?,?,?,?)`,
		q.ID, q.RunID, q.ClockID, q.PayloadID, q.Reason,
		strings.Join(q.AffectedFrames, ","), string(q.Status),
		q.CreatedAt.UTC().Format(timeFmt), nullString(""))
	return mapUniqueErr(err, "quarantines")
}

// Get 按 ID 查询隔离记录。
func (s *QuarantineStore) Get(ctx context.Context, id string) (*model.Quarantine, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id,run_id,clock_id,payload_id,reason,affected_frames,status,created_at,resolved_at
		 FROM quarantines WHERE id=?`, id)
	return scanQuarantine(row)
}

// ListByRun 列出运行下全部隔离记录。
func (s *QuarantineStore) ListByRun(ctx context.Context, runID string) ([]*model.Quarantine, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,run_id,clock_id,payload_id,reason,affected_frames,status,created_at,resolved_at
		 FROM quarantines WHERE run_id=? ORDER BY created_at DESC`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.Quarantine
	for rows.Next() {
		q, err := scanQuarantine(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

// Resolve 解除隔离。
func (s *QuarantineStore) Resolve(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE quarantines SET status='done', resolved_at=? WHERE id=? AND status='open'`,
		Now(), id)
	if err != nil {
		return err
	}
	return checkAffected(res)
}

func scanQuarantine(row scanner) (*model.Quarantine, error) {
	var q model.Quarantine
	var createdAt string
	var resolvedAt sql.NullString
	var status string
	if err := row.Scan(&q.ID, &q.RunID, &q.ClockID, &q.PayloadID, &q.Reason,
		&q.AffectedFrames, &status, &createdAt, &resolvedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	q.Status = model.QuarantineStatus(status)
	q.CreatedAt, _ = ParseTime(createdAt)
	if resolvedAt.Valid {
		if t, err := ParseTime(resolvedAt.String); err == nil {
			q.ResolvedAt = &t
		}
	}
	return &q, nil
}
