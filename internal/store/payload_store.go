package store

import (
	"context"
	"database/sql"

	"task285-solalign/internal/model"
)

// PayloadStore 提供 payloads 表的读写。
type PayloadStore struct{ db *DB }

// NewPayloadStore 构造 PayloadStore。
func NewPayloadStore(db *DB) *PayloadStore { return &PayloadStore{db: db} }

// Create 插入载荷。
func (s *PayloadStore) Create(ctx context.Context, p *model.Payload) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO payloads(id,run_id,name,kind,created_at) VALUES(?,?,?,?,?)`,
		p.ID, p.RunID, p.Name, p.Kind, p.CreatedAt.UTC().Format(timeFmt))
	return err
}

// Get 按 ID 查询载荷。
func (s *PayloadStore) Get(ctx context.Context, id string) (*model.Payload, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id,run_id,name,kind,created_at FROM payloads WHERE id=?`, id)
	var p model.Payload
	var createdAt string
	if err := row.Scan(&p.ID, &p.RunID, &p.Name, &p.Kind, &createdAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	p.CreatedAt, _ = ParseTime(createdAt)
	return &p, nil
}

// ListByRun 列出运行下全部载荷。
func (s *PayloadStore) ListByRun(ctx context.Context, runID string) ([]*model.Payload, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,run_id,name,kind,created_at FROM payloads WHERE run_id=? ORDER BY created_at`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.Payload
	for rows.Next() {
		var p model.Payload
		var createdAt string
		if err := rows.Scan(&p.ID, &p.RunID, &p.Name, &p.Kind, &createdAt); err != nil {
			return nil, err
		}
		p.CreatedAt, _ = ParseTime(createdAt)
		out = append(out, &p)
	}
	return out, rows.Err()
}

// ExistsByRun 检查运行下是否存在同名载荷。
func (s *PayloadStore) ExistsByRun(ctx context.Context, runID, name string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM payloads WHERE run_id=? AND name=?`, runID, name).Scan(&n)
	return n > 0, err
}
