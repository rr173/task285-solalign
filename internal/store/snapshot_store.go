package store

import (
	"context"
	"database/sql"

	"task285-solalign/internal/model"
)

// SnapshotStore 提供 snapshots、snapshot_frames、snapshot_clocks、snapshot_events 的读写。
type SnapshotStore struct{ db *DB }

// NewSnapshotStore 构造 SnapshotStore。
func NewSnapshotStore(db *DB) *SnapshotStore { return &SnapshotStore{db: db} }

// Create 创建快照（含关联集合），事务保证原子性。
func (s *SnapshotStore) Create(ctx context.Context, snap *model.AlignmentSnapshot) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	pubAt := nullString("")
	if snap.PublishedAt != nil {
		pubAt = nullString(snap.PublishedAt.UTC().Format(timeFmt))
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO snapshots(id,run_id,version,status,frame_count,created_at,published_at)
		 VALUES(?,?,?,?,?,?,?)`,
		snap.ID, snap.RunID, snap.Version, string(snap.Status), snap.FrameCount,
		snap.CreatedAt.UTC().Format(timeFmt), pubAt); err != nil {
		return mapUniqueErr(err, "snapshots")
	}
	for _, fid := range snap.FrameIDs {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO snapshot_frames(snapshot_id,frame_id) VALUES(?,?)`, snap.ID, fid); err != nil {
			return err
		}
	}
	for _, cid := range snap.ClockIDs {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO snapshot_clocks(snapshot_id,clock_id) VALUES(?,?)`, snap.ID, cid); err != nil {
			return err
		}
	}
	for _, eid := range snap.EventIDs {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO snapshot_events(snapshot_id,event_id) VALUES(?,?)`, snap.ID, eid); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Get 按 ID 查询快照并装配关联集合。
func (s *SnapshotStore) Get(ctx context.Context, id string) (*model.AlignmentSnapshot, error) {
	var snap model.AlignmentSnapshot
	var status, createdAt string
	var publishedAt sql.NullString
	if err := s.db.QueryRowContext(ctx,
		`SELECT id,run_id,version,status,frame_count,created_at,published_at
		 FROM snapshots WHERE id=?`, id,
	).Scan(&snap.ID, &snap.RunID, &snap.Version, &status, &snap.FrameCount,
		&createdAt, &publishedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	snap.Status = model.SnapshotStatus(status)
	snap.CreatedAt, _ = ParseTime(createdAt)
	if publishedAt.Valid {
		if t, err := ParseTime(publishedAt.String); err == nil {
			snap.PublishedAt = &t
		}
	}
	if err := s.loadRefs(ctx, &snap); err != nil {
		return nil, err
	}
	return &snap, nil
}

// ListByRun 列出运行下全部快照。
func (s *SnapshotStore) ListByRun(ctx context.Context, runID string) ([]*model.AlignmentSnapshot, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,run_id,version,status,frame_count,created_at,published_at
		 FROM snapshots WHERE run_id=? ORDER BY version DESC`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.AlignmentSnapshot
	for rows.Next() {
		var snap model.AlignmentSnapshot
		var status, createdAt string
		var publishedAt sql.NullString
		if err := rows.Scan(&snap.ID, &snap.RunID, &snap.Version, &status, &snap.FrameCount,
			&createdAt, &publishedAt); err != nil {
			return nil, err
		}
		snap.Status = model.SnapshotStatus(status)
		snap.CreatedAt, _ = ParseTime(createdAt)
		if publishedAt.Valid {
			if t, err := ParseTime(publishedAt.String); err == nil {
				snap.PublishedAt = &t
			}
		}
		if err := s.loadRefs(ctx, &snap); err != nil {
			return nil, err
		}
		out = append(out, &snap)
	}
	return out, rows.Err()
}

// NextVersion 返回运行下一个快照版本号。
func (s *SnapshotStore) NextVersion(ctx context.Context, runID string) (int, error) {
	var v sql.NullInt64
	if err := s.db.QueryRowContext(ctx,
		`SELECT MAX(version) FROM snapshots WHERE run_id=?`, runID).Scan(&v); err != nil {
		return 0, err
	}
	if !v.Valid {
		return 1, nil
	}
	return int(v.Int64) + 1, nil
}

// Publish 发布快照：状态改 published 并记录发布时间；同时把同运行其余已发布快照标记为 superseded。
func (s *SnapshotStore) Publish(ctx context.Context, id, runID string, publishedAt string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`UPDATE snapshots SET status='superseded' WHERE run_id=? AND status='published' AND id<>?`,
		runID, id); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx,
		`UPDATE snapshots SET status='published', published_at=? WHERE id=? AND status='draft'`,
		publishedAt, id)
	if err != nil {
		return err
	}
	if err := checkAffected(res); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SnapshotStore) loadRefs(ctx context.Context, snap *model.AlignmentSnapshot) error {
	rows, err := s.db.QueryContext(ctx,
		`SELECT frame_id FROM snapshot_frames WHERE snapshot_id=? ORDER BY frame_id`, snap.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var fid string
		if err := rows.Scan(&fid); err != nil {
			return err
		}
		snap.FrameIDs = append(snap.FrameIDs, fid)
	}
	rows2, err := s.db.QueryContext(ctx,
		`SELECT clock_id FROM snapshot_clocks WHERE snapshot_id=? ORDER BY clock_id`, snap.ID)
	if err != nil {
		return err
	}
	defer rows2.Close()
	for rows2.Next() {
		var cid string
		if err := rows2.Scan(&cid); err != nil {
			return err
		}
		snap.ClockIDs = append(snap.ClockIDs, cid)
	}
	rows3, err := s.db.QueryContext(ctx,
		`SELECT event_id FROM snapshot_events WHERE snapshot_id=? ORDER BY event_id`, snap.ID)
	if err != nil {
		return err
	}
	defer rows3.Close()
	for rows3.Next() {
		var eid string
		if err := rows3.Scan(&eid); err != nil {
			return err
		}
		snap.EventIDs = append(snap.EventIDs, eid)
	}
	return nil
}
