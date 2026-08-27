package store

import (
	"context"
	"database/sql"

	"task285-solalign/internal/model"
)

// DatelineStore 提供 datelines 表的读写。
type DatelineStore struct{ db *DB }

// NewDatelineStore 构造 DatelineStore。
func NewDatelineStore(db *DB) *DatelineStore { return &DatelineStore{db: db} }

// Create 插入日界标记；若标记为激活，先取消同运行其它激活标记（事务外由调用方保证串行）。
func (s *DatelineStore) Create(ctx context.Context, d *model.Dateline) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if d.Active {
		if _, err := tx.ExecContext(ctx,
			`UPDATE datelines SET active=0 WHERE run_id=?`, d.RunID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO datelines(id,run_id,anchor_utc,sol_number,active,created_at)
		 VALUES(?,?,?,?,?,?)`,
		d.ID, d.RunID, d.AnchorUTC.UTC().Format(timeFmt), d.SolNumber,
		boolInt(d.Active), d.CreatedAt.UTC().Format(timeFmt)); err != nil {
		return mapUniqueErr(err, "datelines")
	}
	return tx.Commit()
}

// GetActive 返回运行当前生效的日界标记；无则 nil,nil。
func (s *DatelineStore) GetActive(ctx context.Context, runID string) (*model.Dateline, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id,run_id,anchor_utc,sol_number,active,created_at
		 FROM datelines WHERE run_id=? AND active=1 LIMIT 1`, runID)
	d, err := scanDateline(row)
	if err == model.ErrNotFound {
		return nil, nil
	}
	return d, err
}

// ListByRun 列出运行下全部日界标记。
func (s *DatelineStore) ListByRun(ctx context.Context, runID string) ([]*model.Dateline, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,run_id,anchor_utc,sol_number,active,created_at
		 FROM datelines WHERE run_id=? ORDER BY created_at`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.Dateline
	for rows.Next() {
		d, err := scanDateline(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func scanDateline(row scanner) (*model.Dateline, error) {
	var d model.Dateline
	var anchor, createdAt string
	var active int
	if err := row.Scan(&d.ID, &d.RunID, &anchor, &d.SolNumber, &active, &createdAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	d.AnchorUTC, _ = ParseTime(anchor)
	d.CreatedAt, _ = ParseTime(createdAt)
	d.Active = active != 0
	return &d, nil
}
